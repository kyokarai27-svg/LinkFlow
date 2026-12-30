package apkbuilder

import (
	"bytes"
	"compress/flate"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/base64"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"fmt"
	"hash/crc32"
	"math/big"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// SigningIdentity APK 签名身份(RSA-2048 私钥 + 自签名 X.509 证书)
type SigningIdentity struct {
	PrivateKey *rsa.PrivateKey
	CertDER    []byte
	Cert       *x509.Certificate
}

// ZipEntry 待写入 APK 的文件条目
type ZipEntry struct {
	Name  string
	Data  []byte
	Store bool // true = 不压缩并按 4 字节对齐(Android R+ 要求 resources.arsc 与 PNG 未压缩且 4 字节对齐)
}

// GenerateSigningIdentity 生成一把全新的 RSA-2048 自签名证书(供测试或首次初始化使用)
func GenerateSigningIdentity() (*SigningIdentity, error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}
	serialLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serial, err := rand.Int(rand.Reader, serialLimit)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   "App Installer",
			Organization: []string{"Distribution"},
		},
		NotBefore:             now.Add(-24 * time.Hour),
		NotAfter:              now.AddDate(25, 0, 0),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
	}
	certDER, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}
	cert, err := x509.ParseCertificate(certDER)
	if err != nil {
		return nil, err
	}
	return &SigningIdentity{PrivateKey: key, CertDER: certDER, Cert: cert}, nil
}

// LoadOrCreateSigningIdentity 从磁盘加载持久化的签名密钥;不存在时自动生成并安全落盘(0600)。
func LoadOrCreateSigningIdentity(pemPath string) (*SigningIdentity, error) {
	if raw, err := os.ReadFile(pemPath); err == nil {
		var key *rsa.PrivateKey
		var certDER []byte
		rest := raw
		for len(rest) > 0 {
			var block *pem.Block
			block, rest = pem.Decode(rest)
			if block == nil {
				break
			}
			switch block.Type {
			case "RSA PRIVATE KEY":
				if k, e := x509.ParsePKCS1PrivateKey(block.Bytes); e == nil {
					key = k
				}
			case "PRIVATE KEY":
				if kAny, e := x509.ParsePKCS8PrivateKey(block.Bytes); e == nil {
					if rk, ok := kAny.(*rsa.PrivateKey); ok {
						key = rk
					}
				}
			case "CERTIFICATE":
				certDER = block.Bytes
			}
		}
		if key != nil && len(certDER) > 0 {
			if cert, e := x509.ParseCertificate(certDER); e == nil {
				return &SigningIdentity{PrivateKey: key, CertDER: certDER, Cert: cert}, nil
			}
		}
	}

	id, err := GenerateSigningIdentity()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(pemPath), 0700); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	_ = pem.Encode(&buf, &pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(id.PrivateKey)})
	_ = pem.Encode(&buf, &pem.Block{Type: "CERTIFICATE", Bytes: id.CertDER})
	if err := os.WriteFile(pemPath, buf.Bytes(), 0600); err != nil {
		return nil, err
	}
	return id, nil
}

