'use client'

import { Suspense, useCallback, useEffect, useRef, useState } from 'react'
import Link from 'next/link'
import { useParams, usePathname, useRouter, useSearchParams } from 'next/navigation'
import {
  changeReservationStatus,
  listRecentReservations,
  listReservationsByDate,
  type AdminReservation,
} from '@/lib/admin/api'
import { addDays, formatJaDate, weekdayFromDate } from '@/lib/booking/dates'
import { formatDuration, formatPrice } from '@/lib/salon/format'
import { Dialog, PrimaryButton, SecondaryButton, type DialogHandle } from '@/components/admin/ui'

type Action = 'complete' | 'reopen'

const STATUS: Record<AdminReservation['status'], { label: string; className: string }> = {
  confirmed: { label: '確定', className: 'bg-blue-100 text-blue-700' },
  completed: { label: '来店完了', className: 'bg-green-100 text-green-800' },
  cancelled: { label: '取消', className: 'bg-gray-600 text-white' },
}

const DAYS = [0, 1, 2, 3, 4, 5, 6]

// "2027-01-05" → "1月5日（火）"
function jaDate(date: string): string {
  return formatJaDate(date, weekdayFromDate(date))
}

function timeRange(res: AdminReservation): string {
  return `${res.startTime}〜${res.endTime}`
}

function menuNames(res: AdminReservation): string {
  return res.menus.map((m) => m.name).join('、')
}

function total(res: AdminReservation): string {
  const minutes = res.menus.reduce((sum, m) => sum + m.durationMinutes, 0)
  return `${formatDuration(minutes)}　${formatPrice(res.totalPrice)}`
}

// createdAt is already in Japan time: "2026-12-30T14:20:00+09:00"
function receivedAt(res: AdminReservation): string {
  const [date = '', time = ''] = res.createdAt.split('T')
  return `${res.source === 'web' ? 'WEB' : '手入力'}　${jaDate(date)}${time.slice(0, 5)}`
}

type Problem = { text: string; canReload: boolean }

function problemFor(status: number): Problem {
  switch (status) {
    case 404:
      return { text: '予約が見つかりませんでした。一覧を読み直してください。', canReload: true }
    case 409:
      return {
        text: 'ほかの画面で変更されています。一覧を読み直して、もう一度確かめてください。',
        canReload: true,
      }
    case 503:
      return { text: '混み合っています。少し待ってから、もう一度押してください。', canReload: false }
    default:
      return {
        text: '保存できたか確認できませんでした。一覧を読み直して確かめてください。',
        canReload: true,
      }
  }
}

// ---------- one reservation ----------

type CardProps = {
  res: AdminReservation
  slug: string
  showDate?: boolean
  message: string
  problem: Problem | undefined
  onAction: (action: Action) => void
  onReload: () => void
}

