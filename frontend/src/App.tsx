import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import {
  fetchLayout,
  fetchSets,
  formatPercent,
  loadCurrency,
  PRICE_SOURCES,
  saveCurrency,
  type Currency,
} from './api'
import AuthDialog from './AuthDialog'
import BinderView from './BinderView'
import Checklist from './Checklist'
import { useCollectionUpdate } from './collection'
import { useSession } from './useSession'

const POCKET_SIZES = [4, 9, 12] as const
type View = 'binder' | 'checklist'

export default function App() {
  const { session, signIn, signOut } = useSession()
  const [authOpen, setAuthOpen] = useState(false)
  const [setId, setSetId] = useState<string>('')
  const [pocket, setPocket] = useState<number>(9)
  const [view, setView] = useState<View>('binder')
  const [currency, setCurrency] = useState<Currency>(loadCurrency)

  const userKey = session?.user.id ?? 'anon'
  const sets = useQuery({ queryKey: ['sets', userKey], queryFn: fetchSets })
  const layoutKey = ['layout', userKey, setId, pocket, currency] as const
  const layout = useQuery({
    queryKey: layoutKey,
    queryFn: () => fetchLayout(setId, pocket, currency),
    enabled: setId !== '',
  })
  const update = useCollectionUpdate(layoutKey)
  const currentSet = sets.data?.find((s) => s.id === setId)

  return (
    <div className="mx-auto max-w-7xl p-6">
      <header className="no-print mb-6 flex flex-wrap items-end gap-4">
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
                {session && s.ownedVariants ? ` · ${formatPercent(s.ownedVariants, s.totalVariants)} collected` : ''}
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
                aria-pressed={pocket === n}
                className={`rounded px-3 py-2 ${pocket === n ? 'bg-amber-500 text-slate-950' : 'bg-slate-800'}`}
              >
                {n}
              </button>
            ))}
          </div>
        </fieldset>

        <label className="flex flex-col text-sm">
          Prices
          <select
            className="mt-1 rounded bg-slate-800 px-3 py-2"
            value={currency}
            onChange={(e) => {
              const c = e.target.value as Currency
              setCurrency(c)
              saveCurrency(c)
            }}
          >
            {(Object.keys(PRICE_SOURCES) as Currency[]).map((c) => (
              <option key={c} value={c}>
                {PRICE_SOURCES[c].market} ({PRICE_SOURCES[c].region}, {c === 'USD' ? '$' : '€'})
              </option>
            ))}
          </select>
        </label>

        <fieldset className="flex flex-col text-sm">
          <legend>View</legend>
          <div className="mt-1 flex gap-1">
            {(['binder', 'checklist'] as const).map((v) => (
              <button
                key={v}
                onClick={() => setView(v)}
                aria-pressed={view === v}
                className={`rounded px-3 py-2 capitalize ${view === v ? 'bg-amber-500 text-slate-950' : 'bg-slate-800'}`}
              >
                {v}
              </button>
            ))}
          </div>
        </fieldset>

        <div className="flex items-center gap-2 self-end text-sm">
          {session ? (
            <>
              <span className="max-w-48 truncate text-slate-400" title={session.user.email}>
                {session.user.email}
              </span>
              <button onClick={signOut} className="rounded bg-slate-800 px-3 py-2 hover:bg-slate-700">
                Sign out
              </button>
            </>
          ) : (
            <button
              onClick={() => setAuthOpen(true)}
              className="rounded bg-amber-500 px-3 py-2 font-medium text-slate-950"
            >
              Sign in
            </button>
          )}
        </div>
      </header>

      {sets.isError && <p className="text-red-400">Couldn't load the list of sets. {sets.error.message}</p>}
      {sets.data?.length === 0 && (
        <p className="text-slate-400">
          No sets have been imported yet. Import one with <code>docker compose run --rm api sync sv08</code>.
        </p>
      )}
      {!setId && sets.data?.length ? (
        <p className="text-slate-400">Choose a set above to open its binder.</p>
      ) : null}
      {layout.isLoading && <p className="text-slate-400">Loading binder…</p>}
      {layout.isError && <p className="text-red-400">{layout.error.message}</p>}
      {update.isError && (
        <p role="alert" className="no-print mb-2 text-center text-sm text-red-400">
          Couldn't save that change. {update.error.message}
        </p>
      )}

      {layout.data && view === 'binder' && (
        // Keyed so a new set or page size opens the binder at the front cover.
        <BinderView
          key={`${setId}-${pocket}`}
          layout={layout.data}
          signedIn={!!session}
          onChange={(item, change) => update.mutate({ item, change })}
          onRequireSignIn={() => setAuthOpen(true)}
        />
      )}
      {layout.data && view === 'checklist' && currentSet && <Checklist layout={layout.data} set={currentSet} />}

      {authOpen && <AuthDialog onClose={() => setAuthOpen(false)} onSignedIn={signIn} />}
    </div>
  )
}
