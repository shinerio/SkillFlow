'use client'

// GlassInput — a text field of liquid glass whose clear button is a droplet of it.
//
//   empty     [ Email                      ]        one body
//   typed     [ hollis@exam|        ]  ( × )        the clear button pinches off the field's end
//   cleared   [ Email                      ]        it melts back in as the text goes
//
//   <GlassInput placeholder="Email" type="email" clearLabel="Clear email" />
//   <GlassInput start="https://" defaultValue="example.com" aria-label="Website" />
//
// Wrap it in UI SDK's Field for a visible label, a description and errors (`<Field><FieldLabel>
// Email</FieldLabel><GlassInput /></Field>`); the field names it and marks it invalid. `start` and
// `end` sit inside the glass beside the text (an icon, `https://`, `.com`): pressing them focuses
// the field. Every native input prop goes to the input itself (type, name, autoComplete, required,
// pattern…), and so do UI SDK's `value`, `defaultValue`, `onValueChange` and `controller`.
//
// UI SDK's Input owns the behaviour (the native field, the form, the Field it is in, the reasons
// a value changes); the kit's engine draws the glass, Search's field glass, frosted, so a field
// and a search field side by side are one material. The field is a surface, the droplet
// included: a press lights it where it lands, and placing the caret melts nothing. The droplet
// melts in only when the text is gone. Needs @ui-sdk/core and @ui-sdk/react. Without WebGL2 it is
// a plain frosted field with a clear button at its end. COPY VERBATIM. MIT.
//
// A value that fails its check shakes the field from side to side (`shake`; inside a Field, the
// whole Field: its label and its message with it): when a form is
// submitted with it (the input's `invalid` event) and when your code marks it invalid (a Field's
// `invalid`). It is Lué Studio's contact form (lue.studio/contact), taken from its code and
// checked frame by frame against a recording of it: the shake is motion's
// `animate(card, { x: [0, -2, 2, -2, 2, 0] }, { duration: 0.2, ease: 'easeIn' })` (easeIn on each
// of the five steps), written here as Web Animations (INPUT_SHAKE).

import { Input, InputGroup, createInputController } from '@ui-sdk/react/input'
import { useEffect, useMemo, useRef, useState, type ComponentProps, type MouseEvent, type ReactNode } from 'react'

import { GlassLayer, type GlassMaterial, type GlassOptics } from './glass-layer'

export type GlassInputSize = 'sm' | 'md' | 'lg'

export type GlassInputProps = {
  /** 32, 40 or 48 px tall. Default `md`. */
  size?: GlassInputSize
  /** Inside the glass, before the text: an icon, or text such as `https://`. Not part of the value. */
  start?: ReactNode
  /** Inside the glass, after the text (before the droplet): an icon, or text such as `.com`. */
  end?: ReactNode
  /** A clear button that pinches off the field's end as a droplet while there is text. Default `true`. */
  clearable?: boolean
  /** The clear button's accessible name. Write it in the page's language. Default `'Clear'`. */
  clearLabel?: string
  /** Shake from side to side when the value fails its check (a submit, or a Field's `invalid`); inside a Field the whole Field shakes, its label and message too. Default `true`. */
  shake?: boolean
  /** Glass look. Default `clear`: frosts and bends what is behind. `tinted` takes the field's own `bg-*` class. */
  material?: GlassMaterial
  /** Clear glass: how much tint covers the backdrop (0–1, default 0.74, as Search's). */
  tint?: number
  /** Clear glass: how much the backdrop is frosted, in px like CSS `blur()` (default 3.5, as Search's). */
  blur?: number
  /** Fine-tuning of the glass (see GlassOptics). */
  optics?: GlassOptics
  /** On the glass: its width (`w-80`, `w-full`; 18rem by default) and, for tinted glass, its `bg-*`. */
  className?: string
  /** On the native input inside. */
  inputClassName?: string
} & Omit<ComponentProps<typeof Input>, 'className' | 'size' | 'render'>

// Text is 16 px on a phone at every size, or iOS zooms the page in on focus.
const sizes: Record<GlassInputSize, { h: number; pad: number; text: string; icon: string }> = {
  sm: { h: 32, pad: 12, text: 'text-[16px] sm:text-[13px]', icon: '[&_svg]:size-3.5' },
  md: { h: 40, pad: 16, text: 'text-[16px] sm:text-sm', icon: '[&_svg]:size-4' },
  lg: { h: 48, pad: 18, text: 'text-[16px]', icon: '[&_svg]:size-[18px]' },
}

