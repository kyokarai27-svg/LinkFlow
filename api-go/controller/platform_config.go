package controller

import (
	"context"
	"fmt"
	"strings"
	"time"

	"demosite-api/database"
	"demosite-api/pkg/aiclient"
	"demosite-api/pkg/clientip"
	"demosite-api/pkg/geoip"
	"demosite-api/pkg/platformcfg"
	"demosite-api/pkg/response"
	"demosite-api/pkg/s3client"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// PlatformConfigController IP 分析平台 + AI 分析平台配置
type PlatformConfigController struct {
	DB    *gorm.DB
	Store *platformcfg.Store
}

// === GeoIP ===

// GetGeoIPConfig 读取 GeoIP 配置(密钥脱敏)
func (ctl *PlatformConfigController) GetGeoIPConfig(c *gin.Context) {
	cfg := platformcfg.DefaultGeoIPConfig()
	_ = ctl.Store.GetJSON("geoip", &cfg)

	// 密钥脱敏副本
	maskedKeys := make(map[string]string, len(cfg.Keys))
	for k, v := range cfg.Keys {
		maskedKeys[k] = maskToken(v)
	}
	cfg.Keys = maskedKeys

	// provider 元信息,用于前端渲染开关面板
	mgr := geoip.Default()
	response.Success(c, gin.H{
		"config":              cfg,
		"available_providers": availableProviders(),
		"active_providers":    mgr.Providers(),
		"strategy_active":     mgr.Strategy(),
		"failures":            mgr.Failures(),
		"circuits":            mgr.CircuitStatus(),
		"cache":               mgr.CacheStats(),
		"quota":               mgr.QuotaSnapshot(c.Request.Context()),
	})
}

// SaveGeoIPConfig 保存 GeoIP 配置并热重载 Manager
func (ctl *PlatformConfigController) SaveGeoIPConfig(c *gin.Context) {
	var req platformcfg.GeoIPConfig
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数错误")
		return
	}

	// 合并未修改的密钥(前端传回脱敏占位时保留旧值)
	old := platformcfg.DefaultGeoIPConfig()
	_ = ctl.Store.GetJSON("geoip", &old)
	if req.Keys == nil {
		req.Keys = map[string]string{}
	}
	for k, v := range req.Keys {
		if containsMask(v) {
			req.Keys[k] = old.Keys[k]
		}
	}

	// 默认值兜底(与 DefaultGeoIPConfig 保持一致)
	if req.Strategy == "" {
		req.Strategy = "roundrobin"
	}
	if req.L1TTL <= 0 {
		req.L1TTL = 86400
	}
	if req.L1Size <= 0 {
		req.L1Size = 100000
	}
	if req.L2TTL <= 0 {
		req.L2TTL = 1296000
	}
	if req.Timeout <= 0 {
		req.Timeout = 3000
	}

	if err := ctl.Store.SetJSON("geoip", req); err != nil {
		response.Fail(c, 500, "保存失败: "+err.Error())
		return
	}

	// 热重载
	ReloadGeoIPManager(req)

	response.SuccessMsg(c, "保存成功")
}

// ResetGeoIPCircuit 手动复位 GeoIP 熔断器(provider 为空时复位全部)
// POST /api/admin/system/geoip/circuit/reset
func (ctl *PlatformConfigController) ResetGeoIPCircuit(c *gin.Context) {
	var req struct {
		Provider string `json:"provider"`
	}
	_ = c.ShouldBindJSON(&req)
	mgr := geoip.Default()
	count := mgr.ResetCircuit(req.Provider)
	response.Success(c, gin.H{
		"reset_count": count,
		"circuits":    mgr.CircuitStatus(),
	})
}

// TestGeoIP 测试查询单个 IP
func (ctl *PlatformConfigController) TestGeoIPConfig(c *gin.Context) {
	ip := c.Query("ip")
	if ip == "" {
		ip = c.ClientIP()
	}
	info, err := geoip.Default().Lookup(ip)
	if err != nil {
		response.Fail(c, 500, fmt.Sprintf("查询失败: %v", err))
		return
	}
	response.Success(c, info)
}

// === AI ===

