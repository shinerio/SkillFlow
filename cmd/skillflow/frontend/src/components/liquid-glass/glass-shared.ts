export type GlassMaterial = 'clear' | 'tinted'
export type GlassTempo = 'default' | 'quick'

/** Retained for API compatibility; pure-CSS glass reads tint/blur directly via CSS. */
export type GlassOptics = Record<string, unknown>

export const GLASS_CLEAR_CONTROL =
  'border border-black/10 bg-white/70 text-neutral-900 shadow-[0_1px_2px_rgba(0,0,0,0.06),inset_0_1px_0_rgba(255,255,255,0.65)] backdrop-blur-md backdrop-saturate-150 hover:bg-white/85 dark:border-white/15 dark:bg-white/10 dark:text-white dark:shadow-[0_1px_3px_rgba(0,0,0,0.35),inset_0_1px_0_rgba(255,255,255,0.14)] dark:hover:bg-white/16'

export const GLASS_TINTED_CONTROL =
  'border border-black/8 shadow-[0_2px_8px_rgba(0,0,0,0.12),inset_0_1px_0_rgba(255,255,255,0.22)] hover:brightness-[1.04] dark:border-white/12'

export const GLASS_POPUP_SURFACE =
  'border border-black/10 bg-white/88 text-neutral-900 shadow-[0_18px_44px_rgba(0,0,0,0.14),0_2px_8px_rgba(0,0,0,0.06),inset_0_1px_0_rgba(255,255,255,0.75)] backdrop-blur-xl backdrop-saturate-150 dark:border-white/15 dark:bg-neutral-900/86 dark:text-white dark:shadow-[0_22px_54px_rgba(0,0,0,0.5),inset_0_1px_0_rgba(255,255,255,0.12)]'

export const GLASS_PRESS_MOTION =
  'transition-[background-color,border-color,box-shadow,transform,filter,opacity] duration-150 ease-out active:scale-[0.97] motion-reduce:transition-none motion-reduce:active:scale-100'

export const GLASS_POPUP_MOTION =
  'transition-[opacity,transform] duration-150 ease-out data-[starting-style]:scale-[0.96] data-[starting-style]:opacity-0 data-[ending-style]:scale-[0.97] data-[ending-style]:opacity-0 motion-reduce:transition-none'
