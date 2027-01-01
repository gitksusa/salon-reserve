'use client'

import { useEffect, useRef } from 'react'
import { useRouter } from 'next/navigation'
import { hasUnsavedInput } from '@/components/admin/useLeaveWarning'

const KEEP = 'a, button, input, textarea, select, label, summary, dialog, li, [data-keep]'

// useCloseOnBlank navigates to href when the user clicks a blank area of the page.
// href is null when nothing is open (the hook does nothing in that case).
// Conditions: lg+, left button, no modifiers, not defaultPrevented, both pointerdown
// and click on blank areas, no text selection, no unsaved input.
export function useCloseOnBlank(href: string | null) {
  const router = useRouter()
  const pointerDownBlank = useRef(false)

  useEffect(() => {
    if (!href) return
    const dest = href

    function isBlank(target: EventTarget | null): boolean {
      return target instanceof Element && !target.closest(KEEP)
    }

    function onPointerDown(e: PointerEvent) {
      pointerDownBlank.current = isBlank(e.target)
    }

    function onClick(e: MouseEvent) {
      if (!pointerDownBlank.current) return
      if (!window.matchMedia('(min-width: 1024px)').matches) return
      if (e.button !== 0 || e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return
      if (e.defaultPrevented) return
      if (!isBlank(e.target)) return
      if ((window.getSelection()?.toString() ?? '') !== '') return
      if (hasUnsavedInput()) return
      router.push(dest, { scroll: false })
    }

    document.addEventListener('pointerdown', onPointerDown)
    document.addEventListener('click', onClick)
    return () => {
      document.removeEventListener('pointerdown', onPointerDown)
      document.removeEventListener('click', onClick)
    }
  }, [href, router])
}
