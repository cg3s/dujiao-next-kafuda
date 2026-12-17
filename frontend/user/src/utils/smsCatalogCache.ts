export interface SmsServiceItem {
  service_code: string
  service_name: string
  featured_key?: string
  min_price: string
  currency: string
  total_stock: number
}

export interface SmsCountryOffer {
  country_code: string
  country_name: string
  sale_amount: string
  currency: string
  stock: number
}

export interface SmsServicesSnapshot {
  currency: string
  synced_at?: string | null
  items: SmsServiceItem[]
}

export interface SmsCountriesSnapshot {
  synced_at?: string | null
  items: SmsCountryOffer[]
}

interface CacheEnvelope<T> {
  data: T
  cachedAt: number
}

export interface CacheLookup<T> {
  data: T
  cachedAt: number
  isStale: boolean
}

export interface StorageLike {
  getItem(key: string): string | null
  setItem(key: string, value: string): void
  removeItem(key: string): void
}

export const SMS_CATALOG_SOFT_TTL_MS = 60_000
export const SMS_CATALOG_HARD_TTL_MS = 300_000
export const SMS_CATALOG_AUTO_REFRESH_MS = 120_000

const SERVICES_STORAGE_KEY = 'dj_sms_catalog_v1:services'
const COUNTRIES_STORAGE_PREFIX = 'dj_sms_catalog_v1:countries:'

const normalizeCode = (code: string): string => code.trim().toLowerCase()

const resolveDefaultStorage = (): StorageLike | null => {
  try {
    if (typeof window !== 'undefined' && window.sessionStorage) {
      return window.sessionStorage
    }
  } catch {
    // Ignore storage access errors in private browsing or restricted contexts.
  }
  return null
}

export interface SmsCatalogCacheOptions {
  softTtlMs?: number
  hardTtlMs?: number
  now?: () => number
  storage?: StorageLike | null
}

export function createSmsCatalogCache(options: SmsCatalogCacheOptions = {}) {
  const softTtlMs = options.softTtlMs ?? SMS_CATALOG_SOFT_TTL_MS
  const hardTtlMs = options.hardTtlMs ?? SMS_CATALOG_HARD_TTL_MS
  const nowFn = options.now ?? (() => Date.now())
  const getStorage = () => (options.storage !== undefined ? options.storage : resolveDefaultStorage())

  let servicesMem: CacheEnvelope<SmsServicesSnapshot> | null = null
  const countriesMem = new Map<string, CacheEnvelope<SmsCountriesSnapshot>>()
  let inFlightServices: Promise<SmsServicesSnapshot> | null = null
  const inFlightCountries = new Map<string, Promise<SmsCountriesSnapshot>>()

  const readStorage = <T>(key: string): CacheEnvelope<T> | null => {
    const storage = getStorage()
    if (!storage) return null
    try {
      const raw = storage.getItem(key)
      if (!raw) return null
      const parsed = JSON.parse(raw) as Partial<CacheEnvelope<T>>
      if (!parsed || typeof parsed.cachedAt !== 'number' || !parsed.data) return null
      return { data: parsed.data as T, cachedAt: parsed.cachedAt }
    } catch {
      return null
    }
  }

  const writeStorage = <T>(key: string, envelope: CacheEnvelope<T>) => {
    const storage = getStorage()
    if (!storage) return
    try {
      storage.setItem(key, JSON.stringify(envelope))
    } catch {
      // Non-fatal quota / privacy error.
    }
  }

  const removeStorage = (key: string) => {
    const storage = getStorage()
    if (!storage) return
    try {
      storage.removeItem(key)
    } catch {
      // Non-fatal
    }
  }

  const evaluate = <T>(env: CacheEnvelope<T> | null): CacheLookup<T> | null => {
    if (!env) return null
    const age = nowFn() - env.cachedAt
    if (age < 0 || age > hardTtlMs) return null
    return {
      data: env.data,
      cachedAt: env.cachedAt,
      isStale: age >= softTtlMs,
    }
  }

  const readServices = (): CacheLookup<SmsServicesSnapshot> | null => {
    const hit = evaluate(servicesMem)
    if (hit) return hit
    const fromStorage = readStorage<SmsServicesSnapshot>(SERVICES_STORAGE_KEY)
    const storageHit = evaluate(fromStorage)
    if (storageHit && fromStorage) {
      servicesMem = fromStorage
      return storageHit
    }
    return null
  }

  const writeServices = (data: SmsServicesSnapshot): SmsServicesSnapshot => {
    const env: CacheEnvelope<SmsServicesSnapshot> = { data, cachedAt: nowFn() }
    servicesMem = env
    writeStorage(SERVICES_STORAGE_KEY, env)
    return data
  }

  const readCountries = (serviceCode: string): CacheLookup<SmsCountriesSnapshot> | null => {
    const code = normalizeCode(serviceCode)
    if (!code) return null
    const hit = evaluate(countriesMem.get(code) ?? null)
    if (hit) return hit
    const fromStorage = readStorage<SmsCountriesSnapshot>(COUNTRIES_STORAGE_PREFIX + code)
    const storageHit = evaluate(fromStorage)
    if (storageHit && fromStorage) {
      countriesMem.set(code, fromStorage)
      return storageHit
    }
    return null
  }

  const writeCountries = (serviceCode: string, data: SmsCountriesSnapshot): SmsCountriesSnapshot => {
    const code = normalizeCode(serviceCode)
    if (!code) return data
    const env: CacheEnvelope<SmsCountriesSnapshot> = { data, cachedAt: nowFn() }
    countriesMem.set(code, env)
    writeStorage(COUNTRIES_STORAGE_PREFIX + code, env)
    return data
  }

  const fetchServices = async (
    loader: () => Promise<SmsServicesSnapshot>,
    opts: { force?: boolean } = {},
  ): Promise<SmsServicesSnapshot> => {
    if (!opts.force) {
      const cached = readServices()
      if (cached && !cached.isStale) {
        return cached.data
      }
    }
    if (inFlightServices) {
      return inFlightServices
    }
    const promise = loader()
      .then((data) => writeServices(data))
      .finally(() => {
        if (inFlightServices === promise) {
          inFlightServices = null
        }
      })
    inFlightServices = promise
    return promise
  }

  const fetchCountries = async (
    serviceCode: string,
    loader: (code: string) => Promise<SmsCountriesSnapshot>,
    opts: { force?: boolean } = {},
  ): Promise<SmsCountriesSnapshot> => {
    const code = normalizeCode(serviceCode)
    if (!code) return { items: [] }
    if (!opts.force) {
      const cached = readCountries(code)
      if (cached && !cached.isStale) {
        return cached.data
      }
    }
    const existing = inFlightCountries.get(code)
    if (existing) {
      return existing
    }
    const promise = loader(code)
      .then((data) => writeCountries(code, data))
      .finally(() => {
        if (inFlightCountries.get(code) === promise) {
          inFlightCountries.delete(code)
        }
      })
    inFlightCountries.set(code, promise)
    return promise
  }

  const clear = () => {
    servicesMem = null
    for (const code of countriesMem.keys()) {
      removeStorage(COUNTRIES_STORAGE_PREFIX + code)
    }
    countriesMem.clear()
    removeStorage(SERVICES_STORAGE_KEY)
  }

  return {
    readServices,
    writeServices,
    readCountries,
    writeCountries,
    fetchServices,
    fetchCountries,
    clear,
  }
}

export const smsCatalogCache = createSmsCatalogCache()