// Apart, the body ends this far from the host's end (× its height): the droplet, as tall as the
// field, and the engine's gap (DROPLET_GAP in glass-layer.tsx, 0.25). The text's room closes by it.
const APART = 1.25

// Search's field glass: Button's glass with a frosted face that takes a quarter of the kit's
// light, a hairline of dark on its very edge, vivid colour through it and Card's shadow. The same
// values as OPTICS in glass-search.tsx, so a field and a search field side by side are one material.
const OPTICS: GlassOptics = {
  outlineColor: '#000000',
  outlineAlpha: 0.13,
  outlineWidth: 0.85,
  inner: 0.25,
  reflection: 0.25,
  caustic: 0.25,
  rim: 0.75,
  mirror: 0.25,
  saturation: 2,
  shadow: 1.74,
  shadowSoftness: 4.17,
  shadowOffset: 1.82,
  shadowFlush: true,
}

// The look before the glass draws (first paint, and the permanent look without WebGL2).
const fallback: Record<GlassMaterial, string> = {
  // Text follows the glass's own tone once it draws, so it reads on any backdrop.
  clear:
    'border border-black/10 bg-white/70 text-neutral-900 shadow-sm backdrop-blur-md dark:border-white/15 dark:bg-neutral-900/70 dark:text-white data-[glass-tone=dark]:text-white data-[glass-tone=light]:text-neutral-900',
  tinted: '',
}

const ease = 'ease-[cubic-bezier(.2,.8,.2,1)] motion-reduce:transition-none'

/**
 * The shake of a value that fails its check: these steps of `translateX` (px) in this long (ms),
 * each step on this curve (motion's easeIn). Lué Studio's numbers: do not tune them casually.
 */
const INPUT_SHAKE = { x: [0, -2, 2, -2, 2, 0], ms: 200, ease: 'cubic-bezier(.42,0,1,1)' }

const reduced = () => typeof matchMedia === 'function' && matchMedia('(prefers-reduced-motion: reduce)').matches

/**
 * Starts an animation on the frame it was asked for, as motion does (its time counts from that
 * frame's start), not on the next one, where Web Animations would begin it: a frame sooner.
 */
function now(animation: Animation) {
  const time = document.timeline.currentTime
  if (time !== null) animation.startTime = time
  return animation
}

const Cross = () => (
  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={2.25} strokeLinecap="round" aria-hidden>
    <path d="M7 7l10 10M17 7 7 17" />
  </svg>
)

