'use client'

import { Suspense, useCallback, useEffect, useRef, useState } from 'react'
import Link from 'next/link'
import { useParams, usePathname, useRouter, useSearchParams } from 'next/navigation'
import {
  changeReservationStatus,
  listRecentReservations,
  listReservationsByDate,
  type AdminReservation,
  type CustomerInfo,
  type TreatmentRecord,
} from '@/lib/admin/api'
import { addDays, formatJaDate, weekdayFromDate } from '@/lib/booking/dates'
import { formatDuration, formatPrice } from '@/lib/salon/format'
import { Dialog, LIST, PrimaryButton, RowArrow, SecondaryButton, Skeleton, type DialogHandle } from '@/components/admin/ui'
import { CustomerPanel } from '@/components/admin/CustomerPanel'
import { useCloseOnBlank } from '@/components/admin/useCloseOnBlank'
import { useIsOpenRef } from '@/components/admin/useIsOpenRef'
import { useReturnToRow } from '@/components/admin/useReturnToRow'

type Action = 'complete' | 'reopen'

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

type RowProps = {
  res: AdminReservation
  showDate?: boolean
  message: string
  problem: Problem | undefined
  isSelected: boolean
  customerHref: string | null
  onAction: (action: Action) => void
  onReload: () => void
}

function ReservationRow({
  res,
  showDate = false,
  message,
  problem,
  isSelected,
  customerHref,
  onAction,
  onReload,
}: RowProps) {
  const when = `${showDate ? jaDate(res.date) : ''}${timeRange(res)}`

  if (res.kind === 'block') {
    return (
      <li className="px-4 py-3 bg-gray-100 text-sm text-gray-700">
        <p className="font-medium">{when}</p>
        <p>予約不可</p>
        <p>担当：{res.staffName}</p>
      </li>
    )
  }

  const action: Action | null =
    res.status === 'confirmed' ? 'complete' : res.status === 'completed' ? 'reopen' : null

  return (
    // The link covers the whole row. What can be pressed besides it is above it (z-10).
    <li
      className={`@container relative px-4 py-3 text-sm text-gray-700 ${isSelected ? 'bg-blue-50' : 'bg-white hover:bg-gray-50'}`}
    >
      <div className="@lg:flex @lg:items-start @lg:justify-between @lg:gap-4">
        <div className="min-w-0 flex-1 break-words pr-6">
          <p className="flex flex-wrap items-center gap-2 font-medium text-gray-800">
            {when}
            {res.status === 'completed' && <span className="text-xs text-green-700">来店完了</span>}
            {res.status === 'cancelled' && (
              <span className="text-xs px-1.5 py-0.5 rounded bg-gray-600 text-white">取消</span>
            )}
          </p>
          {customerHref && (
            <Link
              id={`row-link-${res.id}`}
              href={customerHref}
              scroll={false}
              aria-current={isSelected ? 'true' : undefined}
              className="block text-base text-gray-800 focus:outline-none after:absolute after:inset-0 focus-visible:after:ring-2 focus-visible:after:ring-inset focus-visible:after:ring-blue-600"
            >
              {res.nameKana} 様
            </Link>
          )}
          <p>{menuNames(res)}</p>
          <p>{total(res)}</p>
          <p>
            担当：{res.staffName}
            {res.isNominated && '（指名）'}
          </p>
        </div>
        {action && (
          <SecondaryButton
            id={`action-${res.id}`}
            type="button"
            onClick={() => onAction(action)}
            tone={action === 'complete' ? 'success' : 'danger'}
            className="relative z-10 mt-2 w-full @lg:mt-0 @lg:mr-6 @lg:w-auto @lg:shrink-0"
            data-leave
          >
            {action === 'complete' ? '来店完了にする' : '来店完了を取り消す'}
          </SecondaryButton>
        )}
      </div>
      <RowArrow />

      <div className="relative">
        <details className="relative z-10 w-fit max-w-full">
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
        {/* Beside "詳しく見る", so that nothing below moves */}
        {message && (
          <p aria-hidden className="absolute right-0 top-0 flex h-11 items-center text-xs text-green-700">
            {message}
          </p>
        )}
      </div>

      {problem && (
        <div role="alert" className="relative z-10 mt-2 text-red-700 bg-red-50 border border-red-200 rounded px-3 py-2">
          <p>{problem.text}</p>
          {problem.canReload && (
            <button type="button" onClick={onReload} className="min-h-[44px] underline" data-leave>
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
  const selectedReservation = searchParams.get('reservation')
  const selectedCustomer = searchParams.get('customer')
  const selectedRecord = searchParams.get('record')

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
  // Changing this makes the panel start again, because a record was made or deleted
  const [panelVersion, setPanelVersion] = useState(0)
  // A button of the list made the panel start again, and keeps the focus
  const [keepFocus, setKeepFocus] = useState(false)
  const requestRef = useRef<AbortController | null>(null)
  const isOpenRef = useIsOpenRef()
  // Changing this loads the same list again
  const [loadCount, setLoadCount] = useState(0)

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
    requestRef.current = null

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
  }, [load, loadCount])

  useEffect(() => {
    if (focusId) document.getElementById(`action-${focusId}`)?.focus()
  }, [focusId])

  // The current view and dates, with something else on the right
  function hrefWith(selection: { reservation?: string | null; customer?: string; record?: string }): string {
    const params = new URLSearchParams()
    for (const [key, value] of Object.entries({ view: searchParams.get('view'), from, ...selection })) {
      if (value) params.set(key, value)
    }
    const query = params.toString()
    return query ? `${pathname}?${query}` : pathname
  }

  useReturnToRow(selectedCustomer ? selectedReservation : null)
  useCloseOnBlank(selectedCustomer ? hrefWith({}) : null)

  useEffect(() => {
    setKeepFocus(false)
  }, [selectedCustomer, selectedReservation])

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
    // The browser can go back while the dialog is open
    if (!isOpenRef.current) return
    setSubmitting(false)
    dialog?.close()

    if (!result.ok) {
      setProblems((prev) => ({ ...prev, [res.id]: problemFor(result.status) }))
      return
    }
    const updated = result.data.reservation

    // Update the reservation in the list
    setShown(
      (prev) =>
        prev && {
          ...prev,
          reservations: prev.reservations.map((r) => (r.id === updated.id ? updated : r)),
        },
    )

    if (updated.customerId === selectedCustomer) {
      setPanelVersion((v) => v + 1)
      setKeepFocus(true)
    }
    if (action === 'complete' && updated.customerId && updated.treatmentRecordId) {
      router.push(
        hrefWith({ reservation: updated.id, customer: updated.customerId, record: updated.treatmentRecordId }),
        { scroll: false },
      )
      return
    }
    setMessage({
      id: updated.id,
      text: action === 'complete' ? '来店完了にしました。' : '来店完了を取り消しました。',
    })
    setFocusId(updated.id)
  }

  function handleCustomerSaved(customer: CustomerInfo, isOpen: boolean) {
    reloadIfOld(isOpen)
    if (!isOpen) return
    setShown(
      (prev) =>
        prev && {
          ...prev,
          reservations: prev.reservations.map((r) =>
            r.customerId === customer.id
              ? { ...r, nameKana: customer.nameKana, phone: customer.phone }
              : r,
          ),
        },
    )
  }

  // Undoing the visit needs the version that the save has just made
  function handleRecordSaved(record: TreatmentRecord, isOpen: boolean) {
    reloadIfOld(isOpen)
    const version = record.reservationVersion
    if (!isOpen || version === null) return
    setShown(
      (prev) =>
        prev && {
          ...prev,
          reservations: prev.reservations.map((r) => (r.id === record.reservationId ? { ...r, version } : r)),
        },
    )
  }

  // A list that was requested before a save would not have the change. A late answer can be
  // older than another save.
  function reloadIfOld(isOpen: boolean) {
    if (requestRef.current || !isOpen) setLoadCount((n) => n + 1)
  }

  const renderRow = (res: AdminReservation, showDate = false) => (
    <ReservationRow
      key={res.id}
      res={res}
      showDate={showDate}
      message={message?.id === res.id ? message.text : ''}
      problem={problems[res.id]}
      isSelected={!!selectedCustomer && res.id === selectedReservation}
      customerHref={res.customerId && hrefWith({ reservation: res.id, customer: res.customerId })}
      onAction={(action) => openConfirm(res, action)}
      onReload={async () => {
        // The right side too: what someone else wrote must be seen before it is deleted
        setPanelVersion((v) => v + 1)
        setKeepFocus(true)
        await load()
        setFocusId(res.id)
      }}
    />
  )

  return (
    // Below lg only one column is visible. The list is hidden, not removed, so that it
    // does not load again.
    <div>
      <div className={`mb-4 flex flex-wrap items-center gap-x-6 gap-y-2 ${selectedCustomer ? 'max-lg:hidden' : ''}`}>
        <h2 className="text-xl font-semibold text-gray-800">予約</h2>

        <nav aria-label="予約の表示" className="flex rounded-full border border-gray-300">
          <Tab href={pathname} current={!isRecent}>
            日付ごと
          </Tab>
          <Tab href={`${pathname}?view=recent`} current={isRecent}>
            新着
          </Tab>
        </nav>
      </div>

      <div className="lg:flex lg:gap-6">
        <div className={`min-w-0 ${selectedCustomer ? 'max-lg:hidden lg:w-72 lg:shrink-0' : 'flex-1'}`}>
          {/* Always present, so that screen readers notice the new text */}
          <div role="status" className="sr-only">
            {message?.text}
          </div>

          {loading && !shown && <ListSkeleton />}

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
                  <ul className={LIST}>{shown.reservations.map((res) => renderRow(res, true))}</ul>
                )
              ) : (
                <Week from={shown.from} today={shown.today} reservations={shown.reservations} renderRow={renderRow} />
              )}
            </div>
          )}
        </div>

        {selectedCustomer && (
          <CustomerPanel
            key={`${selectedCustomer}-${panelVersion}`}
            slug={slug}
            customerId={selectedCustomer}
            closeHref={hrefWith({})}
            backLink={
              <Link
                href={hrefWith({})}
                scroll={false}
                className="min-h-[44px] inline-flex items-center text-sm text-blue-600 hover:text-blue-800 underline lg:hidden"
              >
                予約の一覧へ
              </Link>
            }
            customerHref={(id) => hrefWith({ reservation: selectedReservation, customer: id })}
            focusName={!keepFocus}
            newRecordId={selectedRecord}
            onRecordOpened={() =>
              window.history.replaceState(
                null,
                '',
                hrefWith({ reservation: selectedReservation, customer: selectedCustomer }),
              )
            }
            onCustomerSaved={handleCustomerSaved}
            onRecordSaved={handleRecordSaved}
          />
        )}
      </div>

      {confirming && (
        <ConfirmDialog
          {...confirming}
          submitting={submitting}
          onConfirm={handleConfirm}
          onClose={() => setConfirming(null)}
        />
      )}
    </div>
  )
}

