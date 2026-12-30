package model

import "time"

// DeviceFingerprint 设备指纹分类
//
// 主索引是 fingerprint(从 User-Agent 提取的设备描述符,例如:
// "Linux; Android 13; vivo X30" / "iPhone; CPU iPhone OS 17_0 like Mac OS X")
// 同一指纹 = 同一设备型号,AI 异步评估其品牌、型号、系统版本、发布年份等元数据。
type DeviceFingerprint struct {
	ID             uint       `gorm:"primaryKey;autoIncrement" json:"id"`
	Fingerprint    string     `gorm:"type:varchar(500);uniqueIndex:uniq_fp,length:255;not null;comment:UA 提取的设备描述符" json:"fingerprint"`
	UserAgent      string     `gorm:"type:varchar(1000);comment:完整 UA 样本" json:"user_agent"`
	Category       string     `gorm:"type:varchar(20);default:'unknown';index;comment:phone/desktop/tablet/tv/wearable/bot/unknown" json:"category"`
	OS             string     `gorm:"type:varchar(50);default:'';index;comment:操作系统 Android/iOS/Windows/macOS/Linux/HarmonyOS" json:"os"`
	OSVersion      string     `gorm:"type:varchar(30);default:'';index;comment:系统版本 13/17.0/11/14.0" json:"os_version"`
	Brand          string     `gorm:"type:varchar(60);default:'';index;comment:品牌 vivo/Apple/Samsung/Google" json:"brand"`
	Model          string     `gorm:"type:varchar(120);default:'';comment:型号 X30/iPhone 15 Pro/Galaxy S24" json:"model"`
	DeviceName     string     `gorm:"type:varchar(160);default:'';index;comment:友好显示名 'vivo X30' / 'iPhone 15 Pro'" json:"device_name"`
	ReleaseYear    int        `gorm:"default:0;comment:发布年份" json:"release_year"`
	LaunchPrice    string     `gorm:"type:varchar(40);default:'';comment:新机参考发布售价区间(USD)" json:"launch_price"`
	PriceTier      string     `gorm:"type:varchar(20);default:'';index;comment:消费档位 entry/mid/upper_mid/flagship/ultra" json:"price_tier"`
	Confidence     int        `gorm:"default:0;comment:可信度 0-100" json:"confidence"`
	AIModel        string     `gorm:"type:varchar(50);default:'';comment:AI 模型" json:"ai_model"`
	AIReasoning    string     `gorm:"type:text;comment:AI 推理说明" json:"ai_reasoning"`
	HitCount       int64      `gorm:"default:0;index;comment:命中次数" json:"hit_count"`
	ManualOverride bool       `gorm:"default:false;comment:人工锁定" json:"manual_override"`
	FirstSeenAt    time.Time  `gorm:"comment:首次出现" json:"first_seen_at"`
	LastSeenAt     time.Time  `gorm:"comment:最近出现" json:"last_seen_at"`
	ClassifiedAt   *time.Time `gorm:"comment:分类完成时间" json:"classified_at"`
	CreatedAt      time.Time  `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt      time.Time  `gorm:"autoUpdateTime" json:"updated_at"`
}

func (DeviceFingerprint) TableName() string { return "device_fingerprints" }

// 设备分类常量
const (
	DeviceCategoryUnknown  = "unknown"
	DeviceCategoryPhone    = "phone"
	DeviceCategoryDesktop  = "desktop"
	DeviceCategoryTablet   = "tablet"
	DeviceCategoryTV       = "tv"
	DeviceCategoryWearable = "wearable"
	DeviceCategoryBot      = "bot"
)
