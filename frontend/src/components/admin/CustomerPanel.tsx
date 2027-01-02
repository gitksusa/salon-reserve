'use client'

import { useCallback, useEffect, useRef, useState, type ReactNode, type RefObject } from 'react'
import Link from 'next/link'
import {
  completeReservation,
  getCustomer,
  saveDraft,
  updateTreatmentRecord,
  type AdminReservation,
  type CustomerDetail,
  type CustomerInfo,
  type CustomerSamePhone,
  type TreatmentRecord,
} from '@/lib/admin/api'
import { formatCounselingDate, formatJaDate, formatJaYearDate, weekdayFromDate } from '@/lib/booking/dates'
import { formatDuration, formatPrice } from '@/lib/salon/format'
import { CloseLink, LIST, PANEL, SecondaryButton, Skeleton } from '@/components/admin/ui'
import { CustomerForm } from '@/components/admin/CustomerForm'
import { Mark, type MarkChar } from '@/components/admin/ReservationMarks'
import { RecordForm } from '@/components/admin/RecordForm'
import { useIsOpenRef } from '@/components/admin/useIsOpenRef'

function jaDate(date: string): string {
  return formatJaDate(date, weekdayFromDate(date))
}

function jaYearDate(date: string): string {
  return formatJaYearDate(date, weekdayFromDate(date))
}

// ---------- one treatment record ----------

type RecordCardProps = {
  record: TreatmentRecord
  isSaved: boolean
  editDisabled: boolean
  onEdit: () => void
}

// The heading and every row use the same columns, so that they line up
const COLUMNS = '@2xl:grid @2xl:grid-cols-[9.5rem_minmax(0,1fr)_6rem_8.25rem_6.5rem_5.5rem] @2xl:gap-x-3'

// On narrow screens the label is on the left of the value. On wide screens it is
// only for screen readers, because the heading shows it.
function Cell({ label, className = '', children }: { label: string; className?: string; children: ReactNode }) {
  return (
    <div className={`flex gap-3 @2xl:block @2xl:py-3 ${className}`}>
      <span className="w-16 shrink-0 text-gray-500 @2xl:sr-only">{label}</span>
      <span className="min-w-0">{children}</span>
    </div>
  )
}

function Badge({ char, label }: { char: string; label: string }) {
  return (
    <span
      role="img"
      aria-label={label}
      className="ml-1 inline-flex h-5 w-5 items-center justify-center rounded-full border border-teal-700 bg-white align-text-bottom text-xs font-semibold leading-none text-teal-700"
    >
      {char}
    </span>
  )
}

function RecordCard({ record, isSaved, editDisabled, onEdit }: RecordCardProps) {
  const menuNames = record.items.map((item) => item.name).join('、') || 'なし'
  const hasBadge = record.isItemAdded || record.isItemChanged

  return (
    <div className="px-4 py-3 bg-white text-sm text-gray-700 break-words @2xl:py-1">
      <div className={COLUMNS}>
        <h4 className="font-medium text-gray-800 @2xl:py-3">{jaYearDate(record.visitedOn)}</h4>
        <Cell label="メニュー">
          {menuNames}
          {record.isItemAdded && <Badge char="追" label="予約から追加" />}
          {record.isItemChanged && <Badge char="変" label="予約から変更" />}
        </Cell>
        <Cell label="時間">{record.startTime ? `${record.startTime}〜${record.endTime}` : '―'}</Cell>
        <Cell label="合計" className="@2xl:text-right">
          {record.totalPrice === null ? '未入力' : formatPrice(record.totalPrice)}
        </Cell>
        <Cell label="担当">{record.staffName}</Cell>
        <div className="relative @2xl:text-right">
          <button
            id={`edit-${record.id}`}
            type="button"
            onClick={onEdit}
            disabled={editDisabled}
            className="min-h-[44px] text-blue-600 hover:text-blue-800 underline disabled:opacity-40"
          >
            編集する
          </button>
          {/* Beside or below the button, in space that is always there */}
          {isSaved && (
            <p
              aria-hidden
              className="pointer-events-none absolute left-18 top-0 flex h-11 items-center text-xs text-green-700 @2xl:left-auto @2xl:right-0 @2xl:top-8 @2xl:h-3"
            >
              保存しました。
            </p>
          )}
        </div>
      </div>

      <div className="space-y-0.5 text-[13px] text-gray-600">
        {hasBadge && record.reservedItems && (
          <p>
            予約時：{record.reservedItems.map((item) => `${item.name} ${formatPrice(item.price)}`).join('、') || 'なし'}
          </p>
        )}
        {record.content && <p className="whitespace-pre-wrap">施術内容：{record.content}</p>}
        {record.requestNote && <p className="whitespace-pre-wrap">ご要望：{record.requestNote}</p>}
        {record.counselingNote && <p className="whitespace-pre-wrap">問診：{record.counselingNote}</p>}
        {record.note && <p className="whitespace-pre-wrap">メモ：{record.note}</p>}
      </div>

      <details>
        <summary className="min-h-[44px] w-fit content-center cursor-pointer text-blue-600">詳しく見る</summary>
        <div className="space-y-1 pb-2">
          {record.items.length === 0 && <p>内訳：なし</p>}
          <ul>
            {record.items.map((item, i) => (
              <li key={i}>
                {item.name}　{item.durationMinutes !== null && `${formatDuration(item.durationMinutes)}　`}
                {formatPrice(item.price)}
              </li>
            ))}
          </ul>
        </div>
      </details>
    </div>
  )
}

