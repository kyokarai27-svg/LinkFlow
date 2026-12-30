package controller

import (
	"demosite-api/model"
	"demosite-api/pkg/cloakcache"
	"demosite-api/pkg/linkcache"
	"demosite-api/pkg/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type CloakGroupController struct {
	DB *gorm.DB
}

// GetList 返回所有分组(含规则数量和绑定链接数量)
func (ctl *CloakGroupController) GetList(c *gin.Context) {
	var groups []model.CloakGroup
	if failDB(c, "查询斗篷分组列表", ctl.DB.Order("priority ASC, id ASC").Find(&groups).Error) {
		return
	}

	if len(groups) > 0 {
		// 批量统计每个分组的规则数
		ids := make([]uint, 0, len(groups))
		for _, g := range groups {
			ids = append(ids, g.ID)
		}
		type countRow struct {
			GroupID uint
			Cnt     int64
		}
		var ruleCounts []countRow
		if failDB(c, "统计分组规则数", ctl.DB.Model(&model.CloakRule{}).
			Select("group_id, COUNT(*) as cnt").
			Where("group_id IN ?", ids).
			Group("group_id").Scan(&ruleCounts).Error) {
			return
		}
		rMap := make(map[uint]int64, len(ruleCounts))
		for _, r := range ruleCounts {
			rMap[r.GroupID] = r.Cnt
		}

		var linkCounts []countRow
		if failDB(c, "统计分组绑定链接数", ctl.DB.Model(&model.Link{}).
			Select("cloak_group_id as group_id, COUNT(*) as cnt").
			Where("cloak_group_id IN ?", ids).
			Group("cloak_group_id").Scan(&linkCounts).Error) {
			return
		}
		lMap := make(map[uint]int64, len(linkCounts))
		for _, r := range linkCounts {
			lMap[r.GroupID] = r.Cnt
		}

		for i := range groups {
			groups[i].RuleCount = rMap[groups[i].ID]
			groups[i].LinkCount = lMap[groups[i].ID]
		}
	}

	response.Success(c, gin.H{"list": groups, "total": len(groups)})
}

// GetOne 获取单个分组的详情(含完整规则和条件树)
func (ctl *CloakGroupController) GetOne(c *gin.Context) {
	id := c.Param("id")
	var group model.CloakGroup
	if ctl.DB.First(&group, id).Error != nil {
		response.Fail(c, 404, "分组不存在")
		return
	}
	var rules []model.CloakRule
	if failDB(c, "查询分组内规则", ctl.DB.Where("group_id = ?", group.ID).
		Preload("Conditions").
		Order("priority ASC, id ASC").
		Find(&rules).Error) {
		return
	}
	group.Rules = rules
	response.Success(c, group)
}

