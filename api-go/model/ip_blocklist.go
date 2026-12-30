package model

import "time"

// IpBlocklist IP 黑名单/白名单条目
//
// 同一张表两个语义,reason 区分:
//   - reason='whitelist' 表示白名单,Check 时优先放行
//   - 其它 reason(manual/rate_limit/scanner/404_spam/cloak_abuse)表示拦截
//
// 支持单 IP 和 CIDR 网段(is_cidr 标志);精确 IP 走 map[string]O(1),CIDR 走切片遍历。
type IpBlocklist struct {
	ID         uint       `gorm:"primaryKey;autoIncrement" json:"id"`
	IP         string     `gorm:"type:varchar(50);not null;index;comment:单 IP 或 CIDR" json:"ip"`
	IsCIDR     bool       `gorm:"default:false;comment:是否网段" json:"is_cidr"`
	Reason     string     `gorm:"type:varchar(30);not null;default:'manual';index;comment:类型 manual/rate_limit/scanner/404_spam/cloak_abuse/whitelist" json:"reason"`
	Source     string     `gorm:"type:varchar(60);default:'';comment:来源 admin / detector:xxx" json:"source"`
	Country    string     `gorm:"type:varchar(2);default:'';comment:国家 ISO-2" json:"country"`
	ASN        string     `gorm:"type:varchar(20);default:'';comment:ASN 编号" json:"asn"`
	HitCount   int64      `gorm:"default:0;comment:命中次数" json:"hit_count"`
	LastHitAt  *time.Time `gorm:"comment:最近命中时间" json:"last_hit_at"`
	ExpiresAt  *time.Time `gorm:"index;comment:过期时间(null=永久)" json:"expires_at"`
	Notes      string     `gorm:"type:text;comment:备注" json:"notes"`
	CreatedBy  string     `gorm:"type:varchar(50);default:'';comment:创建者" json:"created_by"`
	CreatedAt  time.Time  `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt  time.Time  `gorm:"autoUpdateTime" json:"updated_at"`
}

func (IpBlocklist) TableName() string { return "ip_blocklist" }

// 拦截原因常量
const (
	BlockReasonManual     = "manual"
	BlockReasonRateLimit  = "rate_limit"
	BlockReasonScanner    = "scanner"
	BlockReason404Spam    = "404_spam"
	BlockReasonCloakAbuse = "cloak_abuse"
	BlockReasonWhitelist  = "whitelist"
)