export function GlassInput({
  size = 'md',
  start,
  end,
  clearable = true,
  clearLabel = 'Clear',
  shake = true,
  material = 'clear',
  tint = 0.74,
  blur = 3.5,
  optics,
  className = '',
  inputClassName = '',
  controller,
  value,
  defaultValue,
  onValueChange,
  disabled,
  readOnly,
  ...rest
}: GlassInputProps) {
  const s = sizes[size]
  const glass = useMemo<GlassOptics>(() => ({ ...OPTICS, ...optics, dark: { ...OPTICS.dark, ...optics?.dark } }), [optics])
  const [own] = useState(createInputController)
  const field = controller ?? own
  // Whether there is text: the value when it is yours, else what the field holds after each change
  // (read back from the field, so a change your `onValueChange` cancels changes nothing here).
  const [typed, setTyped] = useState(() => (defaultValue ?? '') !== '')
  const filled = value !== undefined ? value !== '' : typed
  const out = clearable && filled && !disabled && !readOnly

  const clear = (event: MouseEvent<HTMLButtonElement>) => {
    // As UI SDK's own clear part does: the change says why, and the caret goes back to the field.
    field.clear({ reason: 'clear-press', event: event.nativeEvent })
    field.focus()
  }

  // A value that fails its check shakes the field (INPUT_SHAKE): on a submit (`invalid`, also
  // when it comes again for the same value) and when it is marked invalid. The two come together
  // on a first submit: the second is let go if the shake has only just begun.
  // Inside UI SDK's Field the whole Field shakes, its label and its message with the field, as the
  // card around Lué's field does; alone, the field.
  const host = useRef<HTMLDivElement>(null)
  useEffect(() => {
    const glass = host.current
    const input = glass?.querySelector('input')
    const el = glass?.closest<HTMLElement>('[data-slot="field"]') ?? glass
    if (!el || !input || !shake) return
    let running: Animation | undefined
    const play = () => {
      if (reduced()) return
      if (running?.playState === 'running' && Number(running.currentTime ?? 0) < 60) return
      running?.cancel()
      running = now(
        el.animate(
          INPUT_SHAKE.x.map((x) => ({ transform: `translateX(${x}px)`, easing: INPUT_SHAKE.ease })),
          { duration: INPUT_SHAKE.ms },
        ),
      )
    }
    let was = input.getAttribute('aria-invalid') === 'true'
    const watch = new MutationObserver(() => {
      const now = input.getAttribute('aria-invalid') === 'true'
      if (now && !was) play()
      was = now
    })
    watch.observe(input, { attributes: true, attributeFilter: ['aria-invalid'] })
    input.addEventListener('invalid', play)
    return () => {
      watch.disconnect()
      input.removeEventListener('invalid', play)
      running?.cancel()
    }
  }, [shake])

  // Your width, or 18rem.
  const width = /(^|\s)!?(w-|max-w-full)/.test(className) ? '' : 'w-72 max-w-full'
  return (
    <InputGroup
      ref={host}
      data-glass-host=""
      style={{ height: s.h, paddingLeft: s.pad, paddingRight: s.pad }}
      className={`group/glass relative inline-flex shrink-0 cursor-text items-center gap-2 rounded-full has-[input:disabled]:cursor-not-allowed has-[input:disabled]:opacity-40 ${s.text} ${s.icon} ${width} ${fallback[material]} ${className}`}
    >
      {/* The glass layer must be the host's first child. Still under the pointer, as a field is. */}
      <GlassLayer material={material} tint={tint} blur={blur} swell={false} droplet={clearable ? (out ? 'apart' : 'merged') : 'none'} optics={glass} />
      {start && <span className="flex shrink-0 items-center whitespace-nowrap opacity-60 select-none">{start}</span>}
      <Input
        controller={field}
        value={value}
        defaultValue={defaultValue}
        disabled={disabled}
        readOnly={readOnly}
        onValueChange={(next, details) => {
          onValueChange?.(next, details)
          queueMicrotask(() => setTyped(field.getValue() !== ''))
        }}
        className={`h-full min-w-0 flex-1 bg-transparent font-medium outline-none placeholder:font-normal placeholder:text-current/50 disabled:cursor-not-allowed ${inputClassName}`}
        {...rest}
      />
      {end && <span className="flex shrink-0 items-center whitespace-nowrap opacity-60 select-none">{end}</span>}
      {clearable && (
        <>
          {/* The text's room closes as the body pulls back from the droplet (a child, so the glass
              re-reading the host's colours never cuts its transition). */}
          <span aria-hidden className={`-ml-2 shrink-0 transition-[width] duration-300 ${ease}`} style={{ width: out ? s.h * APART - s.pad / 2 : 0 }} />
          {/* The droplet: the glass draws it at the host's end while there is text. The button
              rides in it, and its cross comes in out of a blur once the droplet has pinched off. */}
          <button
            type="button"
            data-glass-drop=""
            aria-label={clearLabel}
            aria-hidden={!out || undefined}
            tabIndex={out ? 0 : -1}
            onClick={clear}
            style={{ width: s.h, height: s.h }}
            // The glass draws the droplet at the host's outer end; the button sits inside its border,
            // so it is moved out by the clear look's 1px border to keep the cross at the droplet's centre.
            className={`absolute top-1/2 -translate-y-1/2 ${material === 'clear' ? '-right-px' : 'right-0'} grid cursor-pointer place-items-center rounded-full outline-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[#3291FF] ${out ? '' : 'pointer-events-none'}`}
          >
            <span
              aria-hidden
              className={`grid place-items-center transition-[opacity,scale,filter] ${ease} ${out ? 'scale-100 opacity-70 blur-none delay-150 duration-300' : 'scale-[.4] opacity-0 blur-[6px] duration-150 motion-reduce:scale-100 motion-reduce:blur-none'}`}
            >
              <Cross />
            </span>
          </button>
        </>
      )}
    </InputGroup>
  )
}
