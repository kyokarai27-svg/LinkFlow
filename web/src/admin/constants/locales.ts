// 39-locale overseas single source of truth (strictly aligned with backend supportedLandingLocales & android-installer/assets/installer_i18n.json)

export interface LocaleItem {
  code: string
  country: string
  native: string
  rtl?: boolean
}

export interface LocaleGroup {
  region: string
  items: LocaleItem[]
}

export interface DialogPreviewCopy {
  forcedBadge: string
  newBadge: string
  defaultTitle: string
  defaultDesc: string
  whatsNew: string
  downloadingStatus: string
  readyStatus: string
  verifiedOk: string
  btnUpdate: string
  btnDownloading: string
  btnInstall: string
  btnLater: string
  forceNote: string
}

export const RTL_LOCALE_CODES = new Set(['ar', 'fa', 'he', 'ur'])

export const SUPPORTED_LOCALE_GROUPS: LocaleGroup[] = [
  {
    region: '东亚与东南亚',
    items: [
      { code: 'zh-TW', country: '中国香港/台湾', native: '繁體中文' },
      { code: 'ja', country: '日本', native: '日本語' },
      { code: 'ko', country: '韩国', native: '한국어' },
      { code: 'th', country: '泰国', native: 'ไทย' },
      { code: 'vi', country: '越南', native: 'Tiếng Việt' },
      { code: 'id', country: '印度尼西亚', native: 'Bahasa Indonesia' },
      { code: 'ms', country: '马来西亚/新加坡', native: 'Bahasa Melayu' },
      { code: 'tl', country: '菲律宾', native: 'Filipino' },
      { code: 'my', country: '缅甸', native: 'မြန်မာ' },
      { code: 'km', country: '柬埔寨', native: 'ភាសាខ្មែរ' },
      { code: 'lo', country: '老挝', native: 'ລາວ' },
    ],
  },
  {
    region: '欧美与拉美',
    items: [
      { code: 'en', country: '美国/英国/国际', native: 'English' },
      { code: 'es', country: '西班牙/拉美', native: 'Español' },
      { code: 'pt', country: '巴西/葡萄牙', native: 'Português' },
      { code: 'fr', country: '法国/法语区', native: 'Français' },
      { code: 'de', country: '德国/奥地利/瑞士', native: 'Deutsch' },
      { code: 'it', country: '意大利', native: 'Italiano' },
      { code: 'ru', country: '俄罗斯/独联体', native: 'Русский' },
      { code: 'uk', country: '乌克兰', native: 'Українська' },
      { code: 'pl', country: '波兰', native: 'Polski' },
      { code: 'nl', country: '荷兰/比利时', native: 'Nederlands' },
      { code: 'sv', country: '瑞典', native: 'Svenska' },
      { code: 'no', country: '挪威', native: 'Norsk' },
      { code: 'da', country: '丹麦', native: 'Dansk' },
      { code: 'fi', country: '芬兰', native: 'Suomi' },
      { code: 'cs', country: '捷克', native: 'Čeština' },
      { code: 'ro', country: '罗马尼亚', native: 'Română' },
      { code: 'hu', country: '匈牙利', native: 'Magyar' },
      { code: 'el', country: '希腊', native: 'Ελληνικά' },
    ],
  },
  {
    region: '中东、南亚、中亚与非洲',
    items: [
      { code: 'ar', country: '沙特/阿联酋/阿拉伯', native: 'العربية', rtl: true },
      { code: 'fa', country: '伊朗', native: 'فارسی', rtl: true },
      { code: 'he', country: '以色列', native: 'עברית', rtl: true },
      { code: 'ur', country: '巴基斯坦', native: 'اردو', rtl: true },
      { code: 'tr', country: '土耳其', native: 'Türkçe' },
      { code: 'hi', country: '印度(印地语)', native: 'हिन्दी' },
      { code: 'ta', country: '印度/斯里兰卡', native: 'தமிழ்' },
      { code: 'bn', country: '孟加拉国', native: 'বাংলা' },
      { code: 'kk', country: '哈萨克斯坦', native: 'Қазақша' },
      { code: 'sw', country: '肯尼亚/坦桑尼亚', native: 'Kiswahili' },
    ],
  },
]

export const SUPPORTED_LOCALE_OPTIONS = SUPPORTED_LOCALE_GROUPS.flatMap((g) =>
  g.items.map((item) => ({
    ...item,
    label: `${item.country} · ${item.native}${item.rtl ? ' (RTL)' : ''}`,
  })),
)

