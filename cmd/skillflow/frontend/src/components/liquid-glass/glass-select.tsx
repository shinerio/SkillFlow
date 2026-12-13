import { Select, SelectContent, SelectItem, SelectLabel, SelectList, SelectTrigger, SelectValue } from '@ui-sdk/react/select'
import type { ReactNode } from 'react'

import { GLASS_CLEAR_CONTROL, GLASS_POPUP_MOTION, GLASS_POPUP_SURFACE, GLASS_PRESS_MOTION, type GlassTempo } from './glass-shared'

export type GlassSelectOption = { value: string; label: ReactNode; disabled?: boolean }

export type GlassSelectProps = {
  label: ReactNode
  options: GlassSelectOption[]
  value?: string | null
  defaultValue?: string | null
  onValueChange?: (value: string | null) => void
  placeholder?: string
  disabled?: boolean
  name?: string
  tempo?: GlassTempo
  className?: string
}

export function GlassSelect({
  label,
  options,
  value,
  defaultValue,
  onValueChange,
  placeholder,
  disabled,
  name,
  tempo: _tempo,
  className = '',
}: GlassSelectProps) {
  const controlled = value !== undefined ? { value } : {}
  const initial = defaultValue !== undefined ? { defaultValue } : {}

  return (
    <Select
      {...controlled}
      {...initial}
      onValueChange={(next: unknown) => onValueChange?.((next as string | null) ?? null)}
      placeholder={placeholder}
      disabled={disabled}
      name={name}
    >
      <div className={`flex w-64 flex-col gap-2 ${className}`}>
        <SelectLabel className="text-sm font-medium text-neutral-900 dark:text-white">{label}</SelectLabel>
        <SelectTrigger
          className={`flex h-10 w-full cursor-pointer items-center justify-between rounded-[10px] pr-3.5 pl-3.5 text-sm font-medium outline-none select-none focus-visible:ring-2 focus-visible:ring-[var(--accent-primary)] focus-visible:ring-offset-1 disabled:cursor-not-allowed disabled:opacity-40 ${GLASS_CLEAR_CONTROL} ${GLASS_PRESS_MOTION}`}
        >
          <SelectValue />
          <svg aria-hidden viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="size-4 shrink-0 opacity-60">
            <path d="m6 9 6 6 6-6" />
          </svg>
        </SelectTrigger>
      </div>
      <SelectContent
        sideOffset={8}
        className={`z-50 min-w-[var(--reference-width,14rem)] rounded-xl p-1.5 text-sm outline-none ${GLASS_POPUP_SURFACE} ${GLASS_POPUP_MOTION}`}
      >
        <SelectList className="max-h-72 overflow-y-auto rounded-lg outline-none">
          {options.map((o) => (
            <SelectItem
              key={o.value}
              value={o.value}
              disabled={o.disabled}
              className="relative flex h-9 cursor-pointer items-center rounded-lg px-3 font-medium outline-none select-none transition-colors duration-100 data-[disabled]:cursor-not-allowed data-[disabled]:opacity-40 data-[highlighted]:bg-black/[0.07] data-[selected]:font-semibold dark:data-[highlighted]:bg-white/[0.1]"
            >
              {o.label}
            </SelectItem>
          ))}
        </SelectList>
      </SelectContent>
    </Select>
  )
}

export default GlassSelect
