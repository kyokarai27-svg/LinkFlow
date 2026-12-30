package controller

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"demosite-api/pkg/buildmode"
	"demosite-api/pkg/geoip"
	"demosite-api/pkg/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type semver struct{ Major, Minor, Patch int }

func parseSemver(v string) (semver, bool) {
	v = strings.TrimPrefix(v, "v")
	parts := strings.SplitN(v, ".", 3)
	if len(parts) != 3 {
		return semver{}, false
	}
	major, e1 := strconv.Atoi(parts[0])
	minor, e2 := strconv.Atoi(parts[1])
	patch, e3 := strconv.Atoi(parts[2])
	if e1 != nil || e2 != nil || e3 != nil {
		return semver{}, false
	}
	return semver{major, minor, patch}, true
}

func (a semver) GT(b semver) bool {
	if a.Major != b.Major {
		return a.Major > b.Major
	}
	if a.Minor != b.Minor {
		return a.Minor > b.Minor
	}
	return a.Patch > b.Patch
}

func (a semver) IsMandatory() bool {
	return a.Patch%5 == 0
}

// AppVersion 编译时注入，启动时 .version 文件可覆盖
var AppVersion = "1.1.19"

// UpdateRepo 可选编译期注入或由环境变量 UPDATE_REPO 配置(不在源码硬编码仓库标识)
var UpdateRepo = ""

func resolveUpdateRepo() string {
	if v := strings.TrimSpace(os.Getenv("UPDATE_REPO")); v != "" {
		return v
	}
	return strings.TrimSpace(UpdateRepo)
}

