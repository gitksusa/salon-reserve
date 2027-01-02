'use client'

import { Suspense, useCallback, useEffect, useRef, useState } from 'react'
import Link from 'next/link'
import { useParams, usePathname, useRouter, useSearchParams } from 'next/navigation'
import {
  getSchedule,
  listRecentReservations,
  listReservationsByDate,
  reopenReservation,
  type AdminReservation,
  type AdminReservationList,
  type AdminSchedule,
  type CustomerInfo,
  type TreatmentRecord,
} from '@/lib/admin/api'
import { addDays, formatJaDate, weekdayFromDate } from '@/lib/booking/dates'
import { formatDuration, formatPrice } from '@/lib/salon/format'
import {
  ApiErrorMessage,
  Dialog,
  LIST,
  LOGIN_EXPIRED_ON_REFRESH,
  PrimaryButton,
  RowArrow,
  SecondaryButton,
  Skeleton,
  type DialogHandle,
} from '@/components/admin/ui'
import { CustomerPanel, type Editing } from '@/components/admin/CustomerPanel'
import { DraftBadge } from '@/components/admin/ReservationMarks'
import { Schedule, ScheduleControls, ScheduleSkeleton } from '@/components/admin/Schedule'
import { ThisReservation } from '@/components/admin/ThisReservation'
import { useCloseOnBlank } from '@/components/admin/useCloseOnBlank'
import { useIsLg } from '@/components/admin/useIsLg'
import { useIsOpenRef } from '@/components/admin/useIsOpenRef'
import { useReturnToRow } from '@/components/admin/useReturnToRow'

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
      return { text: '予約が見つかりませんでした。読み直してください。', canReload: true }
    case 409:
      return {
        text: 'ほかの画面で変更されています。読み直して、もう一度確かめてください。',
        canReload: true,
      }
    case 503:
      return { text: '混み合っています。少し待ってから、もう一度押してください。', canReload: false }
    default:
      return {
        text: '保存できたか確認できませんでした。読み直して確かめてください。',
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
  isCompleting: boolean // its record is open
  customerHref: string | null
  onComplete: () => void
  onReopen: () => void
  onReload: () => void
}

