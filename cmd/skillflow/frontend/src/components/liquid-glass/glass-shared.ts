export type GlassMaterial = 'clear' | 'tinted'
export type GlassTempo = 'default' | 'quick'

/** Retained for API compatibility; pure-CSS glass reads tint/blur directly via CSS. */
export type GlassOptics = Record<string, unknown>

export const GLASS_CLEAR_CONTROL =
  'border border-[var(--border-base)] bg-white/75 text-neutral-900 shadow-[0_1px_2px_rgba(0,0,0,0.06),inset_0_1px_0_rgba(255,255,255,0.75)] backdrop-blur-md backdrop-saturate-150 hover:bg-white/90 hover:border-[var(--border-surface)] dark:border-white/12 dark:bg-white/[0.06] dark:text-slate-100 dark:shadow-[0_2px_6px_rgba(0,0,0,0.32),inset_0_1px_0_rgba(255,255,255,0.1)] dark:hover:bg-white/[0.11] dark:hover:border-white/20'

export const GLASS_TINTED_CONTROL =
  'border border-black/10 shadow-[0_2px_10px_rgba(0,0,0,0.16),inset_0_1px_0_rgba(255,255,255,0.22)] hover:brightness-[1.06] dark:border-white/14'

export const GLASS_POPUP_SURFACE =
  'border border-[var(--border-base)] bg-white/92 text-neutral-900 shadow-[0_18px_44px_rgba(15,23,42,0.14),0_2px_8px_rgba(15,23,42,0.06),inset_0_1px_0_rgba(255,255,255,0.85)] backdrop-blur-xl backdrop-saturate-150 dark:border-white/14 dark:bg-[#0f141c]/92 dark:text-slate-100 dark:shadow-[0_22px_54px_rgba(0,0,0,0.6),inset_0_1px_0_rgba(255,255,255,0.1)]'

export const GLASS_PRESS_MOTION =
  'transition-[background-color,border-color,box-shadow,transform,filter,opacity] duration-150 ease-[cubic-bezier(0.22,1,0.36,1)] active:scale-[0.97] motion-reduce:transition-none motion-reduce:active:scale-100'

export const GLASS_POPUP_MOTION =
  'transition-[opacity,transform] duration-150 ease-[cubic-bezier(0.22,1,0.36,1)] data-[starting-style]:scale-[0.96] data-[starting-style]:opacity-0 data-[ending-style]:scale-[0.97] data-[ending-style]:opacity-0 motion-reduce:transition-none'
