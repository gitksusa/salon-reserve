'use client'

import { useEffect, useRef, useState } from 'react'
import '@/styles/salon-lp.css'
import { fontVariables } from '@/lib/salon/fonts'
import { moodToClass } from '@/lib/salon/mood'
import StepIndicator, { type Step } from './StepIndicator'
import BookingHeader from './BookingHeader'
import MenuStep, { type MenuInfo } from './MenuStep'
import { pickMenuIds } from '@/lib/booking/menus'
import TimeStep, { type SelectedSlot } from './TimeStep'
import InfoStep from './InfoStep'
import ConfirmStep from './ConfirmStep'
import DoneStep from './DoneStep'
import {
  EMPTY_CUSTOMER_FORM,
  validateCustomer,
  type CustomerField,
  type CustomerForm,
} from '@/lib/booking/customer'
import type { ReservationInfo } from '@/lib/booking/api'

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
  const [selectedSlot, setSelectedSlot] = useState<SelectedSlot | null>(null)
  const [slotTotals, setSlotTotals] = useState<{ totalMinutes: number; totalPrice: number } | null>(null)
  const [form, setForm] = useState<CustomerForm>(EMPTY_CUSTOMER_FORM)
  // fields that passed the check on this screen but were rejected by the API
  const [rejectedFields, setRejectedFields] = useState<CustomerField[]>([])
  const [idempotencyKey, setIdempotencyKey] = useState<string | null>(null)
  const [reservationResult, setReservationResult] = useState<ReservationInfo | null>(null)

  const moodParamRef = useRef<string | undefined>(undefined)
  const mainRef = useRef<HTMLElement>(null)
  const shownStepRef = useRef<Step>(initialStep)

  const customer = validateCustomer(form).normalized

  useEffect(() => {
    const params = new URLSearchParams(window.location.search)
    moodParamRef.current = params.get('mood') ?? undefined
    // After a reload the page may start from an earlier step than the URL says
    if (params.has('step') && params.get('step') !== initialStep) {
      window.history.replaceState(window.history.state, '', buildUrl(initialStep, initialMenuIds))
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  // On a new step, start from the top and tell screen readers where we are
  useEffect(() => {
    if (shownStepRef.current === step) return
    shownStepRef.current = step
    window.scrollTo({ top: 0, behavior: 'instant' })
    // InfoStep moves the focus to the rejected field by itself
    if (step === 'info' && rejectedFields.length > 0) return
    const heading = mainRef.current?.querySelector('h1')
    if (heading) {
      heading.tabIndex = -1
      heading.focus({ preventScroll: true })
    }
  }, [step, rejectedFields])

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
      if (step === 'done') {
        restart()
        return
      }
      const params = new URLSearchParams(window.location.search)
      const wanted = params.get('step')
      const menuIds = pickMenuIds(params.getAll('menu'), menus)

      // Show the wanted step, or the last one before it that has what it needs
      let next: Step = 'menu'
      if (menuIds.length > 0) {
        if (wanted === 'time') next = 'time'
        if (wanted === 'info' || wanted === 'confirm') next = selectedSlot ? 'info' : 'time'
        if (wanted === 'confirm' && selectedSlot && customer) next = 'confirm'
      }

      setSelectedIds(menuIds)
      if (next === 'time') clearSlot()
      setStep(next)
      if (wanted !== null && wanted !== next) {
        window.history.replaceState({}, '', buildUrl(next, menuIds))
      }
    }
    window.addEventListener('popstate', onPopState)
    return () => window.removeEventListener('popstate', onPopState)
  })

  function clearSlot() {
    setSelectedSlot(null)
    setSlotTotals(null)
  }

  function goToTime(menuIds: string[]) {
    setSelectedIds(menuIds)
    clearSlot()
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

  function goToInfo(slot: SelectedSlot, totalMinutes: number, totalPrice: number) {
    setSelectedSlot(slot)
    setSlotTotals({ totalMinutes, totalPrice })
    // One key per chosen time: sending again never makes a second reservation
    setIdempotencyKey(crypto.randomUUID())
    setRejectedFields([])
    setStep('info')
    window.history.pushState({}, '', buildUrl('info', selectedIds))
  }

  function goToConfirm() {
    setRejectedFields([])
    setStep('confirm')
    window.history.pushState({}, '', buildUrl('confirm', selectedIds))
  }

  function goBackToInfo(rejected: CustomerField[]) {
    setRejectedFields(rejected)
    setStep('info')
    window.history.pushState({}, '', buildUrl('info', selectedIds))
  }

  function goToDone(reservation: ReservationInfo) {
    setReservationResult(reservation)
    // The customer info is not needed any more
    setForm(EMPTY_CUSTOMER_FORM)
    setIdempotencyKey(null)
    setStep('done')
    window.history.replaceState({}, '', buildUrl('done', []))
  }

  // Reloads the page, which clears everything and reads the current menus
  function restart() {
    window.location.replace(window.location.pathname + buildUrl('menu', []))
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
        ref={mainRef}
        style={{
          maxWidth: '48rem',
          margin: '0 auto',
          padding: '1.5rem 16px',
          paddingBottom: 'calc(140px + env(safe-area-inset-bottom, 0px))',
        }}
      >
        <StepIndicator currentStep={step} />

        {step === 'menu' && (
          <MenuStep
            menus={menus}
            selectedIds={selectedIds}
            onChange={onMenuChange}
            onNext={goToTime}
          />
        )}

        {step === 'time' && (
          <TimeStep
            slug={slug}
            selectedMenus={selectedMenus}
            phone={phone}
            demoMode={demoMode}
            onChangeMenu={goToMenu}
            onNext={goToInfo}
          />
        )}

        {step === 'info' && selectedSlot && slotTotals && (
          <InfoStep
            selectedSlot={selectedSlot}
            totalMinutes={slotTotals.totalMinutes}
            totalPrice={slotTotals.totalPrice}
            selectedMenus={selectedMenus}
            form={form}
            rejectedFields={rejectedFields}
            onChange={(patch) => setForm((f) => ({ ...f, ...patch }))}
            onChangeTime={() => goToTime(selectedIds)}
            onNext={goToConfirm}
          />
        )}

        {step === 'confirm' && selectedSlot && slotTotals && customer && idempotencyKey && (
          <ConfirmStep
            slug={slug}
            selectedSlot={selectedSlot}
            totalMinutes={slotTotals.totalMinutes}
            totalPrice={slotTotals.totalPrice}
            selectedMenus={selectedMenus}
            customer={customer}
            idempotencyKey={idempotencyKey}
            phone={phone}
            demoMode={demoMode}
            onBackToInfo={goBackToInfo}
            onBackToTime={() => goToTime(selectedIds)}
            onDone={goToDone}
            onRestart={restart}
          />
        )}

        {step === 'done' && reservationResult && (
          <DoneStep
            reservation={reservationResult}
            slug={slug}
            phone={phone}
            demoMode={demoMode}
          />
        )}
      </main>
    </div>
  )
}
