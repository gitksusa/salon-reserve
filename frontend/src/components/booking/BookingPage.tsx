'use client'

import { useEffect, useRef, useState, type RefObject } from 'react'
import { flushSync } from 'react-dom'
import '@/styles/salon-lp.css'
import { fontVariables } from '@/lib/salon/fonts'
import { moodToClass } from '@/lib/salon/mood'
import { formatPrice, formatDuration } from '@/lib/salon/format'
import {
  fetchAvailability,
  fetchSalon,
  type AvailabilityResponse,
  type ReservationInfo,
} from '@/lib/booking/api'
import {
  CUSTOMER_FIELDS,
  EMPTY_CUSTOMER_FORM,
  FIELD_MESSAGES,
  validateCustomer,
  type CustomerErrors,
  type CustomerField,
  type CustomerForm,
} from '@/lib/booking/customer'
import { addDays, formatJaDate, formatTimeRange } from '@/lib/booking/dates'
import { NO_NOMINATION, pickStaff, sumMenus, type BookingSalon, type StaffChoice } from '@/lib/booking/salon'
import BookingBar from './BookingBar'
import BookingHeader from './BookingHeader'
import ConfirmDialog, { type Draft, type Refusal } from './ConfirmDialog'
import DoneStep from './DoneStep'
import InfoSection from './InfoSection'
import MenuSection from './MenuSection'
import PhoneNotice, { PHONE_ONLY_TEXT } from './PhoneNotice'
import Section, { type Notice } from './Section'
import StaffSection from './StaffSection'
import TimeSection, { type AvailabilityProblem, type SelectedSlot } from './TimeSection'

const MENU_CHANGED = 'メニューの内容が変わりました。もう一度お選びください。'

type Place = 'staff' | 'menu' | 'time' | 'info'

// The answer to one request for the table. key says what it was for.
type Answer = { key: string } & ({ ok: true; data: AvailabilityResponse } | { ok: false; kind: FailureKind })
type FailureKind = 'menu' | 'staff' | 'not found' | 'unknown'

// "info" after the customer went on to the last section, "confirm" while the dialog is open
type Mark = 'info' | 'confirm' | 'done' | undefined

function currentMark(): Mark {
  return window.history.state?.step
}

function isOpen(data: AvailabilityResponse, slot: SelectedSlot): boolean {
  const found = data.days.find((d) => d.date === slot.date)?.slots.find((s) => s.time === slot.time)
  return found?.status === 'available' || found?.status === 'few'
}

type Props = {
  slug: string
  tenantName: string
  initialSalon: BookingSalon
  mood: string | undefined
  demoMode: boolean
  initialMenuIds: string[]
  requestedStaff: string // from the URL, so it may not be available
}