// ---------- customer panel ----------

const COMPLETED = '来店完了にしました。'
const ALONE = 'lg:border-l-0! lg:pl-1!'
const FORM_ALONE = 'lg:max-xl:border-l-0! lg:max-xl:pl-1!' // from xl the customer is on its left
const LAYOUT = 'min-w-0 flex-1 xl:flex xl:gap-6 xl:items-start'

type CustomerPanelProps = {
  slug: string
  customerId: string
  backLink: ReactNode
  closeHref: string
  customerHref: (id: string) => string
  focusName?: boolean // when it is loaded
  // The reservation whose visit is being completed: its record is open, nothing is saved yet
  completing?: AdminReservation | null
  onCompleteCancel?: () => void
  // The record that was just made by completing a visit, until something else is done
  completedRecordId?: string | null
  onCompletedClose?: () => void
  // isOpen is false when something else was opened while this one was being saved
  onCompleted?: (reservation: AdminReservation, isOpen: boolean) => void
  onDraftSaved?: (reservation: AdminReservation, isOpen: boolean) => void
  onCustomerSaved?: (customer: CustomerInfo, isOpen: boolean) => void
  onRecordSaved?: (record: TreatmentRecord, isOpen: boolean) => void
  // 'record' also while a visit is being completed
  onEditingChange?: (editing: Editing) => void
  isAlone?: boolean // nothing is on the left of it, so there is no line there
  // Shown below the name
  reservation?: (isLoading: boolean, editing: Editing) => ReactNode
  // Gets the records that can be seen here
  recordsRef?: RefObject<TreatmentRecord[] | null>
}

export type Editing = 'customer' | 'record' | null

