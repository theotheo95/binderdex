import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react'
import {
  describeCard,
  formatPercent,
  formatPrice,
  PRICE_SOURCES,
  printingSuffix,
  type BinderItem,
  type BinderLayout,
  type Currency,
} from './api'
import type { CollectionChange } from './collection'

type Page = BinderLayout['pages'][number]
type Flip = { dir: 'next' | 'prev'; to: number } | null
export type Filter = 'all' | 'missing' | 'wishlist'

const GRID: Record<number, string> = { 4: 'grid-cols-2', 9: 'grid-cols-3', 12: 'grid-cols-4' }

/**
 * A binder opens like a book: the first page sits alone on the right
 * (the inside of the front cover is on the left), then pages pair up as
 * 2–3, 4–5, ... until the last page.
 */
function spreadPages(pages: Page[], spread: number): [Page | null, Page | null] {
  if (spread === 0) return [null, pages[0] ?? null]
  return [pages[2 * spread - 1] ?? null, pages[2 * spread] ?? null]
}

const spreadCount = (pageCount: number) => Math.floor(pageCount / 2) + 1
const spreadOfPage = (pageNumber: number) => Math.floor(pageNumber / 2)

type Props = {
  layout: BinderLayout
  signedIn: boolean
  onChange: (item: BinderItem, change: CollectionChange) => void
  onRequireSignIn: () => void
}

export default function BinderView({ layout, signedIn, onChange, onRequireSignIn }: Props) {
  const [spread, setSpread] = useState(0)
  const [flip, setFlip] = useState<Flip>(null)
  const [filter, setFilter] = useState<Filter>('all')
  const [query, setQuery] = useState('')
  const [matchIndex, setMatchIndex] = useState(0)
  const [flash, setFlash] = useState<number | null>(null)
  const total = spreadCount(layout.pages.length)

  const goTo = useCallback(
    (to: number) => {
      if (flip || to === spread || to < 0 || to >= total) return
      setFlip({ dir: to > spread ? 'next' : 'prev', to })
    },
    [flip, spread, total],
  )

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const t = e.target
      if (t instanceof HTMLSelectElement || t instanceof HTMLInputElement || t instanceof HTMLTextAreaElement) return
      if (e.key === 'ArrowRight') goTo(spread + 1)
      if (e.key === 'ArrowLeft') goTo(spread - 1)
      if (e.key === 'Home') goTo(0)
      if (e.key === 'End') goTo(total - 1)
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [goTo, spread, total])

  // Card search: by name or number, e.g. "pikachu" or "#025".
  const matches = useMemo(() => {
    const q = query.trim().toLowerCase().replace(/^#/, '')
    if (!q) return []
    const out: { page: number; item: BinderItem }[] = []
    for (const page of layout.pages) {
      for (const { item } of page.slots) {
        if (item && (item.name.toLowerCase().includes(q) || item.localId.toLowerCase() === q.padStart(3, '0') || item.localId.toLowerCase() === q)) {
          out.push({ page: page.number, item })
        }
      }
    }
    return out
  }, [query, layout.pages])

  const showMatch = (i: number) => {
    const m = matches[i]
    if (!m) return
    setMatchIndex(i)
    const target = spreadOfPage(m.page)
    if (target !== spread) goTo(target)
    setFlash(m.item.variantId)
    window.setTimeout(() => setFlash((v) => (v === m.item.variantId ? null : v)), 2000)
  }

  const [curLeft, curRight] = spreadPages(layout.pages, spread)
  const [toLeft, toRight] = flip ? spreadPages(layout.pages, flip.to) : [null, null]
  const baseLeft = flip?.dir === 'prev' ? toLeft : curLeft
  const baseRight = flip?.dir === 'next' ? toRight : curRight

  const [l, r] = spreadPages(layout.pages, flip?.to ?? spread)
  const shown = [l, r].filter(Boolean).map((p) => p!.number)
  const pageLabel = `${shown.length > 1 ? 'Pages' : 'Page'} ${shown.join('–')} of ${layout.pages.length}`

  const pocketProps = {
    pocketSize: layout.pocketSize,
    currency: layout.currency,
    filter,
    flash,
    signedIn,
    onChange,
    onRequireSignIn,
  }

  return (
    <div className="flex flex-col items-center gap-4">
      <Stats layout={layout} signedIn={signedIn} />

      <div className="flex w-full flex-wrap items-center justify-center gap-3 text-sm">
        <form
          className="flex items-center gap-2"
          onSubmit={(e) => {
            e.preventDefault()
            showMatch(matches.length ? (matchIndex + 1) % matches.length : 0)
          }}
        >
          <input
            type="search"
            placeholder="Find a card by name or number"
            value={query}
            onChange={(e) => {
              setQuery(e.target.value)
              setMatchIndex(-1)
            }}
            className="w-64 rounded bg-slate-800 px-3 py-1.5"
            aria-label="Find a card"
          />
          {query && (
            <span className="text-xs text-slate-400">
              {matches.length === 0
                ? 'No cards found'
                : matchIndex < 0
                  ? `${matches.length} found · press Enter to go to ${matches.length === 1 ? 'it' : 'the first'}`
                  : `${matchIndex + 1} of ${matches.length} · Enter for next`}
            </span>
          )}
        </form>
        <div className="flex items-center gap-1" role="group" aria-label="Highlight">
          <span className="mr-1 text-slate-400">Highlight:</span>
          {(['all', 'missing', 'wishlist'] as const).map((f) => (
            <button
              key={f}
              onClick={() => setFilter(f)}
              aria-pressed={filter === f}
              className={`rounded px-3 py-1.5 capitalize ${filter === f ? 'bg-amber-500 text-slate-950' : 'bg-slate-800 hover:bg-slate-700'}`}
            >
              {f}
            </button>
          ))}
        </div>
      </div>

      <div className="binder">
        <div className="binder-half left">
          <PageFace page={baseLeft} side="left" {...pocketProps} />
        </div>
        <div className="binder-spine" aria-hidden>
          {[0, 1, 2].map((i) => (
            <span key={i} className="binder-ring" />
          ))}
        </div>
        <div className="binder-half right">
          <PageFace page={baseRight} side="right" {...pocketProps} />
        </div>

        {flip && (
          <div
            className={`binder-flipper ${flip.dir}`}
            onAnimationEnd={() => {
              setSpread(flip.to)
              setFlip(null)
            }}
          >
            <div className="flip-face front">
              <PageFace
                page={flip.dir === 'next' ? curRight : curLeft}
                side={flip.dir === 'next' ? 'right' : 'left'}
                {...pocketProps}
                readOnly
              />
            </div>
            <div className="flip-face back">
              <PageFace
                page={flip.dir === 'next' ? toLeft : toRight}
                side={flip.dir === 'next' ? 'left' : 'right'}
                {...pocketProps}
                readOnly
              />
            </div>
          </div>
        )}
      </div>

      <nav className="flex items-center gap-3 text-sm" aria-label="Binder pages">
        <NavButton onClick={() => goTo(0)} disabled={spread === 0} label="First spread">
          «
        </NavButton>
        <NavButton onClick={() => goTo(spread - 1)} disabled={spread === 0} label="Previous page">
          ‹ Prev
        </NavButton>
        <input
          type="range"
          min={0}
          max={total - 1}
          value={flip?.to ?? spread}
          onChange={(e) => goTo(Number(e.target.value))}
          aria-label="Jump to page"
          className="w-48 accent-amber-500"
        />
        <NavButton onClick={() => goTo(spread + 1)} disabled={spread === total - 1} label="Next page">
          Next ›
        </NavButton>
        <NavButton onClick={() => goTo(total - 1)} disabled={spread === total - 1} label="Last spread">
          »
        </NavButton>
      </nav>
      <p className="text-xs text-slate-500">
        {pageLabel} · Use ← → to turn pages ·{' '}
        {signedIn
          ? 'Click a card to mark it as owned. Hover over it to add it to your wishlist (♥).'
          : 'Sign in to track which cards you own.'}
      </p>
    </div>
  )
}

