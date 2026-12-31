'use client'

import { useEffect } from 'react'

export function useLeaveWarning(dirty: boolean) {
  useEffect(() => {
    if (!dirty) return
    const warn = (e: BeforeUnloadEvent) => e.preventDefault()
    // Links inside the admin pages, the logout button, and list action buttons do not cause "beforeunload"
    const ask = (e: MouseEvent) => {
      if (!(e.target as Element).closest('a[href], header button, button[data-leave]')) return
      if (window.confirm('直した内容は保存されていません。このまま進みますか？')) return
      e.preventDefault()
      e.stopPropagation()
    }
    window.addEventListener('beforeunload', warn)
    document.addEventListener('click', ask, true)
    return () => {
      window.removeEventListener('beforeunload', warn)
      document.removeEventListener('click', ask, true)
    }
  }, [dirty])
}
