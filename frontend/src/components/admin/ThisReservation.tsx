import type { ReactNode } from 'react'
import type { AdminReservation } from '@/lib/admin/api'
import { formatJaDate, weekdayFromDate } from '@/lib/booking/dates'
import { formatPrice } from '@/lib/salon/format'
import { DraftBadge, Mark } from '@/components/admin/ReservationMarks'
import { SecondaryButton } from '@/components/admin/ui'

type ThisReservationProps = {
  res: AdminReservation
  hasActions: boolean
  isDisabled: boolean // something else is being edited
  isLoading: boolean // the record that would be deleted is not shown yet
  message: string
  problem: ReactNode
  onComplete: () => void
  onReopen: () => void
}

// ThisReservation is at the top of the customer who was opened from the schedule.
export function ThisReservation({
  res,
  hasActions,
  isDisabled,
  isLoading,
  message,
  problem,
  onComplete,
  onReopen,
}: ThisReservationProps) {
  return (
    <section className="rounded-xl bg-gray-50 px-4 py-3 text-sm text-gray-700">
      <h3 className="flex items-center gap-2 text-gray-500">
        この予約
        {res.draft && <DraftBadge />}
      </h3>
      <p className="font-medium text-gray-800">
        {formatJaDate(res.date, weekdayFromDate(res.date))}
        {res.startTime}〜{res.endTime}
      </p>
      <p>
        {res.menus.map((m) => m.name).join('、')}　{formatPrice(res.totalPrice)}
      </p>
      <p>
        担当：{res.staffName}
        {res.isNominated && '（指名）'}
      </p>
      {res.requestNote?.trim() && (
        <div className="mt-1 flex items-start gap-2">
          <Mark char="要" isDecorative />
          <p className="min-w-0 whitespace-pre-wrap">ご要望：{res.requestNote}</p>
        </div>
      )}

      {res.status === 'completed' && <p className="mt-1 text-green-700">来店完了</p>}
      {hasActions && (
        <div className="mt-2 flex flex-wrap items-center gap-x-3 gap-y-1">
          {res.status === 'confirmed' && (
            <SecondaryButton id={`action-${res.id}`} type="button" tone="success" disabled={isDisabled} onClick={onComplete}>
              {res.draft ? '記録の続きを書く' : '来店完了にする'}
            </SecondaryButton>
          )}
          {res.status === 'completed' && (
            <SecondaryButton
              id={`action-${res.id}`}
              type="button"
              tone="danger"
              disabled={isDisabled}
              aria-disabled={isLoading || undefined}
              onClick={() => !isLoading && onReopen()}
              className="aria-disabled:opacity-50"
            >
              来店完了を取り消す
            </SecondaryButton>
          )}
          {message && (
            <p aria-hidden className="text-xs text-green-700">
              {message}
            </p>
          )}
        </div>
      )}
      {problem}
    </section>
  )
}
