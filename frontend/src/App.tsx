import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { fetchLayout, fetchSets, type BinderLayout } from './api'

const POCKET_SIZES = [4, 9, 12] as const
const GRID_COLS: Record<number, string> = { 4: 'grid-cols-2', 9: 'grid-cols-3', 12: 'grid-cols-4' }

const VARIANT_LABELS: Record<string, string> = {
  normal: '',
  holo: 'Holo',
  reverse: 'Reverse',
  firstEdition: '1st Ed.',
  pokeball: 'Poké Ball',
  masterball: 'Master Ball',
  promo: 'Promo',
}

export default function App() {
  const [setId, setSetId] = useState<string>('')
  const [pocket, setPocket] = useState<number>(9)

  const sets = useQuery({ queryKey: ['sets'], queryFn: fetchSets })
  const layout = useQuery({
    queryKey: ['layout', setId, pocket],
    queryFn: () => fetchLayout(setId, pocket),
    enabled: setId !== '',
  })

  return (
    <div className="mx-auto max-w-6xl p-6">
      <header className="mb-6 flex flex-wrap items-end gap-4">
        <h1 className="mr-auto text-2xl font-bold">BinderDex</h1>

        <label className="flex flex-col text-sm">
          Set
          <select
            className="mt-1 rounded bg-slate-800 px-3 py-2"
            value={setId}
            onChange={(e) => setSetId(e.target.value)}
          >
            <option value="">Choose a set…</option>
            {sets.data?.map((s) => (
              <option key={s.id} value={s.id}>
                {s.name} ({s.series})
              </option>
            ))}
          </select>
        </label>

        <fieldset className="flex flex-col text-sm">
          <legend>Pockets per page</legend>
          <div className="mt-1 flex gap-1">
            {POCKET_SIZES.map((n) => (
              <button
                key={n}
                onClick={() => setPocket(n)}
                className={`rounded px-3 py-2 ${pocket === n ? 'bg-amber-500 text-slate-950' : 'bg-slate-800'}`}
              >
                {n}
              </button>
            ))}
          </div>
        </fieldset>
      </header>

      {sets.isError && <p className="text-red-400">Could not load sets: {sets.error.message}</p>}
      {sets.data?.length === 0 && (
        <p className="text-slate-400">
          No sets yet. Import one with <code>go run ./cmd/api sync sv08</code>.
        </p>
      )}
      {layout.isLoading && <p className="text-slate-400">Laying out binder…</p>}
      {layout.isError && <p className="text-red-400">{layout.error.message}</p>}
      {layout.data && <Binder layout={layout.data} />}
    </div>
  )
}

function Binder({ layout }: { layout: BinderLayout }) {
  const pct = layout.total ? Math.round((layout.owned / layout.total) * 100) : 0
  return (
    <>
      <p className="mb-4 text-sm text-slate-400">
        {layout.owned} / {layout.total} printings collected ({pct}%) · {layout.pages.length} pages
      </p>
      <div className="grid gap-6 md:grid-cols-2">
        {layout.pages.map((page) => (
          <section key={page.number} className="rounded-lg bg-slate-900 p-3">
            <h2 className="mb-2 text-xs uppercase tracking-wide text-slate-500">Page {page.number}</h2>
            <div className={`grid gap-2 ${GRID_COLS[layout.pocketSize]}`}>
              {page.slots.map((slot) =>
                slot.item ? (
                  <figure key={slot.position} className="relative">
                    <img
                      src={slot.item.imageUrl}
                      alt={`${slot.item.name} #${slot.item.localId}`}
                      loading="lazy"
                      className={`aspect-[63/88] w-full rounded object-cover ${slot.item.owned ? '' : 'opacity-40 grayscale'}`}
                    />
                    <figcaption className="mt-1 truncate text-[11px] text-slate-400">
                      #{slot.item.localId} {VARIANT_LABELS[slot.item.variant] ?? slot.item.variant}
                    </figcaption>
                  </figure>
                ) : (
                  <div key={slot.position} className="aspect-[63/88] rounded border border-dashed border-slate-700" />
                ),
              )}
            </div>
          </section>
        ))}
      </div>
    </>
  )
}
