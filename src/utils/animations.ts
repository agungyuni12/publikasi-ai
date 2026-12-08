import { useLayoutEffect, type RefObject } from 'react'
import { gsap } from 'gsap'

type EntranceOptions = {
  selector?: string
  y?: number
  duration?: number
  stagger?: number
  delay?: number
  trigger?: string | number
}

const motionIsReduced = () =>
  typeof window !== 'undefined' && window.matchMedia('(prefers-reduced-motion: reduce)').matches

export function useGsapEntrance<T extends HTMLElement>(
  containerRef: RefObject<T | null>,
  { selector = '[data-animate], [data-animate-stagger] > *', y = 22, duration = 0.72, stagger = 0.11, delay = 0.04, trigger }: EntranceOptions = {},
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
        { autoAlpha: 0, y, scale: 0.985, filter: 'blur(8px)' },
        { autoAlpha: 1, y: 0, scale: 1, filter: 'blur(0px)', duration, stagger, delay, ease: 'power3.out', clearProps: 'transform,opacity,visibility,filter' },
      )
    }, container)

    return () => context.revert()
  }, [containerRef, delay, duration, selector, stagger, trigger, y])
}

export function animateModalIn(element: HTMLElement | null) {
  if (!element || motionIsReduced()) return
  gsap.fromTo(element, { autoAlpha: 0, y: 22, scale: 0.975, filter: 'blur(6px)' }, { autoAlpha: 1, y: 0, scale: 1, filter: 'blur(0px)', duration: 0.42, ease: 'power3.out', clearProps: 'filter,transform,opacity,visibility' })
}

export function animateHover(element: HTMLElement, entering: boolean) {
  if (motionIsReduced()) return
  gsap.to(element, { y: entering ? -2 : 0, duration: 0.18, ease: 'power2.out', overwrite: 'auto' })
}
