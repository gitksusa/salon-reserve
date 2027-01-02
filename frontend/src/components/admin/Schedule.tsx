'use client'

import { Fragment, useEffect, useRef, useState } from 'react'
import Link from 'next/link'
import type { AdminReservation, AdminSchedule } from '@/lib/admin/api'
import { addDays, formatJaDate, weekdayFromDate } from '@/lib/booking/dates'
import { DraftBadge, Mark, ReservationMarks } from '@/components/admin/ReservationMarks'
import { ReservationPopover } from '@/components/admin/ReservationPopover'
import { Skeleton } from '@/components/admin/ui'
import { useIsLg } from '@/components/admin/useIsLg'

const DAY_COUNTS = [1, 3, 7, 14, 30]
const WEEKDAYS = ['日', '月', '火', '水', '木', '金', '土']
const HOUR_WIDTH = 84 // px, below lg
const DAY_MINUTES = 24 * 60

// Above each row, so that scrollIntoView does not put it behind the row of the hours
const SCROLL_MARGIN = 'scroll-mt-12 scroll-mb-4'

type Kind = 'next' | 'late' | 'done' | 'block'

const KINDS: Record<Kind, { label: string; className: string }> = {
  next: { label: 'これから', className: 'bg-[#dce7fb] border-[#a9c1f2] text-[#1b3a8a]' },
  late: { label: '来店完了がまだ', className: 'bg-[#fdefd2] border-[#e3bd6c] text-[#7a4b00]' },
  done: { label: '来店完了', className: 'bg-[#ddf1e5] border-[#a3d3b7] text-[#17603b]' },
  block: { label: '予約不可', className: 'bg-[#e6e9f0] border-[#cbd2df] text-[#4f5a70]' },
}

function jaDate(date: string): string {
  return formatJaDate(date, weekdayFromDate(date))
}

// "10:30" → 630
function toMinutes(time: string): number {
  const [h = 0, m = 0] = time.split(':').map(Number)
  return h * 60 + m
}

// What ends at "00:00" or later, on the next day, is drawn until the end of the day
function endMinutes(start: string, end: string): number {
  return toMinutes(end) > toMinutes(start) ? toMinutes(end) : DAY_MINUTES
}

// The opening hours, and more when there are reservations outside of them
function hoursOf({ openTime, closeTime, reservations }: AdminSchedule): { first: number; count: number } {
  const first = Math.min(toMinutes(openTime), ...reservations.map((r) => toMinutes(r.startTime)))
  const last = Math.max(endMinutes(openTime, closeTime), ...reservations.map((r) => endMinutes(r.startTime, r.endTime)))
  const firstHour = Math.floor(first / 60)
  return { first: firstHour, count: Math.ceil(last / 60) - firstHour }
}

function kindOf(res: AdminReservation, today: string, nowMinutes: number): Kind {
  if (res.kind === 'block') return 'block'
  if (res.status === 'completed') return 'done'
  const isOver = res.date < today || (res.date === today && endMinutes(res.startTime, res.endTime) <= nowMinutes)
  return isOver ? 'late' : 'next'
}

// The day and the minutes of that day in Japan. The clock of the browser can be wrong, so only
// the time since the answer arrived is taken from it. The page can stay open past midnight.
function useNow(now: string, receivedAt: number): { today: string; nowMinutes: number } {
  const [clock, setClock] = useState(receivedAt)
  useEffect(() => {
    const timer = setInterval(() => setClock(Date.now()), 60_000)
    return () => clearInterval(timer)
  }, [])
  const minutes = toMinutes(now.slice(11, 16)) + Math.max(0, Math.floor((clock - receivedAt) / 60_000))
  return {
    today: addDays(now.slice(0, 10), Math.floor(minutes / DAY_MINUTES)),
    nowMinutes: minutes % DAY_MINUTES,
  }
}

// ---------- dates and days ----------

type ScheduleControlsProps = {
  from: string
  days: number
  // from: null for today
  hrefFor: (from: string | null, days: number) => string
  hasExplicitFrom: boolean
}

