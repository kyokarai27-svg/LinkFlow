package apkmeta

import (
	"archive/zip"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"path"
	"strconv"
	"strings"
	"unicode/utf16"
)

// Meta 从 Android APK 解析出的核心应用元信息(清单 + 资源表名称与图标)
type Meta struct {
	PackageName  string `json:"package_name"`
	VersionName  string `json:"version_name"`
	VersionCode  int    `json:"version_code"`
	AppName      string `json:"app_name"`
	IconPath     string `json:"icon_path,omitempty"`
	IconDataURL  string `json:"icon_data_url,omitempty"`
	IconBytes    []byte `json:"-"`
	IconMimeType string `json:"-"`
}

const (
	resXMLType         = 0x0003
	resStringPoolType  = 0x0001
	resXMLStartElement = 0x0102
	flagUTF8StringPool = 1 << 8
	attrTypeReference  = 0x01
	attrTypeString     = 0x03
	attrTypeIntDec     = 0x10
	attrTypeIntHex     = 0x11
	maxManifestBytes   = 8 << 20
	maxArscBytes       = 32 << 20
	maxIconBytes       = 2 << 20
)

type manifestRaw struct {
	PackageName     string
	VersionName     string
	VersionCode     int
	AppLabelRaw     string
	AppLabelResID   uint32
	AppIconRaw      string
	AppIconResID    uint32
	AppRoundIconRaw string
	AppRoundIconID  uint32
}

// ParseFile 从磁盘 .apk 文件解析元信息(包名、版本、应用名称、Logo 图标)
func ParseFile(path string) (*Meta, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	return parseZip(&zr.Reader)
}

// ParseReaderAt 从 ReaderAt 解析 .apk 元信息
func ParseReaderAt(r io.ReaderAt, size int64) (*Meta, error) {
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, err
	}
	return parseZip(zr)
}

func readZipEntry(f *zip.File, maxBytes int64) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, errors.New("apkmeta: entry exceeds limit")
	}
	return data, nil
}

func parseZip(zr *zip.Reader) (*Meta, error) {
	fileMap := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		fileMap[f.Name] = f
	}

	mf, ok := fileMap["AndroidManifest.xml"]
	if !ok {
		return nil, errors.New("apkmeta: AndroidManifest.xml not found in apk")
	}
	manifestData, err := readZipEntry(mf, maxManifestBytes)
	if err != nil {
		return nil, err
	}
	raw, err := parseBinaryManifestRaw(manifestData)
	if err != nil {
		return nil, err
	}

	meta := &Meta{
		PackageName: raw.PackageName,
		VersionName: raw.VersionName,
		VersionCode: raw.VersionCode,
		AppName:     strings.TrimSpace(raw.AppLabelRaw),
	}

	var resTable *arscTable
	if af, ok := fileMap["resources.arsc"]; ok {
		if arscData, err := readZipEntry(af, maxArscBytes); err == nil {
			if tbl, err := parseARSC(arscData); err == nil {
				resTable = tbl
			}
		}
	}

	// 解析应用名称(若 AndroidManifest 里的 android:label 是 @0x7f... 资源引用)
	if meta.AppName == "" && raw.AppLabelResID != 0 && resTable != nil {
		meta.AppName = strings.TrimSpace(resTable.resolveString(raw.AppLabelResID))
	}

	// 解析图标路径: 优先直接路径, 其次 resources.arsc 里的 icon / roundIcon, 最后扫描 mipmap/drawable 高清位图
	iconCandidates := make([]string, 0, 8)
	if raw.AppIconRaw != "" {
		iconCandidates = append(iconCandidates, raw.AppIconRaw)
	}
	if raw.AppRoundIconRaw != "" {
		iconCandidates = append(iconCandidates, raw.AppRoundIconRaw)
	}
	if resTable != nil {
		if raw.AppIconResID != 0 {
			iconCandidates = append(iconCandidates, resTable.resolveCandidates(raw.AppIconResID)...)
		}
		if raw.AppRoundIconID != 0 {
			iconCandidates = append(iconCandidates, resTable.resolveCandidates(raw.AppRoundIconID)...)
		}
	}

	bestIcon := pickBestIconEntry(iconCandidates, fileMap, resTable)
	if bestIcon == nil {
		bestIcon = fallbackScanIconEntry(zr.File)
	}
	if bestIcon != nil {
		if iconBytes, err := readZipEntry(bestIcon, maxIconBytes); err == nil && len(iconBytes) > 0 {
			mime := detectIconMime(bestIcon.Name, iconBytes)
			if mime != "" {
				meta.IconPath = bestIcon.Name
				meta.IconBytes = iconBytes
				meta.IconMimeType = mime
				meta.IconDataURL = "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(iconBytes)
			}
		}
	}

	return meta, nil
}

