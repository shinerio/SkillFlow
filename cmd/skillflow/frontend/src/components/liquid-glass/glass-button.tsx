import { Button } from '@ui-sdk/react/button'
import { Children, cloneElement, type ComponentProps, type ReactElement, type ReactNode } from 'react'

import {
  GLASS_CLEAR_CONTROL,
  GLASS_PRESS_MOTION,
  GLASS_TINTED_CONTROL,
  type GlassMaterial,
  type GlassTempo,
} from './glass-shared'

export type GlassButtonSize = 'sm' | 'md' | 'lg' | 'xl'

export type GlassButtonProps = {
  children?: ReactNode
  material?: GlassMaterial
  size?: GlassButtonSize
  icon?: ReactNode
  iconPosition?: 'start' | 'end'
  tint?: number
  pull?: boolean
  asChild?: boolean
  tempo?: GlassTempo
  className?: string
} & Omit<ComponentProps<typeof Button>, 'children' | 'className' | 'render'>

const sizes: Record<GlassButtonSize, string> = {
  sm: 'h-8 gap-1.5 px-4 text-[13px] [&_svg]:size-3.5',
  md: 'h-10 gap-2 px-5 text-sm [&_svg]:size-4',
  lg: 'h-12 gap-2 px-6 text-[15px] [&_svg]:size-[18px]',
  xl: 'h-16 gap-2.5 px-8 text-lg [&_svg]:size-5',
}

const materials: Record<GlassMaterial, string> = {
  clear: GLASS_CLEAR_CONTROL,
  tinted: GLASS_TINTED_CONTROL,
}

export function GlassButton({
  children,
  material = 'clear',
  size = 'md',
  icon,
  iconPosition = 'end',
  tint: _tint,
  pull: _pull,
  asChild = false,
  tempo: _tempo,
  className = '',
  type = 'button',
  ...rest
}: GlassButtonProps) {
  const own = asChild ? `${(Children.only(children) as ReactElement<{ className?: string }>).props.className ?? ''} ${className}` : className
  const corners = /(^|\s)!?rounded-/.test(own) ? '' : 'rounded-[10px]'
  const classes = `inline-flex shrink-0 cursor-pointer items-center justify-center ${corners} font-medium whitespace-nowrap select-none outline-none focus-visible:ring-2 focus-visible:ring-[var(--accent-primary)] focus-visible:ring-offset-1 disabled:cursor-not-allowed disabled:opacity-40 aria-disabled:opacity-40 [&_svg]:shrink-0 ${GLASS_PRESS_MOTION} ${sizes[size]} ${materials[material]}`

  const content = (label: ReactNode) => (
    <>
      {icon && iconPosition === 'start' && <span className="inline-flex shrink-0">{icon}</span>}
      {label}
      {icon && iconPosition === 'end' && <span className="inline-flex shrink-0">{icon}</span>}
    </>
  )

  if (asChild) {
    const child = Children.only(children) as ReactElement<{ className?: string; children?: ReactNode }>
    return cloneElement(
      child,
      { ...rest, className: `${classes} ${child.props.className ?? ''} ${className}` } as Record<string, unknown>,
      content(child.props.children),
    )
  }

  return (
    <Button type={type} className={`${classes} ${className}`} {...rest}>
      {content(children)}
    </Button>
  )
}

export default GlassButton
