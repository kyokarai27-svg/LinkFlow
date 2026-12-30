package middleware

import (
	"net/http"
	"strings"

	"demosite-api/pkg/clientip"
	"demosite-api/pkg/cnblock"

	"github.com/gin-gonic/gin"
)

// IsReservedConsoleSegment 判断单段路径是否为前端 SPA 控制台/公开壳保留段（大小写不敏感）。
// 与 router.Setup / RedirectController.Handle / 短码创建守卫共用唯一真相源，
// 防止 /:code 抢先截获 /login、/dashboard、/home、/install 等路径。
func IsReservedConsoleSegment(seg string) bool {
	switch strings.ToLower(strings.TrimSpace(seg)) {
	case "login", "dashboard", "overview", "links", "packages",
		"visitors", "analytics", "pixels", "conversions",
		"cloak", "blocklist", "isp", "devices", "settings",
		"install", "home", "website", "screen":
		return true
	}
	return false
}

// IsReservedShortCode 判断短码是否与系统或控制台保留路径冲突。
func IsReservedShortCode(code string) bool {
	low := strings.ToLower(strings.TrimSpace(code))
	if low == "" {
		return true
	}
	if IsReservedConsoleSegment(low) {
		return true
	}
	switch low {
	case "api", "assets", "d", "s", "p", "go", "health", "index.html", "favicon.ico", "robots.txt", "pixel.js":
		return true
	}
	return false
}

// isAdminOrConsolePath 判断是否为控制台管理接口或前端控制台静态壳路径。
// 按生产运维策略，仅封锁公开业务入口（短链分流器 /:code、安装包分发 /d/*、像素采集 /api/c/* /p/* /pixel.js、
// 公开数据大屏 /api/screen/*），放行控制台登录、管理 API 与前端静态资源，避免国内运维人员被锁死。
func isAdminOrConsolePath(path string) bool {
	if path == "/" || path == "/index.html" || path == "/api/health" {
		return true
	}
	if path == "/api/admin" || strings.HasPrefix(path, "/api/admin/") {
		return true
	}
	if path == "/api/install" || strings.HasPrefix(path, "/api/install/") {
		return true
	}
	if strings.HasPrefix(path, "/assets/") {
		return true
	}
	if strings.HasPrefix(path, "/") && !strings.Contains(path[1:], "/") && IsReservedConsoleSegment(path[1:]) {
		return true
	}
	switch path {
	case "/favicon.ico", "/favicon.png", "/favicon.svg",
		"/favicon-32.png", "/favicon-64.png",
		"/logo.svg", "/logo-icon.png", "/wordmark-demosite.svg",
		"/apple-touch-icon.png", "/icon-192.png", "/icon-512.png":
		return true
	}
	return false
}

// BlockMainlandChina 公开业务入口中国大陆 IP 根级封锁中间件。
// 覆盖短链分流器(/:code)、安装包分发(/d/*)、像素采集(/api/c/*, /p/*, /pixel.js)、
// 公开数据大屏(/api/screen/*)；豁免 /api/admin/* 控制台与静态资源，以及本地回环/私网地址。
func BlockMainlandChina() gin.HandlerFunc {
	return func(c *gin.Context) {
		path := c.Request.URL.Path
		if isAdminOrConsolePath(path) {
			c.Next()
			return
		}
		ip := clientip.Get(c)
		if cnblock.IsMainlandChinaRequest(ip, clientip.TrustedCFCountry(c)) {
			if strings.HasPrefix(path, "/api/") || strings.HasSuffix(path, ".json") {
				c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
					"code":    http.StatusForbidden,
					"message": "Service unavailable in your region",
				})
				return
			}
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
		c.Next()
	}
}