const CONTROL =
  'flex min-h-[44px] min-w-[44px] items-center justify-center rounded-lg border px-2 text-sm aria-[current]:border-blue-600 aria-[current]:bg-blue-100 aria-[current]:font-semibold aria-[current]:text-blue-800 border-gray-300 bg-white text-gray-700 hover:bg-gray-50'

export function ScheduleControls({ from, days, hrefFor, hasExplicitFrom }: ScheduleControlsProps) {
  return (
    <>
      <div className="mb-3 flex flex-wrap items-center justify-between gap-x-6 gap-y-2">
        <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
          <nav aria-label="期間を選ぶ" className="flex gap-1">
            <Link href={hrefFor(addDays(from, -days), days)} scroll={false} aria-label="前へ" className={CONTROL}>
              <Chevron points="12 4 6 10 12 16" />
            </Link>
            <Link href={hrefFor(null, days)} scroll={false} className={`${CONTROL} px-4`}>
              今日
            </Link>
            <Link href={hrefFor(addDays(from, days), days)} scroll={false} aria-label="次へ" className={CONTROL}>
              <Chevron points="8 4 14 10 8 16" />
            </Link>
          </nav>
          <p className="font-semibold text-gray-800">
            {jaDate(from)}
            {days > 1 && `〜${jaDate(addDays(from, days - 1))}`}
          </p>
        </div>
        <div role="group" aria-label="日数" className="flex gap-1">
          {DAY_COUNTS.map((n) => (
            <Link
              key={n}
              href={hrefFor(hasExplicitFrom ? from : null, n)}
              scroll={false}
              aria-current={n === days ? 'true' : undefined}
              className={CONTROL}
            >
              {n}日
            </Link>
          ))}
        </div>
      </div>
      <ul className="mb-3 flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-gray-600">
        {Object.values(KINDS).map(({ label, className }) => (
          <li key={label} className="flex items-center gap-1.5">
            <span aria-hidden className={`h-3 w-5 rounded border ${className}`} />
            {label}
          </li>
        ))}
        {(
          [
            ['要', 'ご要望'],
            ['問', '問診'],
            ['メ', 'メモ'],
          ] as const
        ).map(([char, label]) => (
          <li key={char} className="flex items-center gap-1.5">
            <Mark char={char} isDecorative />
            {label}
          </li>
        ))}
      </ul>
    </>
  )
}

function Chevron({ points }: { points: string }) {
  return (
    <svg aria-hidden width="20" height="20" viewBox="0 0 20 20" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round">
      <polyline points={points} />
    </svg>
  )
}

// ---------- table ----------

type ScheduleProps = {
  schedule: AdminSchedule
  receivedAt: number
  isCompact: boolean // the customer is open beside it
  selectedId: string | null // the reservation that is open on the right
  openId: string | null // the reservation whose popover is open
  onSelect: (res: AdminReservation) => void
  onClosePopover: () => void
  customerHref: (res: AdminReservation) => string
  onComplete: (res: AdminReservation) => void
}

