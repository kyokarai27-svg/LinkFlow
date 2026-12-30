package controller

import (
	"demosite-api/model"
	"demosite-api/pkg/cloakcache"
	"demosite-api/pkg/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type CloakController struct {
	DB *gorm.DB
}

// conditionInput 一条条件的输入结构
type conditionInput struct {
	Type     string   `json:"type"`
	Operator string   `json:"operator"`
	Values   []string `json:"values"`
}

// GetList 列出指定分组下的全部规则 GET /api/admin/cloak/groups/:groupId/rules
func (ctl *CloakController) GetList(c *gin.Context) {
	groupID := c.Param("groupId")
	var rules []model.CloakRule
	if failDB(c, "查询分组规则列表", ctl.DB.Preload("Conditions").
		Where("group_id = ?", groupID).
		Order("priority ASC, id DESC").
		Find(&rules).Error) {
		return
	}
	response.Success(c, rules)
}

// Create 在指定分组下创建规则 POST /api/admin/cloak/groups/:groupId/rules
func (ctl *CloakController) Create(c *gin.Context) {
	groupID := c.Param("groupId")
	var group model.CloakGroup
	if ctl.DB.First(&group, groupID).Error != nil {
		response.Fail(c, 404, "分组不存在")
		return
	}

	var req struct {
		Name         string           `json:"name" binding:"required"`
		Priority     int              `json:"priority"`
		Action       string           `json:"action"`
		SafePageUrl  string           `json:"safe_page_url"`
		OfferPageUrl string           `json:"offer_page_url"`
		Description  string           `json:"description"`
		Conditions   []conditionInput `json:"conditions"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请输入规则名称")
		return
	}
	if req.Action == "" {
		req.Action = "show_safe"
	}
	if req.Priority <= 0 {
		req.Priority = 1
	}

	for _, cond := range req.Conditions {
		if err := cloakcache.ValidateCondition(cond.Type, cond.Operator, cond.Values); err != nil {
			response.BadRequest(c, err.Error())
			return
		}
	}

	rule := model.CloakRule{
		GroupID:      group.ID,
		Name:         req.Name,
		IsActive:     true,
		Priority:     req.Priority,
		Action:       req.Action,
		SafePageUrl:  req.SafePageUrl,
		OfferPageUrl: req.OfferPageUrl,
		Description:  req.Description,
	}

	tx := ctl.DB.Begin()
	if tx.Error != nil {
		failDB(c, "开启创建规则事务", tx.Error)
		return
	}
	if err := tx.Create(&rule).Error; err != nil {
		tx.Rollback()
		failDB(c, "创建斗篷规则", err)
		return
	}
	// 条件写入失败必须回滚:改造前忽略错误,会 Commit 出一条"没有任何条件"的规则,
	// 而空条件规则永远不命中 —— 用户以为配好了,实际等于没配。
	for _, cond := range req.Conditions {
		if err := tx.Create(&model.CloakCondition{
			RuleID:   rule.ID,
			Type:     cond.Type,
			Operator: cond.Operator,
			Values:   cond.Values,
		}).Error; err != nil {
			tx.Rollback()
			failDB(c, "创建斗篷规则条件", err)
			return
		}
	}
	if err := tx.Commit().Error; err != nil {
		failDB(c, "提交创建规则事务", err)
		return
	}
	cloakcache.InvalidateDefault()

	if failDB(c, "回读斗篷规则", ctl.DB.Preload("Conditions").First(&rule, rule.ID).Error) {
		return
	}
	response.Success(c, rule)
}

// Update 更新规则 PUT /api/admin/cloak/rules/:id
func (ctl *CloakController) Update(c *gin.Context) {
	id := c.Param("id")
	var rule model.CloakRule
	if ctl.DB.Preload("Conditions").First(&rule, id).Error != nil {
		response.Fail(c, 404, "规则不存在")
		return
	}

	var req struct {
		Name         *string           `json:"name"`
		Priority     *int              `json:"priority"`
		Action       *string           `json:"action"`
		SafePageUrl  *string           `json:"safe_page_url"`
		OfferPageUrl *string           `json:"offer_page_url"`
		Description  *string           `json:"description"`
		Conditions   *[]conditionInput `json:"conditions"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}

	updates := map[string]interface{}{}
	if req.Name != nil {
		updates["name"] = *req.Name
	}
	if req.Priority != nil {
		updates["priority"] = *req.Priority
	}
	if req.Action != nil {
		updates["action"] = *req.Action
	}
	if req.SafePageUrl != nil {
		updates["safe_page_url"] = *req.SafePageUrl
	}
	if req.OfferPageUrl != nil {
		updates["offer_page_url"] = *req.OfferPageUrl
	}
	if req.Description != nil {
		updates["description"] = *req.Description
	}

	if req.Conditions != nil {
		for _, cond := range *req.Conditions {
			if err := cloakcache.ValidateCondition(cond.Type, cond.Operator, cond.Values); err != nil {
				response.BadRequest(c, err.Error())
				return
			}
		}
	}

	tx := ctl.DB.Begin()
	if tx.Error != nil {
		failDB(c, "开启更新规则事务", tx.Error)
		return
	}
	if len(updates) > 0 {
		if err := tx.Model(&rule).Updates(updates).Error; err != nil {
			tx.Rollback()
			failDB(c, "更新斗篷规则", err)
			return
		}
	}
	if req.Conditions != nil {
		// 先删后插:任一步失败都必须回滚,否则可能把旧条件删干净了却没插上新的,
		// 规则退化成"空条件"永不命中。
		if err := tx.Where("rule_id = ?", rule.ID).Delete(&model.CloakCondition{}).Error; err != nil {
			tx.Rollback()
			failDB(c, "清除旧条件", err)
			return
		}
		for _, cond := range *req.Conditions {
			if err := tx.Create(&model.CloakCondition{
				RuleID:   rule.ID,
				Type:     cond.Type,
				Operator: cond.Operator,
				Values:   cond.Values,
			}).Error; err != nil {
				tx.Rollback()
				failDB(c, "写入新条件", err)
				return
			}
		}
	}
	if err := tx.Commit().Error; err != nil {
		failDB(c, "提交更新规则事务", err)
		return
	}
	cloakcache.InvalidateDefault()

	if failDB(c, "回读斗篷规则", ctl.DB.Preload("Conditions").First(&rule, rule.ID).Error) {
		return
	}
	response.Success(c, rule)
}

