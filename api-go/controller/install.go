package controller

import (
	"strings"
	"time"

	"demosite-api/config"
	"demosite-api/database"
	"demosite-api/pkg/installer"
	"demosite-api/pkg/response"

	"github.com/gin-gonic/gin"
)

// InstallController 首次运行的网页安装向导接口。
// 仅在「未安装」模式下注册 test-db / install;装完自我重启后这些接口不再存在。
type InstallController struct {
	// Port 当前运行端口,写入 .env 时沿用(向导里不改端口,宝塔已绑定)
	Port string
}

type dbForm struct {
	Host     string `json:"host"`
	Port     string `json:"port"`
	User     string `json:"user"`
	Password string `json:"password"`
	Name     string `json:"name"`
}

func (f dbForm) toConfig() *config.Config {
	return &config.Config{
		DBHost: strings.TrimSpace(f.Host),
		DBPort: strings.TrimSpace(f.Port),
		DBUser: strings.TrimSpace(f.User),
		DBPass: f.Password,
		DBName: strings.TrimSpace(f.Name),
	}
}

func (f dbForm) valid() (string, bool) {
	if f.Host == "" || f.Port == "" || f.User == "" || f.Name == "" {
		return "数据库主机 / 端口 / 用户 / 库名不能为空", false
	}
	return "", true
}

// StatusInstall 未安装模式下恒返回 {installed:false}。
// (已安装模式由 router.Setup 注册的同名路由返回 true。)
func (ic *InstallController) StatusInstall(c *gin.Context) {
	response.Success(c, gin.H{"installed": false})
}

// TestDB 测试数据库连接。
func (ic *InstallController) TestDB(c *gin.Context) {
	var f dbForm
	if err := c.ShouldBindJSON(&f); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	if msg, ok := f.valid(); !ok {
		response.BadRequest(c, msg)
		return
	}
	db, err := database.TryConnect(f.toConfig())
	if err != nil {
		response.Fail(c, 400, "连接失败:"+err.Error())
		return
	}
	if sqlDB, e := db.DB(); e == nil {
		_ = sqlDB.Close()
	}
	response.SuccessMsg(c, "连接成功")
}

// Install 执行安装:连库 → 建表 → 建管理员 → 写 .env → 落锁 → 自我重启。
func (ic *InstallController) Install(c *gin.Context) {
	// 已安装则拒绝(防止重复安装 / 覆盖配置 / 重建管理员)
	if installer.IsInstalled(&config.Config{}) {
		response.Forbidden(c, "系统已安装,不能重复安装", nil)
		return
	}

	var req struct {
		DB    dbForm `json:"db"`
		Admin struct {
			Username string `json:"username"`
			Password string `json:"password"`
		} `json:"admin"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	if msg, ok := req.DB.valid(); !ok {
		response.BadRequest(c, msg)
		return
	}
	req.Admin.Username = strings.TrimSpace(req.Admin.Username)
	if req.Admin.Username == "" {
		response.BadRequest(c, "管理员用户名不能为空")
		return
	}
	if len(req.Admin.Password) < 6 {
		response.BadRequest(c, "管理员密码至少 6 位")
		return
	}

	// 1. 连库(顺带验证凭据)
	db, err := database.TryConnect(req.DB.toConfig())
	if err != nil {
		response.Fail(c, 400, "数据库连接失败:"+err.Error())
		return
	}
	database.DB = db

	// 2. 建表
	if err := BootstrapSchema(); err != nil {
		response.Fail(c, 500, "建表失败(通常是数据库账号缺少 CREATE/ALTER 权限):"+err.Error())
		return
	}

	// 3. 建管理员
	if err := CreateAdmin(req.Admin.Username, req.Admin.Password); err != nil {
		response.Fail(c, 500, "创建管理员失败:"+err.Error())
		return
	}

	// 4. 写 .env
	if err := installer.WriteEnv(installer.EnvParams{
		Port:       ic.Port,
		DBHost:     strings.TrimSpace(req.DB.Host),
		DBPort:     strings.TrimSpace(req.DB.Port),
		DBUser:     strings.TrimSpace(req.DB.User),
		DBPass:     req.DB.Password,
		DBName:     strings.TrimSpace(req.DB.Name),
		CORSOrigin: requestOrigin(c),
	}); err != nil {
		response.Fail(c, 500, "写入配置文件失败(检查目录写权限):"+err.Error())
		return
	}

	// 5. 落安装锁
	if err := installer.WriteLock(); err != nil {
		response.Fail(c, 500, "写入安装锁失败:"+err.Error())
		return
	}

	// 6. 响应成功,随后自我重启进入正常模式
	response.SuccessMsg(c, "安装成功,服务即将重启")
	go func() {
		time.Sleep(1500 * time.Millisecond)
		installer.Restart()
	}()
}

// requestOrigin 从请求还原用户访问来源(scheme://host),写入 CORS 白名单。
func requestOrigin(c *gin.Context) string {
	if o := c.GetHeader("Origin"); o != "" {
		return o
	}
	scheme := "http"
	if proto := c.GetHeader("X-Forwarded-Proto"); proto != "" {
		scheme = proto
	} else if c.Request.TLS != nil {
		scheme = "https"
	}
	if c.Request.Host == "" {
		return ""
	}
	return scheme + "://" + c.Request.Host
}