// Do not put "@container", "transform" or "filter" on it or around it: the row of the hours
// and the popover below lg would be placed in another way.
export function Schedule({
  schedule,
  receivedAt,
  isCompact,
  selectedId,
  openId,
  onSelect,
  onClosePopover,
  customerHref,
  onComplete,
}: ScheduleProps) {
  const { from, days, staff, reservations, closedWeekdays } = schedule
  const isLg = useIsLg()
  const boxRef = useRef<HTMLDivElement>(null)
  const { today, nowMinutes } = useNow(schedule.now, receivedAt)
  const { first, count } = hoursOf(schedule)
  const left = (minutes: number) => ((minutes - first * 60) / (count * 60)) * 100
  const isSmall = days >= 14
  const isShort = isSmall || isCompact

  // Below lg it starts a little before the current time
  const startRef = useRef({ today, nowMinutes, first })
  useEffect(() => {
    startRef.current = { today, nowMinutes, first }
  })
  useEffect(() => {
    const start = startRef.current
    if (!boxRef.current || start.today < from || start.today >= addDays(from, days)) return
    boxRef.current.scrollLeft = ((start.nowMinutes - 60) / 60 - start.first) * HOUR_WIDTH
  }, [from, days])

  if (staff.length === 0) return <p className="text-sm text-gray-500">担当者がいません。</p>

  const opened = reservations.find((r) => r.id === openId)
  const popover = (res: AdminReservation, className: string, style?: React.CSSProperties) => (
    <ReservationPopover
      key={res.id}
      res={res}
      when={`${res.date === today ? '今日 ' : jaDate(res.date)}${res.startTime}〜${res.endTime}`}
      customerHref={customerHref(res)}
      onComplete={() => onComplete(res)}
      onClose={onClosePopover}
      boxRef={boxRef}
      isLg={isLg}
      className={className}
      style={style}
    />
  )

  const renderBar = (res: AdminReservation) => {
    const start = left(toMinutes(res.startTime))
    const end = left(endMinutes(res.startTime, res.endTime))
    const kind = KINDS[kindOf(res, today, nowMinutes)]
    const place = { left: `${start}%`, width: `${end - start}%` }
    const className = `absolute inset-y-1 overflow-hidden whitespace-nowrap rounded-md border px-1 text-left text-[13px] leading-tight ${kind.className}`
    if (res.kind === 'block') {
      return (
        <div key={res.id} data-keep style={place} className={`${className} flex items-center`}>
          {isShort ? '不可' : '予約不可'}
        </div>
      )
    }
    const isOpen = res.id === openId
    const isMarked = isOpen || res.id === selectedId
    const name = res.nameKana ?? ''
    return (
      <Fragment key={res.id}>
        <button
          id={`row-link-${res.id}`}
          type="button"
          aria-label={`${jaDate(res.date)}${res.startTime}〜${res.endTime}　${name} 様　${kind.label}${res.draft ? '　記録の途中' : ''}`}
          aria-haspopup="dialog"
          aria-expanded={isOpen}
          data-popover-keep
          data-leave={isCompact && res.id !== selectedId ? true : undefined}
          onClick={() => onSelect(res)}
          style={place}
          className={`${className} ${SCROLL_MARGIN} focus:outline-none focus-visible:ring-2 focus-visible:ring-blue-600 focus-visible:ring-offset-1 ${
            isMarked ? 'shadow-[inset_0_0_0_3px_#d42020]' : ''
          }`}
        >
          <span className="block truncate font-semibold">{isShort ? name.split(/\s/)[0] : name}</span>
          <span className="flex h-4 items-center gap-0.5 text-xs">
            {res.draft && <DraftBadge className="flex h-4 items-center px-1 text-[11px]" />}
            <ReservationMarks res={res} />
            {!isShort && <span className="truncate">{res.menus.map((m) => m.name).join('、')}</span>}
          </span>
        </button>
        {isOpen &&
          isLg &&
          popover(res, 'absolute top-full w-80', start < 50 ? { left: `${start}%` } : { right: `${100 - end}%` })}
      </Fragment>
    )
  }

  // Lines between the hours
  const lines = {
    backgroundImage: 'linear-gradient(to right, var(--color-gray-200) 1px, transparent 1px)',
    backgroundSize: `${100 / count}% 100%`,
  }

  return (
    <>
      {/* Below lg only the table moves, in both directions. At lg the page moves. */}
      <div
        ref={boxRef}
        className="max-lg:-mx-4 max-lg:max-h-[calc(100dvh-env(safe-area-inset-bottom)-5rem)] max-lg:overflow-auto max-lg:overscroll-x-contain"
      >
        <div className="max-lg:w-(--schedule-width)" style={{ '--schedule-width': `${56 + count * HOUR_WIDTH}px` } as React.CSSProperties}>
          <div data-keep className="sticky top-0 z-20 flex border-b border-gray-300 bg-gray-50 text-xs text-gray-500">
            <div className="sticky left-0 w-14 shrink-0 bg-gray-50 lg:static lg:w-[7.5rem] lg:self-center lg:pl-3">
              <span className="max-lg:hidden">日付・担当</span>
            </div>
            <div className="flex flex-1">
              {Array.from({ length: count }, (_, i) => (
                <div key={i} className="min-w-0 flex-1 basis-0 overflow-hidden whitespace-nowrap py-2 pl-1">
                  {first + i}
                  <span className={isCompact ? (count > 9 ? 'hidden' : 'max-xl:hidden') : undefined}>:00</span>
                </div>
              ))}
            </div>
          </div>

          {Array.from({ length: days }, (_, n) => {
            const date = addDays(from, n)
            const isToday = date === today
            const isClosed = closedWeekdays.includes(weekdayFromDate(date))
            const [, month, day] = date.split('-').map(Number)
            const background = isClosed ? 'bg-gray-50' : 'bg-white'
            return (
              <section key={date} className={`border-b border-gray-300 lg:flex ${background}`}>
                <h3
                  data-keep
                  className={`sticky left-0 w-fit px-2 pt-1.5 text-sm font-semibold lg:static lg:w-14 lg:shrink-0 lg:pl-3 lg:pr-0 lg:leading-tight ${isToday ? 'text-blue-600' : 'text-gray-800'}`}
                >
                  <span className="lg:hidden">
                    {jaDate(date)}
                    {isToday && '　今日'}
                  </span>
                  <span className="max-lg:hidden">
                    {month}/{day}
                    <span className="block text-xs font-normal">{WEEKDAYS[weekdayFromDate(date)]}</span>
                  </span>
                  {isClosed && (
                    <span className="text-[11px] font-normal text-gray-600 max-lg:ml-2 lg:-mt-0.5 lg:block">定休日</span>
                  )}
                </h3>
                <div className="min-w-0 flex-1">
                  {staff.map((member, i) => (
                    <div
                      key={member.id}
                      className={`flex ${isSmall ? 'h-[46px]' : 'h-[52px]'} ${i > 0 ? 'border-t border-gray-200' : ''}`}
                    >
                      <div
                        data-keep
                        className={`sticky left-0 z-10 flex w-14 shrink-0 items-center px-1 text-xs text-gray-700 max-lg:pl-2 max-lg:pr-0 max-lg:text-[11px] lg:static lg:w-16 ${background}`}
                      >
                        <span className="line-clamp-2 break-words">{member.name}</span>
                      </div>
                      <div className="relative flex-1" style={lines}>
                        {reservations.filter((r) => r.date === date && r.staffId === member.id).map(renderBar)}
                        {isToday && nowMinutes >= first * 60 && nowMinutes < (first + count) * 60 && (
                          <div
                            aria-hidden
                            style={{ left: `${left(nowMinutes)}%` }}
                            className="pointer-events-none absolute inset-y-0 w-0.5 bg-gray-800"
                          />
                        )}
                      </div>
                    </div>
                  ))}
                </div>
              </section>
            )
          })}
        </div>
      </div>

      {/* Outside of the box, which would cut it */}
      {opened &&
        !isLg &&
        popover(
          opened,
          'fixed inset-x-3 bottom-[calc(env(safe-area-inset-bottom)+4.5rem)] max-h-[calc(100dvh-env(safe-area-inset-bottom)-5.5rem)] overflow-y-auto',
        )}
    </>
  )
}

// The same shape as one day with two staff members
export function ScheduleSkeleton() {
  return (
    <div role="status">
      <span className="sr-only">読み込み中...</span>
      <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
        <Skeleton className="h-11 w-72 max-w-full" />
        <Skeleton className="h-11 w-60" />
      </div>
      <Skeleton className="mb-3 h-5 w-96 max-w-full" />
      <Skeleton className="h-8 w-full" />
      {[0, 1].map((n) => (
        <div key={n} className="flex h-[52px] items-center gap-6 border-b border-gray-200">
          <Skeleton className="h-5 w-24 shrink-0" />
          <Skeleton className="h-11 w-full" />
        </div>
      ))}
    </div>
  )
}
