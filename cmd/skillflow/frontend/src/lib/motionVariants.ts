import type { Transition, Variants } from 'framer-motion'

export const PRECISION_EASE: [number, number, number, number] = [0.22, 1, 0.36, 1]

export const navPillTransition: Transition = {
  type: 'spring',
  stiffness: 460,
  damping: 34,
  mass: 0.8,
}

export const pageVariants: Variants = {
  initial: { opacity: 0, y: 4 },
  animate: {
    opacity: 1,
    y: 0,
    transition: { duration: 0.16, ease: PRECISION_EASE },
  },
  exit: {
    opacity: 0,
    transition: { duration: 0.08, ease: 'easeOut' },
  },
}