// Give it another key to start again with nothing left of the last customer.
export function CustomerPanel({
  slug,
  customerId,
  backLink,
  closeHref,
  customerHref,
  focusName = false,
  completing = null,
  onCompleteCancel,
  completedRecordId,
  onCompletedClose,
  onCompleted,
  onDraftSaved,
  onCustomerSaved,
  onRecordSaved,
  onEditingChange,
  isAlone = false,
  reservation,
  recordsRef,
}: CustomerPanelProps) {
  const [detail, setDetail] = useState<CustomerDetail | null>(null)
  const [errorStatus, setErrorStatus] = useState<number | null>(null)
  // null = no editing, 'customer' = customer form, record id = record form
  const [editingId, setEditingId] = useState<string | null>(null)
  // id of record whose counseling note field should get focus on open
  const [focusCounselingId, setFocusCounselingId] = useState<string | null>(null)
  const [savedId, setSavedId] = useState<string | null>(null)
  const [customerSaved, setCustomerSaved] = useState(false)
  // whose button gets the focus next: 'customer' or a record id
  const [focusId, setFocusId] = useState<string | null>(null)
  const nameRef = useRef<HTMLHeadingElement>(null)
  const isOpenRef = useIsOpenRef()

  const load = useCallback(async () => {
    setErrorStatus(null)
    const result = await getCustomer(slug, customerId)
    if (result.ok) setDetail(result.data)
    else setErrorStatus(result.status)
  }, [slug, customerId])

  useEffect(() => {
    load()
  }, [load])

  const isLoaded = detail !== null
  useEffect(() => {
    if (!isLoaded) return
    if (completedRecordId) {
      setFocusId(completedRecordId)
    } else if (focusName && !completing) {
      nameRef.current?.focus()
    }
    // Only when it is loaded, not when the others change
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isLoaded])

  const completingId = completing?.id ?? null
  const lastCompletingRef = useRef<string | null>(null)
  useEffect(() => {
    const last = lastCompletingRef.current
    lastCompletingRef.current = completingId
    if (completingId) {
      setEditingId(null)
      return
    }
    // The form was closed without saving. Something else that was pressed keeps the focus.
    if (!last || document.activeElement !== document.body) return
    const action = document.getElementById(`action-${last}`)
    if (action?.getClientRects().length) action.focus()
    else nameRef.current?.focus()
  }, [completingId])

  const editing: Editing = completing ? 'record' : editingId === 'customer' ? 'customer' : editingId ? 'record' : null
  const onEditingChangeRef = useRef(onEditingChange)
  useEffect(() => {
    onEditingChangeRef.current = onEditingChange
  })
  useEffect(() => {
    onEditingChangeRef.current?.(editing)
    return () => onEditingChangeRef.current?.(null)
  }, [editing])

  const loadedRecords = detail?.records ?? null
  useEffect(() => {
    if (!recordsRef) return
    recordsRef.current = loadedRecords
    return () => {
      recordsRef.current = null
    }
  }, [recordsRef, loadedRecords])

  // The rows change their height when the form takes a part of the width.
  useEffect(() => {
    if (!editingId) return
    document.getElementById(`edit-${editingId}`)?.closest('li')?.scrollIntoView({ block: 'nearest' })
  }, [editingId])

  useEffect(() => {
    if (!focusId) return
    document.getElementById(`edit-${focusId}`)?.focus()
    setFocusId(null)
  }, [focusId])

  function closeRecordForm(recordId: string, isSaved: boolean) {
    setEditingId(null)
    setSavedId(isSaved ? recordId : null)
    setFocusId(recordId)
    setFocusCounselingId(null)
  }

  function handleRecordSaved(updated: TreatmentRecord, isFormOpen: boolean) {
    setDetail((prev) => prev && { ...prev, records: prev.records.map((r) => (r.id === updated.id ? updated : r)) })
    if (isFormOpen) closeRecordForm(updated.id, true)
    onRecordSaved?.(updated, isOpenRef.current)
  }

  function closeCustomerForm(isSaved: boolean) {
    setEditingId(null)
    setCustomerSaved(isSaved)
    setFocusId('customer')
  }

  function handleCustomerSaved(customer: CustomerInfo, samePhone: CustomerSamePhone[], isFormOpen: boolean) {
    setDetail((prev) => prev && { ...prev, customer, samePhone })
    if (isFormOpen) closeCustomerForm(true)
    onCustomerSaved?.(customer, isOpenRef.current)
  }

  if (errorStatus !== null) {
    return (
      <div data-keep className={`min-w-0 flex-1 space-y-2 ${PANEL}`}>
        {backLink}
        <div className="flex items-center justify-between gap-2">
          <p className="text-sm text-gray-700">
            {errorStatus === 404 ? 'お客様が見つかりませんでした。' : '顧客を取得できませんでした。'}
          </p>
          <CloseLink href={closeHref} />
        </div>
        {errorStatus !== 404 && (
          <SecondaryButton type="button" onClick={load}>
            もう一度試す
          </SecondaryButton>
        )}
      </div>
    )
  }
  // It is at the same place while the rest is loading, so that its buttons keep the focus
  const reservationBox = reservation && <div key="reservation">{reservation(!detail, editing)}</div>

  if (!detail) {
    return (
      <div data-keep className={LAYOUT}>
        <div key="customer" className={`min-w-0 space-y-6 break-words xl:flex-1 ${PANEL} ${isAlone ? ALONE : ''}`}>
          <div>
            {backLink}
            <div role="status" className="flex min-h-7 items-center justify-between gap-2">
              <span className="sr-only">読み込み中...</span>
              <Skeleton className="h-7 w-48" />
              <CloseLink href={closeHref} />
            </div>
          </div>
          {reservationBox}
          <PanelSkeleton />
        </div>
      </div>
    )
  }

  const { customer, samePhone, upcoming, records, staff, menus } = detail
  const anyEditing = editingId !== null || completing !== null
  const editingRecord = records.find((r) => r.id === editingId)

  // Counseling notes from treatment records, oldest first
  const recordCounselingNotes = [...records]
    .reverse()
    .filter((r) => r.counselingNote)

  const hasDatedCounseling = recordCounselingNotes.length > 0

  return (
    <div data-keep className={LAYOUT}>
      {/* Always present and visible, so that screen readers notice the new text */}
      <div role="status" className="sr-only">
        {customerSaved && '基本情報を保存しました。'}
        {savedId && '施術記録を保存しました。'}
        {completedRecordId && COMPLETED}
      </div>

      {/* Below xl the form of a record is shown instead of the customer */}
      <div
        key="customer"
        className={`min-w-0 space-y-6 break-words xl:flex-1 ${PANEL} ${isAlone ? ALONE : ''} ${editingRecord || completing ? 'max-xl:hidden' : ''}`}
      >
        <div>
          {backLink}
          <div className="flex items-center justify-between gap-2">
            <h2 ref={nameRef} tabIndex={-1} className="text-xl font-semibold text-gray-800">
              {customer.nameKana} 様
            </h2>
            <CloseLink href={closeHref} />
          </div>
        </div>

        {samePhone.length > 0 && (
          <p className="text-sm text-amber-800 bg-amber-50 border border-amber-200 rounded px-3 py-1">
            同じ電話番号のお客様がいます：
            {samePhone.map((c, i) => (
              <span key={c.id}>
                {i > 0 && '、'}
                <Link
                  href={customerHref(c.id)}
                  scroll={false}
                  className="min-h-[44px] inline-flex items-center underline text-blue-600 hover:text-blue-800"
                >
                  {c.nameKana} 様
                </Link>
              </span>
            ))}
          </p>
        )}

        {reservationBox}

        <section>
          {editingId === 'customer' ? (
            <CustomerForm
              slug={slug}
              customer={customer}
              hasDatedCounseling={hasDatedCounseling}
              onSaved={handleCustomerSaved}
              onCancel={() => closeCustomerForm(false)}
            />
          ) : (
            <div className="bg-gray-50 rounded-xl px-4 py-4 text-sm text-gray-700">
              <div className="flex items-center justify-between gap-4 mb-2">
                <h3 className="font-semibold text-gray-800">基本情報</h3>
                <div className="flex shrink-0 items-center gap-3">
                  {customerSaved && (
                    <p aria-hidden className="text-xs text-green-700">
                      保存しました。
                    </p>
                  )}
                  <button
                    id="edit-customer"
                    type="button"
                    onClick={() => {
                      setCustomerSaved(false)
                      setSavedId(null)
                      onCompletedClose?.()
                      setEditingId('customer')
                    }}
                    disabled={anyEditing}
                    className="min-h-[44px] text-blue-600 hover:text-blue-800 underline disabled:opacity-40"
                  >
                    編集する
                  </button>
                </div>
              </div>
              <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1">
                <Info label="お名前（漢字）">{customer.name}</Info>
                <Info label="電話番号">{customer.phone}</Info>
                <Info label="メールアドレス">{customer.email}</Info>
                <Info label="問診" mark="問">
                  {(customer.counselingNote || hasDatedCounseling) ? (
                    <div className="space-y-1">
                      {customer.counselingNote && (
                        <p className="whitespace-pre-wrap">{customer.counselingNote}</p>
                      )}
                      {recordCounselingNotes.map((r) => (
                        <div key={r.id} className="flex items-baseline justify-between gap-2">
                          <p className="whitespace-pre-wrap min-w-0">
                            {r.counselingNote}（{formatCounselingDate(r.visitedOn)}）
                          </p>
                          <button
                            type="button"
                            onClick={() => {
                              setSavedId(null)
                              setCustomerSaved(false)
                              onCompletedClose?.()
                              setFocusCounselingId(r.id)
                              setEditingId(r.id)
                            }}
                            disabled={anyEditing}
                            aria-label={`${formatCounselingDate(r.visitedOn)}の問診を編集する`}
                            className="shrink-0 text-xs text-blue-600 hover:text-blue-800 underline min-h-[44px] flex items-center disabled:opacity-40"
                          >
                            編集する
                          </button>
                        </div>
                      ))}
                    </div>
                  ) : null}
                </Info>
                <Info label="メモ" mark="メ">{customer.note}</Info>
              </dl>
            </div>
          )}
        </section>

        <section>
          <h3 className="font-semibold text-gray-800 mb-3 text-sm">これからの予約</h3>
          {upcoming.length === 0 ? (
            <p className="text-sm text-gray-500">これからの予約はありません。</p>
          ) : (
            <ul className={LIST}>
              {upcoming.map((res) => (
                <li key={res.id} className="px-4 py-3 bg-white text-sm text-gray-700">
                  <p className="font-medium text-gray-800">
                    {jaDate(res.date)}
                    {res.startTime}〜{res.endTime}
                  </p>
                  <p>{res.menus.map((m) => m.name).join('、')}</p>
                  <p>
                    担当：{res.staffName}
                    {res.isNominated && '（指名）'}
                  </p>
                  {res.requestNote && <p className="whitespace-pre-wrap">ご要望：{res.requestNote}</p>}
                </li>
              ))}
            </ul>
          )}
        </section>

        <section className="@container">
          <h3 className="font-semibold text-gray-800 mb-3 text-sm">施術履歴</h3>
          {completedRecordId && (
            <p
              aria-hidden
              className="text-sm text-green-700 bg-green-50 border border-green-200 rounded px-3 py-2 mb-3"
            >
              {COMPLETED}
            </p>
          )}

          {records.length === 0 ? (
            <p className="text-sm text-gray-500">施術の記録はまだありません。</p>
          ) : (
            <>
              <div
                aria-hidden
                className={`hidden ${COLUMNS} px-4 pb-1 text-xs text-gray-500 border border-transparent`}
              >
                <span>来店日</span>
                <span>メニュー</span>
                <span>時間</span>
                <span className="@2xl:text-right">合計</span>
                <span>担当</span>
              </div>
              <ul className={LIST}>
                {records.map((record) => (
                  <li key={record.id}>
                    <RecordCard
                      record={record}
                      isSaved={savedId === record.id}
                      editDisabled={anyEditing}
                      onEdit={() => {
                        setSavedId(null)
                        setCustomerSaved(false)
                        onCompletedClose?.()
                        setFocusCounselingId(null)
                        setEditingId(record.id)
                      }}
                    />
                  </li>
                ))}
              </ul>
            </>
          )}
        </section>
      </div>

      {editingRecord && (
        <div className={`min-w-0 xl:flex-1 ${PANEL} ${isAlone ? FORM_ALONE : ''}`}>
          <p className="mb-3 break-words text-xl font-semibold text-gray-800 xl:hidden">{customer.nameKana} 様</p>
          <RecordForm
            key={editingRecord.id}
            source={{ record: editingRecord }}
            staff={staff}
            menus={menus}
            focusCounseling={focusCounselingId === editingRecord.id}
            save={(_, body) =>
              updateTreatmentRecord(slug, editingRecord.id, { ...body, updatedAt: editingRecord.updatedAt })
            }
            onSaved={({ record }, isOpen) => handleRecordSaved(record, isOpen)}
            onCancel={() => closeRecordForm(editingRecord.id, false)}
          />
        </div>
      )}

      {completing && (
        <div className={`min-w-0 xl:flex-1 ${PANEL} ${isAlone ? FORM_ALONE : ''}`}>
          <p className="mb-3 break-words text-xl font-semibold text-gray-800 xl:hidden">{customer.nameKana} 様</p>
          <RecordForm
            key={completing.id}
            source={{ reservation: completing }}
            staff={staff}
            menus={menus}
            save={(source, body, idempotencyKey) => {
              const version = 'reservation' in source ? source.reservation.version : completing.version
              return completeReservation(slug, completing.id, { ...body, version, idempotencyKey })
            }}
            saveDraft={(source, body, idempotencyKey) =>
              saveDraft(slug, completing.id, {
                ...body,
                version: source.reservation.version,
                idempotencyKey,
              })
            }
            onSaved={({ reservation }, isOpen) => onCompleted?.(reservation, isOpen)}
            onDraftSaved={(reservation, isOpen) => onDraftSaved?.(reservation, isOpen)}
            onCancel={() => onCompleteCancel?.()}
          />
        </div>
      )}
    </div>
  )
}