// GetAIConfig 读取 AI 配置(密钥脱敏)
func (ctl *PlatformConfigController) GetAIConfig(c *gin.Context) {
	cfg := platformcfg.DefaultAIConfig()
	_ = ctl.Store.GetJSON("ai", &cfg)
	cfg.APIKey = maskToken(cfg.APIKey)

	// 前端渲染预设列表
	presets := make([]gin.H, 0, len(platformcfg.AIPresets))
	for key, p := range platformcfg.AIPresets {
		presets = append(presets, gin.H{
			"key":      key,
			"name":     p.Name,
			"base_url": p.BaseURL,
			"model":    p.Model,
			"doc_url":  p.DocURL,
		})
	}

	configured := aiclient.Default() != nil

	response.Success(c, gin.H{
		"config":     cfg,
		"presets":    presets,
		"configured": configured,
	})
}

// SaveAIConfig 保存 AI 配置并热重载全局客户端
func (ctl *PlatformConfigController) SaveAIConfig(c *gin.Context) {
	var req platformcfg.AIConfig
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请求参数错误")
		return
	}

	old := platformcfg.DefaultAIConfig()
	_ = ctl.Store.GetJSON("ai", &old)
	if containsMask(req.APIKey) {
		req.APIKey = old.APIKey
	}

	if req.BaseURL == "" {
		response.BadRequest(c, "BaseURL 不能为空")
		return
	}
	if req.Model == "" {
		response.BadRequest(c, "Model 不能为空")
		return
	}
	if req.Temperature < 0 {
		req.Temperature = 0
	}
	if req.MaxTokens <= 0 {
		req.MaxTokens = 2000
	}
	if req.Timeout <= 0 {
		req.Timeout = 30
	}

	if err := ctl.Store.SetJSON("ai", req); err != nil {
		response.Fail(c, 500, "保存失败: "+err.Error())
		return
	}

	ReloadAIClient(req)

	response.SuccessMsg(c, "保存成功")
}

// TestAIConfig 用传入的配置(或已保存配置)ping 一下 AI
func (ctl *PlatformConfigController) TestAIConfig(c *gin.Context) {
	var req platformcfg.AIConfig
	if err := c.ShouldBindJSON(&req); err != nil {
		// 允许空 body,用已保存配置测
		cfg := platformcfg.DefaultAIConfig()
		if err := ctl.Store.GetJSON("ai", &cfg); err != nil {
			response.Fail(c, 400, "请先保存配置")
			return
		}
		req = cfg
	}

	// 若 api_key 是脱敏占位则用已保存的真实值
	if containsMask(req.APIKey) {
		old := platformcfg.DefaultAIConfig()
		_ = ctl.Store.GetJSON("ai", &old)
		req.APIKey = old.APIKey
	}

	client := aiclient.New(aiclient.Config{
		BaseURL:     req.BaseURL,
		APIKey:      req.APIKey,
		Model:       req.Model,
		Temperature: req.Temperature,
		MaxTokens:   req.MaxTokens,
		Timeout:     time.Duration(req.Timeout) * time.Second,
	})

	ctx, cancel := context.WithTimeout(c.Request.Context(), time.Duration(req.Timeout+2)*time.Second)
	defer cancel()

	reply, err := client.Chat(ctx, []aiclient.Message{
		{Role: "system", Content: "You are a connection test bot. Reply with exactly 'pong'."},
		{Role: "user", Content: "ping"},
	}, &aiclient.ChatOptions{MaxTokens: intPtrLocal(20)})

	if err != nil {
		response.Fail(c, 500, "测试失败: "+err.Error())
		return
	}
	response.Success(c, gin.H{
		"ok":    true,
		"reply": reply,
		"model": req.Model,
	})
}

func intPtrLocal(i int) *int { return &i }

// === 启动/保存后的热重载辅助函数(包级,供 main.go 直接调用) ===

