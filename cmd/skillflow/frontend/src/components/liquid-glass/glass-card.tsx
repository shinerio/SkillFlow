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
    'border border-black/10 bg-white/(--glass-card-tint) text-neutral-900 shadow-[0_18px_44px_rgba(0,0,0,0.12),inset_0_1px_0_rgba(255,255,255,0.7)] backdrop-blur-(--glass-card-blur) backdrop-saturate-150 dark:border-white/16 dark:bg-[#1a202c]/(--glass-card-tint-dark) dark:text-white dark:shadow-[0_24px_56px_rgba(0,0,0,0.48),inset_0_1px_0_rgba(255,255,255,0.12)]',
  tinted: 'border border-black/10 shadow-[0_18px_44px_rgba(0,0,0,0.12)] dark:border-white/14',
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
  const corners = /(^|\s)!?rounded-/.test(className) ? '' : 'rounded-[28px]'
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
