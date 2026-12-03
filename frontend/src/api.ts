// Types mirror the Go API responses (backend/internal/binder, backend/internal/store).

export type CardSet = {
  id: string
  name: string
  series: string
  releaseDate: string | null
  printedTotal: number
  total: number
  logoUrl: string | null
  totalVariants: number
  ownedVariants: number
}

export type BinderItem = {
  variantId: number
  cardId: string
  localId: string
  name: string
  /** Printing key, e.g. "reverse-pokeball". */
  variant: string
  /** Printing name for people, e.g. "Poké Ball Reverse Holo". */
  variantLabel: string
  rarity?: string
  imageUrl?: string
  priceCents: number | null
  quantity: number
  wishlist: boolean
  owned: boolean
}

export type Currency = 'USD' | 'EUR'

/** Where prices come from: TCGplayer for the US, Cardmarket for Europe. */
export const PRICE_SOURCES: Record<Currency, { market: string; region: string; measure: string }> = {
  USD: { market: 'TCGplayer', region: 'US', measure: 'market price' },
  EUR: { market: 'Cardmarket', region: 'Europe', measure: '30-day average' },
}

export type BinderLayout = {
  currency: Currency
  priceSource: string
  pocketSize: 4 | 9 | 12
  total: number
  owned: number
  wishlist: number
  ownedValueCents: number
  missingValueCents: number
  pages: { number: number; slots: { position: number; item: BinderItem | null }[] }[]
}

export type User = { id: string; email: string }
export type Session = { token: string; expiresAt: string; user: User }

const API_URL = import.meta.env.VITE_API_URL ?? ''
const SESSION_KEY = 'binderdex.session'

export class ApiError extends Error {
  readonly status: number
  constructor(message: string, status: number) {
    super(message)
    this.status = status
  }
}

export function loadSession(): Session | null {
  try {
    const s = JSON.parse(localStorage.getItem(SESSION_KEY) ?? 'null') as Session | null
    return s && new Date(s.expiresAt) > new Date() ? s : null
  } catch {
    return null
  }
}

export function saveSession(s: Session | null) {
  if (s) localStorage.setItem(SESSION_KEY, JSON.stringify(s))
  else localStorage.removeItem(SESSION_KEY)
}

async function request(path: string, init: RequestInit = {}): Promise<Response> {
  const token = loadSession()?.token
  const headers = new Headers(init.headers)
  if (token) headers.set('Authorization', `Bearer ${token}`)
  if (init.body) headers.set('Content-Type', 'application/json')

  let res: Response
  try {
    res = await fetch(`${API_URL}${path}`, { ...init, headers })
  } catch {
    throw new ApiError("Can't reach the BinderDex server. Check that it's running and try again.", 0)
  }
  if (!res.ok) {
    const body = await res.json().catch(() => ({}))
    if (res.status === 401 && token) {
      // Session expired or revoked: drop it so the app falls back to signed out.
      saveSession(null)
      window.dispatchEvent(new Event('binderdex:signed-out'))
    }
    throw new ApiError(body.error ?? `Something went wrong (error ${res.status}). Please try again.`, res.status)
  }
  return res
}

const getJSON = <T>(path: string) => request(path).then((r) => r.json() as Promise<T>)

export const fetchSets = () => getJSON<{ sets: CardSet[] }>('/api/v1/sets').then((r) => r.sets)

export const fetchLayout = (setId: string, pocket: number, currency: Currency) =>
  getJSON<BinderLayout>(
    `/api/v1/sets/${encodeURIComponent(setId)}/layout?pocket=${pocket}&currency=${currency.toLowerCase()}`,
  )

/** Emails a one-time sign-in code. New addresses get an account when they verify. */
export const requestCode = (email: string) =>
  request('/api/v1/auth/code', { method: 'POST', body: JSON.stringify({ email }) }).then(() => undefined)

export const verifyCode = (email: string, code: string) =>
  request('/api/v1/auth/verify', { method: 'POST', body: JSON.stringify({ email, code }) }).then(
    (r) => r.json() as Promise<Session>,
  )

export const updateCollection = (variantId: number, quantity: number, wishlist: boolean) =>
  request(`/api/v1/collection/${variantId}`, {
    method: 'PUT',
    body: JSON.stringify({ quantity, wishlist }),
  }).then((r) => r.json() as Promise<{ variantId: number; quantity: number; wishlist: boolean }>)

/** Downloads the missing-cards CSV (fetched with the session, then saved). */
export async function downloadMissingCSV(setId: string, currency: Currency) {
  const res = await request(
    `/api/v1/sets/${encodeURIComponent(setId)}/missing.csv?currency=${currency.toLowerCase()}`,
  )
  const url = URL.createObjectURL(await res.blob())
  const a = Object.assign(document.createElement('a'), { href: url, download: `${setId}-missing.csv` })
  a.click()
  URL.revokeObjectURL(url)
}

/** The printing's name, left out for the plain "Normal" one. */
export const printingSuffix = (item: Pick<BinderItem, 'variant' | 'variantLabel'>) =>
  item.variant === 'normal' ? '' : item.variantLabel

/** "Exeggcute #001 Poké Ball Reverse Holo" — the normal printing has no suffix. */
export const describeCard = (item: Pick<BinderItem, 'name' | 'localId' | 'variant' | 'variantLabel'>) =>
  [item.name, `#${item.localId}`, printingSuffix(item)].filter(Boolean).join(' ')

/** Completion as a percentage that never rounds 2/422 down to 0% or 421/422 up to 100%. */
export function formatPercent(part: number, total: number) {
  if (!total) return '0%'
  const pct = (part / total) * 100
  if (part > 0 && pct < 1) return '<1%'
  if (part < total && pct > 99) return '>99%'
  return `${Math.round(pct)}%`
}

/** "$1,020.87" or "€1.020,87"-style amounts, in the browser's own number format. */
export const formatPrice = (cents: number, currency: Currency) =>
  (cents / 100).toLocaleString(undefined, { style: 'currency', currency })

const CURRENCY_KEY = 'binderdex.currency'

/** The price source picked last time; Europe-based browsers default to Cardmarket. */
export function loadCurrency(): Currency {
  const saved = localStorage.getItem(CURRENCY_KEY)
  if (saved === 'USD' || saved === 'EUR') return saved
  return Intl.DateTimeFormat().resolvedOptions().timeZone.startsWith('Europe/') ? 'EUR' : 'USD'
}

export const saveCurrency = (c: Currency) => localStorage.setItem(CURRENCY_KEY, c)
