package controller

import (
	"log"

	"demosite-api/database"
)

// NormalizePixelConversions 在 AutoMigrate **之前** 调用。
//
// 背景:conversions.transaction_id 从 `string NOT NULL DEFAULT ''`
// 改为 `*string` (nullable),同时加了 (pixel_task_id, transaction_id) UNIQUE INDEX。
// 如果表里已经有 empty-string 的旧数据,AutoMigrate 建 UNIQUE INDEX 时会因为
// 同 pixel 下多个 '' 相等而失败。
//
// 本函数的工作:
//   1. 若 conversions 表不存在 → 直接返回(新库场景)
//   2. 若表存在但 transaction_id 列还是 NOT NULL → 先改为 nullable
//   3. 把所有 '' 的 transaction_id 改成 NULL (MySQL UNIQUE 允许多 NULL)
//
// 全程容错,错误只打日志不 panic —— 最坏情况下 AutoMigrate 会暴露同样的错误。
func NormalizePixelConversions() {
	db := database.DB
	if db == nil {
		return
	}
	// 1. 表不存在 → 跳过(GORM AutoMigrate 会按新 schema 直接建表)
	if !db.Migrator().HasTable("conversions") {
		return
	}

	// 2. 改列为 nullable (幂等:已经是 nullable 时 MySQL 接受无变化)
	if err := db.Exec("ALTER TABLE conversions MODIFY COLUMN transaction_id VARCHAR(120) NULL").Error; err != nil {
		log.Printf("[backfill] conversions.transaction_id ALTER skipped: %v", err)
	}

	// 3. empty → NULL (允许多个 NULL 共存)
	res := db.Exec("UPDATE conversions SET transaction_id = NULL WHERE transaction_id = ''")
	if res.Error != nil {
		log.Printf("[backfill] conversions empty→NULL failed: %v", res.Error)
		return
	}
	if res.RowsAffected > 0 {
		log.Printf("[backfill] normalized %d conversions empty transaction_id → NULL", res.RowsAffected)
	}
}
