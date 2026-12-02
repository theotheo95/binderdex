// Types mirror the Go API responses (backend/internal/binder, backend/internal/store).

export type CardSet = {
  id: string
  name: string
  series: string
  releaseDate: string | null
  printedTotal: number
  total: number
  logoUrl: string | null
}

export type BinderItem = {
  variantId: number
  cardId: string
  localId: string
  name: string
  variant: string
  imageUrl?: string
  owned: boolean
}

export type BinderLayout = {
  pocketSize: 4 | 9 | 12
  total: number
  owned: number
  pages: { number: number; slots: { position: number; item: BinderItem | null }[] }[]
}

const API_URL = import.meta.env.VITE_API_URL ?? ''

async function get<T>(path: string): Promise<T> {
  const res = await fetch(`${API_URL}${path}`)
  if (!res.ok) {
    const body = await res.json().catch(() => ({}))
    throw new Error(body.error ?? `Request failed (${res.status})`)
  }
  return res.json()
}

export const fetchSets = () => get<{ sets: CardSet[] }>('/api/v1/sets').then((r) => r.sets)

export const fetchLayout = (setId: string, pocket: number) =>
  get<BinderLayout>(`/api/v1/sets/${encodeURIComponent(setId)}/layout?pocket=${pocket}`)
