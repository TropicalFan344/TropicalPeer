// The app's motion vocabulary: one spring-like curve, short durations, and a
// reduced-motion path that keeps state changes legible without movement.

/** cubic-bezier(0.32, 0.72, 0, 1) as an easing function: --ease-spring in app.css. */
export function easeSpring(x: number) {
  if (x <= 0 || x >= 1) return x <= 0 ? 0 : 1
  // Find the curve's parameter for this moment, then its height there.
  const at = (t: number, a: number, b: number) => 3 * a * t * (1 - t) ** 2 + 3 * b * t * t * (1 - t) + t ** 3
  let lo = 0
  let hi = 1
  for (let i = 0; i < 20; i++) {
    const mid = (lo + hi) / 2
    if (at(mid, 0.32, 0) < x) lo = mid
    else hi = mid
  }
  return at((lo + hi) / 2, 0.72, 1)
}

const query = typeof matchMedia !== 'undefined' ? matchMedia('(prefers-reduced-motion: reduce)') : null

/** True when the person asked the system for less motion. */
export const reducedMotion = () => query?.matches ?? false

/** A duration that collapses to nothing under reduced motion. */
export const dur = (ms: number) => (reducedMotion() ? 0 : ms)
