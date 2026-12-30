// country-state-city 打包后约 8.6MB(gzip 2.3MB)—— 是全世界城市数据。
// 之前是静态 import,于是这坨数据被并进斗篷规则页的 chunk:
// 只要打开一次斗篷页就得下 2.3MB,哪怕根本没用到地区/城市条件。
// 改成动态 import 后它独立成 chunk,只有真正展开地区/城市选择器时才加载。
type CSCModule = typeof import('country-state-city')

let cscPromise: Promise<CSCModule> | null = null

function loadCSC(): Promise<CSCModule> {
  // 只加载一次,后续复用同一个 promise
  if (!cscPromise) cscPromise = import('country-state-city')
  return cscPromise
}

/** 数据是否已经在内存里(调用方可据此决定要不要显示加载态) */
export function isRegionDataLoaded(): boolean {
  return cscPromise !== null
}

export interface RegionItem {
  code: string // ISO 3166-2 子代码,如 'CA' / '11'
  name: string // 英文官方名,e.g. "California" / "Beijing"
  countryCode: string
}

export interface CityItem {
  name: string // 英文城市名,e.g. "San Francisco" / "Beijing"
  countryCode: string
  stateCode: string
  latitude?: string
  longitude?: string
}

// 列出指定国家的所有州/省/地区
export async function getRegionsOfCountry(countryCode: string): Promise<RegionItem[]> {
  if (!countryCode) return []
  const { State } = await loadCSC()
  const states = State.getStatesOfCountry(countryCode) || []
  return states.map((s: any) => ({
    code: s.isoCode,
    name: s.name,
    countryCode,
  }))
}

// 列出指定国家+州下的所有城市
export async function getCitiesOfState(countryCode: string, stateCode: string): Promise<CityItem[]> {
  if (!countryCode || !stateCode) return []
  const { City } = await loadCSC()
  const cities = City.getCitiesOfState(countryCode, stateCode) || []
  return cities.map((c: any) => ({
    name: c.name,
    countryCode,
    stateCode,
    latitude: c.latitude,
    longitude: c.longitude,
  }))
}

// 一些国家没有 state 划分,但有城市数据 → 直接列出该国所有城市
export async function getCitiesOfCountry(countryCode: string): Promise<CityItem[]> {
  if (!countryCode) return []
  const { City } = await loadCSC()
  const cities = City.getCitiesOfCountry(countryCode) || []
  return cities.map((c: any) => ({
    name: c.name,
    countryCode,
    stateCode: c.stateCode || '',
    latitude: c.latitude,
    longitude: c.longitude,
  }))
}
