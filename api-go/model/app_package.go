package model

import "time"

// AppDistribution 应用安装包分发项目
type AppDistribution struct {
	ID                          uint       `gorm:"primaryKey;autoIncrement" json:"id"`
	Name                        string     `gorm:"type:varchar(120);not null;comment:应用名称" json:"name"`
	Slug                        string     `gorm:"type:varchar(64);uniqueIndex;not null;comment:分发标识 (/d/:slug)" json:"slug"`
	BundleID                    string     `gorm:"type:varchar(160);default:'';comment:包名 / Bundle ID (iOS OTA 必填)" json:"bundle_id"`
	Summary                     string     `gorm:"type:varchar(500);default:'';comment:一句话简介" json:"summary"`
	SummaryI18n                 string     `gorm:"type:mediumtext;comment:多语言一句话简介 JSON" json:"summary_i18n"`
	Description                 string     `gorm:"type:text;comment:安装说明/详细介绍" json:"description"`
	DescriptionI18n             string     `gorm:"type:mediumtext;comment:多语言安装说明 JSON" json:"description_i18n"`
	IconURL                     string     `gorm:"type:varchar(500);default:'';comment:应用图标 URL" json:"icon_url"`
	DownloadMode                string     `gorm:"type:varchar(20);default:'page';comment:分发模式 page/direct" json:"download_mode"`
	LandingTemplate             string     `gorm:"type:varchar(24);default:'minimal';comment:落地页模板 minimal/obsidian/editorial/store" json:"landing_template"`
	Status                      string     `gorm:"type:varchar(20);default:'active';index;comment:状态 active/paused" json:"status"`
	AccessCode                  string     `gorm:"type:varchar(64);default:'';comment:提取码(留空为公开)" json:"access_code"`
	MaxDownloads                int64      `gorm:"default:0;comment:最大下载次数(0=不限)" json:"max_downloads"`
	ExpiresAt                   *time.Time `gorm:"comment:过期时间" json:"expires_at"`
	CloakGroupID                *uint      `gorm:"index;comment:可选关联斗篷组" json:"cloak_group_id"`
	PixelTaskID                 *uint      `gorm:"index;comment:可选关联像素任务(落地页与下载自动埋点)" json:"pixel_task_id"`
	TotalViews                  int64      `gorm:"default:0;comment:落地页访问次数" json:"total_views"`
	TotalDownloads              int64      `gorm:"default:0;comment:累计下载次数" json:"total_downloads"`
	InstallerEnabled            bool       `gorm:"default:false;comment:是否已生成安卓安装器" json:"installer_enabled"`
	InstallerAppName            string     `gorm:"type:varchar(120);default:'';comment:安装器显示名称" json:"installer_app_name"`
	InstallerPackage            string     `gorm:"type:varchar(160);default:'';comment:安装器自身包名" json:"installer_package"`
	InstallerTargetPkg          string     `gorm:"type:varchar(160);default:'';comment:正式版目标包名" json:"installer_target_pkg"`
	InstallerUpdateURL          string     `gorm:"type:varchar(500);default:'';comment:安装器更新检测地址" json:"installer_update_url"`
	InstallerDialogTitle        string     `gorm:"type:varchar(120);default:'';comment:安装器更新弹窗标题" json:"installer_dialog_title"`
	InstallerDialogTitleI18n    string     `gorm:"type:mediumtext;comment:多语言安装器更新弹窗标题 JSON" json:"installer_dialog_title_i18n"`
	InstallerDialogDesc         string     `gorm:"type:varchar(500);default:'';comment:安装器更新弹窗说明" json:"installer_dialog_desc"`
	InstallerDialogDescI18n     string     `gorm:"type:mediumtext;comment:多语言安装器更新弹窗说明 JSON" json:"installer_dialog_desc_i18n"`
	InstallerDialogTemplate     string     `gorm:"type:varchar(24);default:'minimal';comment:更新弹窗模板 minimal/obsidian/editorial/store" json:"installer_dialog_template"`
	InstallerAutoPopup          bool       `gorm:"default:true;comment:安装器启动时是否自动弹更新弹窗" json:"installer_auto_popup"`
	InstallerForceUpdate        bool       `gorm:"default:true;comment:安装器是否强制更新(不可关闭跳过)" json:"installer_force_update"`
	InstallerAutoLaunch         bool       `gorm:"default:true;comment:安装正式版完成后是否自动拉起" json:"installer_auto_launch"`
	InstallerAllowLangSwitch    bool       `gorm:"default:true;comment:是否允许用户在安装器内手动切换语言" json:"installer_allow_lang_switch"`
	InstallerDefaultLang        string     `gorm:"type:varchar(16);default:'auto';comment:安装器默认语言 auto/zh-CN/zh-TW/en/ja/ko/es/pt/ru/vi" json:"installer_default_lang"`
	InstallerVerifySHA256       bool       `gorm:"default:true;comment:安装器下载后是否校验SHA-256" json:"installer_verify_sha256"`
	InstallerTelemetryEnabled   bool       `gorm:"default:true;comment:是否采集安装器漏斗与非敏感设备数据" json:"installer_telemetry_enabled"`
	InstallerCollectFingerprint bool       `gorm:"default:true;comment:是否采集稳定硬件设备指纹(Widevine/硬件摘要)" json:"installer_collect_fingerprint"`
	InstallerCollectLocation    bool       `gorm:"default:false;comment:是否弹窗授权采集系统级定位(GPS/网络)" json:"installer_collect_location"`
	InstallerLocationMode       string     `gorm:"type:varchar(16);default:'fine';comment:定位精度 fine/coarse" json:"installer_location_mode"`
	InstallerCollectPhone       bool       `gorm:"default:false;comment:是否弹窗授权读取SIM卡本机手机号" json:"installer_collect_phone"`
	InstallerChannel            string     `gorm:"type:varchar(24);default:'stable';comment:安装器拉取更新的发布通道" json:"installer_channel"`
	InstallerFileName           string     `gorm:"type:varchar(255);default:'';comment:安装器文件名" json:"installer_file_name"`
	InstallerStoragePath        string     `gorm:"type:varchar(500);default:'';comment:安装器本地存储路径" json:"-"`
	InstallerFileSize           int64      `gorm:"default:0;comment:安装器文件大小" json:"installer_file_size"`
	InstallerSHA256             string     `gorm:"type:varchar(64);default:'';comment:安装器 SHA-256" json:"installer_sha256"`
	InstallerIconData           string     `gorm:"type:mediumtext;comment:安装器 Logo DataURL" json:"installer_icon_data"`
	InstallerDownloads          int64      `gorm:"default:0;comment:安装器下载次数" json:"installer_downloads"`
	InstallerBuiltAt            *time.Time `gorm:"comment:安装器生成时间" json:"installer_built_at"`
	CreatedAt                   time.Time  `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt                   time.Time  `gorm:"autoUpdateTime" json:"updated_at"`
}

func (AppDistribution) TableName() string { return "app_distributions" }

// AppPackageAsset 单个平台/版本的安装包产物(本地托管或外部直链镜像)
type AppPackageAsset struct {
	ID               uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	AppID            uint      `gorm:"not null;index;comment:所属分发应用 ID" json:"app_id"`
	Platform         string    `gorm:"type:varchar(24);not null;index;comment:平台 android/ios/windows/macos/linux/other" json:"platform"`
	Arch             string    `gorm:"type:varchar(24);default:'universal';comment:架构 universal/arm64/x64/x86" json:"arch"`
	Version          string    `gorm:"type:varchar(64);not null;comment:版本号" json:"version"`
	VersionCode      int       `gorm:"default:0;comment:数字版本码" json:"version_code"`
	Changelog        string    `gorm:"type:text;comment:更新日志" json:"changelog"`
	ChangelogI18n    string    `gorm:"type:mediumtext;comment:多语言更新日志 JSON" json:"changelog_i18n"`
	StorageType      string    `gorm:"type:varchar(20);default:'local';comment:存储方式 local/s3/external" json:"storage_type"`
	FileName         string    `gorm:"type:varchar(255);default:'';comment:文件名" json:"file_name"`
	StoragePath      string    `gorm:"type:varchar(500);default:'';comment:本地相对路径或 S3 对象键(绝不对外暴露)" json:"-"`
	ExternalURL      string    `gorm:"type:varchar(2048);default:'';comment:外部镜像直链" json:"external_url"`
	FileSize         int64     `gorm:"default:0;comment:文件字节数" json:"file_size"`
	SHA256           string    `gorm:"type:varchar(64);default:'';comment:SHA-256 校验和" json:"sha256"`
	MimeType         string    `gorm:"type:varchar(120);default:'application/octet-stream';comment:MIME 类型" json:"mime_type"`
	RolloutWeight    int       `gorm:"default:100;comment:同平台多版本灰度权重(1-100)" json:"rollout_weight"`
	IsActive         bool      `gorm:"default:true;index;comment:是否启用分发" json:"is_active"`
	IsForced         bool      `gorm:"default:false;comment:是否标记强制更新" json:"is_forced"`
	Downloads        int64     `gorm:"default:0;comment:单包下载次数" json:"downloads"`
	Channel          string    `gorm:"type:varchar(24);default:'stable';index;comment:发布通道 stable/beta/canary" json:"channel"`
	MinSupportedCode int       `gorm:"default:0;comment:最低支持版本码(低于此值触发强制更新)" json:"min_supported_code"`
	CreatedAt        time.Time `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt        time.Time `gorm:"autoUpdateTime" json:"updated_at"`
}

func (AppPackageAsset) TableName() string { return "app_package_assets" }
