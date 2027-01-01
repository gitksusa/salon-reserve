import type { AvailabilityResponse, SlotStatus } from '@/lib/booking/api'
import { formatJaDate } from '@/lib/booking/dates'
import { linkBtnStyle } from './parts'

export type SelectedSlot = { date: string; time: string; weekday: number }

export type AvailabilityProblem = {
  text: string
  action?: { label: string; onClick: () => void }
}

type Props = {
  // Shown instead of the table: what has to be chosen before, or that it is loading
  placeholder: string | null
  problem: AvailabilityProblem | null
  // Stays on the screen while the next one is loading
  data: AvailabilityResponse | null
  loading: boolean
  selected: SelectedSlot | null
  hasFew: boolean // whether "残りわずか" can appear
  canGoPrev: boolean
  canGoNext: boolean
  onPrev: () => void
  onNext: () => void
  onSelect: (slot: SelectedSlot) => void
  onPhone: () => void
}

const STATUS_LABEL: Record<SlotStatus, string> = {
  available: '予約できます',
  few: '残りわずか',
  phone: '電話でご確認',
  full: '空きなし',
  closed: '受付時間外',
}

const STATUS_SYMBOL: Record<SlotStatus, string> = {
  available: '○',
  few: '△',
  phone: '☎︎',
  full: '×',
  closed: '−',
}

