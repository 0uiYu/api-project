import { useEffect, useRef, useState } from 'react'

function prefersReducedMotion(): boolean {
  if (typeof window === 'undefined' || !window.matchMedia) return false
  return window.matchMedia('(prefers-reduced-motion: reduce)').matches
}

export function useAnimatedNumber(
  target: number,
  durationMs = 680
): number {
  const initial = Number.isFinite(target) ? target : 0
  const [value, setValue] = useState(() =>
    prefersReducedMotion() ? initial : 0
  )
  const currentRef = useRef(prefersReducedMotion() ? initial : 0)
  const frameRef = useRef<number | null>(null)

  useEffect(() => {
    if (!Number.isFinite(target)) return
    const reduced = prefersReducedMotion()
    const from = currentRef.current
    if (reduced || from === target) {
      currentRef.current = target
      setValue(target)
      return
    }
    const started = performance.now()
    const tick = (now: number) => {
      const progress = Math.min(1, (now - started) / durationMs)
      const eased = 1 - Math.pow(1 - progress, 3)
      const next = from + (target - from) * eased
      currentRef.current = next
      setValue(next)
      if (progress < 1) {
        frameRef.current = requestAnimationFrame(tick)
      } else {
        currentRef.current = target
        setValue(target)
        frameRef.current = null
      }
    }
    frameRef.current = requestAnimationFrame(tick)
    return () => {
      if (frameRef.current != null) {
        cancelAnimationFrame(frameRef.current)
        frameRef.current = null
      }
    }
  }, [target, durationMs])

  return value
}