function Stats({ layout, signedIn }: { layout: BinderLayout; signedIn: boolean }) {
  const pct = layout.total ? (layout.owned / layout.total) * 100 : 0
  const money = (cents: number) => formatPrice(cents, layout.currency)
  const source = (
    <span className="text-xs text-slate-500">Prices: {PRICE_SOURCES[layout.currency].market} {PRICE_SOURCES[layout.currency].measure}</span>
  )
  if (!signedIn) {
    return (
      <div className="flex flex-wrap justify-center gap-x-6 gap-y-1 text-sm">
        <Stat label="Cards in master set" value={String(layout.total)} />
        <Stat label="Cost of the full set" value={money(layout.missingValueCents)} />
        {source}
      </div>
    )
  }
  return (
    <div className="flex w-full max-w-3xl flex-col gap-2">
      <div className="flex flex-wrap justify-center gap-x-6 gap-y-1 text-sm">
        <Stat label="Collected" value={`${layout.owned} of ${layout.total} (${formatPercent(layout.owned, layout.total)})`} />
        <Stat label="Collection value" value={money(layout.ownedValueCents)} />
        <Stat label="Cost to complete" value={money(layout.missingValueCents)} />
        <Stat label="On wishlist" value={String(layout.wishlist)} />
        {source}
      </div>
      <div
        className="h-1.5 overflow-hidden rounded bg-slate-800"
        role="progressbar"
        aria-label="Set completion"
        aria-valuenow={Math.round(pct)}
        aria-valuemin={0}
        aria-valuemax={100}
      >
        <div className="h-full bg-amber-500 transition-all" style={{ width: `${pct}%` }} />
      </div>
    </div>
  )
}

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <span>
      <span className="text-slate-500">{label}: </span>
      <span className="font-medium">{value}</span>
    </span>
  )
}

