package blocklist

import (
	"time"

	"demosite-api/model"
)

// CheckResult 同步检查的结果
type CheckResult struct {
	Blocked bool
	Entry   *model.IpBlocklist // 命中条目
}

// Observation 一次请求的观察事件,喂给 detector
type Observation struct {
	IP        string
	ShortCode string
	LinkFound bool // 短码是否真实存在
	CloakHit  bool // 本次是否被 cloak 拦截
}

// Config 黑名单总配置(存 platform_configs 的 'blocklist' category)
type Config struct {
	Enabled       bool       `json:"enabled"`         // 总开关
	Mode          string     `json:"mode"`            // loose / medium / strict / custom
	Detectors     Detectors  `json:"detectors"`       // 自动检测器配置
	UpdatedAt     time.Time  `json:"updated_at"`
}

// Detectors 各检测器的阈值与时长
type Detectors struct {
	RateLimit  DetectorRule `json:"rate_limit"`
	Scanner    DetectorRule `json:"scanner"`
	Spam404    DetectorRule `json:"spam_404"`
	CloakAbuse DetectorRule `json:"cloak_abuse"`
}

// DetectorRule 单个检测器的可调参数
type DetectorRule struct {
	Enabled       bool `json:"enabled"`
	Threshold     int  `json:"threshold"`     // 触发阈值
	WindowSeconds int  `json:"window_seconds"` // 滑动窗口长度(秒)
	BanSeconds    int  `json:"ban_seconds"`   // 封禁时长(秒);0 = 永久
}