// BuildSignedAPK 打包 4 字节对齐的 ZIP 并同时附加 APK Signature Scheme v1 (JAR) 与 v2 (APK Signing Block) 签名,
// 完整兼容 Android 5.0 ~ Android 15 (API 21 ~ 35)。
func BuildSignedAPK(entries []ZipEntry, id *SigningIdentity) ([]byte, error) {
	if id == nil || id.PrivateKey == nil || len(id.CertDER) == 0 {
		return nil, errors.New("apkbuilder: missing signing identity")
	}

	// 过滤掉可能残留的旧签名条目并稳定排序
	clean := make([]ZipEntry, 0, len(entries)+3)
	for _, e := range entries {
		if strings.HasPrefix(strings.ToUpper(e.Name), "META-INF/") {
			continue
		}
		clean = append(clean, e)
	}
	sort.Slice(clean, func(i, j int) bool { return clean[i].Name < clean[j].Name })

	// 1. 生成 v1 JAR 签名文件 (MANIFEST.MF, CERT.SF, CERT.RSA)
	manifestMF, certSF := buildV1ManifestAndSF(clean)
	certRSA, err := buildPKCS7SignedData(certSF, id)
	if err != nil {
		return nil, fmt.Errorf("apkbuilder: v1 pkcs7 sign failed: %w", err)
	}

	allEntries := make([]ZipEntry, 0, len(clean)+3)
	allEntries = append(allEntries,
		ZipEntry{Name: "META-INF/MANIFEST.MF", Data: manifestMF},
		ZipEntry{Name: "META-INF/CERT.SF", Data: certSF},
		ZipEntry{Name: "META-INF/CERT.RSA", Data: certRSA},
	)
	allEntries = append(allEntries, clean...)

	// 2. 写出 4 字节对齐的 ZIP (entries + central directory + EOCD)
	entriesBytes, cdBytes, eocdBytes, err := writeAlignedZipParts(allEntries)
	if err != nil {
		return nil, err
	}

	// 3. 计算 APK Signature Scheme v2 (0x7109871a) 并在 Central Directory 之前插入 APK Signing Block
	sigBlock, err := buildV2SigningBlock(entriesBytes, cdBytes, eocdBytes, id)
	if err != nil {
		return nil, fmt.Errorf("apkbuilder: v2 sign failed: %w", err)
	}

	newCDOffset := uint32(len(entriesBytes) + len(sigBlock))
	finalEOCD := make([]byte, len(eocdBytes))
	copy(finalEOCD, eocdBytes)
	binary.LittleEndian.PutUint32(finalEOCD[16:20], newCDOffset)

	var finalAPK bytes.Buffer
	finalAPK.Grow(len(entriesBytes) + len(sigBlock) + len(cdBytes) + len(finalEOCD))
	finalAPK.Write(entriesBytes)
	finalAPK.Write(sigBlock)
	finalAPK.Write(cdBytes)
	finalAPK.Write(finalEOCD)
	return finalAPK.Bytes(), nil
}

// === v1 JAR Signing ===

func buildV1ManifestAndSF(entries []ZipEntry) ([]byte, []byte) {
	var mf bytes.Buffer
	mf.WriteString("Manifest-Version: 1.0\r\nCreated-By: 1.0 (AppBuilder)\r\n\r\n")

	var sfBody bytes.Buffer
	for _, e := range entries {
		sum := sha256.Sum256(e.Data)
		b64 := base64.StdEncoding.EncodeToString(sum[:])
		sec := fmt.Sprintf("Name: %s\r\nSHA-256-Digest: %s\r\n\r\n", e.Name, b64)
		mf.WriteString(sec)

		secSum := sha256.Sum256([]byte(sec))
		secB64 := base64.StdEncoding.EncodeToString(secSum[:])
		sfBody.WriteString(fmt.Sprintf("Name: %s\r\nSHA-256-Digest: %s\r\n\r\n", e.Name, secB64))
	}

	mfBytes := mf.Bytes()
	mfDigest := sha256.Sum256(mfBytes)

	var sf bytes.Buffer
	sf.WriteString("Signature-Version: 1.0\r\n")
	sf.WriteString("Created-By: 1.0 (AppBuilder)\r\n")
	sf.WriteString("X-Android-APK-Signed: 2\r\n")
	sf.WriteString("SHA-256-Digest-Manifest: " + base64.StdEncoding.EncodeToString(mfDigest[:]) + "\r\n\r\n")
	sf.Write(sfBody.Bytes())
	return mfBytes, sf.Bytes()
}

var (
	oidSignedData    = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 2}
	oidData          = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 1}
	oidDigestSHA256  = asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 2, 1}
	oidRSAEncryption = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 1, 1}
)

type pkcs7ContentInfo struct {
	ContentType asn1.ObjectIdentifier
	Content     asn1.RawValue `asn1:"explicit,tag:0"`
}

type pkcs7SignedData struct {
	Version          int
	DigestAlgorithms []pkix.AlgorithmIdentifier `asn1:"set"`
	ContentInfo      pkcs7EncapContentInfo
	Certificates     asn1.RawValue     `asn1:"optional,tag:0"`
	SignerInfos      []pkcs7SignerInfo `asn1:"set"`
}

type pkcs7EncapContentInfo struct {
	ContentType asn1.ObjectIdentifier
}

type pkcs7IssuerAndSerial struct {
	IssuerName   asn1.RawValue
	SerialNumber *big.Int
}

type pkcs7SignerInfo struct {
	Version                   int
	IssuerAndSerialNumber     pkcs7IssuerAndSerial
	DigestAlgorithm           pkix.AlgorithmIdentifier
	DigestEncryptionAlgorithm pkix.AlgorithmIdentifier
	EncryptedDigest           []byte
}