function ReservationCard({ res, slug, showDate = false, message, problem, onAction, onReload }: CardProps) {
  const when = `${showDate ? jaDate(res.date) : ''}${timeRange(res)}`

  if (res.kind === 'block') {
    return (
      <li className="border border-gray-200 rounded-lg px-4 py-3 bg-gray-100 text-sm text-gray-700">
        <p className="font-medium">{when}</p>
        <p>予約不可</p>
        <p>担当：{res.staffName}</p>
      </li>
    )
  }

  const status = STATUS[res.status]
  const action: Action | null =
    res.status === 'confirmed' ? 'complete' : res.status === 'completed' ? 'reopen' : null

  return (
    <li className="border border-gray-200 rounded-lg px-4 py-3 bg-white text-sm text-gray-700">
      <div className="sm:flex sm:items-start sm:justify-between sm:gap-4">
        <div className="min-w-0 break-words">
          <p className="flex flex-wrap items-center gap-2 font-medium text-gray-800">
            {when}
            <span className={`text-xs px-1.5 py-0.5 rounded ${status.className}`}>{status.label}</span>
          </p>
          {res.nameKana && <p className="text-base text-gray-800">{res.nameKana} 様</p>}
          <p>{menuNames(res)}</p>
          <p>{total(res)}</p>
          <p>
            担当：{res.staffName}
            {res.isNominated && '（指名）'}
          </p>
        </div>
        <div className="mt-2 sm:mt-0 sm:shrink-0">
          <div className="flex gap-2">
            {res.customerId && (
              <Link
                href={`/admin/${slug}/customers/${res.customerId}`}
                className="min-h-[44px] shrink-0 flex items-center justify-center border border-gray-300 bg-white hover:bg-gray-50 text-gray-700 text-sm font-medium px-3 sm:px-5 rounded transition-colors"
              >
                顧客情報
              </Link>
            )}
            {action && (
              <SecondaryButton
                id={`action-${res.id}`}
                type="button"
                onClick={() => onAction(action)}
                tone={action === 'complete' ? 'success' : 'danger'}
                className="flex-1 px-3! sm:px-5!"
              >
                {action === 'complete' ? '来店完了にする' : '来店完了を取り消す'}
              </SecondaryButton>
            )}
          </div>
          {message && (
            <p aria-hidden className="mt-1 text-xs text-green-700 sm:text-right">
              {message}
            </p>
          )}
        </div>
      </div>

      <details>
        <summary className="min-h-[44px] w-fit content-center cursor-pointer text-blue-600">詳しく見る</summary>
        <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1 break-words">
          <Detail label="電話番号">{res.phone}</Detail>
          <Detail label="メールアドレス">{res.email}</Detail>
          <Detail label="ご希望の連絡方法">
            {res.contactMethod && (res.contactMethod === 'email' ? 'メール' : '電話')}
          </Detail>
          <Detail label="ご来店">
            {res.visitType && (res.visitType === 'first' ? 'はじめて' : '2回目以降')}
          </Detail>
          <Detail label="ご要望">{res.requestNote}</Detail>
          <Detail label="受付">{receivedAt(res)}</Detail>
        </dl>
      </details>

      {problem && (
        <div role="alert" className="mt-2 text-red-700 bg-red-50 border border-red-200 rounded px-3 py-2">
          <p>{problem.text}</p>
          {problem.canReload && (
            <button type="button" onClick={onReload} className="min-h-[44px] underline">
              一覧を読み直す
            </button>
          )}
        </div>
      )}
    </li>
  )
}

function Detail({ label, children }: { label: string; children: string | null }) {
  return (
    <>
      <dt className="text-gray-500">{label}</dt>
      <dd className="min-w-0 whitespace-pre-wrap">{children || 'なし'}</dd>
    </>
  )
}

// ---------- confirm dialog ----------

type ConfirmProps = {
  res: AdminReservation
  action: Action
  isEarly: boolean // before the time of the reservation
  submitting: boolean
  onConfirm: (dialog: DialogHandle | null) => void
  onClose: () => void
}

function ConfirmDialog({ res, action, isEarly, submitting, onConfirm, onClose }: ConfirmProps) {
  const dialogRef = useRef<DialogHandle>(null)
  const title = action === 'complete' ? '来店完了にしますか？' : '来店完了を取り消しますか？'
  const note =
    action === 'complete'
      ? '予約の内容で施術記録を作ります。'
      : 'この予約の施術記録は、直した内容も含めて削除されます。'

  return (
    <Dialog ref={dialogRef} label={title} submitting={submitting} onClose={onClose}>
      <p className="text-sm text-gray-800">
        {isEarly && 'まだ来店の時刻になっていません。'}
        {title}
        {note}
      </p>
      <div className="my-4 bg-gray-50 border border-gray-200 rounded px-3 py-2 text-sm text-gray-700 break-words">
        <p className="font-medium">{res.nameKana} 様</p>
        <p>
          {jaDate(res.date)}
          {timeRange(res)}
        </p>
        <p>{menuNames(res)}</p>
        <p>{total(res)}</p>
      </div>
      <div className="flex justify-end gap-3">
        <SecondaryButton type="button" onClick={() => dialogRef.current?.close()} disabled={submitting}>
          やめる
        </SecondaryButton>
        <PrimaryButton type="button" onClick={() => onConfirm(dialogRef.current)} disabled={submitting}>
          {submitting ? '保存しています…' : action === 'complete' ? '来店完了にする' : '取り消す'}
        </PrimaryButton>
      </div>
    </Dialog>
  )
}

