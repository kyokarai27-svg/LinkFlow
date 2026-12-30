import countries from 'i18n-iso-countries'
import zh from 'i18n-iso-countries/langs/zh.json'
import en from 'i18n-iso-countries/langs/en.json'

countries.registerLocale(zh)
countries.registerLocale(en)

export interface CountryItem {
  code: string // ISO 3166-1 alpha-2,如 'US' / 'CN'
  name: string // 当前 locale 下的名字
  flag: string // 国旗 emoji
}

// ISO 2-letter code → 国旗 emoji
// 原理:把字母换成 Regional Indicator Symbol(每个字母映射到 0x1F1E6 起始的码点)
export function flagEmoji(code: string): string {
  if (!code || code.length !== 2) return ''
  const upper = code.toUpperCase()
  const A = 0x1f1e6
  const cp1 = A + (upper.charCodeAt(0) - 'A'.charCodeAt(0))
  const cp2 = A + (upper.charCodeAt(1) - 'A'.charCodeAt(0))
  return String.fromCodePoint(cp1, cp2)
}

// 取指定 locale 下国家名(zh 或 en);未注册的语言回退到 en
export function countryName(code: string, locale: string = 'zh'): string {
  const lang = locale.startsWith('zh') ? 'zh' : 'en'
  return countries.getName(code, lang) || countries.getName(code, 'en') || code
}

// 列出所有国家(按当前 locale 名称排序)
export function getAllCountries(locale: string = 'zh'): CountryItem[] {
  const lang = locale.startsWith('zh') ? 'zh' : 'en'
  const all = countries.getNames(lang, { select: 'official' })
  const list: CountryItem[] = Object.entries(all).map(([code, name]) => ({
    code,
    name,
    flag: flagEmoji(code),
  }))
  list.sort((a, b) => a.name.localeCompare(b.name, lang === 'zh' ? 'zh-CN' : 'en'))
  return list
}
