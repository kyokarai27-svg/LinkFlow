package controller

import (
	"fmt"
	"log"

	"demosite-api/database"
	"demosite-api/model"

	"golang.org/x/crypto/bcrypt"
)

// AllModels 返回所有需要 AutoMigrate 的模型。
// main.go 正常启动与安装向导都复用这一份,避免两处模型列表漂移。
func AllModels() []interface{} {
	return []interface{}{
		&model.Admin{},
		&model.AdminToken{},
		&model.Link{},
		&model.RoutingRule{},
		&model.CloakGroup{},
		&model.CloakRule{},
		&model.CloakCondition{},
		&model.ClickLog{},
		&model.PlatformConfig{},
		&model.Tag{},
		&model.IspClassification{},
		&model.IpBlocklist{},
		&model.DeviceFingerprint{},
		&model.IpGeoCache{},
		&model.PixelTask{},
		&model.Conversion{},
		&model.AppDistribution{},
		&model.AppPackageAsset{},
		&model.PackageInstallLog{},
		&model.ScreenShare{},
	}
}

// BootstrapSchema 建表 + 历史数据规整。
// 调用前必须已设置好 database.DB。正常启动与安装向导共用。
func BootstrapSchema() error {
	// 迁移前清理:conversions.transaction_id empty-string → NULL,
	// 为 (pixel_task_id, transaction_id) UNIQUE INDEX 让路
	NormalizePixelConversions()

	if err := database.Migrate(AllModels()...); err != nil {
		return fmt.Errorf("建表失败: %w", err)
	}

	// 清理已废弃的 value 列(失败不致命,只记日志)
	if database.DB.Migrator().HasColumn(&model.PixelTask{}, "total_value") {
		if err := database.DB.Migrator().DropColumn(&model.PixelTask{}, "total_value"); err != nil {
			log.Printf("[bootstrap] 删除废弃列 pixel_tasks.total_value 失败(忽略): %v", err)
		}
	}
	if database.DB.Migrator().HasColumn(&model.Conversion{}, "value") {
		if err := database.DB.Migrator().DropColumn(&model.Conversion{}, "value"); err != nil {
			log.Printf("[bootstrap] 删除废弃列 conversions.value 失败(忽略): %v", err)
		}
	}
	return nil
}

// CreateAdmin 用指定账号密码创建管理员(安装向导用)。
// 密码 bcrypt 加密存储。若同名已存在则返回既有记录不报错。
func CreateAdmin(username, password string) error {
	var count int64
	if err := database.DB.Model(&model.Admin{}).Where("username = ?", username).
		Count(&count).Error; err != nil {
		return fmt.Errorf("查询管理员是否已存在失败: %w", err)
	}
	if count > 0 {
		return nil
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return database.DB.Create(&model.Admin{
		Username: username,
		Password: string(hash),
		Email:    "",
		Status:   1,
	}).Error
}
