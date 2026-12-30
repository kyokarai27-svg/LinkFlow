package controller

import (
	"log"
	"strings"

	"demosite-api/model"
	"demosite-api/pkg/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type TagController struct {
	DB *gorm.DB
}

// GetList 返回所有标签 + 每个标签对应的链接数(供链接页筛选与自动完成)
func (ctl *TagController) GetList(c *gin.Context) {
	var tags []model.Tag
	if failDB(c, "查询标签列表", ctl.DB.Order("name ASC").Find(&tags).Error) {
		return
	}

	if len(tags) > 0 {
		counts, err := ctl.countLinksPerTag(tags)
		if failDB(c, "统计标签链接数", err) {
			return
		}
		for i := range tags {
			tags[i].LinkCount = counts[tags[i].Name]
		}
	}

	response.Success(c, gin.H{"list": tags, "total": len(tags)})
}

// Create 创建标签
func (ctl *TagController) Create(c *gin.Context) {
	var req struct {
		Name        string `json:"name" binding:"required"`
		Color       string `json:"color"`
		Description string `json:"description"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请输入标签名")
		return
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		response.BadRequest(c, "标签名不能为空")
		return
	}
	if len(name) > 64 {
		response.BadRequest(c, "标签名过长")
		return
	}

	// 唯一性检查
	var exists int64
	if failDB(c, "检查标签是否重复", ctl.DB.Model(&model.Tag{}).Where("name = ?", name).Count(&exists).Error) {
		return
	}
	if exists > 0 {
		response.Fail(c, 400, "标签已存在")
		return
	}

	tag := model.Tag{
		Name:        name,
		Color:       req.Color,
		Description: req.Description,
	}
	if err := ctl.DB.Create(&tag).Error; err != nil {
		response.Fail(c, 500, "创建失败: "+err.Error())
		return
	}
	response.Success(c, tag)
}

// Update 更新标签(重命名时级联更新 Link.Tags)
func (ctl *TagController) Update(c *gin.Context) {
	id := c.Param("id")
	var tag model.Tag
	if ctl.DB.First(&tag, id).Error != nil {
		response.Fail(c, 404, "标签不存在")
		return
	}

	var req struct {
		Name        *string `json:"name"`
		Color       *string `json:"color"`
		Description *string `json:"description"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}

	oldName := tag.Name
	newName := oldName
	updates := map[string]interface{}{}
	if req.Name != nil {
		newName = strings.TrimSpace(*req.Name)
		if newName == "" {
			response.BadRequest(c, "标签名不能为空")
			return
		}
		if newName != oldName {
			var exists int64
			if failDB(c, "检查标签名是否重复", ctl.DB.Model(&model.Tag{}).
				Where("name = ? AND id <> ?", newName, tag.ID).Count(&exists).Error) {
				return
			}
			if exists > 0 {
				response.Fail(c, 400, "标签名已存在")
				return
			}
			updates["name"] = newName
		}
	}
	if req.Color != nil {
		updates["color"] = *req.Color
	}
	if req.Description != nil {
		updates["description"] = *req.Description
	}

	if len(updates) > 0 {
		if err := ctl.DB.Model(&tag).Updates(updates).Error; err != nil {
			response.Fail(c, 500, "更新失败: "+err.Error())
			return
		}
	}

	// 级联更新 Link.Tags 中的字符串
	if oldName != newName {
		ctl.renameInLinks(oldName, newName)
	}

	if failDB(c, "回读标签", ctl.DB.First(&tag, id).Error) {
		return
	}
	response.Success(c, tag)
}

// Delete 删除标签(级联从所有 Link.Tags 中移除)
func (ctl *TagController) Delete(c *gin.Context) {
	id := c.Param("id")
	var tag model.Tag
	if ctl.DB.First(&tag, id).Error != nil {
		response.Fail(c, 404, "标签不存在")
		return
	}
	name := tag.Name
	if failDB(c, "删除标签", ctl.DB.Delete(&tag).Error) {
		return
	}
	ctl.removeFromLinks(name)
	response.SuccessMsg(c, "已删除")
}

// === 内部工具 ===

// countLinksPerTag 为每个标签统计对应的链接数
func (ctl *TagController) countLinksPerTag(tags []model.Tag) (map[string]int64, error) {
	counts := make(map[string]int64, len(tags))
	var links []model.Link
	if err := ctl.DB.Select("id, tags").Find(&links).Error; err != nil {
		return nil, err
	}
	for _, l := range links {
		seen := make(map[string]bool)
		for _, t := range l.Tags {
			if seen[t] {
				continue
			}
			seen[t] = true
			counts[t]++
		}
	}
	return counts, nil
}

// renameInLinks 把所有 Link.Tags 中的 oldName 替换为 newName
func (ctl *TagController) renameInLinks(oldName, newName string) {
	if oldName == "" || newName == "" || oldName == newName {
		return
	}
	var links []model.Link
	if err := ctl.DB.Find(&links).Error; err != nil {
		log.Printf("[tag] 重命名级联:查询链接失败 %q→%q: %v", oldName, newName, err)
		return
	}
	for _, l := range links {
		changed := false
		for i, t := range l.Tags {
			if t == oldName {
				l.Tags[i] = newName
				changed = true
			}
		}
		if changed {
			if err := ctl.DB.Model(&l).Update("tags", l.Tags).Error; err != nil {
				log.Printf("[tag] 重命名级联:更新 link=%d 失败: %v", l.ID, err)
			}
		}
	}
}

// removeFromLinks 从所有 Link.Tags 中移除指定标签
func (ctl *TagController) removeFromLinks(name string) {
	if name == "" {
		return
	}
	var links []model.Link
	if err := ctl.DB.Find(&links).Error; err != nil {
		log.Printf("[tag] 删除级联:查询链接失败 tag=%q: %v", name, err)
		return
	}
	for _, l := range links {
		kept := make([]string, 0, len(l.Tags))
		for _, t := range l.Tags {
			if t != name {
				kept = append(kept, t)
			}
		}
		if len(kept) != len(l.Tags) {
			if err := ctl.DB.Model(&l).Update("tags", model.StringArray(kept)).Error; err != nil {
				log.Printf("[tag] 删除级联:更新 link=%d 失败: %v", l.ID, err)
			}
		}
	}
}
