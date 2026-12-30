package controller

import (
	"sort"
	"strconv"
	"strings"
)

type landingLocaleOption struct {
	Code  string
	Label string
}

var supportedLandingLocales = []landingLocaleOption{
	{Code: "en", Label: "English"},
	{Code: "zh-TW", Label: "繁體中文"},
	{Code: "ja", Label: "日本語"},
	{Code: "ko", Label: "한국어"},
	{Code: "es", Label: "Español"},
	{Code: "pt", Label: "Português"},
	{Code: "fr", Label: "Français"},
	{Code: "de", Label: "Deutsch"},
	{Code: "it", Label: "Italiano"},
	{Code: "ru", Label: "Русский"},
	{Code: "uk", Label: "Українська"},
	{Code: "pl", Label: "Polski"},
	{Code: "nl", Label: "Nederlands"},
	{Code: "tr", Label: "Türkçe"},
	{Code: "ar", Label: "العربية"},
	{Code: "th", Label: "ไทย"},
	{Code: "vi", Label: "Tiếng Việt"},
	{Code: "id", Label: "Bahasa Indonesia"},
	{Code: "ms", Label: "Bahasa Melayu"},
	{Code: "tl", Label: "Filipino"},
	{Code: "hi", Label: "हिन्दी"},
	{Code: "bn", Label: "বাংলা"},
	{Code: "fa", Label: "فارسی"},
	{Code: "my", Label: "မြန်မာ"},
	{Code: "km", Label: "ភាសាខ្មែរ"},
	{Code: "lo", Label: "ລາວ"},
	{Code: "ur", Label: "اردو"},
	{Code: "ta", Label: "தமிழ்"},
	{Code: "sv", Label: "Svenska"},
	{Code: "no", Label: "Norsk"},
	{Code: "da", Label: "Dansk"},
	{Code: "fi", Label: "Suomi"},
	{Code: "cs", Label: "Čeština"},
	{Code: "ro", Label: "Română"},
	{Code: "hu", Label: "Magyar"},
	{Code: "el", Label: "Ελληνικά"},
	{Code: "he", Label: "עברית"},
	{Code: "kk", Label: "Қазақша"},
	{Code: "sw", Label: "Kiswahili"},
}

type landingStrings struct {
	HTMLLang          string
	IsRTL             bool
	TitleSuffix       string
	InAppTip          string
	LockTitle         string
	LockPrompt        string
	WrongCode         string
	CodePlaceholder   string
	UnlockBtn         string
	EmptyAssets       string
	DownloadBtnFmt    string // args: platform, version
	InstallIOSBtnFmt  string // args: version
	RecommendedPill   string
	ForcedMiniPill    string
	CopyBtn           string
	CopiedBtn         string
	VersionLabel      string
	SizeLabel         string
	PlatformLabel     string
	ChangelogHeading  string
	AllVersionsFmt    string // args: count
	InstallGuideTitle string
	TotalDownloadsFmt string // args: count
	UpdatedAtFmt      string // args: YYYY-MM-DD
	ErrNotFound       string
	ErrPaused         string
	ErrExpired        string
	ErrInvalidChannel string
	ErrUnavailable    string
}

func normalizeLandingLangTag(raw string) string {
	s := strings.ToLower(strings.TrimSpace(strings.ReplaceAll(raw, "_", "-")))
	if s == "" {
		return ""
	}
	switch {
	case s == "zh-tw" || s == "zh-hk" || s == "zh-mo" || strings.HasPrefix(s, "zh-hant"):
		return "zh-TW"
	case s == "en" || strings.HasPrefix(s, "en-"):
		return "en"
	case s == "ja" || strings.HasPrefix(s, "ja-"):
		return "ja"
	case s == "ko" || strings.HasPrefix(s, "ko-"):
		return "ko"
	case s == "es" || strings.HasPrefix(s, "es-"):
		return "es"
	case s == "pt" || strings.HasPrefix(s, "pt-"):
		return "pt"
	case s == "fr" || strings.HasPrefix(s, "fr-"):
		return "fr"
	case s == "de" || strings.HasPrefix(s, "de-"):
		return "de"
	case s == "it" || strings.HasPrefix(s, "it-"):
		return "it"
	case s == "ru" || strings.HasPrefix(s, "ru-"):
		return "ru"
	case s == "uk" || strings.HasPrefix(s, "uk-"):
		return "uk"
	case s == "pl" || strings.HasPrefix(s, "pl-"):
		return "pl"
	case s == "nl" || strings.HasPrefix(s, "nl-"):
		return "nl"
	case s == "tr" || strings.HasPrefix(s, "tr-"):
		return "tr"
	case s == "ar" || strings.HasPrefix(s, "ar-"):
		return "ar"
	case s == "th" || strings.HasPrefix(s, "th-"):
		return "th"
	case s == "vi" || strings.HasPrefix(s, "vi-"):
		return "vi"
	case s == "id" || s == "in" || strings.HasPrefix(s, "id-") || strings.HasPrefix(s, "in-"):
		return "id"
	case s == "ms" || strings.HasPrefix(s, "ms-"):
		return "ms"
	case s == "tl" || s == "fil" || strings.HasPrefix(s, "tl-") || strings.HasPrefix(s, "fil-"):
		return "tl"
	case s == "hi" || strings.HasPrefix(s, "hi-"):
		return "hi"
	case s == "bn" || strings.HasPrefix(s, "bn-"):
		return "bn"
	case s == "fa" || strings.HasPrefix(s, "fa-"):
		return "fa"
	case s == "my" || strings.HasPrefix(s, "my-"):
		return "my"
	case s == "km" || strings.HasPrefix(s, "km-"):
		return "km"
	case s == "lo" || strings.HasPrefix(s, "lo-"):
		return "lo"
	case s == "ur" || strings.HasPrefix(s, "ur-"):
		return "ur"
	case s == "ta" || strings.HasPrefix(s, "ta-"):
		return "ta"
	case s == "sv" || strings.HasPrefix(s, "sv-"):
		return "sv"
	case s == "no" || s == "nb" || s == "nn" || strings.HasPrefix(s, "no-") || strings.HasPrefix(s, "nb-") || strings.HasPrefix(s, "nn-"):
		return "no"
	case s == "da" || strings.HasPrefix(s, "da-"):
		return "da"
	case s == "fi" || strings.HasPrefix(s, "fi-"):
		return "fi"
	case s == "cs" || strings.HasPrefix(s, "cs-"):
		return "cs"
	case s == "ro" || strings.HasPrefix(s, "ro-"):
		return "ro"
	case s == "hu" || strings.HasPrefix(s, "hu-"):
		return "hu"
	case s == "el" || strings.HasPrefix(s, "el-"):
		return "el"
	case s == "he" || s == "iw" || strings.HasPrefix(s, "he-") || strings.HasPrefix(s, "iw-"):
		return "he"
	case s == "kk" || strings.HasPrefix(s, "kk-"):
		return "kk"
	case s == "sw" || strings.HasPrefix(s, "sw-"):
		return "sw"
	default:
		return ""
	}
}

// resolveLandingLang 按 ?lang= > Accept-Language (含 q 权重) > 默认 en 解析下载落地页语言。
func resolveLandingLang(queryLang, acceptLanguage string) string {
	if matched := normalizeLandingLangTag(queryLang); matched != "" {
		return matched
	}
	type weightedTag struct {
		lang string
		q    float64
		idx  int
	}
	parts := strings.Split(acceptLanguage, ",")
	candidates := make([]weightedTag, 0, len(parts))
	for i, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		segs := strings.Split(part, ";")
		tag := strings.TrimSpace(segs[0])
		q := 1.0
		for _, param := range segs[1:] {
			param = strings.TrimSpace(param)
			if strings.HasPrefix(strings.ToLower(param), "q=") {
				if parsed, err := strconv.ParseFloat(strings.TrimSpace(param[2:]), 64); err == nil {
					q = parsed
				}
			}
		}
		if q <= 0 {
			continue
		}
		if matched := normalizeLandingLangTag(tag); matched != "" {
			candidates = append(candidates, weightedTag{lang: matched, q: q, idx: i})
		}
	}
	if len(candidates) > 0 {
		sort.SliceStable(candidates, func(i, j int) bool {
			if candidates[i].q != candidates[j].q {
				return candidates[i].q > candidates[j].q
			}
			return candidates[i].idx < candidates[j].idx
		})
		return candidates[0].lang
	}
	return "en"
}

