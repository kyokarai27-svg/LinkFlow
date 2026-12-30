package model

import "time"

// PackageInstallLog 应用分发全链路下载与安装明细日志
// 无论是否启用安卓安装器都会自动采集：
//   - mode = "direct"    : 未使用安装器（落地页浏览 LandingView / 直连与落地页下载 DirectDownload / iOS OTA Manifest）
//     采集 IP、国家/省市/运营商/ASN/IP类型、平台/架构/版本/通道、UA/OS/设备/浏览器、语言/来源/点击归因
//   - mode = "installer" : 使用安卓安装器（InstallerDownload + 安装器内各阶段上报）
//     除上述网络与设备字段外，还采集稳定硬件设备指纹、匿名安装 ID、屏幕/DPI/内存/存储/电量/网络制式、
//     正式版首次安装时间与更新时间、下载与安装耗时，以及控制台按需开启的授权定位与本机手机号
type PackageInstallLog struct {
	ID            uint    `gorm:"primaryKey;autoIncrement" json:"id"`
	AppID         uint    `gorm:"not null;index:idx_pil_app_created,priority:1;index:idx_pil_app_mode,priority:1;uniqueIndex:idx_pil_app_tid,priority:1;comment:所属应用分发 ID" json:"app_id"`
	AssetID       *uint   `gorm:"index;comment:关联安装包产物 ID" json:"asset_id"`
	TransactionID *string `gorm:"type:varchar(160);uniqueIndex:idx_pil_app_tid,priority:2;comment:幂等去重事务 ID" json:"transaction_id,omitempty"`

	Mode      string `gorm:"type:varchar(20);not null;default:'direct';index:idx_pil_app_mode,priority:2;comment:采集模式 direct/installer" json:"mode"`
	EventType string `gorm:"type:varchar(48);not null;index;comment:事件类型 LandingView/DirectDownload/IOSManifest/InstallerDownload/InstallerOpen/InstallerUpdateFound/InstallerDownloadStart/InstallerDownloadComplete/InstallerInstallPrompt/InstallerInstallSuccess/InstallerLaunchOfficial/InstallerDeviceProfile/InstallerError" json:"event_type"`

	// 网络与地理情报（所有模式均有）
	IP      string `gorm:"type:varchar(64);index;comment:访客/设备 IP" json:"ip"`
	Country string `gorm:"type:varchar(50);default:'';index;comment:国家/地区" json:"country"`
	Region  string `gorm:"type:varchar(80);default:'';comment:省/州" json:"region"`
	City    string `gorm:"type:varchar(80);default:'';comment:城市" json:"city"`
	ISP     string `gorm:"type:varchar(160);default:'';comment:运营商" json:"isp"`
	ASN     string `gorm:"type:varchar(32);default:'';comment:ASN 编号" json:"asn"`
	IPType  string `gorm:"type:varchar(20);default:'';comment:IP 类型 residential/datacenter/proxy" json:"ip_type"`

	// 分发目标版本与文件信息
	Platform    string `gorm:"type:varchar(24);default:'';index;comment:目标平台" json:"platform"`
	Arch        string `gorm:"type:varchar(24);default:'';comment:目标架构" json:"arch"`
	Channel     string `gorm:"type:varchar(24);default:'';comment:发布通道" json:"channel"`
	Version     string `gorm:"type:varchar(64);default:'';comment:目标版本号" json:"version"`
	VersionCode int    `gorm:"default:0;comment:目标版本码" json:"version_code"`
	FileName    string `gorm:"type:varchar(255);default:'';comment:下载文件名" json:"file_name"`
	FileSize    int64  `gorm:"default:0;comment:文件字节数" json:"file_size"`

	// 设备与环境信息（直连模式由 UA+请求头解析，安装器模式由系统真机接口精准补充）
	Device            string `gorm:"type:varchar(32);default:'';comment:设备大类 Mobile/Desktop/Tablet/Bot" json:"device"`
	DeviceBrand       string `gorm:"type:varchar(60);default:'';comment:设备品牌" json:"device_brand"`
	DeviceModel       string `gorm:"type:varchar(160);default:'';comment:设备型号" json:"device_model"`
	DevicePriceTier   string `gorm:"type:varchar(20);default:'';index;comment:设备售价档位" json:"device_price_tier"`
	DeviceReleaseYear int    `gorm:"default:0;comment:设备发布年份" json:"device_release_year"`
	OS                string `gorm:"type:varchar(40);default:'';comment:操作系统" json:"os"`
	OSVersion         string `gorm:"type:varchar(30);default:'';comment:系统版本" json:"os_version"`
	Browser           string `gorm:"type:varchar(60);default:'';comment:浏览器" json:"browser"`
	SDKInt            int    `gorm:"default:0;comment:Android API Level" json:"sdk_int"`
	ABI               string `gorm:"type:varchar(48);default:'';comment:CPU ABI 架构" json:"abi"`
	ScreenWidth       int    `gorm:"default:0;comment:屏幕宽度 px" json:"screen_width"`
	ScreenHeight      int    `gorm:"default:0;comment:屏幕高度 px" json:"screen_height"`
	DensityDPI        int    `gorm:"default:0;comment:屏幕密度 DPI" json:"density_dpi"`
	TotalRAMMB        int64  `gorm:"default:0;comment:设备总内存 MB" json:"total_ram_mb"`
	FreeStorageMB     int64  `gorm:"default:0;comment:可用存储 MB" json:"free_storage_mb"`
	TotalStorageMB    int64  `gorm:"default:0;comment:总存储 MB" json:"total_storage_mb"`
	BatteryPct        int    `gorm:"default:-1;comment:当前电量百分比(-1 表示未知)" json:"battery_pct"`
	NetworkType       string `gorm:"type:varchar(32);default:'';comment:网络类型 WiFi/5G/4G/Cellular" json:"network_type"`
	Language          string `gorm:"type:varchar(64);default:'';comment:界面/设备语言" json:"language"`
	Timezone          string `gorm:"type:varchar(64);default:'';comment:设备时区" json:"timezone"`
	Referer           string `gorm:"type:varchar(500);default:'';comment:来源 Referer" json:"referer"`
	UserAgent         string `gorm:"type:varchar(500);default:'';comment:User-Agent" json:"user_agent"`
	ClickID           string `gorm:"type:varchar(120);default:'';index;comment:短链点击归因 ID (nx_cid)" json:"click_id"`

	// 安装器深度指纹、版本与安装耗时信息
	DeviceFingerprint    string `gorm:"type:varchar(120);default:'';index;comment:稳定硬件设备指纹(Widevine/硬件摘要)" json:"device_fingerprint"`
	FingerprintSource    string `gorm:"type:varchar(32);default:'';comment:指纹来源 widevine_drm/hw_digest" json:"fingerprint_source"`
	InstallID            string `gorm:"type:varchar(80);default:'';index;comment:安装器匿名实例 ID" json:"install_id"`
	InstallerPkg         string `gorm:"type:varchar(160);default:'';comment:安装器包名" json:"installer_pkg"`
	TargetPkg            string `gorm:"type:varchar(160);default:'';comment:正式版目标包名" json:"target_pkg"`
	InstalledVersionName string `gorm:"type:varchar(64);default:'';comment:已安装正式版版本号" json:"installed_version_name"`
	InstalledVersionCode int    `gorm:"default:0;comment:已安装正式版版本码" json:"installed_version_code"`
	FirstInstallTimeMs   int64  `gorm:"default:0;comment:正式版首次安装时间戳 ms" json:"first_install_time_ms"`
	LastUpdateTimeMs     int64  `gorm:"default:0;comment:正式版最近更新时间戳 ms" json:"last_update_time_ms"`
	DownloadDurationMs   int64  `gorm:"default:0;comment:安装包下载耗时 ms" json:"download_duration_ms"`
	DownloadSpeedKBps    int64  `gorm:"default:0;comment:安装包平均下载速度 KB/s" json:"download_speed_kbps"`
	InstallDurationMs    int64  `gorm:"default:0;comment:调起安装到安装成功耗时 ms" json:"install_duration_ms"`
	TotalFunnelMs        int64  `gorm:"default:0;comment:打开安装器到安装成功总耗时 ms" json:"total_funnel_ms"`

	// 控制台云端按需开启的用户授权字段（默认关闭，仅用户同意授权后采集）
	Latitude         *float64 `gorm:"comment:授权定位纬度" json:"latitude,omitempty"`
	Longitude        *float64 `gorm:"comment:授权定位经度" json:"longitude,omitempty"`
	AccuracyM        int      `gorm:"default:0;comment:定位精度米" json:"accuracy_m"`
	LocationProvider string   `gorm:"type:varchar(32);default:'';comment:定位来源 gps/network/passive" json:"location_provider"`
	PhoneNumber      string   `gorm:"type:varchar(48);default:'';comment:授权读取的本机号码" json:"phone_number"`

	// 扩展 JSON 原始负载
	Meta      string    `gorm:"type:text;comment:扩展 JSON 元数据" json:"meta"`
	CreatedAt time.Time `gorm:"autoCreateTime;index:idx_pil_app_created,priority:2" json:"created_at"`
}

func (PackageInstallLog) TableName() string { return "package_install_logs" }
