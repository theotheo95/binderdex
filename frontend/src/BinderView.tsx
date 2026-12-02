import { useCallback, useEffect, useState, type ReactNode } from 'react'
import type { BinderLayout } from './api'

type Page = BinderLayout['pages'][number]
type Flip = { dir: 'next' | 'prev'; to: number } | null

const GRID: Record<number, string> = { 4: 'grid-cols-2', 9: 'grid-cols-3', 12: 'grid-cols-4' }

const VARIANT_LABELS: Record<string, string> = {
  normal: '',
  holo: 'Holo',
  reverse: 'Reverse',
  firstEdition: '1st Ed.',
  pokeball: 'Poké Ball',
  masterball: 'Master Ball',
  promo: 'Promo',
}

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

export default function BinderView({ layout }: { layout: BinderLayout }) {
  const [spread, setSpread] = useState(0)
  const [flip, setFlip] = useState<Flip>(null)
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
      if (e.target instanceof HTMLSelectElement || e.target instanceof HTMLInputElement) return
      if (e.key === 'ArrowRight') goTo(spread + 1)
      if (e.key === 'ArrowLeft') goTo(spread - 1)
      if (e.key === 'Home') goTo(0)
      if (e.key === 'End') goTo(total - 1)
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [goTo, spread, total])

  const [curLeft, curRight] = spreadPages(layout.pages, spread)
  const [toLeft, toRight] = flip ? spreadPages(layout.pages, flip.to) : [null, null]

  // While a page turns, the halves underneath already show the destination.
  const baseLeft = flip?.dir === 'prev' ? toLeft : curLeft
  const baseRight = flip?.dir === 'next' ? toRight : curRight

  const pct = layout.total ? Math.round((layout.owned / layout.total) * 100) : 0
  const [l, r] = spreadPages(layout.pages, flip?.to ?? spread)
  const label = [l, r].filter(Boolean).map((p) => p!.number).join('–')

  return (
    <div className="flex flex-col items-center gap-4">
      <p className="text-sm text-slate-400">
        {layout.owned} / {layout.total} printings collected ({pct}%) · {layout.pages.length} pages
      </p>

      <div className="binder">
        <div className="binder-half left">
          <PageFace page={baseLeft} pocketSize={layout.pocketSize} side="left" />
        </div>
        <div className="binder-spine" aria-hidden>
          {[0, 1, 2].map((i) => (
            <span key={i} className="binder-ring" />
          ))}
        </div>
        <div className="binder-half right">
          <PageFace page={baseRight} pocketSize={layout.pocketSize} side="right" />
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
                pocketSize={layout.pocketSize}
                side={flip.dir === 'next' ? 'right' : 'left'}
              />
            </div>
            <div className="flip-face back">
              <PageFace
                page={flip.dir === 'next' ? toLeft : toRight}
                pocketSize={layout.pocketSize}
                side={flip.dir === 'next' ? 'left' : 'right'}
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
        Page {label} of {layout.pages.length} · use ← → keys to turn pages
      </p>
    </div>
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

function PageFace({ page, pocketSize, side }: { page: Page | null; pocketSize: number; side: 'left' | 'right' }) {
  if (!page) {
    // Inside of the front or back cover.
    return <div className={`page cover ${side}`} />
  }
  return (
    <div className={`page ${side}`}>
      <div className={`grid h-full gap-2 ${GRID[pocketSize]}`}>
        {page.slots.map((slot) => (
          <div key={slot.position} className="pocket">
            {slot.item && (
              <>
                <img
                  src={slot.item.imageUrl}
                  alt={`${slot.item.name} #${slot.item.localId}`}
                  loading="lazy"
                  draggable={false}
                  className={slot.item.owned ? '' : 'missing'}
                />
                <span className="pocket-label">
                  #{slot.item.localId} {VARIANT_LABELS[slot.item.variant] ?? slot.item.variant}
                </span>
              </>
            )}
          </div>
        ))}
      </div>
      <span className="page-number">{page.number}</span>
    </div>
  )
}
