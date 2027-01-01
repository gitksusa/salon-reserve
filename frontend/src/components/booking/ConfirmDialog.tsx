'use client'

import { useEffect, useRef, useState, type RefObject } from 'react'
import { formatJaDate, formatTimeRange } from '@/lib/booking/dates'
import { formatPrice, formatDuration } from '@/lib/salon/format'
import { createReservation, type ReservationInfo } from '@/lib/booking/api'
import { formFields, type CustomerField, type NormalizedCustomerInput } from '@/lib/booking/customer'
import { dropKey, takeKey } from '@/lib/booking/key'
import type { MenuInfo } from '@/lib/booking/salon'
import type { SelectedSlot } from './TimeSection'
import PhoneNotice from './PhoneNotice'
import { SummaryRow, linkBtnStyle, noticeStyle, primaryBtnStyle } from './parts'

// What is shown and sent. It does not change while the dialog is open.
export type Draft = {
  slot: SelectedSlot
  menus: MenuInfo[]
  totalMinutes: number
  totalPrice: number
  staff: { id: string | undefined; label: string } | null // null: nobody can be nominated
  customer: NormalizedCustomerInput
}

// Why the reservation was refused, when the customer has to choose something again
const CHOOSE_AGAIN = ['slot unavailable', 'phone only', 'menu changed', 'staff unavailable'] as const
export type Refusal = (typeof CHOOSE_AGAIN)[number]

// What to tell the customer when the reservation was not confirmed
type Problem = {
  text: string
  canRetry?: boolean
  canClose?: boolean
  showPhone?: boolean
  action?: { label: string; to: 'restart' | 'info' }
}

const UNKNOWN: Problem = {
  text: '予約できたか確認できませんでした。もう一度「予約を確定する」を押してください。同じ予約が二重に入ることはありません。',
  canRetry: true,
  canClose: true,
}

function problemFor(status: number, error: string): Problem {
  switch (status) {
    case 400:
      return {
        text: '予約できませんでした。お手数ですが、最初からお試しください。',
        action: { label: '最初からやり直す', to: 'restart' },
      }
    case 404:
      return { text: '店舗が見つかりませんでした。', canClose: true }
    case 409:
      if (error !== 'limit reached') return UNKNOWN
      return {
        text: 'すでに予約があるため、WEBでは新しい予約を受け付けられません。お電話でご確認ください。',
        showPhone: true,
        action: { label: '入力内容を修正する', to: 'info' },
      }
    case 503:
      return {
        text: '混み合っています。少し待ってから、もう一度「予約を確定する」を押してください。',
        canRetry: true,
        canClose: true,
      }
    default:
      return UNKNOWN
  }
}

type Props = {
  slug: string
  draft: Draft
  phone: string | undefined
  demoMode: boolean
  // true while the answer is not known, for the "back" button of the browser
  sendingRef: RefObject<boolean>
  onClose: () => void
  onFixInfo: (rejected: CustomerField[]) => void
  onRefused: (refusal: Refusal) => void
  onDone: (reservation: ReservationInfo, isNew: boolean) => void
  onRestart: () => void
}

