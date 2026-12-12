// Shared element transition geometry (card -> detail pane and back).
//
// The detail pane is laid out at its final position first, then a FLIP
// transform maps it onto the source card's rect: translate moves the pane's
// centre onto the card's centre, scale shrinks it to the card's size, and the
// border radius is pre-divided by the scale so the *rendered* corner matches
// the card's radius. Closing plays the same mapping in reverse, so the pane
// returns along the exact path it came in on.

export const SHARED_ELEMENT_DURATION_MS = 400
// Fast departure, gentle landing — the same curve in both directions keeps
// the return path visually identical to the opening path.
export const SHARED_ELEMENT_EASING = 'cubic-bezier(0.32, 0.72, 0, 1)'

export interface MorphRect {
  left: number
  top: number
  width: number
  height: number
}

export interface MorphFrame {
  transform: string
  borderRadius: string
}

/**
 * Computes the transform + border radius that make an element laid out at
 * `target` render exactly over `source`. The element's transform origin must
 * be its centre (the CSS default). Returns null when either rect is
 * degenerate, in which case the caller should fall back to a plain fade.
 */
export function computeMorphFrame(
  source: MorphRect,
  sourceRadius: number,
  target: MorphRect,
): MorphFrame | null {
  if (
    !(source.width > 0) || !(source.height > 0) ||
    !(target.width > 0) || !(target.height > 0)
  ) {
    return null
  }
  const scaleX = source.width / target.width
  const scaleY = source.height / target.height
  const dx = source.left + source.width / 2 - (target.left + target.width / 2)
  const dy = source.top + source.height / 2 - (target.top + target.height / 2)
  const radius = Math.max(0, sourceRadius)
  return {
    transform: `translate(${dx}px, ${dy}px) scale(${scaleX}, ${scaleY})`,
    // Elliptical radii compensate the non-uniform scale: rendered corner
    // radius stays `sourceRadius` on both axes.
    borderRadius: `${radius / scaleX}px / ${radius / scaleY}px`,
  }
}

/** The identity frame: the pane at its own laid-out position and size. */
export function identityFrame(targetRadius: number): MorphFrame {
  return {
    transform: 'translate(0px, 0px) scale(1, 1)',
    borderRadius: `${Math.max(0, targetRadius)}px`,
  }
}
