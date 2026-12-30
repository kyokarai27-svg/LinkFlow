package classifier

// LookupInput 查询输入(从 GeoIP 结果提取)
type LookupInput struct {
	ASN     string // 形如 "AS15169 Google LLC" 或 "AS15169"
	ISP     string
	Org     string
	Country string
}

// LookupResult 查询结果
type LookupResult struct {
	Found       bool
	Category    string // hosting/mobile/residential/business/vpn/proxy/unknown
	Confidence  int
	AIReasoning string
}

// AIClassification AI 返回的单条分类结果
type AIClassification struct {
	ASN        string `json:"asn"`
	Category   string `json:"category"`
	Confidence int    `json:"confidence"`
	Reasoning  string `json:"reasoning"`
}