export default function ConfirmDialog({
  slug,
  draft,
  phone,
  demoMode,
  sendingRef,
  onClose,
  onFixInfo,
  onRefused,
  onDone,
  onRestart,
}: Props) {
  const { slot, menus, totalMinutes, totalPrice, staff, customer } = draft
  const [submitting, setSubmitting] = useState(false)
  const [problem, setProblem] = useState<Problem | null>(null)
  const dialogRef = useRef<HTMLDialogElement>(null)
  const titleRef = useRef<HTMLHeadingElement>(null)
  const isShownRef = useRef(false)

  useEffect(() => {
    isShownRef.current = true
    if (!dialogRef.current?.open) dialogRef.current?.showModal()
    // Not on the button: Enter that opened the dialog may still be held down
    titleRef.current?.focus()
    // The page behind must not scroll, and must not move when its scroll bar disappears
    const { style, clientWidth } = document.documentElement
    if (window.innerWidth > clientWidth) style.scrollbarGutter = 'stable'
    style.overflow = 'hidden'
    return () => {
      isShownRef.current = false
      style.overflow = ''
      style.scrollbarGutter = ''
    }
  }, [])

  async function handleSubmit() {
    if (sendingRef.current) return
    sendingRef.current = true
    setSubmitting(true)
    setProblem(null)

    const result = await createReservation(slug, {
      menuIds: menus.map((m) => m.id),
      staffId: staff?.id,
      date: slot.date,
      time: slot.time,
      totalMinutes,
      totalPrice,
      lastNameKana: customer.sei,
      firstNameKana: customer.mei,
      phone: customer.phone,
      email: customer.email,
      contactMethod: customer.contactMethod,
      visitType: customer.visitType,
      requestNote: customer.requestNote,
      idempotencyKey: takeKey(slug),
    })
    // The customer left the page and did not see the answer. With the same key, sending again
    // shows this reservation and does not make a second one.
    if (!isShownRef.current) return
    sendingRef.current = false

    // After any other answer, an earlier request may still have made the reservation
    if (result.ok || result.status === 409) dropKey(slug)

    if (result.ok) {
      onDone(result.reservation, result.isNew)
      return
    }
    const rejected = formFields(result.fields)
    if (result.status === 400 && rejected) {
      onFixInfo(rejected)
      return
    }
    const refusal = CHOOSE_AGAIN.find((r) => r === result.error)
    if (result.status === 409 && refusal) {
      onRefused(refusal)
      return
    }
    setSubmitting(false)
    setProblem(problemFor(result.status, result.error))
  }

  return (
    <dialog
      ref={dialogRef}
      aria-labelledby="confirm-title"
      // Esc. Browsers without closedby can still close the dialog when it is pressed twice.
      onCancel={(e) => {
        e.preventDefault()
        if (!submitting) onClose()
      }}
      onClose={() => {
        if (submitting) dialogRef.current?.showModal()
        else onClose()
      }}
      {...{ closedby: submitting ? 'none' : 'closerequest' }}
      className="backdrop:bg-black/50"
      style={{
        margin: 'auto',
        width: 'calc(100% - 2rem)',
        maxWidth: '32rem',
        maxHeight: 'calc(100dvh - 2rem)',
        padding: 0,
        border: '1px solid var(--mood-border)',
        borderRadius: '0.5rem',
        background: 'var(--mood-bg-solid)',
        color: 'var(--mood-fg)',
        overflow: 'hidden',
      }}
    >
      <div style={{ display: 'flex', flexDirection: 'column', maxHeight: 'inherit' }}>
        <div style={{ overflowY: 'auto', overscrollBehavior: 'contain', minHeight: 0, padding: '1.25rem 1.25rem 0' }}>
          <h2
            id="confirm-title"
            ref={titleRef}
            tabIndex={-1}
            style={{
              fontFamily: 'var(--font-heading)',
              fontSize: '1.125rem',
              fontWeight: 500,
              color: 'var(--mood-heading)',
              marginBottom: '0.5rem',
              outline: 'none',
            }}
          >
            この内容で予約しますか？
          </h2>

          {/* The last line is the one above the buttons */}
          <dl style={{ margin: '0 0 -1px' }}>
            <SummaryRow label="日時">
              {formatJaDate(slot.date, slot.weekday)}
              <span style={{ whiteSpace: 'nowrap' }}>{formatTimeRange(slot.time, totalMinutes)}</span>
            </SummaryRow>
            <SummaryRow label="メニュー">{menus.map((m) => m.name).join('、')}</SummaryRow>
            <SummaryRow label="合計">
              {formatDuration(totalMinutes)}　{formatPrice(totalPrice)}
            </SummaryRow>
            {staff && <SummaryRow label="担当">{staff.label}</SummaryRow>}
            <SummaryRow label="お名前">
              {customer.sei} {customer.mei}
            </SummaryRow>
            <SummaryRow label="電話番号">{customer.phone}</SummaryRow>
            <SummaryRow label="メールアドレス">{customer.email}</SummaryRow>
            <SummaryRow label="ご希望の連絡方法">
              {customer.contactMethod === 'email' ? 'メール' : '電話'}
            </SummaryRow>
            <SummaryRow label="ご来店">
              {customer.visitType === 'first' ? 'はじめて' : '2回目以降'}
            </SummaryRow>
            <SummaryRow label="ご要望">{customer.requestNote || 'なし'}</SummaryRow>
          </dl>
        </div>

        <div
          style={{
            flexShrink: 0,
            padding: '0.75rem 1.25rem 1.25rem',
            borderTop: '1px solid var(--mood-border)',
            display: 'grid',
            gap: '0.5rem',
          }}
        >
          {problem && (
            <div role="alert" style={{ ...noticeStyle, marginBottom: 0 }}>
              <p>
                {problem.text}
                {problem.showPhone && <PhoneNotice phone={phone} demoMode={demoMode} />}
              </p>
              {problem.action && (
                <button
                  type="button"
                  onClick={problem.action.to === 'restart' ? onRestart : () => onFixInfo([])}
                  style={linkBtnStyle}
                >
                  {problem.action.label}
                </button>
              )}
            </div>
          )}
          {(!problem || problem.canRetry) && (
            <button
              type="button"
              onClick={handleSubmit}
              disabled={submitting}
              style={{ ...primaryBtnStyle, ...(submitting && waitingStyle) }}
            >
              {submitting ? '予約しています…' : '予約を確定する'}
            </button>
          )}
          {(!problem || problem.canClose) && (
            <button
              type="button"
              onClick={onClose}
              disabled={submitting}
              style={{ ...secondaryBtnStyle, ...(submitting && waitingStyle) }}
            >
              選び直す
            </button>
          )}
        </div>
      </div>
    </dialog>
  )
}

const secondaryBtnStyle: React.CSSProperties = {
  ...primaryBtnStyle,
  border: '1px solid var(--mood-border)',
  background: 'var(--mood-bg)',
  color: 'var(--mood-fg)',
  fontSize: '0.9375rem',
}

const waitingStyle: React.CSSProperties = { opacity: 0.6, cursor: 'default' }
