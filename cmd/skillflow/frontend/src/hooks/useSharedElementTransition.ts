import { useCallback, useLayoutEffect, useRef, type RefObject } from 'react'
import {
  SHARED_ELEMENT_DURATION_MS,
  SHARED_ELEMENT_EASING,
  computeMorphFrame,
  identityFrame,
  type MorphRect,
} from '../lib/sharedElementTransition'

interface Options {
  /** Whether the detail surface is open. The enter morph runs when it flips true. */
  open: boolean
  /**
   * Whether the pane's layout has settled (async content loaded). While
   * false the pane stays invisible over the still-visible card: morphing
   * toward a height that is about to change would pop mid-flight.
   */
  ready: boolean
  /** The dialog pane: the element that morphs between card and detail geometry. */
  paneRef: RefObject<HTMLElement | null>
  /** The pane's content wrapper, cross-faded so text never reads distorted. */
  contentRef: RefObject<HTMLElement | null>
  /** Finds the source card element for the currently shown item. */
  getSource: () => HTMLElement | null
  /** Performs the actual close (state change) once the return morph lands. */
  onClosed: () => void
}

function readRadius(el: HTMLElement): number {
  return parseFloat(getComputedStyle(el).borderTopLeftRadius) || 0
}

function readRect(el: HTMLElement): MorphRect {
  const rect = el.getBoundingClientRect()
  return { left: rect.left, top: rect.top, width: rect.width, height: rect.height }
}

/**
 * Shared element transition between a source card and a dialog pane.
 *
 * Opening: the pane is laid out at its final geometry, then a FLIP transform
 * (translate + scale + compensated border radius) renders it exactly over the
 * card and animates to identity over 400ms. Closing: `requestClose` plays the
 * same mapping in reverse — the pane returns along its original path onto the
 * card — and only then calls `onClosed`. The source card stays hidden while
 * the pane is away and cross-fades back in at the landing.
 *
 * The glass kit's own scale/fade motion on the pane is disabled with inline
 * styles (they outrank its starting/ending-style classes) so the two motions
 * never fight. With `prefers-reduced-motion`, or when the card cannot be
 * found, the kit's default fade is left untouched.
 */
