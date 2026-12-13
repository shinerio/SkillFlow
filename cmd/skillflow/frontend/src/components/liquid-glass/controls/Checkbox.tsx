import { Checkbox as CheckboxControl } from '@ui-sdk/react/checkbox'
import { useId, type CSSProperties } from 'react'

import { focusRing, useSyncedState, type Theme } from './shared'

export type CheckboxProps = {
  checked?: boolean
  onChange?: (checked: boolean) => void
  label?: string
  description?: string
  theme?: Theme
  color?: string
  shape?: 'rounded' | 'circle'
  size?: 'sm' | 'md' | 'lg'
  disabled?: boolean
  name?: string
  swell?: number
}

const boxSizes = { sm: 18, md: 20, lg: 24 }

export function Checkbox({
  checked = true,
  onChange,
  label = 'Remember this device',
  description,
  theme,
  color,
  shape = 'rounded',
  size = 'md',
  disabled = false,
  name,
  swell: _swell,
}: CheckboxProps) {
  const id = useId()
  const [on, setOn] = useSyncedState(checked, onChange)
  const box = boxSizes[size]
  const radius = shape === 'circle' ? box / 2 : Math.round(box * 0.3)

  return (
    <div data-theme={theme} className="inline-flex items-start gap-2.5">
      <CheckboxControl
        id={id}
        checked={on}
        onCheckedChange={(next) => setOn(next === true)}
        disabled={disabled}
        name={name}
        className={`relative inline-flex shrink-0 cursor-pointer items-center justify-center border transition-[background-color,border-color,transform,box-shadow] duration-150 ease-out active:scale-90 motion-reduce:transition-none disabled:cursor-not-allowed disabled:opacity-40 ${
          on
            ? 'border-transparent bg-[var(--accent-primary,#0088ff)] text-white shadow-[0_2px_8px_rgba(0,136,255,0.28),inset_0_1px_0_rgba(255,255,255,0.28)]'
            : 'border-black/20 bg-white/60 text-transparent shadow-[inset_0_1px_2px_rgba(0,0,0,0.06)] backdrop-blur-sm hover:border-black/35 dark:border-white/25 dark:bg-white/10 dark:hover:border-white/40'
        } ${focusRing}`}
        style={{
          width: box,
          height: box,
          borderRadius: radius,
          ...(on && color ? { backgroundColor: color } : {}),
        } as CSSProperties}
      >
        <svg
          aria-hidden="true"
          viewBox="0 0 16 16"
          fill="none"
          stroke="currentColor"
          strokeWidth="2.2"
          strokeLinecap="round"
          strokeLinejoin="round"
          className={`transition-transform duration-150 ${on ? 'scale-100' : 'scale-50'}`}
          style={{ width: Math.round(box * 0.68), height: Math.round(box * 0.68) }}
        >
          <path d="M3.5 8.5 6.5 11.5 12.5 5" />
        </svg>
      </CheckboxControl>
      {label && (
        <label htmlFor={id} className="relative flex cursor-pointer flex-col justify-center select-none" style={{ minHeight: box }}>
          <span className="text-[13px] leading-5 font-medium text-neutral-900 dark:text-white">{label}</span>
          {description && <span className="text-[12px] text-neutral-500 dark:text-neutral-400">{description}</span>}
        </label>
      )}
    </div>
  )
}

export default Checkbox