func buildPKCS7SignedData(content []byte, id *SigningIdentity) ([]byte, error) {
	hashed := sha256.Sum256(content)
	sig, err := rsa.SignPKCS1v15(rand.Reader, id.PrivateKey, crypto.SHA256, hashed[:])
	if err != nil {
		return nil, err
	}

	sha256Alg := pkix.AlgorithmIdentifier{Algorithm: oidDigestSHA256, Parameters: asn1.NullRawValue}
	rsaAlg := pkix.AlgorithmIdentifier{Algorithm: oidRSAEncryption, Parameters: asn1.NullRawValue}

	sd := pkcs7SignedData{
		Version:          1,
		DigestAlgorithms: []pkix.AlgorithmIdentifier{sha256Alg},
		ContentInfo:      pkcs7EncapContentInfo{ContentType: oidData},
		Certificates: asn1.RawValue{
			Class:      asn1.ClassContextSpecific,
			Tag:        0,
			IsCompound: true,
			Bytes:      id.CertDER,
		},
		SignerInfos: []pkcs7SignerInfo{{
			Version: 1,
			IssuerAndSerialNumber: pkcs7IssuerAndSerial{
				IssuerName:   asn1.RawValue{FullBytes: id.Cert.RawIssuer},
				SerialNumber: id.Cert.SerialNumber,
			},
			DigestAlgorithm:           sha256Alg,
			DigestEncryptionAlgorithm: rsaAlg,
			EncryptedDigest:           sig,
		}},
	}
	sdBytes, err := asn1.Marshal(sd)
	if err != nil {
		return nil, err
	}
	ci := pkcs7ContentInfo{
		ContentType: oidSignedData,
		Content: asn1.RawValue{
			Class:      asn1.ClassContextSpecific,
			Tag:        0,
			IsCompound: true,
			Bytes:      sdBytes,
		},
	}
	return asn1.Marshal(ci)
}

// === 4-byte Aligned ZIP Writer ===

type cdRecord struct {
	name       string
	method     uint16
	crc        uint32
	compSize   uint32
	uncompSize uint32
	localOff   uint32
}

