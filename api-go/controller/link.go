package controller

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"demosite-api/database"
	"demosite-api/middleware"
	"demosite-api/model"
	"demosite-api/pkg/clickbuffer"
	"demosite-api/pkg/linkcache"
	"demosite-api/pkg/linkcounter"
	"demosite-api/pkg/response"
	"demosite-api/pkg/rrcounter"
	"demosite-api/pkg/stickiness"
	"demosite-api/pkg/uvtracker"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// invalidateLinkCache 失效 linkcache(任何 link 写操作后调用)
func invalidateLinkCache(code string) {
	if c := linkcache.Default(); c != nil && code != "" {
		c.Invalidate(code)
	}
}

type LinkController struct {
	DB *gorm.DB
}

// TargetInput 创建/更新时单个目标的输入
//
// 更新场景:
//   - ID 非空 → 匹配既有 rule,按 diff 更新 URL/权重/标签/启用状态
//   - ID 为空 → 新增 rule
//   - 旧 rule 不在本次请求里 → 删除并清理该链接的粘性缓存
//
// IsActive 若为 nil,视为 true(兼容旧前端)。
type TargetInput struct {
	ID        *uint  `json:"id"`
	TargetUrl string `json:"target_url" binding:"required"`
	Weight    int    `json:"weight"`
	Label     string `json:"label"`
	IsActive  *bool  `json:"is_active"`
}

// LinkResponse 统一的链接响应体(含 targets 数组)
type LinkResponse struct {
	model.Link
	Targets []model.RoutingRule `json:"targets"`
}

// === 列表 / 读取 ===

