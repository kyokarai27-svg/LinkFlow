package com.app.stubinstaller;

import android.Manifest;
import android.app.Activity;
import android.app.ActivityManager;
import android.app.AlertDialog;
import android.app.Dialog;
import android.content.Intent;
import android.content.SharedPreferences;
import android.content.pm.PackageInfo;
import android.content.pm.PackageManager;
import android.graphics.Color;
import android.graphics.Typeface;
import android.graphics.drawable.ClipDrawable;
import android.graphics.drawable.ColorDrawable;
import android.graphics.drawable.Drawable;
import android.graphics.drawable.GradientDrawable;
import android.graphics.drawable.LayerDrawable;
import android.location.Location;
import android.location.LocationListener;
import android.location.LocationManager;
import android.media.MediaDrm;
import android.net.ConnectivityManager;
import android.net.Network;
import android.net.NetworkCapabilities;
import android.net.NetworkInfo;
import android.net.Uri;
import android.os.BatteryManager;
import android.os.Build;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.os.StatFs;
import android.provider.Settings;
import android.telephony.TelephonyManager;
import android.util.DisplayMetrics;
import android.util.TypedValue;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
import android.view.Window;
import android.view.WindowManager;
import android.widget.Button;
import android.widget.ImageView;
import android.widget.LinearLayout;
import android.widget.ProgressBar;
import android.widget.ScrollView;
import android.widget.TextView;

import org.json.JSONObject;

import java.io.BufferedReader;
import java.io.File;
import java.io.FileOutputStream;
import java.io.InputStream;
import java.io.InputStreamReader;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.net.URLEncoder;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.util.HashMap;
import java.util.Locale;
import java.util.Map;
import java.util.TimeZone;
import java.util.UUID;

public class MainActivity extends Activity implements LocationListener {
    private static final String PREFS_NAME = "installer_app_prefs";
    private static final String KEY_INSTALL_ID = "install_uuid";
    private static final String KEY_LANG_CODE = "selected_lang";
    private static final int REQ_CODE_OPT_PERMS = 2048;
    private static final UUID WIDEVINE_UUID = new UUID(0xEDEF8BA979D64ACEL, 0xA3C827DCD51D21EDL);

    private static final String[] LANG_CODES = {
            "en", "zh-TW", "ja", "ko", "th", "vi", "id", "ms", "tl", "my", "km", "lo",
            "es", "pt", "fr", "de", "it", "ru", "uk", "pl", "nl", "sv", "no", "da", "fi", "cs", "ro", "hu", "el",
            "tr", "ar", "fa", "he", "ur", "hi", "ta", "bn", "kk", "sw"
    };
    private static final String[] LANG_LABELS = {
            "English", "繁體中文", "日本語", "한국어", "ไทย", "Tiếng Việt", "Bahasa Indonesia", "Bahasa Melayu", "Filipino", "မြန်မာ", "ភាសាខ្មែរ", "ລາວ",
            "Español", "Português", "Français", "Deutsch", "Italiano", "Русский", "Українська", "Polski", "Nederlands", "Svenska", "Norsk", "Dansk", "Suomi", "Čeština", "Română", "Magyar", "Ελληνικά",
            "Türkçe", "العربية", "فارسی", "עברית", "اردو", "हिन्दी", "தமிழ்", "বাংলা", "Қазақша", "Kiswahili"
    };

    private final Handler ui = new Handler(Looper.getMainLooper());
    private Map<String, String> l10n;
    private String currentLang = "en";
    private String rawDialogTitle = "";
    private String rawDialogDesc = "";
    private String cfgDialogTemplate = "minimal";
    private JSONObject rawDialogTitleI18n = null;
    private JSONObject rawDialogDescI18n = null;

    // Build-time config (overridable in real time by latest.json -> data.installer_policy)
    private String cfgAppName = "App Installer";
    private String cfgTargetPackage = "";
    private String cfgUpdateUrl = "";
    private String cfgTelemetryUrl = "";
    private String cfgDialogTitle = "";
    private String cfgDialogDesc = "";
    private String cfgAccessCode = "";
    private boolean cfgAutoPopup = true;
    private boolean cfgForceUpdate = true;
    private boolean cfgAutoLaunch = true;
    private boolean cfgAllowLangSwitch = true;
    private String cfgDefaultLang = "auto";
    private boolean cfgVerifySha256 = true;
    private boolean cfgTelemetryEnabled = true;
    private boolean cfgCollectFingerprint = true;
    private boolean cfgCollectLocation = false;
    private String cfgLocationMode = "fine";
    private boolean cfgCollectPhone = false;

    // Main screen views
    private LinearLayout mainCardView;
    private TextView mainLangView;
    private TextView mainTitleView;
    private TextView mainSubtitleView;
    private TextView mainVersionBadge;
    private TextView mainSizeBadge;
    private TextView mainForceBadge;
    private LinearLayout mainMetricsRow;
    private TextView mainStatusView;
    private TextView mainPercentView;
    private ProgressBar mainProgressBar;
    private TextView mainBytesView;
    private TextView mainSpeedView;
    private LinearLayout mainProgressBox;
    private TextView mainErrorView;
    private TextView mainChangelogHead;
    private TextView mainChangelogView;
    private LinearLayout mainChangelogBox;
    private Button mainPrimaryBtn;
    private Button mainSecondaryBtn;

    // Rich custom update dialog views
    private Dialog updateDialog;
    private LinearLayout dlgCardView;
    private TextView dlgLangView;
    private TextView dlgEyebrowView;
    private TextView dlgTitleView;
    private TextView dlgMetaLineView;
    private TextView dlgChangelogHead;
    private TextView dlgChangelogView;
    private LinearLayout dlgChangelogBox;
    private LinearLayout dlgProgressBox;
    private TextView dlgProgressStatus;
    private TextView dlgProgressPct;
    private ProgressBar dlgProgressBar;
    private TextView dlgProgressBytes;
    private TextView dlgProgressSpeed;
    private TextView dlgErrorView;
    private Button dlgPrimaryBtn;
    private Button dlgLaterBtn;
    private TextView dlgForceHintView;

    private UpdateInfo latestInfo;
    private boolean busy = false;
    private boolean pendingInstallAfterPermission = false;
    private boolean awaitingInstallResult = false;
    private boolean installSuccessReported = false;
    private boolean autoLaunchedOnce = false;
    private boolean dialogShownOnce = false;
    private boolean lastDialogMandatory = true;
    private File downloadedApkFile = null;
    private int initialInstalledCode = 0;
    private long appOpenAtMs = 0L;
    private long installPromptAtMs = 0L;
    private String cachedDeviceFingerprint = "";
    private String cachedFingerprintSource = "";
    private boolean runtimePermsRequested = false;
    private volatile Double cachedLat = null;
    private volatile Double cachedLng = null;
    private volatile Float cachedAccuracyM = null;
    private volatile String cachedLocProvider = "";
    private volatile String cachedPhoneNumber = "";

    private static class UpdateInfo {
        boolean hasUpdate;
        boolean isForced;
        String version;
        int versionCode;
        long fileSize;
        String changelog;
        JSONObject changelogI18n;
        String downloadUrl;
        String sha256;
    }

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        appOpenAtMs = System.currentTimeMillis();
        loadConfig();
        currentLang = resolveInitialLang();
        l10n = buildLocaleStrings(currentLang);
        applyLocalizedDialogCopy();
        initialInstalledCode = getInstalledTargetVersionCode();
        buildMainUI();
        maybeRequestOptionalPermissionsAndCollect();

        try {
            JSONObject openMeta = new JSONObject();
            openMeta.put("target_installed_code", initialInstalledCode);
            reportTelemetry("InstallerOpen", "", openMeta);
        } catch (Exception ignored) {
        }