// ReloadGeoIPManager 根据最新 GeoIP 配置重建 Manager 并挂到 geoip.Default()
func ReloadGeoIPManager(cfg platformcfg.GeoIPConfig) {
	if !cfg.Enabled {
		geoip.SetDefault(geoip.NewManager(geoip.Options{Disabled: true}))
		return
	}
	geoip.SetDefault(geoip.BuildManager(geoip.ChainConfig{
		Providers:        cfg.Providers,
		Strategy:         cfg.Strategy,
		L1TTL:            time.Duration(cfg.L1TTL) * time.Second,
		L1Size:           cfg.L1Size,
		L2TTL:            time.Duration(cfg.L2TTL) * time.Second,
		Timeout:          time.Duration(cfg.Timeout) * time.Millisecond,
		BigDataCloudKey:  cfg.Keys[platformcfg.KeyBigDataCloud],
		IPAPIProKey:      cfg.Keys[platformcfg.KeyIPAPIPro],
		IPAPICoKey:       cfg.Keys[platformcfg.KeyIPAPICo],
		IPInfoToken:      cfg.Keys[platformcfg.KeyIPInfo],
		IPGeolocationKey: cfg.Keys[platformcfg.KeyIPGeolocation],
		IPLocateKey:      cfg.Keys[platformcfg.KeyIPLocate],
		IP2LocationKey:   cfg.Keys[platformcfg.KeyIP2Location],
		IPBaseKey:        cfg.Keys[platformcfg.KeyIPBase],
		Redis:            database.Redis,
		DB:               database.DB,
	}))
}

// ReloadAIClient 根据最新 AI 配置重建全局客户端
func ReloadAIClient(cfg platformcfg.AIConfig) {
	if !cfg.Enabled || cfg.BaseURL == "" || cfg.Model == "" {
		aiclient.SetDefault(nil)
		return
	}
	aiclient.SetDefault(aiclient.New(aiclient.Config{
		BaseURL:     cfg.BaseURL,
		APIKey:      cfg.APIKey,
		Model:       cfg.Model,
		Temperature: cfg.Temperature,
		MaxTokens:   cfg.MaxTokens,
		Timeout:     time.Duration(cfg.Timeout) * time.Second,
	}))
}

// availableProviders 返回所有支持的 provider 及其元信息
func availableProviders() []gin.H {
	return []gin.H{
		{"key": "bigdatacloud", "name": "BigDataCloud", "quota": "10k/月", "needs_key": true, "key_name": platformcfg.KeyBigDataCloud, "site": "https://www.bigdatacloud.com/"},
		{"key": "ipinfo.io", "name": "IPInfo", "quota": "50k/月", "needs_key": true, "key_name": platformcfg.KeyIPInfo, "site": "https://ipinfo.io/"},
		{"key": "ipapi.co", "name": "ipapi.co", "quota": "30k/月", "needs_key": false, "key_name": platformcfg.KeyIPAPICo, "site": "https://ipapi.co/"},
		{"key": "ipbase", "name": "ipbase.com", "quota": "10k/月", "needs_key": true, "key_name": platformcfg.KeyIPBase, "site": "https://ipbase.com/"},
		{"key": "db-ip", "name": "DB-IP", "quota": "1k/天(免费)", "needs_key": false, "site": "https://db-ip.com/"},
		{"key": "iplocate", "name": "IPLocate", "quota": "1k/天(免费)", "needs_key": false, "key_name": platformcfg.KeyIPLocate, "site": "https://www.iplocate.io/"},
		{"key": "ip2location", "name": "IP2Location.io", "quota": "500/天 ~ 30k/月", "needs_key": false, "key_name": platformcfg.KeyIP2Location, "site": "https://www.ip2location.io/"},
		{"key": "ipgeolocation.io", "name": "IPGeolocation.io", "quota": "1k/天", "needs_key": true, "key_name": platformcfg.KeyIPGeolocation, "site": "https://ipgeolocation.io/"},
		{"key": "ip-api", "name": "ip-api.com", "quota": "无限(45/min)", "needs_key": false, "site": "https://ip-api.com/"},
		{"key": "geojs", "name": "GeoJS", "quota": "无限", "needs_key": false, "site": "https://www.geojs.io/"},
		{"key": "ipwho.is", "name": "ipwho.is", "quota": "无限", "needs_key": false, "site": "https://ipwho.is/"},
		{"key": "freeipapi", "name": "FreeIPAPI", "quota": "无限", "needs_key": false, "site": "https://freeipapi.com/"},
	}
}

// === 网络与代理配置 ===

