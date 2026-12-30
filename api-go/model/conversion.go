package model

import "time"

// Conversion 像素转化事件
//
// 每次 pixel fire 写一条,字段与 click_log 刻意保持对齐,
// 便于后续做同维度对比(按国家 / 设备 / 运营商的转化率分析)。
//
// 去重通过 (pixel_task_id, transaction_id) **联合唯一索引** 实现。
// 关键:transaction_id 用 *string 类型,空值存为 NULL。
// MySQL UNIQUE INDEX 把多个 NULL 视为不同值 → 不带 tid 的事件可以任意重复入库,
// 带了相同 tid 的事件会命中 ON CONFLICT DO NOTHING,永远不会双写。
type Conversion struct {
	ID            uint    `gorm:"primaryKey;autoIncrement" json:"id"`
	PixelTaskID   uint    `gorm:"not null;uniqueIndex:idx_pixel_tid,priority:1;index;comment:像素任务ID" json:"pixel_task_id"`
	EventType     string  `gorm:"type:varchar(40);default:'Purchase';index;comment:事件类型" json:"event_type"`
	Currency      string  `gorm:"type:varchar(8);default:'USD';comment:货币" json:"currency"`
	TransactionID *string `gorm:"type:varchar(120);uniqueIndex:idx_pixel_tid,priority:2;comment:去重键(订单号,NULL=不去重)" json:"transaction_id"`

	// 归因:关联到短链点击
	ClickID   string `gorm:"type:varchar(64);default:'';index;comment:点击 ID (nx_cid)" json:"click_id"`
	ShortCode string `gorm:"type:varchar(20);default:'';index;comment:来源短码" json:"short_code"`
	LinkID    *uint  `gorm:"index;comment:来源链接ID" json:"link_id"`

	// 访客身份(由服务端从请求里读)
	IP                string `gorm:"type:varchar(45);index;comment:访客IP" json:"ip"`
	Country           string `gorm:"type:varchar(50);default:'';index;comment:国家 ISO-2" json:"country"`
	Region            string `gorm:"type:varchar(80);default:'';comment:州/省" json:"region"`
	City              string `gorm:"type:varchar(80);default:'';comment:城市" json:"city"`
	ISP               string `gorm:"type:varchar(160);default:'';comment:运营商" json:"isp"`
	ASN               string `gorm:"type:varchar(20);default:'';comment:ASN" json:"asn"`
	IPType            string `gorm:"type:varchar(20);default:'';comment:IP 性质" json:"ip_type"`
	Device            string `gorm:"type:varchar(20);default:'';comment:设备类型" json:"device"`
	DeviceBrand       string `gorm:"type:varchar(60);default:'';comment:品牌" json:"device_brand"`
	DeviceModel       string `gorm:"type:varchar(160);default:'';comment:型号" json:"device_model"`
	DevicePriceTier   string `gorm:"type:varchar(20);default:'';index;comment:设备售价档位" json:"device_price_tier"`
	DeviceReleaseYear int    `gorm:"default:0;comment:设备发布年份" json:"device_release_year"`
	Browser           string `gorm:"type:varchar(50);default:'';comment:浏览器" json:"browser"`
	OS                string `gorm:"type:varchar(50);default:'';comment:操作系统" json:"os"`
	OSVersion         string `gorm:"type:varchar(30);default:'';comment:系统版本" json:"os_version"`
	UserAgent         string `gorm:"type:varchar(500);default:'';comment:UA" json:"user_agent"`
	AcceptLanguage    string `gorm:"type:varchar(120);default:'';comment:语言头" json:"accept_language"`
	Referer           string `gorm:"type:varchar(500);default:'';comment:来源页" json:"referer"`

	// 客户端自传
	PageURL      string `gorm:"type:varchar(500);default:'';comment:触发页面 URL" json:"page_url"`
	PageTitle    string `gorm:"type:varchar(200);default:'';comment:触发页面标题" json:"page_title"`
	ScreenWidth  int    `gorm:"default:0;comment:屏幕宽" json:"screen_width"`
	ScreenHeight int    `gorm:"default:0;comment:屏幕高" json:"screen_height"`
	Timezone     string `gorm:"type:varchar(60);default:'';comment:客户端时区" json:"timezone"`
	Meta         string `gorm:"type:text;comment:额外参数 JSON" json:"meta"`

	// 集成方式 image / js / s2s
	Source string `gorm:"type:varchar(10);default:'';comment:触发方式" json:"source"`

	CreatedAt time.Time `gorm:"autoCreateTime;index" json:"created_at"`
}

func (Conversion) TableName() string { return "conversions" }
