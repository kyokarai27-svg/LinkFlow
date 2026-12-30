package deviceclassifier

import (
	"log"
	"strings"
	"time"

	"demosite-api/model"

	"gorm.io/gorm"
)

// ExtractFingerprint 从完整 User-Agent 提取设备指纹
//
// 例如:
//
//	"Mozilla/5.0 (Linux; Android 13; vivo X30 Build/TP1A.220624.014; wv) AppleWebKit/537.36"
//	  → "Linux; Android 13; vivo X30"
//	"Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15"
//	  → "iPhone; CPU iPhone OS 17_0 like Mac OS X"
//
// 同一设备型号的指纹应该稳定,即使浏览器版本/build 变化也不影响
func ExtractFingerprint(ua string) string {
	ua = strings.TrimSpace(ua)
	if ua == "" {
		return ""
	}
	// 找第一个 "(" 和匹配的 ")"
	start := strings.Index(ua, "(")
	if start < 0 {
		return ""
	}
	rest := ua[start+1:]
	end := strings.Index(rest, ")")
	if end < 0 {
		return ""
	}
	raw := rest[:end]
	return normalizeFingerprint(raw)
}

func normalizeFingerprint(raw string) string {
	raw = strings.TrimSpace(raw)
	// 去掉 Build/xxxx 段
	if idx := strings.Index(raw, "Build/"); idx >= 0 {
		raw = strings.TrimSpace(raw[:idx])
	}
	// 去掉尾部的 ; wv 之类
	raw = strings.TrimRight(raw, ";, ")
	// 去除多余空白
	parts := strings.Split(raw, ";")
	cleaned := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" || p == "wv" || p == "K" {
			continue
		}
		cleaned = append(cleaned, p)
	}
	out := strings.Join(cleaned, "; ")
	// 防止过长(数据库字段 varchar 500)，按 rune 截断避免切碎多字节 UTF-8
	return truncStr(out, 480)
}

// upsertHit 找到/创建一条记录并增加 hit_count
// 返回当前记录(可能是 unknown)
func upsertHit(db *gorm.DB, fingerprint, ua string) (*model.DeviceFingerprint, error) {
	if fingerprint == "" {
		return nil, nil
	}
	now := time.Now()
	var rec model.DeviceFingerprint
	err := db.Where("fingerprint = ?", fingerprint).First(&rec).Error
	if err == gorm.ErrRecordNotFound {
		// UA 按 rune 截断，避免多字节 UTF-8 半字符切片
		uaSample := truncStr(ua, 950)
		rec = model.DeviceFingerprint{
			Fingerprint: truncStr(fingerprint, 480),
			UserAgent:   uaSample,
			Category:    model.DeviceCategoryUnknown,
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

	updates := map[string]interface{}{
		"hit_count":    gorm.Expr("hit_count + 1"),
		"last_seen_at": now,
	}
	// 命中计数更新失败不影响本次查询结果,但不能悄悄丢掉
	if err := db.Model(&rec).Updates(updates).Error; err != nil {
		log.Printf("[deviceclassifier] 更新指纹 id=%d 命中计数失败: %v", rec.ID, err)
	}
	rec.HitCount++
	return &rec, nil
}