export default function BookingPage({
  slug,
  tenantName,
  initialSalon,
  mood,
  demoMode,
  initialMenuIds,
  requestedStaff,
}: Props) {
  const [salon, setSalon] = useState(initialSalon)
  const [salonState, setSalonState] = useState<'ready' | 'loading' | 'failed'>('ready')

  const [staff, setStaff] = useState<StaffChoice>(() => pickStaff(requestedStaff, initialSalon))
  // Someone who was nominated and is not available. The customer has to answer, even when the
  // salon no longer lets customers choose. Until then the ID stays in the URL, so that a
  // reload asks again.
  const [lostStaff, setLostStaff] = useState(staff === null ? requestedStaff : null)
  const [menuIds, setMenuIds] = useState(initialMenuIds)
  const [slot, setSlot] = useState<SelectedSlot | null>(null)
  const [phoneOnly, setPhoneOnly] = useState(false)

  // The first day of the week on the screen, or null for the one that starts today. The API
  // knows today, and the page can stay open past midnight.
  const [weekFrom, setWeekFrom] = useState<string | null>(null)
  const [today, setToday] = useState<string | null>(null)
  // Another number asks the API again. It changes with every choice, so that the old answer is
  // not used when the customer goes back to an earlier choice.
  const [attempt, setAttempt] = useState(0)
  const [answer, setAnswer] = useState<Answer | null>(null)

  const [form, setForm] = useState<CustomerForm>(EMPTY_CUSTOMER_FORM)
  const [errors, setErrors] = useState<CustomerErrors>({})
  const [hasInfo, setHasInfo] = useState(false) // the last section stays once it was shown
  const [isOnInfo, setIsOnInfo] = useState(false)

  const [notice, setNotice] = useState<{ at: Place; text: string } | null>(null)
  const [draft, setDraft] = useState<Draft | null>(null)
  const [done, setDone] = useState<{ reservation: ReservationInfo; isNew: boolean } | null>(null)

  const headingRefs: Record<Place, RefObject<HTMLHeadingElement | null>> = {
    staff: useRef(null),
    menu: useRef(null),
    time: useRef(null),
    info: useRef(null),
  }
  const pageRef = useRef<HTMLDivElement>(null)
  const formRef = useRef<HTMLFormElement>(null)
  const barButtonRef = useRef<HTMLButtonElement>(null)
  const sendingRef = useRef(false)

  const menus = salon.menus.filter((m) => menuIds.includes(m.id))
  const screenTotals = sumMenus(menus)
  const hasStaffSection = salon.isStaffSelectionEnabled || lostStaff !== null

  // ---------- availability ----------

  const wanted =
    staff === null || menus.length === 0
      ? null
      : {
          staffId: staff === NO_NOMINATION ? undefined : staff,
          menuIds: menus.map((m) => m.id),
          from: weekFrom ?? undefined,
        }
  const wantedKey = wanted && JSON.stringify([wanted, attempt])
  // Only an answer to what is chosen now can be used for a reservation
  const latest = answer?.key === wantedKey ? answer : null
  const isLoading = wanted !== null && !latest
  const totals = latest?.ok ? latest.data : screenTotals

  useEffect(() => {
    if (!wanted || !wantedKey) return
    const request = new AbortController()
    fetchAvailability(slug, wanted, request.signal).then((result) => {
      if (request.signal.aborted) return
      if (!result.ok && result.status === 400 && weekFrom !== null) {
        // The week may be in the past by now
        setWeekFrom(null)
        loseSlot()
        return
      }
      if (!result.ok) {
        const kind =
          result.status === 400
            ? 'menu'
            : result.status === 404
              ? 'not found'
              : result.status === 409 && result.error === 'staff unavailable'
                ? 'staff'
                : 'unknown'
        setAnswer({ key: wantedKey, ok: false, kind })
        setSlot(null)
        return
      }

      const { data } = result
      if (data.totalMinutes !== screenTotals.totalMinutes || data.totalPrice !== screenTotals.totalPrice) {
        chooseMenuAgain()
        return
      }
      setAnswer({ key: wantedKey, ok: true, data })
      if (weekFrom === null) setToday(data.from)
      if (slot && !isOpen(data, slot)) loseSlot()
    })
    return () => request.abort()
    // Everything else that is used here belongs to the same key
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [wantedKey])

  // While the next table is loading, the last one stays
  const shownData = answer?.ok ? answer.data : null

  const problem: AvailabilityProblem | null =
    !latest || latest.ok
      ? null
      : {
          menu: { text: MENU_CHANGED, action: { label: 'メニューを選び直す', onClick: chooseMenuAgain } },
          staff: {
            text: '選んだ担当者は、いま予約できません。担当者を選び直してください。',
            action: {
              label: '担当者を選び直す',
              onClick: () => chooseStaffAgain('選んだ担当者は、いま予約できません。担当者を選び直してください。'),
            },
          },
          'not found': { text: '店舗が見つかりませんでした。' },
          unknown: {
            text: '空き時間を取得できませんでした。',
            action: { label: 'もう一度試す', onClick: askAgain },
          },
        }[latest.kind]

  function askAgain() {
    setAttempt((n) => n + 1)
  }

  function moveWeek(days: number) {
    if (!shownData || !today) return
    const from = addDays(shownData.from, days)
    setWeekFrom(from > today ? from : null)
    clearSlot()
    askAgain()
  }

  function loseSlot() {
    if (!slot) return
    setSlot(null)
    setNotice({ at: 'time', text: '空きが変わったので、日時を選び直してください。' })
  }

  function clearSlot() {
    setSlot(null)
    setPhoneOnly(false)
  }

  // ---------- choosing ----------

  function clearNotice(at: Place) {
    setNotice((n) => (n?.at === at ? null : n))
  }

  function handleStaff(choice: string) {
    setStaff(choice)
    setPhoneOnly(false)
    askAgain()
    clearNotice('staff')
  }

  function handleMenus(ids: string[]) {
    setMenuIds(ids)
    setPhoneOnly(false)
    askAgain()
    if (ids.length === 0) setSlot(null)
    clearNotice('menu')
  }

  function handleSlot(selected: SelectedSlot) {
    setSlot(selected)
    setPhoneOnly(false)
    setHasInfo(true)
    clearNotice('time')
  }

  function handlePhone() {
    setSlot(null)
    setPhoneOnly(true)
    clearNotice('time')
  }

  // ---------- reading the salon again ----------

  async function reloadSalon() {
    setSalonState('loading')
    const next = await fetchSalon(slug)
    if (!next) {
      setSalonState('failed')
      return
    }
    setSalonState('ready')
    setSalon(next)
    setMenuIds((ids) => ids.filter((id) => next.menus.some((m) => m.id === id)))
    const nextStaff = pickStaff(staff, next)
    if (staff !== null && nextStaff === null) loseStaff(staff)
  }

  function chooseMenuAgain() {
    setMenuIds([])
    clearSlot()
    setNotice({ at: 'menu', text: MENU_CHANGED })
    reloadSalon()
    moveTo('menu')
  }

  function loseStaff(id: string) {
    setLostStaff(id)
    setStaff(null)
  }

  function chooseStaffAgain(text: string) {
    if (staff !== null) loseStaff(staff)
    clearSlot()
    setNotice({ at: 'staff', text })
    reloadSalon()
    moveTo('staff')
  }

  function noticeAt(place: Place): Notice | undefined {
    if (notice?.at !== place) return undefined
    if (salonState === 'failed' && place !== 'time') {
      return { text: 'お店の情報を読み込めませんでした。', onRetry: reloadSalon }
    }
    return { text: notice.text }
  }

  // ---------- moving ----------

  function moveTo(place: Place) {
    const heading = headingRefs[place].current
    if (!heading) return
    const header = pageRef.current?.querySelector('header')
    const y = heading.getBoundingClientRect().top - (header?.getBoundingClientRect().bottom ?? 0) - 16
    const isReduced = window.matchMedia('(prefers-reduced-motion: reduce)').matches
    heading.focus({ preventScroll: true })
    window.scrollBy({ top: y, behavior: isReduced ? 'instant' : 'smooth' })
  }

  function focusFirst(fields: CustomerField[]) {
    const first = CUSTOMER_FIELDS.find((f) => fields.includes(f))
    if (first) formRef.current?.querySelector<HTMLElement>(`[name="${first}"]`)?.focus()
  }

  // "Back" from here returns to the table, and not to the HP
  function enterInfo() {
    setIsOnInfo(true)
    if (currentMark() !== 'info') window.history.pushState({ step: 'info' }, '')
  }

  // ---------- URL and history ----------

  const pagePath = `/${slug}/reserve`

  function buildUrl(): string {
    const params = new URLSearchParams()
    const moodParam = new URLSearchParams(window.location.search).get('mood')
    if (moodParam) params.set('mood', moodParam)
    if (!done) {
      const id = staff ?? lostStaff
      if (id !== null && id !== NO_NOMINATION) params.set('staff', id)
      for (const id of menuIds) params.append('menu', id)
    }
    const query = params.toString()
    return pagePath + (query && `?${query}`)
  }

  // This early the router does not add its own part to the state, so it has to be kept
  useEffect(() => {
    const { scrollRestoration } = window.history
    window.history.scrollRestoration = 'manual'
    window.history.replaceState({ ...window.history.state, step: undefined }, '', buildUrl())
    return () => {
      window.history.scrollRestoration = scrollRestoration
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const urlKey = JSON.stringify([staff, menuIds, !!done])
  const urlKeyRef = useRef(urlKey)
  useEffect(() => {
    if (urlKeyRef.current === urlKey) return
    urlKeyRef.current = urlKey
    window.history.replaceState({ step: done ? 'done' : currentMark() }, '', buildUrl())
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [urlKey])

  useEffect(() => {
    function onPopState() {
      if (window.location.pathname !== pagePath) return // the router opens another page
      if (sendingRef.current) {
        window.history.pushState({ step: 'confirm' }, '', buildUrl())
        return
      }
      if (done) {
        restart()
        return
      }
      const isInfo = currentMark() !== undefined
      // The URL of this entry can be from before something else was chosen
      window.history.replaceState({ step: isInfo ? 'info' : undefined }, '', buildUrl())
      const wasOnInfo = isOnInfo
      flushSync(() => {
        setDraft(null)
        setIsOnInfo(isInfo)
      })
      if (draft) barButtonRef.current?.focus()
      if (!isInfo && wasOnInfo) moveTo('time')
    }
    window.addEventListener('popstate', onPopState)
    return () => window.removeEventListener('popstate', onPopState)
  })

  // Reloads the page, which clears everything and reads the current menus
  function restart() {
    const moodParam = new URLSearchParams(window.location.search).get('mood')
    const query = moodParam ? `?${new URLSearchParams({ mood: moodParam })}` : ''
    window.location.replace(pagePath + query)
  }

  // ---------- confirming ----------

  // For the button and for Enter in the form
  function confirm() {
    if (staff === null) return moveTo('staff')
    if (menus.length === 0) return moveTo('menu')
    if (isLoading || salonState === 'loading') return
    if (!slot || !latest?.ok || !isOpen(latest.data, slot)) {
      setNotice({ at: 'time', text: '日時を選んでください。' })
      moveTo('time')
      return
    }
    const { normalized, errors: found } = validateCustomer(form)
    setErrors(found)
    if (!normalized) return focusFirst(Object.keys(found) as CustomerField[])

    const nominated = salon.staff.find((s) => s.id === staff)
    enterInfo()
    window.history.pushState({ step: 'confirm' }, '')
    setDraft({
      slot,
      menus,
      totalMinutes: latest.data.totalMinutes,
      totalPrice: latest.data.totalPrice,
      staff: hasStaffSection ? { id: nominated?.id, label: nominated?.name ?? '指名なし' } : null,
      customer: normalized,
    })
  }

  function closeDialog() {
    flushSync(() => setDraft(null))
    if (currentMark() === 'confirm') window.history.back()
  }

  function handleClose() {
    closeDialog()
    barButtonRef.current?.focus()
  }

  // Without a rejected field the customer wants to change something
  function handleFixInfo(rejected: CustomerField[]) {
    setErrors(Object.fromEntries(rejected.map((f) => [f, FIELD_MESSAGES[f]])))
    closeDialog()
    focusFirst(rejected.length > 0 ? rejected : ['sei'])
  }

  function handleRefused(refusal: Refusal) {
    closeDialog()
    switch (refusal) {
      case 'menu changed':
        chooseMenuAgain()
        return
      case 'staff unavailable':
        chooseStaffAgain('選んだ担当者は、予約できなくなりました。担当者を選び直してください。')
        return
      case 'phone only':
        setSlot(null)
        setPhoneOnly(true)
        break
      case 'slot unavailable':
        setSlot(null)
        setNotice({ at: 'time', text: 'この時間は予約できなくなりました。別の日時をお選びください。' })
    }
    askAgain()
    moveTo('time')
  }

  function handleDone(reservation: ReservationInfo, isNew: boolean) {
    flushSync(() => {
      setDraft(null)
      setDone({ reservation, isNew })
      // Nothing of this is needed any more
      setForm(EMPTY_CUSTOMER_FORM)
      setMenuIds([])
      setSlot(null)
    })
    window.scrollTo({ top: 0, behavior: 'instant' })
    const heading = pageRef.current?.querySelector('h1')
    if (heading) {
      heading.tabIndex = -1
      heading.focus({ preventScroll: true })
    }
  }

  // ---------- the fixed bar ----------

  function bar(): { text: React.ReactNode; action: React.ComponentProps<typeof BookingBar>['action'] } {
    if (staff === null) {
      return { text: '担当者を選んでください', action: { label: '担当者を選ぶ', onClick: () => moveTo('staff') } }
    }
    if (menus.length === 0) {
      return { text: 'メニューを選んでください', action: { label: 'メニューを選ぶ', onClick: () => moveTo('menu') } }
    }
    if (phoneOnly) {
      return {
        text: (
          <p>
            {PHONE_ONLY_TEXT}
            <PhoneNotice phone={salon.phone} demoMode={demoMode} />
          </p>
        ),
        action: null,
      }
    }
    const total = `合計　${formatDuration(totals.totalMinutes)}　${formatPrice(totals.totalPrice)}`
    if (!slot) return { text: total, action: { label: '日時を選ぶ', onClick: () => moveTo('time') } }

    const text = (
      <>
        <p style={{ fontWeight: 500, color: 'var(--mood-heading)' }}>
          {formatJaDate(slot.date, slot.weekday)}
          {formatTimeRange(slot.time, totals.totalMinutes)}
        </p>
        <p>{total}</p>
      </>
    )
    return isOnInfo
      ? { text, action: { label: '予約内容を確認する', disabled: isLoading, onClick: confirm } }
      : {
          text,
          action: {
            label: 'お客様情報を入力する',
            disabled: isLoading,
            onClick: () => {
              enterInfo()
              moveTo('info')
            },
          },
        }
  }

  // ---------- render ----------

  const places: Place[] = hasStaffSection ? ['staff', 'menu', 'time', 'info'] : ['menu', 'time', 'info']
  const sectionProps = (place: Place, title: string) => ({
    id: `section-${place}`,
    title: `${places.indexOf(place) + 1}. ${title}`,
    headingRef: headingRefs[place],
    notice: noticeAt(place),
  })
  const hasMenus = salon.menus.length > 0

  return (
    <div
      ref={pageRef}
      className={`salon-lp ${moodToClass(mood)} ${fontVariables()}`}
      style={{
        paddingTop: 'var(--demo-banner-h, 0px)',
        minHeight: '100vh',
        // dark has its own gradient on .salon-lp
        ...(mood === 'dark' ? {} : { background: 'var(--mood-bg-solid)' }),
      }}
    >
      <BookingHeader slug={slug} tenantName={tenantName} />
      <main
        style={{
          maxWidth: '48rem',
          margin: '0 auto',
          padding: '1.5rem 16px',
          paddingBottom: 'calc(160px + env(safe-area-inset-bottom, 0px))',
        }}
      >
        {done && <DoneStep {...done} slug={slug} phone={salon.phone} demoMode={demoMode} />}

        {!done && !hasMenus && (
          <div style={{ padding: '2rem 0', color: 'var(--mood-fg-muted)', textAlign: 'center' }}>
            現在、WEBで予約できるメニューがありません。
          </div>
        )}

        {!done && hasMenus && (
          <>
            <h1
              style={{
                fontFamily: 'var(--font-heading)',
                fontSize: '1.375rem',
                fontWeight: 500,
                color: 'var(--mood-heading)',
                marginBottom: '0.25rem',
              }}
            >
              WEB予約
            </h1>
            <p style={{ fontSize: '0.875rem', color: 'var(--mood-fg)', marginBottom: '1.75rem' }}>
              WEBでのご予約は、お一人{salon.maxActiveReservations}件までです。
            </p>

            {hasStaffSection && (
              <Section {...sectionProps('staff', '担当者を選んでください')}>
                <StaffSection
                  headingId="section-staff"
                  staff={salon.isStaffSelectionEnabled ? salon.staff : []}
                  selected={staff}
                  disabled={salonState !== 'ready'}
                  onChange={handleStaff}
                />
              </Section>
            )}

            <Section {...sectionProps('menu', 'メニューを選んでください')}>
              <MenuSection
                menus={salon.menus}
                selectedIds={menuIds}
                disabled={salonState !== 'ready'}
                onChange={handleMenus}
              />
            </Section>

            <Section {...sectionProps('time', '日時を選んでください')}>
              <TimeSection
                placeholder={
                  staff === null
                    ? '担当者を選ぶと、空いている日時が出ます。'
                    : !wanted
                      ? 'メニューを選ぶと、空いている日時が出ます。'
                      : shownData
                        ? null
                        : '空き時間を確認しています…'
                }
                problem={problem}
                data={shownData}
                loading={isLoading}
                selected={slot}
                hasFew={salon.staff.length >= 2 && staff === NO_NOMINATION}
                canGoPrev={!isLoading && weekFrom !== null}
                canGoNext={!isLoading && !!shownData && !!today && addDays(shownData.from, 7) <= addDays(today, 60)}
                onPrev={() => moveWeek(-7)}
                onNext={() => moveWeek(7)}
                onSelect={handleSlot}
                onPhone={handlePhone}
              />
            </Section>

            {hasInfo && (
              <Section {...sectionProps('info', 'お客様情報を入力してください')}>
                <InfoSection
                  formRef={formRef}
                  form={form}
                  errors={errors}
                  onChange={(patch) => {
                    setForm((f) => ({ ...f, ...patch }))
                    setErrors((prev) => {
                      const next = { ...prev }
                      for (const field of Object.keys(patch) as CustomerField[]) delete next[field]
                      return next
                    })
                  }}
                  onFocus={() => {
                    if (!isOnInfo) enterInfo()
                  }}
                  onSubmit={confirm}
                />
              </Section>
            )}
          </>
        )}
      </main>

      {!done && hasMenus && <BookingBar {...bar()} buttonRef={barButtonRef} />}

      {draft && (
        <ConfirmDialog
          slug={slug}
          draft={draft}
          phone={salon.phone}
          demoMode={demoMode}
          sendingRef={sendingRef}
          onClose={handleClose}
          onFixInfo={handleFixInfo}
          onRefused={handleRefused}
          onDone={handleDone}
          onRestart={restart}
        />
      )}
    </div>
  )
}