func writeAlignedZipParts(entries []ZipEntry) ([]byte, []byte, []byte, error) {
	var dataBuf bytes.Buffer
	records := make([]cdRecord, 0, len(entries))

	for _, e := range entries {
		crc := crc32.ChecksumIEEE(e.Data)
		var method uint16 = 0
		payload := e.Data
		if !e.Store {
			var comp bytes.Buffer
			fw, err := flate.NewWriter(&comp, flate.DefaultCompression)
			if err != nil {
				return nil, nil, nil, err
			}
			_, _ = fw.Write(e.Data)
			_ = fw.Close()
			if comp.Len() < len(e.Data) {
				method = 8
				payload = comp.Bytes()
			}
		}

		var extra []byte
		if method == 0 {
			// Ensure uncompressed payload starts on a 4-byte boundary (Android R+ zipalign invariant)
			headerEnd := dataBuf.Len() + 30 + len(e.Name)
			pad := (4 - (headerEnd % 4)) % 4
			if pad > 0 {
				extra = make([]byte, pad)
			}
		}

		localOff := uint32(dataBuf.Len())
		// Local file header (30 bytes)
		_ = binary.Write(&dataBuf, binary.LittleEndian, uint32(0x04034b50))
		_ = binary.Write(&dataBuf, binary.LittleEndian, uint16(20)) // version needed
		_ = binary.Write(&dataBuf, binary.LittleEndian, uint16(0))  // flags
		_ = binary.Write(&dataBuf, binary.LittleEndian, method)
		_ = binary.Write(&dataBuf, binary.LittleEndian, uint16(0)) // mod time
		_ = binary.Write(&dataBuf, binary.LittleEndian, uint16(0)) // mod date
		_ = binary.Write(&dataBuf, binary.LittleEndian, crc)
		_ = binary.Write(&dataBuf, binary.LittleEndian, uint32(len(payload)))
		_ = binary.Write(&dataBuf, binary.LittleEndian, uint32(len(e.Data)))
		_ = binary.Write(&dataBuf, binary.LittleEndian, uint16(len(e.Name)))
		_ = binary.Write(&dataBuf, binary.LittleEndian, uint16(len(extra)))
		dataBuf.WriteString(e.Name)
		dataBuf.Write(extra)
		dataBuf.Write(payload)

		records = append(records, cdRecord{
			name:       e.Name,
			method:     method,
			crc:        crc,
			compSize:   uint32(len(payload)),
			uncompSize: uint32(len(e.Data)),
			localOff:   localOff,
		})
	}

	var cdBuf bytes.Buffer
	for _, r := range records {
		_ = binary.Write(&cdBuf, binary.LittleEndian, uint32(0x02014b50))
		_ = binary.Write(&cdBuf, binary.LittleEndian, uint16(20)) // version made by
		_ = binary.Write(&cdBuf, binary.LittleEndian, uint16(20)) // version needed
		_ = binary.Write(&cdBuf, binary.LittleEndian, uint16(0))  // flags
		_ = binary.Write(&cdBuf, binary.LittleEndian, r.method)
		_ = binary.Write(&cdBuf, binary.LittleEndian, uint16(0)) // mod time
		_ = binary.Write(&cdBuf, binary.LittleEndian, uint16(0)) // mod date
		_ = binary.Write(&cdBuf, binary.LittleEndian, r.crc)
		_ = binary.Write(&cdBuf, binary.LittleEndian, r.compSize)
		_ = binary.Write(&cdBuf, binary.LittleEndian, r.uncompSize)
		_ = binary.Write(&cdBuf, binary.LittleEndian, uint16(len(r.name)))
		_ = binary.Write(&cdBuf, binary.LittleEndian, uint16(0)) // extra len
		_ = binary.Write(&cdBuf, binary.LittleEndian, uint16(0)) // comment len
		_ = binary.Write(&cdBuf, binary.LittleEndian, uint16(0)) // disk start
		_ = binary.Write(&cdBuf, binary.LittleEndian, uint16(0)) // internal attrs
		_ = binary.Write(&cdBuf, binary.LittleEndian, uint32(0)) // external attrs
		_ = binary.Write(&cdBuf, binary.LittleEndian, r.localOff)
		cdBuf.WriteString(r.name)
	}

	var eocd bytes.Buffer
	_ = binary.Write(&eocd, binary.LittleEndian, uint32(0x06054b50))
	_ = binary.Write(&eocd, binary.LittleEndian, uint16(0))
	_ = binary.Write(&eocd, binary.LittleEndian, uint16(0))
	_ = binary.Write(&eocd, binary.LittleEndian, uint16(len(records)))
	_ = binary.Write(&eocd, binary.LittleEndian, uint16(len(records)))
	_ = binary.Write(&eocd, binary.LittleEndian, uint32(cdBuf.Len()))
	_ = binary.Write(&eocd, binary.LittleEndian, uint32(dataBuf.Len()))
	_ = binary.Write(&eocd, binary.LittleEndian, uint16(0))

	return dataBuf.Bytes(), cdBuf.Bytes(), eocd.Bytes(), nil
}

// === APK Signature Scheme v2 ===

const (
	apkSigBlockMagicLo   = 0x20676953204b5041 // "APK Sig "
	apkSigBlockMagicHi   = 0x3234206b636f6c42 // "Block 42"
	apkSigSchemeV2ID     = 0x7109871a
	sigAlgRSAPKCS1SHA256 = 0x0103
	v2ChunkSize          = 1 << 20 // 1 MiB
)

