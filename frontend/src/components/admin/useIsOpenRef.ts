'use client'

import { useEffect, useRef } from 'react'

// useIsOpenRef tells whether the component is still on the screen. An answer that arrives
// after it was closed must not change what is open now.
export function useIsOpenRef() {
  const isOpenRef = useRef(false)
  useEffect(() => {
    isOpenRef.current = true
    return () => {
      isOpenRef.current = false
    }
  }, [])
  return isOpenRef
}