// Create 创建分组
func (ctl *CloakGroupController) Create(c *gin.Context) {
	var req struct {
		Name        string `json:"name" binding:"required"`
		Description string `json:"description"`
		Color       string `json:"color"`
		IsGlobal    bool   `json:"is_global"`
		Priority    int    `json:"priority"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请输入分组名")
		return
	}
	var exists int64
	if failDB(c, "检查分组名是否重复", ctl.DB.Model(&model.CloakGroup{}).Where("name = ?", req.Name).Count(&exists).Error) {
		return
	}
	if exists > 0 {
		response.Fail(c, 400, "分组名已存在")
		return
	}
	if req.Priority <= 0 {
		req.Priority = 100
	}
	group := model.CloakGroup{
		Name:        req.Name,
		Description: req.Description,
		Color:       req.Color,
		IsGlobal:    req.IsGlobal,
		Priority:    req.Priority,
		IsActive:    true,
	}
	if err := ctl.DB.Create(&group).Error; err != nil {
		response.Fail(c, 500, "创建失败: "+err.Error())
		return
	}
	cloakcache.InvalidateDefault()
	response.Success(c, group)
}

// Update 更新分组
func (ctl *CloakGroupController) Update(c *gin.Context) {
	id := c.Param("id")
	var group model.CloakGroup
	if ctl.DB.First(&group, id).Error != nil {
		response.Fail(c, 404, "分组不存在")
		return
	}
	var req struct {
		Name        *string `json:"name"`
		Description *string `json:"description"`
		Color       *string `json:"color"`
		IsActive    *bool   `json:"is_active"`
		IsGlobal    *bool   `json:"is_global"`
		Priority    *int    `json:"priority"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	updates := map[string]interface{}{}
	if req.Name != nil && *req.Name != group.Name {
		var exists int64
		if failDB(c, "检查分组名是否重复", ctl.DB.Model(&model.CloakGroup{}).
			Where("name = ? AND id <> ?", *req.Name, group.ID).Count(&exists).Error) {
			return
		}
		if exists > 0 {
			response.Fail(c, 400, "分组名已存在")
			return
		}
		updates["name"] = *req.Name
	}
	if req.Description != nil {
		updates["description"] = *req.Description
	}
	if req.Color != nil {
		updates["color"] = *req.Color
	}
	if req.IsActive != nil {
		updates["is_active"] = *req.IsActive
	}
	if req.IsGlobal != nil {
		updates["is_global"] = *req.IsGlobal
	}
	if req.Priority != nil {
		updates["priority"] = *req.Priority
	}
	if len(updates) > 0 {
		if failDB(c, "更新斗篷分组", ctl.DB.Model(&group).Updates(updates).Error) {
			return
		}
		cloakcache.InvalidateDefault()
	}
	if failDB(c, "回读斗篷分组", ctl.DB.First(&group, id).Error) {
		return
	}
	response.Success(c, group)
}

// Delete 删除分组(级联删除组内所有规则和条件,解绑关联链接)
func (ctl *CloakGroupController) Delete(c *gin.Context) {
	id := c.Param("id")
	var group model.CloakGroup
	if ctl.DB.First(&group, id).Error != nil {
		response.Fail(c, 404, "分组不存在")
		return
	}
	// 先记下会被解绑的链接:它们缓存在 linkcache 里的 CloakGroupID 需要失效
	var affectedLinks []uint
	if failDB(c, "查询分组绑定的链接", ctl.DB.Model(&model.Link{}).
		Where("cloak_group_id = ?", group.ID).Pluck("id", &affectedLinks).Error) {
		return
	}

	// 事务内任何一步失败都要回滚:改造前全部忽略错误,可能只删掉一半就 Commit,
	// 留下没有分组的孤儿规则 / 还指向已删分组的链接。
	tx := ctl.DB.Begin()
	if tx.Error != nil {
		failDB(c, "开启删除分组事务", tx.Error)
		return
	}
	steps := []struct {
		op  string
		err error
	}{
		{"删除组内规则的条件", tx.Exec("DELETE FROM cloak_conditions WHERE rule_id IN (SELECT id FROM cloak_rules WHERE group_id = ?)", group.ID).Error},
		{"删除组内规则", tx.Where("group_id = ?", group.ID).Delete(&model.CloakRule{}).Error},
		{"解绑关联链接", tx.Model(&model.Link{}).Where("cloak_group_id = ?", group.ID).Update("cloak_group_id", nil).Error},
		{"删除分组", tx.Delete(&group).Error},
	}
	for _, s := range steps {
		if s.err != nil {
			tx.Rollback()
			failDB(c, s.op, s.err)
			return
		}
	}
	if err := tx.Commit().Error; err != nil {
		failDB(c, "提交删除分组事务", err)
		return
	}

	cloakcache.InvalidateDefault()
	if lc := linkcache.Default(); lc != nil {
		for _, id := range affectedLinks {
			lc.InvalidateByID(id)
		}
	}
	response.SuccessMsg(c, "已删除")
}

// Toggle 启停分组
func (ctl *CloakGroupController) Toggle(c *gin.Context) {
	id := c.Param("id")
	var group model.CloakGroup
	if ctl.DB.First(&group, id).Error != nil {
		response.Fail(c, 404, "分组不存在")
		return
	}
	newActive := !group.IsActive
	if failDB(c, "切换分组启停", ctl.DB.Model(&group).Update("is_active", newActive).Error) {
		return
	}
	cloakcache.InvalidateDefault()
	response.Success(c, gin.H{"is_active": newActive})
}
