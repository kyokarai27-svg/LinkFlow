package blocklist

// 三档预设(可一键应用)+ 自定义模式

const (
	ModeLoose  = "loose"
	ModeMedium = "medium"
	ModeStrict = "strict"
	ModeCustom = "custom"
)

// PresetLoose 宽松:只拦截非常明显的滥用
var PresetLoose = Detectors{
	RateLimit:  DetectorRule{Enabled: true, Threshold: 60, WindowSeconds: 60, BanSeconds: 1800},     // 60/分 → 30 min
	Scanner:    DetectorRule{Enabled: true, Threshold: 20, WindowSeconds: 60, BanSeconds: 21600},    // 20 短码 → 6 h
	Spam404:    DetectorRule{Enabled: true, Threshold: 50, WindowSeconds: 0, BanSeconds: 43200},     // 累计 50 → 12 h
	CloakAbuse: DetectorRule{Enabled: true, Threshold: 10, WindowSeconds: 1209600, BanSeconds: 86400}, // 14 天内 10 → 24 h
}

// PresetMedium 中等(推荐默认):平衡防御与体验
var PresetMedium = Detectors{
	RateLimit:  DetectorRule{Enabled: true, Threshold: 30, WindowSeconds: 60, BanSeconds: 3600},     // 30/分 → 1 h
	Scanner:    DetectorRule{Enabled: true, Threshold: 10, WindowSeconds: 60, BanSeconds: 86400},    // 10 短码 → 24 h
	Spam404:    DetectorRule{Enabled: true, Threshold: 20, WindowSeconds: 0, BanSeconds: 86400},     // 累计 20 → 24 h
	CloakAbuse: DetectorRule{Enabled: true, Threshold: 5, WindowSeconds: 1209600, BanSeconds: 0},    // 14 天内 5 → 永久
}

// PresetStrict 严格:适合高价值/付费链接,对滥用零容忍
var PresetStrict = Detectors{
	RateLimit:  DetectorRule{Enabled: true, Threshold: 15, WindowSeconds: 60, BanSeconds: 7200},     // 15/分 → 2 h
	Scanner:    DetectorRule{Enabled: true, Threshold: 5, WindowSeconds: 60, BanSeconds: 604800},    // 5 短码 → 7 天
	Spam404:    DetectorRule{Enabled: true, Threshold: 10, WindowSeconds: 0, BanSeconds: 259200},    // 累计 10 → 3 天
	CloakAbuse: DetectorRule{Enabled: true, Threshold: 3, WindowSeconds: 1209600, BanSeconds: 0},    // 14 天内 3 → 永久
}

// DefaultConfig 系统默认配置(中等模式)
func DefaultConfig() Config {
	return Config{
		Enabled:   true,
		Mode:      ModeMedium,
		Detectors: PresetMedium,
	}
}

// PresetByName 按名字取预设
func PresetByName(name string) Detectors {
	switch name {
	case ModeLoose:
		return PresetLoose
	case ModeStrict:
		return PresetStrict
	case ModeCustom:
		return PresetMedium // 自定义起点先用中等
	default: // medium
		return PresetMedium
	}
}
