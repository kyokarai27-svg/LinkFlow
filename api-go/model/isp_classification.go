package model

import "time"

// IspClassification 运营商/ASN 分类记录
//
// 设计要点:
//   - 主索引是 ASN(全球唯一,稳定),原始 ISP 字符串保留作为展示
//   - category 由 AI 异步评估;首次见到的 ASN 默认 unknown 并放行
//   - hit_count 累计,达到阈值后才送给 AI 分类(避免昙花一现的 ASN 浪费 token)
//   - manual_override 表示管理员手动校正,设为 true 后 worker 不再覆盖
//   - confidence 0-100,AI 自评可信度;低于阈值可视为待人工复核
type IspClassification struct {
	ID              uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	ASN             string    `gorm:"type:varchar(20);uniqueIndex;comment:ASN 编号 (e.g. AS15169)" json:"asn"`
	ISP             string    `gorm:"type:varchar(255);index;comment:ISP 名称" json:"isp"`
	Org             string    `gorm:"type:varchar(255);comment:组织名" json:"org"`
	Country         string    `gorm:"type:varchar(2);index;comment:国家 ISO-2" json:"country"`
	Category        string    `gorm:"type:varchar(20);default:'unknown';index;comment:分类 hosting/mobile/residential/business/vpn/proxy/unknown" json:"category"`
	Confidence      int       `gorm:"default:0;comment:可信度 0-100" json:"confidence"`
	AIModel         string    `gorm:"type:varchar(50);default:'';comment:分类用的 AI 模型" json:"ai_model"`
	AIReasoning     string    `gorm:"type:text;comment:AI 推理说明" json:"ai_reasoning"`
	HitCount        int64     `gorm:"default:0;index;comment:累计命中次数" json:"hit_count"`
	ManualOverride  bool      `gorm:"default:false;comment:是否人工校正" json:"manual_override"`
	FirstSeenAt     time.Time `gorm:"comment:首次出现时间" json:"first_seen_at"`
	LastSeenAt      time.Time `gorm:"comment:最近出现时间" json:"last_seen_at"`
	ClassifiedAt    *time.Time `gorm:"comment:分类完成时间" json:"classified_at"`
	CreatedAt       time.Time `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt       time.Time `gorm:"autoUpdateTime" json:"updated_at"`
}

func (IspClassification) TableName() string { return "isp_classifications" }

// 分类常量
const (
	IspCategoryUnknown     = "unknown"
	IspCategoryHosting     = "hosting"     // 云服务商 / 数据中心 / VPS
	IspCategoryMobile      = "mobile"      // 移动运营商
	IspCategoryResidential = "residential" // 家用宽带 ISP
	IspCategoryBusiness    = "business"    // 企业/学校专线
	IspCategoryVPN         = "vpn"         // 已知 VPN 服务商
	IspCategoryProxy       = "proxy"       // 已知代理服务商
)
