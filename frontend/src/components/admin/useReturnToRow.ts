'use client'

import { useEffect, useRef } from 'react'

// useReturnToRow handles two cases:
// - Opening (null → id): at lg+, scrolls the row into view without moving focus.
// - Closing (id → null): always scrolls and focuses the row (lg: nearest, below: center).
// Switching from one id to another does nothing.
export function useReturnToRow(openedId: string | null) {
  const lastRef = useRef<string | null>(null)

  useEffect(() => {
    const last = lastRef.current
    lastRef.current = openedId

    const isLg = window.matchMedia('(min-width: 1024px)').matches

    if (last === null && openedId !== null) {
      if (!isLg) return
      document.getElementById(`row-link-${openedId}`)?.scrollIntoView({ block: 'nearest' })
      return
    }

    if (last !== null && openedId === null) {
      const link = document.getElementById(`row-link-${last}`)
      link?.scrollIntoView({ block: isLg ? 'nearest' : 'center' })
      link?.focus({ preventScroll: true })
    }
  }, [openedId])
}