// Delete 删除规则 DELETE /api/admin/cloak/rules/:id
func (ctl *CloakController) Delete(c *gin.Context) {
	id := c.Param("id")
	var rule model.CloakRule
	if ctl.DB.First(&rule, id).Error != nil {
		response.Fail(c, 404, "规则不存在")
		return
	}
	if failDB(c, "删除规则条件", ctl.DB.Where("rule_id = ?", rule.ID).
		Delete(&model.CloakCondition{}).Error) {
		return
	}
	if failDB(c, "删除斗篷规则", ctl.DB.Delete(&rule).Error) {
		return
	}
	cloakcache.InvalidateDefault()
	response.SuccessMsg(c, "已删除")
}

// Toggle 启停规则 PUT /api/admin/cloak/rules/:id/toggle
func (ctl *CloakController) Toggle(c *gin.Context) {
	id := c.Param("id")
	var rule model.CloakRule
	if ctl.DB.First(&rule, id).Error != nil {
		response.Fail(c, 404, "规则不存在")
		return
	}
	newActive := !rule.IsActive
	if failDB(c, "切换规则启停", ctl.DB.Model(&rule).Update("is_active", newActive).Error) {
		return
	}
	cloakcache.InvalidateDefault()
	response.Success(c, gin.H{"is_active": newActive})
}
