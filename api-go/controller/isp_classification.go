package controller

import (
	"time"

	"demosite-api/model"
	"demosite-api/pkg/classifier"
	"demosite-api/pkg/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type IspClassificationController struct {
	DB *gorm.DB
}

// GetList 列表(支持按 category / 关键词筛选)
func (ctl *IspClassificationController) GetList(c *gin.Context) {
	page, pageSize, offset := pageParams(c, 30)
	category := c.Query("category")
	keyword := c.Query("keyword")

	q := ctl.DB.Model(&model.IspClassification{})
	if category != "" && category != "all" {
		q = q.Where("category = ?", category)
	}
	if keyword != "" {
		kw := "%" + keyword + "%"
		q = q.Where("asn LIKE ? OR isp LIKE ? OR org LIKE ?", kw, kw, kw)
	}

	var total int64
	if failDB(c, "统计运营商分类总数", q.Count(&total).Error) {
		return
	}

	var list []model.IspClassification
	if failDB(c, "查询运营商分类列表", q.Order("hit_count DESC, id DESC").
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

// GetStats 各 category 数量统计 + 待分类队列长度
func (ctl *IspClassificationController) GetStats(c *gin.Context) {
	type row struct {
		Category string
		Cnt      int64
	}
	var rows []row
	ctl.DB.Model(&model.IspClassification{}).
		Select("category, COUNT(*) as cnt").
		Group("category").
		Scan(&rows)

	stats := map[string]int64{
		model.IspCategoryUnknown:     0,
		model.IspCategoryHosting:     0,
		model.IspCategoryMobile:      0,
		model.IspCategoryResidential: 0,
		model.IspCategoryBusiness:    0,
		model.IspCategoryVPN:         0,
		model.IspCategoryProxy:       0,
	}
	for _, r := range rows {
		stats[r.Category] = r.Cnt
	}

	var total int64
	if failDB(c, "统计运营商分类总数", ctl.DB.Model(&model.IspClassification{}).Count(&total).Error) {
		return
	}

	// 待分类队列长度(unknown 且 hit_count >= 5)
	var pending int64
	ctl.DB.Model(&model.IspClassification{}).
		Where("category = ? AND hit_count >= ? AND manual_override = ?",
			model.IspCategoryUnknown, 5, false).
		Count(&pending)

	response.Success(c, gin.H{
		"total":       total,
		"by_category": stats,
		"pending":     pending,
	})
}

// Update 手动校正(设 manual_override=true 后 worker 不再覆盖)
func (ctl *IspClassificationController) Update(c *gin.Context) {
	id := c.Param("id")
	var rec model.IspClassification
	if ctl.DB.First(&rec, id).Error != nil {
		response.Fail(c, 404, "记录不存在")
		return
	}

	var req struct {
		Category       *string `json:"category"`
		Confidence     *int    `json:"confidence"`
		AIReasoning    *string `json:"ai_reasoning"`
		ManualOverride *bool   `json:"manual_override"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}

	updates := map[string]interface{}{}
	if req.Category != nil {
		updates["category"] = *req.Category
		// 用户改了 category 默认置为 manual_override
		updates["manual_override"] = true
		now := time.Now()
		updates["classified_at"] = now
	}
	if req.Confidence != nil {
		updates["confidence"] = *req.Confidence
	}
	if req.AIReasoning != nil {
		updates["ai_reasoning"] = *req.AIReasoning
	}
	if req.ManualOverride != nil {
		updates["manual_override"] = *req.ManualOverride
	}

	if len(updates) > 0 {
		if err := ctl.DB.Model(&rec).Updates(updates).Error; err != nil {
			response.Fail(c, 500, "更新失败: "+err.Error())
			return
		}
		if cls := classifier.Default(); cls != nil {
			cls.InvalidateCache(rec.ASN)
		}
	}
	if failDB(c, "回读运营商分类", ctl.DB.First(&rec, id).Error) {
		return
	}
	response.Success(c, rec)
}

// Reclassify 重置 classified_at,清除手动锁定标志,等待 worker 重新分类
func (ctl *IspClassificationController) Reclassify(c *gin.Context) {
	id := c.Param("id")
	var rec model.IspClassification
	if ctl.DB.First(&rec, id).Error != nil {
		response.Fail(c, 404, "记录不存在")
		return
	}
	if failDB(c, "重置运营商分类", ctl.DB.Model(&rec).Updates(map[string]interface{}{
		"category":        model.IspCategoryUnknown,
		"manual_override": false,
		"classified_at":   nil,
	}).Error) {
		return
	}
	if cls := classifier.Default(); cls != nil {
		cls.InvalidateCache(rec.ASN)
	}
	response.SuccessMsg(c, "已重置为待分类")
}

// CatalogClassify 免 AI 一键使用内置运营商 ASN/名称规则批量识别存量未知运营商
// POST /api/admin/isp/classifications/catalog-classify
func (ctl *IspClassificationController) CatalogClassify(c *gin.Context) {
	var (
		scanned, updated int
		err              error
	)
	if cls := classifier.Default(); cls != nil {
		scanned, updated, err = cls.BackfillCatalog()
	} else {
		scanned, updated, err = classifier.BackfillCatalogDB(ctl.DB, nil)
	}
	if failDB(c, "离线规则批量识别运营商", err) {
		return
	}
	response.Success(c, gin.H{
		"scanned": scanned,
		"updated": updated,
	})
}

// BackfillLogs 将已识别运营商类型回填到历史访客日志与安装明细的 ip_type
// POST /api/admin/isp/classifications/backfill-logs
func (ctl *IspClassificationController) BackfillLogs(c *gin.Context) {
	clickUpdated, installUpdated, err := classifier.BackfillHistoricalIPTypes(ctl.DB)
	if failDB(c, "回填历史访客与安装日志 IP 类型", err) {
		return
	}
	response.Success(c, gin.H{
		"click_logs_updated":   clickUpdated,
		"install_logs_updated": installUpdated,
	})
}

// Delete 删除记录(下次再访问会自动重建)
func (ctl *IspClassificationController) Delete(c *gin.Context) {
	id := c.Param("id")
	var rec model.IspClassification
	if ctl.DB.First(&rec, id).Error != nil {
		response.Fail(c, 404, "记录不存在")
		return
	}
	if failDB(c, "删除运营商分类", ctl.DB.Delete(&rec).Error) {
		return
	}
	if cls := classifier.Default(); cls != nil {
		cls.InvalidateCache(rec.ASN)
	}
	response.SuccessMsg(c, "已删除")
}
