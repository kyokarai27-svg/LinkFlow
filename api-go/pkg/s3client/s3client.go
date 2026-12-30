package s3client

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const emptyPayloadSHA256 = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

// Config S3 兼容对象存储连接配置(AWS S3 / Cloudflare R2 / 阿里云 OSS / MinIO)
type Config struct {
	Endpoint      string
	Region        string
	Bucket        string
	AccessKey     string
	SecretKey     string
	Prefix        string
	PathStyle     bool
	PresignTTLSec int
	PublicBaseURL string
}

// Client 零三方依赖的 AWS SigV4 S3 兼容客户端
type Client struct {
	cfg        Config
	httpClient *http.Client
	nowFn      func() time.Time
}

// New 创建 S3 客户端(参数校验通过后返回)
func New(cfg Config) (*Client, error) {
	cfg.Endpoint = strings.TrimRight(strings.TrimSpace(cfg.Endpoint), "/")
	cfg.Bucket = strings.TrimSpace(cfg.Bucket)
	cfg.Region = strings.TrimSpace(cfg.Region)
	cfg.AccessKey = strings.TrimSpace(cfg.AccessKey)
	cfg.SecretKey = strings.TrimSpace(cfg.SecretKey)
	cfg.Prefix = strings.Trim(strings.TrimSpace(cfg.Prefix), "/")
	cfg.PublicBaseURL = strings.TrimRight(strings.TrimSpace(cfg.PublicBaseURL), "/")

	if cfg.Endpoint == "" || cfg.Bucket == "" || cfg.AccessKey == "" || cfg.SecretKey == "" {
		return nil, errors.New("s3client: endpoint, bucket, access_key, secret_key are required")
	}
	if !strings.HasPrefix(cfg.Endpoint, "http://") && !strings.HasPrefix(cfg.Endpoint, "https://") {
		cfg.Endpoint = "https://" + cfg.Endpoint
	}
	if _, err := url.Parse(cfg.Endpoint); err != nil {
		return nil, fmt.Errorf("s3client: invalid endpoint: %w", err)
	}
	if cfg.Region == "" {
		cfg.Region = "auto"
	}
	return &Client{
		cfg: cfg,
		httpClient: &http.Client{
			Timeout: 5 * time.Minute,
		},
		nowFn: time.Now,
	}, nil
}

func (c *Client) Config() Config { return c.cfg }

// BuildObjectKey 拼接带前缀的规范对象键
func (c *Client) BuildObjectKey(rel string) string {
	rel = strings.TrimLeft(strings.ReplaceAll(rel, "\\", "/"), "/")
	if c.cfg.Prefix == "" {
		return rel
	}
	return c.cfg.Prefix + "/" + rel
}

func (c *Client) now() time.Time {
	if c.nowFn != nil {
		return c.nowFn().UTC()
	}
	return time.Now().UTC()
}

func (c *Client) buildEndpointAndPath(objectKey string) (scheme, host, canonicalURI string, err error) {
	u, err := url.Parse(c.cfg.Endpoint)
	if err != nil {
		return "", "", "", err
	}
	scheme = u.Scheme
	host = u.Host
	basePath := strings.TrimRight(u.Path, "/")

	key := strings.TrimLeft(objectKey, "/")
	if c.cfg.PathStyle {
		rawPath := basePath + "/" + c.cfg.Bucket
		if key != "" {
			rawPath += "/" + key
		}
		canonicalURI = encodeS3Path(rawPath)
	} else {
		host = c.cfg.Bucket + "." + host
		rawPath := basePath + "/" + key
		if key == "" {
			rawPath = basePath + "/"
		}
		canonicalURI = encodeS3Path(rawPath)
	}
	return scheme, host, canonicalURI, nil
}

// HeadBucket 检查存储桶连通性与密钥权限
func (c *Client) HeadBucket(ctx context.Context) error {
	scheme, host, uri, err := c.buildEndpointAndPath("")
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, scheme+"://"+host+uri, nil)
	if err != nil {
		return err
	}
	c.signRequest(req, host, uri, "", emptyPayloadSHA256)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	return fmt.Errorf("s3 HEAD bucket failed: HTTP %d", resp.StatusCode)
}