func isBitmapIconPath(p string) bool {
	ext := strings.ToLower(path.Ext(p))
	return ext == ".png" || ext == ".webp" || ext == ".jpg" || ext == ".jpeg"
}

func iconDensityScore(p string) int {
	low := strings.ToLower(p)
	score := 0
	switch {
	case strings.Contains(low, "xxxhdpi"):
		score += 600
	case strings.Contains(low, "xxhdpi"):
		score += 500
	case strings.Contains(low, "xhdpi"):
		score += 400
	case strings.Contains(low, "hdpi"):
		score += 300
	case strings.Contains(low, "mdpi"):
		score += 200
	case strings.Contains(low, "nodpi") || strings.Contains(low, "anydpi"):
		score += 350
	default:
		score += 250
	}
	if strings.HasSuffix(low, ".png") {
		score += 40
	}
	if strings.Contains(low, "foreground") {
		score -= 20
	}
	return score
}

func pickBestIconEntry(candidates []string, fileMap map[string]*zip.File, resTable *arscTable) *zip.File {
	var best *zip.File
	bestScore := -1
	xmlCandidates := make([]string, 0, 4)

	consider := func(p string) {
		p = strings.TrimPrefix(strings.TrimSpace(p), "/")
		if p == "" {
			return
		}
		f, ok := fileMap[p]
		if !ok || f.FileInfo().IsDir() {
			return
		}
		if strings.HasSuffix(strings.ToLower(p), ".xml") {
			xmlCandidates = append(xmlCandidates, p)
			return
		}
		if !isBitmapIconPath(p) {
			return
		}
		sc := iconDensityScore(p)*10000 + int(minUint64(f.UncompressedSize64, 9999))
		if sc > bestScore {
			bestScore = sc
			best = f
		}
	}

	for _, c := range candidates {
		consider(c)
	}
	if best != nil {
		return best
	}

	// 若主图标是指向 adaptive-icon XML (Android 8+), 尝试解析其 foreground 引用的 drawable 资源
	if resTable != nil {
		for _, xp := range xmlCandidates {
			f := fileMap[xp]
			if f == nil {
				continue
			}
			data, err := readZipEntry(f, 256<<10)
			if err != nil {
				continue
			}
			for _, refID := range extractAdaptiveIconDrawables(data) {
				for _, cand := range resTable.resolveCandidates(refID) {
					consider(cand)
				}
			}
		}
	}
	return best
}

func fallbackScanIconEntry(files []*zip.File) *zip.File {
	var best *zip.File
	bestScore := -1
	for _, f := range files {
		if f.FileInfo().IsDir() || !isBitmapIconPath(f.Name) {
			continue
		}
		low := strings.ToLower(f.Name)
		if !strings.HasPrefix(low, "res/") {
			continue
		}
		base := path.Base(low)
		if !strings.Contains(base, "ic_launcher") && !strings.Contains(base, "app_icon") && !strings.Contains(base, "logo") {
			continue
		}
		sc := iconDensityScore(f.Name)*10000 + int(minUint64(f.UncompressedSize64, 9999))
		if strings.Contains(base, "ic_launcher") {
			sc += 500000
		}
		if strings.Contains(base, "round") {
			sc -= 1000
		}
		if sc > bestScore {
			bestScore = sc
			best = f
		}
	}
	return best
}

func minUint64(a, b uint64) uint64 {
	if a < b {
		return a
	}
	return b
}

