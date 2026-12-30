package controller

import (
	"fmt"
	"log"
	"time"

	"demosite-api/database"
	"demosite-api/middleware"
	"demosite-api/model"
	"demosite-api/pkg/response"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type AuthController struct {
	DB *gorm.DB
}

// Login 管理员登录
func (ctl *AuthController) Login(c *gin.Context) {
	var req struct {
		Username string `json:"username" binding:"required"`
		Password string `json:"password" binding:"required"`
		Remember bool   `json:"remember"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请输入用户名和密码")
		return
	}

	var admin model.Admin
	if ctl.DB.Where("username = ?", req.Username).First(&admin).Error != nil {
		response.Fail(c, 401, "用户名或密码错误")
		return
	}

	if admin.Status != 1 {
		response.Fail(c, 403, "账号已禁用")
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(admin.Password), []byte(req.Password)); err != nil {
		response.Fail(c, 401, "用户名或密码错误")
		return
	}

	// 生成令牌(勾选「保持登录」30 天,否则默认 7 天)
	ttl := 7 * 24 * time.Hour
	if req.Remember {
		ttl = 30 * 24 * time.Hour
	}
	tokenStr, expiresAt, err := middleware.GenerateAdminTokenWithTTL(admin.ID, admin.Username, ttl)
	if err != nil {
		response.Fail(c, 500, "生成令牌失败")
		return
	}

	// 保存令牌 —— 这一步失败必须让登录失败:
	// 改造前忽略错误会返回一个没落库的 token,用户"登录成功"但下一个请求就 401。
	if failDB(c, "保存登录令牌", ctl.DB.Create(&model.AdminToken{
		AdminID:   admin.ID,
		Token:     tokenStr,
		ExpiresAt: expiresAt,
	}).Error) {
		return
	}

	// 以下两步是收尾清理,失败不影响本次登录,记日志即可
	logDB("清理过期令牌", ctl.DB.Where("admin_id = ? AND expires_at < ?", admin.ID, time.Now()).
		Delete(&model.AdminToken{}).Error)

	now := time.Now()
	logDB("更新登录记录", ctl.DB.Model(&admin).Updates(map[string]interface{}{
		"last_login_at": now,
		"last_login_ip": c.ClientIP(),
	}).Error)

	response.Success(c, gin.H{
		"token":      tokenStr,
		"expires_at": expiresAt,
		"admin": gin.H{
			"id":       admin.ID,
			"username": admin.Username,
			"email":    admin.Email,
		},
	})
}

// Logout 退出登录
func (ctl *AuthController) Logout(c *gin.Context) {
	token := c.GetHeader("Authorization")
	if len(token) > 7 {
		token = token[7:]
		// 删不掉就说明令牌还有效,不能谎报已退出
		if failDB(c, "删除登录令牌", ctl.DB.Where("token = ?", token).
			Delete(&model.AdminToken{}).Error) {
			return
		}
	}
	response.SuccessMsg(c, "已退出")
}

// GetProfile 获取当前管理员信息
func (ctl *AuthController) GetProfile(c *gin.Context) {
	adminID, _ := c.Get("admin_id")
	var admin model.Admin
	if ctl.DB.First(&admin, adminID).Error != nil {
		response.Fail(c, 404, "管理员不存在")
		return
	}
	response.Success(c, gin.H{
		"id":       admin.ID,
		"username": admin.Username,
		"email":    admin.Email,
	})
}

// UpdateProfile 修改当前登录管理员的用户名 / 密码 / 邮箱。
//
// 强制要求传 current_password 做二次验证;username 和 new_password 至少要改一项。
// 修改密码成功后会删掉该管理员所有已有 token,强制前端重新登录。
func (ctl *AuthController) UpdateProfile(c *gin.Context) {
	adminID, _ := c.Get("admin_id")

	var req struct {
		CurrentPassword string `json:"current_password" binding:"required"`
		Username        string `json:"username"`
		NewPassword     string `json:"new_password"`
		Email           string `json:"email"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请填写当前密码")
		return
	}

	var admin model.Admin
	if ctl.DB.First(&admin, adminID).Error != nil {
		response.Fail(c, 404, "管理员不存在")
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(admin.Password), []byte(req.CurrentPassword)); err != nil {
		response.Fail(c, 401, "当前密码不正确")
		return
	}

	updates := map[string]interface{}{}

	// 用户名
	usernameChanged := false
	if req.Username != "" && req.Username != admin.Username {
		if len(req.Username) < 3 || len(req.Username) > 50 {
			response.BadRequest(c, "用户名长度需在 3~50 个字符之间")
			return
		}
		var exists int64
		if failDB(c, "检查用户名是否被占用", ctl.DB.Model(&model.Admin{}).
			Where("username = ? AND id <> ?", req.Username, admin.ID).
			Count(&exists).Error) {
			return
		}
		if exists > 0 {
			response.Fail(c, 400, "用户名已被占用")
			return
		}
		updates["username"] = req.Username
		usernameChanged = true
	}

	// 邮箱(可清空)
	if req.Email != admin.Email {
		updates["email"] = req.Email
	}

	// 密码
	passwordChanged := false
	if req.NewPassword != "" {
		if len(req.NewPassword) < 6 {
			response.BadRequest(c, "新密码至少 6 位")
			return
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
		if err != nil {
			response.Fail(c, 500, "加密失败")
			return
		}
		updates["password"] = string(hash)
		passwordChanged = true
	}

	if len(updates) == 0 {
		response.BadRequest(c, "未检测到任何修改")
		return
	}

	if err := ctl.DB.Model(&admin).Updates(updates).Error; err != nil {
		response.Fail(c, 500, "保存失败: "+err.Error())
		return
	}

	// 改了密码或用户名 → 清掉所有 token,强制重新登录
	sessionInvalidated := passwordChanged || usernameChanged
	if sessionInvalidated {
		// 改密后必须真的把旧会话清掉,失败要报错,不能让旧 token 继续可用
		if failDB(c, "清除旧会话令牌", ctl.DB.Where("admin_id = ?", admin.ID).
			Delete(&model.AdminToken{}).Error) {
			return
		}
	}

	response.Success(c, gin.H{
		"username":            req.Username,
		"password_changed":    passwordChanged,
		"username_changed":    usernameChanged,
		"session_invalidated": sessionInvalidated,
	})
}

func RequireAdmin() error {
	var count int64
	if err := database.DB.Model(&model.Admin{}).Count(&count).Error; err != nil {
		return fmt.Errorf("查询管理员数量失败: %w", err)
	}
	if count == 0 {
		return fmt.Errorf("未配置管理员，请通过安装向导设置管理员账号")
	}
	return nil
}

// BackfillRoutingRules 为历史 Link 补齐 RoutingRule(没有任何规则时,用 original_url 建一条)
// 合并链接管理与分流后,前端假设每个 Link 至少有 1 条 RoutingRule,这里做一次性数据修补。
func BackfillRoutingRules() {
	var links []model.Link
	if err := database.DB.Find(&links).Error; err != nil {
		log.Printf("[demosite] 补齐 RoutingRule:查询链接失败,跳过本次修补: %v", err)
		return
	}
	if len(links) == 0 {
		return
	}
	// 找出已有规则的 link_id 集合
	var idsWithRules []uint
	if err := database.DB.Model(&model.RoutingRule{}).
		Distinct("link_id").Pluck("link_id", &idsWithRules).Error; err != nil {
		// 这里如果吞掉错误,has 会是空集合,于是给每条链接都重复插一遍规则
		log.Printf("[demosite] 补齐 RoutingRule:查询已有规则失败,跳过本次修补(避免重复插入): %v", err)
		return
	}
	has := make(map[uint]bool, len(idsWithRules))
	for _, id := range idsWithRules {
		has[id] = true
	}

	created := 0
	for _, l := range links {
		if has[l.ID] {
			continue
		}
		if l.OriginalUrl == "" {
			continue
		}
		if err := database.DB.Create(&model.RoutingRule{
			LinkID:    l.ID,
			TargetUrl: l.OriginalUrl,
			Weight:    100,
			IsActive:  true,
		}).Error; err != nil {
			log.Printf("[demosite] 补齐 RoutingRule:link=%d 失败: %v", l.ID, err)
			continue
		}
		created++
	}
	if created > 0 {
		log.Printf("[demosite] 为 %d 条历史链接补齐 RoutingRule", created)
	}
}

// BackfillCloakGroups 把老架构下直接挂在 Link 上或"全局无关联"的斗篷规则迁进一个默认分组
// 只在 cloak_groups 表为空时执行一次,保证幂等。
func BackfillCloakGroups() {
	// 这两次 Count 的错误绝不能吞:失败时 count 保持 0,会被误判成"还没迁移过",
	// 于是重复创建"迁移_默认"分组(表上 name 有唯一索引,后续会一直报错)。
	var groupCount int64
	if err := database.DB.Model(&model.CloakGroup{}).Count(&groupCount).Error; err != nil {
		log.Printf("[demosite] 斗篷迁移:统计分组数失败,跳过本次迁移: %v", err)
		return
	}
	if groupCount > 0 {
		return // 已迁移过
	}

	var ruleCount int64
	if err := database.DB.Model(&model.CloakRule{}).Count(&ruleCount).Error; err != nil {
		log.Printf("[demosite] 斗篷迁移:统计规则数失败,跳过本次迁移: %v", err)
		return
	}
	if ruleCount == 0 {
		return // 没有旧数据
	}

	// 创建默认分组
	defaultGroup := model.CloakGroup{
		Name:        "迁移_默认",
		Description: "从旧版本迁移过来的斗篷规则",
		Color:       "#94a3b8",
		IsActive:    true,
		IsGlobal:    true,
		Priority:    100,
	}
	if err := database.DB.Create(&defaultGroup).Error; err != nil {
		log.Printf("[demosite] 斗篷迁移失败: %v", err)
		return
	}

	// 把所有旧规则迁入默认分组
	if err := database.DB.Model(&model.CloakRule{}).
		Where("group_id IS NULL OR group_id = 0").
		Update("group_id", defaultGroup.ID).Error; err != nil {
		log.Printf("[demosite] 斗篷规则迁移失败: %v", err)
		return
	}
	log.Printf("[demosite] 为 %d 条旧斗篷规则创建默认分组(id=%d)", ruleCount, defaultGroup.ID)
}