export default function TimeSection({
  placeholder,
  problem,
  data,
  loading,
  selected,
  hasFew,
  canGoPrev,
  canGoNext,
  onPrev,
  onNext,
  onSelect,
  onPhone,
}: Props) {
  if (problem) {
    return (
      <div style={{ textAlign: 'center', padding: '2rem 0' }}>
        <p role="alert" style={{ color: 'var(--mood-fg)' }}>
          {problem.text}
        </p>
        {problem.action && (
          <button type="button" onClick={problem.action.onClick} style={linkBtnStyle}>
            {problem.action.label}
          </button>
        )}
      </div>
    )
  }
  if (placeholder || !data) {
    return (
      <div style={{ textAlign: 'center', padding: '2rem 0', color: 'var(--mood-fg-muted)' }}>{placeholder}</div>
    )
  }

  // first and last day of the week on screen
  const weekRange = [data.days[0]!, data.days[6]!].map((d) => formatJaDate(d.date, d.weekday))

  // slot times from first day
  const slotTimes = data.days[0]?.slots.map((s) => s.time) ?? []

  return (
    <>
          {/* week navigation */}
          <div
            style={{
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'space-between',
              marginBottom: '0.5rem',
              gap: '0.5rem',
            }}
          >
            <button
              type="button"
              onClick={onPrev}
              disabled={!canGoPrev}
              aria-label="前の週"
              style={navBtnStyle(!canGoPrev)}
            >
              ← 前の週
            </button>
            <span
              style={{
                fontSize: '0.8125rem',
                color: 'var(--mood-fg)',
                textAlign: 'center',
                flex: 1,
              }}
            >
              <span style={{ whiteSpace: 'nowrap' }}>{weekRange[0]}〜</span>
              <wbr />
              <span style={{ whiteSpace: 'nowrap' }}>{weekRange[1]}</span>
            </span>
            <button
              type="button"
              onClick={onNext}
              disabled={!canGoNext}
              aria-label="次の週"
              style={navBtnStyle(!canGoNext)}
            >
              次の週 →
            </button>
          </div>

          {/* table: no overflow here, or the date row stops sticking to the page */}
          <div
            inert={loading}
            style={{
              opacity: loading ? 0.4 : 1,
              transition: 'opacity 0.2s',
            }}
          >
            <table
              style={{
                width: '100%',
                tableLayout: 'fixed',
                borderCollapse: 'collapse',
                fontSize: '0.75rem',
              }}
            >
              <thead>
                <tr>
                  <th
                    scope="col"
                    style={{
                      ...stickyHeadStyle,
                      width: '3rem',
                    }}
                    aria-label="時刻"
                  />
                  {data.days.map((day) => (
                    <th
                      key={day.date}
                      scope="col"
                      style={stickyHeadStyle}
                    >
                      <div style={{ lineHeight: 1.3 }}>
                        {/* short date: "1/7" */}
                        <div>
                          {parseInt(day.date.split('-')[1] ?? '1', 10)}/
                          {parseInt(day.date.split('-')[2] ?? '1', 10)}
                        </div>
                        <div style={{ color: 'var(--mood-fg-muted)' }}>
                          {['日', '月', '火', '水', '木', '金', '土'][day.weekday]}
                        </div>
                      </div>
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {slotTimes.map((slotTime, rowIndex) => (
                  <tr key={slotTime}>
                    <th
                      scope="row"
                      style={{
                        fontWeight: 400,
                        padding: '2px 2px',
                        textAlign: 'right',
                        color: 'var(--mood-fg-muted)',
                        verticalAlign: 'middle',
                        fontSize: '0.6875rem',
                        whiteSpace: 'nowrap',
                      }}
                    >
                      {slotTime}
                    </th>
                    {data.days.map((day) => {
                      const slot = day.slots[rowIndex]
                      if (!slot) return <td key={day.date} />
                      const isSelected =
                        selected?.date === day.date && selected.time === slotTime

                      return (
                        <td
                          key={day.date}
                          style={{
                            padding: '1px',
                            verticalAlign: 'middle',
                            textAlign: 'center',
                          }}
                        >
                          {slot.status === 'available' || slot.status === 'few' ? (
                            <button
                              type="button"
                              onClick={() => onSelect({ date: day.date, time: slotTime, weekday: day.weekday })}
                              aria-label={`${formatJaDate(day.date, day.weekday)} ${slotTime} ${STATUS_LABEL[slot.status]}`}
                              aria-pressed={isSelected}
                              style={{
                                width: '100%',
                                minHeight: '40px',
                                border: 'none',
                                borderRadius: '0.25rem',
                                cursor: 'pointer',
                                background: isSelected
                                  ? 'var(--mood-accent)'
                                  : 'var(--mood-bg-alt)',
                                color: isSelected
                                  ? 'var(--mood-accent-fg)'
                                  : 'var(--mood-fg)',
                                fontSize: '0.875rem',
                                fontWeight: 500,
                              }}
                            >
                              {STATUS_SYMBOL[slot.status]}
                            </button>
                          ) : slot.status === 'phone' ? (
                            <button
                              type="button"
                              onClick={onPhone}
                              aria-label={`${formatJaDate(day.date, day.weekday)} ${slotTime} 電話でご確認ください`}
                              style={{
                                width: '100%',
                                minHeight: '40px',
                                border: 'none',
                                borderRadius: '0.25rem',
                                cursor: 'pointer',
                                background: 'var(--mood-bg-alt)',
                                color: 'var(--mood-fg-muted)',
                                fontSize: '0.875rem',
                              }}
                            >
                              {STATUS_SYMBOL.phone}
                            </button>
                          ) : (
                            <span
                              role="img"
                              aria-label={`${formatJaDate(day.date, day.weekday)} ${slotTime} ${STATUS_LABEL[slot.status]}`}
                              style={{
                                display: 'flex',
                                alignItems: 'center',
                                justifyContent: 'center',
                                minHeight: '40px',
                                color: 'var(--mood-fg-muted)',
                                fontSize: '0.875rem',
                              }}
                            >
                              {STATUS_SYMBOL[slot.status]}
                            </span>
                          )}
                        </td>
                      )
                    })}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>

          {/* legend */}
          <div
            style={{
              marginTop: '0.75rem',
              marginBottom: '0.5rem',
              display: 'flex',
              flexWrap: 'wrap',
              gap: '0.75rem',
              fontSize: '0.75rem',
              color: 'var(--mood-fg-muted)',
            }}
          >
            <span>○ 予約できます</span>
            {hasFew && <span>△ 残りわずか</span>}
            <span>{'☎︎'} お電話で確認</span>
            <span>× 空きなし</span>
            <span>− 受付時間外</span>
          </div>
    </>
  )
}

const stickyHeadStyle: React.CSSProperties = {
  position: 'sticky',
  top: 'calc(var(--demo-banner-h, 0px) + 3rem)',
  zIndex: 10,
  background: 'var(--mood-bg-solid)',
  padding: '4px 2px',
  textAlign: 'center',
  fontWeight: 400,
  color: 'var(--mood-heading)',
  borderBottom: '1px solid var(--mood-border)',
}

function navBtnStyle(disabled: boolean): React.CSSProperties {
  return {
    background: 'none',
    border: '1px solid var(--mood-border)',
    borderRadius: '0.375rem',
    cursor: disabled ? 'not-allowed' : 'pointer',
    fontSize: '0.8125rem',
    color: disabled ? 'var(--mood-fg-muted)' : 'var(--mood-fg)',
    padding: '0.25rem 0.625rem',
    minHeight: '44px',
    whiteSpace: 'nowrap',
    opacity: disabled ? 0.5 : 1,
  }
}
