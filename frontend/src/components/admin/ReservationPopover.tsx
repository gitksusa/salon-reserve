'use client'

import { useEffect, useRef, type ReactNode, type RefObject } from 'react'
import Link from 'next/link'
import type { AdminReservation } from '@/lib/admin/api'
import { formatCounselingDate, formatJaDate, weekdayFromDate } from '@/lib/booking/dates'
import { formatPrice } from '@/lib/salon/format'
import { Mark, type MarkChar } from '@/components/admin/ReservationMarks'
import { SecondaryButton } from '@/components/admin/ui'

const NOTE_LENGTH = 24

// The date comes after the note and must stay visible, so a long note is cut here
function shorten(note: string): string {
  const chars = Array.from(note.replace(/\s+/g, ' ').trim())
  return chars.length > NOTE_LENGTH ? `${chars.slice(0, NOTE_LENGTH).join('')}…` : chars.join('')
}

type ReservationPopoverProps = {
  res: AdminReservation
  when: string
  customerHref: string
  onComplete: () => void
  onClose: () => void
  // The box that scrolls below lg
  boxRef: RefObject<HTMLDivElement | null>
  isLg: boolean
  className: string
  style?: React.CSSProperties
}

// Below lg it is at the bottom of the screen, and the table moves so that the bar is not behind it.
export function ReservationPopover({
  res,
  when,
  customerHref,
  onComplete,
  onClose,
  boxRef,
  isLg,
  className,
  style,
}: ReservationPopoverProps) {
  const ref = useRef<HTMLDivElement>(null)
  const onCloseRef = useRef(onClose)
  useEffect(() => {
    onCloseRef.current = onClose
  })

  useEffect(() => {
    const popover = ref.current
    const bar = document.getElementById(`row-link-${res.id}`)
    const box = boxRef.current
    if (!popover || !bar || !box) return
    if (isLg) {
      popover.scrollIntoView({ block: 'nearest' })
      return
    }
    const hidden = () => bar.getBoundingClientRect().bottom + 8 - popover.getBoundingClientRect().top
    if (hidden() <= 0) return
    box.style.paddingBottom = `${popover.offsetHeight + 16}px` // room to move the last rows up
    window.scrollBy(0, hidden())
    if (hidden() > 0) box.scrollTop += hidden()
    return () => {
      box.style.paddingBottom = ''
    }
  }, [res.id, isLg, boxRef])

  useEffect(() => {
    // Moving the table with a finger does not close it, so "pointerdown" is too early.
    let start: { x: number; y: number } | null = null
    const isOutside = (target: EventTarget | null) =>
      target instanceof Element && !ref.current?.contains(target) && !target.closest('[data-popover-keep]')
    const onPointerDown = (e: PointerEvent) => {
      start = e.button === 0 && isOutside(e.target) ? { x: e.clientX, y: e.clientY } : null
    }
    const onPointerUp = (e: PointerEvent) => {
      if (!start || !isOutside(e.target)) return
      if (Math.hypot(e.clientX - start.x, e.clientY - start.y) < 10) onCloseRef.current()
    }
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key !== 'Escape') return
      document.getElementById(`row-link-${res.id}`)?.focus()
      onCloseRef.current()
    }
    document.addEventListener('pointerdown', onPointerDown)
    document.addEventListener('pointerup', onPointerUp)
    document.addEventListener('keydown', onKeyDown)
    return () => {
      document.removeEventListener('pointerdown', onPointerDown)
      document.removeEventListener('pointerup', onPointerUp)
      document.removeEventListener('keydown', onKeyDown)
    }
  }, [res.id])

  return (
    <div
      ref={ref}
      role="dialog"
      aria-label="予約の内容"
      style={style}
      className={`z-30 scroll-my-4 break-words rounded-2xl border border-gray-300 bg-white p-4 text-sm text-gray-700 shadow-xl ${className}`}
    >
      <button
        type="button"
        aria-label="吹き出しを閉じる"
        onClick={() => {
          document.getElementById(`row-link-${res.id}`)?.focus()
          onClose()
        }}
        className="absolute right-0.5 top-0.5 flex h-11 w-11 items-center justify-center text-gray-500 hover:text-gray-800"
      >
        <svg aria-hidden width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round">
          <line x1="3" y1="3" x2="13" y2="13" />
          <line x1="13" y1="3" x2="3" y2="13" />
        </svg>
      </button>

      <p className="pr-8 text-gray-500">
        {when}　{res.staffName}
        {res.isNominated && '（指名）'}
      </p>
      <p className="text-base font-semibold text-gray-800">{res.nameKana} 様</p>
      <p>
        {res.menus.map((m) => m.name).join('、')}　{formatPrice(res.totalPrice)}
      </p>
      <p className="mt-2">
        前回の来店：
        {res.lastVisitedOn ? formatJaDate(res.lastVisitedOn, weekdayFromDate(res.lastVisitedOn)) : 'なし'}
      </p>

      {res.requestNote?.trim() && (
        <Note char="要">
          <span className="line-clamp-3 whitespace-pre-wrap">ご要望：{res.requestNote}</span>
        </Note>
      )}
      {res.counselingNotes.length > 0 && (
        <Note char="問">
          問診：
          {res.counselingNotes.map((entry, i) => (
            <span key={i}>
              {i > 0 && <br />}
              {shorten(entry.note)}
              {entry.visitedOn && `（${formatCounselingDate(entry.visitedOn)}）`}
            </span>
          ))}
        </Note>
      )}
      {res.customerNote?.trim() && (
        <Note char="メ">
          <span className="line-clamp-3 whitespace-pre-wrap">メモ：{res.customerNote}</span>
        </Note>
      )}

      <div className="mt-3 flex flex-wrap gap-2">
        <Link
          href={customerHref}
          scroll={false}
          className="inline-flex min-h-[44px] items-center justify-center rounded-full bg-blue-600 px-4 font-medium text-white hover:bg-blue-700 max-lg:flex-1"
        >
          顧客情報を開く
        </Link>
        {res.status === 'confirmed' && (
          <SecondaryButton
            id={`action-${res.id}`}
            type="button"
            tone="success"
            onClick={onComplete}
            className="px-4! max-lg:flex-1"
          >
            {res.draft ? '記録の続きを書く' : '来店完了にする'}
          </SecondaryButton>
        )}
      </div>
    </div>
  )
}

function Note({ char, children }: { char: MarkChar; children: ReactNode }) {
  return (
    <div className="mt-1 flex items-start gap-2">
      <Mark char={char} isDecorative />
      <p className="min-w-0">{children}</p>
    </div>
  )
}
