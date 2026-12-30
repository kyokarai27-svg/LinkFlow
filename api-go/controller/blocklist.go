package controller

import (
	"net"
	"strings"
	"time"

	"demosite-api/database"
	"demosite-api/model"
	"demosite-api/pkg/blocklist"
	"demosite-api/pkg/platformcfg"
	"demosite-api/pkg/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type BlocklistController struct {
	DB    *gorm.DB
	Store *platformcfg.Store
}

// === 列表 ===

// GetList 列表(支持按 reason 筛选 + 关键词搜索)
// kind=block 返回非 whitelist 条目,kind=allow 返回 whitelist 条目
func (ctl *BlocklistController) GetList(c *gin.Context) {
	page, pageSize, offset := pageParams(c, 30)
	kind := c.Query("kind") // block | allow
	reason := c.Query("reason")
	keyword := c.Query("keyword")

	q := ctl.DB.Model(&model.IpBlocklist{})
	switch kind {
	case "allow":
		q = q.Where("reason = ?", model.BlockReasonWhitelist)
	case "block":
		q = q.Where("reason <> ?", model.BlockReasonWhitelist)
	}
	if reason != "" && reason != "all" {
		q = q.Where("reason = ?", reason)
	}
	if keyword != "" {
		kw := "%" + keyword + "%"
		q = q.Where("ip LIKE ? OR notes LIKE ? OR asn LIKE ?", kw, kw, kw)
	}

	var total int64
	if failDB(c, "统计黑名单总数", q.Count(&total).Error) {
		return
	}

	var list []model.IpBlocklist
	if failDB(c, "查询黑名单列表", q.Order("id DESC").
		Offset(offset).
		Limit(pageSize).
		Find(&list).Error) {
		return
	}

	response.Success(c, gin.H{
		"list":      list,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

// === 添加 ===

// Create 添加单条或批量条目(支持每行一个 IP/CIDR)
func (ctl *BlocklistController) Create(c *gin.Context) {
	var req struct {
		IPs       []string `json:"ips" binding:"required"`
		Reason    string   `json:"reason"`
		ExpiresIn int      `json:"expires_in"` // 秒;0 = 永久
		Notes     string   `json:"notes"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请输入 IP")
		return
	}
	if req.Reason == "" {
		req.Reason = model.BlockReasonManual
	}

	var expiresAt *time.Time
	if req.ExpiresIn > 0 {
		t := time.Now().Add(time.Duration(req.ExpiresIn) * time.Second)
		expiresAt = &t
	}

	created := 0
	skipped := 0
	for _, raw := range req.IPs {
		ip := strings.TrimSpace(raw)
		if ip == "" {
			continue
		}
		isCIDR := strings.Contains(ip, "/")
		// 校验
		if isCIDR {
			if _, _, err := net.ParseCIDR(ip); err != nil {
				skipped++
				continue
			}
		} else {
			if net.ParseIP(ip) == nil {
				skipped++
				continue
			}
		}
		// 去重(同 IP + 同 reason)
		var exists int64
		if failDB(c, "检查黑名单条目是否重复", ctl.DB.Model(&model.IpBlocklist{}).
			Where("ip = ? AND reason = ?", ip, req.Reason).Count(&exists).Error) {
			return
		}
		if exists > 0 {
			skipped++
			continue
		}
		entry := model.IpBlocklist{
			IP:        ip,
			IsCIDR:    isCIDR,
			Reason:    req.Reason,
			Source:    "admin",
			ExpiresAt: expiresAt,
			Notes:     req.Notes,
			CreatedBy: getAdminName(c),
		}
		if err := ctl.DB.Create(&entry).Error; err == nil {
			created++
		}
	}

	// 重载内存索引
	if bl := blocklist.Default(); bl != nil {
		_ = bl.Reload()
	}

	response.Success(c, gin.H{
		"created": created,
		"skipped": skipped,
	})
}

// Update 更新条目(notes、过期时间)
func (ctl *BlocklistController) Update(c *gin.Context) {
	id := c.Param("id")
	var entry model.IpBlocklist
	if ctl.DB.First(&entry, id).Error != nil {
		response.Fail(c, 404, "条目不存在")
		return
	}
	var req struct {
		Notes     *string `json:"notes"`
		ExpiresIn *int    `json:"expires_in"` // 0 = 永久;-1 不变
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	updates := map[string]interface{}{}
	if req.Notes != nil {
		updates["notes"] = *req.Notes
	}
	if req.ExpiresIn != nil {
		if *req.ExpiresIn <= 0 {
			updates["expires_at"] = nil
		} else {
			t := time.Now().Add(time.Duration(*req.ExpiresIn) * time.Second)
			updates["expires_at"] = t
		}
	}
	if len(updates) > 0 {
		if failDB(c, "更新黑名单条目", ctl.DB.Model(&entry).Updates(updates).Error) {
			return
		}
		if bl := blocklist.Default(); bl != nil {
			_ = bl.Reload()
		}
	}
	if failDB(c, "回读黑名单条目", ctl.DB.First(&entry, id).Error) {
		return
	}
	response.Success(c, entry)
}

// Delete 删除单条
func (ctl *BlocklistController) Delete(c *gin.Context) {
	id := c.Param("id")
	if err := ctl.DB.Delete(&model.IpBlocklist{}, id).Error; err != nil {
		response.Fail(c, 500, "删除失败")
		return
	}
	if bl := blocklist.Default(); bl != nil {
		_ = bl.Reload()
	}
	response.SuccessMsg(c, "已删除")
}

// BulkDelete 批量删除
func (ctl *BlocklistController) BulkDelete(c *gin.Context) {
	var req struct {
		IDs []uint `json:"ids" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	if len(req.IDs) == 0 {
		response.SuccessMsg(c, "无需删除")
		return
	}
	if failDB(c, "批量删除黑名单条目", ctl.DB.Where("id IN ?", req.IDs).
		Delete(&model.IpBlocklist{}).Error) {
		return
	}
	if bl := blocklist.Default(); bl != nil {
		_ = bl.Reload()
	}
	response.SuccessMsg(c, "已删除")
}

// === 配置 ===

// GetConfig 读取黑名单总配置(预设模式 + 各检测器阈值)
func (ctl *BlocklistController) GetConfig(c *gin.Context) {
	cfg := blocklist.DefaultConfig()
	_ = ctl.Store.GetJSON("blocklist", &cfg)

	// 顺便统计当前条目分布
	var total, blockCount, allowCount int64
	var e dbErrs
	e.add("统计黑名单条目总数", ctl.DB.Model(&model.IpBlocklist{}).Count(&total).Error)
	e.add("统计白名单条目数", ctl.DB.Model(&model.IpBlocklist{}).
		Where("reason = ?", model.BlockReasonWhitelist).Count(&allowCount).Error)
	if e.fail(c) {
		return
	}
	blockCount = total - allowCount

	// 按 reason 统计
	type row struct {
		Reason string
		Cnt    int64
	}
	var rows []row
	ctl.DB.Model(&model.IpBlocklist{}).
		Select("reason, COUNT(*) as cnt").
		Group("reason").
		Scan(&rows)
	byReason := make(map[string]int64)
	for _, r := range rows {
		byReason[r.Reason] = r.Cnt
	}

	response.Success(c, gin.H{
		"config":       cfg,
		"presets":      gin.H{
			"loose":  blocklist.PresetLoose,
			"medium": blocklist.PresetMedium,
			"strict": blocklist.PresetStrict,
		},
		"stats": gin.H{
			"total":       total,
			"block_count": blockCount,
			"allow_count": allowCount,
			"by_reason":   byReason,
		},
	})
}

// SaveConfig 保存配置 + 热应用
func (ctl *BlocklistController) SaveConfig(c *gin.Context) {
	var req blocklist.Config
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	// 选了预设就直接覆盖检测器
	if req.Mode == blocklist.ModeLoose || req.Mode == blocklist.ModeMedium || req.Mode == blocklist.ModeStrict {
		req.Detectors = blocklist.PresetByName(req.Mode)
	}
	req.UpdatedAt = time.Now()
	if err := ctl.Store.SetJSON("blocklist", req); err != nil {
		response.Fail(c, 500, "保存失败: "+err.Error())
		return
	}
	if bl := blocklist.Default(); bl != nil {
		bl.SetConfig(req)
	}
	response.Success(c, req)
}

// === 辅助 ===

func getAdminName(c *gin.Context) string {
	if v, ok := c.Get("admin_username"); ok {
		if name, ok2 := v.(string); ok2 {
			return name
		}
	}
	return "unknown"
}

// 编译期消费 database 引用避免 unused
var _ = database.DB