func getLandingStrings(lang string) landingStrings {
	switch lang {
	case "zh-TW":
		return landingStrings{
			HTMLLang:          "zh-Hant",
			TitleSuffix:       "應用程式下載",
			InAppTip:          "↗ 目前為應用程式內建瀏覽器，請點擊右上角選擇「在預設瀏覽器中開啟」以下載安裝",
			LockTitle:         "🔒 受保護的分發套件",
			LockPrompt:        "請輸入提取碼驗證後檢視並下載安裝包",
			WrongCode:         "提取碼不正確，請重新輸入",
			CodePlaceholder:   "請輸入提取碼",
			UnlockBtn:         "驗證解鎖",
			EmptyAssets:       "尚未發布可用安裝包，請稍後再試",
			DownloadBtnFmt:    "下載 %s 版本 (v%s)",
			InstallIOSBtnFmt:  "一鍵安裝 iOS (v%s)",
			RecommendedPill:   "推薦升級",
			ForcedMiniPill:    "必更",
			CopyBtn:           "複製",
			CopiedBtn:         "已複製",
			VersionLabel:      "最新版本",
			SizeLabel:         "檔案大小",
			PlatformLabel:     "適用平台",
			ChangelogHeading:  "本次更新",
			AllVersionsFmt:    "全部平台與可用版本 (%d)",
			InstallGuideTitle: "安裝說明",
			TotalDownloadsFmt: "累計下載 %s 次",
			UpdatedAtFmt:      "更新於 %s",
			ErrNotFound:       "應用程式分發頁不存在",
			ErrPaused:         "該應用程式分發已暫停",
			ErrExpired:        "該應用程式分發連結已過期",
			ErrInvalidChannel: "無效的發布通道參數（僅支援 stable / beta / canary）",
			ErrUnavailable:    "服務暫時無法使用",
		}
	case "ja":
		return landingStrings{
			HTMLLang:          "ja",
			TitleSuffix:       "アプリダウンロード",
			InAppTip:          "↗ アプリ内ブラウザで開いています。右上のメニューから「デフォルトブラウザで開く」を選択してダウンロードしてください",
			LockTitle:         "🔒 保護されたパッケージ",
			LockPrompt:        "アクセスコードを入力してダウンロードを続行してください",
			WrongCode:         "アクセスコードが正しくありません",
			CodePlaceholder:   "アクセスコードを入力",
			UnlockBtn:         "ロック解除",
			EmptyAssets:       "利用可能なパッケージはまだありません",
			DownloadBtnFmt:    "%s 版をダウンロード (v%s)",
			InstallIOSBtnFmt:  "iOS 版をインストール (v%s)",
			RecommendedPill:   "更新推奨",
			ForcedMiniPill:    "必須",
			CopyBtn:           "コピー",
			CopiedBtn:         "コピー済み",
			VersionLabel:      "最新バージョン",
			SizeLabel:         "サイズ",
			PlatformLabel:     "プラットフォーム",
			ChangelogHeading:  "リリースノート",
			AllVersionsFmt:    "すべてのプラットフォームとバージョン (%d)",
			InstallGuideTitle: "インストールガイド",
			TotalDownloadsFmt: "ダウンロード数: %s",
			UpdatedAtFmt:      "更新日: %s",
			ErrNotFound:       "配布ページが見つかりません",
			ErrPaused:         "このアプリの配布は一時停止されています",
			ErrExpired:        "この配布リンクは有効期限切れです",
			ErrInvalidChannel: "無効なチャンネルです（stable / beta / canary のみ対応）",
			ErrUnavailable:    "サービスを一時的に利用できません",
		}
	case "ko":
		return landingStrings{
			HTMLLang:          "ko",
			TitleSuffix:       "앱 다운로드",
			InAppTip:          "↗ 인앱 브라우저입니다. 오른쪽 상단 메뉴에서 '기본 브라우저로 열기'를 선택해 다운로드하세요",
			LockTitle:         "🔒 보호된 배포 패키지",
			LockPrompt:        "액세스 코드를 입력하여 다운로드 페이지를 잠금 해제하세요",
			WrongCode:         "액세스 코드가 올바르지 않습니다",
			CodePlaceholder:   "액세스 코드 입력",
			UnlockBtn:         "잠금 해제",
			EmptyAssets:       "아직 사용 가능한 설치 패키지가 없습니다",
			DownloadBtnFmt:    "%s 버전 다운로드 (v%s)",
			InstallIOSBtnFmt:  "iOS 바로 설치 (v%s)",
			RecommendedPill:   "업데이트 권장",
			ForcedMiniPill:    "필수",
			CopyBtn:           "복사",
			CopiedBtn:         "복사됨",
			VersionLabel:      "최신 버전",
			SizeLabel:         "파일 크기",
			PlatformLabel:     "플랫폼",
			ChangelogHeading:  "릴리스 노트",
			AllVersionsFmt:    "모든 플랫폼 및 버전 (%d)",
			InstallGuideTitle: "설치 안내",
			TotalDownloadsFmt: "누적 다운로드 %s회",
			UpdatedAtFmt:      "업데이트: %s",
			ErrNotFound:       "배포 페이지를 찾을 수 없습니다",
			ErrPaused:         "이 앱 배포는 일시 중지되었습니다",
			ErrExpired:        "이 배포 링크가 만료되었습니다",
			ErrInvalidChannel: "잘못된 채널 매개변수입니다 (stable / beta / canary)",
			ErrUnavailable:    "서비스를 일시적으로 사용할 수 없습니다",
		}
	case "es":
		return landingStrings{
			HTMLLang:          "es",
			TitleSuffix:       "Descargar aplicación",
			InAppTip:          "↗ Navegador integrado detectado. Toca el menú superior derecho y elige «Abrir en el navegador» para descargar",
			LockTitle:         "🔒 Paquete protegido",
			LockPrompt:        "Introduce el código de acceso para ver y descargar el instalador",
			WrongCode:         "Código de acceso incorrecto. Inténtalo de nuevo",
			CodePlaceholder:   "Código de acceso",
			UnlockBtn:         "Desbloquear",
			EmptyAssets:       "Aún no hay paquetes disponibles",
			DownloadBtnFmt:    "Descargar para %s (v%s)",
			InstallIOSBtnFmt:  "Instalar en iOS (v%s)",
			RecommendedPill:   "Recomendado",
			ForcedMiniPill:    "Obligatorio",
			CopyBtn:           "Copiar",
			CopiedBtn:         "Copiado",
			VersionLabel:      "Versión",
			SizeLabel:         "Tamaño",
			PlatformLabel:     "Plataforma",
			ChangelogHeading:  "Notas de la versión",
			AllVersionsFmt:    "Todas las plataformas y versiones (%d)",
			InstallGuideTitle: "Guía de instalación",
			TotalDownloadsFmt: "%s descargas",
			UpdatedAtFmt:      "Actualizado %s",
			ErrNotFound:       "Página de descarga no encontrada",
			ErrPaused:         "La distribución de esta aplicación está pausada",
			ErrExpired:        "Este enlace de descarga ha caducado",
			ErrInvalidChannel: "Canal inválido (solo stable / beta / canary)",
			ErrUnavailable:    "Servicio temporalmente no disponible",
		}
	case "pt":
		return landingStrings{
			HTMLLang:          "pt",
			TitleSuffix:       "Baixar aplicativo",
			InAppTip:          "↗ Navegador interno detectado. Toque no menu superior direito e escolha «Abrir no navegador» para baixar",
			LockTitle:         "🔒 Pacote protegido",
			LockPrompt:        "Digite o código de acesso para desbloquear o download",
			WrongCode:         "Código de acesso incorreto, tente novamente",
			CodePlaceholder:   "Código de acesso",
			UnlockBtn:         "Desbloquear",
			EmptyAssets:       "Nenhum pacote disponível no momento",
			DownloadBtnFmt:    "Baixar para %s (v%s)",
			InstallIOSBtnFmt:  "Instalar no iOS (v%s)",
			RecommendedPill:   "Recomendado",
			ForcedMiniPill:    "Obrigatório",
			CopyBtn:           "Copiar",
			CopiedBtn:         "Copiado",
			VersionLabel:      "Versão",
			SizeLabel:         "Tamanho",
			PlatformLabel:     "Plataforma",
			ChangelogHeading:  "Notas da versão",
			AllVersionsFmt:    "Todas as plataformas e versões (%d)",
			InstallGuideTitle: "Guia de instalação",
			TotalDownloadsFmt: "%s downloads",
			UpdatedAtFmt:      "Atualizado em %s",
			ErrNotFound:       "Página de download não encontrada",
			ErrPaused:         "A distribuição deste aplicativo está pausada",
			ErrExpired:        "Este link de download expirou",
			ErrInvalidChannel: "Canal inválido (suporta apenas stable / beta / canary)",
			ErrUnavailable:    "Serviço temporariamente indisponível",
		}
	case "fr":
		return landingStrings{
			HTMLLang:          "fr",
			TitleSuffix:       "Télécharger l'application",
			InAppTip:          "↗ Navigateur intégré détecté. Ouvrez le menu en haut à droite et choisissez « Ouvrir dans le navigateur »",
			LockTitle:         "🔒 Version protégée",
			LockPrompt:        "Saisissez le code d'accès pour télécharger le programme d'installation",
			WrongCode:         "Code d'accès incorrect, veuillez réessayer",
			CodePlaceholder:   "Code d'accès",
			UnlockBtn:         "Déverrouiller",
			EmptyAssets:       "Aucun paquet disponible pour le moment",
			DownloadBtnFmt:    "Télécharger pour %s (v%s)",
			InstallIOSBtnFmt:  "Installer sur iOS (v%s)",
			RecommendedPill:   "Recommandé",
			ForcedMiniPill:    "Requis",
			CopyBtn:           "Copier",
			CopiedBtn:         "Copié",
			VersionLabel:      "Version",
			SizeLabel:         "Taille",
			PlatformLabel:     "Plateforme",
			ChangelogHeading:  "Nouveautés",
			AllVersionsFmt:    "Toutes les plateformes et versions (%d)",
			InstallGuideTitle: "Guide d'installation",
			TotalDownloadsFmt: "%s téléchargements",
			UpdatedAtFmt:      "Mis à jour le %s",
			ErrNotFound:       "Page de téléchargement introuvable",
			ErrPaused:         "La distribution de cette application est en pause",
			ErrExpired:        "Ce lien de téléchargement a expiré",
			ErrInvalidChannel: "Canal invalide (stable / beta / canary)",
			ErrUnavailable:    "Service temporairement indisponible",
		}
	case "de":
		return landingStrings{
			HTMLLang:          "de",
			TitleSuffix:       "App herunterladen",
			InAppTip:          "↗ In-App-Browser erkannt. Tippen Sie oben rechts auf das Menü und wählen Sie „Im Browser öffnen“",
			LockTitle:         "🔒 Geschütztes Paket",
			LockPrompt:        "Bitte geben Sie den Zugangscode zum Herunterladen ein",
			WrongCode:         "Zugangscode ist ungültig, bitte erneut versuchen",
			CodePlaceholder:   "Zugangscode",
			UnlockBtn:         "Entsperren",
			EmptyAssets:       "Derzeit sind keine Installationspakete verfügbar",
			DownloadBtnFmt:    "Für %s herunterladen (v%s)",
			InstallIOSBtnFmt:  "Auf iOS installieren (v%s)",
			RecommendedPill:   "Empfohlen",
			ForcedMiniPill:    "Erforderlich",
			CopyBtn:           "Kopieren",
			CopiedBtn:         "Kopiert",
			VersionLabel:      "Version",
			SizeLabel:         "Größe",
			PlatformLabel:     "Plattform",
			ChangelogHeading:  "Neuerungen",
			AllVersionsFmt:    "Alle Plattformen & Versionen (%d)",
			InstallGuideTitle: "Installationsanleitung",
			TotalDownloadsFmt: "%s Downloads",
			UpdatedAtFmt:      "Aktualisiert am %s",
			ErrNotFound:       "Download-Seite nicht gefunden",
			ErrPaused:         "Die Verteilung dieser App ist pausiert",
			ErrExpired:        "Dieser Download-Link ist abgelaufen",
			ErrInvalidChannel: "Ungültiger Kanal (stable / beta / canary)",
			ErrUnavailable:    "Dienst vorübergehend nicht verfügbar",
		}
	case "it":
		return landingStrings{
			HTMLLang:          "it",
			TitleSuffix:       "Scarica l'app",
			InAppTip:          "↗ Browser in-app rilevato. Tocca il menu in alto a destra e scegli «Apri nel browser» per scaricare",
			LockTitle:         "🔒 Pacchetto protetto",
			LockPrompt:        "Inserisci il codice di accesso per visualizzare e scaricare",
			WrongCode:         "Codice di accesso non valido, riprova",
			CodePlaceholder:   "Codice di accesso",
			UnlockBtn:         "Sblocca",
			EmptyAssets:       "Nessun pacchetto disponibile al momento",
			DownloadBtnFmt:    "Scarica per %s (v%s)",
			InstallIOSBtnFmt:  "Installa su iOS (v%s)",
			RecommendedPill:   "Consigliato",
			ForcedMiniPill:    "Obbligatorio",
			CopyBtn:           "Copia",
			CopiedBtn:         "Copiato",
			VersionLabel:      "Versione",
			SizeLabel:         "Dimensione",
			PlatformLabel:     "Piattaforma",
			ChangelogHeading:  "Novità",
			AllVersionsFmt:    "Tutte le piattaforme e versioni (%d)",
			InstallGuideTitle: "Guida all'installazione",
			TotalDownloadsFmt: "%s download",
			UpdatedAtFmt:      "Aggiornato il %s",
			ErrNotFound:       "Pagina di download non trovata",
			ErrPaused:         "La distribuzione di questa app è in pausa",
			ErrExpired:        "Questo link di download è scaduto",
			ErrInvalidChannel: "Canale non valido (stable / beta / canary)",
			ErrUnavailable:    "Servizio temporaneamente non disponibile",
		}
	case "ru":
		return landingStrings{
			HTMLLang:          "ru",
			TitleSuffix:       "Скачать приложение",
			InAppTip:          "↗ Открыто во встроенном браузере. Нажмите меню справа сверху и выберите «Открыть в браузере» для загрузки",
			LockTitle:         "🔒 Защищённый пакет",
			LockPrompt:        "Введите код доступа, чтобы открыть загрузку",
			WrongCode:         "Неверный код доступа, попробуйте ещё раз",
			CodePlaceholder:   "Код доступа",
			UnlockBtn:         "Открыть",
			EmptyAssets:       "Доступные пакеты пока не опубликованы",
			DownloadBtnFmt:    "Скачать для %s (v%s)",
			InstallIOSBtnFmt:  "Установить на iOS (v%s)",
			RecommendedPill:   "Рекомендуется",
			ForcedMiniPill:    "Важно",
			CopyBtn:           "Копировать",
			CopiedBtn:         "Скопировано",
			VersionLabel:      "Версия",
			SizeLabel:         "Размер",
			PlatformLabel:     "Платформа",
			ChangelogHeading:  "Что нового",
			AllVersionsFmt:    "Все платформы и версии (%d)",
			InstallGuideTitle: "Инструкция по установке",
			TotalDownloadsFmt: "Загрузок: %s",
			UpdatedAtFmt:      "Обновлено: %s",
			ErrNotFound:       "Страница загрузки не найдена",
			ErrPaused:         "Распространение этого приложения приостановлено",
			ErrExpired:        "Срок действия ссылки истёк",
			ErrInvalidChannel: "Недопустимый канал (поддерживаются stable / beta / canary)",
			ErrUnavailable:    "Сервис временно недоступен",
		}
	case "uk":
		return landingStrings{
			HTMLLang:          "uk",
			TitleSuffix:       "Завантажити застосунок",
			InAppTip:          "↗ Вбудований браузер. Натисніть меню вгорі праворуч і виберіть «Відкрити в браузері»",
			LockTitle:         "🔒 Захищений пакет",
			LockPrompt:        "Введіть код доступу для завантаження",
			WrongCode:         "Неправильний код доступу, спробуйте ще раз",
			CodePlaceholder:   "Код доступу",
			UnlockBtn:         "Розблокувати",
			EmptyAssets:       "Доступних пакетів поки немає",
			DownloadBtnFmt:    "Завантажити для %s (v%s)",
			InstallIOSBtnFmt:  "Встановити на iOS (v%s)",
			RecommendedPill:   "Рекомендовано",
			ForcedMiniPill:    "Обов'язково",
			CopyBtn:           "Копіювати",
			CopiedBtn:         "Скопійовано",
			VersionLabel:      "Версія",
			SizeLabel:         "Розмір",
			PlatformLabel:     "Платформа",
			ChangelogHeading:  "Що нового",
			AllVersionsFmt:    "Усі платформи та версії (%d)",
			InstallGuideTitle: "Інструкція зі встановлення",
			TotalDownloadsFmt: "Завантажень: %s",
			UpdatedAtFmt:      "Оновлено: %s",
			ErrNotFound:       "Сторінку завантаження не знайдено",
			ErrPaused:         "Поширення застосунку призупинено",
			ErrExpired:        "Термін дії посилання минув",
			ErrInvalidChannel: "Недійсний канал (stable / beta / canary)",
			ErrUnavailable:    "Сервіс тимчасово недоступний",
		}
	case "pl":
		return landingStrings{
			HTMLLang:          "pl",
			TitleSuffix:       "Pobierz aplikację",
			InAppTip:          "↗ Wykryto przeglądarkę w aplikacji. Kliknij menu w prawym górnym rogu i wybierz „Otwórz w przeglądarce”",
			LockTitle:         "🔒 Chroniony pakiet",
			LockPrompt:        "Wprowadź kod dostępu, aby pobrać instalator",
			WrongCode:         "Nieprawidłowy kod dostępu, spróbuj ponownie",
			CodePlaceholder:   "Kod dostępu",
			UnlockBtn:         "Odblokuj",
			EmptyAssets:       "Brak dostępnych pakietów do pobrania",
			DownloadBtnFmt:    "Pobierz dla %s (v%s)",
			InstallIOSBtnFmt:  "Zainstaluj na iOS (v%s)",
			RecommendedPill:   "Zalecane",
			ForcedMiniPill:    "Wymagane",
			CopyBtn:           "Kopiuj",
			CopiedBtn:         "Skopiowano",
			VersionLabel:      "Wersja",
			SizeLabel:         "Rozmiar",
			PlatformLabel:     "Platforma",
			ChangelogHeading:  "Co nowego",
			AllVersionsFmt:    "Wszystkie platformy i wersje (%d)",
			InstallGuideTitle: "Instrukcja instalacji",
			TotalDownloadsFmt: "%s pobrań",
			UpdatedAtFmt:      "Aktualizacja: %s",
			ErrNotFound:       "Nie znaleziono strony pobierania",
			ErrPaused:         "Dystrybucja aplikacji została wstrzymana",
			ErrExpired:        "Link do pobrania wygasł",
			ErrInvalidChannel: "Nieprawidłowy kanał (stable / beta / canary)",
			ErrUnavailable:    "Usługa chwilowo niedostępna",
		}
	case "nl":
		return landingStrings{
			HTMLLang:          "nl",
			TitleSuffix:       "App downloaden",
			InAppTip:          "↗ In-app browser gedetecteerd. Tik rechtsboven op het menu en kies 'Openen in browser'",
			LockTitle:         "🔒 Beveiligd pakket",
			LockPrompt:        "Voer de toegangscode in om het pakket te downloaden",
			WrongCode:         "Onjuiste toegangscode, probeer opnieuw",
			CodePlaceholder:   "Toegangscode",
			UnlockBtn:         "Ontgrendelen",
			EmptyAssets:       "Momenteel geen pakketten beschikbaar",
			DownloadBtnFmt:    "Downloaden voor %s (v%s)",
			InstallIOSBtnFmt:  "Installeren op iOS (v%s)",
			RecommendedPill:   "Aanbevolen",
			ForcedMiniPill:    "Vereist",
			CopyBtn:           "Kopiëren",
			CopiedBtn:         "Gekopieerd",
			VersionLabel:      "Versie",
			SizeLabel:         "Grootte",
			PlatformLabel:     "Platform",
			ChangelogHeading:  "Wat is nieuw",
			AllVersionsFmt:    "Alle platforms & versies (%d)",
			InstallGuideTitle: "Installatiehandleiding",
			TotalDownloadsFmt: "%s downloads",
			UpdatedAtFmt:      "Bijgewerkt %s",
			ErrNotFound:       "Downloadpagina niet gevonden",
			ErrPaused:         "Distributie van deze app is gepauzeerd",
			ErrExpired:        "Deze downloadlink is verlopen",
			ErrInvalidChannel: "Ongeldig kanaal (stable / beta / canary)",
			ErrUnavailable:    "Service tijdelijk niet beschikbaar",
		}
	case "tr":
		return landingStrings{
			HTMLLang:          "tr",
			TitleSuffix:       "Uygulamayı İndir",
			InAppTip:          "↗ Uygulama içi tarayıcı algılandı. İndirmek için sağ üst menüden «Tarayıcıda aç» seçeneğini kullanın",
			LockTitle:         "🔒 Korumalı Paket",
			LockPrompt:        "İndirmek için lütfen erişim kodunu girin",
			WrongCode:         "Erişim kodu hatalı, lütfen tekrar deneyin",
			CodePlaceholder:   "Erişim kodu",
			UnlockBtn:         "Kilidi Aç",
			EmptyAssets:       "Henüz indirilebilir paket bulunmuyor",
			DownloadBtnFmt:    "%s için İndir (v%s)",
			InstallIOSBtnFmt:  "iOS için Yükle (v%s)",
			RecommendedPill:   "Önerilen",
			ForcedMiniPill:    "Zorunlu",
			CopyBtn:           "Kopyala",
			CopiedBtn:         "Kopyalandı",
			VersionLabel:      "Sürüm",
			SizeLabel:         "Boyut",
			PlatformLabel:     "Platform",
			ChangelogHeading:  "Sürüm Notları",
			AllVersionsFmt:    "Tüm Platformlar ve Sürümler (%d)",
			InstallGuideTitle: "Kurulum Kılavuzu",
			TotalDownloadsFmt: "%s indirme",
			UpdatedAtFmt:      "Güncelleme: %s",
			ErrNotFound:       "İndirme sayfası bulunamadı",
			ErrPaused:         "Bu uygulamanın dağıtımı duraklatıldı",
			ErrExpired:        "Bu indirme bağlantısının süresi doldu",
			ErrInvalidChannel: "Geçersiz kanal (stable / beta / canary)",
			ErrUnavailable:    "Hizmet geçici olarak kullanılamıyor",
		}
	case "ar":
		return landingStrings{
			HTMLLang:          "ar",
			IsRTL:             true,
			TitleSuffix:       "تنزيل التطبيق",
			InAppTip:          "↗ متصفح داخل التطبيق. اضغط على القائمة بالأعلى واختر «فتح في المتصفح» للتنزيل",
			LockTitle:         "🔒 حزمة محمية",
			LockPrompt:        "أدخل رمز الوصول لعرض وتنزيل ملف التثبيت",
			WrongCode:         "رمز الوصول غير صحيح، يرجى المحاولة مجدداً",
			CodePlaceholder:   "رمز الوصول",
			UnlockBtn:         "فتح القفل",
			EmptyAssets:       "لا توجد حزم متاحة للتنزيل حالياً",
			DownloadBtnFmt:    "تنزيل لنظام %s (v%s)",
			InstallIOSBtnFmt:  "تثبيت على iOS (v%s)",
			RecommendedPill:   "موصى به",
			ForcedMiniPill:    "إلزامي",
			CopyBtn:           "نسخ",
			CopiedBtn:         "تم النسخ",
			VersionLabel:      "الإصدار",
			SizeLabel:         "الحجم",
			PlatformLabel:     "المنصة",
			ChangelogHeading:  "ما الجديد",
			AllVersionsFmt:    "جميع المنصات والإصدارات (%d)",
			InstallGuideTitle: "دليل التثبيت",
			TotalDownloadsFmt: "%s تنزيل",
			UpdatedAtFmt:      "تحديث %s",
			ErrNotFound:       "صفحة التنزيل غير موجودة",
			ErrPaused:         "تم إيقاف توزيع هذا التطبيق مؤقتاً",
			ErrExpired:        "انتهت صلاحية رابط التنزيل",
			ErrInvalidChannel: "قناة غير صالحة (stable / beta / canary)",
			ErrUnavailable:    "الخدمة غير متاحة مؤقتاً",
		}
	case "th":
		return landingStrings{
			HTMLLang:          "th",
			TitleSuffix:       "ดาวน์โหลดแอป",
			InAppTip:          "↗ ตรวจพบเบราว์เซอร์ในแอป กรุณาแตะเมนูมุมขวาบนแล้วเลือก «เปิดในเบราว์เซอร์» เพื่อดาวน์โหลด",
			LockTitle:         "🔒 แพ็กเกจที่มีการป้องกัน",
			LockPrompt:        "กรอกรหัสผ่านเพื่อดูและดาวน์โหลดไฟล์ติดตั้ง",
			WrongCode:         "รหัสไม่ถูกต้อง กรุณาลองใหม่",
			CodePlaceholder:   "กรอกรหัสผ่าน",
			UnlockBtn:         "ปลดล็อก",
			EmptyAssets:       "ยังไม่มีไฟล์ติดตั้งที่พร้อมใช้งาน",
			DownloadBtnFmt:    "ดาวน์โหลดสำหรับ %s (v%s)",
			InstallIOSBtnFmt:  "ติดตั้งบน iOS (v%s)",
			RecommendedPill:   "แนะนำ",
			ForcedMiniPill:    "จำเป็น",
			CopyBtn:           "คัดลอก",
			CopiedBtn:         "คัดลอกแล้ว",
			VersionLabel:      "เวอร์ชัน",
			SizeLabel:         "ขนาดไฟล์",
			PlatformLabel:     "แพลตฟอร์ม",
			ChangelogHeading:  "รายละเอียดการอัปเดต",
			AllVersionsFmt:    "ทุกแพลตฟอร์มและเวอร์ชัน (%d)",
			InstallGuideTitle: "คู่มือการติดตั้ง",
			TotalDownloadsFmt: "ดาวน์โหลด %s ครั้ง",
			UpdatedAtFmt:      "อัปเดต %s",
			ErrNotFound:       "ไม่พบหน้าดาวน์โหลดแอป",
			ErrPaused:         "การเผยแพร่แอปนี้ถูกหยุดชั่วคราว",
			ErrExpired:        "ลิงก์ดาวน์โหลดนี้หมดอายุแล้ว",
			ErrInvalidChannel: "ช่องทางไม่ถูกต้อง (stable / beta / canary)",
			ErrUnavailable:    "บริการไม่พร้อมใช้งานชั่วคราว",
		}
	case "vi":
		return landingStrings{
			HTMLLang:          "vi",
			TitleSuffix:       "Tải ứng dụng",
			InAppTip:          "↗ Trình duyệt trong ứng dụng. Hãy nhấn menu góc trên bên phải và chọn «Mở bằng trình duyệt» để tải xuống",
			LockTitle:         "🔒 Gói cài đặt được bảo vệ",
			LockPrompt:        "Nhập mã truy cập để xem và tải xuống gói cài đặt",
			WrongCode:         "Mã truy cập không đúng, vui lòng thử lại",
			CodePlaceholder:   "Nhập mã truy cập",
			UnlockBtn:         "Mở khóa",
			EmptyAssets:       "Chưa có gói cài đặt khả dụng, vui lòng thử lại sau",
			DownloadBtnFmt:    "Tải bản %s (v%s)",
			InstallIOSBtnFmt:  "Cài đặt trên iOS (v%s)",
			RecommendedPill:   "Khuyên dùng",
			ForcedMiniPill:    "Bắt buộc",
			CopyBtn:           "Sao chép",
			CopiedBtn:         "Đã sao chép",
			VersionLabel:      "Phiên bản",
			SizeLabel:         "Dung lượng",
			PlatformLabel:     "Nền tảng",
			ChangelogHeading:  "Ghi chú phiên bản",
			AllVersionsFmt:    "Tất cả nền tảng & phiên bản (%d)",
			InstallGuideTitle: "Hướng dẫn cài đặt",
			TotalDownloadsFmt: "%s lượt tải",
			UpdatedAtFmt:      "Cập nhật %s",
			ErrNotFound:       "Không tìm thấy trang tải xuống",
			ErrPaused:         "Phân phối ứng dụng này đang tạm dừng",
			ErrExpired:        "Liên kết tải xuống đã hết hạn",
			ErrInvalidChannel: "Kênh phát hành không hợp lệ (chỉ hỗ trợ stable / beta / canary)",
			ErrUnavailable:    "Dịch vụ tạm thời không khả dụng",
		}
	case "id":
		return landingStrings{
			HTMLLang:          "id",
			TitleSuffix:       "Unduh Aplikasi",
			InAppTip:          "↗ Browser dalam aplikasi terdeteksi. Ketuk menu kanan atas lalu pilih «Buka di browser» untuk mengunduh",
			LockTitle:         "🔒 Paket Terlindungi",
			LockPrompt:        "Masukkan kode akses untuk membuka dan mengunduh paket",
			WrongCode:         "Kode akses salah, silakan coba lagi",
			CodePlaceholder:   "Kode akses",
			UnlockBtn:         "Buka Kunci",
			EmptyAssets:       "Belum ada paket yang tersedia saat ini",
			DownloadBtnFmt:    "Unduh untuk %s (v%s)",
			InstallIOSBtnFmt:  "Pasang di iOS (v%s)",
			RecommendedPill:   "Disarankan",
			ForcedMiniPill:    "Wajib",
			CopyBtn:           "Salin",
			CopiedBtn:         "Disalin",
			VersionLabel:      "Versi",
			SizeLabel:         "Ukuran",
			PlatformLabel:     "Platform",
			ChangelogHeading:  "Catatan Rilis",
			AllVersionsFmt:    "Semua Platform & Versi (%d)",
			InstallGuideTitle: "Panduan Pemasangan",
			TotalDownloadsFmt: "%s unduhan",
			UpdatedAtFmt:      "Diperbarui %s",
			ErrNotFound:       "Halaman unduhan tidak ditemukan",
			ErrPaused:         "Distribusi aplikasi ini sedang dijeda",
			ErrExpired:        "Tautan unduhan ini telah kedaluwarsa",
			ErrInvalidChannel: "Saluran tidak valid (stable / beta / canary)",
			ErrUnavailable:    "Layanan sedang tidak tersedia",
		}
	case "ms":
		return landingStrings{
			HTMLLang:          "ms",
			TitleSuffix:       "Muat Turun Aplikasi",
			InAppTip:          "↗ Pelayar dalam aplikasi dikesan. Ketik menu kanan atas dan pilih «Buka dalam pelayar» untuk memuat turun",
			LockTitle:         "🔒 Pakej Dilindungi",
			LockPrompt:        "Masukkan kod akses untuk melihat dan memuat turun pemasang",
			WrongCode:         "Kod akses salah, sila cuba lagi",
			CodePlaceholder:   "Kod akses",
			UnlockBtn:         "Buka Kunci",
			EmptyAssets:       "Tiada pakej tersedia buat masa ini",
			DownloadBtnFmt:    "Muat turun untuk %s (v%s)",
			InstallIOSBtnFmt:  "Pasang pada iOS (v%s)",
			RecommendedPill:   "Disyorkan",
			ForcedMiniPill:    "Wajib",
			CopyBtn:           "Salin",
			CopiedBtn:         "Disalin",
			VersionLabel:      "Versi",
			SizeLabel:         "Saiz",
			PlatformLabel:     "Platform",
			ChangelogHeading:  "Nota Keluaran",
			AllVersionsFmt:    "Semua Platform & Versi (%d)",
			InstallGuideTitle: "Panduan Pemasangan",
			TotalDownloadsFmt: "%s muat turun",
			UpdatedAtFmt:      "Dikemas kini %s",
			ErrNotFound:       "Halaman muat turun tidak ditemui",
			ErrPaused:         "Pengedaran aplikasi ini dijeda",
			ErrExpired:        "Pautan muat turun ini telah tamat tempoh",
			ErrInvalidChannel: "Saluran tidak sah (stable / beta / canary)",
			ErrUnavailable:    "Perkhidmatan tidak tersedia buat sementara waktu",
		}
	case "tl":
		return landingStrings{
			HTMLLang:          "fil",
			TitleSuffix:       "I-download ang App",
			InAppTip:          "↗ Naka-in-app browser ka. Pindutin ang menu sa kanang itaas at piliin ang «Buksan sa browser» para mag-download",
			LockTitle:         "🔒 Protektadong Package",
			LockPrompt:        "Ilagay ang access code upang ma-download ang installer",
			WrongCode:         "Maling access code, pakisubukan muli",
			CodePlaceholder:   "Access code",
			UnlockBtn:         "I-unlock",
			EmptyAssets:       "Wala pang available na package sa ngayon",
			DownloadBtnFmt:    "I-download para sa %s (v%s)",
			InstallIOSBtnFmt:  "I-install sa iOS (v%s)",
			RecommendedPill:   "Inirerekomenda",
			ForcedMiniPill:    "Kailangan",
			CopyBtn:           "Kopyahin",
			CopiedBtn:         "Nakopya",
			VersionLabel:      "Bersyon",
			SizeLabel:         "Laki",
			PlatformLabel:     "Platform",
			ChangelogHeading:  "Mga Bagong Update",
			AllVersionsFmt:    "Lahat ng Platform at Bersyon (%d)",
			InstallGuideTitle: "Gabay sa Pag-install",
			TotalDownloadsFmt: "%s download",
			UpdatedAtFmt:      "Na-update %s",
			ErrNotFound:       "Hindi mahanap ang pahina ng download",
			ErrPaused:         "Naka-pause ang pamamahagi ng app na ito",
			ErrExpired:        "Nag-expire na ang download link na ito",
			ErrInvalidChannel: "Hindi wastong channel (stable / beta / canary)",
			ErrUnavailable:    "Pansamantalang hindi magagamit ang serbisyo",
		}
	case "hi":
		return landingStrings{
			HTMLLang:          "hi",
			TitleSuffix:       "ऐप डाउनलोड करें",
			InAppTip:          "↗ इन-ऐप ब्राउज़र का पता चला। डाउनलोड करने के लिए ऊपर दाएं मेनू से «ब्राउज़र में खोलें» चुनें",
			LockTitle:         "🔒 सुरक्षित पैकेज",
			LockPrompt:        "इंस्टॉलर देखने और डाउनलोड करने के लिए एक्सेस कोड दर्ज करें",
			WrongCode:         "गलत एक्सेस कोड, कृपया पुनः प्रयास करें",
			CodePlaceholder:   "एक्सेस कोड",
			UnlockBtn:         "अनलॉक करें",
			EmptyAssets:       "अभी कोई पैकेज उपलब्ध नहीं है",
			DownloadBtnFmt:    "%s के लिए डाउनलोड करें (v%s)",
			InstallIOSBtnFmt:  "iOS पर इंस्टॉल करें (v%s)",
			RecommendedPill:   "अनुशंसित",
			ForcedMiniPill:    "आवश्यक",
			CopyBtn:           "कॉपी",
			CopiedBtn:         "कॉपी हो गया",
			VersionLabel:      "संस्करण",
			SizeLabel:         "आकार",
			PlatformLabel:     "प्लेटफ़ॉर्म",
			ChangelogHeading:  "नया क्या है",
			AllVersionsFmt:    "सभी प्लेटफ़ॉर्म और संस्करण (%d)",
			InstallGuideTitle: "इंस्टॉल गाइड",
			TotalDownloadsFmt: "%s डाउनलोड",
			UpdatedAtFmt:      "अपडेट: %s",
			ErrNotFound:       "डाउनलोड पृष्ठ नहीं मिला",
			ErrPaused:         "इस ऐप का वितरण अस्थायी रूप से रोका गया है",
			ErrExpired:        "यह डाउनलोड लिंक समाप्त हो गया है",
			ErrInvalidChannel: "अमान्य चैनल (stable / beta / canary)",
			ErrUnavailable:    "सेवा अस्थायी रूप से अनुपलब्ध है",
		}
	case "bn":
		return landingStrings{
			HTMLLang:          "bn",
			TitleSuffix:       "অ্যাপ ডাউনলোড",
			InAppTip:          "↗ ইন-অ্যাপ ব্রাউজার শনাক্ত হয়েছে। ডাউনলোড করতে উপরের ডানদিকের মেনু থেকে «ব্রাউজারে খুলুন» নির্বাচন করুন",
			LockTitle:         "🔒 সুরক্ষিত প্যাকেজ",
			LockPrompt:        "ইনস্টলার ডাউনলোড করতে অ্যাক্সেস কোড দিন",
			WrongCode:         "ভুল অ্যাক্সেস কোড, আবার চেষ্টা করুন",
			CodePlaceholder:   "অ্যাক্সেস কোড",
			UnlockBtn:         "আনলক করুন",
			EmptyAssets:       "এখনো কোনো প্যাকেজ উপলব্ধ নেই",
			DownloadBtnFmt:    "%s এর জন্য ডাউনলোড (v%s)",
			InstallIOSBtnFmt:  "iOS এ ইনস্টল করুন (v%s)",
			RecommendedPill:   "প্রস্তাবিত",
			ForcedMiniPill:    "আবশ্যক",
			CopyBtn:           "কপি",
			CopiedBtn:         "কপি হয়েছে",
			VersionLabel:      "সংস্করণ",
			SizeLabel:         "আকার",
			PlatformLabel:     "প্ল্যাটফর্ম",
			ChangelogHeading:  "নতুন কী আছে",
			AllVersionsFmt:    "সব প্ল্যাটফর্ম ও সংস্করণ (%d)",
			InstallGuideTitle: "ইনস্টলেশন গাইড",
			TotalDownloadsFmt: "%s ডাউনলোড",
			UpdatedAtFmt:      "আপডেট %s",
			ErrNotFound:       "ডাউনলোড পেজ পাওয়া যায়নি",
			ErrPaused:         "এই অ্যাপটির বিতরণ সাময়িকভাবে বন্ধ আছে",
			ErrExpired:        "ডাউনলোড লিংকটির মেয়াদ শেষ হয়ে গেছে",
			ErrInvalidChannel: "অবৈধ চ্যানেল (stable / beta / canary)",
			ErrUnavailable:    "সেবা সাময়িকভাবে অনুপলব্ধ",
		}
	case "fa":
		return landingStrings{
			HTMLLang:          "fa",
			IsRTL:             true,
			TitleSuffix:       "دانلود برنامه",
			InAppTip:          "↗ مرورگر درون‌برنامه‌ای شناسایی شد. برای دانلود از منوی بالا گزینه «باز کردن در مرورگر» را بزنید",
			LockTitle:         "🔒 بسته محافظت‌شده",
			LockPrompt:        "برای مشاهده و دانلود کد دسترسی را وارد کنید",
			WrongCode:         "کد دسترسی نادرست است، دوباره تلاش کنید",
			CodePlaceholder:   "کد دسترسی",
			UnlockBtn:         "باز کردن",
			EmptyAssets:       "هنوز بسته‌ای برای دانلود منتشر نشده است",
			DownloadBtnFmt:    "دانلود نسخه %s (v%s)",
			InstallIOSBtnFmt:  "نصب روی iOS (v%s)",
			RecommendedPill:   "پیشنهادی",
			ForcedMiniPill:    "الزامی",
			CopyBtn:           "کپی",
			CopiedBtn:         "کپی شد",
			VersionLabel:      "نسخه",
			SizeLabel:         "حجم",
			PlatformLabel:     "پلتفرم",
			ChangelogHeading:  "تغییرات نسخه",
			AllVersionsFmt:    "همه پلتفرم‌ها و نسخه‌ها (%d)",
			InstallGuideTitle: "راهنمای نصب",
			TotalDownloadsFmt: "%s دانلود",
			UpdatedAtFmt:      "به‌روزرسانی %s",
			ErrNotFound:       "صفحه دانلود یافت نشد",
			ErrPaused:         "توزیع این برنامه موقتاً متوقف شده است",
			ErrExpired:        "مهلت این لینک دانلود به پایان رسیده است",
			ErrInvalidChannel: "کانال نامعتبر است (stable / beta / canary)",
			ErrUnavailable:    "سرویس موقتاً در دسترس نیست",
		}
	case "my":
		return landingStrings{
			HTMLLang:          "my",
			TitleSuffix:       "အက်ပ်ဒေါင်းလုဒ်",
			InAppTip:          "↗ အက်ပ်အတွင်း ဘရောက်ဆာဖြစ်နေပါသည်။ ဒေါင်းလုဒ်လုပ်ရန် ညာဘက်အပေါ် မီနူးမှ «ဘရောက်ဆာတွင်ဖွင့်ရန်» ကိုရွေးပါ",
			LockTitle:         "🔒 ကာကွယ်ထားသော ပက်ကေ့ချ်",
			LockPrompt:        "ဒေါင်းလုဒ်လုပ်ရန် ဝင်ရောက်ခွင့်ကုဒ် ထည့်သွင်းပါ",
			WrongCode:         "ကုဒ်မမှန်ပါ၊ ထပ်မံကြိုးစားပါ",
			CodePlaceholder:   "ဝင်ရောက်ခွင့်ကုဒ်",
			UnlockBtn:         "ဖွင့်မည်",
			EmptyAssets:       "ဒေါင်းလုဒ်လုပ်နိုင်သော ဖိုင်မရှိသေးပါ",
			DownloadBtnFmt:    "%s အတွက် ဒေါင်းလုဒ် (v%s)",
			InstallIOSBtnFmt:  "iOS တွင် ထည့်သွင်းရန် (v%s)",
			RecommendedPill:   "အကြံပြုသည်",
			ForcedMiniPill:    "လိုအပ်သည်",
			CopyBtn:           "ကူးယူ",
			CopiedBtn:         "ကူးယူပြီး",
			VersionLabel:      "ဗားရှင်း",
			SizeLabel:         "ဖိုင်အရွယ်အစား",
			PlatformLabel:     "ပလက်ဖောင်း",
			ChangelogHeading:  "အသစ်ပါဝင်ချက်များ",
			AllVersionsFmt:    "ပလက်ဖောင်းနှင့် ဗားရှင်းအားလုံး (%d)",
			InstallGuideTitle: "ထည့်သွင်းနည်းလမ်းညွှန်",
			TotalDownloadsFmt: "ဒေါင်းလုဒ် %s ကြိမ်",
			UpdatedAtFmt:      "အပ်ဒိတ် %s",
			ErrNotFound:       "ဒေါင်းလုဒ်စာမျက်နှာ မတွေ့ပါ",
			ErrPaused:         "ဤအက်ပ်ဖြန့်ဝေမှုကို ခေတ္တရပ်ထားပါသည်",
			ErrExpired:        "ဤဒေါင်းလုဒ်လင့်ခ် သက်တမ်းကုန်သွားပါပြီ",
			ErrInvalidChannel: "ချန်နယ် မမှန်ကန်ပါ (stable / beta / canary)",
			ErrUnavailable:    "ဝန်ဆောင်မှု ခေတ္တမရနိုင်ပါ",
		}
	case "km":
		return landingStrings{
			HTMLLang:          "km",
			TitleSuffix:       "ទាញយកកម្មវិធី",
			InAppTip:          "↗ រកឃើញកម្មវិធីរុករកក្នុងអាប់។ សូមចុចម៉ឺនុយខាងលើស្តាំ ហើយជ្រើស «បើកក្នុងកម្មវិធីរុករក»",
			LockTitle:         "🔒 កញ្ចប់ដែលបានការពារ",
			LockPrompt:        "សូមបញ្ចូលកូដចូលប្រើដើម្បីទាញយកកម្មវិធីដំឡើង",
			WrongCode:         "កូដចូលប្រើមិនត្រឹមត្រូវទេ សូមព្យាយាមម្តងទៀត",
			CodePlaceholder:   "កូដចូលប្រើ",
			UnlockBtn:         "ដោះសោ",
			EmptyAssets:       "មិនទាន់មានកញ្ចប់សម្រាប់ទាញយកនៅឡើយទេ",
			DownloadBtnFmt:    "ទាញយកសម្រាប់ %s (v%s)",
			InstallIOSBtnFmt:  "ដំឡើងលើ iOS (v%s)",
			RecommendedPill:   "ណែនាំ",
			ForcedMiniPill:    "ចាំបាច់",
			CopyBtn:           "ចម្លង",
			CopiedBtn:         "បានចម្លង",
			VersionLabel:      "កំណែ",
			SizeLabel:         "ទំហំ",
			PlatformLabel:     "វេទិកា",
			ChangelogHeading:  "កំណត់ត្រាកំណែ",
			AllVersionsFmt:    "វេទិកា និងកំណែទាំងអស់ (%d)",
			InstallGuideTitle: "ការណែនាំអំពីការដំឡើង",
			TotalDownloadsFmt: "ទាញយក %s ដង",
			UpdatedAtFmt:      "បានធ្វើបច្ចុប្បន្នភាព %s",
			ErrNotFound:       "រកមិនឃើញទំព័រទាញយកទេ",
			ErrPaused:         "ការចែកចាយកម្មវិធីនេះត្រូវបានផ្អាក",
			ErrExpired:        "តំណទាញយកនេះបានផុតកំណត់ហើយ",
			ErrInvalidChannel: "ឆានែលមិនត្រឹមត្រូវ (stable / beta / canary)",
			ErrUnavailable:    "សេវាកម្មមិនអាចប្រើបានបណ្តោះអាសន្ន",
		}
	case "lo":
		return landingStrings{
			HTMLLang:          "lo",
			TitleSuffix:       "ດາວໂຫຼດແອັບ",
			InAppTip:          "↗ ກວດພົບບຣາວເຊີໃນແອັບ. ກົດເມນູມຸມຂວາເທິງແລ້ວເລືອກ «ເປີດໃນບຣາວເຊີ»",
			LockTitle:         "🔒 ແພັກເກັດທີ່ປ້ອງກັນ",
			LockPrompt:        "ປ້ອນລະຫັດຜ່ານເພື່ອເບິ່ງ ແລະ ດາວໂຫຼດ",
			WrongCode:         "ລະຫັດບໍ່ຖືກຕ້ອງ ກະລຸນາລອງໃໝ່",
			CodePlaceholder:   "ລະຫັດຜ່ານ",
			UnlockBtn:         "ປົດລັອກ",
			EmptyAssets:       "ຍັງບໍ່ມີໄຟລ໌ຕິດຕັ້ງທີ່ພ້ອມໃຊ້ງານ",
			DownloadBtnFmt:    "ດາວໂຫຼດສຳລັບ %s (v%s)",
			InstallIOSBtnFmt:  "ຕິດຕັ້ງໃນ iOS (v%s)",
			RecommendedPill:   "ແນະນຳ",
			ForcedMiniPill:    "ຈຳເປັນ",
			CopyBtn:           "ສຳເນົາ",
			CopiedBtn:         "ສຳເນົາແລ້ວ",
			VersionLabel:      "ເວີຊັນ",
			SizeLabel:         "ຂະໜາດ",
			PlatformLabel:     "ແພລັດຟອມ",
			ChangelogHeading:  "ລາຍລະອຽດການອັບເດດ",
			AllVersionsFmt:    "ທຸກແພລັດຟອມ ແລະ ເວີຊັນ (%d)",
			InstallGuideTitle: "ຄູ່ມືການຕິດຕັ້ງ",
			TotalDownloadsFmt: "ດາວໂຫຼດ %s ຄັ້ງ",
			UpdatedAtFmt:      "ອັບເດດ %s",
			ErrNotFound:       "ບໍ່ພົບໜ້າດາວໂຫຼດ",
			ErrPaused:         "ການເຜີຍແຜ່ແອັບນີ້ຖືກຢຸດຊົ່ວຄາວ",
			ErrExpired:        "ລິ້ງດາວໂຫຼດນີ້ໝົດອາຍຸແລ້ວ",
			ErrInvalidChannel: "ຊ່ອງທາງບໍ່ຖືກຕ້ອງ (stable / beta / canary)",
			ErrUnavailable:    "ບໍລິການບໍ່ພ້ອມໃຊ້ງານຊົ່ວຄາວ",
		}
	case "ur":
		return landingStrings{
			HTMLLang:          "ur",
			IsRTL:             true,
			TitleSuffix:       "ایپ ڈاؤن لوڈ",
			InAppTip:          "↗ ان ایپ براؤزر کا پتہ چلا۔ ڈاؤن لوڈ کے لیے اوپری مینو سے «براؤزر میں کھولیں» منتخب کریں",
			LockTitle:         "🔒 محفوظ پیکج",
			LockPrompt:        "انسٹالر ڈاؤن لوڈ کرنے کے لیے رسائی کوڈ درج کریں",
			WrongCode:         "غلط رسائی کوڈ، دوبارہ کوشش کریں",
			CodePlaceholder:   "رسائی کوڈ",
			UnlockBtn:         "ان لاک کریں",
			EmptyAssets:       "فی الحال کوئی پیکج دستیاب نہیں ہے",
			DownloadBtnFmt:    "%s کے لیے ڈاؤن لوڈ (v%s)",
			InstallIOSBtnFmt:  "iOS پر انسٹال کریں (v%s)",
			RecommendedPill:   "تجویز کردہ",
			ForcedMiniPill:    "لازمی",
			CopyBtn:           "کاپی",
			CopiedBtn:         "کاپی ہوگیا",
			VersionLabel:      "ورژن",
			SizeLabel:         "سائز",
			PlatformLabel:     "پلیٹ فارم",
			ChangelogHeading:  "نیا کیا ہے",
			AllVersionsFmt:    "تمام پلیٹ فارمز اور ورژن (%d)",
			InstallGuideTitle: "انسٹالیشن گائیڈ",
			TotalDownloadsFmt: "%s ڈاؤن لوڈز",
			UpdatedAtFmt:      "اپ ڈیٹ %s",
			ErrNotFound:       "ڈاؤن لوڈ صفحہ نہیں ملا",
			ErrPaused:         "اس ایپ کی تقسیم عارضی طور پر بند ہے",
			ErrExpired:        "یہ ڈاؤن لوڈ لنک ختم ہو چکا ہے",
			ErrInvalidChannel: "غلط چینل (stable / beta / canary)",
			ErrUnavailable:    "سروس عارضی طور پر دستیاب نہیں ہے",
		}
	case "ta":
		return landingStrings{
			HTMLLang:          "ta",
			TitleSuffix:       "செயலி பதிவிறக்கம்",
			InAppTip:          "↗ இன்-ஆப் உலாவி கண்டறியப்பட்டது. பதிவிறக்க மேல் வலது மெனுவில் «உலாவியில் திற» என்பதைத் தேர்ந்தெடுக்கவும்",
			LockTitle:         "🔒 பாதுகாக்கப்பட்ட தொகுப்பு",
			LockPrompt:        "பதிவிறக்க அணுகல் குறியீட்டை உள்ளிடவும்",
			WrongCode:         "தவறான குறியீடு, மீண்டும் முயற்சிக்கவும்",
			CodePlaceholder:   "அணுகல் குறியீடு",
			UnlockBtn:         "திறக்கவும்",
			EmptyAssets:       "தற்போது பதிவிறக்க கோப்புகள் இல்லை",
			DownloadBtnFmt:    "%s க்கு பதிவிறக்குக (v%s)",
			InstallIOSBtnFmt:  "iOS இல் நிறுவுக (v%s)",
			RecommendedPill:   "பரிந்துரைக்கப்பட்டது",
			ForcedMiniPill:    "அவசியம்",
			CopyBtn:           "நகலெடு",
			CopiedBtn:         "நகலெடுக்கப்பட்டது",
			VersionLabel:      "பதிப்பு",
			SizeLabel:         "அளவு",
			PlatformLabel:     "தளம்",
			ChangelogHeading:  "புதிய மாற்றங்கள்",
			AllVersionsFmt:    "அனைத்து தளங்கள் & பதிப்புகள் (%d)",
			InstallGuideTitle: "நிறுவல் வழிகாட்டி",
			TotalDownloadsFmt: "%s பதிவிறக்கங்கள்",
			UpdatedAtFmt:      "புதுப்பிப்பு %s",
			ErrNotFound:       "பதிவிறக்கப் பக்கம் காணப்படவில்லை",
			ErrPaused:         "இந்த செயலி விநியோகம் தற்காலிகமாக நிறுத்தப்பட்டுள்ளது",
			ErrExpired:        "இந்த பதிவிறக்க இணைப்பு காலாவதியாகிவிட்டது",
			ErrInvalidChannel: "தவறான சேனல் (stable / beta / canary)",
			ErrUnavailable:    "சேவை தற்காலிகமாக கிடைக்கவில்லை",
		}
	case "sv":
		return landingStrings{
			HTMLLang:          "sv",
			TitleSuffix:       "Ladda ner app",
			InAppTip:          "↗ Inbyggd webbläsare upptäckt. Öppna menyn uppe till höger och välj «Öppna i webbläsare»",
			LockTitle:         "🔒 Skyddat paket",
			LockPrompt:        "Ange åtkomstkod för att ladda ner installationsfilen",
			WrongCode:         "Felaktig åtkomstkod, försök igen",
			CodePlaceholder:   "Åtkomstkod",
			UnlockBtn:         "Lås upp",
			EmptyAssets:       "Inga paket tillgängliga just nu",
			DownloadBtnFmt:    "Ladda ner för %s (v%s)",
			InstallIOSBtnFmt:  "Installera på iOS (v%s)",
			RecommendedPill:   "Rekommenderas",
			ForcedMiniPill:    "Krävs",
			CopyBtn:           "Kopiera",
			CopiedBtn:         "Kopierad",
			VersionLabel:      "Version",
			SizeLabel:         "Storlek",
			PlatformLabel:     "Plattform",
			ChangelogHeading:  "Nyheter",
			AllVersionsFmt:    "Alla plattformar och versioner (%d)",
			InstallGuideTitle: "Installationsguide",
			TotalDownloadsFmt: "%s nedladdningar",
			UpdatedAtFmt:      "Uppdaterad %s",
			ErrNotFound:       "Nedladdningssidan hittades inte",
			ErrPaused:         "Distributionen av denna app är pausad",
			ErrExpired:        "Denna nedladdningslänk har gått ut",
			ErrInvalidChannel: "Ogiltig kanal (stable / beta / canary)",
			ErrUnavailable:    "Tjänsten är tillfälligt otillgänglig",
		}
	case "no":
		return landingStrings{
			HTMLLang:          "nb",
			TitleSuffix:       "Last ned app",
			InAppTip:          "↗ Innebygd nettleser oppdaget. Trykk på menyen øverst til høyre og velg «Åpne i nettleser»",
			LockTitle:         "🔒 Beskyttet pakke",
			LockPrompt:        "Skriv inn tilgangskode for å laste ned",
			WrongCode:         "Feil tilgangskode, prøv igjen",
			CodePlaceholder:   "Tilgangskode",
			UnlockBtn:         "Lås opp",
			EmptyAssets:       "Ingen tilgjengelige pakker ennå",
			DownloadBtnFmt:    "Last ned for %s (v%s)",
			InstallIOSBtnFmt:  "Installer på iOS (v%s)",
			RecommendedPill:   "Anbefalt",
			ForcedMiniPill:    "Påkrevd",
			CopyBtn:           "Kopier",
			CopiedBtn:         "Kopiert",
			VersionLabel:      "Versjon",
			SizeLabel:         "Størrelse",
			PlatformLabel:     "Plattform",
			ChangelogHeading:  "Hva er nytt",
			AllVersionsFmt:    "Alle plattformer og versjoner (%d)",
			InstallGuideTitle: "Installasjonsveiledning",
			TotalDownloadsFmt: "%s nedlastinger",
			UpdatedAtFmt:      "Oppdatert %s",
			ErrNotFound:       "Nedlastingssiden ble ikke funnet",
			ErrPaused:         "Distribusjonen av denne appen er pauset",
			ErrExpired:        "Denne nedlastingslenken har utløpt",
			ErrInvalidChannel: "Ugyldig kanal (stable / beta / canary)",
			ErrUnavailable:    "Tjenesten er midlertidig utilgjengelig",
		}
	case "da":
		return landingStrings{
			HTMLLang:          "da",
			TitleSuffix:       "Download app",
			InAppTip:          "↗ In-app browser registreret. Tryk på menuen øverst til højre og vælg «Åbn i browser»",
			LockTitle:         "🔒 Beskyttet pakke",
			LockPrompt:        "Indtast adgangskode for at downloade",
			WrongCode:         "Forkert adgangskode, prøv igen",
			CodePlaceholder:   "Adgangskode",
			UnlockBtn:         "Lås op",
			EmptyAssets:       "Ingen tilgængelige pakker endnu",
			DownloadBtnFmt:    "Download til %s (v%s)",
			InstallIOSBtnFmt:  "Installer på iOS (v%s)",
			RecommendedPill:   "Anbefalet",
			ForcedMiniPill:    "Påkrævet",
			CopyBtn:           "Kopiér",
			CopiedBtn:         "Kopieret",
			VersionLabel:      "Version",
			SizeLabel:         "Størrelse",
			PlatformLabel:     "Platform",
			ChangelogHeading:  "Nyheder",
			AllVersionsFmt:    "Alle platforme og versioner (%d)",
			InstallGuideTitle: "Installationsvejledning",
			TotalDownloadsFmt: "%s downloads",
			UpdatedAtFmt:      "Opdateret %s",
			ErrNotFound:       "Downloadsiden blev ikke fundet",
			ErrPaused:         "Distributionen af denne app er sat på pause",
			ErrExpired:        "Dette downloadlink er udløbet",
			ErrInvalidChannel: "Ugyldig kanal (stable / beta / canary)",
			ErrUnavailable:    "Tjenesten er midlertidigt utilgængelig",
		}
	case "fi":
		return landingStrings{
			HTMLLang:          "fi",
			TitleSuffix:       "Lataa sovellus",
			InAppTip:          "↗ Sovelluksen sisäinen selain havaittu. Avaa oikean yläkulman valikko ja valitse «Avaa selaimessa»",
			LockTitle:         "🔒 Suojattu paketti",
			LockPrompt:        "Syötä pääsykoodi ladataksesi asennuspaketin",
			WrongCode:         "Virheellinen pääsykoodi, yritä uudelleen",
			CodePlaceholder:   "Pääsykoodi",
			UnlockBtn:         "Avaa lukitus",
			EmptyAssets:       "Ladattavia paketteja ei ole vielä saatavilla",
			DownloadBtnFmt:    "Lataa (%s, v%s)",
			InstallIOSBtnFmt:  "Asenna iOS:lle (v%s)",
			RecommendedPill:   "Suositeltu",
			ForcedMiniPill:    "Pakollinen",
			CopyBtn:           "Kopioi",
			CopiedBtn:         "Kopioitu",
			VersionLabel:      "Versio",
			SizeLabel:         "Koko",
			PlatformLabel:     "Alusta",
			ChangelogHeading:  "Julkaisutiedot",
			AllVersionsFmt:    "Kaikki alustat ja versiot (%d)",
			InstallGuideTitle: "Asennusohje",
			TotalDownloadsFmt: "%s latausta",
			UpdatedAtFmt:      "Päivitetty %s",
			ErrNotFound:       "Lataussivua ei löytynyt",
			ErrPaused:         "Sovelluksen jakelu on keskeytetty",
			ErrExpired:        "Latauslinkki on vanhentunut",
			ErrInvalidChannel: "Virheellinen kanava (stable / beta / canary)",
			ErrUnavailable:    "Palvelu ei ole tilapäisesti käytettävissä",
		}
	case "cs":
		return landingStrings{
			HTMLLang:          "cs",
			TitleSuffix:       "Stáhnout aplikaci",
			InAppTip:          "↗ Zjištěn vestavěný prohlížeč. Klepněte na menu vpravo nahoře a zvolte «Otevřít v prohlížeči»",
			LockTitle:         "🔒 Chráněný balíček",
			LockPrompt:        "Zadejte přístupový kód pro stažení instalátoru",
			WrongCode:         "Neplatný přístupový kód, zkuste to znovu",
			CodePlaceholder:   "Přístupový kód",
			UnlockBtn:         "Odemknout",
			EmptyAssets:       "Zatím nejsou k dispozici žádné balíčky",
			DownloadBtnFmt:    "Stáhnout pro %s (v%s)",
			InstallIOSBtnFmt:  "Instalovat na iOS (v%s)",
			RecommendedPill:   "Doporučeno",
			ForcedMiniPill:    "Vyžadováno",
			CopyBtn:           "Kopírovat",
			CopiedBtn:         "Zkopírováno",
			VersionLabel:      "Verze",
			SizeLabel:         "Velikost",
			PlatformLabel:     "Platforma",
			ChangelogHeading:  "Co je nového",
			AllVersionsFmt:    "Všechny platformy a verze (%d)",
			InstallGuideTitle: "Průvodce instalací",
			TotalDownloadsFmt: "%s stažení",
			UpdatedAtFmt:      "Aktualizováno %s",
			ErrNotFound:       "Stránka ke stažení nenalezena",
			ErrPaused:         "Distribuce aplikace je pozastavena",
			ErrExpired:        "Platnost odkazu ke stažení vypršela",
			ErrInvalidChannel: "Neplatný kanál (stable / beta / canary)",
			ErrUnavailable:    "Služba je dočasně nedostupná",
		}
	case "ro":
		return landingStrings{
			HTMLLang:          "ro",
			TitleSuffix:       "Descarcă aplicația",
			InAppTip:          "↗ Browser integrat detectat. Apasă meniul din dreapta sus și alege «Deschide în browser»",
			LockTitle:         "🔒 Pachet protejat",
			LockPrompt:        "Introdu codul de acces pentru a descărca",
			WrongCode:         "Cod de acces incorect, încearcă din nou",
			CodePlaceholder:   "Cod de acces",
			UnlockBtn:         "Deblochează",
			EmptyAssets:       "Nu există pachete disponibile momentan",
			DownloadBtnFmt:    "Descarcă pentru %s (v%s)",
			InstallIOSBtnFmt:  "Instalează pe iOS (v%s)",
			RecommendedPill:   "Recomandat",
			ForcedMiniPill:    "Obligatoriu",
			CopyBtn:           "Copiază",
			CopiedBtn:         "Copiat",
			VersionLabel:      "Versiune",
			SizeLabel:         "Dimensiune",
			PlatformLabel:     "Platformă",
			ChangelogHeading:  "Noutăți",
			AllVersionsFmt:    "Toate platformele și versiunile (%d)",
			InstallGuideTitle: "Ghid de instalare",
			TotalDownloadsFmt: "%s descărcări",
			UpdatedAtFmt:      "Actualizat %s",
			ErrNotFound:       "Pagina de descărcare nu a fost găsită",
			ErrPaused:         "Distribuția acestei aplicații este suspendată",
			ErrExpired:        "Acest link de descărcare a expirat",
			ErrInvalidChannel: "Canal invalid (stable / beta / canary)",
			ErrUnavailable:    "Serviciul este temporar indisponibil",
		}
	case "hu":
		return landingStrings{
			HTMLLang:          "hu",
			TitleSuffix:       "Alkalmazás letöltése",
			InAppTip:          "↗ Beépített böngésző észlelve. A letöltéshez nyissa meg a jobb felső menüt és válassza a «Megnyitás böngészőben» opciót",
			LockTitle:         "🔒 Védett csomag",
			LockPrompt:        "Adja meg a hozzáférési kódot a letöltéshez",
			WrongCode:         "Hibás hozzáférési kód, próbálja újra",
			CodePlaceholder:   "Hozzáférési kód",
			UnlockBtn:         "Feloldás",
			EmptyAssets:       "Jelenleg nincs elérhető telepítőcsomag",
			DownloadBtnFmt:    "Letöltés (%s, v%s)",
			InstallIOSBtnFmt:  "Telepítés iOS-re (v%s)",
			RecommendedPill:   "Ajánlott",
			ForcedMiniPill:    "Kötelező",
			CopyBtn:           "Másolás",
			CopiedBtn:         "Másolva",
			VersionLabel:      "Verzió",
			SizeLabel:         "Méret",
			PlatformLabel:     "Platform",
			ChangelogHeading:  "Újdonságok",
			AllVersionsFmt:    "Összes platform és verzió (%d)",
			InstallGuideTitle: "Telepítési útmutató",
			TotalDownloadsFmt: "%s letöltés",
			UpdatedAtFmt:      "Frissítve: %s",
			ErrNotFound:       "A letöltési oldal nem található",
			ErrPaused:         "Az alkalmazás terjesztése szünetel",
			ErrExpired:        "Ez a letöltési link lejárt",
			ErrInvalidChannel: "Érvénytelen csatorna (stable / beta / canary)",
			ErrUnavailable:    "A szolgáltatás átmenetileg nem elérhető",
		}
	case "el":
		return landingStrings{
			HTMLLang:          "el",
			TitleSuffix:       "Λήψη εφαρμογής",
			InAppTip:          "↗ Εντοπίστηκε ενσωματωμένος browser. Πατήστε το μενού επάνω δεξιά και επιλέξτε «Άνοιγμα σε πρόγραμμα περιήγησης»",
			LockTitle:         "🔒 Προστατευμένο πακέτο",
			LockPrompt:        "Εισαγάγετε τον κωδικό πρόσβασης για λήψη",
			WrongCode:         "Λανθασμένος κωδικός πρόσβασης, δοκιμάστε ξανά",
			CodePlaceholder:   "Κωδικός πρόσβασης",
			UnlockBtn:         "Ξεκλείδωμα",
			EmptyAssets:       "Δεν υπάρχουν διαθέσιμα πακέτα ακόμα",
			DownloadBtnFmt:    "Λήψη για %s (v%s)",
			InstallIOSBtnFmt:  "Εγκατάσταση σε iOS (v%s)",
			RecommendedPill:   "Προτεινόμενο",
			ForcedMiniPill:    "Απαιτείται",
			CopyBtn:           "Αντιγραφή",
			CopiedBtn:         "Αντιγράφηκε",
			VersionLabel:      "Έκδοση",
			SizeLabel:         "Μέγεθος",
			PlatformLabel:     "Πλατφόρμα",
			ChangelogHeading:  "Τι νέο υπάρχει",
			AllVersionsFmt:    "Όλες οι πλατφόρμες & εκδόσεις (%d)",
			InstallGuideTitle: "Οδηγός εγκατάστασης",
			TotalDownloadsFmt: "%s λήψεις",
			UpdatedAtFmt:      "Ενημέρωση %s",
			ErrNotFound:       "Η σελίδα λήψης δεν βρέθηκε",
			ErrPaused:         "Η διανομή της εφαρμογής έχει τεθεί σε παύση",
			ErrExpired:        "Ο σύνδεσμος λήψης έχει λήξει",
			ErrInvalidChannel: "Μη έγκυρο κανάλι (stable / beta / canary)",
			ErrUnavailable:    "Η υπηρεσία δεν είναι προσωρινά διαθέσιμη",
		}
	case "he":
		return landingStrings{
			HTMLLang:          "he",
			IsRTL:             true,
			TitleSuffix:       "הורדת אפליקציה",
			InAppTip:          "↗ זוהה דפדפן פנימי. הקש על התפריט למעלה ובחר «פתח בדפדפן» כדי להוריד",
			LockTitle:         "🔒 חבילה מוגנת",
			LockPrompt:        "הזן קוד גישה כדי לצפות ולהוריד את קובץ ההתקנה",
			WrongCode:         "קוד גישה שגוי, נסה שוב",
			CodePlaceholder:   "קוד גישה",
			UnlockBtn:         "בטל נעילה",
			EmptyAssets:       "אין חבילות זמינות להורדה כרגע",
			DownloadBtnFmt:    "הורדה עבור %s (v%s)",
			InstallIOSBtnFmt:  "התקנה ב-iOS (v%s)",
			RecommendedPill:   "מומלץ",
			ForcedMiniPill:    "חובה",
			CopyBtn:           "העתק",
			CopiedBtn:         "הועתק",
			VersionLabel:      "גרסה",
			SizeLabel:         "גודל",
			PlatformLabel:     "פלטפורמה",
			ChangelogHeading:  "מה חדש",
			AllVersionsFmt:    "כל הפלטפורמות והגרסאות (%d)",
			InstallGuideTitle: "מדריך התקנה",
			TotalDownloadsFmt: "%s הורדות",
			UpdatedAtFmt:      "עודכן %s",
			ErrNotFound:       "דף ההורדה לא נמצא",
			ErrPaused:         "הפצת האפליקציה מושהית כעת",
			ErrExpired:        "פג תוקפו של קישור ההורדה",
			ErrInvalidChannel: "ערוץ לא תקין (stable / beta / canary)",
			ErrUnavailable:    "השירות אינו זמין זמנית",
		}
	case "kk":
		return landingStrings{
			HTMLLang:          "kk",
			TitleSuffix:       "Қолданбаны жүктеу",
			InAppTip:          "↗ Кірістірілген браузер анықталды. Жүктеу үшін жоғарғы оң жақ мәзірден «Браузерде ашу» таңдаңыз",
			LockTitle:         "🔒 Қорғалған пакет",
			LockPrompt:        "Жүктеу үшін кіру кодын енгізіңіз",
			WrongCode:         "Кіру коды қате, қайталап көріңіз",
			CodePlaceholder:   "Кіру коды",
			UnlockBtn:         "Ашу",
			EmptyAssets:       "Қазірше қолжетімді пакеттер жоқ",
			DownloadBtnFmt:    "%s үшін жүктеу (v%s)",
			InstallIOSBtnFmt:  "iOS жүйесіне орнату (v%s)",
			RecommendedPill:   "Ұсынылады",
			ForcedMiniPill:    "Міндетті",
			CopyBtn:           "Көшіру",
			CopiedBtn:         "Көшірілді",
			VersionLabel:      "Нұсқа",
			SizeLabel:         "Өлшемі",
			PlatformLabel:     "Платформа",
			ChangelogHeading:  "Жаңартулар",
			AllVersionsFmt:    "Барлық платформалар мен нұсқалар (%d)",
			InstallGuideTitle: "Орнату нұсқаулығы",
			TotalDownloadsFmt: "%s жүктеу",
			UpdatedAtFmt:      "Жаңартылды: %s",
			ErrNotFound:       "Жүктеу беті табылмады",
			ErrPaused:         "Бұл қолданбаны тарату уақытша тоқтатылды",
			ErrExpired:        "Жүктеу сілтемесінің мерзімі аяқталды",
			ErrInvalidChannel: "Жарамсыз арна (stable / beta / canary)",
			ErrUnavailable:    "Қызмет уақытша қолжетімсіз",
		}
	case "sw":
		return landingStrings{
			HTMLLang:          "sw",
			TitleSuffix:       "Pakua Programu",
			InAppTip:          "↗ Kivinjari cha ndani ya programu kimetambuliwa. Gusa menyu ya juu kulia kisha chagua «Fungua kwenye kivinjari»",
			LockTitle:         "🔒 Kifurushi Kilicholindwa",
			LockPrompt:        "Ingiza msimbo wa ufikiaji ili kupakua",
			WrongCode:         "Msimbo si sahihi, tafadhali jaribu tena",
			CodePlaceholder:   "Msimbo wa ufikiaji",
			UnlockBtn:         "Fungua",
			EmptyAssets:       "Hakuna vifurushi vinavyopatikana kwa sasa",
			DownloadBtnFmt:    "Pakua kwa %s (v%s)",
			InstallIOSBtnFmt:  "Sakinisha kwenye iOS (v%s)",
			RecommendedPill:   "Inapendekezwa",
			ForcedMiniPill:    "Lazima",
			CopyBtn:           "Nakili",
			CopiedBtn:         "Imenakiliwa",
			VersionLabel:      "Toleo",
			SizeLabel:         "Ukubwa",
			PlatformLabel:     "Jukwaa",
			ChangelogHeading:  "Mabadiliko Mapya",
			AllVersionsFmt:    "Majukwaa na Matoleo Yote (%d)",
			InstallGuideTitle: "Mwongozo wa Usakinishaji",
			TotalDownloadsFmt: "Vipakuliwa %s",
			UpdatedAtFmt:      "Imesasishwa %s",
			ErrNotFound:       "Ukurasa wa kupakua haupatikani",
			ErrPaused:         "Usambazaji wa programu hii umesitishwa",
			ErrExpired:        "Kiungo hiki cha kupakua kimeisha muda wake",
			ErrInvalidChannel: "Chaneli si sahihi (stable / beta / canary)",
			ErrUnavailable:    "Huduma haipatikani kwa muda",
		}
	default: // en
		return landingStrings{
			HTMLLang:          "en",
			TitleSuffix:       "Download",
			InAppTip:          "↗ In-app browser detected. Tap the top-right menu and choose \"Open in Browser\" to download",
			LockTitle:         "🔒 Protected Release",
			LockPrompt:        "Enter the access code to view and download this package",
			WrongCode:         "Incorrect access code. Please try again",
			CodePlaceholder:   "Access code",
			UnlockBtn:         "Unlock",
			EmptyAssets:       "No downloadable packages available yet. Please try again later",
			DownloadBtnFmt:    "Download for %s (v%s)",
			InstallIOSBtnFmt:  "Install for iOS (v%s)",
			RecommendedPill:   "Recommended",
			ForcedMiniPill:    "Required",
			CopyBtn:           "Copy",
			CopiedBtn:         "Copied",
			VersionLabel:      "Version",
			SizeLabel:         "Size",
			PlatformLabel:     "Platform",
			ChangelogHeading:  "Release Notes",
			AllVersionsFmt:    "All Platforms & Versions (%d)",
			InstallGuideTitle: "Install Guide",
			TotalDownloadsFmt: "%s downloads",
			UpdatedAtFmt:      "Updated %s",
			ErrNotFound:       "App download page not found",
			ErrPaused:         "App distribution is currently paused",
			ErrExpired:        "This download link has expired",
			ErrInvalidChannel: "Invalid release channel (supported: stable / beta / canary)",
			ErrUnavailable:    "Service temporarily unavailable",
		}
	}
}

func localizedPublicAppError(status int, lang string) string {
	s := getLandingStrings(lang)
	switch status {
	case 404:
		return s.ErrNotFound
	case 403:
		return s.ErrPaused
	case 410:
		return s.ErrExpired
	default:
		return s.ErrUnavailable
	}
}