func buildV2SigningBlock(entriesBytes, cdBytes, eocdBytes []byte, id *SigningIdentity) ([]byte, error) {
	// Per AOSP APK Signature Scheme v2: EOCD's centralDirOffset during digesting must equal len(entriesBytes)
	eocdForDigest := make([]byte, len(eocdBytes))
	copy(eocdForDigest, eocdBytes)
	binary.LittleEndian.PutUint32(eocdForDigest[16:20], uint32(len(entriesBytes)))

	topDigest := computeV2Digest(entriesBytes, cdBytes, eocdForDigest)

	// digests = length-prefixed sequence of (uint32 sigAlgID, length-prefixed digest)
	var digestEntry bytes.Buffer
	_ = binary.Write(&digestEntry, binary.LittleEndian, uint32(sigAlgRSAPKCS1SHA256))
	writeLenPrefixed(&digestEntry, topDigest)
	var digests bytes.Buffer
	writeLenPrefixed(&digests, digestEntry.Bytes())

	// certificates = length-prefixed sequence of length-prefixed X.509 DER
	var certs bytes.Buffer
	writeLenPrefixed(&certs, id.CertDER)

	// signedData = lenPrefixed(digests) + lenPrefixed(certs) + lenPrefixed(additionalAttributes=empty)
	var signedData bytes.Buffer
	writeLenPrefixed(&signedData, digests.Bytes())
	writeLenPrefixed(&signedData, certs.Bytes())
	writeLenPrefixed(&signedData, nil)
	signedDataBytes := signedData.Bytes()

	// Sign signedData with RSA PKCS#1 v1.5 SHA-256
	sdHash := sha256.Sum256(signedDataBytes)
	sigBytes, err := rsa.SignPKCS1v15(rand.Reader, id.PrivateKey, crypto.SHA256, sdHash[:])
	if err != nil {
		return nil, err
	}

	var sigEntry bytes.Buffer
	_ = binary.Write(&sigEntry, binary.LittleEndian, uint32(sigAlgRSAPKCS1SHA256))
	writeLenPrefixed(&sigEntry, sigBytes)
	var signatures bytes.Buffer
	writeLenPrefixed(&signatures, sigEntry.Bytes())

	pubDER, err := x509.MarshalPKIXPublicKey(&id.PrivateKey.PublicKey)
	if err != nil {
		return nil, err
	}

	// signer = lenPrefixed(signedData) + lenPrefixed(signatures) + lenPrefixed(publicKey)
	var signer bytes.Buffer
	writeLenPrefixed(&signer, signedDataBytes)
	writeLenPrefixed(&signer, signatures.Bytes())
	writeLenPrefixed(&signer, pubDER)

	// signers = lenPrefixed(signer)
	var signers bytes.Buffer
	writeLenPrefixed(&signers, signer.Bytes())

	// v2BlockValue = lenPrefixed(signers)
	var v2Val bytes.Buffer
	writeLenPrefixed(&v2Val, signers.Bytes())

	// ID-value pair: uint64(4 + len(v2Val)) + uint32(apkSigSchemeV2ID) + v2Val
	var pairs bytes.Buffer
	_ = binary.Write(&pairs, binary.LittleEndian, uint64(4+v2Val.Len()))
	_ = binary.Write(&pairs, binary.LittleEndian, uint32(apkSigSchemeV2ID))
	pairs.Write(v2Val.Bytes())

	// APK Signing Block: uint64(sizeOfBlock) + pairs + uint64(sizeOfBlock) + magic(16)
	// sizeOfBlock excludes the initial 8-byte size field: len(pairs) + 8 + 16
	blockSize := uint64(pairs.Len() + 8 + 16)
	var block bytes.Buffer
	_ = binary.Write(&block, binary.LittleEndian, blockSize)
	block.Write(pairs.Bytes())
	_ = binary.Write(&block, binary.LittleEndian, blockSize)
	_ = binary.Write(&block, binary.LittleEndian, uint64(apkSigBlockMagicLo))
	_ = binary.Write(&block, binary.LittleEndian, uint64(apkSigBlockMagicHi))
	return block.Bytes(), nil
}

func computeV2Digest(sections ...[]byte) []byte {
	var chunkDigests [][]byte
	for _, sec := range sections {
		if len(sec) == 0 {
			continue
		}
		for off := 0; off < len(sec); off += v2ChunkSize {
			end := off + v2ChunkSize
			if end > len(sec) {
				end = len(sec)
			}
			chunk := sec[off:end]
			h := sha256.New()
			var hdr [5]byte
			hdr[0] = 0xa5
			binary.LittleEndian.PutUint32(hdr[1:5], uint32(len(chunk)))
			h.Write(hdr[:])
			h.Write(chunk)
			chunkDigests = append(chunkDigests, h.Sum(nil))
		}
	}

	top := sha256.New()
	var topHdr [5]byte
	topHdr[0] = 0x5a
	binary.LittleEndian.PutUint32(topHdr[1:5], uint32(len(chunkDigests)))
	top.Write(topHdr[:])
	for _, d := range chunkDigests {
		top.Write(d)
	}
	return top.Sum(nil)
}

func writeLenPrefixed(w *bytes.Buffer, data []byte) {
	_ = binary.Write(w, binary.LittleEndian, uint32(len(data)))
	if len(data) > 0 {
		w.Write(data)
	}
}
