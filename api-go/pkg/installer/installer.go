// Package installer 负责首次运行的网页安装向导:检测是否已安装、
// 写入 .env 配置、落 installed.lock 锁、装完自我重启(syscall.Exec)。
package installer

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"syscall"

	"demosite-api/config"
	"demosite-api/database"
	"demosite-api/model"
)

const lockName = "installed.lock"

// baseDir 返回可执行文件所在目录;.env 与 installed.lock 都放这里,
// 和 config/dotenv.go 的加载目录、start.sh 的运行目录保持一致。
func baseDir() string {
	if exe, err := os.Executable(); err == nil {
		if dir := filepath.Dir(exe); dir != "" {
			return dir
		}
	}
	return "."
}

// LockPath installed.lock 的绝对路径。
func LockPath() string { return filepath.Join(baseDir(), lockName) }

// EnvPath .env 的绝对路径。
func EnvPath() string { return filepath.Join(baseDir(), ".env") }

func lockExists() bool {
	_, err := os.Stat(LockPath())
	return err == nil
}

// IsInstalled 判定是否已完成安装:
//  1. 存在 installed.lock → 已装。
//  2. 否则:能用现有配置连上库、且 admins 表已有账号 → 判为已装并补写锁
//     (兼容 1.1.16 及更早、手工配好 .env 的老部署,不会突然弹安装页)。
//  3. 其余情况 → 未安装,进入安装向导。
func IsInstalled(cfg *config.Config) bool {
	if lockExists() {
		return true
	}
	// 没有任何 DB 配置,肯定还没装
	if cfg.DBUser == "" {
		return false
	}
	db, err := database.TryConnect(cfg)
	if err != nil {
		return false
	}
	// 用完即关,避免连接泄漏(安装向导模式下不常驻这个连接)
	defer func() {
		if sqlDB, e := db.DB(); e == nil {
			_ = sqlDB.Close()
		}
	}()
	var count int64
	if err := db.Model(&model.Admin{}).Count(&count).Error; err != nil {
		return false
	}
	if count > 0 {
		_ = WriteLock() // 老部署补锁,下次启动免探测
		return true
	}
	return false
}

// WriteLock 落安装锁。
func WriteLock() error {
	return os.WriteFile(LockPath(), []byte("installed\n"), 0644)
}

// GenSecret 生成 32 字节(64 hex)随机密钥,用作 JWT_SECRET。
func GenSecret() string {
	b := make([]byte, 32)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// EnvParams 写 .env 需要的字段(端口沿用当前运行端口,不在向导里改)。
type EnvParams struct {
	Port       string
	DBHost     string
	DBPort     string
	DBUser     string
	DBPass     string
	DBName     string
	CORSOrigin string // 访问来源,如 https://link.example.com
	JWTSecret  string // 为空则自动生成
}

// WriteEnv 生成一份完整的生产 .env(覆盖式写入,权限 600)。
// 与 install.sh 生成的 .env 结构一致。
func WriteEnv(p EnvParams) error {
	if p.JWTSecret == "" {
		p.JWTSecret = GenSecret()
	}
	if p.CORSOrigin == "" {
		p.CORSOrigin = "*"
	}
	content := fmt.Sprintf(`# === 生产配置(网页安装向导生成)===
# 修改后重启服务生效

# --- 服务端口 ---
PORT=%s
GIN_MODE=release

# --- 数据库 ---
DB_HOST=%s
DB_PORT=%s
DB_USER=%s
DB_PASS=%s
DB_NAME=%s

# --- JWT 签名密钥(安装时随机生成)---
JWT_SECRET=%s

# --- CORS 允许的前端源 ---
CORS_ALLOWED_ORIGINS=%s

# --- 可信代理(反代在本机)---
TRUSTED_PROXIES=127.0.0.1,::1,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,fc00::/7

# --- 真实 IP 检测模式(可后台热切换)auto/cloudflare/akamai/nginx/direct ---
TRUSTED_PLATFORM=auto

# --- Redis(可选,留空退化为进程内缓存)---
# REDIS_ADDR=127.0.0.1:6379
# REDIS_PASSWORD=
# REDIS_DB=0
`, p.Port, p.DBHost, p.DBPort, p.DBUser, p.DBPass, p.DBName, p.JWTSecret, p.CORSOrigin)

	if err := os.WriteFile(EnvPath(), []byte(content), 0600); err != nil {
		return err
	}
	return nil
}

// Restart 用 syscall.Exec 自我重启:替换当前进程镜像,PID 不变,
// 重新读取新写入的 .env 以「已安装」模式启动。不依赖外部守护的 autorestart。
func Restart() {
	exe, err := os.Executable()
	if err != nil {
		log.Printf("[installer] 无法定位自身可执行文件,改为退出交由守护拉起: %v", err)
		os.Exit(0)
	}
	log.Println("[installer] 安装完成,自我重启中…")
	if err := syscall.Exec(exe, os.Args, os.Environ()); err != nil {
		// Exec 失败(极少),退出交给宝塔/supervisor 守护拉起
		log.Printf("[installer] syscall.Exec 失败,改为退出: %v", err)
		os.Exit(0)
	}
}
