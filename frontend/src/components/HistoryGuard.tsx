'use client'

import { useEffect } from 'react'

let guard: ((e: PopStateEvent) => void) | null = null

// setHistoryGuard sets what runs on "back" and "forward" of the browser, before the router.
export function setHistoryGuard(next: typeof guard) {
  guard = next
}

// The listeners of window run in the order in which they were added. The effects of the root
// layout run before those of the router around it, so this one is the first.
export function HistoryGuard() {
  useEffect(() => {
    const run = (e: PopStateEvent) => guard?.(e)
    window.addEventListener('popstate', run)
    return () => window.removeEventListener('popstate', run)
  }, [])
  return null
}