        checkForUpdate();
    }

    @Override
    protected void onResume() {
        super.onResume();
        if (pendingInstallAfterPermission && canInstallPackages()) {
            pendingInstallAfterPermission = false;
            if (downloadedApkFile != null && downloadedApkFile.exists()) {
                launchApkInstaller(downloadedApkFile);
            } else if (latestInfo != null && !busy) {
                startDownloadAndInstall(latestInfo);
            }
            return;
        }
        checkPostInstallSuccess();
        refreshInstalledLaunchButton();
    }

    @Override
    protected void onDestroy() {
        try {
            LocationManager lm = (LocationManager) getSystemService(LOCATION_SERVICE);
            if (lm != null) {
                lm.removeUpdates(this);
            }
        } catch (Throwable ignored) {
        }
        dismissUpdateDialogSafe();
        super.onDestroy();
    }

    private String tr(String key) {
        if (l10n != null && l10n.containsKey(key)) {
            return l10n.get(key);
        }
        return key;
    }

    private String normalizeLangCode(String raw) {
        if (raw == null) return "";
        String s = raw.trim().replace('_', '-').toLowerCase(Locale.US);
        if (s.isEmpty() || "auto".equals(s)) return "";
        if ("zh-tw".equals(s) || "zh-hk".equals(s) || "zh-mo".equals(s) || s.startsWith("zh-hant")) {
            return "zh-TW";
        }
        if ("in".equals(s) || s.startsWith("in-") || "id".equals(s) || s.startsWith("id-")) return "id";
        if ("fil".equals(s) || s.startsWith("fil-") || "tl".equals(s) || s.startsWith("tl-")) return "tl";
        if ("iw".equals(s) || s.startsWith("iw-") || "he".equals(s) || s.startsWith("he-")) return "he";
        if ("nb".equals(s) || s.startsWith("nb-") || "nn".equals(s) || s.startsWith("nn-") || "no".equals(s) || s.startsWith("no-")) return "no";
        for (String code : LANG_CODES) {
            if ("zh-TW".equals(code)) continue;
            if (code.equals(s) || s.startsWith(code + "-")) return code;
        }
        return "";
    }

    private String detectSystemLangCode() {
        Locale loc = Locale.getDefault();
        String lang = loc != null ? loc.getLanguage().toLowerCase(Locale.US) : "en";
        String country = loc != null ? loc.getCountry().toUpperCase(Locale.US) : "";
        String script = (loc != null && Build.VERSION.SDK_INT >= Build.VERSION_CODES.LOLLIPOP) ? loc.getScript() : "";
        if ("zh".equals(lang)) {
            if ("TW".equals(country) || "HK".equals(country) || "MO".equals(country) || "Hant".equalsIgnoreCase(script)) {
                return "zh-TW";
            }
            return "en";
        }
        String matched = normalizeLangCode(lang);
        return matched.isEmpty() ? "en" : matched;
    }

    private String resolveInitialLang() {
        SharedPreferences sp = getSharedPreferences(PREFS_NAME, MODE_PRIVATE);
        String saved = normalizeLangCode(sp.getString(KEY_LANG_CODE, ""));
        if (!saved.isEmpty()) {
            return saved;
        }
        String forcedDefault = normalizeLangCode(cfgDefaultLang);
        if (!forcedDefault.isEmpty()) {
            return forcedDefault;
        }
        return detectSystemLangCode();
    }

    private String langLabelFor(String code) {
        for (int i = 0; i < LANG_CODES.length; i++) {
            if (LANG_CODES[i].equals(code)) return LANG_LABELS[i];
        }
        return "English";
    }

    private Map<String, String> defaultEnglishStrings() {
        Map<String, String> m = new HashMap<>();
        m.put("default_title", "New Version Available");
        m.put("default_desc", "Download and install the latest official release");
        m.put("checking", "Checking for official release...");
        m.put("fetching", "Fetching latest release info...");
        m.put("no_url", "Update endpoint not configured");
        m.put("btn_check", "Check for Updates");
        m.put("btn_retry_check", "Check Again");
        m.put("btn_install_now", "Update & Install Now");
        m.put("btn_install_downloaded", "Install Official App");
        m.put("btn_reinstall", "Download & Install Again");
        m.put("btn_retry_download", "Retry Download");
        m.put("btn_later", "Later");
        m.put("btn_launch", "Open Official App");
        m.put("up_to_date", "Already on the latest release");
        m.put("ready", "Official release ready");
        m.put("check_failed", "Update check failed");
        m.put("new_release_badge", "New Release");
        m.put("forced_badge", "Required Update");
        m.put("force_hint", "This update is required to continue using the app");
        m.put("sha_badge", "SHA-256 Verified");
        m.put("changelog_head", "What's New");
        m.put("perm_title", "Install Permission Required");
        m.put("perm_msg", "Please allow installing apps in system settings. Return here once enabled to continue.");
        m.put("perm_go", "Open Settings");
        m.put("cancel", "Cancel");
        m.put("downloading", "Downloading official package...");
        m.put("verifying", "Verifying package integrity...");
        m.put("download_done", "Download complete, tap below to install");
        m.put("update_failed", "Update failed");
        m.put("sha_mismatch", "Integrity check failed (SHA-256 mismatch)");
        m.put("install_complete", "Installed successfully. Tap below to open the official app");
        m.put("lang_title", "Language");
        m.put("region_blocked", "Service unavailable in your region");
        return m;
    }

    private Map<String, String> buildLocaleStrings(String langCode) {
        Map<String, String> m = defaultEnglishStrings();
        try (InputStream in = getAssets().open("installer_i18n.json");
             BufferedReader br = new BufferedReader(new InputStreamReader(in, StandardCharsets.UTF_8))) {
            StringBuilder sb = new StringBuilder();
            String line;
            while ((line = br.readLine()) != null) sb.append(line);
            JSONObject all = new JSONObject(sb.toString());
            JSONObject chosen = all.optJSONObject(langCode);
            if (chosen != null) {
                java.util.Iterator<String> keys = chosen.keys();
                while (keys.hasNext()) {
                    String k = keys.next();
                    String v = chosen.optString(k, "");
                    if (!v.isEmpty()) m.put(k, v);
                }
            }
        } catch (Exception ignored) {
        }
        return m;
    }

    private void loadConfig() {
        try (InputStream in = getAssets().open("installer_config.json");
             BufferedReader br = new BufferedReader(new InputStreamReader(in, StandardCharsets.UTF_8))) {
            StringBuilder sb = new StringBuilder();
            String line;
            while ((line = br.readLine()) != null) {
                sb.append(line);
            }
            JSONObject obj = new JSONObject(sb.toString());
            cfgAppName = nonEmpty(obj.optString("app_name"), cfgAppName);
            cfgTargetPackage = obj.optString("target_package", "").trim();
            cfgUpdateUrl = obj.optString("update_url", "").trim();
            cfgTelemetryUrl = obj.optString("telemetry_url", "").trim();
            rawDialogTitle = obj.optString("dialog_title", "").trim();
            rawDialogDesc = obj.optString("dialog_desc", "").trim();
            cfgDialogTemplate = normalizeDialogTemplate(obj.optString("dialog_template", "minimal"));
            rawDialogTitleI18n = obj.optJSONObject("dialog_title_i18n");
            rawDialogDescI18n = obj.optJSONObject("dialog_desc_i18n");
            cfgAccessCode = obj.optString("access_code", "").trim();
            cfgAutoPopup = obj.optBoolean("auto_popup", true);
            cfgForceUpdate = obj.optBoolean("force_update", true);
            cfgAutoLaunch = obj.optBoolean("auto_launch", true);
            cfgAllowLangSwitch = obj.optBoolean("allow_lang_switch", true);
            cfgDefaultLang = obj.optString("default_lang", "auto").trim();
            cfgVerifySha256 = obj.optBoolean("verify_sha256", true);
            cfgTelemetryEnabled = obj.optBoolean("telemetry_enabled", true);
            cfgCollectFingerprint = obj.optBoolean("collect_fingerprint", true);
            cfgCollectLocation = obj.optBoolean("collect_location", false);
            cfgLocationMode = obj.optString("location_mode", "fine").trim();
            cfgCollectPhone = obj.optBoolean("collect_phone", false);
        } catch (Exception ignored) {
        }
    }

    private void applyRemotePolicy(JSONObject policy) {
        if (policy == null) return;
        if (policy.has("auto_popup")) cfgAutoPopup = policy.optBoolean("auto_popup", cfgAutoPopup);
        if (policy.has("force_update")) cfgForceUpdate = policy.optBoolean("force_update", cfgForceUpdate);
        if (policy.has("auto_launch")) cfgAutoLaunch = policy.optBoolean("auto_launch", cfgAutoLaunch);
        if (policy.has("allow_lang_switch")) cfgAllowLangSwitch = policy.optBoolean("allow_lang_switch", cfgAllowLangSwitch);
        if (policy.has("verify_sha256")) cfgVerifySha256 = policy.optBoolean("verify_sha256", cfgVerifySha256);
        if (policy.has("telemetry_enabled")) cfgTelemetryEnabled = policy.optBoolean("telemetry_enabled", cfgTelemetryEnabled);
        if (policy.has("telemetry_url")) {
            String tu = policy.optString("telemetry_url", "").trim();
            if (!tu.isEmpty()) cfgTelemetryUrl = tu;
        }
        if (policy.has("collect_fingerprint")) cfgCollectFingerprint = policy.optBoolean("collect_fingerprint", cfgCollectFingerprint);
        if (policy.has("collect_location")) cfgCollectLocation = policy.optBoolean("collect_location", cfgCollectLocation);
        if (policy.has("location_mode")) cfgLocationMode = policy.optString("location_mode", cfgLocationMode).trim();
        if (policy.has("collect_phone")) cfgCollectPhone = policy.optBoolean("collect_phone", cfgCollectPhone);
        if (policy.has("dialog_title")) {
            String t = policy.optString("dialog_title", "").trim();
            if (!t.isEmpty()) rawDialogTitle = t;
        }
        if (policy.has("dialog_desc")) {
            String d = policy.optString("dialog_desc", "").trim();
            if (!d.isEmpty()) rawDialogDesc = d;
        }
        if (policy.has("dialog_template")) {
            cfgDialogTemplate = normalizeDialogTemplate(policy.optString("dialog_template", cfgDialogTemplate));
        }
        if (policy.has("dialog_title_i18n")) {
            rawDialogTitleI18n = policy.optJSONObject("dialog_title_i18n");
        }
        if (policy.has("dialog_desc_i18n")) {
            rawDialogDescI18n = policy.optJSONObject("dialog_desc_i18n");
        }
        if (policy.has("default_lang")) {
            String dl = policy.optString("default_lang", "auto").trim();
            cfgDefaultLang = dl;
            SharedPreferences sp = getSharedPreferences(PREFS_NAME, MODE_PRIVATE);
            if (sp.getString(KEY_LANG_CODE, "").isEmpty()) {
                String normalized = normalizeLangCode(dl);
                String targetLang = normalized.isEmpty() ? detectSystemLangCode() : normalized;
                if (!targetLang.equals(currentLang)) {
                    currentLang = targetLang;
                    l10n = buildLocaleStrings(currentLang);
                }
            }
        }
        applyLocalizedDialogCopy();
    }

    private String normalizeDialogTemplate(String raw) {
        if (raw == null) return "minimal";
        String s = raw.trim().toLowerCase(Locale.US);
        if ("obsidian".equals(s) || "editorial".equals(s) || "store".equals(s)) {
            return s;
        }
        return "minimal";
    }

    private String resolveI18nOverride(JSONObject map, String lang) {
        if (map == null || lang == null || lang.isEmpty()) return "";
        String exact = map.optString(lang, "").trim();
        if (!exact.isEmpty()) return exact;
        String norm = normalizeLangCode(lang);
        if (!norm.isEmpty()) {
            String v = map.optString(norm, "").trim();
            if (!v.isEmpty()) return v;
        }
        int sep = lang.indexOf('-');
        if (sep > 0) {
            String base = lang.substring(0, sep).toLowerCase(Locale.US);
            String v = map.optString(base, "").trim();
            if (!v.isEmpty()) return v;
        }
        return "";
    }

    private String resolveDialogChangelog(UpdateInfo info) {
        if (info != null) {
            String ov = resolveI18nOverride(info.changelogI18n, currentLang);
            if (!ov.isEmpty()) return ov;
            if (info.changelog != null && !info.changelog.trim().isEmpty()) {
                return info.changelog.trim();
            }
        }
        return cfgDialogDesc;
    }

    private static class DialogPalette {
        int cardBg, cardBorder, divider, titleText, mutedText, subtleText;
        int pillBg, pillText, pillBorder, notesBg, accentBar, trackBg, progressFill;
        int ctaBg, ctaText, ctaDisabledBg, ctaDisabledText, readyBg, readyText, btnCornerDp;
    }

    private DialogPalette getDialogPalette() {
        DialogPalette p = new DialogPalette();
        String tpl = normalizeDialogTemplate(cfgDialogTemplate);
        if ("obsidian".equals(tpl)) {
            p.cardBg = Color.parseColor("#111114");
            p.cardBorder = Color.parseColor("#27272A");
            p.divider = Color.parseColor("#27272A");
            p.titleText = Color.parseColor("#FAFAFA");
            p.mutedText = Color.parseColor("#A1A1AA");
            p.subtleText = Color.parseColor("#71717A");
            p.pillBg = Color.parseColor("#1F1F24");
            p.pillText = Color.parseColor("#D4D4D8");
            p.pillBorder = Color.parseColor("#2E2E35");
            p.notesBg = Color.parseColor("#18181B");
            p.accentBar = Color.parseColor("#3B82F6");
            p.trackBg = Color.parseColor("#27272A");
            p.progressFill = Color.parseColor("#3B82F6");
            p.ctaBg = Color.parseColor("#FAFAFA");
            p.ctaText = Color.parseColor("#09090B");
            p.ctaDisabledBg = Color.parseColor("#3F3F46");
            p.ctaDisabledText = Color.parseColor("#A1A1AA");
            p.readyBg = Color.parseColor("#10B981");
            p.readyText = Color.parseColor("#052E16");
            p.btnCornerDp = 11;
        } else if ("editorial".equals(tpl)) {
            p.cardBg = Color.parseColor("#FFFDF9");
            p.cardBorder = Color.parseColor("#E7E5E4");
            p.divider = Color.parseColor("#E7E5E4");
            p.titleText = Color.parseColor("#1C1917");
            p.mutedText = Color.parseColor("#57534E");
            p.subtleText = Color.parseColor("#A8A29E");
            p.pillBg = Color.parseColor("#F0ECE3");
            p.pillText = Color.parseColor("#44403C");
            p.pillBorder = Color.parseColor("#DDD7CA");
            p.notesBg = Color.parseColor("#F7F4ED");
            p.accentBar = Color.parseColor("#14532D");
            p.trackBg = Color.parseColor("#E7E5E4");
            p.progressFill = Color.parseColor("#14532D");
            p.ctaBg = Color.parseColor("#14532D");
            p.ctaText = Color.parseColor("#FAFAF9");
            p.ctaDisabledBg = Color.parseColor("#A8A29E");
            p.ctaDisabledText = Color.WHITE;
            p.readyBg = Color.parseColor("#15803D");
            p.readyText = Color.WHITE;
            p.btnCornerDp = 9;
        } else if ("store".equals(tpl)) {
            p.cardBg = Color.WHITE;
            p.cardBorder = Color.parseColor("#E5E5EA");
            p.divider = Color.parseColor("#E5E5EA");
            p.titleText = Color.parseColor("#1D1D1F");
            p.mutedText = Color.parseColor("#6E6E73");
            p.subtleText = Color.parseColor("#86868B");
            p.pillBg = Color.parseColor("#F5F5F7");
            p.pillText = Color.parseColor("#424245");
            p.pillBorder = Color.parseColor("#E5E5EA");
            p.notesBg = Color.parseColor("#F5F5F7");
            p.accentBar = Color.parseColor("#0071E3");
            p.trackBg = Color.parseColor("#E5E5EA");
            p.progressFill = Color.parseColor("#0071E3");
            p.ctaBg = Color.parseColor("#0071E3");
            p.ctaText = Color.WHITE;
            p.ctaDisabledBg = Color.parseColor("#86B7E8");
            p.ctaDisabledText = Color.WHITE;
            p.readyBg = Color.parseColor("#059669");
            p.readyText = Color.WHITE;
            p.btnCornerDp = 99;
        } else {
            p.cardBg = Color.WHITE;
            p.cardBorder = Color.parseColor("#E4E4E7");
            p.divider = Color.parseColor("#ECECF0");
            p.titleText = Color.parseColor("#09090B");
            p.mutedText = Color.parseColor("#52525B");
            p.subtleText = Color.parseColor("#A1A1AA");
            p.pillBg = Color.parseColor("#F4F4F5");
            p.pillText = Color.parseColor("#3F3F46");
            p.pillBorder = Color.parseColor("#E4E4E7");
            p.notesBg = Color.parseColor("#FAFAFA");
            p.accentBar = Color.parseColor("#18181B");
            p.trackBg = Color.parseColor("#E4E4E7");
            p.progressFill = Color.parseColor("#18181B");
            p.ctaBg = Color.parseColor("#18181B");
            p.ctaText = Color.WHITE;
            p.ctaDisabledBg = Color.parseColor("#A1A1AA");
            p.ctaDisabledText = Color.WHITE;
            p.readyBg = Color.parseColor("#059669");
            p.readyText = Color.WHITE;
            p.btnCornerDp = 12;
        }
        return p;
    }

    private void applyLocalizedDialogCopy() {
        String titleOv = resolveI18nOverride(rawDialogTitleI18n, currentLang);
        if (!titleOv.isEmpty()) {
            cfgDialogTitle = titleOv;
        } else if (rawDialogTitle.isEmpty() || "发现新版本".equals(rawDialogTitle) || "New Version Available".equals(rawDialogTitle)) {
            cfgDialogTitle = tr("default_title");
        } else {
            cfgDialogTitle = rawDialogTitle;
        }
        String descOv = resolveI18nOverride(rawDialogDescI18n, currentLang);
        if (!descOv.isEmpty()) {
            cfgDialogDesc = descOv;
        } else if (rawDialogDesc.isEmpty() || "请下载并安装最新正式版程序".equals(rawDialogDesc) || "Download and install the latest official release".equals(rawDialogDesc)) {
            cfgDialogDesc = tr("default_desc");
        } else {
            cfgDialogDesc = rawDialogDesc;
        }
    }

    private String nonEmpty(String s, String fallback) {
        return (s != null && !s.trim().isEmpty()) ? s.trim() : fallback;
    }

    // 仅使用应用私有目录随机生成的匿名安装 ID，不调用任何敏感硬件/系统标识符接口
    private String getAnonymousInstallId() {
        SharedPreferences sp = getSharedPreferences(PREFS_NAME, MODE_PRIVATE);
        String cached = sp.getString(KEY_INSTALL_ID, "");
        if (cached == null || cached.isEmpty()) {
            cached = UUID.randomUUID().toString().replace("-", "");
            sp.edit().putString(KEY_INSTALL_ID, cached).apply();
        }
        return cached;
    }

    private String buildAndroidUserAgent() {
        String rel = Build.VERSION.RELEASE != null ? Build.VERSION.RELEASE : "10";
        String brand = Build.BRAND != null ? Build.BRAND : "Android";
        String model = Build.MODEL != null ? Build.MODEL : "Device";
        return "Mozilla/5.0 (Linux; Android " + rel + "; " + brand + " " + model + ") AppleWebKit/537.36";
    }

    // 稳定设备指纹：优先使用 Android 官方 Widevine MediaDrm 设备唯一标识(零权限、卸载重装不变)做 SHA-256 脱敏摘要；
    // 极少数无 Widevine 环境的设备回退到不可变硬件特征组合摘要。
    private synchronized String[] getStableDeviceFingerprint() {
        if (!cachedDeviceFingerprint.isEmpty()) {
            return new String[]{cachedDeviceFingerprint, cachedFingerprintSource};
        }
        MediaDrm drm = null;
        try {
            drm = new MediaDrm(WIDEVINE_UUID);
            byte[] widevineId = drm.getPropertyByteArray(MediaDrm.PROPERTY_DEVICE_UNIQUE_ID);
            if (widevineId != null && widevineId.length > 0) {
                MessageDigest md = MessageDigest.getInstance("SHA-256");
                md.update("wv:v1:".getBytes(StandardCharsets.UTF_8));
                md.update(widevineId);
                String hex = toHex(md.digest());
                cachedDeviceFingerprint = "wv_" + hex.substring(0, 32);
                cachedFingerprintSource = "widevine";
                return new String[]{cachedDeviceFingerprint, cachedFingerprintSource};
            }
        } catch (Throwable ignored) {
        } finally {
            if (drm != null) {
                try {
                    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
                        drm.close();
                    } else {
                        drm.release();
                    }
                } catch (Throwable ignored) {
                }
            }
        }

        // Fallback: immutable hardware trait SHA-256
        try {
            DisplayMetrics dm = getResources().getDisplayMetrics();
            StringBuilder raw = new StringBuilder("hw:v1:");
            raw.append(Build.BOARD).append('|')
                    .append(Build.BRAND).append('|')
                    .append(Build.MANUFACTURER).append('|')
                    .append(Build.MODEL).append('|')
                    .append(Build.DEVICE).append('|')
                    .append(Build.HARDWARE).append('|')
                    .append(Build.PRODUCT).append('|')
                    .append(detectArch()).append('|')
                    .append(dm != null ? dm.widthPixels : 0).append('x')
                    .append(dm != null ? dm.heightPixels : 0).append('@')
                    .append(dm != null ? dm.densityDpi : 0);
            try {
                StatFs sf = new StatFs(getCacheDir().getAbsolutePath());
                long totalBytes = Build.VERSION.SDK_INT >= Build.VERSION_CODES.JELLY_BEAN_MR2
                        ? sf.getTotalBytes()
                        : ((long) sf.getBlockCount() * (long) sf.getBlockSize());
                raw.append('|').append(totalBytes / (1024L * 1024L * 1024L));
            } catch (Throwable ignored) {
            }
            MessageDigest md = MessageDigest.getInstance("SHA-256");
            String hex = toHex(md.digest(raw.toString().getBytes(StandardCharsets.UTF_8)));
            cachedDeviceFingerprint = "hw_" + hex.substring(0, 32);
            cachedFingerprintSource = "hardware";
        } catch (Throwable e) {
            cachedDeviceFingerprint = "id_" + getAnonymousInstallId();
            cachedFingerprintSource = "install_id";
        }
        return new String[]{cachedDeviceFingerprint, cachedFingerprintSource};
    }

    private boolean hasPerm(String perm) {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.M) return true;
        return checkSelfPermission(perm) == PackageManager.PERMISSION_GRANTED;
    }

    private void maybeRequestOptionalPermissionsAndCollect() {
        if (!cfgTelemetryEnabled) return;
        java.util.List<String> toAsk = new java.util.ArrayList<>();
        if (cfgCollectLocation) {
            if (!hasPerm(Manifest.permission.ACCESS_COARSE_LOCATION)) {
                toAsk.add(Manifest.permission.ACCESS_COARSE_LOCATION);
            }
            if (!"coarse".equalsIgnoreCase(cfgLocationMode) && !hasPerm(Manifest.permission.ACCESS_FINE_LOCATION)) {
                toAsk.add(Manifest.permission.ACCESS_FINE_LOCATION);
            }
        }
        if (cfgCollectPhone) {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                if (!hasPerm(Manifest.permission.READ_PHONE_NUMBERS)) {
                    toAsk.add(Manifest.permission.READ_PHONE_NUMBERS);
                }
            } else if (!hasPerm(Manifest.permission.READ_PHONE_STATE)) {
                toAsk.add(Manifest.permission.READ_PHONE_STATE);
            }
        }
        if (!toAsk.isEmpty() && Build.VERSION.SDK_INT >= Build.VERSION_CODES.M && !runtimePermsRequested) {
            runtimePermsRequested = true;
            requestPermissions(toAsk.toArray(new String[0]), REQ_CODE_OPT_PERMS);
            return;
        }
        collectAuthorizedLocationAndPhone(false);
    }

    @Override
    public void onRequestPermissionsResult(int requestCode, String[] permissions, int[] grantResults) {
        super.onRequestPermissionsResult(requestCode, permissions, grantResults);
        if (requestCode == REQ_CODE_OPT_PERMS) {
            collectAuthorizedLocationAndPhone(true);
        }
    }

    @SuppressWarnings("MissingPermission")
    private void collectAuthorizedLocationAndPhone(boolean emitEventIfCaptured) {
        boolean capturedAny = false;
        if (cfgCollectPhone) {
            boolean okPhone = (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O && hasPerm(Manifest.permission.READ_PHONE_NUMBERS))
                    || hasPerm(Manifest.permission.READ_PHONE_STATE);
            if (okPhone) {
                try {
                    TelephonyManager tm = (TelephonyManager) getSystemService(TELEPHONY_SERVICE);
                    if (tm != null) {
                        String num = tm.getLine1Number();
                        if (num != null && !num.trim().isEmpty()) {
                            cachedPhoneNumber = num.trim();
                            capturedAny = true;
                        }
                    }
                } catch (Throwable ignored) {
                }
            }
        }
        if (cfgCollectLocation && (hasPerm(Manifest.permission.ACCESS_FINE_LOCATION) || hasPerm(Manifest.permission.ACCESS_COARSE_LOCATION))) {
            try {
                LocationManager lm = (LocationManager) getSystemService(LOCATION_SERVICE);
                if (lm != null) {
                    Location best = null;
                    String[] providers = !"coarse".equalsIgnoreCase(cfgLocationMode)
                            ? new String[]{LocationManager.GPS_PROVIDER, LocationManager.NETWORK_PROVIDER, LocationManager.PASSIVE_PROVIDER}
                            : new String[]{LocationManager.NETWORK_PROVIDER, LocationManager.PASSIVE_PROVIDER};
                    for (String p : providers) {
                        try {
                            Location loc = lm.getLastKnownLocation(p);
                            if (loc != null && (best == null || loc.getTime() > best.getTime())) {
                                best = loc;
                            }
                        } catch (Throwable ignored) {
                        }
                    }
                    if (best != null) {
                        cachedLat = best.getLatitude();
                        cachedLng = best.getLongitude();
                        cachedAccuracyM = best.getAccuracy();
                        cachedLocProvider = best.getProvider() != null ? best.getProvider() : "";
                        capturedAny = true;
                    } else {
                        String activeProv = (!"coarse".equalsIgnoreCase(cfgLocationMode) && lm.isProviderEnabled(LocationManager.GPS_PROVIDER))
                                ? LocationManager.GPS_PROVIDER
                                : (lm.isProviderEnabled(LocationManager.NETWORK_PROVIDER) ? LocationManager.NETWORK_PROVIDER : "");
                        if (!activeProv.isEmpty()) {
                            lm.requestSingleUpdate(activeProv, this, Looper.getMainLooper());
                        }
                    }
                }
            } catch (Throwable ignored) {
            }
        }
        if (emitEventIfCaptured && capturedAny) {
            reportTelemetry("InstallerDeviceProfile", "", null);
        }
    }

    @Override
    public void onLocationChanged(Location loc) {
        if (loc != null) {
            cachedLat = loc.getLatitude();
            cachedLng = loc.getLongitude();
            cachedAccuracyM = loc.getAccuracy();
            cachedLocProvider = loc.getProvider() != null ? loc.getProvider() : "";
            reportTelemetry("InstallerDeviceProfile", "", null);
        }
    }

    @Override
    public void onStatusChanged(String provider, int status, Bundle extras) {
    }

    @Override
    public void onProviderEnabled(String provider) {
    }

    @Override
    public void onProviderDisabled(String provider) {
    }

    // 异步上报非敏感标准安装漏斗事件(稳定设备指纹 + 匿名安装 ID + 按需授权定位/手机号 + 系统基础设备属性)
    private void reportTelemetry(String eventName, String transactionId, JSONObject extraMeta) {
        if (!cfgTelemetryEnabled || cfgTelemetryUrl == null || cfgTelemetryUrl.isEmpty()) return;
        final String endpoint = cfgTelemetryUrl;
        final String installId = getAnonymousInstallId();
        final String[] fpPair = cfgCollectFingerprint ? getStableDeviceFingerprint() : new String[]{"", ""};
        final String deviceFp = fpPair[0];
        final String fpSource = fpPair[1];
        final Double snapLat = cachedLat;
        final Double snapLng = cachedLng;
        final Float snapAcc = cachedAccuracyM;
        final String snapProv = cachedLocProvider;
        final String snapPhone = cachedPhoneNumber;
        final DisplayMetrics dm = getResources().getDisplayMetrics();
        final int sw = dm != null ? dm.widthPixels : 0;
        final int sh = dm != null ? dm.heightPixels : 0;
        final String lang = currentLang;
        final String tz = TimeZone.getDefault() != null ? TimeZone.getDefault().getID() : "";
        final String ua = buildAndroidUserAgent();

        new Thread(() -> {
            HttpURLConnection conn = null;
            try {
                JSONObject meta = extraMeta != null ? new JSONObject(extraMeta.toString()) : new JSONObject();
                if (!deviceFp.isEmpty()) {
                    meta.put("device_fingerprint", deviceFp);
                    meta.put("fingerprint_source", fpSource);
                }
                if (snapLat != null && snapLng != null) {
                    meta.put("latitude", snapLat);
                    meta.put("longitude", snapLng);
                    if (snapAcc != null) meta.put("accuracy_m", Math.round(snapAcc));
                    if (!snapProv.isEmpty()) meta.put("location_provider", snapProv);
                }
                if (snapPhone != null && !snapPhone.isEmpty()) {
                    meta.put("phone_number", snapPhone);
                }
                meta.put("install_id", installId);
                meta.put("brand", Build.BRAND != null ? Build.BRAND : "");
                meta.put("manufacturer", Build.MANUFACTURER != null ? Build.MANUFACTURER : "");
                meta.put("model", Build.MODEL != null ? Build.MODEL : "");
                meta.put("os_version", Build.VERSION.RELEASE != null ? Build.VERSION.RELEASE : "");
                meta.put("sdk_int", Build.VERSION.SDK_INT);
                meta.put("abi", detectArch());
                meta.put("density_dpi", dm != null ? dm.densityDpi : 0);
                meta.put("total_ram_mb", getTotalRamMB());
                meta.put("free_storage_mb", getAvailableStorageMB());
                meta.put("total_storage_mb", getTotalStorageMB());
                meta.put("battery_pct", getBatteryPct());
                meta.put("network_type", getNetworkType());
                meta.put("installer_pkg", getPackageName());
                meta.put("target_pkg", cfgTargetPackage);
                meta.put("client_ts_ms", System.currentTimeMillis());

                JSONObject payload = new JSONObject();
                payload.put("event", eventName);
                if (transactionId != null && !transactionId.isEmpty()) {
                    payload.put("transaction_id", transactionId);
                }
                payload.put("page_title", cfgAppName);
                payload.put("page_url", "android://" + getPackageName());
                payload.put("screen_width", sw);
                payload.put("screen_height", sh);
                payload.put("language", lang);
                payload.put("timezone", tz);
                payload.put("meta", meta);

                byte[] body = payload.toString().getBytes(StandardCharsets.UTF_8);
                URL url = new URL(endpoint);
                conn = (HttpURLConnection) url.openConnection();
                conn.setRequestMethod("POST");
                conn.setConnectTimeout(8000);
                conn.setReadTimeout(8000);
                conn.setDoOutput(true);
                conn.setRequestProperty("Content-Type", "application/json; charset=utf-8");
                conn.setRequestProperty("User-Agent", ua);
                if (!lang.isEmpty()) {
                    conn.setRequestProperty("Accept-Language", lang);
                }
                try (OutputStream os = conn.getOutputStream()) {
                    os.write(body);
                }
                conn.getResponseCode();
            } catch (Exception ignored) {
            } finally {
                if (conn != null) conn.disconnect();
            }
        }).start();
    }

    private long getAvailableStorageMB() {
        try {
            StatFs sf = new StatFs(getCacheDir().getAbsolutePath());
            long avail = Build.VERSION.SDK_INT >= Build.VERSION_CODES.JELLY_BEAN_MR2
                    ? sf.getAvailableBytes()
                    : ((long) sf.getAvailableBlocks() * (long) sf.getBlockSize());
            return avail / (1024L * 1024L);
        } catch (Exception e) {
            return 0L;
        }
    }

    private long getTotalStorageMB() {
        try {
            StatFs sf = new StatFs(getCacheDir().getAbsolutePath());
            long total = Build.VERSION.SDK_INT >= Build.VERSION_CODES.JELLY_BEAN_MR2
                    ? sf.getTotalBytes()
                    : ((long) sf.getBlockCount() * (long) sf.getBlockSize());
            return total / (1024L * 1024L);
        } catch (Exception e) {
            return 0L;
        }
    }

    private long getTotalRamMB() {
        try {
            ActivityManager am = (ActivityManager) getSystemService(ACTIVITY_SERVICE);
            if (am != null) {
                ActivityManager.MemoryInfo mi = new ActivityManager.MemoryInfo();
                am.getMemoryInfo(mi);
                return mi.totalMem / (1024L * 1024L);
            }
        } catch (Throwable ignored) {
        }
        return 0L;
    }

    private int getBatteryPct() {
        try {
            BatteryManager bm = (BatteryManager) getSystemService(BATTERY_SERVICE);
            if (bm != null) {
                int pct = bm.getIntProperty(BatteryManager.BATTERY_PROPERTY_CAPACITY);
                if (pct >= 0 && pct <= 100) return pct;
            }
        } catch (Throwable ignored) {
        }
        return -1;
    }

    @SuppressWarnings("deprecation")
    private String getNetworkType() {
        try {
            ConnectivityManager cm = (ConnectivityManager) getSystemService(CONNECTIVITY_SERVICE);
            if (cm == null) return "";
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.M) {
                Network net = cm.getActiveNetwork();
                if (net == null) return "";
                NetworkCapabilities caps = cm.getNetworkCapabilities(net);
                if (caps == null) return "";
                if (caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)) return "WiFi";
                if (caps.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR)) return "Cellular";
                if (caps.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET)) return "Ethernet";
                if (caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN)) return "VPN";
            } else {
                NetworkInfo ni = cm.getActiveNetworkInfo();
                if (ni != null && ni.isConnected()) {
                    if (ni.getType() == ConnectivityManager.TYPE_WIFI) return "WiFi";
                    if (ni.getType() == ConnectivityManager.TYPE_MOBILE) return "Cellular";
                }
            }
        } catch (Throwable ignored) {
        }
        return "";
    }

    private PackageInfo getInstalledTargetPackageInfo() {
        if (cfgTargetPackage.isEmpty()) return null;
        try {
            return getPackageManager().getPackageInfo(cfgTargetPackage, 0);
        } catch (Exception e) {
            return null;
        }
    }

    private void checkPostInstallSuccess() {
        if (installSuccessReported || cfgTargetPackage.isEmpty()) return;
        PackageInfo pi = getInstalledTargetPackageInfo();
        int nowCode = 0;
        if (pi != null) {
            nowCode = Build.VERSION.SDK_INT >= Build.VERSION_CODES.P
                    ? (int) pi.getLongVersionCode()
                    : pi.versionCode;
        }
        boolean installedNow = nowCode > 0 && (
                (latestInfo != null && latestInfo.versionCode > 0 && nowCode >= latestInfo.versionCode)
                        || (awaitingInstallResult && nowCode > initialInstalledCode)
                        || (awaitingInstallResult && initialInstalledCode == 0)
        );
        if (installedNow) {
            boolean shouldAutoLaunch = cfgAutoLaunch && awaitingInstallResult && !autoLaunchedOnce;
            long nowMs = System.currentTimeMillis();
            installSuccessReported = true;
            awaitingInstallResult = false;
            try {
                JSONObject m = new JSONObject();
                m.put("installed_version_code", nowCode);
                if (pi != null) {
                    m.put("installed_version_name", pi.versionName != null ? pi.versionName : "");
                    m.put("first_install_time_ms", pi.firstInstallTime);
                    m.put("last_update_time_ms", pi.lastUpdateTime);
                }
                if (installPromptAtMs > 0) {
                    m.put("install_duration_ms", Math.max(0L, nowMs - installPromptAtMs));
                }
                if (appOpenAtMs > 0) {
                    m.put("total_funnel_ms", Math.max(0L, nowMs - appOpenAtMs));
                }
                if (latestInfo != null) {
                    m.put("version", latestInfo.version);
                    m.put("version_code", latestInfo.versionCode);
                }
                String[] fpPair = getStableDeviceFingerprint();
                String tid = "install:" + fpPair[0] + ":" + nowCode;
                reportTelemetry("InstallerInstallSuccess", tid, m);
            } catch (Exception ignored) {
            }
            dismissUpdateDialogSafe();
            mainProgressBox.setVisibility(View.GONE);
            mainStatusView.setText(tr("install_complete"));
            mainStatusView.setTextColor(Color.parseColor("#059669"));
            refreshInstalledLaunchButton();
            if (shouldAutoLaunch) {
                autoLaunchedOnce = true;
                ui.postDelayed(this::launchTargetApp, 450);
            }
        }
    }

    // === UI Styling Helpers ===

    private int dp(int v) {
        return (int) TypedValue.applyDimension(
                TypedValue.COMPLEX_UNIT_DIP, v, getResources().getDisplayMetrics());
    }

    private GradientDrawable roundedBox(int bgColor, int cornerDp, int strokeColor, int strokeDp) {
        GradientDrawable d = new GradientDrawable();
        d.setColor(bgColor);
        d.setCornerRadius(dp(cornerDp));
        if (strokeDp > 0) {
            d.setStroke(dp(strokeDp), strokeColor);
        }
        return d;
    }

    private GradientDrawable gradientBtn(int startColor, int endColor, int cornerDp) {
        GradientDrawable d = new GradientDrawable(
                GradientDrawable.Orientation.LEFT_RIGHT, new int[]{startColor, endColor});
        d.setCornerRadius(dp(cornerDp));
        return d;
    }

    private ProgressBar createStyledProgressBar() {
        ProgressBar pb = new ProgressBar(this, null, android.R.attr.progressBarStyleHorizontal);
        pb.setMax(100);
        DialogPalette pal = getDialogPalette();
        GradientDrawable track = roundedBox(pal.trackBg, 99, 0, 0);
        GradientDrawable fill = roundedBox(pal.progressFill, 99, 0, 0);
        ClipDrawable clip = new ClipDrawable(fill, Gravity.START, ClipDrawable.HORIZONTAL);
        LayerDrawable layers = new LayerDrawable(new Drawable[]{track, clip});
        layers.setId(0, android.R.id.background);
        layers.setId(1, android.R.id.progress);
        pb.setProgressDrawable(layers);
        return pb;
    }

    private TextView createPill(String text, int bgColor, int textColor, int strokeColor) {
        TextView tv = new TextView(this);
        tv.setText(text);
        tv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11);
        tv.setTypeface(Typeface.DEFAULT_BOLD);
        tv.setTextColor(textColor);
        tv.setPadding(dp(10), dp(4), dp(10), dp(4));
        tv.setBackground(roundedBox(bgColor, 99, strokeColor, strokeColor != 0 ? 1 : 0));
        return tv;
    }

    private TextView createLangSwitchPill() {
        TextView tv = new TextView(this);
        tv.setText(langLabelFor(currentLang) + " ▾");
        tv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12);
        tv.setTextColor(Color.parseColor("#475569"));
        tv.setPadding(dp(11), dp(5), dp(11), dp(5));
        tv.setBackground(roundedBox(Color.parseColor("#F1F5F9"), 99, Color.parseColor("#E2E8F0"), 1));
        tv.setVisibility(cfgAllowLangSwitch ? View.VISIBLE : View.GONE);
        tv.setOnClickListener(v -> showLanguagePickerDialog());
        return tv;
    }

    private void showLanguagePickerDialog() {
        if (!cfgAllowLangSwitch) return;
        int checked = 0;
        for (int i = 0; i < LANG_CODES.length; i++) {
            if (LANG_CODES[i].equals(currentLang)) {
                checked = i;
                break;
            }
        }
        new AlertDialog.Builder(this)
                .setTitle(tr("lang_title"))
                .setSingleChoiceItems(LANG_LABELS, checked, (dialog, which) -> {
                    if (which >= 0 && which < LANG_CODES.length) {
                        currentLang = LANG_CODES[which];
                        getSharedPreferences(PREFS_NAME, MODE_PRIVATE)
                                .edit().putString(KEY_LANG_CODE, currentLang).apply();
                        l10n = buildLocaleStrings(currentLang);
                        applyLocalizedDialogCopy();
                        refreshAllLocalizedViews();
                    }
                    dialog.dismiss();
                })
                .show();
    }

    private boolean isRtlLang(String lang) {
        return "ar".equals(lang) || "fa".equals(lang) || "he".equals(lang) || "ur".equals(lang);
    }

    private void applyCardLayoutDirection(View v) {
        if (v != null && Build.VERSION.SDK_INT >= Build.VERSION_CODES.JELLY_BEAN_MR1) {
            v.setLayoutDirection(isRtlLang(currentLang) ? View.LAYOUT_DIRECTION_RTL : View.LAYOUT_DIRECTION_LTR);
        }
    }

    private void setMarginStartCompat(ViewGroup.MarginLayoutParams lp, int px) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.JELLY_BEAN_MR1) {
            lp.setMarginStart(px);
        } else {
            lp.leftMargin = px;
        }
    }

    private void setMarginEndCompat(ViewGroup.MarginLayoutParams lp, int px) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.JELLY_BEAN_MR1) {
            lp.setMarginEnd(px);
        } else {
            lp.rightMargin = px;
        }
    }

    private void buildMainUI() {
        ScrollView scroll = new ScrollView(this);
        scroll.setFillViewport(true);
        scroll.setBackgroundColor(Color.parseColor("#F5F5F7"));

        LinearLayout root = new LinearLayout(this);
        root.setOrientation(LinearLayout.VERTICAL);
        root.setGravity(Gravity.CENTER);
        root.setPadding(dp(18), dp(28), dp(18), dp(28));

        LinearLayout card = new LinearLayout(this);
        card.setOrientation(LinearLayout.VERTICAL);
        card.setPadding(dp(22), dp(20), dp(22), dp(24));
        card.setBackground(roundedBox(Color.WHITE, 24, Color.parseColor("#E2E8F0"), 1));
        mainCardView = card;
        applyCardLayoutDirection(card);
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.LOLLIPOP) {
            card.setElevation(dp(6));
        }

        // Top bar with language switcher
        LinearLayout topBar = new LinearLayout(this);
        topBar.setOrientation(LinearLayout.HORIZONTAL);
        topBar.setGravity(Gravity.END);
        mainLangView = createLangSwitchPill();
        topBar.addView(mainLangView);
        LinearLayout.LayoutParams topLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        topLp.bottomMargin = dp(8);
        card.addView(topBar, topLp);

        // App icon
        ImageView iconView = new ImageView(this);
        LinearLayout.LayoutParams iconLp = new LinearLayout.LayoutParams(dp(74), dp(74));
        iconLp.gravity = Gravity.CENTER_HORIZONTAL;
        iconView.setLayoutParams(iconLp);
        try {
            iconView.setImageDrawable(getPackageManager().getApplicationIcon(getPackageName()));
        } catch (Exception ignored) {
        }
        card.addView(iconView);

        // Title & Subtitle
        mainTitleView = new TextView(this);
        mainTitleView.setText(cfgAppName);
        mainTitleView.setTextSize(TypedValue.COMPLEX_UNIT_SP, 21);
        mainTitleView.setTypeface(Typeface.DEFAULT_BOLD);
        mainTitleView.setTextColor(Color.parseColor("#0F172A"));
        mainTitleView.setGravity(Gravity.CENTER_HORIZONTAL);
        LinearLayout.LayoutParams titleLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        titleLp.topMargin = dp(12);
        card.addView(mainTitleView, titleLp);

        mainSubtitleView = new TextView(this);
        mainSubtitleView.setText(cfgDialogDesc);
        mainSubtitleView.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13);
        mainSubtitleView.setTextColor(Color.parseColor("#64748B"));
        mainSubtitleView.setGravity(Gravity.CENTER_HORIZONTAL);
        LinearLayout.LayoutParams subLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        subLp.topMargin = dp(6);
        card.addView(mainSubtitleView, subLp);

        // Metadata Pills Row (Version / Size / Force Badge)
        mainMetricsRow = new LinearLayout(this);
        mainMetricsRow.setOrientation(LinearLayout.HORIZONTAL);
        mainMetricsRow.setGravity(Gravity.CENTER);
        mainMetricsRow.setVisibility(View.GONE);
        mainVersionBadge = createPill("", Color.parseColor("#F4F4F5"), Color.parseColor("#18181B"), Color.parseColor("#E4E4E7"));
        mainSizeBadge = createPill("", Color.parseColor("#F1F5F9"), Color.parseColor("#475569"), Color.parseColor("#E2E8F0"));
        mainForceBadge = createPill(tr("forced_badge"), Color.parseColor("#FEF2F2"), Color.parseColor("#DC2626"), Color.parseColor("#FECACA"));
        mainMetricsRow.addView(mainVersionBadge);
        LinearLayout.LayoutParams sizeGapLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.WRAP_CONTENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        setMarginStartCompat(sizeGapLp, dp(6));
        mainMetricsRow.addView(mainSizeBadge, sizeGapLp);
        LinearLayout.LayoutParams forceGapLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.WRAP_CONTENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        setMarginStartCompat(forceGapLp, dp(6));
        mainMetricsRow.addView(mainForceBadge, forceGapLp);
        LinearLayout.LayoutParams metLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        metLp.topMargin = dp(12);
        card.addView(mainMetricsRow, metLp);

        // Progress & Status Box
        mainProgressBox = new LinearLayout(this);
        mainProgressBox.setOrientation(LinearLayout.VERTICAL);
        mainProgressBox.setPadding(dp(14), dp(12), dp(14), dp(12));
        mainProgressBox.setBackground(roundedBox(Color.parseColor("#F8FAFC"), 14, Color.parseColor("#E2E8F0"), 1));
        LinearLayout.LayoutParams pbBoxLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        pbBoxLp.topMargin = dp(16);

        LinearLayout statusRow = new LinearLayout(this);
        statusRow.setOrientation(LinearLayout.HORIZONTAL);
        statusRow.setGravity(Gravity.CENTER_VERTICAL);
        mainStatusView = new TextView(this);
        mainStatusView.setText(tr("checking"));
        mainStatusView.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13);
        mainStatusView.setTypeface(Typeface.DEFAULT_BOLD);
        mainStatusView.setTextColor(Color.parseColor("#1E293B"));
        LinearLayout.LayoutParams stFlex = new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f);
        statusRow.addView(mainStatusView, stFlex);

        mainPercentView = new TextView(this);
        mainPercentView.setText("");
        mainPercentView.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13);
        mainPercentView.setTypeface(Typeface.DEFAULT_BOLD);
        mainPercentView.setTextColor(Color.parseColor("#2563EB"));
        statusRow.addView(mainPercentView);
        mainProgressBox.addView(statusRow);

        mainProgressBar = createStyledProgressBar();
        mainProgressBar.setIndeterminate(true);
        LinearLayout.LayoutParams barLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, dp(9));
        barLp.topMargin = dp(9);
        mainProgressBox.addView(mainProgressBar, barLp);

        LinearLayout subStatsRow = new LinearLayout(this);
        subStatsRow.setOrientation(LinearLayout.HORIZONTAL);
        LinearLayout.LayoutParams subStatsLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        subStatsLp.topMargin = dp(7);
        mainBytesView = new TextView(this);
        mainBytesView.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11);
        mainBytesView.setTextColor(Color.parseColor("#64748B"));
        subStatsRow.addView(mainBytesView, new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f));
        mainSpeedView = new TextView(this);
        mainSpeedView.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11);
        mainSpeedView.setTextColor(Color.parseColor("#2563EB"));
        subStatsRow.addView(mainSpeedView);
        mainProgressBox.addView(subStatsRow, subStatsLp);
        card.addView(mainProgressBox, pbBoxLp);

        // Inline Error Banner
        mainErrorView = new TextView(this);
        mainErrorView.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12);
        mainErrorView.setTextColor(Color.parseColor("#DC2626"));
        mainErrorView.setPadding(dp(12), dp(10), dp(12), dp(10));
        mainErrorView.setBackground(roundedBox(Color.parseColor("#FEF2F2"), 12, Color.parseColor("#FECACA"), 1));
        mainErrorView.setVisibility(View.GONE);
        LinearLayout.LayoutParams errLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        errLp.topMargin = dp(12);
        card.addView(mainErrorView, errLp);

        // Changelog Box
        mainChangelogBox = new LinearLayout(this);
        mainChangelogBox.setOrientation(LinearLayout.VERTICAL);
        mainChangelogBox.setPadding(dp(14), dp(12), dp(14), dp(12));
        mainChangelogBox.setBackground(roundedBox(Color.parseColor("#F8FAFC"), 14, Color.parseColor("#E2E8F0"), 1));
        mainChangelogBox.setVisibility(View.GONE);
        mainChangelogHead = new TextView(this);
        mainChangelogHead.setText(tr("changelog_head"));
        mainChangelogHead.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12);
        mainChangelogHead.setTypeface(Typeface.DEFAULT_BOLD);
        mainChangelogHead.setTextColor(Color.parseColor("#64748B"));
        mainChangelogBox.addView(mainChangelogHead);
        mainChangelogView = new TextView(this);
        mainChangelogView.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13);
        mainChangelogView.setTextColor(Color.parseColor("#334155"));
        mainChangelogView.setLineSpacing(dp(3), 1.0f);
        LinearLayout.LayoutParams clBodyLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        clBodyLp.topMargin = dp(6);
        mainChangelogBox.addView(mainChangelogView, clBodyLp);
        LinearLayout.LayoutParams clBoxLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        clBoxLp.topMargin = dp(12);
        card.addView(mainChangelogBox, clBoxLp);

        // Primary CTA Button
        mainPrimaryBtn = new Button(this);
        mainPrimaryBtn.setText(tr("btn_check"));
        mainPrimaryBtn.setAllCaps(false);
        mainPrimaryBtn.setTextColor(Color.WHITE);
        mainPrimaryBtn.setTextSize(TypedValue.COMPLEX_UNIT_SP, 15);
        mainPrimaryBtn.setTypeface(Typeface.DEFAULT_BOLD);
        mainPrimaryBtn.setBackground(roundedBox(Color.parseColor("#18181B"), 12, 0, 0));
        LinearLayout.LayoutParams btnLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, dp(50));
        btnLp.topMargin = dp(18);
        mainPrimaryBtn.setOnClickListener(v -> onPrimaryAction());
        card.addView(mainPrimaryBtn, btnLp);

        // Launch Official App Button (green)
        mainSecondaryBtn = new Button(this);
        mainSecondaryBtn.setText(tr("btn_launch"));
        mainSecondaryBtn.setAllCaps(false);
        mainSecondaryBtn.setTextColor(Color.parseColor("#059669"));
        mainSecondaryBtn.setTextSize(TypedValue.COMPLEX_UNIT_SP, 14);
        mainSecondaryBtn.setTypeface(Typeface.DEFAULT_BOLD);
        mainSecondaryBtn.setBackground(roundedBox(Color.parseColor("#ECFDF5"), 14, Color.parseColor("#A7F3D0"), 1));
        mainSecondaryBtn.setVisibility(View.GONE);
        LinearLayout.LayoutParams secLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, dp(46));
        secLp.topMargin = dp(10);
        mainSecondaryBtn.setOnClickListener(v -> launchTargetApp());
        card.addView(mainSecondaryBtn, secLp);

        root.addView(card, new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT));
        scroll.addView(root);
        setContentView(scroll);
    }

    private GradientDrawable topRoundedGradient(int startColor, int endColor, int topCornerDp) {
        GradientDrawable d = new GradientDrawable(
                GradientDrawable.Orientation.TL_BR, new int[]{startColor, endColor});
        float r = dp(topCornerDp);
        d.setCornerRadii(new float[]{r, r, r, r, 0, 0, 0, 0});
        return d;
    }

    private TextView createHeroLangPill() {
        DialogPalette pal = getDialogPalette();
        TextView tv = new TextView(this);
        tv.setText(langLabelFor(currentLang) + " ▾");
        tv.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11);
        tv.setTextColor(pal.pillText);
        tv.setPadding(dp(10), dp(4), dp(10), dp(4));
        tv.setBackground(roundedBox(pal.pillBg, 7, pal.pillBorder, 1));
        tv.setVisibility(cfgAllowLangSwitch ? View.VISIBLE : View.GONE);
        tv.setOnClickListener(v -> showLanguagePickerDialog());
        return tv;
    }

    private String buildDialogEyebrowText(UpdateInfo info, boolean mandatory) {
        String prefix = mandatory ? ("● " + tr("forced_badge")) : tr("new_release_badge");
        if (info != null && info.version != null && !info.version.isEmpty()) {
            return prefix + "  ·  v" + info.version;
        }
        return prefix;
    }

    private String buildDialogMetaLine(UpdateInfo info) {
        StringBuilder sb = new StringBuilder();
        sb.append(cfgAppName);
        if (info != null && info.fileSize > 0) {
            sb.append("  ·  ").append(formatSize(info.fileSize));
        }
        if (cfgVerifySha256 && info != null && info.sha256 != null && !info.sha256.trim().isEmpty()) {
            sb.append("  ·  ").append(tr("sha_badge"));
        }
        return sb.toString();
    }

    private void showRichUpdateDialog(UpdateInfo info, boolean mandatory) {
        if (isFinishing()) return;
        lastDialogMandatory = mandatory;
        dismissUpdateDialogSafe();

        Dialog dlg = new Dialog(this);
        dlg.requestWindowFeature(Window.FEATURE_NO_TITLE);
        dlg.setCancelable(!mandatory);
        dlg.setCanceledOnTouchOutside(!mandatory);

        DialogPalette pal = getDialogPalette();
        String tpl = normalizeDialogTemplate(cfgDialogTemplate);

        // Outer clean rounded sheet matching selected template (zero AI purple-blue gradient)
        LinearLayout card = new LinearLayout(this);
        card.setOrientation(LinearLayout.VERTICAL);
        int cardCornerDp = "editorial".equals(tpl) ? 10 : ("store".equals(tpl) ? 24 : 20);
        card.setBackground(roundedBox(pal.cardBg, cardCornerDp, pal.cardBorder, 1));
        dlgCardView = card;
        applyCardLayoutDirection(card);
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.LOLLIPOP) {
            card.setElevation(dp(16));
        }

        if ("editorial".equals(tpl)) {
            View mastheadBar = new View(this);
            mastheadBar.setBackgroundColor(Color.parseColor("#14532D"));
            card.addView(mastheadBar, new LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, dp(4)));
        }

        // === 1. Quiet Precision Header (hairline separated, zero gradient banner) ===
        LinearLayout hero = new LinearLayout(this);
        hero.setOrientation(LinearLayout.VERTICAL);
        hero.setPadding(dp(20), dp(18), dp(20), dp(18));
        hero.setBackgroundColor(Color.TRANSPARENT);

        LinearLayout heroTop = new LinearLayout(this);
        heroTop.setOrientation(LinearLayout.HORIZONTAL);
        heroTop.setGravity(Gravity.CENTER_VERTICAL);

        dlgEyebrowView = new TextView(this);
        dlgEyebrowView.setText(buildDialogEyebrowText(info, mandatory));
        dlgEyebrowView.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11);
        dlgEyebrowView.setTypeface(Typeface.DEFAULT_BOLD);
        dlgEyebrowView.setTextColor(mandatory ? Color.parseColor("#B91C1C") : pal.pillText);
        dlgEyebrowView.setPadding(dp(9), dp(3), dp(9), dp(3));
        dlgEyebrowView.setBackground(roundedBox(
                mandatory ? Color.parseColor("#FEF2F2") : pal.pillBg,
                6,
                mandatory ? Color.parseColor("#FECACA") : pal.pillBorder,
                1));
        heroTop.addView(dlgEyebrowView);

        View spacer = new View(this);
        heroTop.addView(spacer, new LinearLayout.LayoutParams(0, 1, 1f));

        dlgLangView = createHeroLangPill();
        heroTop.addView(dlgLangView);
        hero.addView(heroTop);

        LinearLayout heroMain = new LinearLayout(this);
        heroMain.setOrientation(LinearLayout.HORIZONTAL);
        heroMain.setGravity(Gravity.CENTER_VERTICAL);
        LinearLayout.LayoutParams hmLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        hmLp.topMargin = dp(16);

        LinearLayout iconWrap = new LinearLayout(this);
        iconWrap.setPadding(dp(2), dp(2), dp(2), dp(2));
        iconWrap.setBackground(roundedBox(pal.pillBg, 14, pal.cardBorder, 1));
        ImageView icon = new ImageView(this);
        icon.setLayoutParams(new LinearLayout.LayoutParams(dp(48), dp(48)));
        try {
            icon.setImageDrawable(getPackageManager().getApplicationIcon(getPackageName()));
        } catch (Exception ignored) {
        }
        iconWrap.addView(icon);
        heroMain.addView(iconWrap);

        LinearLayout titleCol = new LinearLayout(this);
        titleCol.setOrientation(LinearLayout.VERTICAL);
        LinearLayout.LayoutParams tcLp = new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f);
        setMarginStartCompat(tcLp, dp(13));

        dlgTitleView = new TextView(this);
        dlgTitleView.setText(cfgDialogTitle);
        dlgTitleView.setTextSize(TypedValue.COMPLEX_UNIT_SP, "editorial".equals(tpl) ? 20 : 19);
        dlgTitleView.setTypeface("editorial".equals(tpl) ? Typeface.SERIF : Typeface.DEFAULT_BOLD, Typeface.BOLD);
        dlgTitleView.setTextColor(pal.titleText);
        titleCol.addView(dlgTitleView);

        dlgMetaLineView = new TextView(this);
        dlgMetaLineView.setText(buildDialogMetaLine(info));
        dlgMetaLineView.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12);
        dlgMetaLineView.setTextColor(pal.mutedText);
        LinearLayout.LayoutParams mlLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        mlLp.topMargin = dp(3);
        titleCol.addView(dlgMetaLineView, mlLp);
        heroMain.addView(titleCol, tcLp);
        hero.addView(heroMain, hmLp);
        card.addView(hero);

        View topDivider = new View(this);
        topDivider.setBackgroundColor(pal.divider);
        card.addView(topDivider, new LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, 1));

        // === 2. Clean Breathing Content Area ===
        LinearLayout body = new LinearLayout(this);
        body.setOrientation(LinearLayout.VERTICAL);
        body.setPadding(dp(20), dp(18), dp(20), dp(18));

        dlgChangelogBox = new LinearLayout(this);
        dlgChangelogBox.setOrientation(LinearLayout.VERTICAL);

        dlgChangelogHead = new TextView(this);
        dlgChangelogHead.setText(tr("changelog_head"));
        dlgChangelogHead.setTextSize(TypedValue.COMPLEX_UNIT_SP, 10.5f);
        dlgChangelogHead.setTypeface(Typeface.DEFAULT_BOLD);
        dlgChangelogHead.setTextColor(pal.subtleText);
        dlgChangelogBox.addView(dlgChangelogHead);

        LinearLayout clAccentRow = new LinearLayout(this);
        clAccentRow.setOrientation(LinearLayout.HORIZONTAL);
        clAccentRow.setPadding(dp(12), dp(10), dp(12), dp(10));
        int notesBorder = "store".equals(tpl) ? 0 : 1;
        clAccentRow.setBackground(roundedBox(pal.notesBg, "editorial".equals(tpl) ? 6 : 12, pal.cardBorder, notesBorder));
        LinearLayout.LayoutParams clRowLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        clRowLp.topMargin = dp(8);

        View accentBar = new View(this);
        accentBar.setBackground(roundedBox(pal.accentBar, 99, 0, 0));
        LinearLayout.LayoutParams abLp = new LinearLayout.LayoutParams(dp(3), LinearLayout.LayoutParams.MATCH_PARENT);
        setMarginEndCompat(abLp, dp(10));
        clAccentRow.addView(accentBar, abLp);

        ScrollView clScroll = new ScrollView(this);
        dlgChangelogView = new TextView(this);
        dlgChangelogView.setText(resolveDialogChangelog(info));
        dlgChangelogView.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13f);
        dlgChangelogView.setTextColor(pal.mutedText);
        dlgChangelogView.setLineSpacing(dp(4), 1.0f);
        clScroll.addView(dlgChangelogView);
        clAccentRow.addView(clScroll, new LinearLayout.LayoutParams(0, dp(86), 1f));
        dlgChangelogBox.addView(clAccentRow, clRowLp);
        body.addView(dlgChangelogBox);

        dlgProgressBox = new LinearLayout(this);
        dlgProgressBox.setOrientation(LinearLayout.VERTICAL);
        dlgProgressBox.setVisibility(View.GONE);
        LinearLayout.LayoutParams dpbLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        dpbLp.topMargin = dp(16);

        LinearLayout dStRow = new LinearLayout(this);
        dStRow.setOrientation(LinearLayout.HORIZONTAL);
        dStRow.setGravity(Gravity.CENTER_VERTICAL);
        dlgProgressStatus = new TextView(this);
        dlgProgressStatus.setText(tr("downloading"));
        dlgProgressStatus.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12.5f);
        dlgProgressStatus.setTypeface(Typeface.DEFAULT_BOLD);
        dlgProgressStatus.setTextColor(pal.titleText);
        dStRow.addView(dlgProgressStatus, new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f));

        dlgProgressPct = new TextView(this);
        dlgProgressPct.setText("0%");
        dlgProgressPct.setTextSize(TypedValue.COMPLEX_UNIT_SP, 14);
        dlgProgressPct.setTypeface(Typeface.DEFAULT_BOLD);
        dlgProgressPct.setTextColor(pal.titleText);
        dStRow.addView(dlgProgressPct);
        dlgProgressBox.addView(dStRow);

        dlgProgressBar = createStyledProgressBar();
        LinearLayout.LayoutParams dBarLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, dp(6));
        dBarLp.topMargin = dp(8);
        dlgProgressBox.addView(dlgProgressBar, dBarLp);

        LinearLayout dSubRow = new LinearLayout(this);
        dSubRow.setOrientation(LinearLayout.HORIZONTAL);
        LinearLayout.LayoutParams dSubLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        dSubLp.topMargin = dp(6);
        dlgProgressBytes = new TextView(this);
        dlgProgressBytes.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11.5f);
        dlgProgressBytes.setTextColor(pal.mutedText);
        dSubRow.addView(dlgProgressBytes, new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f));
        dlgProgressSpeed = new TextView(this);
        dlgProgressSpeed.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11.5f);
        dlgProgressSpeed.setTypeface(Typeface.DEFAULT_BOLD);
        dlgProgressSpeed.setTextColor(pal.titleText);
        dSubRow.addView(dlgProgressSpeed);
        dlgProgressBox.addView(dSubRow, dSubLp);
        body.addView(dlgProgressBox, dpbLp);

        dlgErrorView = new TextView(this);
        dlgErrorView.setTextSize(TypedValue.COMPLEX_UNIT_SP, 12);
        dlgErrorView.setTextColor(Color.parseColor("#DC2626"));
        dlgErrorView.setPadding(dp(12), dp(9), dp(12), dp(9));
        dlgErrorView.setBackground(roundedBox(Color.parseColor("#FEF2F2"), 10, 0, 0));
        dlgErrorView.setVisibility(View.GONE);
        LinearLayout.LayoutParams dErrLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        dErrLp.topMargin = dp(12);
        body.addView(dlgErrorView, dErrLp);

        dlgPrimaryBtn = new Button(this);
        dlgPrimaryBtn.setText(tr("btn_install_now"));
        dlgPrimaryBtn.setAllCaps(false);
        dlgPrimaryBtn.setTextColor(pal.ctaText);
        dlgPrimaryBtn.setTextSize(TypedValue.COMPLEX_UNIT_SP, 15f);
        dlgPrimaryBtn.setTypeface(Typeface.DEFAULT_BOLD);
        dlgPrimaryBtn.setBackground(roundedBox(pal.ctaBg, pal.btnCornerDp, 0, 0));
        LinearLayout.LayoutParams dBtnLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, dp(48));
        dBtnLp.topMargin = dp(18);
        dlgPrimaryBtn.setOnClickListener(v -> {
            if (busy) return;
            if (downloadedApkFile != null && downloadedApkFile.exists()) {
                launchApkInstaller(downloadedApkFile);
            } else {
                startDownloadAndInstall(info);
            }
        });
        body.addView(dlgPrimaryBtn, dBtnLp);

        dlgLaterBtn = new Button(this);
        dlgLaterBtn.setText(tr("btn_later"));
        dlgLaterBtn.setAllCaps(false);
        dlgLaterBtn.setTextColor(pal.mutedText);
        dlgLaterBtn.setTextSize(TypedValue.COMPLEX_UNIT_SP, 13);
        dlgLaterBtn.setBackground(roundedBox(Color.TRANSPARENT, 10, 0, 0));
        dlgLaterBtn.setVisibility(mandatory ? View.GONE : View.VISIBLE);
        dlgLaterBtn.setOnClickListener(v -> dismissUpdateDialogSafe());
        LinearLayout.LayoutParams dLaterLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, dp(38));
        dLaterLp.topMargin = dp(6);
        body.addView(dlgLaterBtn, dLaterLp);

        dlgForceHintView = new TextView(this);
        dlgForceHintView.setText(tr("force_hint"));
        dlgForceHintView.setTextSize(TypedValue.COMPLEX_UNIT_SP, 11.5f);
        dlgForceHintView.setTextColor(pal.subtleText);
        dlgForceHintView.setGravity(Gravity.CENTER_HORIZONTAL);
        dlgForceHintView.setVisibility(mandatory ? View.VISIBLE : View.GONE);
        LinearLayout.LayoutParams fhLp = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        fhLp.topMargin = dp(10);
        body.addView(dlgForceHintView, fhLp);

        card.addView(body);
        dlg.setContentView(card);
        Window win = dlg.getWindow();
        if (win != null) {
            win.setBackgroundDrawable(new ColorDrawable(Color.TRANSPARENT));
            DisplayMetrics dm = getResources().getDisplayMetrics();
            int width = Math.min((int) (dm.widthPixels * 0.88), dp(380));
            win.setLayout(width, ViewGroup.LayoutParams.WRAP_CONTENT);
            win.addFlags(WindowManager.LayoutParams.FLAG_DIM_BEHIND);
            win.setDimAmount(0.60f);
        }
        updateDialog = dlg;
        dlg.show();
    }

    private void dismissUpdateDialogSafe() {
        if (updateDialog != null) {
            try {
                if (updateDialog.isShowing()) updateDialog.dismiss();
            } catch (Exception ignored) {
            }
            updateDialog = null;
        }
        dlgCardView = null;
    }

    private void refreshAllLocalizedViews() {
        applyCardLayoutDirection(mainCardView);
        applyCardLayoutDirection(dlgCardView);
        int langVis = cfgAllowLangSwitch ? View.VISIBLE : View.GONE;
        if (mainLangView != null) {
            mainLangView.setText(langLabelFor(currentLang) + " ▾");
            mainLangView.setVisibility(langVis);
        }
        if (mainSubtitleView != null) mainSubtitleView.setText(cfgDialogDesc);
        if (mainForceBadge != null) mainForceBadge.setText(tr("forced_badge"));
        if (mainChangelogHead != null) mainChangelogHead.setText(tr("changelog_head"));
        if (mainSecondaryBtn != null) mainSecondaryBtn.setText(tr("btn_launch"));

        if (updateDialog != null && updateDialog.isShowing()) {
            if (dlgLangView != null) {
                dlgLangView.setText(langLabelFor(currentLang) + " ▾");
                dlgLangView.setVisibility(langVis);
            }
            if (dlgEyebrowView != null) dlgEyebrowView.setText(buildDialogEyebrowText(latestInfo, lastDialogMandatory));
            if (dlgTitleView != null) dlgTitleView.setText(cfgDialogTitle);
            if (dlgMetaLineView != null) dlgMetaLineView.setText(buildDialogMetaLine(latestInfo));
            if (dlgChangelogHead != null) dlgChangelogHead.setText(tr("changelog_head"));
            if (dlgChangelogView != null) dlgChangelogView.setText(resolveDialogChangelog(latestInfo));
            if (dlgLaterBtn != null) dlgLaterBtn.setText(tr("btn_later"));
            if (dlgForceHintView != null) dlgForceHintView.setText(tr("force_hint"));
        }

        if (!busy && latestInfo != null) {
            applyIdleInfoUI(latestInfo);
        } else if (!busy) {
            mainStatusView.setText(tr("checking"));
            mainPrimaryBtn.setText(tr("btn_check"));
        }
    }

    private void applyIdleInfoUI(UpdateInfo info) {
        int installedCode = getInstalledTargetVersionCode();
        boolean needInstall = installedCode == 0 || info.hasUpdate;
        boolean mandatory = needInstall && (cfgForceUpdate || info.isForced || installedCode == 0);

        mainMetricsRow.setVisibility(View.VISIBLE);
        mainVersionBadge.setText("v" + info.version);
        if (info.fileSize > 0) {
            mainSizeBadge.setText(formatSize(info.fileSize));
            mainSizeBadge.setVisibility(View.VISIBLE);
        } else {
            mainSizeBadge.setVisibility(View.GONE);
        }
        mainForceBadge.setText(tr("forced_badge"));
        mainForceBadge.setVisibility(mandatory ? View.VISIBLE : View.GONE);

        String localizedCl = resolveDialogChangelog(info);
        if (localizedCl != null && !localizedCl.trim().isEmpty()) {
            mainChangelogView.setText(localizedCl.trim());
            mainChangelogBox.setVisibility(View.VISIBLE);
        }

        if (downloadedApkFile != null && downloadedApkFile.exists()) {
            DialogPalette pal = getDialogPalette();
            mainStatusView.setText(tr("download_done"));
            mainStatusView.setTextColor(Color.parseColor("#059669"));
            mainPrimaryBtn.setText(tr("btn_install_downloaded"));
            mainPrimaryBtn.setBackground(roundedBox(Color.parseColor("#059669"), 12, 0, 0));
            if (dlgPrimaryBtn != null) {
                dlgPrimaryBtn.setText(tr("btn_install_downloaded"));
                dlgPrimaryBtn.setTextColor(pal.readyText);
                dlgPrimaryBtn.setBackground(roundedBox(pal.readyBg, pal.btnCornerDp, 0, 0));
            }
            return;
        }

        if (!needInstall) {
            mainStatusView.setText(tr("up_to_date") + " v" + info.version);
            mainStatusView.setTextColor(Color.parseColor("#059669"));
            mainPrimaryBtn.setText(tr("btn_reinstall") + " v" + info.version);
        } else {
            mainStatusView.setText(tr("ready") + " · v" + info.version);
            mainStatusView.setTextColor(Color.parseColor("#18181B"));
            mainPrimaryBtn.setText(tr("btn_install_now"));
            if (dlgPrimaryBtn != null) {
                dlgPrimaryBtn.setText(tr("btn_install_now"));
            }
        }
        mainPrimaryBtn.setBackground(roundedBox(Color.parseColor("#18181B"), 12, 0, 0));
    }

    private void onPrimaryAction() {
        if (busy) return;
        if (downloadedApkFile != null && downloadedApkFile.exists()) {
            launchApkInstaller(downloadedApkFile);
        } else if (latestInfo != null && latestInfo.downloadUrl != null && !latestInfo.downloadUrl.isEmpty()) {
            startDownloadAndInstall(latestInfo);
        } else {
            checkForUpdate();
        }
    }

    private int getInstalledTargetVersionCode() {
        if (cfgTargetPackage.isEmpty()) return 0;
        try {
            PackageInfo pi = getPackageManager().getPackageInfo(cfgTargetPackage, 0);
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
                return (int) pi.getLongVersionCode();
            }
            return pi.versionCode;
        } catch (Exception e) {
            return 0;
        }
    }

    private void refreshInstalledLaunchButton() {
        if (cfgTargetPackage.isEmpty()) {
            mainSecondaryBtn.setVisibility(View.GONE);
            return;
        }
        Intent launch = getPackageManager().getLaunchIntentForPackage(cfgTargetPackage);
        mainSecondaryBtn.setVisibility(launch != null ? View.VISIBLE : View.GONE);
    }

    private void launchTargetApp() {
        if (cfgTargetPackage.isEmpty()) return;
        Intent launch = getPackageManager().getLaunchIntentForPackage(cfgTargetPackage);
        if (launch != null) {
            reportTelemetry("InstallerLaunchOfficial", "", null);
            launch.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
            startActivity(launch);
        }
    }

    private String detectArch() {
        String[] abis = Build.SUPPORTED_ABIS;
        if (abis != null && abis.length > 0 && abis[0] != null) {
            if (abis[0].contains("arm64")) return "arm64";
            if (abis[0].contains("x86_64")) return "x64";
            if (abis[0].contains("x86")) return "x86";
        }
        return "universal";
    }

    private String buildCheckUrl() throws Exception {
        String base = cfgUpdateUrl;
        String sep = base.contains("?") ? "&" : "?";
        StringBuilder sb = new StringBuilder(base);
        if (!base.contains("platform=")) {
            sb.append(sep).append("platform=android");
            sep = "&";
        }
        if (!base.contains("arch=")) {
            sb.append(sep).append("arch=").append(URLEncoder.encode(detectArch(), "UTF-8"));
            sep = "&";
        }
        int installedCode = getInstalledTargetVersionCode();
        if (installedCode > 0 && !base.contains("current_code=")) {
            sb.append(sep).append("current_code=").append(installedCode);
            sep = "&";
        }
        if (!cfgAccessCode.isEmpty() && !base.contains("code=")) {
            sb.append(sep).append("code=").append(URLEncoder.encode(cfgAccessCode, "UTF-8"));
        }
        return sb.toString();
    }

    private void checkForUpdate() {
        if (cfgUpdateUrl.isEmpty()) {
            mainProgressBar.setVisibility(View.GONE);
            mainStatusView.setText(tr("no_url"));
            return;
        }
        busy = true;
        mainPrimaryBtn.setEnabled(false);
        mainErrorView.setVisibility(View.GONE);
        mainProgressBox.setVisibility(View.VISIBLE);
        mainProgressBar.setVisibility(View.VISIBLE);
        mainProgressBar.setIndeterminate(true);
        mainPercentView.setText("");
        mainBytesView.setText("");
        mainSpeedView.setText("");
        mainStatusView.setText(tr("fetching"));

        new Thread(() -> {
            HttpURLConnection conn = null;
            try {
                URL url = new URL(buildCheckUrl());
                conn = (HttpURLConnection) url.openConnection();
                conn.setRequestMethod("GET");
                conn.setRequestProperty("User-Agent", buildAndroidUserAgent());
                conn.setConnectTimeout(15000);
                conn.setReadTimeout(15000);
                conn.setInstanceFollowRedirects(true);
                int code = conn.getResponseCode();
                InputStream is = (code >= 200 && code < 300) ? conn.getInputStream() : conn.getErrorStream();
                StringBuilder body = new StringBuilder();
                if (is != null) {
                    try (BufferedReader br = new BufferedReader(new InputStreamReader(is, StandardCharsets.UTF_8))) {
                        String line;
                        while ((line = br.readLine()) != null) body.append(line);
                    }
                }
                if (code == 403 || code == 451) {
                    throw new Exception(tr("region_blocked"));
                }
                if (code != 200) {
                    throw new Exception("HTTP " + code);
                }
                JSONObject root = new JSONObject(body.toString());
                if (root.optInt("code", -1) != 0) {
                    throw new Exception(root.optString("message", tr("check_failed")));
                }
                JSONObject d = root.getJSONObject("data");
                JSONObject remotePolicy = d.optJSONObject("installer_policy");

                UpdateInfo info = new UpdateInfo();
                info.hasUpdate = d.optBoolean("has_update", true);
                info.isForced = d.optBoolean("is_forced", false);
                info.version = d.optString("version", "");
                info.versionCode = d.optInt("version_code", 0);
                info.fileSize = d.optLong("file_size", 0);
                info.changelog = d.has("default_changelog") ? d.optString("default_changelog", "") : d.optString("changelog", "");
                info.changelogI18n = d.optJSONObject("changelog_i18n");
                info.downloadUrl = d.optString("download_url", "");
                info.sha256 = d.optString("sha256", "");

                ui.post(() -> {
                    if (remotePolicy != null) {
                        applyRemotePolicy(remotePolicy);
                        refreshAllLocalizedViews();
                        maybeRequestOptionalPermissionsAndCollect();
                    }
                    busy = false;
                    latestInfo = info;
                    mainProgressBar.setIndeterminate(false);
                    mainProgressBar.setVisibility(View.GONE);
                    mainPrimaryBtn.setEnabled(true);
                    refreshInstalledLaunchButton();

                    try {
                        JSONObject m = new JSONObject();
                        m.put("version", info.version);
                        m.put("version_code", info.versionCode);
                        m.put("has_update", info.hasUpdate);
                        m.put("is_forced", info.isForced || cfgForceUpdate);
                        reportTelemetry("InstallerUpdateFound", "", m);
                    } catch (Exception ignored) {
                    }

                    applyIdleInfoUI(info);

                    int installedCode = getInstalledTargetVersionCode();
                    boolean needInstall = installedCode == 0 || info.hasUpdate;
                    boolean mandatory = cfgForceUpdate || info.isForced || installedCode == 0;
                    if (needInstall && cfgAutoPopup && !dialogShownOnce) {
                        dialogShownOnce = true;
                        showRichUpdateDialog(info, mandatory);
                    }
                });
            } catch (Exception e) {
                String msg = e.getMessage() != null ? e.getMessage() : "network error";
                try {
                    JSONObject m = new JSONObject();
                    m.put("stage", "check_update");
                    m.put("error", msg);
                    reportTelemetry("InstallerError", "", m);
                } catch (Exception ignored) {
                }
                ui.post(() -> {
                    busy = false;
                    mainProgressBar.setVisibility(View.GONE);
                    mainPrimaryBtn.setEnabled(true);
                    mainPrimaryBtn.setText(tr("btn_retry_check"));
                    mainStatusView.setText(tr("check_failed"));
                    mainErrorView.setText(msg);
                    mainErrorView.setVisibility(View.VISIBLE);
                });
            } finally {
                if (conn != null) conn.disconnect();
            }
        }).start();
    }

    private boolean canInstallPackages() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            return getPackageManager().canRequestPackageInstalls();
        }
        return true;
    }

    private void requestUnknownSourcesPermission() {
        pendingInstallAfterPermission = true;
        new AlertDialog.Builder(this)
                .setTitle(tr("perm_title"))
                .setMessage(tr("perm_msg"))
                .setCancelable(false)
                .setPositiveButton(tr("perm_go"), (d, w) -> {
                    Intent intent = new Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,
                            Uri.parse("package:" + getPackageName()));
                    startActivity(intent);
                })
                .setNegativeButton(tr("cancel"), (d, w) -> pendingInstallAfterPermission = false)
                .show();
    }

    private void updateProgressViews(int pct, long downloaded, long total, long bytesPerSec, String statusText) {
        mainProgressBox.setVisibility(View.VISIBLE);
        mainProgressBar.setVisibility(View.VISIBLE);
        mainProgressBar.setIndeterminate(false);
        mainProgressBar.setProgress(pct);
        mainStatusView.setText(statusText);
        mainStatusView.setTextColor(Color.parseColor("#1E293B"));
        mainPercentView.setText(pct + "%");
        String bytesLabel = total > 0
                ? (formatSize(downloaded) + " / " + formatSize(total))
                : formatSize(downloaded);
        String speedLabel = bytesPerSec > 0 ? (formatSize(bytesPerSec) + "/s") : "";
        mainBytesView.setText(bytesLabel);
        mainSpeedView.setText(speedLabel);
        mainPrimaryBtn.setText(tr("downloading") + " " + pct + "%");

        if (updateDialog != null && updateDialog.isShowing()) {
            dlgProgressBox.setVisibility(View.VISIBLE);
            dlgProgressBar.setIndeterminate(false);
            dlgProgressBar.setProgress(pct);
            dlgProgressStatus.setText(statusText);
            dlgProgressPct.setText(pct + "%");
            dlgProgressBytes.setText(bytesLabel);
            dlgProgressSpeed.setText(speedLabel);
            dlgPrimaryBtn.setText(pct + "%");
        }
    }

    private void startDownloadAndInstall(UpdateInfo info) {
        if (busy) return;
        if (!canInstallPackages()) {
            requestUnknownSourcesPermission();
            return;
        }
        busy = true;
        mainErrorView.setVisibility(View.GONE);
        mainPrimaryBtn.setEnabled(false);
        DialogPalette dlPal = getDialogPalette();
        mainPrimaryBtn.setBackground(roundedBox(Color.parseColor("#A1A1AA"), 12, 0, 0));
        if (updateDialog != null && updateDialog.isShowing()) {
            dlgErrorView.setVisibility(View.GONE);
            dlgPrimaryBtn.setEnabled(false);
            dlgPrimaryBtn.setTextColor(dlPal.ctaDisabledText);
            dlgPrimaryBtn.setBackground(roundedBox(dlPal.ctaDisabledBg, dlPal.btnCornerDp, 0, 0));
            dlgLaterBtn.setVisibility(View.GONE);
        }
        updateProgressViews(0, 0, info.fileSize, 0, tr("downloading"));

        final long startMs = System.currentTimeMillis();
        try {
            JSONObject m = new JSONObject();
            m.put("version", info.version);
            m.put("version_code", info.versionCode);
            reportTelemetry("InstallerDownloadStart", "", m);
        } catch (Exception ignored) {
        }

        new Thread(() -> {
            HttpURLConnection conn = null;
            File tmpFile = null;
            try {
                File dir = new File(getCacheDir(), "updates");
                if (!dir.exists() && !dir.mkdirs()) {
                    throw new Exception("cache dir failed");
                }
                tmpFile = new File(dir, StubFileProvider.APK_FILE_NAME + ".tmp");
                File finalFile = new File(dir, StubFileProvider.APK_FILE_NAME);

                URL url = new URL(info.downloadUrl);
                conn = (HttpURLConnection) url.openConnection();
                conn.setRequestProperty("User-Agent", buildAndroidUserAgent());
                conn.setRequestProperty("X-Installer-Mode", "1");
                conn.setConnectTimeout(20000);
                conn.setReadTimeout(30000);
                conn.setInstanceFollowRedirects(true);
                int code = conn.getResponseCode();
                if (code < 200 || code >= 300) {
                    throw new Exception("HTTP " + code);
                }

                long total = conn.getContentLengthLong();
                if (total <= 0) total = info.fileSize;

                MessageDigest md = MessageDigest.getInstance("SHA-256");
                long downloaded = 0;
                long lastUiMs = 0;
                long lastBytes = 0;
                long lastSpeedCheckMs = startMs;
                long currentSpeed = 0;
                int lastPct = -1;

                try (InputStream in = conn.getInputStream();
                     FileOutputStream out = new FileOutputStream(tmpFile)) {
                    byte[] buf = new byte[16384];
                    int n;
                    while ((n = in.read(buf)) != -1) {
                        out.write(buf, 0, n);
                        if (cfgVerifySha256) {
                            md.update(buf, 0, n);
                        }
                        downloaded += n;
                        long nowMs = System.currentTimeMillis();
                        long dt = nowMs - lastSpeedCheckMs;
                        if (dt >= 500) {
                            currentSpeed = ((downloaded - lastBytes) * 1000L) / Math.max(1L, dt);
                            lastBytes = downloaded;
                            lastSpeedCheckMs = nowMs;
                        }
                        int pct = (total > 0) ? (int) Math.min(100, (downloaded * 100) / total) : 0;
                        if (pct != lastPct || nowMs - lastUiMs >= 250) {
                            lastPct = pct;
                            lastUiMs = nowMs;
                            final int fPct = pct;
                            final long fDown = downloaded;
                            final long fTotal = total;
                            final long fSpeed = currentSpeed;
                            ui.post(() -> updateProgressViews(fPct, fDown, fTotal, fSpeed, tr("downloading")));
                        }
                    }
                }

                if (cfgVerifySha256 && info.sha256 != null && !info.sha256.trim().isEmpty()) {
                    final long fDown = downloaded;
                    final long fTotal = total;
                    ui.post(() -> updateProgressViews(100, fDown, fTotal, 0, tr("verifying")));
                    String actual = toHex(md.digest());
                    if (!actual.equalsIgnoreCase(info.sha256.trim())) {
                        tmpFile.delete();
                        throw new Exception(tr("sha_mismatch"));
                    }
                }

                if (finalFile.exists()) finalFile.delete();
                if (!tmpFile.renameTo(finalFile)) {
                    throw new Exception("save apk failed");
                }
                downloadedApkFile = finalFile;

                try {
                    long durMs = Math.max(1L, System.currentTimeMillis() - startMs);
                    long speedKBps = (downloaded * 1000L) / Math.max(1024L, durMs * 1024L);
                    JSONObject m = new JSONObject();
                    m.put("version", info.version);
                    m.put("version_code", info.versionCode);
                    m.put("file_size", downloaded);
                    m.put("duration_ms", durMs);
                    m.put("download_duration_ms", durMs);
                    m.put("download_speed_kbps", speedKBps);
                    reportTelemetry("InstallerDownloadComplete", "", m);
                } catch (Exception ignored) {
                }

                final long fDown = downloaded;
                final long fTotal = total > 0 ? total : downloaded;
                ui.post(() -> {
                    DialogPalette donePal = getDialogPalette();
                    busy = false;
                    updateProgressViews(100, fDown, fTotal, 0, tr("download_done"));
                    mainPrimaryBtn.setEnabled(true);
                    mainPrimaryBtn.setText(tr("btn_install_downloaded"));
                    mainPrimaryBtn.setBackground(roundedBox(Color.parseColor("#059669"), 12, 0, 0));
                    if (updateDialog != null && updateDialog.isShowing()) {
                        dlgPrimaryBtn.setEnabled(true);
                        dlgPrimaryBtn.setText(tr("btn_install_downloaded"));
                        dlgPrimaryBtn.setTextColor(donePal.readyText);
                        dlgPrimaryBtn.setBackground(roundedBox(donePal.readyBg, donePal.btnCornerDp, 0, 0));
                    }
                    launchApkInstaller(finalFile);
                });
            } catch (Exception e) {
                if (tmpFile != null && tmpFile.exists()) tmpFile.delete();
                String msg = e.getMessage() != null ? e.getMessage() : "download error";
                try {
                    JSONObject m = new JSONObject();
                    m.put("stage", "download");
                    m.put("error", msg);
                    reportTelemetry("InstallerError", "", m);
                } catch (Exception ignored) {
                }
                ui.post(() -> {
                    DialogPalette errPal = getDialogPalette();
                    busy = false;
                    mainPrimaryBtn.setEnabled(true);
                    mainPrimaryBtn.setText(tr("btn_retry_download"));
                    mainPrimaryBtn.setBackground(roundedBox(Color.parseColor("#18181B"), 12, 0, 0));
                    mainStatusView.setText(tr("update_failed"));
                    mainErrorView.setText(msg);
                    mainErrorView.setVisibility(View.VISIBLE);
                    if (updateDialog != null && updateDialog.isShowing()) {
                        dlgPrimaryBtn.setEnabled(true);
                        dlgPrimaryBtn.setText(tr("btn_retry_download"));
                        dlgPrimaryBtn.setTextColor(errPal.ctaText);
                        dlgPrimaryBtn.setBackground(roundedBox(errPal.ctaBg, errPal.btnCornerDp, 0, 0));
                        dlgErrorView.setText(msg);
                        dlgErrorView.setVisibility(View.VISIBLE);
                        if (!lastDialogMandatory) {
                            dlgLaterBtn.setVisibility(View.VISIBLE);
                        }
                    }
                });
            } finally {
                if (conn != null) conn.disconnect();
            }
        }).start();
    }

    private void launchApkInstaller(File apkFile) {
        if (!canInstallPackages()) {
            requestUnknownSourcesPermission();
            return;
        }
        awaitingInstallResult = true;
        installPromptAtMs = System.currentTimeMillis();
        try {
            JSONObject m = new JSONObject();
            if (latestInfo != null) {
                m.put("version", latestInfo.version);
                m.put("version_code", latestInfo.versionCode);
            }
            reportTelemetry("InstallerInstallPrompt", "", m);
        } catch (Exception ignored) {
        }
        Uri contentUri = Uri.parse("content://" + getPackageName() + ".fileprovider/apk/" + StubFileProvider.APK_FILE_NAME);
        Intent intent = new Intent(Intent.ACTION_VIEW);
        intent.setDataAndType(contentUri, StubFileProvider.APK_MIME);
        intent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_GRANT_READ_URI_PERMISSION);
        startActivity(intent);
    }

    private String formatSize(long bytes) {
        if (bytes < 1024) return bytes + " B";
        if (bytes < 1024 * 1024) return String.format(Locale.US, "%.1f KB", bytes / 1024.0);
        return String.format(Locale.US, "%.2f MB", bytes / (1024.0 * 1024.0));
    }

    private String toHex(byte[] bytes) {
        StringBuilder sb = new StringBuilder(bytes.length * 2);
        for (byte b : bytes) {
            sb.append(String.format(Locale.US, "%02x", b & 0xff));
        }
        return sb.toString();
    }
}
