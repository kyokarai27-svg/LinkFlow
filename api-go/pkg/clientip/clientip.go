// Package clientip 解析真实访客 IP,支持自动检测 + 后台可调
//
// 设计:
//   - 一个全局 Detector 单例,承载当前的 mode 配置(可热更新)
//   - 一个 gin 中间件,在每个请求开始时把解析出的真实 IP 写到 context
//   - 一个 helper Get(c) 让 controller 拿真实 IP,不直接用 c.ClientIP()
package clientip

import (
	"net"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
)

// Mode 检测策略
type Mode string

const (
	// ModeAuto 自动检测:按优先级尝试 CF-Connecting-IP / True-Client-IP / X-Real-IP / X-Forwarded-For,
	// 都没有时回退到 TCP RemoteAddr。
	// 适合默认配置,无 CDN 也能工作。
	ModeAuto Mode = "auto"

	// ModeCloudflare 强制只读 CF-Connecting-IP,空则回退 TCP RemoteAddr
	ModeCloudflare Mode = "cloudflare"

	// ModeAkamai 强制读 True-Client-IP
	ModeAkamai Mode = "akamai"

	// ModeNginx 强制读 X-Real-IP / X-Forwarded-For 第一段
	ModeNginx Mode = "nginx"

	// ModeDirect 不读任何代理头,直接用 TCP RemoteAddr
	// 适合无任何代理的纯公网部署
	ModeDirect Mode = "direct"
)

// Detector 真实 IP 检测器
type Detector struct {
	mu   sync.RWMutex
	mode Mode
}

func New(mode Mode) *Detector {
	if mode == "" {
		mode = ModeAuto
	}
	return &Detector{mode: mode}
}

// Mode 返回当前模式
func (d *Detector) Mode() Mode {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.mode
}

// SetMode 热更新模式(后台保存配置时调用)
func (d *Detector) SetMode(mode Mode) {
	if mode == "" {
		mode = ModeAuto
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.mode = mode
}

// Resolve 解析真实 IP
func (d *Detector) Resolve(c *gin.Context) string {
	mode := d.Mode()

	switch mode {
	case ModeCloudflare:
		if ip := readIP(c.GetHeader("CF-Connecting-IP")); ip != "" {
			return ip
		}
	case ModeAkamai:
		if ip := readIP(c.GetHeader("True-Client-IP")); ip != "" {
			return ip
		}
	case ModeNginx:
		if ip := readIP(c.GetHeader("X-Real-IP")); ip != "" {
			return ip
		}
		if ip := firstXFF(c.GetHeader("X-Forwarded-For")); ip != "" {
			return ip
		}
	case ModeDirect:
		// 不读任何头,直接 RemoteAddr
	default: // ModeAuto
		// 按可信度从高到低尝试
		if ip := readIP(c.GetHeader("CF-Connecting-IP")); ip != "" {
			return ip
		}
		if ip := readIP(c.GetHeader("True-Client-IP")); ip != "" {
			return ip
		}
		if ip := readIP(c.GetHeader("X-Real-IP")); ip != "" {
			return ip
		}
		if ip := firstXFF(c.GetHeader("X-Forwarded-For")); ip != "" {
			return ip
		}
	}

	// 回退:gin 的 ClientIP(已经在 main.go 配了 trusted proxies,
	// 它会基于 RemoteAddr + trusted CIDRs 决定是否再读一次 XFF)
	return c.ClientIP()
}

// readIP 校验单 IP 字符串,空或非法返回 ""
func readIP(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if net.ParseIP(s) == nil {
		return ""
	}
	return s
}

// firstXFF 从 X-Forwarded-For 头取最左边的 IP
// 因为 XFF 是 chain 格式 "client, proxy1, proxy2",真实客户端在第一个
func firstXFF(header string) string {
	if header == "" {
		return ""
	}
	parts := strings.Split(header, ",")
	return readIP(parts[0])
}

// === gin 中间件 ===

const ctxKey = "__real_ip"

// Middleware 把检测出的真实 IP 写到 c.Set(__real_ip)
// 让 Get(c) 后续能 O(1) 取出
func (d *Detector) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		ip := d.Resolve(c)
		if ip != "" {
			c.Set(ctxKey, ip)
		}
		c.Next()
	}
}

// Get 在 controller 里取当前请求的真实 IP
//
// 优先从中间件设置的 context 取,没设置就用 gin 的 ClientIP 兜底。
// 所有 controller 应该用这个,不要直接用 c.ClientIP()
func Get(c *gin.Context) string {
	if v, ok := c.Get(ctxKey); ok {
		if s, ok := v.(string); ok && s != "" {
			return s
		}
	}
	return c.ClientIP()
}

// === 包级单例 ===

var (
	defaultDetector *Detector
	defaultOnce     sync.Once
)

// SetDefault 设置全局 Detector(main.go 启动时调用)
func SetDefault(d *Detector) {
	defaultDetector = d
}

// Default 返回全局 Detector
func Default() *Detector {
	defaultOnce.Do(func() {
		if defaultDetector == nil {
			defaultDetector = New(ModeAuto)
		}
	})
	return defaultDetector
}

// TrustedCFCountry 仅在全局真实 IP 检测器显式配置为 ModeCloudflare 时才信任 CF-IPCountry 边缘头,
// 防止非 Cloudflare 部署环境下客户端伪造 CF-IPCountry: CN 造成拒绝服务或错误地域判定。
func TrustedCFCountry(c *gin.Context) string {
	if c == nil || Default().Mode() != ModeCloudflare {
		return ""
	}
	return strings.TrimSpace(c.GetHeader("CF-IPCountry"))
}
