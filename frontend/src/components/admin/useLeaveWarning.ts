'use client'

import { useEffect, useRef } from 'react'
import { setHistoryGuard } from '@/components/HistoryGuard'

const MESSAGE = '直した内容は保存されていません。このまま進みますか？'

// How many open forms have input that is not saved, or are being saved
let dirtyCount = 0

export function hasUnsavedInput(): boolean {
  return dirtyCount > 0
}

// While it is being saved, the page cannot be left: the answer would arrive when something
// else is open, and could mix with it.
export function useLeaveWarning(dirty: boolean, saving = false) {
  const isActive = dirty || saving
  // Where the form is, to come back to after "back" was pressed by mistake
  const placeRef = useRef<{ state: unknown; url: string } | null>(null)
  useEffect(() => {
    placeRef.current = { state: window.history.state, url: window.location.href }
  })

  useEffect(() => {
    if (!isActive) return
    dirtyCount++
    return () => {
      dirtyCount--
    }
  }, [isActive])

  useEffect(() => {
    if (!isActive) return
    const mayLeave = () => !saving && window.confirm(MESSAGE)
    const warn = (e: BeforeUnloadEvent) => e.preventDefault()
    // Links inside the admin pages, the logout button, and list action buttons do not cause "beforeunload"
    const ask = (e: MouseEvent) => {
      if (!(e.target as Element).closest('a[href]:not([target]), header button, button[data-leave]')) return
      if (mayLeave()) return
      e.preventDefault()
      e.stopPropagation()
    }
    // The URL has already changed here. The router does not notice anything.
    const askOnHistory = (e: PopStateEvent) => {
      const place = placeRef.current
      if (!place || mayLeave()) return
      e.stopImmediatePropagation()
      window.history.pushState(place.state, '', place.url)
    }
    window.addEventListener('beforeunload', warn)
    setHistoryGuard(askOnHistory)
    document.addEventListener('click', ask, true)
    return () => {
      window.removeEventListener('beforeunload', warn)
      setHistoryGuard(null)
      document.removeEventListener('click', ask, true)
    }
  }, [isActive, saving])
}
