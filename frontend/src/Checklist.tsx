import { useMutation } from '@tanstack/react-query'
import { useState } from 'react'
import {
  describeCard,
  downloadMissingCSV,
  formatPrice,
  PRICE_SOURCES,
  VARIANT_LABELS,
  type BinderItem,
  type BinderLayout,
  type CardSet,
} from './api'

type Row = { page: number; pocket: number; item: BinderItem }

/** A printable list of the printings still missing, with where each one goes. */
export default function Checklist({ layout, set }: { layout: BinderLayout; set: CardSet }) {
  const [wishlistOnly, setWishlistOnly] = useState(false)
  const csv = useMutation({ mutationFn: () => downloadMissingCSV(set.id, layout.currency) })

  const rows: Row[] = layout.pages.flatMap((page) =>
    page.slots
      .filter((s) => s.item && !s.item.owned && (!wishlistOnly || s.item.wishlist))
      .map((s) => ({ page: page.number, pocket: s.position, item: s.item! })),
  )
  const totalCents = rows.reduce((sum, r) => sum + (r.item.priceCents ?? 0), 0)

  return (
    <section className="checklist mx-auto max-w-4xl">
      <div className="no-print mb-4 flex flex-wrap items-center gap-3 text-sm">
        <label className="mr-auto flex items-center gap-2">
          <input type="checkbox" checked={wishlistOnly} onChange={(e) => setWishlistOnly(e.target.checked)} />
          Only show my wishlist
        </label>
        <button onClick={() => window.print()} className="rounded bg-slate-800 px-3 py-1.5 hover:bg-slate-700">
          Print
        </button>
        <button
          onClick={() => csv.mutate()}
          disabled={csv.isPending}
          className="rounded bg-slate-800 px-3 py-1.5 hover:bg-slate-700 disabled:opacity-50"
        >
          Download CSV
        </button>
        {csv.isError && <span className="text-red-400">{csv.error.message}</span>}
      </div>

      <h2 className="text-lg font-semibold">
        {set.name} ·{' '}
        {wishlistOnly
          ? `${rows.length} card${rows.length === 1 ? '' : 's'} on your wishlist`
          : `${rows.length} card${rows.length === 1 ? '' : 's'} missing`}
      </h2>
      <p className="mb-3 text-sm text-slate-400">
        About {formatPrice(totalCents, layout.currency)} to buy {rows.length === 1 ? 'it' : 'them all'} at{' '}
        {PRICE_SOURCES[layout.currency].market} ({PRICE_SOURCES[layout.currency].measure}).
        Locations are for {layout.pocketSize}-pocket pages.
      </p>

      {rows.length === 0 ? (
        <p className="text-slate-400">
          {wishlistOnly ? 'Your wishlist for this set is empty.' : 'You have every card in this set. 🎉'}
        </p>
      ) : (
        <table className="w-full text-left text-sm">
          <thead className="border-b border-slate-700 text-slate-400">
            <tr>
              <th className="py-2 pr-2 print-only">✓</th>
              <th className="py-2 pr-2">#</th>
              <th className="py-2 pr-2">Card</th>
              <th className="py-2 pr-2">Variant</th>
              <th className="py-2 pr-2">Rarity</th>
              <th className="py-2 pr-2">Location</th>
              <th className="py-2 text-right">Price</th>
            </tr>
          </thead>
          <tbody>
            {rows.map(({ page, pocket, item }) => (
              <tr key={item.variantId} className="border-b border-slate-800">
                <td className="py-1.5 pr-2 print-only">☐</td>
                <td className="py-1.5 pr-2 tabular-nums">{item.localId}</td>
                <td className="py-1.5 pr-2">
                  {item.name}{' '}
                  {item.wishlist && (
                    <span className="text-pink-400" title="On your wishlist" aria-label={`${describeCard(item)} is on your wishlist`}>
                      ♥
                    </span>
                  )}
                </td>
                <td className="py-1.5 pr-2">{VARIANT_LABELS[item.variant] || 'Normal'}</td>
                <td className="py-1.5 pr-2 text-slate-400">{item.rarity}</td>
                <td className="py-1.5 pr-2 tabular-nums">
                  Page {page}, pocket {pocket}
                </td>
                <td className="py-1.5 text-right tabular-nums">
                  {item.priceCents != null ? (
                    formatPrice(item.priceCents, layout.currency)
                  ) : (
                    <span title="No price yet">—</span>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </section>
  )
}
