import { SegmentedControl, SegmentedControlItem } from '@ui-sdk/react/segmented-control'
import type { ReactNode } from 'react'

export type GlassTabOption<T extends string> = { value: T; label: ReactNode; icon?: ReactNode; 'aria-label'?: string }

export type GlassTabsProps<T extends string> = {
  options: readonly GlassTabOption<T>[]
  value: T | null
  onValueChange: (value: T) => void
  'aria-label': string
  orientation?: 'horizontal' | 'vertical'
  name?: string
  size?: 'sm' | 'md' | 'lg'
  highlightClassName?: string
  className?: string
}

const sizes = {
  sm: 'h-7 px-3 text-xs gap-1.5 [&_svg]:size-3.5',
  md: 'h-8 px-3.5 text-[13px] gap-1.5 [&_svg]:size-4',
  lg: 'h-10 px-4 text-sm gap-2 [&_svg]:size-4',
}

const stacked = {
  sm: 'rounded-[18px]',
  md: 'rounded-[20px]',
  lg: 'rounded-[24px]',
}

export function GlassTabs<T extends string>({
  options,
  value,
  onValueChange,
  orientation = 'horizontal',
  name,
  size = 'md',
  highlightClassName = 'bg-white dark:bg-neutral-700',
  className = '',
  ...aria
}: GlassTabsProps<T>) {
  const vertical = orientation === 'vertical'
  const corners = /(^|\s)!?rounded-/.test(className) ? '' : vertical ? stacked[size] : 'rounded-full'
  return (
    <SegmentedControl<T>
      aria-label={aria['aria-label']}
      value={value}
      onValueChange={(next) => {
        if (next !== null) onValueChange(next)
      }}
      orientation={orientation}
      name={name}
      className={`relative isolate inline-flex ${vertical ? 'flex-col items-stretch' : 'items-center'} gap-1 ${corners} border border-black/8 bg-black/[0.05] p-1 backdrop-blur-md dark:border-white/10 dark:bg-white/[0.08] ${className}`}
    >
      {options.map((o) => {
        const selected = o.value === value
        return (
          <SegmentedControlItem
            key={o.value}
            value={o.value}
            aria-label={o['aria-label']}
            className={`relative inline-flex cursor-pointer items-center justify-center rounded-full font-semibold whitespace-nowrap transition-colors duration-150 outline-none select-none focus-visible:ring-2 focus-visible:ring-[#3291FF] [&_svg]:shrink-0 ${sizes[size]} ${
              selected
                ? 'text-neutral-900 dark:text-white'
                : 'text-neutral-500 hover:text-neutral-900 dark:text-neutral-400 dark:hover:text-white'
            }`}
          >
            {selected && (
              <span
                aria-hidden
                className={`absolute inset-0 rounded-full shadow-[0_1px_3px_rgba(0,0,0,0.12),inset_0_1px_0_rgba(255,255,255,0.45)] transition-all duration-150 ${highlightClassName}`}
              />
            )}
            {o.icon && <span className="relative z-10 flex">{o.icon}</span>}
            {o.label !== undefined && o.label !== null && o.label !== '' && <span className="relative z-10">{o.label}</span>}
          </SegmentedControlItem>
        )
      })}
    </SegmentedControl>
  )
}

export default GlassTabs
