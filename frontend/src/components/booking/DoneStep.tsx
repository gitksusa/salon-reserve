import { formatJaDate, weekdayFromDate } from '@/lib/booking/dates'
import { formatPrice, formatDuration } from '@/lib/salon/format'
import type { ReservationInfo } from '@/lib/booking/api'
import PhoneNotice from './PhoneNotice'
import { SummaryRow, headingStyle, noticeStyle } from './parts'

type Props = {
  reservation: ReservationInfo
  slug: string
  phone: string | undefined
  demoMode: boolean
  isNew: boolean
}

export default function DoneStep({ reservation, slug, phone, demoMode, isNew }: Props) {
  return (
    <>
      <h1 style={headingStyle}>予約を受け付けました</h1>

      {!isNew && (
        <p style={noticeStyle}>先ほど送った内容で、ご予約が完了していました。下の内容をご確認ください。</p>
      )}

      <dl style={{ margin: '0 0 1.5rem' }}>
        <SummaryRow label="日時">
          {formatJaDate(reservation.date, weekdayFromDate(reservation.date))}
          {reservation.startTime}〜{reservation.endTime}
        </SummaryRow>
        <SummaryRow label="担当">
          {reservation.staffName}
          {reservation.isNominated && '（指名）'}
        </SummaryRow>
        <SummaryRow label="メニュー">
          {reservation.menus.map((m) => `${m.name}　${formatPrice(m.price)}`).join('\n')}
        </SummaryRow>
        <SummaryRow label="合計">
          {formatDuration(reservation.totalMinutes)}　{formatPrice(reservation.totalPrice)}
        </SummaryRow>
      </dl>

      <p style={{ ...noteStyle, marginBottom: '0.75rem' }}>
        確認メールは送られません。この画面を保存してください。
      </p>
      <p style={{ ...noteStyle, marginBottom: '1.5rem' }}>
        変更やキャンセルは、お電話でご連絡ください。
        <PhoneNotice phone={phone} demoMode={demoMode} />
      </p>

      <a
        href={`/${slug}`}
        style={{
          display: 'inline-flex',
          alignItems: 'center',
          justifyContent: 'center',
          minHeight: '44px',
          padding: '0 1.5rem',
          borderRadius: '0.5rem',
          border: '1px solid var(--mood-border)',
          background: 'var(--mood-bg)',
          color: 'var(--mood-fg)',
          fontSize: '0.9375rem',
          textDecoration: 'none',
        }}
      >
        HPに戻る
      </a>
    </>
  )
}

const noteStyle: React.CSSProperties = { fontSize: '0.9375rem', color: 'var(--mood-fg)' }
