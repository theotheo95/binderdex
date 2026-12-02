import { useMutation, useQueryClient } from '@tanstack/react-query'
import { updateCollection, type BinderItem, type BinderLayout } from './api'

export type CollectionChange = { quantity: number; wishlist: boolean }

/** Recomputes a layout's totals after items change. */
function withStats(layout: BinderLayout): BinderLayout {
  let owned = 0
  let wishlist = 0
  let ownedValueCents = 0
  let missingValueCents = 0
  for (const page of layout.pages) {
    for (const { item } of page.slots) {
      if (!item) continue
      const price = item.priceCents ?? 0
      if (item.owned) {
        owned++
        ownedValueCents += price
      } else {
        missingValueCents += price
      }
      if (item.wishlist) wishlist++
    }
  }
  return { ...layout, owned, wishlist, ownedValueCents, missingValueCents }
}

function applyChange(layout: BinderLayout, variantId: number, change: CollectionChange): BinderLayout {
  return withStats({
    ...layout,
    pages: layout.pages.map((page) => ({
      ...page,
      slots: page.slots.map((slot) =>
        slot.item?.variantId === variantId
          ? { ...slot, item: { ...slot.item, ...change, owned: change.quantity > 0 } }
          : slot,
      ),
    })),
  })
}

/**
 * Saves a collection change, updating the binder on screen immediately and
 * rolling back if the server rejects it.
 */
export function useCollectionUpdate(layoutKey: readonly unknown[]) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ item, change }: { item: BinderItem; change: CollectionChange }) =>
      updateCollection(item.variantId, change.quantity, change.wishlist),
    onMutate: async ({ item, change }) => {
      await queryClient.cancelQueries({ queryKey: layoutKey })
      const previous = queryClient.getQueryData<BinderLayout>(layoutKey)
      if (previous) queryClient.setQueryData(layoutKey, applyChange(previous, item.variantId, change))
      return { previous }
    },
    onError: (_err, _vars, ctx) => {
      if (ctx?.previous) queryClient.setQueryData(layoutKey, ctx.previous)
    },
    onSettled: () => {
      // Set progress in the picker, and other pocket sizes of this set.
      queryClient.invalidateQueries({ queryKey: ['sets'] })
      queryClient.invalidateQueries({ queryKey: ['layout'], refetchType: 'none' })
    },
  })
}