export function useSharedElementTransition({ open, ready, paneRef, contentRef, getSource, onClosed }: Options) {
  const getSourceRef = useRef(getSource)
  getSourceRef.current = getSource
  const onClosedRef = useRef(onClosed)
  onClosedRef.current = onClosed

  const closingRef = useRef(false)
  const morphActiveRef = useRef(false)
  const sourceRef = useRef<HTMLElement | null>(null)
  const targetRectRef = useRef<MorphRect | null>(null)
  const targetRadiusRef = useRef(0)
  const animationsRef = useRef<Animation[]>([])
  const timersRef = useRef<number[]>([])

  const clearTimers = () => {
    for (const timer of timersRef.current) clearTimeout(timer)
    timersRef.current = []
  }

  const cancelAnimations = () => {
    for (const animation of animationsRef.current) animation.cancel()
    animationsRef.current = []
  }

  const restoreSource = () => {
    if (sourceRef.current) {
      sourceRef.current.style.visibility = ''
      sourceRef.current = null
    }
  }

  useLayoutEffect(() => {
    if (!open) return
    const pane = paneRef.current
    if (!pane) return

    const cleanup = () => {
      clearTimers()
      cancelAnimations()
      restoreSource()
      morphActiveRef.current = false
      closingRef.current = false
    }

    const source = getSourceRef.current()
    const canMorph = !!source && !window.matchMedia('(prefers-reduced-motion: reduce)').matches
    if (!canMorph) {
      // No card to morph from (or reduced motion): hand motion back to the
      // kit's default fade if we had taken it over on an earlier pass.
      if (morphActiveRef.current) {
        pane.style.transition = ''
        pane.style.scale = ''
        pane.style.transform = ''
        pane.style.opacity = ''
        morphActiveRef.current = false
      }
      return cleanup
    }

    // Take over the pane's motion: inline styles beat the kit's
    // data-[starting-style]/data-[ending-style] classes, and `transition:
    // none` keeps its CSS transitions from overriding the WAAPI morph.
    morphActiveRef.current = true
    sourceRef.current = source
    pane.style.transition = 'none'
    pane.style.scale = '1'
    pane.style.transform = 'none'

    if (!ready) {
      // Content still loading: the pane's height would jump mid-morph. Stay
      // invisible (the card remains visible) until the layout settles.
      pane.style.opacity = '0'
      return cleanup
    }

    const sourceRect = readRect(source)
    const sourceRadius = readRadius(source)
    const targetRect = readRect(pane)
    const targetRadius = readRadius(pane)
    const frame = computeMorphFrame(sourceRect, sourceRadius, targetRect)
    if (!frame) {
      pane.style.transition = ''
      pane.style.scale = ''
      pane.style.transform = ''
      pane.style.opacity = ''
      morphActiveRef.current = false
      return cleanup
    }

    targetRectRef.current = targetRect
    targetRadiusRef.current = targetRadius

    const content = contentRef.current
    const identity = identityFrame(targetRadius)
    pane.style.opacity = ''
    pane.style.willChange = 'transform, border-radius, opacity'
    const paneAnimation = pane.animate([
      { transform: frame.transform, borderRadius: frame.borderRadius, opacity: 0, offset: 0 },
      // The pane fades in over the still-visible card, then the card hides.
      { opacity: 1, offset: 0.3 },
      { transform: identity.transform, borderRadius: identity.borderRadius, opacity: 1, offset: 1 },
    ], { duration: SHARED_ELEMENT_DURATION_MS, easing: SHARED_ELEMENT_EASING, fill: 'both' })
    const animations: Animation[] = [paneAnimation]
    if (content) {
      animations.push(content.animate([{ opacity: 0 }, { opacity: 1 }], {
        duration: SHARED_ELEMENT_DURATION_MS,
        easing: 'ease-out',
        fill: 'both',
      }))
    }
    animationsRef.current = animations
    timersRef.current.push(window.setTimeout(() => {
      source.style.visibility = 'hidden'
    }, SHARED_ELEMENT_DURATION_MS * 0.3))

    paneAnimation.onfinish = () => {
      // Settle: drop the animation and let the pane's own classes hold the
      // final geometry (identical to the last keyframe, so nothing jumps).
      cancelAnimations()
      clearTimers()
      pane.style.transform = ''
      pane.style.borderRadius = ''
      pane.style.opacity = ''
      pane.style.willChange = ''
      if (content) content.style.opacity = ''
    }

    return cleanup
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, ready])

  const requestClose = useCallback(() => {
    if (closingRef.current) return
    const pane = paneRef.current
    if (!morphActiveRef.current || !pane) {
      onClosedRef.current()
      return
    }
    closingRef.current = true
    clearTimers()

    const source = sourceRef.current
    const content = contentRef.current
    const enterRunning = animationsRef.current.some(animation => animation.playState === 'running')
    // Capture the current visual state before cancelling anything, so an
    // interrupted opening reverses from where it is instead of jumping.
    const computed = getComputedStyle(pane)
    const startTransform = computed.transform
    const startRadius = computed.borderRadius
    const startOpacity = computed.opacity
    const contentOpacity = content ? getComputedStyle(content).opacity : '1'
    if (parseFloat(startOpacity) === 0) {
      // The pane never became visible (still waiting for content to settle):
      // there is nothing on screen to morph back — close immediately.
      cancelAnimations()
      restoreSource()
      closingRef.current = false
      onClosedRef.current()
      return
    }
    const targetRect = enterRunning ? targetRectRef.current : readRect(pane)
    const targetRadius = enterRunning ? targetRadiusRef.current : readRadius(pane)
    cancelAnimations()

    const sourceRect = source?.isConnected ? readRect(source) : null
    const frame = source && sourceRect && targetRect
      ? computeMorphFrame(sourceRect, readRadius(source), targetRect)
      : null

    if (!source || !frame) {
      // The card is gone (list changed under us): a quick fade, no morph.
      const fade = pane.animate([{ opacity: startOpacity }, { opacity: 0 }], {
        duration: 150,
        easing: 'ease-out',
        fill: 'forwards',
      })
      animationsRef.current = [fade]
      fade.onfinish = () => {
        restoreSource()
        closingRef.current = false
        onClosedRef.current()
      }
      return
    }

    const identity = identityFrame(targetRadius)
    const paneAnimation = pane.animate([
      { transform: startTransform, borderRadius: startRadius, opacity: startOpacity, offset: 0 },
      // Hold, then cross-fade the landing: the card reappears at 70% while
      // the pane fades out over it during the last 30% of the path.
      { opacity: startOpacity, offset: 0.7 },
      { transform: frame.transform, borderRadius: frame.borderRadius, opacity: 0, offset: 1 },
    ], { duration: SHARED_ELEMENT_DURATION_MS, easing: SHARED_ELEMENT_EASING, fill: 'forwards' })
    const animations: Animation[] = [paneAnimation]
    if (content) {
      animations.push(content.animate([{ opacity: contentOpacity }, { opacity: 0 }], {
        duration: SHARED_ELEMENT_DURATION_MS * 0.5,
        easing: 'ease-out',
        fill: 'forwards',
      }))
    }
    animationsRef.current = animations
    timersRef.current.push(window.setTimeout(() => {
      source.style.visibility = ''
    }, SHARED_ELEMENT_DURATION_MS * 0.7))

    paneAnimation.onfinish = () => {
      clearTimers()
      source.style.visibility = ''
      // Stay invisible until the dialog unmounts (the backdrop fades a beat
      // longer than the pane), so the landed card is never double-covered.
      pane.style.opacity = '0'
      closingRef.current = false
      onClosedRef.current()
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  return { requestClose }
}
