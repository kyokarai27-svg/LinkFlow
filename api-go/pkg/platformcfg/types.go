package platformcfg

// GeoIPConfig IP 分析平台配置(DB 存储的 JSON 结构)
type GeoIPConfig struct {
	Enabled   bool     `json:"enabled"`
	Strategy  string   `json:"strategy"`  // roundrobin | priority
	Providers []string `json:"providers"` // 按顺序启用的 provider 列表
	L1TTL     int      `json:"l1_ttl"`    // 秒
	L1Size    int      `json:"l1_size"`
	L2TTL     int      `json:"l2_ttl"`  // 秒
	Timeout   int      `json:"timeout"` // 毫秒

	// Provider keys(按 provider 名称存储)
	Keys map[string]string `json:"keys"`
}

// DefaultGeoIPConfig 返回内置默认配置
func DefaultGeoIPConfig() GeoIPConfig {
	return GeoIPConfig{
		Enabled:  true,
		Strategy: "roundrobin",
		Providers: []string{
			"bigdatacloud", "ipinfo.io", "ipapi.co", "ipbase",
			"db-ip", "iplocate", "ip2location",
			"ip-api", "geojs", "ipwho.is", "freeipapi",
		},
		L1TTL:   86400,   // 24 小时
		L1Size:  100000,  // 10 万条
		L2TTL:   1296000, // 15 天
		Timeout: 2000,    // 单源超时 2 秒
		Keys:    map[string]string{},
	}
}

// Key 常量
const (
	KeyBigDataCloud  = "bigdatacloud"
	KeyIPAPIPro      = "ip-api-pro"
	KeyIPAPICo       = "ipapi.co"
	KeyIPInfo        = "ipinfo.io"
	KeyIPGeolocation = "ipgeolocation.io"
	KeyIPLocate      = "iplocate"
	KeyIP2Location   = "ip2location"
	KeyIPBase        = "ipbase"
)

// AIConfig AI 分析平台配置(OpenAI 兼容)
type AIConfig struct {
	Enabled     bool    `json:"enabled"`
	Preset      string  `json:"preset"` // openai | deepseek | kimi | qwen | glm | custom
	BaseURL     string  `json:"base_url"`
	APIKey      string  `json:"api_key"`
	Model       string  `json:"model"`
	Temperature float64 `json:"temperature"`
	MaxTokens   int     `json:"max_tokens"`
	Timeout     int     `json:"timeout"` // 秒
}

// DefaultAIConfig 返回内置默认配置(禁用状态,需用户手动开启并填密钥)
func DefaultAIConfig() AIConfig {
	return AIConfig{
		Enabled:     false,
		Preset:      "deepseek",
		BaseURL:     "https://api.deepseek.com/v1",
		Model:       "deepseek-chat",
		Temperature: 0.2,
		MaxTokens:   2000,
		Timeout:     30,
	}
}

// AIPreset AI provider 预设信息
type AIPreset struct {
	Name    string `json:"name"`
	BaseURL string `json:"base_url"`
	Model   string `json:"model"`
	DocURL  string `json:"doc_url"`
}

// AIPresets 支持的预设列表(前端下拉菜单用)
var AIPresets = map[string]AIPreset{
	"openai": {
		Name:    "OpenAI",
		BaseURL: "https://api.openai.com/v1",
		Model:   "gpt-4o-mini",
		DocURL:  "https://platform.openai.com/api-keys",
	},
	"deepseek": {
		Name:    "DeepSeek",
		BaseURL: "https://api.deepseek.com/v1",
		Model:   "deepseek-chat",
		DocURL:  "https://platform.deepseek.com/api_keys",
	},
	"kimi": {
		Name:    "Moonshot (Kimi)",
		BaseURL: "https://api.moonshot.cn/v1",
		Model:   "moonshot-v1-8k",
		DocURL:  "https://platform.moonshot.cn/console/api-keys",
	},
	"qwen": {
		Name:    "通义千问 (Qwen)",
		BaseURL: "https://dashscope.aliyuncs.com/compatible-mode/v1",
		Model:   "qwen-turbo",
		DocURL:  "https://dashscope.console.aliyun.com/apiKey",
	},
	"glm": {
		Name:    "智谱 GLM",
		BaseURL: "https://open.bigmodel.cn/api/paas/v4",
		Model:   "glm-4-flash",
		DocURL:  "https://open.bigmodel.cn/usercenter/apikeys",
	},
	"zhipu": {
		Name:    "智谱 GLM",
		BaseURL: "https://open.bigmodel.cn/api/paas/v4",
		Model:   "glm-4-flash",
	},
	"ollama": {
		Name:    "Ollama (本地)",
		BaseURL: "http://127.0.0.1:11434/v1",
		Model:   "qwen2.5",
	},
	"custom": {
		Name: "自定义",
	},
}

// StorageConfig 安装包对象存储配置(S3 / Cloudflare R2 / 阿里云 OSS / MinIO 通用)
type StorageConfig struct {
	Driver        string `json:"driver"`          // local | s3
	Endpoint      string `json:"endpoint"`        // e.g. https://<acct>.r2.cloudflarestorage.com 或 https://oss-cn-hangzhou.aliyuncs.com
	Region        string `json:"region"`          // e.g. auto / us-east-1 / oss-cn-hangzhou
	Bucket        string `json:"bucket"`          // 存储桶名
	AccessKey     string `json:"access_key"`      // Access Key ID
	SecretKey     string `json:"secret_key"`      // Secret Access Key
	Prefix        string `json:"prefix"`          // 对象键前缀,默认 packages
	PathStyle     bool   `json:"path_style"`      // true=endpoint/bucket/key (R2/MinIO); false=bucket.endpoint/key (OSS/S3)
	PresignTTLSec int    `json:"presign_ttl_sec"` // 预签名 URL 有效期(秒),默认 300; <=0 且配置了 PublicBaseURL 时走公开 CDN 直链
	PublicBaseURL string `json:"public_base_url"` // 可选公开 CDN 域名(如 https://dl.example.com)
}

// DefaultStorageConfig 默认本地存储
func DefaultStorageConfig() StorageConfig {
	return StorageConfig{
		Driver:        "local",
		Region:        "auto",
		Prefix:        "packages",
		PathStyle:     true,
		PresignTTLSec: 300,
	}
}