const LEGACY_LOCALE_ALIAS: Record<string, string> = {
  fil: 'tl',
  in: 'id',
  iw: 'he',
  nb: 'no',
  nn: 'no',
}

export function normalizeLocaleCode(raw: string): string {
  const s = (raw || '').trim()
  if (!s) return ''
  const lower = s.toLowerCase()
  if (lower in LEGACY_LOCALE_ALIAS) return LEGACY_LOCALE_ALIAS[lower]
  if (lower === 'zh-tw' || lower === 'zh-hk' || lower === 'zh-hant') return 'zh-TW'
  return s
}

const DEFAULT_EN_COPY: DialogPreviewCopy = {
  forcedBadge: 'Required Update',
  newBadge: 'New Release',
  defaultTitle: 'New Version Available',
  defaultDesc: 'Download and install the latest official release',
  whatsNew: "What's New",
  downloadingStatus: 'Downloading official package...',
  readyStatus: 'Download complete, tap below to install',
  verifiedOk: 'SHA-256 Verified ✓',
  btnUpdate: 'Update & Install Now',
  btnDownloading: 'Downloading',
  btnInstall: 'Install Official App',
  btnLater: 'Later',
  forceNote: 'This update is required to continue using the app',
}

export const DIALOG_PREVIEW_COPY: Record<string, DialogPreviewCopy> = {
  en: DEFAULT_EN_COPY,
  'zh-TW': {
    forcedBadge: '強制升級', newBadge: '最新版本', defaultTitle: '發現新版本', defaultDesc: '請下載並安裝最新正式版程式以獲得最佳體驗',
    whatsNew: '本次更新', downloadingStatus: '正在下載正式版安裝包...', readyStatus: '下載完成，請點擊安裝正式版', verifiedOk: 'SHA-256 已校驗 ✓',
    btnUpdate: '立即更新', btnDownloading: '正在下載', btnInstall: '立即安裝正式版', btnLater: '暫不更新', forceNote: '此為重要更新，需升級至最新版本後繼續使用',
  },
  ja: {
    forcedBadge: '必須更新', newBadge: '最新バージョン', defaultTitle: '新しいバージョン', defaultDesc: '最新の正式版をダウンロードしてインストールしてください',
    whatsNew: '更新内容', downloadingStatus: '正式版パッケージをダウンロード中...', readyStatus: 'ダウンロード完了。インストールを開始してください', verifiedOk: 'SHA-256 検証済 ✓',
    btnUpdate: '今すぐ更新してインストール', btnDownloading: 'ダウンロード中', btnInstall: '正式版をインストール', btnLater: '後で', forceNote: '続行するには最新バージョンへの更新が必要です',
  },
  ko: {
    forcedBadge: '필수 업데이트', newBadge: '최신 버전', defaultTitle: '새 버전 알림', defaultDesc: '최신 정식 버전을 다운로드하여 설치하세요',
    whatsNew: '업데이트 내용', downloadingStatus: '정식 버전 패키지 다운로드 중...', readyStatus: '다운로드 완료, 아래 버튼을 눌러 설치하세요', verifiedOk: 'SHA-256 검증 ✓',
    btnUpdate: '지금 업데이트 및 설치', btnDownloading: '다운로드 중', btnInstall: '지금 설치하기', btnLater: '나중에', forceNote: '계속 사용하려면 최신 버전으로 업데이트해야 합니다',
  },
  es: {
    forcedBadge: 'Actualización obligatoria', newBadge: 'Nueva versión', defaultTitle: 'Actualización disponible', defaultDesc: 'Descarga e instala la última versión oficial',
    whatsNew: 'Novedades', downloadingStatus: 'Descargando paquete oficial...', readyStatus: 'Descarga completa, pulsa para instalar', verifiedOk: 'SHA-256 verificado ✓',
    btnUpdate: 'Actualizar e instalar', btnDownloading: 'Descargando', btnInstall: 'Instalar ahora', btnLater: 'Más tarde', forceNote: 'Actualiza a la última versión para continuar',
  },
  pt: {
    forcedBadge: 'Atualização obrigatória', newBadge: 'Nova versão', defaultTitle: 'Nova versão disponível', defaultDesc: 'Baixe e instale a versão oficial mais recente',
    whatsNew: 'Novidades', downloadingStatus: 'Baixando pacote oficial...', readyStatus: 'Download concluído, toque para instalar', verifiedOk: 'SHA-256 verificado ✓',
    btnUpdate: 'Atualizar e instalar', btnDownloading: 'Baixando', btnInstall: 'Instalar agora', btnLater: 'Mais tarde', forceNote: 'Atualize para a versão mais recente para continuar',
  },
  fr: {
    forcedBadge: 'Mise à jour requise', newBadge: 'Nouvelle version', defaultTitle: 'Mise à jour disponible', defaultDesc: 'Téléchargez et installez la dernière version officielle',
    whatsNew: 'Nouveautés', downloadingStatus: 'Téléchargement en cours...', readyStatus: 'Téléchargement terminé, appuyez pour installer', verifiedOk: 'SHA-256 vérifié ✓',
    btnUpdate: 'Mettre à jour', btnDownloading: 'Téléchargement', btnInstall: 'Installer maintenant', btnLater: 'Plus tard', forceNote: 'Cette mise à jour est requise pour continuer',
  },
  de: {
    forcedBadge: 'Pflicht-Update', newBadge: 'Neue Version', defaultTitle: 'Update verfügbar', defaultDesc: 'Laden Sie die neueste offizielle Version herunter',
    whatsNew: 'Neuerungen', downloadingStatus: 'Offizielles Paket wird geladen...', readyStatus: 'Download fertig, zum Installieren tippen', verifiedOk: 'SHA-256 geprüft ✓',
    btnUpdate: 'Jetzt aktualisieren', btnDownloading: 'Lädt...', btnInstall: 'Jetzt installieren', btnLater: 'Später', forceNote: 'Zum Fortfahren ist dieses Update erforderlich',
  },
  it: {
    forcedBadge: 'Obbligatorio', newBadge: 'Nuova versione', defaultTitle: 'Nuovo aggiornamento', defaultDesc: "Scarica e installa l'ultima versione ufficiale",
    whatsNew: 'Novità', downloadingStatus: 'Download in corso...', readyStatus: 'Download completato, tocca per installare', verifiedOk: 'SHA-256 verificato ✓',
    btnUpdate: 'Aggiorna ora', btnDownloading: 'Download...', btnInstall: 'Installa ora', btnLater: 'Più tardi', forceNote: "Aggiorna all'ultima versione per continuare",
  },
  ru: {
    forcedBadge: 'Обязательное обновление', newBadge: 'Новая версия', defaultTitle: 'Доступно обновление', defaultDesc: 'Скачайте и установите последнюю официальную версию',
    whatsNew: 'Что нового', downloadingStatus: 'Загрузка официального пакета...', readyStatus: 'Загрузка завершена, нажмите для установки', verifiedOk: 'SHA-256 проверен ✓',
    btnUpdate: 'Обновить и установить', btnDownloading: 'Загрузка', btnInstall: 'Установить сейчас', btnLater: 'Позже', forceNote: 'Для продолжения необходимо установить обновление',
  },
  uk: {
    forcedBadge: "Обов'язкове оновлення", newBadge: 'Нова версія', defaultTitle: 'Доступне оновлення', defaultDesc: 'Завантажте та встановіть останню офіційну версію',
    whatsNew: 'Що нового', downloadingStatus: 'Завантаження офіційного пакета...', readyStatus: 'Завантажено, натисніть для встановлення', verifiedOk: 'SHA-256 перевірено ✓',
    btnUpdate: 'Оновити зараз', btnDownloading: 'Завантаження', btnInstall: 'Встановити зараз', btnLater: 'Пізніше', forceNote: 'Для продовження потрібно встановити оновлення',
  },
  pl: {
    forcedBadge: 'Wymagana aktualizacja', newBadge: 'Nowa wersja', defaultTitle: 'Dostępna aktualizacja', defaultDesc: 'Pobierz i zainstaluj najnowszą oficjalną wersję',
    whatsNew: 'Co nowego', downloadingStatus: 'Pobieranie pakietu...', readyStatus: 'Pobrano, dotknij aby zainstalować', verifiedOk: 'SHA-256 zweryfikowano ✓',
    btnUpdate: 'Aktualizuj teraz', btnDownloading: 'Pobieranie', btnInstall: 'Zainstaluj teraz', btnLater: 'Później', forceNote: 'Wymagana jest aktualizacja, aby kontynuować',
  },
  nl: {
    forcedBadge: 'Verplichte update', newBadge: 'Nieuwe versie', defaultTitle: 'Update beschikbaar', defaultDesc: 'Download en installeer de nieuwste officiële versie',
    whatsNew: 'Wat is nieuw', downloadingStatus: 'Pakket downloaden...', readyStatus: 'Download voltooid, tik om te installeren', verifiedOk: 'SHA-256 geverifieerd ✓',
    btnUpdate: 'Nu bijwerken', btnDownloading: 'Downloaden', btnInstall: 'Nu installeren', btnLater: 'Later', forceNote: 'Werk bij naar de nieuwste versie om door te gaan',
  },
  tr: {
    forcedBadge: 'Zorunlu Güncelleme', newBadge: 'Yeni Sürüm', defaultTitle: 'Yeni Sürüm Mevcut', defaultDesc: 'En son resmi sürümü indirin ve yükleyin',
    whatsNew: 'Yenilikler', downloadingStatus: 'Resmi paket indiriliyor...', readyStatus: 'İndirme tamamlandı, yüklemek için dokunun', verifiedOk: 'SHA-256 doğrulandı ✓',
    btnUpdate: 'Şimdi Güncelle', btnDownloading: 'İndiriliyor', btnInstall: 'Şimdi Yükle', btnLater: 'Sonra', forceNote: 'Devam etmek için en son sürüme güncellemeniz gerekir',
  },
  ar: {
    forcedBadge: 'تحديث إلزامي', newBadge: 'إصدار جديد', defaultTitle: 'يتوفر إصدار جديد', defaultDesc: 'قم بتنزيل وتثبيت أحدث إصدار رسمي',
    whatsNew: 'ما الجديد', downloadingStatus: 'جارٍ تنزيل الحزمة الرسمية...', readyStatus: 'اكتمل التنزيل، اضغط للتثبيت', verifiedOk: 'SHA-256 موثق ✓',
    btnUpdate: 'تحديث الآن', btnDownloading: 'جارٍ التنزيل', btnInstall: 'تثبيت الآن', btnLater: 'لاحقاً', forceNote: 'يجب التحديث إلى أحدث إصدار للمتابعة',
  },
  fa: {
    forcedBadge: 'به‌روزرسانی الزامی', newBadge: 'نسخه جدید', defaultTitle: 'به‌روزرسانی جدید موجود است', defaultDesc: 'جدیدترین نسخه رسمی را دانلود و نصب کنید',
    whatsNew: 'تغییرات نسخه', downloadingStatus: 'در حال دانلود بسته رسمی...', readyStatus: 'دانلود کامل شد، برای نصب لمس کنید', verifiedOk: 'SHA-256 تایید شده ✓',
    btnUpdate: 'به‌روزرسانی فوری', btnDownloading: 'در حال دانلود', btnInstall: 'نصب فوری', btnLater: 'بعداً', forceNote: 'برای ادامه استفاده باید به آخرین نسخه به‌روزرسانی کنید',
  },
  he: {
    forcedBadge: 'עדכון חובה', newBadge: 'גרסה חדשה', defaultTitle: 'גרסה חדשה זמינה', defaultDesc: 'הורד והתקן את הגרסה הרשמית העדכנית ביותר',
    whatsNew: 'מה חדש', downloadingStatus: 'מוריד את החבילה הרשמית...', readyStatus: 'ההורדה הושלמה, הקש להתקנה', verifiedOk: 'SHA-256 אומת ✓',
    btnUpdate: 'עדכן עכשיו', btnDownloading: 'מוריד...', btnInstall: 'התקן עכשיו', btnLater: 'מאוחר יותר', forceNote: 'יש לעדכן לגרסה האחרונה כדי להמשיך',
  },
  ur: {
    forcedBadge: 'لازمی اپ ڈیٹ', newBadge: 'نیا ورژن', defaultTitle: 'نیا ورژن دستیاب ہے', defaultDesc: 'تازہ ترین آفیشل ورژن ڈاؤن لوڈ اور انسٹال کریں',
    whatsNew: 'نیا کیا ہے', downloadingStatus: 'آفیشل پیکج ڈاؤن لوڈ ہو رہا ہے...', readyStatus: 'ڈاؤن لوڈ مکمل، انسٹال کرنے کے لیے ٹیپ کریں', verifiedOk: 'SHA-256 تصدیق شدہ ✓',
    btnUpdate: 'ابھی اپ ڈیٹ کریں', btnDownloading: 'ڈاؤن لوڈ ہو رہا ہے', btnInstall: 'ابھی انسٹال کریں', btnLater: 'بعد میں', forceNote: 'جاری رکھنے کے لیے تازہ ترین ورژن پر اپ ڈیٹ کرنا ضروری ہے',
  },
  th: {
    forcedBadge: 'จำเป็นต้องอัปเดต', newBadge: 'เวอร์ชันใหม่', defaultTitle: 'มีเวอร์ชันใหม่', defaultDesc: 'ดาวน์โหลดและติดตั้งเวอร์ชันทางการล่าสุด',
    whatsNew: 'รายละเอียดการอัปเดต', downloadingStatus: 'กำลังดาวน์โหลดแพ็กเกจ...', readyStatus: 'ดาวน์โหลดเสร็จสิ้น แตะเพื่อติดตั้ง', verifiedOk: 'ตรวจสอบ SHA-256 แล้ว ✓',
    btnUpdate: 'อัปเดตทันที', btnDownloading: 'กำลังดาวน์โหลด', btnInstall: 'ติดตั้งทันที', btnLater: 'ไว้ทีหลัง', forceNote: 'กรุณาอัปเดตเป็นเวอร์ชันล่าสุดเพื่อใช้งานต่อ',
  },
  vi: {
    forcedBadge: 'Bắt buộc cập nhật', newBadge: 'Phiên bản mới', defaultTitle: 'Có bản cập nhật mới', defaultDesc: 'Tải xuống và cài đặt phiên bản chính thức mới nhất',
    whatsNew: 'Nội dung cập nhật', downloadingStatus: 'Đang tải gói cài đặt...', readyStatus: 'Tải xong, nhấn để cài đặt ngay', verifiedOk: 'SHA-256 xác thực ✓',
    btnUpdate: 'Cập nhật và cài đặt ngay', btnDownloading: 'Đang tải', btnInstall: 'Cài đặt ngay', btnLater: 'Để sau', forceNote: 'Vui lòng cập nhật lên phiên bản mới nhất để tiếp tục',
  },
  id: {
    forcedBadge: 'Wajib Diperbarui', newBadge: 'Versi Baru', defaultTitle: 'Pembaruan Tersedia', defaultDesc: 'Unduh dan pasang versi resmi terbaru',
    whatsNew: 'Catatan Rilis', downloadingStatus: 'Mengunduh paket resmi...', readyStatus: 'Unduhan selesai, ketuk untuk memasang', verifiedOk: 'SHA-256 Terverifikasi ✓',
    btnUpdate: 'Perbarui Sekarang', btnDownloading: 'Mengunduh', btnInstall: 'Pasang Sekarang', btnLater: 'Nanti', forceNote: 'Perbarui ke versi terbaru untuk melanjutkan',
  },
  ms: {
    forcedBadge: 'Kemas Kini Wajib', newBadge: 'Versi Baharu', defaultTitle: 'Kemas Kini Tersedia', defaultDesc: 'Muat turun dan pasang versi rasmi terkini',
    whatsNew: 'Nota Keluaran', downloadingStatus: 'Memuat turun pakej rasmi...', readyStatus: 'Muat turun selesai, ketik untuk memasang', verifiedOk: 'SHA-256 Disahkan ✓',
    btnUpdate: 'Kemas Kini Sekarang', btnDownloading: 'Memuat turun', btnInstall: 'Pasang Sekarang', btnLater: 'Nanti', forceNote: 'Sila kemas kini ke versi terkini untuk meneruskan',
  },
  tl: {
    forcedBadge: 'Kinakailangang Update', newBadge: 'Bagong Bersyon', defaultTitle: 'May Bagong Update', defaultDesc: 'I-download at i-install ang pinakabagong opisyal na bersyon',
    whatsNew: 'Mga Bagong Update', downloadingStatus: 'Dina-download ang opisyal na package...', readyStatus: 'Tapos na ang download, pindutin para mag-install', verifiedOk: 'SHA-256 Na-verify ✓',
    btnUpdate: 'I-update Ngayon', btnDownloading: 'Nagda-download', btnInstall: 'I-install Ngayon', btnLater: 'Mamaya Na', forceNote: 'Kailangang mag-update upang makapagpatuloy',
  },
  hi: {
    forcedBadge: 'अनिवार्य अपडेट', newBadge: 'नया संस्करण', defaultTitle: 'नया अपडेट उपलब्ध है', defaultDesc: 'नवीनतम आधिकारिक संस्करण डाउनलोड और इंस्टॉल करें',
    whatsNew: 'नया क्या है', downloadingStatus: 'आधिकारिक पैकेज डाउनलोड हो रहा है...', readyStatus: 'डाउनलोड पूर्ण, इंस्टॉल करने के लिए टैप करें', verifiedOk: 'SHA-256 सत्यापित ✓',
    btnUpdate: 'अभी अपडेट करें', btnDownloading: 'डाउनलोड हो रहा है', btnInstall: 'अभी इंस्टॉल करें', btnLater: 'बाद में', forceNote: 'जारी रखने के लिए नवीनतम संस्करण में अपडेट करना आवश्यक है',
  },
  bn: {
    forcedBadge: 'আবশ্যক আপডেট', newBadge: 'নতুন সংস্করণ', defaultTitle: 'নতুন আপডেট উপলব্ধ', defaultDesc: 'সর্বশেষ অফিসিয়াল সংস্করণ ডাউনলোড এবং ইনস্টল করুন',
    whatsNew: 'নতুন কী আছে', downloadingStatus: 'প্যাকেজ ডাউনলোড হচ্ছে...', readyStatus: 'ডাউনলোড সম্পূর্ণ, ইনস্টল করতে ট্যাপ করুন', verifiedOk: 'SHA-256 যাচাইকৃত ✓',
    btnUpdate: 'এখনই আপডেট করুন', btnDownloading: 'ডাউনলোড হচ্ছে', btnInstall: 'এখনই ইনস্টল করুন', btnLater: 'পরে', forceNote: 'চালিয়ে যেতে সর্বশেষ সংস্করণে আপডেট করতে হবে',
  },
  ta: {
    forcedBadge: 'அவசிய புதுப்பிப்பு', newBadge: 'புதிய பதிப்பு', defaultTitle: 'புதிய பதிப்பு உள்ளது', defaultDesc: 'சமீபத்திய அதிகாரப்பூர்வ பதிப்பை பதிவிறக்கி நிறுவவும்',
    whatsNew: 'புதிய மாற்றங்கள்', downloadingStatus: 'அதிகாரப்பூர்வ தொகுப்பு பதிவிறக்கம்...', readyStatus: 'பதிவிறக்கம் முடிந்தது, நிறுவ தட்டவும்', verifiedOk: 'SHA-256 சரிபார்க்கப்பட்டது ✓',
    btnUpdate: 'இப்போது புதுப்பி', btnDownloading: 'பதிவிறக்கம்', btnInstall: 'இப்போது நிறுவு', btnLater: 'பின்னர்', forceNote: 'தொடர சமீபத்திய பதிப்பிற்கு புதுப்பிக்கவும்',
  },
  my: {
    forcedBadge: 'မဖြစ်မနေ အပ်ဒိတ်', newBadge: 'ဗားရှင်းအသစ်', defaultTitle: 'ဗားရှင်းအသစ် ရရှိနိုင်ပါပြီ', defaultDesc: 'နောက်ဆုံးထွက် တရားဝင်ဗားရှင်းကို ဒေါင်းလုဒ်လုပ်၍ ထည့်သွင်းပါ',
    whatsNew: 'အသစ်ပါဝင်ချက်များ', downloadingStatus: 'တရားဝင်ပက်ကေ့ချ် ဒေါင်းလုဒ်ဆွဲနေသည်...', readyStatus: 'ဒေါင်းလုဒ်ပြီးဆုံးပြီ၊ ထည့်သွင်းရန် နှိပ်ပါ', verifiedOk: 'SHA-256 စစ်ဆေးပြီး ✓',
    btnUpdate: 'ယခု အပ်ဒိတ်လုပ်မည်', btnDownloading: 'ဒေါင်းလုဒ်နေသည်', btnInstall: 'ယခု ထည့်သွင်းမည်', btnLater: 'နောက်မှ', forceNote: 'ဆက်လက်အသုံးပြုရန် နောက်ဆုံးဗားရှင်းသို့ အပ်ဒိတ်လုပ်ရန် လိုအပ်ပါသည်',
  },
  km: {
    forcedBadge: 'ចាំបាច់ត្រូវធ្វើបច្ចុប្បន្នភាព', newBadge: 'កំណែថ្មី', defaultTitle: 'មានកំណែថ្មីហើយ', defaultDesc: 'សូមទាញយក និងដំឡើងកំណែផ្លូវការចុងក្រោយបំផុត',
    whatsNew: 'កំណត់ត្រាកំណែ', downloadingStatus: 'កំពុងទាញយកកញ្ចប់ផ្លូវការ...', readyStatus: 'ទាញយករួចរាល់ ចុចដើម្បីដំឡើង', verifiedOk: 'បានផ្ទៀងផ្ទាត់ SHA-256 ✓',
    btnUpdate: 'ធ្វើបច្ចុប្បន្នភាពឥឡូវ', btnDownloading: 'កំពុងទាញយក', btnInstall: 'ដំឡើងឥឡូវនេះ', btnLater: 'ពេលក្រោយ', forceNote: 'សូមធ្វើបច្ចុប្បន្នភាពទៅកំណែចុងក្រោយដើម្បីបន្តប្រើប្រាស់',
  },
  lo: {
    forcedBadge: 'ຈຳເປັນຕ້ອງອັບເດດ', newBadge: 'ເວີຊັນໃໝ່', defaultTitle: 'ມີເວີຊັນໃໝ່ແລ້ວ', defaultDesc: 'ດາວໂຫຼດ ແລະ ຕິດຕັ້ງເວີຊັນທາງການຫຼ້າສຸດ',
    whatsNew: 'ລາຍລະອຽດການອັບເດດ', downloadingStatus: 'ກຳລັງດາວໂຫຼດແພັກເກັດ...', readyStatus: 'ດາວໂຫຼດສຳເລັດ, ກົດເພື່ອຕິດຕັ້ງ', verifiedOk: 'ກວດສອບ SHA-256 ແລ້ວ ✓',
    btnUpdate: 'ອັບເດດດຽວນີ້', btnDownloading: 'ກຳລັງດາວໂຫຼດ', btnInstall: 'ຕິດຕັ້ງດຽວນີ້', btnLater: 'ພາຍຫຼັງ', forceNote: 'ກະລຸນາອັບເດດເປັນເວີຊັນຫຼ້າສຸດເພື່ອໃຊ້ງານຕໍ່',
  },
  sv: {
    forcedBadge: 'Obligatorisk uppdatering', newBadge: 'Ny version', defaultTitle: 'Ny version tillgänglig', defaultDesc: 'Ladda ner och installera den senaste officiella versionen',
    whatsNew: 'Nyheter', downloadingStatus: 'Laddar ner officiellt paket...', readyStatus: 'Nedladdning klar, tryck för att installera', verifiedOk: 'SHA-256 verifierad ✓',
    btnUpdate: 'Uppdatera nu', btnDownloading: 'Laddar ner', btnInstall: 'Installera nu', btnLater: 'Senare', forceNote: 'Du måste uppdatera till senaste versionen för att fortsätta',
  },
  no: {
    forcedBadge: 'Påkrevd oppdatering', newBadge: 'Ny versjon', defaultTitle: 'Ny versjon tilgjengelig', defaultDesc: 'Last ned og installer den nyeste offisielle versjonen',
    whatsNew: 'Hva er nytt', downloadingStatus: 'Laster ned offisiell pakke...', readyStatus: 'Nedlasting fullført, trykk for å installere', verifiedOk: 'SHA-256 verifisert ✓',
    btnUpdate: 'Oppdater nå', btnDownloading: 'Laster ned', btnInstall: 'Installer nå', btnLater: 'Senere', forceNote: 'Oppdater til nyeste versjon for å fortsette',
  },
  da: {
    forcedBadge: 'Påkrævet opdatering', newBadge: 'Ny version', defaultTitle: 'Ny version tilgængelig', defaultDesc: 'Download og installer den nyeste officielle version',
    whatsNew: 'Nyheder', downloadingStatus: 'Downloader officiel pakke...', readyStatus: 'Download færdig, tryk for at installere', verifiedOk: 'SHA-256 bekræftet ✓',
    btnUpdate: 'Opdater nu', btnDownloading: 'Downloader', btnInstall: 'Installer nu', btnLater: 'Senere', forceNote: 'Opdater til den nyeste version for at fortsætte',
  },
  fi: {
    forcedBadge: 'Pakollinen päivitys', newBadge: 'Uusi versio', defaultTitle: 'Uusi versio saatavilla', defaultDesc: 'Lataa ja asenna uusin virallinen versio',
    whatsNew: 'Julkaisutiedot', downloadingStatus: 'Ladataan virallista pakettia...', readyStatus: 'Lataus valmis, napauta asentaaksesi', verifiedOk: 'SHA-256 vahvistettu ✓',
    btnUpdate: 'Päivitä nyt', btnDownloading: 'Ladataan', btnInstall: 'Asenna nyt', btnLater: 'Myöhemmin', forceNote: 'Jatka päivittämällä uusimpaan versioon',
  },
  cs: {
    forcedBadge: 'Povinná aktualizace', newBadge: 'Nová verze', defaultTitle: 'Dostupná aktualizace', defaultDesc: 'Stáhněte a nainstalujte nejnovější oficiální verzi',
    whatsNew: 'Co je nového', downloadingStatus: 'Stahování oficiálního balíčku...', readyStatus: 'Staženo, klepněte pro instalaci', verifiedOk: 'SHA-256 ověřeno ✓',
    btnUpdate: 'Aktualizovat nyní', btnDownloading: 'Stahování', btnInstall: 'Instalovat nyní', btnLater: 'Později', forceNote: 'Pro pokračování je nutná aktualizace na nejnovější verzi',
  },
  ro: {
    forcedBadge: 'Actualizare obligatorie', newBadge: 'Versiune nouă', defaultTitle: 'Actualizare disponibilă', defaultDesc: 'Descarcă și instalează cea mai recentă versiune oficială',
    whatsNew: 'Noutăți', downloadingStatus: 'Se descarcă pachetul oficial...', readyStatus: 'Descărcare finalizată, apasă pentru instalare', verifiedOk: 'SHA-256 verificat ✓',
    btnUpdate: 'Actualizează acum', btnDownloading: 'Se descarcă', btnInstall: 'Instalează acum', btnLater: 'Mai târziu', forceNote: 'Actualizează la cea mai recentă versiune pentru a continua',
  },
  hu: {
    forcedBadge: 'Kötelező frissítés', newBadge: 'Új verzió', defaultTitle: 'Új frissítés érhető el', defaultDesc: 'Töltse le és telepítse a legújabb hivatalos verziót',
    whatsNew: 'Újdonságok', downloadingStatus: 'Hivatalos csomag letöltése...', readyStatus: 'Letöltés kész, koppintson a telepítéshez', verifiedOk: 'SHA-256 ellenőrizve ✓',
    btnUpdate: 'Frissítés most', btnDownloading: 'Letöltés', btnInstall: 'Telepítés most', btnLater: 'Később', forceNote: 'A folytatáshoz frissítsen a legújabb verzióra',
  },
  el: {
    forcedBadge: 'Υποχρεωτική ενημέρωση', newBadge: 'Νέα έκδοση', defaultTitle: 'Νέα έκδοση διαθέσιμη', defaultDesc: 'Κατεβάστε και εγκαταστήστε την πιο πρόσφατη επίσημη έκδοση',
    whatsNew: 'Τι νέο υπάρχει', downloadingStatus: 'Λήψη επίσημου πακέτου...', readyStatus: 'Η λήψη ολοκληρώθηκε, πατήστε για εγκατάσταση', verifiedOk: 'Επαληθεύτηκε SHA-256 ✓',
    btnUpdate: 'Ενημέρωση τώρα', btnDownloading: 'Λήψη...', btnInstall: 'Εγκατάσταση τώρα', btnLater: 'Αργότερα', forceNote: 'Απαιτείται ενημέρωση στην τελευταία έκδοση για συνέχεια',
  },
  kk: {
    forcedBadge: 'Міндетті жаңарту', newBadge: 'Жаңа нұсқа', defaultTitle: 'Жаңа нұсқа қолжетімді', defaultDesc: 'Соңғы ресми нұсқаны жүктеп алып орнатыңыз',
    whatsNew: 'Жаңартулар', downloadingStatus: 'Ресми пакет жүктелуде...', readyStatus: 'Жүктеу аяқталды, орнату үшін түртіңіз', verifiedOk: 'SHA-256 расталды ✓',
    btnUpdate: 'Қазір жаңарту', btnDownloading: 'Жүктелуде', btnInstall: 'Қазір орнату', btnLater: 'Кейінірек', forceNote: 'Жалғастыру үшін соңғы нұсқаға жаңарту қажет',
  },
  sw: {
    forcedBadge: 'Sasisho la Lazima', newBadge: 'Toleo Jipya', defaultTitle: 'Toleo Jipya Linapatikana', defaultDesc: 'Pakua na usakinishe toleo rasmi la hivi karibuni',
    whatsNew: 'Mabadiliko Mapya', downloadingStatus: 'Inapakua kifurushi rasmi...', readyStatus: 'Upakuaji umekamilika, gusa kusakinisha', verifiedOk: 'SHA-256 Imethibitishwa ✓',
    btnUpdate: 'Sasisha Sasa', btnDownloading: 'Inapakua', btnInstall: 'Sakinisha Sasa', btnLater: 'Baadaye', forceNote: 'Sasisha hadi toleo la hivi karibuni ili kuendelea',
  },
}

export function getDialogPreviewCopy(lang: string): DialogPreviewCopy {
  const norm = normalizeLocaleCode(lang)
  return DIALOG_PREVIEW_COPY[norm] || DIALOG_PREVIEW_COPY[norm.split('-')[0]] || DEFAULT_EN_COPY
}
