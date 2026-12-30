package controller

import (
	"crypto/rand"
	"encoding/base64"
	"strings"
	"time"

	"demosite-api/model"
	"demosite-api/pkg/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type PixelTaskController struct {
	DB *gorm.DB
}

// PixelTaskResponse 列表/详情返回体,额外带上集成基址,
// 前端不必再关心如何拼装 URL。
type PixelTaskResponse struct {
	model.PixelTask
	IntegrationURL string `json:"integration_url"`
}

// === 列表 ===

func (ctl *PixelTaskController) GetList(c *gin.Context) {
	page, pageSize, offset := pageParams(c, 20)
	keyword := c.Query("keyword")
	status := c.Query("status")

	q := ctl.DB.Model(&model.PixelTask{})
	if keyword != "" {
		kw := "%" + keyword + "%"
		q = q.Where("name LIKE ? OR client_name LIKE ? OR client_contact LIKE ? OR token LIKE ?", kw, kw, kw, kw)
	}
	switch status {
	case "active", "paused", "archived":
		q = q.Where("status = ?", status)
	case "", "all":
		q = q.Where("status != ?", "archived")
	}

	var total int64
	if failDB(c, "统计像素任务总数", q.Count(&total).Error) {
		return
	}

	var tasks []model.PixelTask
	if failDB(c, "查询像素任务列表", q.Order("id DESC").
		Offset(offset).Limit(pageSize).Find(&tasks).Error) {
		return
	}

	base := buildIntegrationBase(c)
	list := make([]PixelTaskResponse, 0, len(tasks))
	for _, t := range tasks {
		list = append(list, PixelTaskResponse{PixelTask: t, IntegrationURL: base})
	}

	response.Success(c, gin.H{
		"list":      list,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

// GetOne 详情:任务 + 最近 10 条转化 + 绑定链接列表 + 三种代码片段 + 事件类型分布
func (ctl *PixelTaskController) GetOne(c *gin.Context) {
	id := c.Param("id")
	var task model.PixelTask
	if ctl.DB.First(&task, id).Error != nil {
		response.Fail(c, 404, "pixel task not found")
		return
	}

	var recent []model.Conversion
	if failDB(c, "查询最近转化", ctl.DB.Where("pixel_task_id = ?", task.ID).
		Order("id DESC").Limit(10).Find(&recent).Error) {
		return
	}

	var linkedLinks []model.Link
	ctl.DB.Where("pixel_task_id = ?", task.ID).
		Select("id, short_code, title, original_url, total_clicks, conversions, conversion_rate").
		Find(&linkedLinks)

	type EventBreakdown struct {
		EventType string `json:"event_type"`
		Count     int64  `json:"count"`
	}
	var byEvent []EventBreakdown
	ctl.DB.Model(&model.Conversion{}).
		Select("event_type, COUNT(*) as count").
		Where("pixel_task_id = ?", task.ID).
		Group("event_type").
		Order("count DESC").
		Find(&byEvent)

	base := buildIntegrationBase(c)
	response.Success(c, gin.H{
		"task":         PixelTaskResponse{PixelTask: task, IntegrationURL: base},
		"recent":       recent,
		"linked_links": linkedLinks,
		"snippets":     buildAllSnippets(base, task),
		"by_event":     byEvent,
	})
}

// === 创建 ===

type PixelTaskCreateRequest struct {
	Name          string `json:"name" binding:"required"`
	ClientName    string `json:"client_name"`
	ClientContact string `json:"client_contact"`
	Description   string `json:"description"`
	Color         string `json:"color"`
	Currency      string `json:"currency"`
	PostbackURL   string `json:"postback_url"`
	DedupEnabled  *bool  `json:"dedup_enabled"`
}

func (ctl *PixelTaskController) Create(c *gin.Context) {
	var req PixelTaskCreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid payload")
		return
	}

	task := model.PixelTask{
		Token:         generatePixelToken(),
		Name:          strings.TrimSpace(req.Name),
		ClientName:    strings.TrimSpace(req.ClientName),
		ClientContact: strings.TrimSpace(req.ClientContact),
		Description:   strings.TrimSpace(req.Description),
		Status:        "active",
		Color:         defaultString(req.Color, "#6366f1"),
		Currency:      defaultString(req.Currency, "USD"),
		PostbackURL:   strings.TrimSpace(req.PostbackURL),
		DedupEnabled:  req.DedupEnabled == nil || *req.DedupEnabled,
	}
	if err := ctl.DB.Create(&task).Error; err != nil {
		response.Fail(c, 500, "create failed: "+err.Error())
		return
	}
	response.Success(c, PixelTaskResponse{PixelTask: task, IntegrationURL: buildIntegrationBase(c)})
}

// === 更新 ===

type PixelTaskUpdateRequest struct {
	Name          *string `json:"name"`
	ClientName    *string `json:"client_name"`
	ClientContact *string `json:"client_contact"`
	Description   *string `json:"description"`
	Color         *string `json:"color"`
	Currency      *string `json:"currency"`
	PostbackURL   *string `json:"postback_url"`
	DedupEnabled  *bool   `json:"dedup_enabled"`
	Status        *string `json:"status"`
}

func (ctl *PixelTaskController) Update(c *gin.Context) {
	id := c.Param("id")
	var task model.PixelTask
	if ctl.DB.First(&task, id).Error != nil {
		response.Fail(c, 404, "pixel task not found")
		return
	}

	var req PixelTaskUpdateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid payload")
		return
	}

	updates := map[string]interface{}{}
	if req.Name != nil {
		updates["name"] = *req.Name
	}
	if req.ClientName != nil {
		updates["client_name"] = *req.ClientName
	}
	if req.ClientContact != nil {
		updates["client_contact"] = *req.ClientContact
	}
	if req.Description != nil {
		updates["description"] = *req.Description
	}
	if req.Color != nil {
		updates["color"] = *req.Color
	}
	if req.Currency != nil {
		updates["currency"] = *req.Currency
	}
	if req.PostbackURL != nil {
		updates["postback_url"] = *req.PostbackURL
	}
	if req.DedupEnabled != nil {
		updates["dedup_enabled"] = *req.DedupEnabled
	}
	if req.Status != nil {
		switch *req.Status {
		case "active", "paused", "archived":
			updates["status"] = *req.Status
			if *req.Status == "archived" {
				now := time.Now()
				updates["archived_at"] = &now
			} else {
				updates["archived_at"] = nil
			}
		}
	}

	if len(updates) > 0 {
		if err := ctl.DB.Model(&task).Updates(updates).Error; err != nil {
			response.Fail(c, 500, "update failed: "+err.Error())
			return
		}
	}

	if failDB(c, "回读像素任务", ctl.DB.First(&task, id).Error) {
		return
	}
	response.Success(c, PixelTaskResponse{PixelTask: task, IntegrationURL: buildIntegrationBase(c)})
}

// Archive 归档(软保留数据)
func (ctl *PixelTaskController) Archive(c *gin.Context) {
	id := c.Param("id")
	now := time.Now()
	if err := ctl.DB.Model(&model.PixelTask{}).Where("id = ?", id).
		Updates(map[string]interface{}{"status": "archived", "archived_at": &now}).Error; err != nil {
		response.Fail(c, 500, "archive failed")
		return
	}
	response.SuccessMsg(c, "archived")
}

// Delete 硬删除:连带清理 conversions 和 link.pixel_task_id
func (ctl *PixelTaskController) Delete(c *gin.Context) {
	id := c.Param("id")
	var task model.PixelTask
	if ctl.DB.First(&task, id).Error != nil {
		response.Fail(c, 404, "pixel task not found")
		return
	}
	tx := ctl.DB.Begin()
	if err := tx.Where("pixel_task_id = ?", task.ID).Delete(&model.Conversion{}).Error; err != nil {
		tx.Rollback()
		response.Fail(c, 500, "delete conversions failed: "+err.Error())
		return
	}
	if err := tx.Model(&model.Link{}).Where("pixel_task_id = ?", task.ID).
		Updates(map[string]interface{}{"pixel_task_id": nil, "conversions": 0, "conversion_rate": 0}).Error; err != nil {
		tx.Rollback()
		response.Fail(c, 500, "unbind links failed: "+err.Error())
		return
	}
	if err := tx.Delete(&task).Error; err != nil {
		tx.Rollback()
		response.Fail(c, 500, "delete failed: "+err.Error())
		return
	}
	tx.Commit()
	response.SuccessMsg(c, "deleted")
}

// RegenerateToken 重新生成 token
func (ctl *PixelTaskController) RegenerateToken(c *gin.Context) {
	id := c.Param("id")
	var task model.PixelTask
	if ctl.DB.First(&task, id).Error != nil {
		response.Fail(c, 404, "pixel task not found")
		return
	}
	newToken := generatePixelToken()
	if err := ctl.DB.Model(&task).Update("token", newToken).Error; err != nil {
		response.Fail(c, 500, "regenerate failed")
		return
	}
	task.Token = newToken
	response.Success(c, PixelTaskResponse{PixelTask: task, IntegrationURL: buildIntegrationBase(c)})
}

// GetStats 仪表盘小卡:总任务数 / 活跃 / 今日转化
func (ctl *PixelTaskController) GetStats(c *gin.Context) {
	var total, active int64
	var e dbErrs
	e.add("统计像素任务总数", ctl.DB.Model(&model.PixelTask{}).Count(&total).Error)
	e.add("统计活跃像素任务", ctl.DB.Model(&model.PixelTask{}).Where("status = ?", "active").Count(&active).Error)

	today := time.Now().Format("2006-01-02")
	var todayConversions int64
	e.add("统计今日转化", ctl.DB.Model(&model.Conversion{}).
		Where("DATE(created_at) = ?", today).Count(&todayConversions).Error)
	if e.fail(c) {
		return
	}

	response.Success(c, gin.H{
		"total":             total,
		"active":            active,
		"today_conversions": todayConversions,
	})
}

// === 集成代码片段生成 ===

// buildIntegrationBase 推断当前可访问的基址
// 真实部署中 X-Forwarded-Proto / Host 会由可信代理填写
func buildIntegrationBase(c *gin.Context) string {
	scheme := "http"
	if c.Request.TLS != nil || c.GetHeader("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	return scheme + "://" + c.Request.Host
}

func buildAllSnippets(base string, t model.PixelTask) gin.H {
	return gin.H{
		"image": buildImageSnippet(base, t),
		"js":    buildJSSnippet(base, t),
		"s2s":   buildS2SSnippet(base, t),
	}
}

// buildJSSnippet 对齐 Meta Pixel 风格:
//   - 一段 install 代码(放 <head>,所有页面加载一次)
//   - 多个事件示例(纯事件 / 带价值 / 自定义)
func buildJSSnippet(base string, t model.PixelTask) string {
	currency := t.Currency
	if currency == "" {
		currency = "USD"
	}
	return `<!-- ====== ` + t.Name + ` · DemoSite Pixel ====== -->

<!-- 步骤 1:把下面这段放在落地页 <head> 里,所有页面都加载一次 -->
<script>
  (function(n,e,x,c){n.nx=n.nx||function(){(n.nx.q=n.nx.q||[]).push(arguments)};
   var s=e.createElement(x);s.async=1;s.src=c;
   e.head.appendChild(s)})(window,document,'script','` + base + `/pixel.js');

  nx('init', '` + t.Token + `');
  nx('track', 'PageView');  // 页面浏览事件,每次页面加载都触发
</script>

<!-- 步骤 2:根据你的业务在对应页面/按钮触发对应事件 -->

<!-- 示例 A:购买完成(订单确认页触发) -->
<script>
  nx('track', 'Purchase', {
    value: 99.00,
    currency: '` + currency + `',
    transaction_id: 'ORDER_ID'   // 订单号,用于去重
  });
</script>

<!-- 示例 B:表单提交 / 注册成功 (纯事件,无金额) -->
<script>
  nx('track', 'Lead');
</script>

<!-- 示例 C:加入购物车 (带商品金额) -->
<script>
  nx('track', 'AddToCart', {
    value: 29.99,
    currency: '` + currency + `'
  });
</script>

<!-- 示例 D:自定义事件(任意命名) -->
<script>
  nx('track', 'VideoPlayed', {
    video_id: 'abc123',
    duration: 120
  });
</script>`
}

// buildImageSnippet 对齐 Meta Pixel 的 noscript 模式:多个 <img> 示例
func buildImageSnippet(base string, t model.PixelTask) string {
	return `<!-- ====== ` + t.Name + ` · 纯图片像素 ====== -->

<!-- 示例 A:页面浏览(放在任意 HTML 页面里) -->
<img src="` + base + `/p/` + t.Token + `.gif?event=PageView"
     style="display:none" alt="" />

<!-- 示例 B:购买事件(订单确认页) -->
<img src="` + base + `/p/` + t.Token + `.gif?event=Purchase&value=99.00&tid=ORDER_ID"
     style="display:none" alt="" />

<!-- 示例 C:表单提交(感谢页) -->
<img src="` + base + `/p/` + t.Token + `.gif?event=Lead"
     style="display:none" alt="" />`
}

// buildS2SSnippet 对齐 Meta Conversions API 风格:多事件 curl 示例
func buildS2SSnippet(base string, t model.PixelTask) string {
	endpoint := base + "/api/c/" + t.Token
	return `# ====== ` + t.Name + ` · Server-to-Server API ======
#
# 重要:必须显式传 ip 和 user_agent(终端用户的,不是你服务器的)
# 否则数据会被污染成你服务器的 IP

# 示例 A:购买事件(带金额)
curl -X POST ` + endpoint + ` \
  -H "Content-Type: application/json" \
  -d '{
    "event": "Purchase",
    "value": 99.00,
    "currency": "` + t.Currency + `",
    "transaction_id": "ORDER_ID",
    "click_id": "nx_cid_from_user_session",
    "ip": "END_USER_REAL_IP",
    "user_agent": "END_USER_UA"
  }'

# 示例 B:注册事件(纯事件,无金额)
curl -X POST ` + endpoint + ` \
  -H "Content-Type: application/json" \
  -d '{
    "event": "Registration",
    "ip": "END_USER_REAL_IP",
    "user_agent": "END_USER_UA"
  }'

# 示例 C:自定义事件
curl -X POST ` + endpoint + ` \
  -H "Content-Type: application/json" \
  -d '{
    "event": "SubscriptionUpgrade",
    "value": 299.00,
    "currency": "` + t.Currency + `",
    "ip": "END_USER_REAL_IP",
    "user_agent": "END_USER_UA",
    "meta": { "plan": "pro", "duration": "annual" }
  }'`
}

// === 辅助 ===

// generatePixelToken 24 字节随机 → base64url → "px_" 前缀
func generatePixelToken() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return "px_" + base64.RawURLEncoding.EncodeToString(b)
}

func defaultString(v, def string) string {
	if strings.TrimSpace(v) == "" {
		return def
	}
	return v
}
