import { useEffect, useRef, useState, type ButtonHTMLAttributes, type ReactNode } from 'react'

import { GLASS_CLEAR_CONTROL, GLASS_PRESS_MOTION, GLASS_TINTED_CONTROL, type GlassMaterial } from './glass-shared'

export type GlassActionState = 'idle' | 'pending' | 'success'

export type GlassActionSweep = {
  change?: () => unknown
  from?: string
  colors?: readonly string[] | null
  tune?: Record<string, unknown>
}

export type GlassActionButtonProps = {
  children: ReactNode
  onAction: () => unknown
  onActionError?: (error: unknown) => void
  pendingLabel?: ReactNode
  successLabel?: ReactNode
  errorLabel?: ReactNode
  resetAfter?: number
  resetKey?: unknown
  icon?: ReactNode
  sweep?: boolean | GlassActionSweep
  material?: GlassMaterial
  size?: 'sm' | 'md' | 'lg'
  tint?: number
  className?: string
} & Omit<ButtonHTMLAttributes<HTMLButtonElement>, 'children' | 'className' | 'onClick'>

const sizes = {
  sm: 'h-8 gap-2 px-4 text-[13px] [&_svg]:size-3.5',
  md: 'h-10 gap-2.5 px-5 text-sm [&_svg]:size-4',
  lg: 'h-12 gap-2.5 px-6 text-[15px] [&_svg]:size-[18px]',
}

const materials: Record<GlassMaterial, string> = {
  clear: GLASS_CLEAR_CONTROL,
  tinted: GLASS_TINTED_CONTROL,
}

const svg = {
  viewBox: '0 0 24 24',
  fill: 'none',
  stroke: 'currentColor',
  strokeLinecap: 'round',
  strokeLinejoin: 'round',
  'aria-hidden': true,
} as const

const Arrow = () => (
  <svg {...svg} strokeWidth="2">
    <path d="M4 12h14" />
    <path d="m11 5 7 7-7 7" />
  </svg>
)

const Spinner = () => (
  <svg {...svg} strokeWidth="2.5" className="animate-spin">
    <path d="M21 12a9 9 0 1 1-6.22-8.56" />
  </svg>
)

const Check = () => (
  <svg {...svg} strokeWidth="2.5">
    <path d="M4.5 12.75l6 6 9-13.5" />
  </svg>
)

export function GlassActionButton({
  children,
  onAction,
  onActionError,
  pendingLabel,
  successLabel,
  errorLabel,
  resetAfter = 0,
  resetKey,
  icon,
  sweep = false,
  material = 'clear',
  size = 'md',
  tint: _tint,
  disabled = false,
  className = '',
  type = 'button',
  ...rest
}: GlassActionButtonProps) {
  const [state, setState] = useState<GlassActionState>('idle')
  const [failed, setFailed] = useState(false)
  const alive = useRef(true)
  const runId = useRef(0)
  const lastKey = useRef(resetKey)

  useEffect(() => {
    alive.current = true
    return () => {
      alive.current = false
    }
  }, [])

  useEffect(() => {
    if (state !== 'success' || !resetAfter) return
    const id = window.setTimeout(() => setState('idle'), resetAfter)
    return () => window.clearTimeout(id)
  }, [state, resetAfter])

  useEffect(() => {
    if (Object.is(lastKey.current, resetKey)) return
    lastKey.current = resetKey
    runId.current++
    setState('idle')
    setFailed(false)
  }, [resetKey])

  const label = state === 'pending'
    ? (pendingLabel ?? children)
    : state === 'success'
      ? (successLabel ?? children)
      : failed
        ? (errorLabel ?? children)
        : children

  const run = () => {
    if (state !== 'idle' || disabled) return
    const id = ++runId.current
    const current = () => alive.current && id === runId.current
    setFailed(false)
    setState('pending')
    const work = new Promise<unknown>((resolve) => resolve(onAction()))
    work.then(
      () => {
        if (!current()) return
        setState('success')
        if (sweep && typeof sweep === 'object') {
          sweep.change?.()
        }
      },
      (error: unknown) => {
        if (current()) {
          setState('idle')
          setFailed(true)
        }
        onActionError?.(error)
      },
    )
  }

  return (
    <button
      type={type}
      data-state={state}
      aria-busy={state === 'pending'}
      aria-disabled={state !== 'idle' || undefined}
      disabled={disabled}
      onClick={run}
      className={`inline-flex shrink-0 cursor-pointer items-center justify-center rounded-[10px] font-medium whitespace-nowrap outline-none select-none focus-visible:ring-2 focus-visible:ring-[var(--accent-primary)] focus-visible:ring-offset-1 disabled:cursor-not-allowed disabled:opacity-40 aria-disabled:cursor-default [&_svg]:shrink-0 ${GLASS_PRESS_MOTION} ${sizes[size]} ${materials[material]} ${className}`}
      {...rest}
    >
      <span>{label}</span>
      <span className="inline-flex shrink-0 items-center justify-center">
        {state === 'pending' ? <Spinner /> : state === 'success' ? <Check /> : (icon ?? <Arrow />)}
      </span>
      <span className="sr-only">{children}</span>
      <span role="status" className="sr-only">
        {state === 'pending' ? (pendingLabel ?? '') : state === 'success' ? (successLabel ?? '') : failed ? (errorLabel ?? '') : ''}
      </span>
    </button>
  )
}

export default GlassActionButton
