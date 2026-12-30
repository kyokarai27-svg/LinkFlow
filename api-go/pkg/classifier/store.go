package classifier

import (
	"log"
	"strings"
	"time"

	"demosite-api/model"

	"gorm.io/gorm"
)

// 提取标准化 ASN key:从 "AS15169 Google LLC" 中拿 "AS15169"
// 不带 AS 前缀也兼容(数字加 AS 前缀)
func normalizeASN(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	parts := strings.Fields(raw)
	if len(parts) == 0 {
		return ""
	}
	first := strings.ToUpper(parts[0])
	if strings.HasPrefix(first, "AS") {
		return first
	}
	// 纯数字 → 加 AS 前缀
	if isAllDigits(first) {
		return "AS" + first
	}
	return ""
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// upsertHit 找到/创建一条记录并增加 hit_count + last_seen
// 返回当前记录(可能是 unknown)
func upsertHit(db *gorm.DB, in LookupInput) (*model.IspClassification, error) {
	asn := normalizeASN(in.ASN)
	if asn == "" {
		return nil, nil // 没有 ASN 无法稳定主键,跳过
	}

	now := time.Now()
	var rec model.IspClassification
	err := db.Where("asn = ?", asn).First(&rec).Error
	if err == gorm.ErrRecordNotFound {
		rec = model.IspClassification{
			ASN:         asn,
			ISP:         in.ISP,
			Org:         in.Org,
			Country:     in.Country,
			Category:    model.IspCategoryUnknown,
			HitCount:    1,
			FirstSeenAt: now,
			LastSeenAt:  now,
		}
		if err := db.Create(&rec).Error; err != nil {
			return nil, err
		}
		return &rec, nil
	}
	if err != nil {
		return nil, err
	}

	// 已有记录:hit_count + 1, last_seen 更新
	updates := map[string]interface{}{
		"hit_count":    gorm.Expr("hit_count + 1"),
		"last_seen_at": now,
	}
	// 顺手更新 ISP / Org / Country(以最近一次为准,保持新鲜)
	if in.ISP != "" && rec.ISP != in.ISP {
		updates["isp"] = in.ISP
	}
	if in.Org != "" && rec.Org != in.Org {
		updates["org"] = in.Org
	}
	if in.Country != "" && rec.Country != in.Country {
		updates["country"] = in.Country
	}
	// 命中计数更新失败不影响本次查询结果,但不能悄悄丢掉
	if err := db.Model(&rec).Updates(updates).Error; err != nil {
		log.Printf("[classifier] 更新 ASN=%s 命中计数失败: %v", rec.ASN, err)
	}
	rec.HitCount++
	return &rec, nil
}