function ReservationRow({
  res,
  showDate = false,
  message,
  problem,
  isSelected,
  isCompleting,
  customerHref,
  onComplete,
  onReopen,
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

  return (
    // The link covers the whole row. What can be pressed besides it is above it (z-10).
    <li
      className={`@container relative px-4 py-3 text-sm text-gray-700 ${isSelected ? 'bg-blue-50' : 'bg-white hover:bg-gray-50'}`}
    >
      <div className="@lg:flex @lg:items-start @lg:justify-between @lg:gap-4">
        <div className="min-w-0 flex-1 break-words pr-6">
          <p className="flex flex-wrap items-center gap-2 font-medium text-gray-800">
            {when}
            {res.status === 'confirmed' && res.draft && <DraftBadge />}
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
        {res.status === 'confirmed' && (
          <SecondaryButton
            id={`action-${res.id}`}
            type="button"
            onClick={onComplete}
            disabled={isCompleting}
            tone="success"
            className="relative z-10 mt-2 w-full @lg:mt-0 @lg:mr-6 @lg:w-auto @lg:shrink-0"
            data-leave
          >
            {res.draft ? '記録の続きを書く' : '来店完了にする'}
          </SecondaryButton>
        )}
        {res.status === 'completed' && (
          <SecondaryButton
            id={`action-${res.id}`}
            type="button"
            onClick={onReopen}
            tone="danger"
            className="relative z-10 mt-2 w-full @lg:mt-0 @lg:mr-6 @lg:w-auto @lg:shrink-0"
            data-leave
          >
            来店完了を取り消す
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

      {problem && <ProblemMessage problem={problem} onReload={onReload} />}
    </li>
  )
}

type ProblemMessageProps = {
  problem: Problem
  isDisabled?: boolean
  onReload: () => void
}

function ProblemMessage({ problem, isDisabled, onReload }: ProblemMessageProps) {
  return (
    <div role="alert" className="relative z-10 mt-2 text-red-700 bg-red-50 border border-red-200 rounded px-3 py-2">
      <p>{problem.text}</p>
      {problem.canReload && (
        <button
          type="button"
          onClick={onReload}
          disabled={isDisabled}
          className="min-h-[44px] underline disabled:opacity-50"
          data-leave
        >
          読み直す
        </button>
      )}
    </div>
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
  submitting: boolean
  onConfirm: (dialog: DialogHandle | null) => void
  onClose: () => void
}

function ConfirmDialog({ res, submitting, onConfirm, onClose }: ConfirmProps) {
  const dialogRef = useRef<DialogHandle>(null)

  return (
    <Dialog ref={dialogRef} label="来店完了を取り消しますか？" submitting={submitting} onClose={onClose}>
      <p className="text-sm text-gray-800">
        来店完了を取り消しますか？この予約の施術記録は、直した内容も含めて削除されます。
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
          {submitting ? '保存しています…' : '取り消す'}
        </PrimaryButton>
      </div>
    </Dialog>
  )
}

// ---------- page ----------

const VIEWS = ['schedule', 'list', 'recent'] as const

// What is on the screen now. It stays while the next one is loading.
type Shown = {
  period: string // what was asked for
  now: string
  today: string
  reservations: AdminReservation[]
} & ({ view: 'schedule'; schedule: AdminSchedule; receivedAt: number } | { view: 'list'; from: string } | { view: 'recent' })

function periodOf(view: string | null, from: string | null, days: string | null): string {
  return [view, from, days].join()
}

function isScheduleData(data: AdminReservationList | AdminSchedule): data is AdminSchedule {
  return 'days' in data
}

function Reservations() {
  const { slug } = useParams<{ slug: string }>()
  const pathname = usePathname()
  const router = useRouter()
  const searchParams = useSearchParams()
  const view = VIEWS.find((v) => v === searchParams.get('view')) ?? null
  const isSchedule = view === 'schedule'
  const from = searchParams.get('from')
  const days = searchParams.get('days')
  const selectedReservation = searchParams.get('reservation')
  const selectedCustomer = searchParams.get('customer')
  const isCompleting = searchParams.get('complete') === '1'
  const isLg = useIsLg()

  const [shown, setShown] = useState<Shown | null>(null)
  const [loading, setLoading] = useState(true)
  const [loadFailed, setLoadFailed] = useState(false)
  const [problems, setProblems] = useState<Record<string, Problem>>({})
  // Shown below the button of that reservation
  const [message, setMessage] = useState<{ id: string; text: string } | null>(null)
  const [isRefreshed, setIsRefreshed] = useState(false)
  const [isLoginExpired, setIsLoginExpired] = useState(false)
  const [confirming, setConfirming] = useState<AdminReservation | null>(null)
  const [submitting, setSubmitting] = useState(false)
  // the reservation whose button gets the focus next
  const [focusId, setFocusId] = useState<string | null>(null)
  // Changing this makes the panel start again, because a record was made or deleted
  const [panelVersion, setPanelVersion] = useState(0)
  // The reservation whose record is open
  const [openedVisit, setOpenedVisit] = useState<AdminReservation | null>(null)
  // The record that was just made. The right side shows a message and moves the focus to it.
  const [completedRecordId, setCompletedRecordId] = useState<string | null>(null)
  // A button of the list made the panel start again, and keeps the focus
  const [keepFocus, setKeepFocus] = useState(false)
  // The form that is open on the right
  const [editing, setEditing] = useState<Editing>(null)
  const editingRef = useRef<Editing>(null)
  // The reservation of the schedule whose popover is open
  const [popoverId, setPopoverId] = useState<string | null>(null)
  // The records on the right. null while there are none to see.
  const recordsRef = useRef<TreatmentRecord[] | null>(null)
  const requestRef = useRef<AbortController | null>(null)
  const isLoadingRef = useRef(false)
  const isOpenRef = useIsOpenRef()
  // Changing this loads the same list again
  const [loadCount, setLoadCount] = useState(0)

  // Once, by the width at that time. A link without "view" comes from the menu or the login page.
  useEffect(() => {
    if (view) return
    const params = new URLSearchParams(searchParams)
    params.set('view', window.matchMedia('(min-width: 1024px)').matches ? 'schedule' : 'list')
    router.replace(`${pathname}?${params}`, { scroll: false })
  }, [view, searchParams, router, pathname])

  // isQuiet: after a save, without covering the list or removing messages.
  // It returns whether the newest data is shown.
  const load = useCallback(
    async (isQuiet = false): Promise<boolean> => {
      if (!view) return false
      requestRef.current?.abort()
      const request = new AbortController()
      requestRef.current = request
      if (!isQuiet) {
        isLoadingRef.current = true
        setLoading(true)
        setMessage(null)
        setIsRefreshed(false)
        setIsLoginExpired(false)
      }

      const result =
        view === 'schedule'
          ? await getSchedule(slug, from, days, request.signal)
          : view === 'list'
            ? await listReservationsByDate(slug, from, request.signal)
            : await listRecentReservations(slug, request.signal)
      if (request.signal.aborted) return false // another list was opened
      requestRef.current = null

      if (!result.ok) {
        if (!isLoadingRef.current) return false // what is shown stays
        if (result.status === 400 && (from !== null || days !== null)) {
          router.replace(`${pathname}?view=${view}`) // the date in the URL is wrong
          return false
        }
        if (result.status === 401 && !isQuiet && !editingRef.current) {
          window.location.replace('/login')
          return false
        }
      }
      // A quiet load can have replaced one that covers the list
      isLoadingRef.current = false
      setLoading(false)
      if (!result.ok && result.status === 401) {
        setIsLoginExpired(true)
        return false
      }
      setLoadFailed(!result.ok)
      if (!result.ok) return false

      const { now, today, reservations } = result.data
      const common = { period: periodOf(view, from, days), now, today, reservations }
      if (isScheduleData(result.data)) {
        setShown({ ...common, view: 'schedule', schedule: result.data, receivedAt: Date.now() })
      } else if (result.data.from) {
        setShown({ ...common, view: 'list', from: result.data.from })
      } else {
        setShown({ ...common, view: 'recent' })
      }
      if (!isQuiet) setProblems({})
      return true
    },
    [slug, view, from, days, router, pathname],
  )
  // What is on the screen after a save can be another period than before it
  const loadRef = useRef(load)
  useEffect(() => {
    loadRef.current = load
  }, [load])

  useEffect(() => {
    load()
    return () => requestRef.current?.abort()
  }, [load, loadCount])

  useEffect(() => {
    if (focusId) document.getElementById(`action-${focusId}`)?.focus()
  }, [focusId])

  useEffect(() => setPopoverId(null), [view, from, days, selectedCustomer])

  // The schedule makes room for a record. When it is back, the reservation must be in view.
  const isStowed = isSchedule && !!selectedCustomer && editing === 'record'
  const wasStowedRef = useRef(false)
  const focusesBarRef = useRef(false)
  useEffect(() => {
    const wasStowed = wasStowedRef.current
    wasStowedRef.current = isStowed
    if (isStowed || !wasStowed) return
    const bar = document.getElementById(`row-link-${selectedReservation}`)
    bar?.scrollIntoView({ block: 'nearest' })
    if (focusesBarRef.current) bar?.focus({ preventScroll: true })
    focusesBarRef.current = false
  }, [isStowed, selectedReservation])

  // The current view and dates, with something else on the right
  function hrefWith(selection: { reservation?: string | null; customer?: string | null; complete?: string }): string {
    const params = new URLSearchParams()
    for (const [key, value] of Object.entries({ view, from, days, ...selection })) {
      if (value) params.set(key, value)
    }
    const query = params.toString()
    return query ? `${pathname}?${query}` : pathname
  }

  // The URL can be old: the visit may be completed by now. Once the record is open it stays,
  // also when the list is loaded again, so that what was typed is not lost.
  const isSelectedVisit = (r: AdminReservation) => r.id === selectedReservation && r.customerId === selectedCustomer
  const completing = !isCompleting
    ? null
    : openedVisit && isSelectedVisit(openedVisit)
      ? openedVisit
      : (shown?.reservations.find((r) => isSelectedVisit(r) && r.status === 'confirmed') ?? null)
  useEffect(() => setOpenedVisit(completing), [completing])

  // Without this, undoing the visit on another screen would open the record later, over
  // another form.
  const isCompleteOld =
    isCompleting && !completing && !loading && !loadFailed && shown?.period === periodOf(view, from, days)
  const withoutComplete = hrefWith({ reservation: selectedReservation, customer: selectedCustomer })
  useEffect(() => {
    if (isCompleteOld) router.replace(withoutComplete, { scroll: false })
  }, [isCompleteOld, withoutComplete, router])

  useReturnToRow(selectedCustomer ? selectedReservation : null)
  useCloseOnBlank(selectedCustomer ? hrefWith({}) : null)

  useEffect(() => {
    setKeepFocus(false)
    setCompletedRecordId(null)
  }, [selectedCustomer, selectedReservation])

  function changeEditing(next: Editing) {
    editingRef.current = next
    setEditing(next)
  }

  function updateShown(change: (r: AdminReservation) => AdminReservation) {
    setShown((prev) => prev && { ...prev, reservations: prev.reservations.map(change) })
  }

  // An answer can be late, after the list was loaded with what someone else did next
  function showSaved(saved: AdminReservation) {
    updateShown((r) => (r.id === saved.id && r.version <= saved.version ? saved : r))
  }

  function clearMessages(res: AdminReservation) {
    setMessage(null)
    setFocusId(null)
    setProblems((prev) => {
      const next = { ...prev }
      delete next[res.id]
      return next
    })
  }

  // Nothing is saved yet: the record opens on the right, and saving it completes the visit
  function openComplete(res: AdminReservation) {
    clearMessages(res)
    router.push(hrefWith({ reservation: res.id, customer: res.customerId, complete: '1' }), { scroll: false })
  }

  // The left side can be newer than the record on the right. What is not seen must not be deleted.
  function openReopen(res: AdminReservation) {
    clearMessages(res)
    const records = res.customerId === selectedCustomer ? recordsRef.current : null
    if (!records) {
      setConfirming(res)
      return
    }
    const version = records.find((r) => r.reservationId === res.id)?.reservationVersion
    if (version) setConfirming({ ...res, version })
    else setProblems((prev) => ({ ...prev, [res.id]: problemFor(409) }))
  }

  async function handleConfirm(dialog: DialogHandle | null) {
    if (!confirming || submitting) return
    const res = confirming
    setSubmitting(true)
    const result = await reopenReservation(slug, res.id, res.version)
    // The browser can go back while the dialog is open
    if (!isOpenRef.current) return
    setSubmitting(false)
    dialog?.close()

    if (!result.ok) {
      setProblems((prev) => ({ ...prev, [res.id]: problemFor(result.status) }))
      return
    }
    const updated = result.data.reservation

    showSaved(updated)
    // An answer that is on its way still has the visit as completed
    if (isSchedule || requestRef.current) loadRef.current(true)

    if (updated.customerId === selectedCustomer) {
      setCompletedRecordId(null)
      setPanelVersion((v) => v + 1)
      setKeepFocus(true)
    }
    setMessage({ id: updated.id, text: '来店完了を取り消しました。' })
    setFocusId(updated.id)
  }

  function handleCustomerSaved(customer: CustomerInfo, isOpen: boolean) {
    reloadAfterSave(isOpen)
    if (!isOpen) return
    // Not the notes: they can have a phone number, which the lists may have to hide
    updateShown((r) =>
      r.customerId === customer.id ? { ...r, nameKana: customer.nameKana, phone: customer.phone } : r,
    )
  }

  function handleDraftSaved(updated: AdminReservation, isOpen: boolean) {
    reloadIfOld(isOpen)
    if (!isOpen) return
    showSaved(updated)
    setOpenedVisit(updated)
  }

  function handleCompleted(updated: AdminReservation, isOpen: boolean) {
    reloadAfterSave(isOpen)
    if (!isOpen) return
    showSaved(updated)
    setOpenedVisit(null)
    setCompletedRecordId(updated.treatmentRecordId)
    setPanelVersion((v) => v + 1)
    closeComplete()
  }

  function closeComplete() {
    router.replace(withoutComplete, { scroll: false })
  }

  // Undoing the visit needs the version that the save has just made
  function handleRecordSaved(record: TreatmentRecord, isOpen: boolean) {
    const listed = shown?.reservations.find((r) => r.id === record.reservationId)
    // The visit was completed on another screen after the list was loaded
    if (listed && listed.treatmentRecordId !== record.id) {
      setLoadCount((n) => n + 1)
      return
    }
    reloadAfterSave(isOpen)
    const version = record.reservationVersion
    if (!isOpen || version === null) return
    updateShown((r) => (r.id === record.reservationId && r.version < version ? { ...r, version } : r))
  }

  // A list that was requested before a save would not have the change. A late answer can be
  // older than another save.
  function reloadIfOld(isOpen: boolean) {
    if (requestRef.current || !isOpen) setLoadCount((n) => n + 1)
  }

  // The schedule also shows the notes and the last visit at the other reservations of the customer
  function reloadAfterSave(isOpen: boolean) {
    if (isSchedule && isOpen) loadRef.current(true)
    else reloadIfOld(isOpen)
  }

  // The right side too: what someone else wrote must be seen before it is deleted
  function restartPanel() {
    setCompletedRecordId(null)
    setPanelVersion((v) => v + 1)
    setKeepFocus(true)
  }

  async function handleReload(res: AdminReservation) {
    setFocusId(null)
    restartPanel()
    await load()
    setFocusId(res.id)
  }

  async function handleRefresh() {
    if (loading) return
    if (selectedCustomer && !editing) restartPanel()
    if (await load()) setIsRefreshed(true)
  }

  function handleBackToSchedule() {
    if (!isLg) {
      router.replace(hrefWith({}), { scroll: false }) // the customer would cover the schedule
      return
    }
    focusesBarRef.current = true
    if (completing) closeComplete()
    else restartPanel()
  }

  // A bar of the schedule was pressed
  function handleSelect(res: AdminReservation) {
    if (!selectedCustomer) setPopoverId((id) => (id === res.id ? null : res.id))
    else if (!isSelectedVisit(res)) {
      router.push(hrefWith({ reservation: res.id, customer: res.customerId }), { scroll: false })
    }
  }


  const renderRow = (res: AdminReservation, showDate = false) => (
    <ReservationRow
      key={res.id}
      res={res}
      showDate={showDate}
      message={message?.id === res.id ? message.text : ''}
      problem={problems[res.id]}
      isSelected={!!selectedCustomer && res.id === selectedReservation}
      isCompleting={res.id === completing?.id}
      customerHref={res.customerId && hrefWith({ reservation: res.id, customer: res.customerId })}
      onComplete={() => openComplete(res)}
      onReopen={() => openReopen(res)}
      onReload={() => handleReload(res)}
    />
  )

  const schedule = shown?.view === 'schedule' ? shown : null
  const visit = schedule?.reservations.find(isSelectedVisit)
  const renderVisit = (res: AdminReservation, isPanelLoading: boolean, form: Editing) => (
    <ThisReservation
      res={res}
      hasActions={form !== 'record'}
      isDisabled={form === 'customer'}
      isLoading={isPanelLoading}
      message={message?.id === res.id ? message.text : ''}
      problem={
        problems[res.id] && (
          <ProblemMessage
            problem={problems[res.id]!}
            isDisabled={form !== null}
            onReload={() => handleReload(res)}
          />
        )
      }
      onComplete={() => openComplete(res)}
      onReopen={() => openReopen(res)}
    />
  )

  const isListShown = !!shown && !(loadFailed && !loading)
  const controls = schedule && isListShown && !isStowed && (
    // Not inert, so that a link keeps the focus while its dates are loading
    <div className={`${selectedCustomer ? 'max-lg:hidden' : ''} ${loading ? 'opacity-50' : ''}`}>
      <ScheduleControls
        from={schedule.schedule.from}
        days={schedule.schedule.days}
        hasExplicitFrom={!!from}
        hrefFor={(first, count) =>
          `${pathname}?view=schedule${first ? `&from=${first}` : ''}${count > 1 ? `&days=${count}` : ''}`
        }
      />
    </div>
  )

  return (
    // Below lg only one column is visible. The list is hidden, not removed, so that it
    // does not load again.
    <div>
      {/* Always present, so that screen readers notice the new text */}
      <div role="status" className="sr-only">
        {message?.text}
        {isRefreshed && '最新の情報にしました。'}
      </div>

      <div className={`mb-4 flex flex-wrap items-center gap-x-3 gap-y-2 lg:gap-x-6 ${selectedCustomer ? 'max-lg:hidden' : ''}`}>
        <h2 className="text-xl font-semibold text-gray-800">予約</h2>

        <nav aria-label="予約の表示" className="flex rounded-full border border-gray-300">
          <Tab href={`${pathname}?view=schedule`} current={view === 'schedule'}>
            予定表
          </Tab>
          <Tab href={`${pathname}?view=list`} current={view === 'list'}>
            一覧
          </Tab>
          <Tab href={`${pathname}?view=recent`} current={view === 'recent'}>
            新着
          </Tab>
        </nav>

        <div className="ml-auto flex items-center gap-2 lg:gap-3">
          {shown?.now && <p className="w-min text-xs leading-tight text-gray-600 lg:w-auto">{shown.now.slice(11, 16)} 現在</p>}
          <button
            type="button"
            aria-label="更新"
            aria-disabled={loading || undefined}
            onClick={handleRefresh}
            data-popover-keep
            className="flex min-h-[44px] min-w-[44px] items-center justify-center gap-1.5 rounded-full border border-blue-600 text-sm font-medium text-blue-600 hover:bg-blue-50 aria-disabled:opacity-50 lg:px-4"
          >
            <svg aria-hidden width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
              <path d="M20 11a8 8 0 0 0-14.5-4L3 9.5M3 4v5.5h5.5M4 13a8 8 0 0 0 14.5 4L21 14.5M21 20v-5.5h-5.5" />
            </svg>
            <span className="max-lg:hidden">更新</span>
          </button>
        </div>
      </div>
      {isLoginExpired && (
        <div className="mb-4">
          <ApiErrorMessage message={LOGIN_EXPIRED_ON_REFRESH} />
        </div>
      )}

      {controls}

      <div className="lg:flex lg:gap-6">
        <div
          className={`min-w-0 ${isStowed ? 'hidden' : ''} ${
            !selectedCustomer ? 'flex-1' : isSchedule ? 'max-lg:hidden flex-1' : 'max-lg:hidden lg:w-72 lg:shrink-0'
          }`}
        >
          {loading && !shown && (
            <>
              <div className={view === 'schedule' ? undefined : view ? 'hidden' : 'max-lg:hidden'}>
                <ScheduleSkeleton />
              </div>
              <div className={view === 'schedule' ? 'hidden' : view ? undefined : 'lg:hidden'}>
                <ListSkeleton />
              </div>
            </>
          )}

          {!loading && loadFailed && (
            <div className="space-y-2">
              <p className="text-sm text-gray-700">予約を取得できませんでした。</p>
              <SecondaryButton type="button" onClick={() => load()}>
                もう一度試す
              </SecondaryButton>
            </div>
          )}

          {isListShown && (
            // inert: nothing can be pressed while the next list is loading
            <div inert={loading} className={loading ? 'opacity-50' : undefined}>
              {shown.view === 'schedule' ? (
                <Schedule
                  schedule={{ ...shown.schedule, reservations: shown.reservations }}
                  receivedAt={shown.receivedAt}
                  isCompact={!!selectedCustomer && isLg}
                  selectedId={visit?.id ?? null}
                  openId={popoverId}
                  onSelect={handleSelect}
                  onClosePopover={() => setPopoverId(null)}
                  customerHref={(res) => hrefWith({ reservation: res.id, customer: res.customerId })}
                  onComplete={openComplete}
                />
              ) : shown.view === 'list' ? (
                <Week from={shown.from} today={shown.today} reservations={shown.reservations} renderRow={renderRow} />
              ) : shown.reservations.length === 0 ? (
                <p className="text-sm text-gray-500">WEB予約はまだありません。</p>
              ) : (
                <ul className={LIST}>{shown.reservations.map((res) => renderRow(res, true))}</ul>
              )}
            </div>
          )}
        </div>

        {selectedCustomer && (
          // As high as the left side, so that what is in it can stay in view
          <div className={`flex min-w-0 flex-col ${isSchedule && !isStowed ? 'lg:w-[360px] lg:shrink-0' : 'flex-1'}`}>
            {isStowed && (
              <button
                type="button"
                onClick={handleBackToSchedule}
                data-leave
                className="mb-2 min-h-[44px] self-start text-sm text-blue-600 hover:text-blue-800 underline"
              >
                予定表へ戻る
              </button>
            )}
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
                  {isSchedule ? '予定表へ' : '予約の一覧へ'}
                </Link>
              }
              customerHref={(id) => hrefWith({ reservation: selectedReservation, customer: id })}
              focusName={!keepFocus}
              completing={completing}
              onCompleteCancel={closeComplete}
              completedRecordId={completedRecordId}
              onCompletedClose={() => setCompletedRecordId(null)}
              onCompleted={handleCompleted}
              onDraftSaved={handleDraftSaved}
              onCustomerSaved={handleCustomerSaved}
              onRecordSaved={handleRecordSaved}
              onEditingChange={changeEditing}
              isAlone={isStowed}
              reservation={visit && ((isPanelLoading, form) => renderVisit(visit, isPanelLoading, form))}
              recordsRef={recordsRef}
            />
          </div>
        )}
      </div>

      {confirming && (
        <ConfirmDialog
          res={confirming}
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
      className="min-h-[44px] flex items-center px-3 lg:px-4 text-sm text-gray-600 hover:text-gray-900 rounded-full aria-[current=page]:bg-blue-100 aria-[current=page]:text-blue-800 aria-[current=page]:font-semibold"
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
  const href = (first: string) => `${pathname}?view=list${first === today ? '' : `&from=${first}`}`
  const linkClass =
    'min-h-[44px] flex items-center border border-gray-300 bg-white hover:bg-gray-50 text-gray-700 text-sm px-3 rounded-full'

  return (
    <>
      <nav aria-label="週を選ぶ" className="flex flex-wrap items-center gap-2 mb-4">
        <Link href={href(addDays(from, -7))} className={linkClass}>
          前の週
        </Link>
        <Link href={href(today)} className={linkClass}>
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
