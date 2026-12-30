package model

import "time"

// ClickLog 点击日志
//
// 写入时已经从 GeoIP / classifier 内存 cache 拿到了所有富信息,
// 顺手持久化到这里,后续访客日志/分析页面就不依赖运行时 cache,
// 老数据也能正常显示。多 5-7 个字段对 bulk INSERT 影响 < 1%。
type ClickLog struct {
	ID        uint   `gorm:"primaryKey;autoIncrement" json:"id"`
	LinkID    uint   `gorm:"not null;index;comment:链接ID" json:"link_id"`
	ShortCode string `gorm:"type:varchar(20);index;comment:短码" json:"short_code"`
	IP        string `gorm:"type:varchar(45);index;comment:访客IP" json:"ip"`

	// 地理 / 网络
	Country string `gorm:"type:varchar(50);default:'';index;comment:国家 ISO-2" json:"country"`
	Region  string `gorm:"type:varchar(80);default:'';comment:州/省" json:"region"`
	City    string `gorm:"type:varchar(80);default:'';comment:城市" json:"city"`
	ISP     string `gorm:"type:varchar(160);default:'';comment:运营商" json:"isp"`
	ASN     string `gorm:"type:varchar(20);default:'';comment:ASN" json:"asn"`
	IPType  string `gorm:"type:varchar(20);default:'';index;comment:IP 性质 residential/mobile/hosting/vpn/proxy" json:"ip_type"`

	// 设备
	Device            string `gorm:"type:varchar(20);default:'';index;comment:设备类型 phone/desktop/tablet" json:"device"`
	DeviceBrand       string `gorm:"type:varchar(60);default:'';comment:设备品牌" json:"device_brand"`
	DeviceModel       string `gorm:"type:varchar(160);default:'';comment:设备型号" json:"device_model"`
	DevicePriceTier   string `gorm:"type:varchar(20);default:'';index;comment:设备售价档位 ultra/flagship/upper_mid/mid/entry" json:"device_price_tier"`
	DeviceReleaseYear int    `gorm:"default:0;comment:设备发布年份" json:"device_release_year"`
	Browser           string `gorm:"type:varchar(50);default:'';comment:浏览器" json:"browser"`
	OS                string `gorm:"type:varchar(50);default:'';comment:操作系统" json:"os"`
	OSVersion         string `gorm:"type:varchar(30);default:'';comment:系统版本" json:"os_version"`

	// 来源 / 命中
	Referrer     string `gorm:"type:varchar(2048);default:'';comment:来源页" json:"referrer"`
	ReferrerType string `gorm:"type:varchar(20);default:'direct';index;comment:来源类型" json:"referrer_type"`
	RuleID       *uint  `gorm:"comment:命中的分流规则ID" json:"rule_id"`
	CloakRuleID  *uint  `gorm:"comment:命中的斗篷规则ID" json:"cloak_rule_id"`

	// 转化追踪:跳转前注入到目标 URL 的 nx_cid,回流时用它归因
	ClickID string `gorm:"type:varchar(64);default:'';index;comment:点击 ID (nx_cid)" json:"click_id"`

	// 原始请求头(用于详情页排查复杂场景)
	UserAgent      string `gorm:"type:varchar(500);default:'';comment:原始 User-Agent" json:"user_agent"`
	AcceptLanguage string `gorm:"type:varchar(120);default:'';comment:Accept-Language 头" json:"accept_language"`

	CreatedAt time.Time `gorm:"autoCreateTime;index" json:"created_at"`
}

func (ClickLog) TableName() string { return "click_logs" }
