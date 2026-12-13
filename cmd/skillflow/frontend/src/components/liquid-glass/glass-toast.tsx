import {
  Toast,
  ToastAction,
  ToastClose,
  ToastDescription,
  ToastRegion,
  ToastTitle,
  toast as pageToaster,
  type ToastData,
  type ToastItem,
  type ToastRegionProps,
} from '@ui-sdk/react/toast'
import { useEffect, useState, type ComponentProps, type CSSProperties, type ReactNode } from 'react'

import { GLASS_POPUP_SURFACE, type GlassOptics } from './glass-shared'

export { toast } from '@ui-sdk/react/toast'

export type GlassToasterProps = {
  children?: (toast: ToastData<ReactNode>, item: ToastItem<ReactNode>) => ReactNode
  gather?: boolean
  offset?: number
  title?: ReactNode
  labels?: { less?: string; clear?: string }
  tint?: number
  blur?: number
  optics?: GlassOptics
  className?: string
} & Pick<ToastRegionProps, 'toaster' | 'side' | 'align' | 'maxVisible' | 'expanded' | 'shortcut' | 'pendingAnnouncement' | 'container' | 'aria-label'>

export type GlassToastProps = {
  children?: ReactNode
  icon?: ReactNode
  className?: string
} & Omit<ComponentProps<typeof Toast>, 'children' | 'className' | 'render' | 'style'>

function TypeIcon() {
  const show = 'hidden size-5 shrink-0 mt-0.5'
  const stroke = {
    viewBox: '0 0 24 24',
    fill: 'none',
    stroke: 'currentColor',
    strokeWidth: 2,
    strokeLinecap: 'round' as const,
    strokeLinejoin: 'round' as const,
    'aria-hidden': true,
  }
  return (
    <>
      <svg {...stroke} className={`${show} text-emerald-600 dark:text-emerald-400 group-data-[type=success]/toast:block`}>
        <circle cx="12" cy="12" r="9" opacity="0.35" />
        <path d="M8 12.5l2.75 2.75L16 9.5" />
      </svg>
      <svg {...stroke} className={`${show} text-sky-600 dark:text-sky-400 group-data-[type=info]/toast:block`}>
        <circle cx="12" cy="12" r="9" opacity="0.35" />
        <path d="M12 11v5.5M12 7.75v.01" />
      </svg>
      <svg {...stroke} className={`${show} text-amber-600 dark:text-amber-400 group-data-[type=warning]/toast:block`}>
        <path d="M12 4.5l8.5 14.5h-17z" opacity="0.35" />
        <path d="M12 10.5v3.75M12 16.9v.01" />
      </svg>
      <svg {...stroke} className={`${show} text-red-600 dark:text-red-400 group-data-[type=error]/toast:block`}>
        <circle cx="12" cy="12" r="9" opacity="0.35" />
        <path d="M9 9l6 6M15 9l-6 6" />
      </svg>
      <svg {...stroke} className={`${show} animate-spin text-sky-600 dark:text-sky-400 group-data-[type=loading]/toast:block`}>
        <circle cx="12" cy="12" r="9" opacity="0.2" />
        <path d="M21 12a9 9 0 0 0-9-9" />
      </svg>
    </>
  )
}

export function GlassToastTitle({ className = '', ...rest }: { className?: string } & Omit<ComponentProps<typeof ToastTitle>, 'className' | 'render'>) {
  return <ToastTitle className={`text-sm leading-snug font-semibold text-neutral-900 dark:text-white ${className}`} {...rest} />
}

export function GlassToastDescription({ className = '', ...rest }: { className?: string } & Omit<ComponentProps<typeof ToastDescription>, 'className' | 'render'>) {
  return <ToastDescription className={`text-xs leading-snug text-neutral-600 dark:text-neutral-300 break-words ${className}`} {...rest} />
}

export function GlassToastAction({ className = '', ...rest }: { className?: string } & Omit<ComponentProps<typeof ToastAction>, 'className' | 'render'>) {
  return (
    <ToastAction
      className={`inline-flex h-7 shrink-0 cursor-pointer items-center rounded-full bg-current/10 px-3 text-xs font-semibold transition-colors hover:bg-current/15 ${className}`}
      {...rest}
    />
  )
}

