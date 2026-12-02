import { useQueryClient } from '@tanstack/react-query'
import { useCallback, useEffect, useState } from 'react'
import { loadSession, saveSession, type Session } from './api'

/** The signed-in session, kept in localStorage. */
export function useSession() {
  const [session, setSession] = useState<Session | null>(loadSession)
  const queryClient = useQueryClient()

  const update = useCallback(
    (s: Session | null) => {
      saveSession(s)
      setSession(s)
      // Collection data depends on who is signed in.
      queryClient.invalidateQueries()
    },
    [queryClient],
  )

  useEffect(() => {
    const onSignedOut = () => update(null)
    window.addEventListener('binderdex:signed-out', onSignedOut)
    return () => window.removeEventListener('binderdex:signed-out', onSignedOut)
  }, [update])

  return { session, signIn: update, signOut: () => update(null) }
}
