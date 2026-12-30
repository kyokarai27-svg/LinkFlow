package controller

import (
	"context"
	"errors"
	"log"
	"strconv"
	"time"

	"demosite-api/database"
	"demosite-api/model"
	"demosite-api/pkg/response"
	"demosite-api/pkg/stickiness"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type RoutingController struct {
	DB *gorm.DB
}

func (ctl *RoutingController) invalidateLinkRoutingState(linkID uint) {
	if linkID == 0 {
		return
	}
	var link model.Link
	if err := ctl.DB.Select("id, short_code").First(&link, linkID).Error; err == nil && link.ShortCode != "" {
		invalidateLinkCache(link.ShortCode)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	stickiness.FlushLink(ctx, database.Redis, linkID)
}

// GetConfigs 获取所有分流配置
func (ctl *RoutingController) GetConfigs(c *gin.Context) {
	keyword := c.Query("keyword")

	// 找到有分流规则的链接
	var linkIDs []uint
	if failDB(c, "查询有分流规则的链接", ctl.DB.Model(&model.RoutingRule{}).
		Distinct("link_id").Pluck("link_id", &linkIDs).Error) {
		return
	}
	if len(linkIDs) == 0 {
		response.Success(c, []interface{}{})
		return
	}

	query := ctl.DB.Model(&model.Link{}).Where("id IN ?", linkIDs)
	if keyword != "" {
		kw := "%" + keyword + "%"
		query = query.Where("short_code LIKE ? OR original_url LIKE ?", kw, kw)
	}

	var links []model.Link
	if failDB(c, "查询分流配置的链接", query.Find(&links).Error) {
		return
	}

	type RoutingConfig struct {
		LinkID      uint                `json:"link_id"`
		ShortCode   string              `json:"short_code"`
		OriginalUrl string              `json:"original_url"`
		Rules       []model.RoutingRule `json:"rules"`
	}

	configs := make([]RoutingConfig, 0, len(links))
	for _, link := range links {
		var rules []model.RoutingRule
		if failDB(c, "查询链接分流规则", ctl.DB.Where("link_id = ?", link.ID).
			Order("id ASC").Find(&rules).Error) {
			return
		}
		configs = append(configs, RoutingConfig{
			LinkID:      link.ID,
			ShortCode:   link.ShortCode,
			OriginalUrl: link.OriginalUrl,
			Rules:       rules,
		})
	}

	response.Success(c, configs)
}

// GetRules 获取单个链接的规则
func (ctl *RoutingController) GetRules(c *gin.Context) {
	linkID := c.Param("linkId")
	var rules []model.RoutingRule
	if failDB(c, "查询链接分流规则", ctl.DB.Where("link_id = ?", linkID).
		Order("id ASC").Find(&rules).Error) {
		return
	}
	response.Success(c, rules)
}

// AddRule 添加规则
func (ctl *RoutingController) AddRule(c *gin.Context) {
	linkID := c.Param("linkId")

	var req struct {
		TargetUrl string `json:"target_url" binding:"required"`
		Label     string `json:"label"`
		Weight    int    `json:"weight"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请输入目标链接")
		return
	}

	// linkId 是路径参数,直接在 Go 里解析。
	// 改造前这里绕了一圈 `ctl.DB.Raw("SELECT ? AS lid", linkID).Scan(&lid)`,
	// 用一次数据库往返来做字符串转整数;而且错误被忽略,失败时 LinkID 会变成 0,
	// 于是往库里插一条挂在不存在链接上的孤儿规则。
	lid64, err := strconv.ParseUint(linkID, 10, 64)
	if err != nil || lid64 == 0 {
		response.BadRequest(c, "链接 ID 不合法")
		return
	}
	lid := uint(lid64)

	// 获取现有规则
	var existing []model.RoutingRule
	if failDB(c, "查询现有分流规则", ctl.DB.Where("link_id = ? AND is_active = ?", lid, true).
		Find(&existing).Error) {
		return
	}

	totalWeight := 0
	for _, r := range existing {
		totalWeight += r.Weight
	}

	newWeight := req.Weight
	if newWeight <= 0 {
		newWeight = 20
	}
	if newWeight > 100 {
		newWeight = 100
	}

	// 重分配现有规则权重
	if totalWeight > 0 && len(existing) > 0 {
		scale := float64(100-newWeight) / float64(totalWeight)
		for _, r := range existing {
			adjusted := int(float64(r.Weight) * scale)
			if adjusted < 5 {
				adjusted = 5
			}
			if failDB(c, "重分配现有规则权重", ctl.DB.Model(&r).Update("weight", adjusted).Error) {
				return
			}
		}
	}

	rule := model.RoutingRule{
		LinkID:    lid,
		TargetUrl: req.TargetUrl,
		Weight:    newWeight,
		Label:     req.Label,
		IsActive:  true,
	}

	if failDB(c, "创建分流规则", ctl.DB.Create(&rule).Error) {
		return
	}

	// 修正权重总和并失效短链缓存与会话粘性
	ctl.rebalanceWeights(rule.LinkID)
	ctl.invalidateLinkRoutingState(rule.LinkID)

	response.Success(c, rule)
}

// UpdateRule 更新规则
func (ctl *RoutingController) UpdateRule(c *gin.Context) {
	id := c.Param("id")
	var rule model.RoutingRule
	if err := ctl.DB.First(&rule, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.Fail(c, 404, "规则不存在")
		} else {
			failDB(c, "查询分流规则", err)
		}
		return
	}

	var req struct {
		TargetUrl *string `json:"target_url"`
		Label     *string `json:"label"`
		Weight    *int    `json:"weight"`
		IsActive  *bool   `json:"is_active"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}

	if req.TargetUrl != nil {
		rule.TargetUrl = *req.TargetUrl
	}
	if req.Label != nil {
		rule.Label = *req.Label
	}
	if req.IsActive != nil {
		rule.IsActive = *req.IsActive
	}
	if req.Weight != nil {
		rule.Weight = *req.Weight
	}

	if failDB(c, "保存分流规则", ctl.DB.Save(&rule).Error) {
		return
	}

	if req.Weight != nil || req.IsActive != nil {
		ctl.rebalanceWeights(rule.LinkID)
	}
	ctl.invalidateLinkRoutingState(rule.LinkID)

	response.Success(c, rule)
}

// DeleteRule 删除规则
func (ctl *RoutingController) DeleteRule(c *gin.Context) {
	id := c.Param("id")
	var rule model.RoutingRule
	if err := ctl.DB.First(&rule, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.Fail(c, 404, "规则不存在")
		} else {
			failDB(c, "查询分流规则", err)
		}
		return
	}
	linkID := rule.LinkID
	if failDB(c, "删除分流规则", ctl.DB.Delete(&rule).Error) {
		return
	}
	ctl.rebalanceWeights(linkID)
	ctl.invalidateLinkRoutingState(linkID)
	response.SuccessMsg(c, "已删除")
}

// rebalanceWeights 重分配权重使总和为100
// rebalanceWeights 是"尽力而为"的收尾动作(主操作已经成功提交),
// 失败不改变接口结果,但必须留下日志,不能无声无息。
func (ctl *RoutingController) rebalanceWeights(linkID uint) {
	var rules []model.RoutingRule
	if err := ctl.DB.Where("link_id = ? AND is_active = ?", linkID, true).
		Find(&rules).Error; err != nil {
		log.Printf("[routing] 权重重分配:查询规则失败 link=%d: %v", linkID, err)
		return
	}
	if len(rules) == 0 {
		return
	}

	total := 0
	for _, r := range rules {
		total += r.Weight
	}
	if total == 100 {
		return
	}

	// 按比例重分配
	remaining := 100
	for i := range rules {
		if i == len(rules)-1 {
			rules[i].Weight = remaining
		} else {
			if total > 0 {
				rules[i].Weight = rules[i].Weight * 100 / total
			} else {
				rules[i].Weight = 100 / len(rules)
			}
			if rules[i].Weight < 5 {
				rules[i].Weight = 5
			}
			remaining -= rules[i].Weight
		}
		if err := ctl.DB.Model(&rules[i]).Update("weight", rules[i].Weight).Error; err != nil {
			log.Printf("[routing] 权重重分配:更新 rule=%d 失败: %v", rules[i].ID, err)
		}
	}
}
