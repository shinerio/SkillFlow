import { Toolbar, ToolbarButton, ToolbarGroup } from '@ui-sdk/react/toolbar'
import {
  Children,
  cloneElement,
  createContext,
  isValidElement,
  useContext,
  type ButtonHTMLAttributes,
  type HTMLAttributes,
  type ReactElement,
  type ReactNode,
} from 'react'

import { GLASS_CLEAR_CONTROL, GLASS_TINTED_CONTROL, type GlassMaterial, type GlassTempo } from './glass-shared'

export type GlassButtonGroupSize = 'sm' | 'md' | 'lg'
export type GlassButtonGroupOrientation = 'horizontal' | 'vertical'

export type GlassButtonGroupProps = {
  children?: ReactNode
  orientation?: GlassButtonGroupOrientation
  size?: GlassButtonGroupSize
  material?: GlassMaterial
  tint?: number
  disabled?: boolean
  loop?: boolean
  tempo?: GlassTempo
  className?: string
} & Omit<HTMLAttributes<HTMLDivElement>, 'children' | 'className'>

export type GlassButtonGroupItemProps = {
  children?: ReactNode
  asChild?: boolean
  reveal?: string
  className?: string
} & Omit<ButtonHTMLAttributes<HTMLButtonElement>, 'children' | 'className'>

type Group = { size: GlassButtonGroupSize; vertical: boolean }

const GroupContext = createContext<Group>({ size: 'md', vertical: false })
const Bar = createContext(false)

type FrameProps = Pick<GlassButtonGroupProps, 'children' | 'orientation' | 'disabled' | 'loop' | 'className'> &
  Omit<HTMLAttributes<HTMLDivElement>, 'children' | 'className'>

function Frame({ children, orientation, disabled, loop, ...rest }: FrameProps) {
  const nested = useContext(Bar)
  if (nested) {
    return (
      <ToolbarGroup disabled={disabled} {...rest}>
        {children}
      </ToolbarGroup>
    )
  }
  return (
    <Toolbar orientation={orientation} disabled={disabled} loop={loop} {...rest}>
      <Bar.Provider value>{children}</Bar.Provider>
    </Toolbar>
  )
}

const bodies: Record<GlassButtonGroupSize, { pad: string; stacked: string }> = {
  sm: { pad: 'p-0.5', stacked: 'rounded-[16px]' },
  md: { pad: 'p-1', stacked: 'rounded-[20px]' },
  lg: { pad: 'p-1', stacked: 'rounded-[24px]' },
}

const items: Record<GlassButtonGroupSize, string> = {
  sm: 'h-7 min-w-7 gap-1.5 px-3 text-[13px] [&_svg]:size-3.5',
  md: 'h-8 min-w-8 gap-2 px-3.5 text-sm [&_svg]:size-4',
  lg: 'h-10 min-w-10 gap-2 px-4.5 text-[15px] [&_svg]:size-[18px]',
}

const WHITE = 'bg-white text-neutral-900 dark:bg-white/10 dark:text-white'

const materials: Record<GlassMaterial, string> = {
  clear: GLASS_CLEAR_CONTROL,
  tinted: GLASS_TINTED_CONTROL,
}

export function GlassButtonGroup({
  children,
  orientation = 'horizontal',
  size = 'md',
  material = 'tinted',
  tint: _tint,
  disabled,
  loop,
  tempo: _tempo,
  className = '',
  ...rest
}: GlassButtonGroupProps) {
  const vertical = orientation === 'vertical'
  if (Children.toArray(children).some((child) => isValidElement(child) && child.type === GlassButtonGroup)) {
    return (
      <Frame
        orientation={orientation}
        disabled={disabled}
        loop={loop}
        className={`inline-flex shrink-0 gap-2 ${vertical ? 'flex-col items-stretch' : 'items-center'} ${className}`}
        {...rest}
      >
        {children}
      </Frame>
    )
  }

  const white = material === 'tinted' && !/(^|\s)!?bg-/.test(className) ? WHITE : ''
  const corners = /(^|\s)!?rounded-/.test(className) ? '' : vertical ? bodies[size].stacked : 'rounded-full'
  return (
    <Frame
      orientation={orientation}
      disabled={disabled}
      loop={loop}
      className={`inline-flex shrink-0 ${vertical ? 'flex-col items-stretch' : 'items-center'} gap-0.5 ${corners} ${bodies[size].pad} font-semibold whitespace-nowrap select-none ${materials[material]} ${white} ${className}`}
      {...rest}
    >
      <GroupContext.Provider value={{ size, vertical }}>{children}</GroupContext.Provider>
    </Frame>
  )
}

export function GlassButtonGroupItem({
  children,
  asChild = false,
  reveal,
  className = '',
  type = 'button',
  ...rest
}: GlassButtonGroupItemProps) {
  const { size } = useContext(GroupContext)
  const bar = useContext(Bar)
  const classes = `inline-flex shrink-0 cursor-pointer items-center justify-center rounded-full transition-[background-color,transform,opacity] duration-150 hover:bg-black/[0.06] active:scale-[0.97] dark:hover:bg-white/[0.1] ${items[size]} outline-none focus-visible:ring-2 focus-visible:ring-[#3291FF] disabled:pointer-events-none disabled:opacity-40 aria-disabled:pointer-events-none aria-disabled:opacity-40 [&_svg]:shrink-0`
  const face = reveal && !asChild ? (
    <>
      {children}
      <span>{reveal}</span>
    </>
  ) : (
    children
  )

  if (bar) {
    return (
      <ToolbarButton
        render={asChild ? (Children.only(children) as ReactElement) : undefined}
        type={type}
        aria-label={rest['aria-label'] ?? reveal}
        className={`${classes} ${className}`}
        {...rest}
      >
        {asChild ? undefined : face}
      </ToolbarButton>
    )
  }

  if (asChild) {
    const child = Children.only(children) as ReactElement<{ className?: string }>
    return cloneElement(child, { ...rest, className: `${classes} ${child.props.className ?? ''} ${className}` } as Record<string, unknown>)
  }

  return (
    <button type={type} aria-label={rest['aria-label'] ?? reveal} className={`${classes} ${className}`} {...rest}>
      {face}
    </button>
  )
}

export default GlassButtonGroup