function NavButton(props: { onClick: () => void; disabled: boolean; label: string; children: ReactNode }) {
  return (
    <button
      onClick={props.onClick}
      disabled={props.disabled}
      aria-label={props.label}
      className="rounded bg-slate-800 px-3 py-1.5 hover:bg-slate-700 disabled:opacity-30"
    >
      {props.children}
    </button>
  )
}

type PageFaceProps = {
  page: Page | null
  side: 'left' | 'right'
  pocketSize: number
  currency: Currency
  filter: Filter
  flash: number | null
  signedIn: boolean
  readOnly?: boolean
  onChange: (item: BinderItem, change: CollectionChange) => void
  onRequireSignIn: () => void
}

function PageFace({ page, side, pocketSize, ...rest }: PageFaceProps) {
  if (!page) {
    // Inside of the front or back cover.
    return <div className={`page cover ${side}`} />
  }
  return (
    <div className={`page ${side}`}>
      <div className={`grid h-full gap-2 ${GRID[pocketSize]}`}>
        {page.slots.map((slot) => (
          <div key={slot.position} className="pocket">
            {slot.item && <Pocket item={slot.item} {...rest} />}
          </div>
        ))}
      </div>
      <span className="page-number">{page.number}</span>
    </div>
  )
}

function Pocket({
  item,
  currency,
  filter,
  flash,
  signedIn,
  readOnly,
  onChange,
  onRequireSignIn,
}: Omit<PageFaceProps, 'page' | 'side' | 'pocketSize'> & { item: BinderItem }) {
  const dimmed = (filter === 'missing' && item.owned) || (filter === 'wishlist' && !item.wishlist)
  // Pockets are narrow: "Poké Ball Reverse Holo" shows as "Poké Ball" (the
  // full name is in the tooltip and the accessible label).
  const variant = printingSuffix(item).replace(/^Reverse Holo/, 'Reverse').replace(/ Reverse Holo/, '')
  const price = item.priceCents != null ? formatPrice(item.priceCents, currency) : null
  const card = describeCard(item)

  const toggleOwned = () => {
    if (readOnly) return
    if (!signedIn) return onRequireSignIn()
    // Owning a card takes it off the wishlist.
    onChange(item, item.owned ? { quantity: 0, wishlist: item.wishlist } : { quantity: 1, wishlist: false })
  }
  const toggleWishlist = () => {
    if (!signedIn) return onRequireSignIn()
    onChange(item, { quantity: item.quantity, wishlist: !item.wishlist })
  }

  return (
    <div className={`pocket-card ${dimmed ? 'dimmed' : ''} ${flash === item.variantId ? 'flash' : ''}`}>
      <button
        type="button"
        onClick={toggleOwned}
        disabled={readOnly}
        className="pocket-hit"
        aria-pressed={item.owned}
        aria-label={[card, item.owned ? 'owned' : 'missing', price].filter(Boolean).join(', ')}
        title={[card, item.rarity, price ?? 'No price yet'].filter(Boolean).join(' · ')}
      >
        <img
          src={item.imageUrl}
          alt=""
          loading="lazy"
          draggable={false}
          className={item.owned ? '' : 'missing'}
        />
      </button>
      {!readOnly && (
        <div className="pocket-actions">
          <button
            type="button"
            onClick={toggleWishlist}
            aria-pressed={item.wishlist}
            aria-label={`${item.wishlist ? 'Remove' : 'Add'} ${card} ${item.wishlist ? 'from' : 'to'} wishlist`}
            title={item.wishlist ? 'Remove from wishlist' : 'Add to wishlist'}
            className={`pocket-heart ${item.wishlist ? 'on' : ''}`}
          >
            ♥
          </button>
          {item.owned && (
            <span className="pocket-qty">
              <button
                type="button"
                aria-label={item.quantity === 1 ? `Remove ${card} from collection` : `One fewer copy of ${card}`}
                onClick={() => onChange(item, { quantity: item.quantity - 1, wishlist: item.wishlist })}
              >
                −
              </button>
              ×{item.quantity}
              <button
                type="button"
                aria-label={`One more copy of ${card}`}
                onClick={() => onChange(item, { quantity: Math.min(item.quantity + 1, 999), wishlist: item.wishlist })}
              >
                +
              </button>
            </span>
          )}
        </div>
      )}
      {item.wishlist && <span className="pocket-wish-badge" aria-hidden>♥</span>}
      <span className="pocket-label">
        <span>
          #{item.localId} {variant}
        </span>
        {price && <span className="text-amber-300/80">{price}</span>}
      </span>
    </div>
  )
}