func init() {
	// dev 模式固定显示 "dev"，不读 .version
	if buildmode.DevMode {
		AppVersion = "dev"
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	vFile := filepath.Join(filepath.Dir(exe), ".version")
	data, err := os.ReadFile(vFile)
	if err != nil {
		return
	}
	if v := strings.TrimSpace(string(data)); v != "" {
		AppVersion = v
	}
}

type SystemController struct {
	DB *gorm.DB
}

// maskToken 把敏感 token 脱敏成 xxxx****xxxx,供配置回显用
func maskToken(token string) string {
	if len(token) > 8 {
		return token[:4] + "****" + token[len(token)-4:]
	}
	if token != "" {
		return "****"
	}
	return ""
}

// containsMask 判断字符串是否是脱敏形态,避免把脱敏串又写回 DB
func containsMask(s string) bool {
	return strings.Contains(s, "****")
}

// GetVersion 获取当前版本
func (ctl *SystemController) GetVersion(c *gin.Context) {
	response.Success(c, gin.H{"version": AppVersion})
}

// GetSystemInfo 系统信息
func (ctl *SystemController) GetSystemInfo(c *gin.Context) {
	// 版本号取不到不影响这个接口的主要用途,给个占位值即可
	var mysqlVersion string
	if err := ctl.DB.Raw("SELECT VERSION()").Scan(&mysqlVersion).Error; err != nil {
		logDB("查询 MySQL 版本", err)
		mysqlVersion = "unknown"
	}

	response.Success(c, gin.H{
		"version":       AppVersion,
		"system_time":   time.Now().Format("2006-01-02 15:04:05"),
		"mysql_version": mysqlVersion,
		"domain":        c.Request.Host,
		"go_version":    fmt.Sprintf("go%s", strings.TrimPrefix("go1.22", "go")),
	})
}

// GetGeoIPProviders 返回当前已启用的 provider 链、策略、失败计数、熔断状态、缓存与月度配额快照
func (ctl *SystemController) GetGeoIPProviders(c *gin.Context) {
	m := geoip.Default()
	response.Success(c, gin.H{
		"providers": m.Providers(),
		"strategy":  m.Strategy(),
		"failures":  m.Failures(),
		"circuits":  m.CircuitStatus(),
		"cache":     m.CacheStats(),
		"quota":     m.QuotaSnapshot(c.Request.Context()),
	})
}

// CheckUpdate 从 GitHub Releases 检查最新版本
//
// 强制更新规则：PATCH 是 5 的倍数(0, 5, 10, 15...)的版本为强制更新版本。
// 当前版本到最新版本之间存在任何强制更新版本 → force_update=true。
// 例: 当前 1.0.3, 最新 1.0.7, 中间有 1.0.5 → 强制更新。
func (ctl *SystemController) CheckUpdate(c *gin.Context) {
	// dev 模式不检测更新
	if AppVersion == "dev" {
		response.Success(c, gin.H{
			"current": "dev", "latest": "dev",
			"has_update": false, "force_update": false,
		})
		return
	}

	repo := resolveUpdateRepo()
	const project = "demosite"
	if repo == "" {
		response.Success(c, gin.H{
			"current":      AppVersion,
			"latest":       AppVersion,
			"has_update":   false,
			"force_update": false,
		})
		return
	}

	current, _ := parseSemver(AppVersion)

	client := &http.Client{Timeout: 10 * time.Second}
	req, _ := http.NewRequest("GET", "https://api.github.com/repos/"+repo+"/releases?per_page=50", nil)
	req.Header.Set("Accept", "application/vnd.github.v3+json")
	resp, err := client.Do(req)
	if err != nil {
		response.Success(c, gin.H{
			"current":      AppVersion,
			"latest":       AppVersion,
			"has_update":   false,
			"force_update": false,
			"error":        "无法连接 GitHub: " + err.Error(),
		})
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	var releases []struct {
		TagName     string `json:"tag_name"`
		PublishedAt string `json:"published_at"`
		Body        string `json:"body"`
	}
	_ = json.Unmarshal(body, &releases)

	type releaseInfo struct {
		ver         semver
		verStr      string
		publishedAt string
		body        string
	}
	var matched []releaseInfo
	for _, r := range releases {
		if !strings.HasPrefix(r.TagName, project+"-v") {
			continue
		}
		ver := strings.TrimPrefix(r.TagName, project+"-v")
		sv, ok := parseSemver(ver)
		if !ok {
			continue
		}
		matched = append(matched, releaseInfo{sv, ver, r.PublishedAt, r.Body})
	}
	// 按 semver 降序排列，最新版本在前
	for i := 0; i < len(matched); i++ {
		for j := i + 1; j < len(matched); j++ {
			if matched[j].ver.GT(matched[i].ver) {
				matched[i], matched[j] = matched[j], matched[i]
			}
		}
	}

	latest := AppVersion
	publishedAt := ""
	changelog := ""
	forceUpdate := false
	var mandatoryVersions []string

	if len(matched) > 0 && matched[0].ver.GT(current) {
		latest = matched[0].verStr
		publishedAt = matched[0].publishedAt
		changelog = matched[0].body
	}
	for _, m := range matched {
		if m.ver.GT(current) && m.ver.IsMandatory() {
			forceUpdate = true
			mandatoryVersions = append(mandatoryVersions, m.verStr)
		}
	}

	response.Success(c, gin.H{
		"current":            AppVersion,
		"latest":             latest,
		"has_update":         latest != AppVersion,
		"force_update":       forceUpdate,
		"mandatory_versions": mandatoryVersions,
		"published_at":       publishedAt,
		"changelog":          changelog,
	})
}

// ApplyUpdate 在线一键更新：下载最新版 → 替换二进制+前端 → 自动重启
func (ctl *SystemController) ApplyUpdate(c *gin.Context) {
	repo := resolveUpdateRepo()
	const project = "demosite"
	if repo == "" {
		response.BadRequest(c, "未配置更新源 (UPDATE_REPO)")
		return
	}

	var req struct {
		Version string `json:"version"`
	}
	_ = c.ShouldBindJSON(&req)
	if req.Version == "" {
		response.BadRequest(c, "version required")
		return
	}

	tag := project + "-v" + req.Version
	baseURL := "https://github.com/" + repo + "/releases/download/" + tag

	exe, _ := os.Executable()
	installDir := filepath.Dir(exe)

	arch := runtime.GOARCH
	backendURL := baseURL + "/" + project + "-backend-linux-" + arch + ".tar.gz"
	frontendURL := baseURL + "/" + project + "-frontend.tar.gz"

	// 1. 下载后端
	log.Printf("[update] downloading backend: %s", backendURL)
	backendTmp, err := downloadToTmp(backendURL)
	if err != nil {
		response.Fail(c, 500, "后端下载失败: "+err.Error())
		return
	}
	defer os.Remove(backendTmp)

	// 2. 下载前端
	log.Printf("[update] downloading frontend: %s", frontendURL)
	frontendTmp, err := downloadToTmp(frontendURL)
	if err != nil {
		response.Fail(c, 500, "前端下载失败: "+err.Error())
		return
	}
	defer os.Remove(frontendTmp)

	// 3. 解压后端到临时目录 → 原子替换正在运行的二进制
	//    Linux 不允许覆盖运行中的二进制(ETXTBSY)，但允许 rename 替换
	tmpExtract, _ := os.MkdirTemp("", "demosite-extract-")
	defer os.RemoveAll(tmpExtract)
	if err := extractTarGz(backendTmp, tmpExtract); err != nil {
		response.Fail(c, 500, "后端解压失败: "+err.Error())
		return
	}
	binPath := filepath.Join(installDir, "demosite-api")
	newBin := filepath.Join(tmpExtract, "demosite-api")
	// 先删旧文件(释放 inode)，再移入新文件
	_ = os.Remove(binPath)
	if err := os.Rename(newBin, binPath); err != nil {
		// rename 跨设备时 fallback 到 copy
		data, _ := os.ReadFile(newBin)
		if err2 := os.WriteFile(binPath, data, 0755); err2 != nil {
			response.Fail(c, 500, "二进制替换失败: "+err2.Error())
			return
		}
	}
	_ = os.Chmod(binPath, 0755)
	log.Printf("[update] backend replaced: %s", binPath)

	// 4. 解压前端 → dist/ (CI 打包 tar -C web/dist . ,tar 内容直接是
	// index.html + assets/ 没 dist/ 外壳,必须指定 target 为 dist/)
	distDir := filepath.Join(installDir, "dist")
	_ = os.RemoveAll(distDir)
	if err := os.MkdirAll(distDir, 0755); err != nil {
		response.Fail(c, 500, "前端目录创建失败: "+err.Error())
		return
	}
	if err := extractTarGz(frontendTmp, distDir); err != nil {
		response.Fail(c, 500, "前端解压失败: "+err.Error())
		return
	}
	log.Printf("[update] frontend extracted to %s", distDir)

	// 5. 写版本号
	_ = os.WriteFile(filepath.Join(installDir, ".version"), []byte(req.Version), 0644)

	// 6. 返回成功,然后延迟重启
	response.Success(c, gin.H{
		"ok":      true,
		"version": req.Version,
		"message": "更新完成，服务即将重启",
	})

	// 异步延迟 1 秒后重启进程
	go func() {
		time.Sleep(1 * time.Second)
		log.Printf("[update] restarting process after update to v%s", req.Version)
		restartSelf()
	}()
}

func downloadToTmp(url string) (string, error) {
	client := &http.Client{Timeout: 120 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	tmp, err := os.CreateTemp("", "demosite-update-*.tar.gz")
	if err != nil {
		return "", err
	}
	_, err = io.Copy(tmp, resp.Body)
	tmp.Close()
	if err != nil {
		os.Remove(tmp.Name())
		return "", err
	}
	return tmp.Name(), nil
}

func extractTarGz(tarPath, destDir string) error {
	f, err := os.Open(tarPath)
	if err != nil {
		return err
	}
	defer f.Close()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		// 安全：跳过绝对路径和 ..
		if strings.HasPrefix(hdr.Name, "/") || strings.Contains(hdr.Name, "..") {
			continue
		}
		target := filepath.Join(destDir, hdr.Name)
		switch hdr.Typeflag {
		case tar.TypeDir:
			_ = os.MkdirAll(target, 0755)
		case tar.TypeReg:
			_ = os.MkdirAll(filepath.Dir(target), 0755)
			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(hdr.Mode))
			if err != nil {
				return err
			}
			_, err = io.Copy(out, tr)
			out.Close()
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func restartSelf() {
	// systemd 托管时会设 INVOCATION_ID，直接退出让单元按 Restart=always 拉起
	// 省掉不可靠的 sudo systemctl 调用（非 root 进程做不了），避免升级后卡死
	if os.Getenv("INVOCATION_ID") != "" {
		log.Println("[update] exiting for systemd to restart")
		os.Exit(0)
	}
	// 非 systemd 环境：re-exec 自身替换当前进程 image
	exe, err := os.Executable()
	if err != nil {
		log.Printf("[update] cannot find executable: %v", err)
		os.Exit(0)
	}
	log.Printf("[update] re-exec: %s", exe)
	_ = syscall.Exec(exe, os.Args, os.Environ())
	os.Exit(0)
}

// TestGeoIP 测试一个 IP 的查询结果（用于验证 provider 链是否生效）
// GET /api/admin/system/geoip/test?ip=8.8.8.8
func (ctl *SystemController) TestGeoIP(c *gin.Context) {
	ip := c.Query("ip")
	if ip == "" {
		ip = c.ClientIP()
	}
	info, err := geoip.Default().Lookup(ip)
	if err != nil {
		response.Fail(c, 500, fmt.Sprintf("查询失败: %v", err))
		return
	}
	response.Success(c, info)
}
