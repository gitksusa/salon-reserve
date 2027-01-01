'use client'

import { useEffect, useRef } from 'react'

// useReturnToRow goes back to the row that was open, when nothing is open any more.
// openedId is null when nothing is open, and the row's link has the id `row-link-${openedId}`.
// Unless always is true, this happens only below lg, where the list was hidden.
export function useReturnToRow(openedId: string | null, always = false) {
  const lastRef = useRef<string | null>(null)

  useEffect(() => {
    const last = lastRef.current
    lastRef.current = openedId
    if (openedId || !last) return
    if (!always && window.matchMedia('(min-width: 1024px)').matches) return
    const link = document.getElementById(`row-link-${last}`)
    link?.scrollIntoView({ block: always ? 'nearest' : 'center' })
    link?.focus({ preventScroll: true })
  }, [openedId, always])
}