// GetList 链接列表(包含 targets,支持 keyword / status / tag / cloak_group_id 筛选)
func (ctl *LinkController) GetList(c *gin.Context) {
	page, pageSize, offset := pageParams(c, 20)
	keyword := strings.TrimSpace(c.Query("keyword"))
	status := strings.TrimSpace(c.Query("status"))
	tag := strings.TrimSpace(c.Query("tag"))
	cloakGroupID := strings.TrimSpace(c.Query("cloak_group_id"))

	query := ctl.DB.Model(&model.Link{})

	if keyword != "" {
		kw := "%" + keyword + "%"
		// 同时命中 Link 自身字段(短码/原始链接/标题/备注)和任一 routing_rule.target_url
		// 用 EXISTS 子查询避免 JOIN 后 distinct,分页也更稳
		query = query.Where(
			"short_code LIKE ? OR original_url LIKE ? OR title LIKE ? OR notes LIKE ? "+
				"OR EXISTS (SELECT 1 FROM routing_rules WHERE routing_rules.link_id = links.id AND routing_rules.target_url LIKE ?)",
			kw, kw, kw, kw, kw,
		)
	}
	if status != "" && status != "all" {
		query = query.Where("status = ?", status)
	}
	if tag != "" && tag != "all" {
		encoded, _ := json.Marshal(tag)
		if ctl.DB.Dialector.Name() == "mysql" {
			query = query.Where("JSON_CONTAINS(tags, ?)", string(encoded))
		} else {
			query = query.Where("tags LIKE ?", "%"+string(encoded)+"%")
		}
	}
	if cloakGroupID != "" && cloakGroupID != "all" {
		if cloakGroupID == "none" {
			query = query.Where("cloak_group_id IS NULL")
		} else if gid, err := strconv.ParseUint(cloakGroupID, 10, 64); err == nil && gid > 0 {
			query = query.Where("cloak_group_id = ?", uint(gid))
		}
	}

	var total int64
	if failDB(c, "统计链接总数", query.Count(&total).Error) {
		return
	}

	var links []model.Link
	if failDB(c, "查询链接列表", query.Order("total_clicks DESC, id DESC").
		Offset(offset).Limit(pageSize).
		Find(&links).Error) {
		return
	}

	// 批量加载 targets
	list := make([]LinkResponse, 0, len(links))
	if len(links) > 0 {
		ids := make([]uint, 0, len(links))
		for _, l := range links {
			ids = append(ids, l.ID)
		}
		var rules []model.RoutingRule
		if failDB(c, "批量查询分流目标", ctl.DB.Where("link_id IN ?", ids).
			Order("id ASC").Find(&rules).Error) {
			return
		}
		byLink := make(map[uint][]model.RoutingRule, len(ids))
		for _, r := range rules {
			byLink[r.LinkID] = append(byLink[r.LinkID], r)
		}
		for _, l := range links {
			targets := byLink[l.ID]
			if targets == nil {
				targets = []model.RoutingRule{}
			}
			list = append(list, LinkResponse{Link: l, Targets: targets})
		}
	}

	response.Success(c, gin.H{
		"list":      list,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

// GetOne 获取单个链接详情
func (ctl *LinkController) GetOne(c *gin.Context) {
	id := c.Param("id")
	var link model.Link
	if err := ctl.DB.First(&link, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.Fail(c, 404, "链接不存在")
		} else {
			failDB(c, "查询链接详情", err)
		}
		return
	}
	var targets []model.RoutingRule
	if failDB(c, "查询链接分流目标", ctl.DB.Where("link_id = ?", link.ID).
		Order("id ASC").Find(&targets).Error) {
		return
	}
	if targets == nil {
		targets = []model.RoutingRule{}
	}
	response.Success(c, LinkResponse{Link: link, Targets: targets})
}

// === 创建 / 更新 ===

// CreateRequest 创建链接请求
type CreateRequest struct {
	ShortCode       string        `json:"short_code"`
	CustomCode      string        `json:"custom_code"` // 兼容旧字段
	Title           string        `json:"title"`
	Notes           string        `json:"notes"`
	Tags            []string      `json:"tags"`
	ExpiresAt       string        `json:"expires_at"`
	SplitMode       string        `json:"split_mode"`
	Targets         []TargetInput `json:"targets"`
	CloakGroupID    *uint         `json:"cloak_group_id"`
	PixelTaskID     *uint         `json:"pixel_task_id"`     // 可选绑定像素任务
	StickyEnabled   bool          `json:"sticky_enabled"`    // 同 IP 粘性分流
	IPHighPrecision *bool         `json:"ip_high_precision"` // IP 分析精度(nil=默认 true)
	// 兼容旧格式(单 URL)
	OriginalUrl string `json:"original_url"`
}

// Create 创建链接(支持 targets 数组 + 分流模式)
func (ctl *LinkController) Create(c *gin.Context) {
	var req CreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}

	targets, err := normalizeTargets(&req)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	shortCode := strings.TrimSpace(req.ShortCode)
	if shortCode == "" {
		shortCode = strings.TrimSpace(req.CustomCode)
	}
	if shortCode == "" {
		shortCode = generateShortCode()
	}
	if middleware.IsReservedShortCode(shortCode) {
		response.BadRequest(c, "短码与系统保留路径冲突，请更换其他短码")
		return
	}

	// 检查短码唯一
	// 这条 Count 的错误绝不能吞:失败时 exists 保持 0 会被当成"短码可用",
	// 于是插入重复短码 —— 两条链接抢同一个 /:code。
	var exists int64
	if failDB(c, "检查短码是否重复", ctl.DB.Model(&model.Link{}).
		Where("short_code = ?", shortCode).Count(&exists).Error) {
		return
	}
	if exists > 0 {
		response.Fail(c, 400, "短码已存在")
		return
	}

	// 分流模式
	splitMode := normalizeSplitMode(req.SplitMode)

	title := req.Title
	if title == "" {
		title = extractTitle(targets[0].TargetUrl)
	}

	link := model.Link{
		ShortCode:       shortCode,
		OriginalUrl:     targets[0].TargetUrl, // 兼容字段 = 第一个 target
		Title:           title,
		Notes:           req.Notes,
		Tags:            req.Tags,
		Status:          "active",
		SplitMode:       splitMode,
		CloakGroupID:    req.CloakGroupID,
		PixelTaskID:     req.PixelTaskID,
		StickyEnabled:   req.StickyEnabled,
		IPHighPrecision: req.IPHighPrecision == nil || *req.IPHighPrecision,
	}
	if req.ExpiresAt != "" {
		if t, err := parseTime(req.ExpiresAt); err == nil {
			link.ExpiresAt = &t
		}
	}

	// 事务:创建 link + targets
	tx := ctl.DB.Begin()
	if err := tx.Create(&link).Error; err != nil {
		tx.Rollback()
		response.Fail(c, 500, "创建失败: "+err.Error())
		return
	}
	rules := buildRoutingRules(link.ID, targets, splitMode)
	if err := tx.Create(&rules).Error; err != nil {
		tx.Rollback()
		response.Fail(c, 500, "创建目标失败: "+err.Error())
		return
	}
	tx.Commit()

	response.Success(c, LinkResponse{Link: link, Targets: rules})
}

// UpdateRequest 更新链接请求
type UpdateRequest struct {
	Title           *string       `json:"title"`
	Notes           *string       `json:"notes"`
	Tags            *[]string     `json:"tags"`
	ExpiresAt       *string       `json:"expires_at"`
	SplitMode       *string       `json:"split_mode"`
	Targets         []TargetInput `json:"targets"` // 非空时整体替换
	CloakGroupID    *uint         `json:"cloak_group_id"`
	UnbindCloak     bool          `json:"unbind_cloak"` // true 表示解绑斗篷分组
	PixelTaskID     *uint         `json:"pixel_task_id"`
	UnbindPixel     bool          `json:"unbind_pixel"`      // true 表示解绑像素任务
	StickyEnabled   *bool         `json:"sticky_enabled"`    // 同 IP 粘性分流
	IPHighPrecision *bool         `json:"ip_high_precision"` // IP 分析精度
}

// Update 更新链接(targets 非空时整体替换)
func (ctl *LinkController) Update(c *gin.Context) {
	id := c.Param("id")
	var link model.Link
	if ctl.DB.First(&link, id).Error != nil {
		response.Fail(c, 404, "链接不存在")
		return
	}

	var req UpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}

	updates := map[string]interface{}{}
	if req.Title != nil {
		updates["title"] = *req.Title
	}
	if req.Notes != nil {
		updates["notes"] = *req.Notes
	}
	if req.Tags != nil {
		updates["tags"] = model.StringArray(*req.Tags)
	}
	if req.ExpiresAt != nil {
		if *req.ExpiresAt == "" {
			updates["expires_at"] = nil
		} else if t, err := parseTime(*req.ExpiresAt); err == nil {
			updates["expires_at"] = t
		}
	}
	if req.UnbindCloak {
		updates["cloak_group_id"] = nil
	} else if req.CloakGroupID != nil {
		updates["cloak_group_id"] = *req.CloakGroupID
	}
	if req.UnbindPixel {
		updates["pixel_task_id"] = nil
		updates["conversions"] = 0
		updates["conversion_rate"] = 0
	} else if req.PixelTaskID != nil {
		updates["pixel_task_id"] = *req.PixelTaskID
	}
	if req.StickyEnabled != nil {
		updates["sticky_enabled"] = *req.StickyEnabled
	}
	if req.IPHighPrecision != nil {
		updates["ip_high_precision"] = *req.IPHighPrecision
	}

	// 处理 targets:按 id 做 diff(更新/新增/删除),避免全量替换丢 rule_id
	var normalized []TargetInput
	hasTargetChange := false
	if len(req.Targets) > 0 {
		fake := CreateRequest{Targets: req.Targets}
		var err error
		normalized, err = normalizeTargets(&fake)
		if err != nil {
			response.BadRequest(c, err.Error())
			return
		}
		hasTargetChange = true

		mode := link.SplitMode
		if req.SplitMode != nil && *req.SplitMode != "" {
			mode = *req.SplitMode
		}
		mode = normalizeSplitMode(mode)
		updates["split_mode"] = mode
		updates["original_url"] = normalized[0].TargetUrl
	} else if req.SplitMode != nil && *req.SplitMode != "" {
		updates["split_mode"] = normalizeSplitMode(*req.SplitMode)
	}

	tx := ctl.DB.Begin()
	if len(updates) > 0 {
		if err := tx.Model(&link).Updates(updates).Error; err != nil {
			tx.Rollback()
			response.Fail(c, 500, "更新失败: "+err.Error())
			return
		}
	}

	cacheDirty := false
	if hasTargetChange {
		// 加载既有规则
		var existing []model.RoutingRule
		if err := tx.Where("link_id = ?", link.ID).Find(&existing).Error; err != nil {
			tx.Rollback()
			failDB(c, "查询既有分流目标", err)
			return
		}
		existingByID := make(map[uint]*model.RoutingRule, len(existing))
		for i := range existing {
			existingByID[existing[i].ID] = &existing[i]
		}

		keptIDs := make(map[uint]struct{}, len(normalized))
		for _, t := range normalized {
			active := isActiveOrDefault(t.IsActive)
			if t.ID != nil && *t.ID != 0 {
				if old, ok := existingByID[*t.ID]; ok {
					keptIDs[*t.ID] = struct{}{}
					patch := map[string]interface{}{
						"target_url": t.TargetUrl,
						"label":      t.Label,
						"weight":     t.Weight,
						"is_active":  active,
					}
					// 关停或 URL 变更也会让现有粘性缓存变得可疑,需要清掉
					if old.TargetUrl != t.TargetUrl || old.IsActive != active {
						cacheDirty = true
					}
					if err := tx.Model(&model.RoutingRule{}).
						Where("id = ?", *t.ID).Updates(patch).Error; err != nil {
						tx.Rollback()
						response.Fail(c, 500, "更新目标失败: "+err.Error())
						return
					}
					continue
				}
			}
			// 新增
			newRule := model.RoutingRule{
				LinkID:    link.ID,
				TargetUrl: t.TargetUrl,
				Label:     t.Label,
				Weight:    t.Weight,
				IsActive:  active,
			}
			if newRule.Weight <= 0 {
				newRule.Weight = 1
			}
			if err := tx.Create(&newRule).Error; err != nil {
				tx.Rollback()
				response.Fail(c, 500, "创建目标失败: "+err.Error())
				return
			}
		}

		// 删除不在新列表里的既有规则
		for id := range existingByID {
			if _, kept := keptIDs[id]; !kept {
				if err := tx.Where("id = ?", id).Delete(&model.RoutingRule{}).Error; err != nil {
					tx.Rollback()
					response.Fail(c, 500, "删除目标失败: "+err.Error())
					return
				}
				cacheDirty = true
			}
		}
	}

	tx.Commit()

	// 目标有增删或启用状态变更 → 清掉该链接的粘性缓存,
	// 防止老 IP 被粘到已不可用的 rule 上
	if cacheDirty {
		stickiness.FlushLink(context.Background(), database.Redis, link.ID)
	}

	// 任何 link 字段或 targets 变化 → 失效 linkcache
	invalidateLinkCache(link.ShortCode)

	// 返回最新状态
	if failDB(c, "回读链接", ctl.DB.First(&link, id).Error) {
		return
	}
	var targets []model.RoutingRule
	if failDB(c, "回读分流目标", ctl.DB.Where("link_id = ?", link.ID).
		Order("id ASC").Find(&targets).Error) {
		return
	}
	if targets == nil {
		targets = []model.RoutingRule{}
	}
	response.Success(c, LinkResponse{Link: link, Targets: targets})
}