func detectIconMime(name string, data []byte) string {
	if len(data) >= 8 && data[0] == 0x89 && data[1] == 0x50 && data[2] == 0x4E && data[3] == 0x47 {
		return "image/png"
	}
	if len(data) >= 12 && string(data[0:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		return "image/webp"
	}
	if len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF {
		return "image/jpeg"
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	}
	return ""
}

// ParseBinaryManifest 解析 Android AXML 二进制清单的 <manifest> 与 <application> 核心属性
func ParseBinaryManifest(data []byte) (*Meta, error) {
	raw, err := parseBinaryManifestRaw(data)
	if err != nil {
		return nil, err
	}
	return &Meta{
		PackageName: raw.PackageName,
		VersionName: raw.VersionName,
		VersionCode: raw.VersionCode,
		AppName:     strings.TrimSpace(raw.AppLabelRaw),
	}, nil
}

func parseBinaryManifestRaw(data []byte) (*manifestRaw, error) {
	if len(data) < 8 {
		return nil, errors.New("apkmeta: manifest too short")
	}
	rootType := binary.LittleEndian.Uint16(data[0:2])
	rootHeaderSize := int(binary.LittleEndian.Uint16(data[2:4]))
	if rootType != resXMLType || rootHeaderSize < 8 || rootHeaderSize > len(data) {
		return nil, errors.New("apkmeta: invalid AXML header")
	}

	var stringsPool []string
	var raw manifestRaw
	foundManifest := false

	offset := rootHeaderSize
	for offset+8 <= len(data) {
		chunkType := binary.LittleEndian.Uint16(data[offset : offset+2])
		headerSize := int(binary.LittleEndian.Uint16(data[offset+2 : offset+4]))
		chunkSize := int(binary.LittleEndian.Uint32(data[offset+4 : offset+8]))
		if chunkSize < 8 || headerSize < 8 || offset+chunkSize > len(data) {
			break
		}
		chunk := data[offset : offset+chunkSize]

		switch chunkType {
		case resStringPoolType:
			pool, err := parseStringPool(chunk, headerSize)
			if err == nil {
				stringsPool = pool
			}
		case resXMLStartElement:
			elemName := readStartElementName(chunk, headerSize, stringsPool)
			switch elemName {
			case "manifest":
				parseManifestAttrs(chunk, headerSize, stringsPool, &raw)
				foundManifest = true
			case "application":
				parseApplicationAttrs(chunk, headerSize, stringsPool, &raw)
			}
		}

		offset += chunkSize
	}

	if !foundManifest {
		return nil, errors.New("apkmeta: <manifest> element not found")
	}
	return &raw, nil
}

// extractAdaptiveIconDrawables 从二进制 adaptive-icon XML 提取 <foreground>/<background> 的 @drawable 引用 ID
func extractAdaptiveIconDrawables(data []byte) []uint32 {
	if len(data) < 8 || binary.LittleEndian.Uint16(data[0:2]) != resXMLType {
		return nil
	}
	rootHeaderSize := int(binary.LittleEndian.Uint16(data[2:4]))
	if rootHeaderSize < 8 || rootHeaderSize > len(data) {
		return nil
	}
	var pool []string
	var ids []uint32
	offset := rootHeaderSize
	for offset+8 <= len(data) {
		chunkType := binary.LittleEndian.Uint16(data[offset : offset+2])
		headerSize := int(binary.LittleEndian.Uint16(data[offset+2 : offset+4]))
		chunkSize := int(binary.LittleEndian.Uint32(data[offset+4 : offset+8]))
		if chunkSize < 8 || headerSize < 8 || offset+chunkSize > len(data) {
			break
		}
		chunk := data[offset : offset+chunkSize]
		switch chunkType {
		case resStringPoolType:
			if p, err := parseStringPool(chunk, headerSize); err == nil {
				pool = p
			}
		case resXMLStartElement:
			elem := readStartElementName(chunk, headerSize, pool)
			if elem == "foreground" || elem == "background" {
				forEachAttr(chunk, headerSize, pool, func(attrName string, _ int32, dataType byte, dataVal uint32) {
					if attrName == "drawable" && dataType == attrTypeReference && dataVal != 0 {
						ids = append(ids, dataVal)
					}
				})
			}
		}
		offset += chunkSize
	}
	return ids
}

func parseStringPool(chunk []byte, headerSize int) ([]string, error) {
	if len(chunk) < 28 || headerSize < 28 || headerSize > len(chunk) {
		return nil, errors.New("apkmeta: string pool header too short")
	}
	stringCount := int(binary.LittleEndian.Uint32(chunk[8:12]))
	flags := binary.LittleEndian.Uint32(chunk[16:20])
	stringsStart := int(binary.LittleEndian.Uint32(chunk[20:24]))
	if stringCount < 0 || stringCount > 500000 || stringsStart < headerSize || stringsStart > len(chunk) {
		return nil, errors.New("apkmeta: invalid string pool bounds")
	}
	if headerSize+stringCount*4 > len(chunk) {
		return nil, errors.New("apkmeta: string offsets out of range")
	}

	isUTF8 := (flags & flagUTF8StringPool) != 0
	out := make([]string, stringCount)

	for i := 0; i < stringCount; i++ {
		relOff := int(binary.LittleEndian.Uint32(chunk[headerSize+i*4 : headerSize+i*4+4]))
		pos := stringsStart + relOff
		if pos < stringsStart || pos >= len(chunk) {
			continue
		}
		if isUTF8 {
			_, n1 := decodeUTF8Len(chunk[pos:])
			pos += n1
			if pos >= len(chunk) {
				continue
			}
			byteLen, n2 := decodeUTF8Len(chunk[pos:])
			pos += n2
			if pos+byteLen > len(chunk) {
				continue
			}
			out[i] = string(chunk[pos : pos+byteLen])
		} else {
			charLen, n := decodeUTF16Len(chunk[pos:])
			pos += n
			if pos+charLen*2 > len(chunk) {
				continue
			}
			u16 := make([]uint16, charLen)
			for j := 0; j < charLen; j++ {
				u16[j] = binary.LittleEndian.Uint16(chunk[pos+j*2 : pos+j*2+2])
			}
			out[i] = string(utf16.Decode(u16))
		}
	}
	return out, nil
}

func decodeUTF8Len(b []byte) (int, int) {
	if len(b) == 0 {
		return 0, 0
	}
	v := int(b[0])
	if (v & 0x80) == 0 {
		return v, 1
	}
	if len(b) < 2 {
		return 0, 1
	}
	return ((v & 0x7F) << 8) | int(b[1]), 2
}

func decodeUTF16Len(b []byte) (int, int) {
	if len(b) < 2 {
		return 0, len(b)
	}
	v := int(binary.LittleEndian.Uint16(b[0:2]))
	if (v & 0x8000) == 0 {
		return v, 2
	}
	if len(b) < 4 {
		return 0, 2
	}
	lo := int(binary.LittleEndian.Uint16(b[2:4]))
	return ((v & 0x7FFF) << 16) | lo, 4
}

func getPoolString(pool []string, idx int32) string {
	if idx < 0 || int(idx) >= len(pool) {
		return ""
	}
	return pool[idx]
}

func readStartElementName(chunk []byte, headerSize int, pool []string) string {
	if headerSize+20 > len(chunk) {
		return ""
	}
	ext := chunk[headerSize:]
	nameIdx := int32(binary.LittleEndian.Uint32(ext[4:8]))
	return getPoolString(pool, nameIdx)
}

func forEachAttr(chunk []byte, headerSize int, pool []string, fn func(attrName string, rawValIdx int32, dataType byte, dataVal uint32)) {
	if headerSize+20 > len(chunk) {
		return
	}
	ext := chunk[headerSize:]
	attrStart := int(binary.LittleEndian.Uint16(ext[8:10]))
	attrSize := int(binary.LittleEndian.Uint16(ext[10:12]))
	attrCount := int(binary.LittleEndian.Uint16(ext[12:14]))
	if attrSize < 20 {
		attrSize = 20
	}
	base := headerSize + attrStart
	for i := 0; i < attrCount; i++ {
		pos := base + i*attrSize
		if pos+20 > len(chunk) {
			break
		}
		a := chunk[pos : pos+20]
		attrName := getPoolString(pool, int32(binary.LittleEndian.Uint32(a[4:8])))
		rawValIdx := int32(binary.LittleEndian.Uint32(a[8:12]))
		dataType := a[15]
		dataVal := binary.LittleEndian.Uint32(a[16:20])
		fn(attrName, rawValIdx, dataType, dataVal)
	}
}

func parseManifestAttrs(chunk []byte, headerSize int, pool []string, raw *manifestRaw) {
	forEachAttr(chunk, headerSize, pool, func(attrName string, rawValIdx int32, dataType byte, dataVal uint32) {
		switch attrName {
		case "package":
			if s := getPoolString(pool, rawValIdx); s != "" {
				raw.PackageName = s
			} else if dataType == attrTypeString {
				raw.PackageName = getPoolString(pool, int32(dataVal))
			}
		case "versionName":
			if s := getPoolString(pool, rawValIdx); s != "" {
				raw.VersionName = s
			} else if dataType == attrTypeString {
				raw.VersionName = getPoolString(pool, int32(dataVal))
			}
		case "versionCode":
			if dataType == attrTypeIntDec || dataType == attrTypeIntHex {
				raw.VersionCode = int(int32(dataVal))
			} else if s := getPoolString(pool, rawValIdx); s != "" {
				if v, err := strconv.Atoi(s); err == nil {
					raw.VersionCode = v
				}
			}
		}
	})
}

func parseApplicationAttrs(chunk []byte, headerSize int, pool []string, raw *manifestRaw) {
	forEachAttr(chunk, headerSize, pool, func(attrName string, rawValIdx int32, dataType byte, dataVal uint32) {
		switch attrName {
		case "label":
			if dataType == attrTypeReference && dataVal != 0 {
				raw.AppLabelResID = dataVal
			} else if s := getPoolString(pool, rawValIdx); s != "" {
				raw.AppLabelRaw = s
			} else if dataType == attrTypeString {
				raw.AppLabelRaw = getPoolString(pool, int32(dataVal))
			}
		case "icon":
			if dataType == attrTypeReference && dataVal != 0 {
				raw.AppIconResID = dataVal
			} else if s := getPoolString(pool, rawValIdx); s != "" {
				raw.AppIconRaw = s
			} else if dataType == attrTypeString {
				raw.AppIconRaw = getPoolString(pool, int32(dataVal))
			}
		case "roundIcon":
			if dataType == attrTypeReference && dataVal != 0 {
				raw.AppRoundIconID = dataVal
			} else if s := getPoolString(pool, rawValIdx); s != "" {
				raw.AppRoundIconRaw = s
			} else if dataType == attrTypeString {
				raw.AppRoundIconRaw = getPoolString(pool, int32(dataVal))
			}
		}
	})
}
