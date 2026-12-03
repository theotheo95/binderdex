import { useMutation } from '@tanstack/react-query'
import { useEffect, useRef, useState } from 'react'
import { requestCode, verifyCode, type Session } from './api'

type Props = { onClose: () => void; onSignedIn: (s: Session) => void }

/** Passwordless sign-in: email → 6-digit code. The first sign-in creates the account. */
export default function AuthDialog({ onClose, onSignedIn }: Props) {
  const [step, setStep] = useState<'email' | 'code'>('email')
  const [email, setEmail] = useState('')
  const [code, setCode] = useState('')
  const [resent, setResent] = useState(false)
  const dialog = useRef<HTMLDialogElement>(null)

  useEffect(() => {
    dialog.current?.showModal()
  }, [])

  const send = useMutation({
    mutationFn: () => requestCode(email),
    onSuccess: () => setStep('code'),
  })
  const verify = useMutation({
    mutationFn: () => verifyCode(email, code),
    onSuccess: (s) => {
      onSignedIn(s)
      onClose()
    },
  })
  const error = step === 'email' ? send.error : (verify.error ?? send.error)

  return (
    <dialog
      ref={dialog}
      onClose={onClose}
      className="m-auto w-full max-w-sm rounded-xl bg-slate-900 p-6 text-slate-100 backdrop:bg-black/60"
    >
      <form
        onSubmit={(e) => {
          e.preventDefault()
          if (step === 'email') send.mutate()
          else verify.mutate()
        }}
        className="flex flex-col gap-4"
      >
        <h2 className="text-lg font-semibold">{step === 'email' ? 'Sign in' : 'Check your email'}</h2>

        {step === 'email' ? (
          <>
            <p className="text-sm text-slate-400">
              Enter your email and we'll send you a sign-in code. No password needed. New here? This creates your
              free account.
            </p>
            <label className="flex flex-col gap-1 text-sm">
              Email
              <input
                type="email"
                required
                autoFocus
                autoComplete="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                className="rounded bg-slate-800 px-3 py-2"
              />
            </label>
          </>
        ) : (
          <>
            <p className="text-sm text-slate-400">
              We sent a 6-digit code to <span className="text-slate-200">{email}</span>. It expires in 10 minutes.
            </p>
            <label className="flex flex-col gap-1 text-sm">
              Code
              <input
                required
                autoFocus
                inputMode="numeric"
                autoComplete="one-time-code"
                pattern="[0-9]{6}"
                maxLength={6}
                title="The 6-digit code from the email"
                value={code}
                onChange={(e) => setCode(e.target.value.replace(/\D/g, ''))}
                className="rounded bg-slate-800 px-3 py-2 text-center font-mono text-2xl tracking-[0.5em]"
              />
            </label>
          </>
        )}

        {error && (
          <p role="alert" className="text-sm text-red-400">
            {error.message}
          </p>
        )}
        {step === 'code' && resent && !error && (
          <p role="status" className="text-sm text-emerald-400">
            New code sent.
          </p>
        )}

        <button
          type="submit"
          disabled={send.isPending || verify.isPending}
          className="rounded bg-amber-500 px-4 py-2 font-medium text-slate-950 disabled:opacity-50"
        >
          {step === 'email'
            ? send.isPending
              ? 'Sending code…'
              : 'Email me a code'
            : verify.isPending
              ? 'Signing in…'
              : 'Sign in'}
        </button>

        <div className="flex justify-between text-sm">
          {step === 'code' ? (
            <span className="flex gap-3">
              <button
                type="button"
                className="text-amber-400 hover:underline"
                onClick={() => {
                  setStep('email')
                  setCode('')
                  setResent(false)
                  send.reset()
                  verify.reset()
                }}
              >
                Change email
              </button>
              <button
                type="button"
                disabled={send.isPending}
                className="text-amber-400 hover:underline disabled:opacity-50"
                onClick={() => {
                  verify.reset()
                  setResent(false)
                  send.mutate(undefined, { onSuccess: () => setResent(true) })
                }}
              >
                Send a new code
              </button>
            </span>
          ) : (
            <span />
          )}
          <button type="button" className="text-slate-400 hover:underline" onClick={onClose}>
            Cancel
          </button>
        </div>
      </form>
    </dialog>
  )
}