// The same shape as a week without reservations
function ListSkeleton() {
  return (
    <div role="status">
      <span className="sr-only">読み込み中...</span>
      <div className="flex flex-wrap items-center gap-2 mb-4">
        <Skeleton className="h-11 w-17" />
        <Skeleton className="h-11 w-20" />
        <Skeleton className="h-11 w-17" />
        <Skeleton className="h-5 w-48" />
      </div>
      <div className="space-y-6">
        {DAYS.map((n) => (
          <div key={n}>
            <Skeleton className="mb-2 h-5 w-28" />
            <Skeleton className="h-5 w-40" />
          </div>
        ))}
      </div>
    </div>
  )
}

function Tab({ href, current, children }: { href: string; current: boolean; children: string }) {
  return (
    <Link
      href={href}
      aria-current={current ? 'page' : undefined}
      className="min-h-[44px] flex items-center px-4 text-sm text-gray-600 hover:text-gray-900 rounded-full aria-[current=page]:bg-blue-100 aria-[current=page]:text-blue-800 aria-[current=page]:font-semibold"
    >
      {children}
    </Link>
  )
}

type WeekProps = {
  from: string
  today: string
  reservations: AdminReservation[]
  renderRow: (res: AdminReservation) => React.ReactNode
}

function Week({ from, today, reservations, renderRow }: WeekProps) {
  const pathname = usePathname()
  const href = (first: string) => (first === today ? pathname : `${pathname}?from=${first}`)
  const linkClass =
    'min-h-[44px] flex items-center border border-gray-300 bg-white hover:bg-gray-50 text-gray-700 text-sm px-3 rounded-full'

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
                <ul className={LIST}>{items.map((res) => renderRow(res))}</ul>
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
    <Suspense>
      <Reservations />
    </Suspense>
  )
}
