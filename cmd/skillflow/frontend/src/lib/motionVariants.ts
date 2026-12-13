import type { Transition, Variants } from 'framer-motion'

const CARD_ANIMATION_THRESHOLD = 18

export const PRECISION_EASE: [number, number, number, number] = [0.22, 1, 0.36, 1]

export const navPillTransition: Transition = {
  type: 'spring',
  stiffness: 460,
  damping: 34,
  mass: 0.8,
}

export function shouldAnimateSkillCards(itemCount: number) {
  return itemCount <= CARD_ANIMATION_THRESHOLD
}

export function shouldAnimateSkillGridIntro(itemCount: number, hasRenderedBefore: boolean) {
  return !hasRenderedBefore && shouldAnimateSkillCards(itemCount)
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

export const gridContainerVariants = (itemCount: number): Variants => ({
  animate: {
    transition: {
      staggerChildren: shouldAnimateSkillCards(itemCount) ? 0.025 : 0,
    },
  },
})

export const cardVariants: Variants = {
  initial: { opacity: 0, y: 10, scale: 0.985 },
  animate: {
    opacity: 1,
    y: 0,
    scale: 1,
    transition: { duration: 0.22, ease: PRECISION_EASE },
  },
}
