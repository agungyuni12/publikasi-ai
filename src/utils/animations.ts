import { useLayoutEffect, type RefObject } from 'react'
import { gsap } from 'gsap'

type EntranceOptions = {
  selector?: string
  y?: number
  duration?: number
  stagger?: number
  delay?: number
}

const motionIsReduced = () =>
  typeof window !== 'undefined' && window.matchMedia('(prefers-reduced-motion: reduce)').matches

export function useGsapEntrance<T extends HTMLElement>(
  containerRef: RefObject<T | null>,
  { selector = '[data-animate]', y = 16, duration = 0.55, stagger = 0.07, delay = 0.04 }: EntranceOptions = {},
) {
  useLayoutEffect(() => {
    const container = containerRef.current
    if (!container) return

    const targets = container.querySelectorAll<HTMLElement>(selector)
    if (!targets.length || motionIsReduced()) {
      gsap.set(targets, { clearProps: 'all' })
      return
    }

    const context = gsap.context(() => {
      gsap.fromTo(
        targets,
        { autoAlpha: 0, y },
        { autoAlpha: 1, y: 0, duration, stagger, delay, ease: 'power2.out', clearProps: 'transform,opacity,visibility' },
      )
    }, container)

    return () => context.revert()
  }, [containerRef, delay, duration, selector, stagger, y])
}

export function animateModalIn(element: HTMLElement | null) {
  if (!element || motionIsReduced()) return
  gsap.fromTo(element, { autoAlpha: 0, y: 18, scale: 0.98 }, { autoAlpha: 1, y: 0, scale: 1, duration: 0.28, ease: 'power2.out' })
}

export function animateHover(element: HTMLElement, entering: boolean) {
  if (motionIsReduced()) return
  gsap.to(element, { y: entering ? -2 : 0, duration: 0.18, ease: 'power2.out', overwrite: 'auto' })
}
