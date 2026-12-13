import {
  AlertDialog,
  AlertDialogBackdrop,
  AlertDialogClose,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
  type AlertDialogProps,
} from '@ui-sdk/react/alert-dialog'
import {
  Dialog,
  DialogBackdrop,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogTitle,
  type DialogProps,
} from '@ui-sdk/react/dialog'
import {
  Children,
  createContext,
  useContext,
  type ButtonHTMLAttributes,
  type ComponentProps,
  type CSSProperties,
  type HTMLAttributes,
  type ReactNode,
} from 'react'

import { GlassCard, type GlassCardProps } from './glass-card'

export type GlassDialogProps = (Omit<DialogProps, 'presentation'> & { alert?: false }) | (AlertDialogProps & { alert: true })

export type GlassDialogContentProps = {
  children?: ReactNode
  className?: string
  dim?: number
  tint?: number
  blur?: number
} & Pick<GlassCardProps, 'optics'> &
  Omit<ComponentProps<typeof DialogContent>, 'children' | 'className' | 'render'>

export type GlassDialogCloseProps = {
  variant?: 'quiet' | 'solid' | 'destructive'
  className?: string
} & Omit<ComponentProps<typeof DialogClose>, 'className' | 'render'>

const DIM = 0.35
const TINT = 0.88
const BLUR = 18

const MOTION =
  'transition-[opacity,transform] duration-200 ease-[cubic-bezier(0.22,1,0.36,1)] data-[starting-style]:scale-[0.94] data-[starting-style]:opacity-0 data-[ending-style]:scale-[0.97] data-[ending-style]:opacity-0 data-[ending-style]:duration-150 motion-reduce:transition-none motion-reduce:scale-100!'

const PANE_LAYOUT = 'flex-col gap-4 rounded-2xl px-6 pt-6 pb-4'
const WIDTH = { dialog: 'w-[min(28rem,calc(100%-2rem))]', alert: 'w-[min(20rem,calc(100%-2rem))]' }
const ACTION =
  'inline-flex h-10 cursor-pointer items-center justify-center gap-2 rounded-[10px] px-4 text-sm font-medium whitespace-nowrap outline-none transition-[background-color,transform,filter,box-shadow] duration-150 ease-[cubic-bezier(0.22,1,0.36,1)] select-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--accent-primary)] active:scale-[0.97] motion-reduce:active:scale-100 disabled:cursor-not-allowed disabled:opacity-40 data-[pending]:opacity-60 [&_svg]:size-4 [&_svg]:shrink-0'

const LOOK = {
  quiet: 'border border-[var(--border-base)] bg-black/[0.05] text-neutral-900 hover:bg-black/[0.1] dark:bg-white/[0.07] dark:text-slate-100 dark:hover:bg-white/[0.13]',
  solid: 'bg-[var(--btn-primary-bg)] text-white shadow-[inset_0_1px_0_rgba(255,255,255,0.2)] hover:bg-[var(--btn-primary-hover)]',
  destructive: 'border border-rose-500/25 bg-rose-500/12 text-rose-600 hover:bg-rose-500/18 dark:text-rose-400 dark:hover:bg-rose-500/20',
}

const DIALOG = { Backdrop: DialogBackdrop, Content: DialogContent, Title: DialogTitle, Description: DialogDescription, Close: DialogClose }
const ALERT: typeof DIALOG = { Backdrop: AlertDialogBackdrop, Content: AlertDialogContent, Title: AlertDialogTitle, Description: AlertDialogDescription, Close: AlertDialogClose }
const Parts = createContext(DIALOG)
const Modal = createContext<DialogProps['modal']>(true)

export function GlassDialog(props: GlassDialogProps) {
  if (props.alert) {
    const { alert: _, children, ...options } = props
    return (
      <AlertDialog {...options}>
        <Parts.Provider value={ALERT}>{children}</Parts.Provider>
      </AlertDialog>
    )
  }
  const { alert: _, children, modal = true, ...options } = props
  return (
    <Dialog modal={modal} {...options}>
      <Modal.Provider value={modal}>{children}</Modal.Provider>
    </Dialog>
  )
}

