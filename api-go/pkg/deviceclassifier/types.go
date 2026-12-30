package deviceclassifier

// LookupResult 同步查询返回(redirect 路径调用)
type LookupResult struct {
	Found       bool
	Fingerprint string
	Category    string // phone / desktop / tablet / tv / wearable / bot / unknown
	OS          string
	OSVersion   string
	Brand       string
	Model       string
	DeviceName  string
	ReleaseYear int
	LaunchPrice string
	PriceTier   string
	Confidence  int
}

// AIClassification AI 返回的单条分类结果
type AIClassification struct {
	Fingerprint string `json:"fingerprint"`
	Category    string `json:"category"`
	OS          string `json:"os"`
	OSVersion   string `json:"os_version"`
	Brand       string `json:"brand"`
	Model       string `json:"model"`
	DeviceName  string `json:"device_name"`
	ReleaseYear int    `json:"release_year"`
	Confidence  int    `json:"confidence"`
	Reasoning   string `json:"reasoning"`
}
