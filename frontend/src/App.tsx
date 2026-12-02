import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { fetchLayout, fetchSets } from './api'
import BinderView from './BinderView'

const POCKET_SIZES = [4, 9, 12] as const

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
    <div className="mx-auto max-w-7xl p-6">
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
          No sets yet. Import one with <code>docker compose run --rm api sync sv08</code>.
        </p>
      )}
      {layout.isLoading && <p className="text-slate-400">Laying out binder…</p>}
      {layout.isError && <p className="text-red-400">{layout.error.message}</p>}
      {/* Keyed so a new set or page size opens the binder at the front cover. */}
      {layout.data && <BinderView key={`${setId}-${pocket}`} layout={layout.data} />}
    </div>
  )
}
