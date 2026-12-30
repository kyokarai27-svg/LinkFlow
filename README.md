# DemoSite

链接管理与流量分发平台的源码快照。

**禁止商用 / Commercial use prohibited.** 公开可读不等于授权使用、修改或再分发。完整声明见 [LICENSE](LICENSE)。第三方组件及数据按各自许可处理。

## 快照范围

本快照不包含生产配置、数据库、历史构建包或发布流水线。后端使用 Go 的 `embed` 机制，以下文件未随源码分发，缺少它们时无法直接编译后端：

- `api-go/pkg/apkbuilder/template/installer-template.apk`：可从 `android-installer/` 源码和该目录中的 `build-template.sh` 生成。
- `api-go/pkg/cnblock/cn_ipv4.txt` 和 `api-go/pkg/cnblock/cn_ipv6.txt`：需要有使用权限的 IPv4、IPv6 网段表。
- `api-go/pkg/deviceclassifier/play_devices.tsv.gz`：需要有使用权限的设备目录，格式为 gzip 压缩的三列 TSV（型号代码、品牌、市场名称）。

这是供审阅的独立副本，使用示例项目名与占位图标，不适合作为原有部署的升级包。模块名、配置命名空间、日志文件名与更新标识均为示例值。数据库连接参数需自行提供，不预填。首次安装通过安装向导设置管理员，不提供内置登录密码。构建 Android 模板时须由本机环境提供 `ANDROID_HOME`。
