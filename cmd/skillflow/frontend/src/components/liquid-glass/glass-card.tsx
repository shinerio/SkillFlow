import type { CSSProperties, HTMLAttributes, ReactNode } from 'react'

import type { GlassMaterial, GlassOptics } from './glass-shared'

export type GlassCardProps = {
  children?: ReactNode
  material?: GlassMaterial
  tint?: number
  blur?: number
  live?: boolean
  optics?: GlassOptics
  className?: string
} & Omit<HTMLAttributes<HTMLDivElement>, 'children' | 'className'>

const DEFAULT_TINT = 0.88
const DEFAULT_DARK_TINT = 0.84
const DEFAULT_BLUR = 14

const materials: Record<GlassMaterial, string> = {
  clear:
    'border border-[var(--border-base)] bg-white/(--glass-card-tint) text-neutral-900 shadow-[0_18px_44px_rgba(15,23,42,0.12),inset_0_1px_0_rgba(255,255,255,0.8)] backdrop-blur-(--glass-card-blur) backdrop-saturate-150 dark:border-white/14 dark:bg-[#11161f]/(--glass-card-tint-dark) dark:text-slate-100 dark:shadow-[0_24px_56px_rgba(0,0,0,0.55),inset_0_1px_0_rgba(255,255,255,0.1)]',
  tinted: 'border border-[var(--border-base)] shadow-[0_18px_44px_rgba(0,0,0,0.16)] dark:border-white/14',
}

export function GlassCard({
  children,
  material = 'clear',
  tint,
  blur = DEFAULT_BLUR,
  live: _live,
  optics: _optics,
  className = '',
  style,
  ...rest
}: GlassCardProps) {
  const corners = /(^|\s)!?rounded-/.test(className) ? '' : 'rounded-2xl'
  const look = {
    '--glass-card-tint': `${Math.min(1, Math.max(0.65, tint ?? DEFAULT_TINT)) * 100}%`,
    '--glass-card-tint-dark': `${Math.min(1, Math.max(0.7, tint ?? DEFAULT_DARK_TINT)) * 100}%`,
    '--glass-card-blur': `${Math.max(0, blur)}px`,
  } as CSSProperties

  return (
    <div className={`${corners} ${materials[material]} ${className}`} style={{ ...look, ...style }} {...rest}>
      {children}
    </div>
  )
}

export default GlassCard
