import { useMutation } from '@tanstack/react-query'
import { useEffect, useRef, useState } from 'react'
import { signIn, type Session } from './api'

type Props = { onClose: () => void; onSignedIn: (s: Session) => void }

export default function AuthDialog({ onClose, onSignedIn }: Props) {
  const [mode, setMode] = useState<'login' | 'register'>('login')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const dialog = useRef<HTMLDialogElement>(null)

  useEffect(() => {
    dialog.current?.showModal()
  }, [])

  const mutation = useMutation({
    mutationFn: () => signIn(mode, email, password),
    onSuccess: (s) => {
      onSignedIn(s)
      onClose()
    },
  })

  return (
    <dialog
      ref={dialog}
      onClose={onClose}
      className="m-auto w-full max-w-sm rounded-xl bg-slate-900 p-6 text-slate-100 backdrop:bg-black/60"
    >
      <form
        onSubmit={(e) => {
          e.preventDefault()
          mutation.mutate()
        }}
        className="flex flex-col gap-4"
      >
        <h2 className="text-lg font-semibold">{mode === 'login' ? 'Sign in' : 'Create an account'}</h2>
        <p className="text-sm text-slate-400">
          {mode === 'login'
            ? 'Welcome back. Sign in to see your collection.'
            : 'Create a free account to track the cards you own and what each set will cost to finish.'}
        </p>

        <label className="flex flex-col gap-1 text-sm">
          Email
          <input
            type="email"
            required
            autoComplete="email"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            className="rounded bg-slate-800 px-3 py-2"
          />
        </label>
        <label className="flex flex-col gap-1 text-sm">
          Password
          <input
            type="password"
            required
            minLength={8}
            maxLength={72}
            autoComplete={mode === 'login' ? 'current-password' : 'new-password'}
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            className="rounded bg-slate-800 px-3 py-2"
          />
          {mode === 'register' && <span className="text-xs text-slate-500">8 to 72 characters.</span>}
        </label>

        {mutation.isError && (
          <p role="alert" className="text-sm text-red-400">
            {mutation.error.message}
          </p>
        )}

        <button
          type="submit"
          disabled={mutation.isPending}
          className="rounded bg-amber-500 px-4 py-2 font-medium text-slate-950 disabled:opacity-50"
        >
          {mutation.isPending ? (mode === 'login' ? 'Signing in…' : 'Creating account…') : mode === 'login' ? 'Sign in' : 'Create account'}
        </button>
        <div className="flex justify-between text-sm">
          <button
            type="button"
            className="text-amber-400 hover:underline"
            onClick={() => {
              setMode(mode === 'login' ? 'register' : 'login')
              mutation.reset()
            }}
          >
            {mode === 'login' ? 'New here? Create an account' : 'Already have an account? Sign in'}
          </button>
          <button type="button" className="text-slate-400 hover:underline" onClick={onClose}>
            Cancel
          </button>
        </div>
      </form>
    </dialog>
  )
}