// networkConfig DB 持久化结构
type networkConfig struct {
	Mode string `json:"mode"` // auto / cloudflare / akamai / nginx / direct
}

// GetNetworkConfig 读取真实 IP 检测器当前配置
// 同时返回当前请求实际识别到的 IP,方便管理员实时看效果
func (ctl *PlatformConfigController) GetNetworkConfig(c *gin.Context) {
	cfg := networkConfig{Mode: string(clientip.ModeAuto)}
	_ = ctl.Store.GetJSON("network", &cfg)

	// 当前 detector 的实际 mode 可能与 DB 不一致(env override 时)
	current := ""
	if d := clientip.Default(); d != nil {
		current = string(d.Mode())
	}

	response.Success(c, gin.H{
		"config":   cfg,
		"current":  current,
		"resolved": clientip.Get(c), // 用当前模式解析这次请求的 IP,实时反馈
		"headers": gin.H{
			"cf_connecting_ip": c.GetHeader("CF-Connecting-IP"),
			"true_client_ip":   c.GetHeader("True-Client-IP"),
			"x_real_ip":        c.GetHeader("X-Real-IP"),
			"x_forwarded_for":  c.GetHeader("X-Forwarded-For"),
			"remote_addr":      c.Request.RemoteAddr,
		},
		"modes": []gin.H{
			{"value": "auto", "label": "自动检测"},
			{"value": "cloudflare", "label": "Cloudflare"},
			{"value": "akamai", "label": "Akamai"},
			{"value": "nginx", "label": "Nginx / 反代"},
			{"value": "direct", "label": "直连(无代理)"},
		},
	})
}

// SaveNetworkConfig 保存并热更新 detector
func (ctl *PlatformConfigController) SaveNetworkConfig(c *gin.Context) {
	var req networkConfig
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	mode := clientip.Mode(req.Mode)
	switch mode {
	case clientip.ModeAuto, clientip.ModeCloudflare, clientip.ModeAkamai, clientip.ModeNginx, clientip.ModeDirect:
		// ok
	default:
		response.BadRequest(c, "无效的 mode")
		return
	}
	if err := ctl.Store.SetJSON("network", req); err != nil {
		response.Fail(c, 500, "保存失败: "+err.Error())
		return
	}
	// 热更新
	if d := clientip.Default(); d != nil {
		d.SetMode(mode)
	}
	response.Success(c, gin.H{"mode": mode})
}

// === 对象存储配置 (S3 / Cloudflare R2 / 阿里云 OSS / MinIO) ===

// ReloadStorageClient 根据最新对象存储配置重建全局 S3 客户端
func ReloadStorageClient(cfg platformcfg.StorageConfig) {
	if cfg.Driver != "s3" {
		s3client.SetDefault(nil)
		return
	}
	cli, err := s3client.New(s3client.Config{
		Endpoint:      cfg.Endpoint,
		Region:        cfg.Region,
		Bucket:        cfg.Bucket,
		AccessKey:     cfg.AccessKey,
		SecretKey:     cfg.SecretKey,
		Prefix:        cfg.Prefix,
		PathStyle:     cfg.PathStyle,
		PresignTTLSec: cfg.PresignTTLSec,
		PublicBaseURL: cfg.PublicBaseURL,
	})
	if err != nil {
		s3client.SetDefault(nil)
		return
	}
	s3client.SetDefault(cli)
}

// GetStorageConfig 读取对象存储配置(密钥脱敏)
// GET /api/admin/system/storage/config
func (ctl *PlatformConfigController) GetStorageConfig(c *gin.Context) {
	cfg := platformcfg.DefaultStorageConfig()
	_ = ctl.Store.GetJSON("storage", &cfg)

	masked := cfg
	masked.SecretKey = maskToken(cfg.SecretKey)

	response.Success(c, gin.H{
		"config":   masked,
		"s3_ready": s3client.Default() != nil,
	})
}

