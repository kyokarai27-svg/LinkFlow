package s3client

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// TestPresignOfficialAWSSigV4Vector 使用 AWS 官方文档 SigV4 Query Auth 黄金向量
// (https://docs.aws.amazon.com/AmazonS3/latest/API/sigv4-query-string-auth.html)
// 验证签名推导、Canonical Request、Query 排序与最终 HMAC-SHA256 签名逐字符一致。
// 任意篡改密钥派生、scope、headers、URI 编码或算法都会导致本断言直接变红。
func TestPresignOfficialAWSSigV4Vector(t *testing.T) {
	cli, err := New(Config{
		Endpoint:      "https://s3.amazonaws.com",
		Region:        "us-east-1",
		Bucket:        "examplebucket",
		AccessKey:     "AKIAIOSFODNN7EXAMPLE",
		SecretKey:     "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY",
		PathStyle:     false, // virtual-hosted: examplebucket.s3.amazonaws.com
		PresignTTLSec: 86400,
	})
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	cli.nowFn = func() time.Time { return time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC) }

	got, err := cli.PresignGetURL("test.txt", "", 86400*time.Second)
	if err != nil {
		t.Fatalf("PresignGetURL failed: %v", err)
	}
	u, err := url.Parse(got)
	if err != nil {
		t.Fatalf("invalid url: %v", err)
	}
	if u.Host != "examplebucket.s3.amazonaws.com" || u.Path != "/test.txt" {
		t.Fatalf("unexpected host/path: %s %s", u.Host, u.Path)
	}
	const wantOfficialSig = "aeeed9bbccd4d02ee5c0109b86d86835f995330da4c265957d157751f604d404"
	if sig := u.Query().Get("X-Amz-Signature"); sig != wantOfficialSig {
		t.Fatalf("official AWS SigV4 signature mismatch:\ngot:  %s\nwant: %s\nfull: %s", sig, wantOfficialSig, got)
	}
}

func TestPresignChineseFilenamePureASCIIDisposition(t *testing.T) {
	cli, err := New(Config{
		Endpoint:      "https://r2.example.com",
		Region:        "auto",
		Bucket:        "releases",
		AccessKey:     "AKIAEXAMPLE",
		SecretKey:     "SECRETKEYEXAMPLE",
		PathStyle:     true,
		PresignTTLSec: 300,
	})
	if err != nil {
		t.Fatal(err)
	}
	cli.nowFn = func() time.Time { return time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC) }

	signed, err := cli.PresignGetURL("packages/1/app.apk", "测试安装包 v2.1.apk", 300*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(signed)
	if err != nil {
		t.Fatal(err)
	}
	disp := u.Query().Get("response-content-disposition")
	for i := 0; i < len(disp); i++ {
		if disp[i] >= 0x80 {
			t.Fatalf("response-content-disposition must be pure ASCII to avoid S3/R2/OSS HTTP 400, got: %q", disp)
		}
	}
	if !strings.Contains(disp, "filename*=UTF-8''%E6%B5%8B%E8%AF%95") {
		t.Fatalf("expected RFC 5987 UTF-8 filename* parameter, got: %q", disp)
	}
}

func TestHeaderAuthExactSignatureAndCRUD(t *testing.T) {
	var gotAuth, gotDate, gotHash, gotMethod, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotDate = r.Header.Get("X-Amz-Date")
		gotHash = r.Header.Get("X-Amz-Content-Sha256")
		gotMethod = r.Method
		gotPath = r.URL.Path
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	cli, err := New(Config{
		Endpoint:      srv.URL,
		Region:        "us-east-1",
		Bucket:        "releases",
		AccessKey:     "AKIAIOSFODNN7EXAMPLE",
		SecretKey:     "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY",
		Prefix:        "packages",
		PathStyle:     true,
		PresignTTLSec: 300,
	})
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	cli.nowFn = func() time.Time { return time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC) }

	// 1. HeadBucket
	if err := cli.HeadBucket(context.Background()); err != nil {
		t.Fatalf("HeadBucket failed: %v", err)
	}
	if gotMethod != http.MethodHead || gotPath != "/releases" || gotDate != "20261224T120000Z" || gotHash != emptyPayloadSHA256 {
		t.Fatalf("unexpected HEAD request: method=%s path=%s date=%s hash=%s", gotMethod, gotPath, gotDate, gotHash)
	}
	if !strings.Contains(gotAuth, "Credential=AKIAIOSFODNN7EXAMPLE/20261224/us-east-1/s3/aws4_request, SignedHeaders=host;x-amz-content-sha256;x-amz-date, Signature=") {
		t.Fatalf("unexpected HEAD Authorization header: %s", gotAuth)
	}

	// 2. PutObject: assert exact signature computed independently with RFC-known host/canonical format
	payload := []byte("apk-bytes-content")
	sum := sha256.Sum256(payload)
	sumHex := hex.EncodeToString(sum[:])
	key := cli.BuildObjectKey("1/app.apk")
	if err := cli.PutObject(context.Background(), key, bytes.NewReader(payload), int64(len(payload)), "application/vnd.android.package-archive", sumHex); err != nil {
		t.Fatalf("PutObject failed: %v", err)
	}
	if gotMethod != http.MethodPut || gotPath != "/releases/packages/1/app.apk" || gotHash != sumHex {
		t.Fatalf("unexpected PUT: %s %s %s", gotMethod, gotPath, gotHash)
	}
	// Independently verify PutObject Authorization signature against AWS SigV4 spec
	srvURL, _ := url.Parse(srv.URL)
	wantCanon := "PUT\n/releases/packages/1/app.apk\n\nhost:" + srvURL.Host + "\nx-amz-content-sha256:" + sumHex + "\nx-amz-date:20261224T120000Z\n\nhost;x-amz-content-sha256;x-amz-date\n" + sumHex
	canonSum := sha256.Sum256([]byte(wantCanon))
	wantSTS := "AWS4-HMAC-SHA256\n20261224T120000Z\n20261224/us-east-1/s3/aws4_request\n" + hex.EncodeToString(canonSum[:])
	wantSig := hex.EncodeToString(hmacSHA256(deriveSigningKey("wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY", "20261224", "us-east-1", "s3"), wantSTS))
	if !strings.HasSuffix(gotAuth, "Signature="+wantSig) {
		t.Fatalf("PUT signature mismatch:\ngot:  %s\nwant: ...Signature=%s", gotAuth, wantSig)
	}

	// 3. DeleteObject
	if err := cli.DeleteObject(context.Background(), key); err != nil {
		t.Fatalf("DeleteObject failed: %v", err)
	}
	if gotMethod != http.MethodDelete || gotHash != emptyPayloadSHA256 {
		t.Fatalf("expected DELETE with empty payload hash, got %s %s", gotMethod, gotHash)
	}
}
