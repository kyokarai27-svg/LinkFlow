package apkbuilder

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"demosite-api/pkg/apkmeta"
)

func makeTestIconPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 128, 128))
	for y := 0; y < 128; y++ {
		for x := 0; x < 128; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 16, G: 185, B: 129, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestBuildAndVerifyInstallerAPK(t *testing.T) {
	id, err := GenerateSigningIdentity()
	if err != nil {
		t.Fatalf("GenerateSigningIdentity failed: %v", err)
	}

	autoPopup := false
	forceUpdate := true
	res, err := Build(Config{
		AppName:          "云盘客户端",
		InstallerPackage: "com.example.clouddrive.installer",
		TargetPackage:    "com.example.clouddrive",
		UpdateURL:        "https://dl.example.com/d/clouddrive-app/latest.json?platform=android&channel=stable",
		TelemetryURL:     "https://dl.example.com/api/c/px_demo_123456",
		DialogTitle:      "发现正式版更新",
		DialogDesc:       "点击立即下载安装最新正式版",
		IconBytes:        makeTestIconPNG(t),
		AutoPopup:        &autoPopup,
		ForceUpdate:      &forceUpdate,
		DefaultLang:      "ja",
	}, id)
	if err != nil {
		t.Fatalf("Build failed: %v", err)
	}
	if res.FileSize < 10000 || len(res.SHA256) != 64 {
		t.Fatalf("unexpected build result: size=%d sha=%s", res.FileSize, res.SHA256)
	}

	// 1. Verify our own apkmeta parser reads back the rewritten package name, app name, and icon!
	meta, err := apkmeta.ParseReaderAt(bytes.NewReader(res.APKBytes), res.FileSize)
	if err != nil {
		t.Fatalf("apkmeta.ParseReaderAt on generated APK failed: %v", err)
	}
	if meta.PackageName != "com.example.clouddrive.installer" {
		t.Fatalf("expected rewritten package name, got %q", meta.PackageName)
	}
	if meta.AppName != "云盘客户端" {
		t.Fatalf("expected rewritten app name '云盘客户端', got %q", meta.AppName)
	}
	if len(meta.IconBytes) == 0 || !strings.HasPrefix(meta.IconDataURL, "data:image/png;base64,") {
		t.Fatalf("expected embedded icon PNG, got len=%d dataURL_prefix=%q", len(meta.IconBytes), meta.IconDataURL[:min(24, len(meta.IconDataURL))])
	}

	// 1b. Verify assets/installer_config.json embeds telemetry_url and controller flags accurately
	zr, err := zip.NewReader(bytes.NewReader(res.APKBytes), res.FileSize)
	if err != nil {
		t.Fatalf("open generated apk zip failed: %v", err)
	}
	foundCfg := false
	for _, f := range zr.File {
		if f.Name == "assets/installer_config.json" {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			raw, _ := io.ReadAll(rc)
			_ = rc.Close()
			var parsed map[string]any
			if err := json.Unmarshal(raw, &parsed); err != nil {
				t.Fatalf("invalid installer_config.json: %v", err)
			}
			if parsed["telemetry_url"] != "https://dl.example.com/api/c/px_demo_123456" {
				t.Fatalf("expected telemetry_url injected, got %v", parsed["telemetry_url"])
			}
			if parsed["auto_popup"] != false || parsed["force_update"] != true || parsed["default_lang"] != "ja" {
				t.Fatalf("unexpected controller policy in installer_config.json: %+v", parsed)
			}
			foundCfg = true
		}
	}
	if !foundCfg {
		t.Fatalf("assets/installer_config.json missing in generated APK")
	}

	// 2. If Android SDK apksigner & aapt2 are installed locally, verify REAL v1+v2 signature & badging!
	sdk := os.Getenv("ANDROID_HOME")
	btCandidates, _ := filepath.Glob(filepath.Join(sdk, "build-tools", "3*"))
	if sdk != "" && len(btCandidates) > 0 {
		bt := btCandidates[0]
		apkPath := filepath.Join(t.TempDir(), "out.apk")
		if err := os.WriteFile(apkPath, res.APKBytes, 0644); err != nil {
			t.Fatal(err)
		}

		apksigner := filepath.Join(bt, "apksigner")
		if _, err := os.Stat(apksigner); err == nil {
			out, err := exec.Command(apksigner, "verify", "--verbose", apkPath).CombinedOutput()
			if err != nil {
				t.Fatalf("official apksigner verify FAILED: %v\n%s", err, string(out))
			}
			s := string(out)
			if !strings.Contains(s, "Verified using v1 scheme (JAR signing): true") ||
				!strings.Contains(s, "Verified using v2 scheme (APK Signature Scheme v2): true") {
				t.Fatalf("expected both v1 and v2 verification true, got:\n%s", s)
			}
		}

		aapt2 := filepath.Join(bt, "aapt2")
		if _, err := os.Stat(aapt2); err == nil {
			out, err := exec.Command(aapt2, "dump", "badging", apkPath).CombinedOutput()
			if err != nil {
				t.Fatalf("official aapt2 dump badging FAILED: %v\n%s", err, string(out))
			}
			s := string(out)
			if !strings.Contains(s, "package: name='com.example.clouddrive.installer'") ||
				!strings.Contains(s, "application-label:'云盘客户端'") {
				t.Fatalf("unexpected aapt2 dump badging:\n%s", s)
			}
		}
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