// The same shape as a customer without reservations and records
function PanelSkeleton() {
  return (
    <div className="space-y-6">
      <div className="bg-gray-50 rounded-xl px-4 py-4">
        <div className="mb-2 flex h-11 items-center">
          <Skeleton className="h-5 w-16" />
        </div>
        <div className="space-y-1">
          {[0, 1, 2, 3, 4].map((n) => (
            <Skeleton key={n} className="h-5 w-64 max-w-full" />
          ))}
        </div>
      </div>
      {[0, 1].map((n) => (
        <div key={n}>
          <Skeleton className="mb-3 h-5 w-24" />
          <Skeleton className="h-5 w-56 max-w-full" />
        </div>
      ))}
    </div>
  )
}

type InfoProps = {
  label: string
  mark?: MarkChar // what should be read before the visit
  children: ReactNode
}

function Info({ label, mark, children }: InfoProps) {
  const isMarked = mark && children
  return (
    <div className={`col-span-2 grid grid-cols-subgrid ${isMarked ? '-mx-2 rounded-lg bg-[#f8eef8] px-2 py-1' : ''}`}>
      <dt className={isMarked ? 'flex items-start gap-1 font-semibold text-[#8a2a86]' : 'text-gray-500'}>
        {isMarked && <Mark char={mark} isDecorative />}
        {label}
      </dt>
      <dd className="min-w-0 whitespace-pre-wrap">{children || '未入力'}</dd>
    </div>
  )
}