// ---------- page ----------

// What is on the screen now. It stays while the next list is loading.
type Shown = {
  today: string
  from: string | undefined // undefined: the newest reservations
  reservations: AdminReservation[]
}

function Reservations() {
  const { slug } = useParams<{ slug: string }>()
  const pathname = usePathname()
  const router = useRouter()
  const searchParams = useSearchParams()
  const isRecent = searchParams.get('view') === 'recent'
  const from = searchParams.get('from')

  const [shown, setShown] = useState<Shown | null>(null)
  const [loading, setLoading] = useState(true)
  const [loadFailed, setLoadFailed] = useState(false)
  const [problems, setProblems] = useState<Record<string, Problem>>({})
  // Shown below the button of that reservation
  const [message, setMessage] = useState<{ id: string; text: string } | null>(null)
  const [confirming, setConfirming] = useState<Omit<ConfirmProps, 'submitting' | 'onConfirm' | 'onClose'> | null>(null)
  const [submitting, setSubmitting] = useState(false)
  // the reservation whose button gets the focus next
  const [focusId, setFocusId] = useState<string | null>(null)
  const requestRef = useRef<AbortController | null>(null)

  const load = useCallback(async () => {
    requestRef.current?.abort()
    const request = new AbortController()
    requestRef.current = request
    setLoading(true)
    setMessage(null)

    const result = isRecent
      ? await listRecentReservations(slug, request.signal)
      : await listReservationsByDate(slug, from, request.signal)
    if (request.signal.aborted) return // another list was opened

    if (!result.ok && result.status === 400) {
      router.replace(pathname) // the date in the URL is wrong
      return
    }
    setLoading(false)
    setLoadFailed(!result.ok)
    if (result.ok) {
      setShown({ ...result.data, from: result.data.from })
      setProblems({})
    }
  }, [slug, isRecent, from, router, pathname])

  useEffect(() => {
    load()
    return () => requestRef.current?.abort()
  }, [load])

  useEffect(() => {
    if (focusId) document.getElementById(`action-${focusId}`)?.focus()
  }, [focusId])

  function openConfirm(res: AdminReservation, action: Action) {
    const startsAt = Date.parse(`${res.date}T${res.startTime}:00+09:00`)
    setMessage(null)
    setFocusId(null)
    setProblems((prev) => {
      const next = { ...prev }
      delete next[res.id]
      return next
    })
    setConfirming({ res, action, isEarly: action === 'complete' && Date.now() < startsAt })
  }

  async function handleConfirm(dialog: DialogHandle | null) {
    if (!confirming || submitting) return
    const { res, action } = confirming
    setSubmitting(true)
    const result = await changeReservationStatus(slug, res.id, action, res.version)
    setSubmitting(false)
    dialog?.close()

    if (!result.ok) {
      setProblems((prev) => ({ ...prev, [res.id]: problemFor(result.status) }))
      return
    }
    const updated = result.data.reservation
    if (action === 'complete' && updated.customerId && updated.treatmentRecordId) {
      router.push(`/admin/${slug}/customers/${updated.customerId}?record=${updated.treatmentRecordId}`)
      return
    }
    setShown(
      (prev) =>
        prev && {
          ...prev,
          reservations: prev.reservations.map((r) => (r.id === updated.id ? updated : r)),
        },
    )
    setMessage({
      id: updated.id,
      text: action === 'complete' ? '来店完了にしました。' : '来店完了を取り消しました。',
    })
    setFocusId(updated.id)
  }

  const renderCard = (res: AdminReservation, showDate = false) => (
    <ReservationCard
      key={res.id}
      res={res}
      slug={slug}
      showDate={showDate}
      message={message?.id === res.id ? message.text : ''}
      problem={problems[res.id]}
      onAction={(action) => openConfirm(res, action)}
      onReload={async () => {
        await load()
        setFocusId(res.id)
      }}
    />
  )

  return (
    <>
      <h2 className="text-xl font-semibold text-gray-800">予約</h2>

      <nav aria-label="予約の表示" className="flex gap-2 mb-4 border-b border-gray-200">
        <Tab href={pathname} current={!isRecent}>
          日付ごと
        </Tab>
        <Tab href={`${pathname}?view=recent`} current={isRecent}>
          新着
        </Tab>
      </nav>

      {/* Always present, so that screen readers notice the new text */}
      <div role="status" className="sr-only">
        {message?.text}
      </div>

      {loading && !shown && <p className="text-sm text-gray-500">読み込み中...</p>}

      {!loading && loadFailed && (
        <div className="space-y-2">
          <p className="text-sm text-gray-700">予約を取得できませんでした。</p>
          <SecondaryButton type="button" onClick={load}>
            もう一度試す
          </SecondaryButton>
        </div>
      )}

      {shown && !(loadFailed && !loading) && (
        // inert: nothing can be pressed while the next list is loading
        <div inert={loading} className={loading ? 'opacity-50' : undefined}>
          {shown.from === undefined ? (
            shown.reservations.length === 0 ? (
              <p className="text-sm text-gray-500">WEB予約はまだありません。</p>
            ) : (
              <ul className="space-y-3">{shown.reservations.map((res) => renderCard(res, true))}</ul>
            )
          ) : (
            <Week from={shown.from} today={shown.today} reservations={shown.reservations} renderCard={renderCard} />
          )}
        </div>
      )}

      {confirming && (
        <ConfirmDialog
          {...confirming}
          submitting={submitting}
          onConfirm={handleConfirm}
          onClose={() => setConfirming(null)}
        />
      )}
    </>
  )
}

