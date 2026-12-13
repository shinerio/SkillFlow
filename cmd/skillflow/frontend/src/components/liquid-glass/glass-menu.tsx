import { Menu, MenuContent, MenuItem, MenuTrigger, type MenuProps } from '@ui-sdk/react/menu'
import { Children, type ComponentProps, type ReactElement, type ReactNode } from 'react'

import { GLASS_CLEAR_CONTROL, GLASS_POPUP_MOTION, GLASS_POPUP_SURFACE, GLASS_PRESS_MOTION, type GlassTempo } from './glass-shared'

export type GlassMenuProps = MenuProps & {
  tempo?: GlassTempo
}

export type GlassMenuTriggerProps = {
  children?: ReactNode
  asChild?: boolean
  className?: string
} & Omit<ComponentProps<typeof MenuTrigger>, 'children' | 'className' | 'render'>

export type GlassMenuContentProps = { children?: ReactNode; className?: string } & Omit<ComponentProps<typeof MenuContent>, 'children' | 'className' | 'render'>

export type GlassMenuItemProps = { className?: string } & Omit<ComponentProps<typeof MenuItem>, 'className' | 'render'>

const ROW =
  'relative flex h-9 cursor-pointer items-center gap-2.5 rounded-lg px-3 font-medium whitespace-nowrap outline-none select-none transition-colors duration-100 data-[disabled]:cursor-not-allowed data-[disabled]:opacity-40 data-[highlighted]:bg-black/[0.07] dark:data-[highlighted]:bg-white/[0.1] [&_svg]:size-4 [&_svg]:shrink-0'

const SURFACE = `min-w-44 rounded-xl p-1.5 text-sm outline-none ${GLASS_POPUP_SURFACE} ${GLASS_POPUP_MOTION}`

export function GlassMenu({ children, tempo: _tempo, ...options }: GlassMenuProps) {
  return <Menu {...options}>{children}</Menu>
}

export function GlassMenuTrigger({ children, asChild = false, className = '', ...rest }: GlassMenuTriggerProps) {
  if (asChild) return <MenuTrigger render={Children.only(children) as ReactElement} {...rest} />
  return (
    <MenuTrigger
      className={`inline-flex h-10 shrink-0 cursor-pointer items-center justify-center gap-2 rounded-[10px] px-4 text-sm font-medium whitespace-nowrap outline-none select-none focus-visible:ring-2 focus-visible:ring-[var(--accent-primary)] focus-visible:ring-offset-1 disabled:cursor-not-allowed disabled:opacity-40 [&_svg]:size-4 [&_svg]:shrink-0 ${GLASS_CLEAR_CONTROL} ${GLASS_PRESS_MOTION} ${className}`}
      {...rest}
    >
      <span className="inline-flex items-center gap-[inherit]">{children}</span>
    </MenuTrigger>
  )
}

export function GlassMenuContent({ children, className = '', side = 'bottom', align = 'start', sideOffset = 8, ...rest }: GlassMenuContentProps) {
  return (
    <MenuContent side={side} align={align} sideOffset={sideOffset} className={`${SURFACE} ${className}`} {...rest}>
      <div className="flex flex-col">{children}</div>
    </MenuContent>
  )
}

export function GlassMenuItem({ className = '', ...rest }: GlassMenuItemProps) {
  return <MenuItem className={`${ROW} data-[destructive]:text-red-600 dark:data-[destructive]:text-red-400 ${className}`} {...rest} />
}

export default GlassMenu
