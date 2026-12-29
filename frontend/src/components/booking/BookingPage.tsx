'use client'

import { useEffect, useRef, useState } from 'react'
import '@/styles/salon-lp.css'
import { fontVariables } from '@/lib/salon/fonts'
import { moodToClass } from '@/lib/salon/mood'
import StepIndicator from './StepIndicator'
import BookingHeader from './BookingHeader'
import MenuStep, { type MenuInfo } from './MenuStep'
import { pickMenuIds } from '@/lib/booking/menus'
import TimeStep from './TimeStep'

type Step = 'menu' | 'time'

type Props = {
  slug: string
  tenantName: string
  phone: string | undefined
  menus: MenuInfo[]
  mood: string | undefined
  demoMode: boolean
  initialStep: Step
  initialMenuIds: string[]
}

export default function BookingPage({
  slug,
  tenantName,
  phone,
  menus,
  mood,
  demoMode,
  initialStep,
  initialMenuIds,
}: Props) {
  const [step, setStep] = useState<Step>(initialStep)
  const [selectedIds, setSelectedIds] = useState<string[]>(initialMenuIds)

  const moodParamRef = useRef<string | undefined>(undefined)

  useEffect(() => {
    const params = new URLSearchParams(window.location.search)
    const mp = params.get('mood')
    if (mp) moodParamRef.current = mp
  }, [])

  function buildUrl(newStep: Step, menuIds: string[]): string {
    const params = new URLSearchParams()
    if (moodParamRef.current) params.set('mood', moodParamRef.current)
    params.set('step', newStep)
    for (const id of menuIds) {
      params.append('menu', id)
    }
    return `?${params.toString()}`
  }

  useEffect(() => {
    function onPopState() {
      const params = new URLSearchParams(window.location.search)
      const stepParam = params.get('step')
      const validMenuIds = pickMenuIds(params.getAll('menu'), menus)

      if (stepParam === 'time' && validMenuIds.length > 0) {
        setStep('time')
        setSelectedIds(validMenuIds)
      } else {
        setStep('menu')
        setSelectedIds(validMenuIds)
      }
    }
    window.addEventListener('popstate', onPopState)
    return () => window.removeEventListener('popstate', onPopState)
  }, [menus])

  function goToTime(menuIds: string[]) {
    setSelectedIds(menuIds)
    setStep('time')
    window.history.pushState({}, '', buildUrl('time', menuIds))
  }

  function goToMenu() {
    setStep('menu')
    window.history.pushState({}, '', buildUrl('menu', selectedIds))
  }

  function onMenuChange(newIds: string[]) {
    setSelectedIds(newIds)
    window.history.replaceState({}, '', buildUrl('menu', newIds))
  }

  const moodClass = moodToClass(mood)
  const selectedMenus = menus.filter((m) => selectedIds.includes(m.id))

  return (
    <div
      className={`salon-lp ${moodClass} ${fontVariables()}`}
      style={{
        paddingTop: 'var(--demo-banner-h, 0px)',
        minHeight: '100vh',
        // dark has its own gradient on .salon-lp
        ...(mood === 'dark' ? {} : { background: 'var(--mood-bg-solid)' }),
      }}
    >
      <BookingHeader slug={slug} tenantName={tenantName} />
      <main
        style={{
          maxWidth: '48rem',
          margin: '0 auto',
          padding: '1.5rem 16px',
          paddingBottom: 'calc(140px + env(safe-area-inset-bottom, 0px))',
        }}
      >
        <StepIndicator currentStep={step} />
        {step === 'menu' ? (
          <MenuStep
            menus={menus}
            selectedIds={selectedIds}
            onChange={onMenuChange}
            onNext={goToTime}
          />
        ) : (
          <TimeStep
            slug={slug}
            selectedMenus={selectedMenus}
            phone={phone}
            demoMode={demoMode}
            onChangeMenu={goToMenu}
          />
        )}
      </main>
    </div>
  )
}