export function GlassToastClose({ className = '', ...rest }: { className?: string } & Omit<ComponentProps<typeof ToastClose>, 'className' | 'render'>) {
  return (
    <ToastClose
      className={`inline-flex h-7 shrink-0 cursor-pointer items-center rounded-full px-2.5 text-xs font-semibold opacity-70 transition-opacity hover:opacity-100 ${className}`}
      {...rest}
    />
  )
}

export function GlassToast({ children, icon, className = '', ...rest }: GlassToastProps) {
  return (
    <Toast
      className={`group/toast relative flex w-full items-start gap-3 rounded-[20px] px-3.5 py-3 text-sm transition-[opacity,transform] duration-200 ease-out data-[starting-style]:scale-[0.95] data-[starting-style]:opacity-0 data-[ending-style]:scale-[0.96] data-[ending-style]:opacity-0 motion-reduce:transition-none ${GLASS_POPUP_SURFACE} ${className}`}
      {...rest}
    >
      {icon !== null && (icon ?? <TypeIcon />)}
      <div className="flex min-w-0 flex-1 items-center gap-2 pr-5">
        {children ?? (
          <>
            <div className="flex min-w-0 flex-1 flex-col gap-0.5">
              <GlassToastTitle />
              <GlassToastDescription />
            </div>
            <GlassToastAction />
          </>
        )}
      </div>
      <ToastClose
        aria-label="Close"
        className="absolute top-2.5 right-2.5 inline-flex size-6 cursor-pointer items-center justify-center rounded-full opacity-55 transition-[opacity,background-color] hover:bg-black/10 hover:opacity-100 dark:hover:bg-white/15"
      >
        <svg aria-hidden viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" className="size-3.5">
          <path d="M18 6 6 18" />
          <path d="m6 6 12 12" />
        </svg>
      </ToastClose>
    </Toast>
  )
}

export function GlassToaster({
  children,
  gather: _gather,
  offset = 16,
  title: _title,
  labels: _labels,
  tint: _tint,
  blur: _blur,
  optics: _optics,
  className = '',
  side = 'top',
  align = 'end',
  expanded = true,
  toaster,
  ...rest
}: GlassToasterProps) {
  const activeToaster = toaster ?? pageToaster
  const [open, setOpen] = useState(expanded)

  useEffect(() => {
    setOpen(expanded)
  }, [expanded])

  const edge = `${Math.max(0, offset)}px`
  const place: Record<string, string | number> = {
    inset: 'auto',
    [side]: side === 'top' ? `calc(env(safe-area-inset-top, 0px) + ${edge})` : `calc(var(--keyboard-inset, 0px) + env(safe-area-inset-bottom, 0px) + ${edge})`,
    ...(align === 'center'
      ? { left: '50%', translate: '-50% 0' }
      : align === 'start'
        ? { insetInlineStart: `calc(env(safe-area-inset-left, 0px) + ${edge})` }
        : { insetInlineEnd: `calc(env(safe-area-inset-right, 0px) + ${edge})` }),
  }

  return (
    <ToastRegion
      toaster={activeToaster}
      side={side}
      align={align}
      expanded={open}
      style={place as CSSProperties}
      className={`m-0 flex w-[min(22.5rem,calc(100vw-2rem))] flex-col gap-2.5 overflow-visible border-0 bg-transparent p-0 text-inherit outline-none ${className}`}
      {...rest}
    >
      {children ??
        ((item) => (
          <GlassToast>
            <div className="flex min-w-0 flex-1 flex-col gap-0.5 py-0.5">
              <GlassToastTitle />
              <GlassToastDescription />
            </div>
            {item.cancel && <GlassToastClose action={item.cancel.onCancel}>{item.cancel.label}</GlassToastClose>}
            <GlassToastAction />
          </GlassToast>
        ))}
    </ToastRegion>
  )
}

export default GlassToaster
