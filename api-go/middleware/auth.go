package middleware

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"strings"
	"sync"
	"time"

	"demosite-api/model"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// jwtSecret 不再有"看似可用"的硬编码默认值。
// 启动时必须通过 SetJWTSecret / InitPersistentJWTSecret 显式设置;
// release 模式未配置 JWT_SECRET 环境变量时 fatal 退出;
// dev 模式优先持久化到 platform_configs(category="auth_jwt"),确保重启后端登录会话不失效。
var (
	jwtSecretMu sync.RWMutex
	jwtSecret   string
)

// SetJWTSecret 设置 JWT 密钥
// 启动 main.go 时调用,从 env JWT_SECRET 读取
func SetJWTSecret(secret string, releaseMode bool) {
	secret = strings.TrimSpace(secret)
	if secret != "" {
		jwtSecretMu.Lock()
		jwtSecret = secret
		jwtSecretMu.Unlock()
		return
	}
	if releaseMode {
		log.Fatal("[security] JWT_SECRET 必须在生产环境(GIN_MODE=release)显式设置,启动中止")
	}
	// 尚未连接数据库前的临时 dev 密钥;runApp 建表后会由 InitPersistentJWTSecret 接管并持久化
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	jwtSecretMu.Lock()
	jwtSecret = hex.EncodeToString(b)
	jwtSecretMu.Unlock()
}

// InitPersistentJWTSecret 在数据库就绪后初始化持久化的 JWT 签名密钥:
//   - 若显式配置了 JWT_SECRET 环境变量,直接使用环境变量
//   - 若为 release 模式且未设置 JWT_SECRET,严格 Fail-Closed 终止启动
//   - 若为非 release 模式且未设置 JWT_SECRET,将随机生成的 256-bit 密钥原子持久化到 platform_configs(auth_jwt),
//     避免每次重启后端生成新密钥导致所有已登录管理员会话失效
func InitPersistentJWTSecret(db *gorm.DB, envSecret string, releaseMode bool) {
	envSecret = strings.TrimSpace(envSecret)
	if envSecret != "" {
		SetJWTSecret(envSecret, releaseMode)
		return
	}
	if releaseMode {
		log.Fatal("[security] JWT_SECRET 必须在生产环境(GIN_MODE=release)显式设置,启动中止")
	}
	if db == nil {
		SetJWTSecret("", false)
		return
	}

	type authJWTPayload struct {
		Secret string `json:"secret"`
	}

	loadFromDB := func() (string, error) {
		var row model.PlatformConfig
		if err := db.Where("category = ?", "auth_jwt").First(&row).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return "", nil
			}
			return "", err
		}
		var payload authJWTPayload
		if err := json.Unmarshal([]byte(row.Data), &payload); err != nil {
			return "", err
		}
		return strings.TrimSpace(payload.Secret), nil
	}

	existing, loadErr := loadFromDB()
	if loadErr != nil {
		log.Printf("[security] 警告: 从数据库读取持久化 JWT 密钥失败(%v), 本次启动回退为临时内存密钥(重启后端后登录会话将失效)", loadErr)
		SetJWTSecret("", false)
		return
	}
	if existing != "" {
		jwtSecretMu.Lock()
		jwtSecret = existing
		jwtSecretMu.Unlock()
		log.Println("[security] 已从数据库加载持久化 JWT 密钥(重启后端保持登录状态)")
		return
	}

	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		log.Printf("[security] 生成持久化 JWT 密钥失败: %v", err)
		SetJWTSecret("", false)
		return
	}
	generated := hex.EncodeToString(b)
	raw, _ := json.Marshal(authJWTPayload{Secret: generated})
	createErr := db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "category"}},
		DoNothing: true,
	}).Create(&model.PlatformConfig{
		Category:  "auth_jwt",
		Data:      string(raw),
		UpdatedAt: time.Now(),
	}).Error

	// 并发启动时重新回读数据库,保证多实例收敛到同一把密钥;若写入或回读失败则明确告警而非误报已持久化
	finalSecret, readErr := loadFromDB()
	persisted := createErr == nil && readErr == nil && finalSecret != ""
	if !persisted {
		finalSecret = generated
	}
	jwtSecretMu.Lock()
	jwtSecret = finalSecret
	jwtSecretMu.Unlock()
	if persisted {
		log.Println("[security] 已生成并持久化 JWT 密钥至数据库(重启后端保持登录状态;生产部署仍建议设置 JWT_SECRET 环境变量)")
	} else {
		log.Printf("[security] 警告: 持久化 JWT 密钥至数据库失败(createErr=%v readErr=%v), 本次启动回退为临时内存密钥(重启后端后登录会话将失效)", createErr, readErr)
	}
}

// AdminClaims JWT 载荷
type AdminClaims struct {
	AdminID  uint   `json:"admin_id"`
	Username string `json:"username"`
	jwt.RegisteredClaims
}

// GenerateAdminToken 生成默认有效期(7 天)的管理员 JWT 令牌
func GenerateAdminToken(adminID uint, username string) (string, time.Time, error) {
	return GenerateAdminTokenWithTTL(adminID, username, 7*24*time.Hour)
}

// GenerateAdminTokenWithTTL 生成指定有效期的管理员 JWT 令牌(统一使用本地时钟与 DB DSN loc=Local 对齐)
func GenerateAdminTokenWithTTL(adminID uint, username string, ttl time.Duration) (string, time.Time, error) {
	if ttl <= 0 {
		ttl = 7 * 24 * time.Hour
	}
	now := time.Now()
	expiresAt := now.Add(ttl)
	claims := AdminClaims{
		AdminID:  adminID,
		Username: username,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			IssuedAt:  jwt.NewNumericDate(now),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString([]byte(effectiveSecret()))
	return signed, expiresAt, err
}

func effectiveSecret() string {
	jwtSecretMu.RLock()
	defer jwtSecretMu.RUnlock()
	return jwtSecret
}

// AdminAuth 管理员认证中间件
func AdminAuth(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		tokenStr := extractToken(c)
		if tokenStr == "" {
			c.JSON(401, gin.H{"code": 401, "message": "未登录"})
			c.Abort()
			return
		}

		claims := &AdminClaims{}
		token, err := jwt.ParseWithClaims(tokenStr, claims, func(t *jwt.Token) (interface{}, error) {
			return []byte(effectiveSecret()), nil
		})
		if err != nil || !token.Valid {
			c.JSON(401, gin.H{"code": 401, "message": "令牌无效"})
			c.Abort()
			return
		}

		// 验证令牌在数据库中存在(带 5s 超时,避免 DB 卡顿拖死整个鉴权)
		// 严格区分 DB 瞬态故障(503)与明确令牌失效(401),避免重启/抖动误踢在线会话
		ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
		defer cancel()
		var count int64
		if err := db.WithContext(ctx).Model(&model.AdminToken{}).
			Where("token = ? AND admin_id = ? AND expires_at > ?", tokenStr, claims.AdminID, time.Now()).
			Count(&count).Error; err != nil {
			c.JSON(503, gin.H{"code": 503, "message": "认证服务暂时不可用，请稍后重试"})
			c.Abort()
			return
		}
		if count == 0 {
			c.JSON(401, gin.H{"code": 401, "message": "令牌已过期"})
			c.Abort()
			return
		}

		c.Set("admin_id", claims.AdminID)
		c.Set("admin_username", claims.Username)
		c.Next()
	}
}

func extractToken(c *gin.Context) string {
	auth := c.GetHeader("Authorization")
	if strings.HasPrefix(auth, "Bearer ") {
		return auth[7:]
	}
	return ""
}