export function GlassDialogContent({
  children,
  className = '',
  dim = DIM,
  tint = TINT,
  blur = BLUR,
  optics,
  inline = false,
  onKeyDown,
  ...rest
}: GlassDialogContentProps) {
  const modal = useContext(Modal)
  const parts = useContext(Parts)
  const { Backdrop: DialogBackdropPart, Content: DialogContentPart } = parts
  const place = inline ? 'absolute z-50' : 'fixed'
  const within = inline ? 'max-h-[calc(100%-2rem)]' : 'max-h-[calc(100dvh-2rem)]'

  return (
    <>
      {modal !== false && dim > 0 && (
        <DialogBackdropPart
          className={`${place} inset-0 m-0 size-auto border-0 bg-black/(--glass-dialog-dim) p-0 backdrop-blur-[2px] transition-opacity duration-200 ease-out data-[ending-style]:opacity-0 data-[ending-style]:duration-150 data-[starting-style]:opacity-0`}
          style={{ '--glass-dialog-dim': `${Math.min(1, dim) * 100}%` } as CSSProperties}
        />
      )}
      <DialogContentPart
        inline={inline}
        onKeyDown={(event) => {
          if (event.metaKey && event.key === '.') {
            event.preventDefault()
            event.currentTarget.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', code: 'Escape', bubbles: true, cancelable: true }))
          }
          onKeyDown?.(event)
        }}
        render={
          <GlassCard
            tint={tint}
            blur={blur}
            optics={optics}
            className={`${place} inset-0 m-auto flex h-fit ${within} ${WIDTH[parts === ALERT ? 'alert' : 'dialog']} ${PANE_LAYOUT} text-[15px] outline-none ${MOTION} ${className}`}
          />
        }
        {...rest}
      >
        {children}
      </DialogContentPart>
    </>
  )
}

export function GlassDialogIcon({ className = '', ...rest }: { className?: string } & Omit<HTMLAttributes<HTMLDivElement>, 'className'>) {
  return <div aria-hidden className={`-mb-1 flex size-12 shrink-0 items-center justify-center rounded-full bg-current/8 [&_svg]:size-6 [&_svg]:shrink-0 ${className}`} {...rest} />
}

export function GlassDialogTitle({ className = '', ...rest }: { className?: string } & Omit<ComponentProps<typeof DialogTitle>, 'className' | 'render'>) {
  const { Title: DialogTitlePart } = useContext(Parts)
  return <DialogTitlePart className={`text-[17px] leading-[22px] font-semibold text-pretty ${className}`} {...rest} />
}

export function GlassDialogDescription({ className = '', ...rest }: { className?: string } & Omit<ComponentProps<typeof DialogDescription>, 'className' | 'render'>) {
  const { Description: DialogDescriptionPart } = useContext(Parts)
  return <DialogDescriptionPart className={`-mt-2.5 text-[15px] leading-5 text-pretty opacity-70 ${className}`} {...rest} />
}

export function GlassDialogFooter({ className = '', stack, children, ...rest }: { className?: string; stack?: boolean } & Omit<HTMLAttributes<HTMLDivElement>, 'className'>) {
  const stacked = stack ?? Children.toArray(children).length > 2
  const layout = stacked ? 'flex-col-reverse' : 'flex-wrap-reverse *:grow *:basis-[calc(50%-5px)]'
  return (
    <div className={`-mx-2 mt-2.5 flex gap-2.5 ${layout} ${className}`} {...rest}>
      {children}
    </div>
  )
}

export function GlassDialogClose({ variant = 'quiet', className = '', type, action, ...rest }: GlassDialogCloseProps) {
  const { Close: DialogClosePart } = useContext(Parts)
  const look = `${ACTION} ${LOOK[variant]} ${className}`
  if (type === 'submit') return <button type="submit" className={look} {...(rest as ButtonHTMLAttributes<HTMLButtonElement>)} />
  return <DialogClosePart action={action} className={look} {...rest} />
}

export default GlassDialog