// linkMatchScope 按 link_id 或 short_code 匹配关联记录。
// short_code 在 links 表上有唯一索引,不会与其他在用链接冲突,同时能清理同短码历史残留。
func linkMatchScope(q *gorm.DB, linkID uint, shortCode string) *gorm.DB {
	if shortCode != "" {
		return q.Where("link_id = ? OR short_code = ?", linkID, shortCode)
	}
	return q.Where("link_id = ?", linkID)
}

// Delete 删除链接及其全部关联数据(分流规则、点击日志、归因转化记录、像素统计重算及各级缓存/缓冲)
func (ctl *LinkController) Delete(c *gin.Context) {
	id := c.Param("id")
	var link model.Link
	if err := ctl.DB.First(&link, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.Fail(c, 404, "链接不存在")
			return
		}
		failDB(c, "查询待删除链接", err)
		return
	}

	// 级联删除与像素汇总重算全部放入事务,任一步失败即整体回滚,不留孤儿数据。
	var ruleIDs []uint
	tx := ctl.DB.Begin()
	if tx.Error != nil {
		failDB(c, "开启删除链接事务", tx.Error)
		return
	}
	rollback := func(op string, err error) {
		tx.Rollback()
		failDB(c, op, err)
	}

	// 1. 收集待删分流规则 ID(提交后用于清理 ruleClickCounter)
	if err := tx.Model(&model.RoutingRule{}).
		Where("link_id = ?", link.ID).
		Pluck("id", &ruleIDs).Error; err != nil {
		rollback("查询链接分流规则 ID", err)
		return
	}

	// 2. 收集受该链接转化记录影响的像素任务 ID(删除转化后重算 total_conversions / last_converted_at)
	var affectedPixelTaskIDs []uint
	if err := linkMatchScope(tx.Model(&model.Conversion{}), link.ID, link.ShortCode).
		Distinct("pixel_task_id").
		Pluck("pixel_task_id", &affectedPixelTaskIDs).Error; err != nil {
		rollback("查询关联像素任务", err)
		return
	}

	// 3. 删除分流规则、点击日志、归因转化记录
	delSteps := []struct {
		op  string
		err error
	}{
		{"删除链接的分流规则", tx.Where("link_id = ?", link.ID).Delete(&model.RoutingRule{}).Error},
		{"删除链接的点击日志", linkMatchScope(tx, link.ID, link.ShortCode).Delete(&model.ClickLog{}).Error},
		{"删除链接的转化记录", linkMatchScope(tx, link.ID, link.ShortCode).Delete(&model.Conversion{}).Error},
	}
	for _, st := range delSteps {
		if st.err != nil {
			rollback(st.op, st.err)
			return
		}
	}

	// 4. 重算受影响像素任务的累计转化数与最近转化时间
	if _, err := recalcPixelTasksTx(tx, affectedPixelTaskIDs); err != nil {
		rollback("重算像素任务汇总统计", err)
		return
	}

	// 5. 删除链接本体
	if err := tx.Delete(&link).Error; err != nil {
		rollback("删除链接", err)
		return
	}
	if err := tx.Commit().Error; err != nil {
		failDB(c, "提交删除链接事务", err)
		return
	}

	// 6. 先失效 linkcache(L1 + L2),阻断新请求继续命中该短码
	invalidateLinkCache(link.ShortCode)

	// 7. 清理 clickbuffer 并在屏障后补扫一次 click_logs,闭合「删除提交 ↔ 异步 flush 正在落库」反向竞态
	if cb := clickbuffer.Default(); cb != nil {
		cb.DiscardLink(link.ID)
		if err := linkMatchScope(ctl.DB, link.ID, link.ShortCode).Delete(&model.ClickLog{}).Error; err != nil {
			logDB("删除链接后补扫残留点击日志", err)
		}
	}

	// 8. 清理内存计数器(避免已删短链/规则残留内存并触发无效回写)
	if lc := linkcounter.Default(); lc != nil {
		lc.Delete(link.ID)
	}
	if rr := rrcounter.Default(); rr != nil {
		rr.Delete(link.ID)
	}
	if rc := ruleClickCounter(); rc != nil && len(ruleIDs) > 0 {
		rc.Delete(ruleIDs...)
	}

	// 9. 清理 Redis 侧 UV 集合与粘性分流缓存(须在 linkcache 失效之后执行)
	cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if uvt := uvtracker.Default(); uvt != nil {
		uvt.DiscardLink(cleanupCtx, link.ID)
	}
	stickiness.FlushLink(cleanupCtx, database.Redis, link.ID)

	response.SuccessMsg(c, "已删除")
}