// resolveStorageSecret 在收到脱敏占位 secret_key 时,仅当 Endpoint 与 AccessKey 均未变更才允许复用已保存密钥,
// 防止修改 Endpoint 指向任意主机时将已存真实密钥签名外发(SSRF/密钥泄露防护)。
func resolveStorageSecret(req, old platformcfg.StorageConfig) (string, bool) {
	if !containsMask(req.SecretKey) {
		return req.SecretKey, true
	}
	sameEndpoint := strings.TrimRight(strings.TrimSpace(req.Endpoint), "/") == strings.TrimRight(strings.TrimSpace(old.Endpoint), "/")
	sameAK := strings.TrimSpace(req.AccessKey) == strings.TrimSpace(old.AccessKey)
	if !sameEndpoint || !sameAK || old.SecretKey == "" {
		return "", false
	}
	return old.SecretKey, true
}

// SaveStorageConfig 保存对象存储配置并热重载 S3 客户端
// PUT /api/admin/system/storage/config
func (ctl *PlatformConfigController) SaveStorageConfig(c *gin.Context) {
	var req platformcfg.StorageConfig
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	if req.Driver != "s3" {
		req.Driver = "local"
	}

	old := platformcfg.DefaultStorageConfig()
	_ = ctl.Store.GetJSON("storage", &old)
	if req.Driver == "s3" {
		secret, ok := resolveStorageSecret(req, old)
		if !ok {
			response.BadRequest(c, "修改 Endpoint 或 Access Key 时请重新输入完整的 Secret Key")
			return
		}
		req.SecretKey = secret
	} else if containsMask(req.SecretKey) {
		req.SecretKey = old.SecretKey
	}
	if req.Region == "" {
		req.Region = "auto"
	}
	if req.Prefix == "" {
		req.Prefix = "packages"
	}
	if req.PresignTTLSec < 0 {
		req.PresignTTLSec = 0
	}

	if req.Driver == "s3" {
		if _, err := s3client.New(s3client.Config{
			Endpoint:      req.Endpoint,
			Region:        req.Region,
			Bucket:        req.Bucket,
			AccessKey:     req.AccessKey,
			SecretKey:     req.SecretKey,
			Prefix:        req.Prefix,
			PathStyle:     req.PathStyle,
			PresignTTLSec: req.PresignTTLSec,
			PublicBaseURL: req.PublicBaseURL,
		}); err != nil {
			response.BadRequest(c, "S3 配置不完整: 请填写 Endpoint、Bucket、Access Key 与 Secret Key")
			return
		}
	}

	if err := ctl.Store.SetJSON("storage", req); err != nil {
		response.Fail(c, 500, "保存失败: "+err.Error())
		return
	}
	ReloadStorageClient(req)
	response.Success(c, gin.H{"s3_ready": s3client.Default() != nil})
}

// TestStorageConfig 测试 S3 / R2 / OSS 存储桶连通性(HEAD Bucket)
// POST /api/admin/system/storage/test
func (ctl *PlatformConfigController) TestStorageConfig(c *gin.Context) {
	var req platformcfg.StorageConfig
	if err := c.ShouldBindJSON(&req); err != nil {
		cfg := platformcfg.DefaultStorageConfig()
		_ = ctl.Store.GetJSON("storage", &cfg)
		req = cfg
	}
	if containsMask(req.SecretKey) {
		old := platformcfg.DefaultStorageConfig()
		_ = ctl.Store.GetJSON("storage", &old)
		secret, ok := resolveStorageSecret(req, old)
		if !ok {
			response.BadRequest(c, "修改 Endpoint 或 Access Key 时请重新输入完整的 Secret Key")
			return
		}
		req.SecretKey = secret
	}

	cli, err := s3client.New(s3client.Config{
		Endpoint:      req.Endpoint,
		Region:        req.Region,
		Bucket:        req.Bucket,
		AccessKey:     req.AccessKey,
		SecretKey:     req.SecretKey,
		Prefix:        req.Prefix,
		PathStyle:     req.PathStyle,
		PresignTTLSec: req.PresignTTLSec,
		PublicBaseURL: req.PublicBaseURL,
	})
	if err != nil {
		response.BadRequest(c, "请先填写完整的 S3 连接参数")
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	if err := cli.HeadBucket(ctx); err != nil {
		response.Fail(c, 500, "连接测试失败: "+err.Error())
		return
	}
	response.Success(c, gin.H{"ok": true, "bucket": req.Bucket})
}