// PutObject 流式上传对象到 S3(需提供内容大小与十六进制 SHA-256)
func (c *Client) PutObject(ctx context.Context, objectKey string, body io.Reader, size int64, contentType, sha256Hex string) error {
	scheme, host, uri, err := c.buildEndpointAndPath(objectKey)
	if err != nil {
		return err
	}
	if sha256Hex == "" {
		sha256Hex = "UNSIGNED-PAYLOAD"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, scheme+"://"+host+uri, body)
	if err != nil {
		return err
	}
	req.ContentLength = size
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	c.signRequest(req, host, uri, "", sha256Hex)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	return fmt.Errorf("s3 PUT %s failed: HTTP %d: %s", objectKey, resp.StatusCode, strings.TrimSpace(string(errBody)))
}

// DeleteObject 删除对象(404 视为成功)
func (c *Client) DeleteObject(ctx context.Context, objectKey string) error {
	scheme, host, uri, err := c.buildEndpointAndPath(objectKey)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, scheme+"://"+host+uri, nil)
	if err != nil {
		return err
	}
	c.signRequest(req, host, uri, "", emptyPayloadSHA256)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound || (resp.StatusCode >= 200 && resp.StatusCode < 300) {
		return nil
	}
	return fmt.Errorf("s3 DELETE %s failed: HTTP %d", objectKey, resp.StatusCode)
}

// PresignGetURL 生成有时效的 SigV4 预签名下载链接(若配置了公开 CDN 域名且 PresignTTLSec<=0 则直接返回 CDN 直链)
func (c *Client) PresignGetURL(objectKey, downloadFileName string, ttl time.Duration) (string, error) {
	if c.cfg.PublicBaseURL != "" && c.cfg.PresignTTLSec <= 0 {
		return c.cfg.PublicBaseURL + encodeS3Path("/"+strings.TrimLeft(objectKey, "/")), nil
	}
	if ttl <= 0 {
		sec := c.cfg.PresignTTLSec
		if sec <= 0 {
			sec = 300
		}
		ttl = time.Duration(sec) * time.Second
	}
	expiresSec := int(ttl.Seconds())
	if expiresSec < 1 {
		expiresSec = 60
	}
	if expiresSec > 604800 {
		expiresSec = 604800
	}

	scheme, host, uri, err := c.buildEndpointAndPath(objectKey)
	if err != nil {
		return "", err
	}

	now := c.now()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")
	scope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, c.cfg.Region)

	q := map[string]string{
		"X-Amz-Algorithm":     "AWS4-HMAC-SHA256",
		"X-Amz-Credential":    c.cfg.AccessKey + "/" + scope,
		"X-Amz-Date":          amzDate,
		"X-Amz-Expires":       strconv.Itoa(expiresSec),
		"X-Amz-SignedHeaders": "host",
	}
	if downloadFileName != "" {
		q["response-content-disposition"] = BuildContentDisposition(downloadFileName)
	}

	canonicalQuery := buildCanonicalQuery(q)
	canonicalHeaders := "host:" + host + "\n"
	canonicalRequest := strings.Join([]string{
		http.MethodGet,
		uri,
		canonicalQuery,
		canonicalHeaders,
		"host",
		"UNSIGNED-PAYLOAD",
	}, "\n")

	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		sha256HexString(canonicalRequest),
	}, "\n")

	sig := hex.EncodeToString(hmacSHA256(deriveSigningKey(c.cfg.SecretKey, dateStamp, c.cfg.Region, "s3"), stringToSign))
	return fmt.Sprintf("%s://%s%s?%s&X-Amz-Signature=%s", scheme, host, uri, canonicalQuery, sig), nil
}

