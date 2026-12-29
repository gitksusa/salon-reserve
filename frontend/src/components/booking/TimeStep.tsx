'use client'

import { useEffect, useRef, useState } from 'react'
import {
  fetchAvailability,
  type AvailabilityResponse,
  type FetchAvailError,
  type SlotStatus,
} from '@/lib/booking/api'
import { addDays, formatJaDate, formatTimeRange } from '@/lib/booking/dates'
import { formatPrice, formatDuration } from '@/lib/salon/format'
import type { MenuInfo } from './MenuStep'

type SelectedSlot = { date: string; time: string; weekday: number }

type FetchState = 'initial-loading' | 'loading' | 'success' | 'error' | 'error-400' | 'error-404'

type Props = {
  slug: string
  selectedMenus: MenuInfo[]
  phone: string | undefined
  demoMode: boolean
  onChangeMenu: () => void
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

export default function TimeStep({ slug, selectedMenus, phone, demoMode, onChangeMenu }: Props) {
  const menuIds = selectedMenus.map((m) => m.id)

  const [fetchState, setFetchState] = useState<FetchState>('initial-loading')
  const [data, setData] = useState<AvailabilityResponse | null>(null)
  const [todayStr, setTodayStr] = useState<string | null>(null)
  const [weekFrom, setWeekFrom] = useState<string | null>(null)
  const [selectedSlot, setSelectedSlot] = useState<SelectedSlot | null>(null)
  const [phoneMode, setPhoneMode] = useState(false)

  const abortRef = useRef<AbortController | null>(null)
  const hasDataRef = useRef(false)
  const lastFromRef = useRef<string | undefined>(undefined)

  function doFetch(from: string | undefined) {
    abortRef.current?.abort()
    const controller = new AbortController()
    abortRef.current = controller
    lastFromRef.current = from

    setFetchState(hasDataRef.current ? 'loading' : 'initial-loading')

    fetchAvailability(slug, menuIds, from, controller.signal)
      .then((result) => {
        hasDataRef.current = true
        setData(result)
        setTodayStr((ts) => ts ?? result.from)
        setWeekFrom(result.from)
        setFetchState('success')
      })
      .catch((err: FetchAvailError) => {
        if (err.name === 'AbortError') return
        const status = err.status
        if (status === 400) setFetchState('error-400')
        else if (status === 404) setFetchState('error-404')
        else setFetchState('error')
      })
  }

  useEffect(() => {
    doFetch(undefined)
    return () => {
      abortRef.current?.abort()
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  function handlePrev() {
    if (!weekFrom || !todayStr) return
    const prevFrom = addDays(weekFrom, -7)
    setSelectedSlot(null)
    setPhoneMode(false)
    doFetch(prevFrom)
  }

  function handleNext() {
    if (!weekFrom || !todayStr) return
    const nextFrom = addDays(weekFrom, 7)
    setSelectedSlot(null)
    setPhoneMode(false)
    doFetch(nextFrom)
  }

  function handleSlotClick(day: AvailabilityResponse['days'][number], slotTime: string) {
    setSelectedSlot({ date: day.date, time: slotTime, weekday: day.weekday })
    setPhoneMode(false)
  }

  function handlePhoneClick() {
    setSelectedSlot(null)
    setPhoneMode(true)
  }

  function handleRetry() {
    setData(null)
    hasDataRef.current = false
    doFetch(lastFromRef.current)
  }

  function handleMenuReload() {
    window.location.href = window.location.pathname
  }

  const isLoading = fetchState === 'initial-loading' || fetchState === 'loading'
  const canGoPrev =
    !isLoading &&
    weekFrom !== null &&
    todayStr !== null &&
    addDays(weekFrom, -7) >= todayStr
  const canGoNext =
    !isLoading &&
    weekFrom !== null &&
    todayStr !== null &&
    addDays(weekFrom, 7) <= addDays(todayStr, 60)

  const menuNames = selectedMenus.map((m) => m.name).join('、')

  // first and last day of the week on screen
  const weekRange = data && [data.days[0]!, data.days[6]!].map((d) => formatJaDate(d.date, d.weekday))

  // slot times from first day
  const slotTimes = data ? data.days[0]?.slots.map((s) => s.time) ?? [] : []

  return (
    <>
      <h1
        style={{
          fontFamily: 'var(--font-heading)',
          fontSize: '1.25rem',
          fontWeight: 500,
          color: 'var(--mood-heading)',
          marginBottom: '0.5rem',
        }}
      >
        日時を選んでください
      </h1>

      {/* sub-header: selected menus + change button */}
      <div
        style={{
          marginBottom: '1.25rem',
          display: 'flex',
          flexWrap: 'wrap',
          alignItems: 'baseline',
          gap: '0.5rem',
        }}
      >
        <span style={{ fontSize: '0.875rem', color: 'var(--mood-fg)' }}>
          {menuNames}
          {data && (
            <>
              　{formatDuration(data.totalMinutes)}　{formatPrice(data.totalPrice)}
            </>
          )}
        </span>
        <button
          type="button"
          onClick={onChangeMenu}
          style={{
            background: 'none',
            border: 'none',
            cursor: 'pointer',
            fontSize: '0.875rem',
            color: 'var(--mood-heading)',
            textDecoration: 'underline',
            textUnderlineOffset: '2px',
            padding: 0,
            minHeight: '44px',
          }}
        >
          メニューを変える
        </button>
      </div>

      {/* error states */}
      {fetchState === 'error-400' && (
        <div style={{ textAlign: 'center', padding: '2rem 0' }}>
          <p style={{ color: 'var(--mood-fg)', marginBottom: '1rem' }}>
            メニューの内容が変わりました。もう一度お選びください。
          </p>
          <button
            type="button"
            onClick={handleMenuReload}
            style={linkBtnStyle}
          >
            メニューを選び直す
          </button>
        </div>
      )}

      {fetchState === 'error-404' && (
        <div style={{ textAlign: 'center', padding: '2rem 0', color: 'var(--mood-fg-muted)' }}>
          店舗が見つかりませんでした。
        </div>
      )}

      {fetchState === 'error' && (
        <div style={{ textAlign: 'center', padding: '2rem 0' }}>
          <p style={{ color: 'var(--mood-fg)', marginBottom: '1rem' }}>
            空き時間を取得できませんでした。
          </p>
          <button
            type="button"
            onClick={handleRetry}
            style={linkBtnStyle}
          >
            もう一度試す
          </button>
        </div>
      )}

      {/* initial loading */}
      {fetchState === 'initial-loading' && (
        <div style={{ textAlign: 'center', padding: '2rem 0', color: 'var(--mood-fg-muted)' }}>
          空き時間を確認しています…
        </div>
      )}

      {/* week navigation + table */}
      {(fetchState === 'success' || (fetchState === 'loading' && data !== null)) && (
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
              onClick={handlePrev}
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
              {weekRange && (
                <>
                  <span style={{ whiteSpace: 'nowrap' }}>{weekRange[0]}〜</span>
                  <wbr />
                  <span style={{ whiteSpace: 'nowrap' }}>{weekRange[1]}</span>
                </>
              )}
            </span>
            <button
              type="button"
              onClick={handleNext}
              disabled={!canGoNext}
              aria-label="次の週"
              style={navBtnStyle(!canGoNext)}
            >
              次の週 →
            </button>
          </div>

          {/* table: no overflow here, or the date row stops sticking to the page */}
          <div
            inert={fetchState === 'loading'}
            style={{
              opacity: fetchState === 'loading' ? 0.4 : 1,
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
                  {data!.days.map((day) => (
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
                    {data!.days.map((day) => {
                      const slot = day.slots[rowIndex]
                      if (!slot) return <td key={day.date} />
                      const isSelected =
                        selectedSlot?.date === day.date &&
                        selectedSlot.time === slotTime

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
                              onClick={() => handleSlotClick(day, slotTime)}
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
                              onClick={handlePhoneClick}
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
            <span>△ 残りわずか</span>
            <span>{'☎︎'} お電話で確認</span>
            <span>× 空きなし</span>
            <span>− 受付時間外</span>
          </div>
        </>
      )}

      {/* fixed bottom bar */}
      {(phoneMode || selectedSlot) && (
        <div
          style={{
            position: 'fixed',
            bottom: 0,
            left: 0,
            right: 0,
            zIndex: 40,
            background: 'var(--mood-bg-solid)',
            borderTop: '1px solid var(--mood-border)',
            padding: '0.75rem 1rem',
            paddingBottom: 'calc(0.75rem + env(safe-area-inset-bottom, 0px))',
          }}
        >
          <div style={{ maxWidth: '48rem', margin: '0 auto' }}>
            {phoneMode && (
              <div style={{ fontSize: '0.875rem', color: 'var(--mood-fg)' }}>
                この時間は、WEB予約の受付を締め切りました。お電話でご確認ください。
                {phone ? (
                  <>
                    {' '}
                    <a
                      href={`tel:${phone}`}
                      style={{ color: 'var(--mood-heading)', textDecoration: 'underline' }}
                    >
                      {phone}
                    </a>
                  </>
                ) : demoMode ? (
                  <> （デモのため番号は表示していません）</>
                ) : null}
              </div>
            )}

            {selectedSlot && data && (
              <div>
                <div
                  style={{
                    fontWeight: 500,
                    color: 'var(--mood-heading)',
                    marginBottom: '0.25rem',
                  }}
                >
                  {formatJaDate(selectedSlot.date, selectedSlot.weekday)}{formatTimeRange(selectedSlot.time, data.totalMinutes)}
                </div>
                <div
                  style={{
                    fontSize: '0.875rem',
                    color: 'var(--mood-fg)',
                    marginBottom: '0.25rem',
                  }}
                >
                  {menuNames}　{formatPrice(data.totalPrice)}
                </div>
                <div style={{ fontSize: '0.8125rem', color: 'var(--mood-fg-muted)' }}>
                  お客様情報の入力は準備中です。
                </div>
              </div>
            )}
          </div>
        </div>
      )}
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

const linkBtnStyle: React.CSSProperties = {
  background: 'none',
  border: 'none',
  cursor: 'pointer',
  color: 'var(--mood-heading)',
  textDecoration: 'underline',
  textUnderlineOffset: '2px',
  fontSize: '0.9375rem',
  padding: 0,
  minHeight: '44px',
}