function Tab({ href, current, children }: { href: string; current: boolean; children: string }) {
  return (
    <Link
      href={href}
      aria-current={current ? 'page' : undefined}
      className="min-h-[44px] flex items-center px-3 text-sm border-b-2 border-transparent text-gray-600 hover:text-gray-900 aria-[current=page]:border-blue-600 aria-[current=page]:text-blue-600"
    >
      {children}
    </Link>
  )
}

type WeekProps = {
  from: string
  today: string
  reservations: AdminReservation[]
  renderCard: (res: AdminReservation) => React.ReactNode
}

function Week({ from, today, reservations, renderCard }: WeekProps) {
  const pathname = usePathname()
  const href = (first: string) => (first === today ? pathname : `${pathname}?from=${first}`)
  const linkClass =
    'min-h-[44px] flex items-center border border-gray-300 bg-white hover:bg-gray-50 text-gray-700 text-sm px-3 rounded'

  return (
    <>
      <nav aria-label="週を選ぶ" className="flex flex-wrap items-center gap-2 mb-4">
        <Link href={href(addDays(from, -7))} className={linkClass}>
          前の週
        </Link>
        <Link href={pathname} className={linkClass}>
          今日から
        </Link>
        <Link href={href(addDays(from, 7))} className={linkClass}>
          次の週
        </Link>
        <p className="text-sm text-gray-700">
          {jaDate(from)}〜{jaDate(addDays(from, 6))}
        </p>
      </nav>

      <div className="space-y-6">
        {DAYS.map((n) => {
          const date = addDays(from, n)
          const items = reservations.filter((r) => r.date === date)
          const visits = items.filter((r) => r.kind === 'booking' && r.status !== 'cancelled')
          return (
            <section key={date}>
              <h3 className="flex items-center gap-2 mb-2 text-sm font-semibold text-gray-800">
                {jaDate(date)}
                {date === today && (
                  <span className="text-xs px-1.5 py-0.5 rounded bg-blue-600 text-white">今日</span>
                )}
                {items.length > 0 && <span className="font-normal text-gray-600">{visits.length}件</span>}
              </h3>
              {items.length === 0 ? (
                <p className="text-sm text-gray-500">予約はありません。</p>
              ) : (
                <ul className="space-y-2">{items.map((res) => renderCard(res))}</ul>
              )}
            </section>
          )
        })}
      </div>
    </>
  )
}

export default function ReservationsPage() {
  return (
    <Suspense fallback={<p className="text-sm text-gray-500">読み込み中...</p>}>
      <Reservations />
    </Suspense>
  )
}
