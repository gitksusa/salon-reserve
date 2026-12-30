'use client'

import { useEffect, useRef, useState } from 'react'
import { formatJaDate, formatTimeRange } from '@/lib/booking/dates'
import { formatPrice, formatDuration } from '@/lib/salon/format'
import { createReservation, type ReservationInfo } from '@/lib/booking/api'
import { formFields, type CustomerField, type NormalizedCustomerInput } from '@/lib/booking/customer'
import type { MenuInfo } from './MenuStep'
import type { SelectedSlot } from './TimeStep'
import PhoneNotice, { PHONE_ONLY_TEXT } from './PhoneNotice'
import { SummaryRow, fixedBarStyle, headingStyle, linkBtnStyle, primaryBtnStyle } from './parts'

// What to tell the customer when the reservation was not confirmed.
// Without canRetry, the confirm button is not shown any more.
type Problem = {
  text: string
  canRetry?: boolean
  showPhone?: boolean
  action?: { label: string; to: 'time' | 'restart' }
}

const TIMEOUT_MS = 30_000

const UNKNOWN: Problem = {
  text: '予約できたか確認できませんでした。もう一度「予約を確定する」を押してください。同じ予約が二重に入ることはありません。',
  canRetry: true,
}

const CONFLICTS: Record<string, Problem> = {
  'menu changed': {
    text: 'メニューの内容が変わりました。もう一度お選びください。',
    action: { label: 'メニューを選び直す', to: 'restart' },
  },
  'slot unavailable': {
    text: 'この時間は予約できなくなりました。別の日時をお選びください。',
    action: { label: '日時を選び直す', to: 'time' },
  },
  'phone only': {
    text: PHONE_ONLY_TEXT,
    showPhone: true,
    action: { label: '日時を選び直す', to: 'time' },
  },
  'limit reached': {
    text: 'すでに予約があるため、WEBでは新しい予約を受け付けられません。お電話でご確認ください。',
    showPhone: true,
  },
}

function problemFor(status: number, error: string): Problem {
  switch (status) {
    case 400:
      return {
        text: '予約できませんでした。お手数ですが、最初からお試しください。',
        action: { label: '最初からやり直す', to: 'restart' },
      }
    case 404:
      return { text: '店舗が見つかりませんでした。' }
    case 409:
      return CONFLICTS[error] ?? UNKNOWN
    case 503:
      return {
        text: '混み合っています。少し待ってから、もう一度「予約を確定する」を押してください。',
        canRetry: true,
      }
    default:
      return UNKNOWN
  }
}

type Props = {
  slug: string
  selectedSlot: SelectedSlot
  totalMinutes: number
  totalPrice: number
  selectedMenus: MenuInfo[]
  customer: NormalizedCustomerInput
  idempotencyKey: string
  phone: string | undefined
  demoMode: boolean
  onBackToInfo: (rejected: CustomerField[]) => void
  onBackToTime: () => void
  onDone: (reservation: ReservationInfo) => void
  onRestart: () => void
}

export default function ConfirmStep({
  slug,
  selectedSlot,
  totalMinutes,
  totalPrice,
  selectedMenus,
  customer,
  idempotencyKey,
  phone,
  demoMode,
  onBackToInfo,
  onBackToTime,
  onDone,
  onRestart,
}: Props) {
  const [submitting, setSubmitting] = useState(false)
  const [problem, setProblem] = useState<Problem | null>(null)
  const sendingRef = useRef(false)
  const mountedRef = useRef(false)
  const alertRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    mountedRef.current = true
    return () => {
      mountedRef.current = false
    }
  }, [])

  // The message is at the end of the page: bring it out from behind the fixed bar
  useEffect(() => {
    if (problem) alertRef.current?.scrollIntoView({ block: 'center' })
  }, [problem])

  async function handleSubmit() {
    if (sendingRef.current) return
    sendingRef.current = true
    setSubmitting(true)
    setProblem(null)

    const result = await createReservation(
      slug,
      {
        menuIds: selectedMenus.map((m) => m.id),
        date: selectedSlot.date,
        time: selectedSlot.time,
        totalMinutes,
        totalPrice,
        lastNameKana: customer.sei,
        firstNameKana: customer.mei,
        phone: customer.phone,
        email: customer.email,
        contactMethod: customer.contactMethod,
        visitType: customer.visitType,
        requestNote: customer.requestNote,
        idempotencyKey,
      },
      AbortSignal.timeout(TIMEOUT_MS),
    )

    // Shown even if the customer went back while waiting
    if (result.ok) {
      onDone(result.reservation)
      return
    }
    if (!mountedRef.current) return

    sendingRef.current = false
    setSubmitting(false)

    const rejected = formFields(result.fields)
    if (result.status === 400 && rejected) {
      onBackToInfo(rejected)
      return
    }
    setProblem(problemFor(result.status, result.error))
  }

  return (
    <>
      <h1 style={headingStyle}>内容を確認してください</h1>

      <dl style={{ margin: '0 0 1.5rem' }}>
        <SummaryRow label="日時">
          {formatJaDate(selectedSlot.date, selectedSlot.weekday)}
          {formatTimeRange(selectedSlot.time, totalMinutes)}
        </SummaryRow>
        <SummaryRow label="メニュー">{selectedMenus.map((m) => m.name).join('、')}</SummaryRow>
        <SummaryRow label="合計">
          {formatDuration(totalMinutes)}　{formatPrice(totalPrice)}
        </SummaryRow>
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

      {problem && (
        <div ref={alertRef} role="alert" style={alertStyle}>
          <p>
            {problem.text}
            {problem.showPhone && <PhoneNotice phone={phone} demoMode={demoMode} />}
          </p>
          {problem.action && (
            <button
              type="button"
              onClick={problem.action.to === 'time' ? onBackToTime : onRestart}
              style={linkBtnStyle}
            >
              {problem.action.label}
            </button>
          )}
        </div>
      )}

      {(!problem || problem.canRetry) && (
        <div style={fixedBarStyle}>
          <div style={{ maxWidth: '48rem', margin: '0 auto', display: 'grid', gap: '0.5rem' }}>
            <button
              type="button"
              onClick={handleSubmit}
              disabled={submitting}
              style={{ ...primaryBtnStyle, ...(submitting && waitingStyle) }}
            >
              {submitting ? '予約しています…' : '予約を確定する'}
            </button>
            <button
              type="button"
              onClick={() => onBackToInfo([])}
              disabled={submitting}
              style={{ ...secondaryBtnStyle, ...(submitting && waitingStyle) }}
            >
              入力内容を修正する
            </button>
          </div>
        </div>
      )}
    </>
  )
}

const alertStyle: React.CSSProperties = {
  marginBottom: '0.75rem',
  padding: '0.75rem',
  background: 'var(--mood-bg-alt)',
  border: '2px solid var(--mood-heading)',
  borderRadius: '0.375rem',
  fontSize: '0.875rem',
  color: 'var(--mood-heading)',
  fontWeight: 500,
}

const secondaryBtnStyle: React.CSSProperties = {
  ...primaryBtnStyle,
  border: '1px solid var(--mood-border)',
  background: 'var(--mood-bg)',
  color: 'var(--mood-fg)',
  fontSize: '0.9375rem',
}

const waitingStyle: React.CSSProperties = { opacity: 0.6, cursor: 'default' }