func (c *Client) signRequest(req *http.Request, host, canonicalURI, canonicalQuery, payloadHash string) {
	now := c.now()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")
	scope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, c.cfg.Region)

	req.Host = host
	req.Header.Set("X-Amz-Date", amzDate)
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)

	signedHeaders := "host;x-amz-content-sha256;x-amz-date"
	canonicalHeaders := "host:" + host + "\n" +
		"x-amz-content-sha256:" + payloadHash + "\n" +
		"x-amz-date:" + amzDate + "\n"

	canonicalRequest := strings.Join([]string{
		req.Method,
		canonicalURI,
		canonicalQuery,
		canonicalHeaders,
		signedHeaders,
		payloadHash,
	}, "\n")

	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		sha256HexString(canonicalRequest),
	}, "\n")

	sig := hex.EncodeToString(hmacSHA256(deriveSigningKey(c.cfg.SecretKey, dateStamp, c.cfg.Region, "s3"), stringToSign))
	req.Header.Set("Authorization", fmt.Sprintf(
		"AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		c.cfg.AccessKey, scope, signedHeaders, sig,
	))
}

func deriveSigningKey(secret, dateStamp, region, service string) []byte {
	kDate := hmacSHA256([]byte("AWS4"+secret), dateStamp)
	kRegion := hmacSHA256(kDate, region)
	kService := hmacSHA256(kRegion, service)
	return hmacSHA256(kService, "aws4_request")
}

func hmacSHA256(key []byte, data string) []byte {
	m := hmac.New(sha256.New, key)
	_, _ = m.Write([]byte(data))
	return m.Sum(nil)
}

func sha256HexString(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func encodeS3Path(p string) string {
	if p == "" {
		return "/"
	}
	parts := strings.Split(p, "/")
	for i, seg := range parts {
		parts[i] = awsURIEncode(seg)
	}
	out := strings.Join(parts, "/")
	if !strings.HasPrefix(out, "/") {
		out = "/" + out
	}
	return out
}

func buildCanonicalQuery(params map[string]string) string {
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, awsURIEncode(k)+"="+awsURIEncode(params[k]))
	}
	return strings.Join(parts, "&")
}

// BuildContentDisposition 构造严格符合 RFC 6266 / RFC 5987 的纯 ASCII Content-Disposition 值:
// filename="..." 仅保留可打印 ASCII(防 S3/R2/OSS 因中文头报 HTTP 400),
// 含非 ASCII 字符时附加 filename*=UTF-8”<percent-encoded> 让浏览器准确还原中文原名。
func BuildContentDisposition(name string) string {
	cleaned := strings.NewReplacer(`"`, "", `\`, "", "\r", "", "\n", "").Replace(strings.TrimSpace(name))
	if cleaned == "" {
		cleaned = "download"
	}
	var asciiBuf strings.Builder
	hasNonASCII := false
	for i := 0; i < len(cleaned); i++ {
		b := cleaned[i]
		if b >= 0x20 && b <= 0x7E && b != ';' {
			asciiBuf.WriteByte(b)
		} else {
			hasNonASCII = true
			asciiBuf.WriteByte('_')
		}
	}
	asciiName := strings.Trim(asciiBuf.String(), " ")
	if asciiName == "" || strings.Trim(asciiName, "_") == "" {
		asciiName = "download"
	}
	if !hasNonASCII {
		return fmt.Sprintf(`attachment; filename="%s"`, asciiName)
	}
	return fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, asciiName, awsURIEncode(cleaned))
}

// awsURIEncode 按 AWS SigV4 规范编码(仅保留 RFC3986 unreserved 字符)
func awsURIEncode(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
			c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			b.WriteString(fmt.Sprintf("%%%02X", c))
		}
	}
	return b.String()
}

// === 包级单例 ===

var (
	defaultMu     sync.RWMutex
	defaultClient *Client
)

func SetDefault(c *Client) {
	defaultMu.Lock()
	defaultClient = c
	defaultMu.Unlock()
}

func Default() *Client {
	defaultMu.RLock()
	c := defaultClient
	defaultMu.RUnlock()
	return c
}
