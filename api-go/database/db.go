package database

import (
	"fmt"
	"log"
	"os"
	"time"

	"demosite-api/config"

	"github.com/redis/go-redis/v9"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var (
	DB    *gorm.DB
	Redis *redis.Client // nil 表示未启用 Redis
)

// TryConnect 尝试连接数据库并 Ping 验证,失败返回 error(不退出进程)。
// 供安装向导「测试连接」/「是否已安装」检测复用。
func TryConnect(cfg *config.Config) (*gorm.DB, error) {
	dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		cfg.DBUser, cfg.DBPass, cfg.DBHost, cfg.DBPort, cfg.DBName,
	)
	gormLogger := logger.New(
		log.New(os.Stdout, "\r\n", log.LstdFlags),
		logger.Config{
			SlowThreshold:             200 * time.Millisecond,
			LogLevel:                  logger.Warn,
			IgnoreRecordNotFoundError: true,
			Colorful:                  false,
		},
	)
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		Logger: gormLogger,
		// 由应用层负责引用完整性,避免 AutoMigrate 在老数据上加外键约束失败
		DisableForeignKeyConstraintWhenMigrating: true,
	})
	if err != nil {
		return nil, err
	}
	// 主动 Ping,确认连接真的可用(gorm.Open 是惰性的)
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	if err := sqlDB.Ping(); err != nil {
		return nil, err
	}
	return db, nil
}

func Init(cfg *config.Config) {
	db, err := TryConnect(cfg)
	if err != nil {
		log.Fatalf("[database] 连接失败: %v", err)
	}
	applyPool(db, cfg.DBPool)
	DB = db
	log.Println("[database] 连接成功")
}

// applyPool 配置连接池。
//
// 不配的话 Go 默认 MaxIdleConns=2、MaxOpenConns 无限:
//   - 空闲连接只留 2 条 → 并发一上来,第 3 个以后的查询每次都要重新
//     建 TCP + 走 MySQL 认证握手(~1-3ms),这个开销比查询本身还大
//   - 打开数无上限 → 峰值时连接数疯涨,撞穿 MySQL max_connections(默认 151)
//     后续所有查询直接报 "Too many connections"
//
// 只在 Init 里调用;TryConnect 保持成纯粹的连通性探针(安装向导会拿它做一次性测试)。
func applyPool(db *gorm.DB, p config.DBPoolConfig) {
	sqlDB, err := db.DB()
	if err != nil {
		log.Printf("[database] 取 *sql.DB 失败,连接池保持默认值: %v", err)
		return
	}
	sqlDB.SetMaxOpenConns(p.MaxOpenConns)
	sqlDB.SetMaxIdleConns(p.MaxIdleConns)
	sqlDB.SetConnMaxLifetime(p.ConnMaxLifetime)
	sqlDB.SetConnMaxIdleTime(p.ConnMaxIdleTime)
	log.Printf("[database] 连接池: max_open=%d max_idle=%d max_lifetime=%v max_idle_time=%v",
		p.MaxOpenConns, p.MaxIdleConns, p.ConnMaxLifetime, p.ConnMaxIdleTime)
}

// Migrate 建表/改表。返回错误交由调用方决定是否致命 ——
// 改造前这里只 log.Printf 就返回,建表失败后服务照样起来,后续所有查询
// 都在不存在的表上失败,用户只能看到一堆语义完全无关的报错。
func Migrate(models ...interface{}) error {
	if err := DB.AutoMigrate(models...); err != nil {
		log.Printf("[database] 迁移失败: %v", err)
		return err
	}
	return nil
}
