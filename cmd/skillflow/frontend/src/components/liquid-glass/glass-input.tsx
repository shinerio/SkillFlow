import { Input, InputGroup, createInputController } from '@ui-sdk/react/input'
import { useEffect, useRef, useState, type ComponentProps, type MouseEvent, type ReactNode } from 'react'

import { GLASS_CLEAR_CONTROL, GLASS_TINTED_CONTROL, type GlassMaterial, type GlassOptics } from './glass-shared'

export type GlassInputSize = 'sm' | 'md' | 'lg'

export type GlassInputProps = {
  size?: GlassInputSize
  start?: ReactNode
  end?: ReactNode
  clearable?: boolean
  clearLabel?: string
  shake?: boolean
  material?: GlassMaterial
  tint?: number
  blur?: number
  optics?: GlassOptics
  className?: string
  inputClassName?: string
} & Omit<ComponentProps<typeof Input>, 'className' | 'size' | 'render'>

const sizes: Record<GlassInputSize, { h: string; pad: string; text: string; icon: string }> = {
  sm: { h: 'h-8', pad: 'px-3', text: 'text-[13px]', icon: '[&_svg]:size-3.5' },
  md: { h: 'h-10', pad: 'px-4', text: 'text-sm', icon: '[&_svg]:size-4' },
  lg: { h: 'h-12', pad: 'px-4.5', text: 'text-[15px]', icon: '[&_svg]:size-[18px]' },
}

const materials: Record<GlassMaterial, string> = {
  clear: GLASS_CLEAR_CONTROL,
  tinted: GLASS_TINTED_CONTROL,
}

const INPUT_SHAKE: Keyframe[] = [
  { transform: 'translateX(0)' },
  { transform: 'translateX(-2px)' },
  { transform: 'translateX(2px)' },
  { transform: 'translateX(-2px)' },
  { transform: 'translateX(2px)' },
  { transform: 'translateX(0)' },
]

export function GlassInput({
  size = 'md',
  start,
  end,
  clearable = true,
  clearLabel = 'Clear',
  shake = true,
  material = 'clear',
  tint: _tint,
  blur: _blur,
  optics: _optics,
  className = '',
  inputClassName = '',
  value,
  defaultValue,
  onValueChange,
  controller: externalController,
  disabled,
  readOnly,
  onInvalid,
  ...rest
}: GlassInputProps) {
  const s = sizes[size]
  const hostRef = useRef<HTMLDivElement>(null)
  const [ownController] = useState(createInputController)
  const controller = externalController ?? ownController
  const [typed, setTyped] = useState(() => (defaultValue ?? '') !== '')
  const filled = value !== undefined ? String(value) !== '' : typed

  useEffect(() => {
    const host = hostRef.current
    const input = host?.querySelector('input')
    const el = host?.closest<HTMLElement>('[data-slot="field"]') ?? host
    if (!el || !input || !shake) return
    const play = () => {
      if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) return
      el.animate(INPUT_SHAKE, { duration: 200, easing: 'ease-in' })
    }
    input.addEventListener('invalid', play)
    return () => input.removeEventListener('invalid', play)
  }, [shake])

  const focusInput = (event: MouseEvent<HTMLElement>) => {
    if ((event.target as HTMLElement).closest('button')) return
    controller.focus()
  }

  const handleClear = (event: MouseEvent<HTMLButtonElement>) => {
    controller.clear({ reason: 'clear-press', event: event.nativeEvent })
    setTyped(false)
    controller.focus()
  }

  const showClear = clearable && !disabled && !readOnly && filled
  const corners = /(^|\s)!?rounded-/.test(className) ? '' : 'rounded-[10px]'
  const width = /(^|\s)!?(w-|max-w-full)/.test(className) ? '' : 'w-72 max-w-full'

  return (
    <InputGroup
      ref={hostRef}
      onClick={focusInput}
      className={`relative inline-flex shrink-0 cursor-text items-center gap-2 ${s.h} ${s.pad} ${corners} ${width} transition-[border-color,box-shadow,background-color] duration-150 focus-within:border-[var(--border-accent)] focus-within:ring-2 focus-within:ring-[var(--accent-glow)] has-[input:disabled]:cursor-not-allowed has-[input:disabled]:opacity-40 ${materials[material]} ${className}`}
    >
      {start && <span className={`inline-flex shrink-0 items-center opacity-65 select-none ${s.icon}`}>{start}</span>}
      <Input
        controller={controller}
        value={value}
        defaultValue={defaultValue}
        disabled={disabled}
        readOnly={readOnly}
        onValueChange={(next, details) => {
          onValueChange?.(next, details)
          queueMicrotask(() => setTyped(controller.getValue() !== ''))
        }}
        onInvalid={onInvalid}
        className={`h-full min-w-0 flex-1 bg-transparent font-medium outline-none placeholder:font-normal placeholder:text-current/50 disabled:cursor-not-allowed ${s.text} ${inputClassName}`}
        {...rest}
      />
      {end && <span className={`inline-flex shrink-0 items-center opacity-65 select-none ${s.icon}`}>{end}</span>}
      {showClear && (
        <button
          type="button"
          aria-label={clearLabel}
          onClick={handleClear}
          className="inline-flex size-5 shrink-0 cursor-pointer items-center justify-center rounded-full bg-black/10 text-current opacity-75 transition-[background-color,opacity,transform] duration-150 hover:bg-black/18 hover:opacity-100 active:scale-90 dark:bg-white/15 dark:hover:bg-white/25"
        >
          <svg aria-hidden viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.4" strokeLinecap="round" strokeLinejoin="round" className="size-3">
            <path d="M18 6 6 18" />
            <path d="m6 6 12 12" />
          </svg>
        </button>
      )}
    </InputGroup>
  )
}

export default GlassInput
