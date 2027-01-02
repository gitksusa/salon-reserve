import type { AdminReservation } from '@/lib/admin/api'

export type MarkChar = '要' | '問' | 'メ'

const LABELS: Record<MarkChar, string> = { 要: 'ご要望あり', 問: '問診あり', メ: 'メモあり' }

type MarkProps = {
  char: MarkChar
  size?: 'sm' | 'md' // sm: in a bar of the schedule
  isDecorative?: boolean // the text beside it says the same
}

export function Mark({ char, size = 'md', isDecorative = false }: MarkProps) {
  const label = isDecorative ? { 'aria-hidden': true } : { role: 'img', 'aria-label': LABELS[char], title: LABELS[char] }
  return (
    <span
      {...label}
      className={`inline-flex shrink-0 items-center justify-center rounded-full border border-[#8a2a86] bg-white font-semibold leading-none text-[#8a2a86] ${
        size === 'sm' ? 'h-4 w-4 text-[10px]' : 'h-5 w-5 text-xs'
      }`}
    >
      {char}
    </span>
  )
}

// ReservationMarks shows what should be read before the visit.
export function ReservationMarks({ res }: { res: AdminReservation }) {
  return (
    <>
      {res.requestNote?.trim() && <Mark char="要" size="sm" />}
      {res.counselingNotes.length > 0 && <Mark char="問" size="sm" />}
      {res.customerNote?.trim() && <Mark char="メ" size="sm" />}
    </>
  )
}

export function DraftBadge({ className = 'px-1.5 py-0.5 text-xs' }: { className?: string }) {
  return <span className={`shrink-0 rounded bg-gray-600 text-white ${className}`}>途中</span>
}