// ToggleStatus 切换或设置状态(兼容无 body 切换与显式传入 {"status":"active"|"paused"})
func (ctl *LinkController) ToggleStatus(c *gin.Context) {
	id := c.Param("id")
	var link model.Link
	if err := ctl.DB.First(&link, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.Fail(c, 404, "链接不存在")
		} else {
			failDB(c, "查询链接", err)
		}
		return
	}

	var req struct {
		Status string `json:"status"`
	}
	_ = c.ShouldBindJSON(&req)

	newStatus := req.Status
	if newStatus != "active" && newStatus != "paused" {
		newStatus = "paused"
		if link.Status == "paused" {
			newStatus = "active"
		}
	}
	if failDB(c, "更新链接状态", ctl.DB.Model(&link).Update("status", newStatus).Error) {
		return
	}
	invalidateLinkCache(link.ShortCode)
	response.Success(c, gin.H{"status": newStatus})
}

// BulkStatus 批量设置短链状态(active / paused),并统一失效 linkcache
// POST /api/admin/links/bulk-status
func (ctl *LinkController) BulkStatus(c *gin.Context) {
	var req struct {
		IDs    []uint `json:"ids" binding:"required"`
		Status string `json:"status" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || len(req.IDs) == 0 {
		response.BadRequest(c, "请选择至少一条短链")
		return
	}
	if req.Status != "active" && req.Status != "paused" {
		response.BadRequest(c, "status 仅支持 active 或 paused")
		return
	}

	var links []model.Link
	if failDB(c, "查询待批量更新短链", ctl.DB.Select("id, short_code").Where("id IN ?", req.IDs).Find(&links).Error) {
		return
	}
	if len(links) == 0 {
		response.Success(c, gin.H{"updated": 0, "status": req.Status})
		return
	}

	res := ctl.DB.Model(&model.Link{}).Where("id IN ?", req.IDs).Update("status", req.Status)
	if failDB(c, "批量更新短链状态", res.Error) {
		return
	}
	for _, l := range links {
		invalidateLinkCache(l.ShortCode)
	}
	response.Success(c, gin.H{
		"updated": len(links),
		"status":  req.Status,
	})
}

// === 辅助函数 ===

// normalizeTargets 校验并标准化 targets 数组
func normalizeTargets(req *CreateRequest) ([]TargetInput, error) {
	targets := req.Targets
	// 兼容旧格式:只传了 original_url
	if len(targets) == 0 && req.OriginalUrl != "" {
		targets = []TargetInput{{TargetUrl: req.OriginalUrl, Weight: 100}}
	}
	if len(targets) == 0 {
		return nil, errors.New("至少需要一个目标链接")
	}

	// 清理空值 + URL 校验
	cleaned := make([]TargetInput, 0, len(targets))
	for _, t := range targets {
		t.TargetUrl = strings.TrimSpace(t.TargetUrl)
		if t.TargetUrl == "" {
			continue
		}
		if !strings.HasPrefix(t.TargetUrl, "http://") && !strings.HasPrefix(t.TargetUrl, "https://") {
			return nil, errors.New("目标链接必须以 http:// 或 https:// 开头: " + t.TargetUrl)
		}
		cleaned = append(cleaned, t)
	}
	if len(cleaned) == 0 {
		return nil, errors.New("至少需要一个有效目标链接")
	}
	return cleaned, nil
}

// normalizeSplitMode 校验分流模式
func normalizeSplitMode(mode string) string {
	switch mode {
	case "weighted", "roundrobin", "random":
		return mode
	}
	// 默认 weighted
	return "weighted"
}

// buildRoutingRules 把 TargetInput 转成 RoutingRule,并按 split_mode 分配权重
func buildRoutingRules(linkID uint, targets []TargetInput, mode string) []model.RoutingRule {
	n := len(targets)
	rules := make([]model.RoutingRule, 0, n)

	switch mode {
	case "random", "roundrobin":
		// 这两种模式权重相等(展示用,跳转时不按权重)
		for _, t := range targets {
			rules = append(rules, model.RoutingRule{
				LinkID:    linkID,
				TargetUrl: t.TargetUrl,
				Label:     t.Label,
				Weight:    100 / maxInt(n, 1),
				IsActive:  isActiveOrDefault(t.IsActive),
			})
		}
	default: // weighted
		// 先用户指定的权重,未指定的均分剩余
		total := 0
		unset := 0
		for _, t := range targets {
			if t.Weight > 0 {
				total += t.Weight
			} else {
				unset++
			}
		}
		remain := 100 - total
		if remain < 0 {
			remain = 0
		}
		each := 0
		if unset > 0 {
			each = remain / unset
			if each < 1 {
				each = 1
			}
		}
		for _, t := range targets {
			w := t.Weight
			if w <= 0 {
				w = each
			}
			rules = append(rules, model.RoutingRule{
				LinkID:    linkID,
				TargetUrl: t.TargetUrl,
				Label:     t.Label,
				Weight:    w,
				IsActive:  isActiveOrDefault(t.IsActive),
			})
		}
	}
	return rules
}

func isActiveOrDefault(p *bool) bool {
	if p == nil {
		return true
	}
	return *p
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func generateShortCode() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b) // 4 bytes → 8 hex chars
}

func extractTitle(url string) string {
	url = strings.TrimPrefix(url, "https://")
	url = strings.TrimPrefix(url, "http://")
	parts := strings.SplitN(url, "/", 2)
	return parts[0]
}
