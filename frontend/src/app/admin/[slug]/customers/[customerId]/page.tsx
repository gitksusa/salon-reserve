'use client'

import { Suspense, useCallback, useEffect, useRef, useState, type ReactNode } from 'react'
import { useParams, useSearchParams } from 'next/navigation'
import Link from 'next/link'
import {
  getCustomer,
  updateTreatmentRecord,
  type AdminMenuRef,
  type AdminStaffRef,
  type CustomerDetail,
  type CustomerInfo,
  type CustomerSamePhone,
  type TreatmentRecord,
  type TreatmentRecordBody,
} from '@/lib/admin/api'
import { normalizeNumeric, isIntegerBetween, sanitizeText, sanitizeName } from '@/lib/admin/input'
import { formatJaDate, formatJaYearDate, weekdayFromDate } from '@/lib/booking/dates'
import { formatPrice, formatDuration } from '@/lib/salon/format'
import {
  ApiErrorMessage,
  Dialog,
  Field,
  PrimaryButton,
  SecondaryButton,
  inputStyle,
  type DialogHandle,
} from '@/components/admin/ui'
import { useLeaveWarning } from '@/components/admin/useLeaveWarning'
import { CustomerForm } from '@/components/admin/CustomerForm'

function jaDate(date: string): string {
  return formatJaDate(date, weekdayFromDate(date))
}

function jaYearDate(date: string): string {
  return formatJaYearDate(date, weekdayFromDate(date))
}

// ---------- form of one treatment record ----------

const MAX_ITEMS = 20

type ItemRow = {
  key: number
  menuId: string | null
  name: string
  price: string
  durationMinutes: number | null
}

type FormState = {
  staffId: string
  totalPrice: string
  content: string
  note: string
  items: ItemRow[]
}

// "items" is an error of the whole list. "name-3" and "price-3" belong to the row with key 3.
type FormErrors = Partial<Record<string, string>>

const REQUIRED = '入力してください。'
const PRICE_ERROR = '0〜1,000,000の整数で入力してください。'
const TEXT_ERROR = '2000文字以内で入力してください。'

// For a field that only the server found to be wrong
const SERVER_ERRORS: FormErrors = {
  staffId: '選び直してください。',
  totalPrice: PRICE_ERROR,
  content: TEXT_ERROR,
  note: TEXT_ERROR,
  items: '内訳を確かめてください。',
}

function initialForm(record: TreatmentRecord): FormState {
  return {
    staffId: record.staffId,
    totalPrice: record.totalPrice === null ? '' : String(record.totalPrice),
    content: record.content ?? '',
    note: record.note ?? '',
    items: record.items.map((item, key) => ({ ...item, key, price: String(item.price) })),
  }
}

const isPrice = (s: string) => isIntegerBetween(normalizeNumeric(s), 0, 1_000_000)

function validate(form: FormState): FormErrors {
  const errors: FormErrors = {}
  if (normalizeNumeric(form.totalPrice) !== '' && !isPrice(form.totalPrice)) errors.totalPrice = PRICE_ERROR
  if ([...sanitizeText(form.content)].length > 2000) errors.content = TEXT_ERROR
  if ([...sanitizeText(form.note)].length > 2000) errors.note = TEXT_ERROR
  for (const item of form.items) {
    const name = sanitizeName(item.name)
    if (name === '') errors[`name-${item.key}`] = REQUIRED
    else if ([...name].length > 50) errors[`name-${item.key}`] = '50文字以内で入力してください。'

    if (normalizeNumeric(item.price) === '') errors[`price-${item.key}`] = REQUIRED
    else if (!isPrice(item.price)) errors[`price-${item.key}`] = PRICE_ERROR
  }
  return errors
}

function toBody(form: FormState, updatedAt: string): TreatmentRecordBody {
  const total = normalizeNumeric(form.totalPrice)
  return {
    updatedAt,
    staffId: form.staffId,
    totalPrice: total === '' ? null : Number(total),
    content: sanitizeText(form.content) || null,
    note: sanitizeText(form.note) || null,
    items: form.items.map((item) => ({
      menuId: item.menuId,
      name: sanitizeName(item.name),
      price: Number(normalizeNumeric(item.price)),
      durationMinutes: item.durationMinutes,
    })),
  }
}

function recordApiErrorToMessage(status: number): string {
  switch (status) {
    case 404:
      return '施術記録が見つかりませんでした。来店完了が取り消された可能性があります。画面を読み込み直してください。'
    case 409:
      return 'ほかの画面で変更されています。入力した内容を控えてから、画面を読み込み直してください。'
    case 503:
      return '混み合っています。少し待ってから、もう一度保存してください。'
    default:
      return '保存できたか確認できませんでした。画面を読み込み直して確かめてください。'
  }
}

type RecordFormProps = {
  slug: string
  record: TreatmentRecord
  staff: AdminStaffRef[]
  menus: AdminMenuRef[]
  onSaved: (updated: TreatmentRecord) => void
  onCancel: () => void
}

function RecordForm({ slug, record, staff, menus, onSaved, onCancel }: RecordFormProps) {
  const [initial] = useState(() => initialForm(record))
  const [form, setForm] = useState(initial)
  const [errors, setErrors] = useState<FormErrors>({})
  const [apiError, setApiError] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const [menuId, setMenuId] = useState(menus[0]?.id ?? '')
  const [focusId, setFocusId] = useState<string | null>(null)
  const nextKey = useRef(record.items.length)
  const boxRef = useRef<HTMLDivElement>(null)
  const headingRef = useRef<HTMLHeadingElement>(null)
  const dialogRef = useRef<DialogHandle>(null)

  const id = (name: string) => `record-${name}`
  const dirty = JSON.stringify(form) !== JSON.stringify(initial)
  const isFull = form.items.length >= MAX_ITEMS
  const itemsTotal = form.items.reduce(
    (sum, item) => sum + (isPrice(item.price) ? Number(normalizeNumeric(item.price)) : 0),
    0,
  )
  const isDifferent = isPrice(form.totalPrice) && Number(normalizeNumeric(form.totalPrice)) !== itemsTotal
  // Someone who no longer takes bookings can still be the one of an old record
  const staffOptions = staff.some((s) => s.id === record.staffId)
    ? staff
    : [{ id: record.staffId, name: record.staffName }, ...staff]

  useLeaveWarning(dirty)

  useEffect(() => {
    headingRef.current?.focus()
  }, [])

  // These run after the fields are enabled again
  useEffect(() => {
    boxRef.current?.querySelector<HTMLElement>('[aria-invalid="true"], [data-list-error]')?.focus()
  }, [errors])
  useEffect(() => {
    if (!focusId) return
    document.getElementById(focusId)?.focus()
    setFocusId(null)
  }, [focusId])

  function set(patch: Partial<FormState>) {
    setForm((f) => ({ ...f, ...patch }))
  }

  function setItem(key: number, patch: Partial<ItemRow>) {
    setForm((f) => ({ ...f, items: f.items.map((item) => (item.key === key ? { ...item, ...patch } : item)) }))
  }

  function addItem(item: Omit<ItemRow, 'key'>, moveFocus: boolean) {
    const key = nextKey.current++
    set({ items: [...form.items, { ...item, key }] })
    if (moveFocus) setFocusId(id(`name-${key}`))
  }

  function addMenu() {
    const menu = menus.find((m) => m.id === menuId)
    if (!menu) return
    // The button is disabled after the last row, so it cannot keep the focus
    addItem(
      { menuId: menu.id, name: menu.name, price: String(menu.price), durationMinutes: menu.durationMinutes },
      form.items.length + 1 >= MAX_ITEMS,
    )
  }

  function removeItem(index: number) {
    const items = form.items.filter((_, i) => i !== index)
    const next = items[index] ?? items[index - 1]
    set({ items })
    setFocusId(next ? id(`remove-${next.key}`) : id('add'))
  }

  async function handleSave() {
    if (submitting) return
    const found = validate(form)
    setErrors(found)
    setApiError('')
    if (Object.keys(found).length > 0) return

    setSubmitting(true)
    const result = await updateTreatmentRecord(slug, record.id, toBody(form, record.updatedAt))
    setSubmitting(false)
    if (result.ok) {
      onSaved(result.data.record)
    } else if (result.status === 400 && result.fields.length > 0) {
      setErrors(Object.fromEntries(result.fields.map((f) => [f, SERVER_ERRORS[f]])))
    } else {
      setApiError(recordApiErrorToMessage(result.status))
      setFocusId(id('save'))
    }
  }

  // What every field has in common
  function field(name: string, hasHint = false) {
    const describedBy = [hasHint && `${id(name)}-hint`, errors[name] && `${id(name)}-error`].filter(Boolean).join(' ')
    return {
      id: id(name),
      disabled: submitting,
      'aria-invalid': !!errors[name],
      'aria-describedby': describedBy || undefined,
    }
  }

  return (
    <div ref={boxRef} className="border border-gray-200 rounded-lg px-4 py-4 bg-white space-y-4">
      <h4 ref={headingRef} tabIndex={-1} className="font-medium text-gray-800 text-sm">
        {jaDate(record.visitedOn)}
      </h4>

      <Field id={id('staffId')} label="担当" required error={errors.staffId}>
        <select
          {...field('staffId')}
          value={form.staffId}
          onChange={(e) => set({ staffId: e.target.value })}
          className={`${inputStyle} min-h-[44px]`}
        >
          {staffOptions.map((s) => (
            <option key={s.id} value={s.id}>
              {s.name}
            </option>
          ))}
        </select>
      </Field>

      <div role="group" aria-labelledby={id('items-label')}>
        <p id={id('items-label')} className="text-sm text-gray-700 mb-2">
          内訳
        </p>
        {errors.items && (
          <p data-list-error tabIndex={-1} className="text-xs text-red-600 mb-2">
            {errors.items}
          </p>
        )}
        <ul className="space-y-3">
          {form.items.map((item, i) => (
            <li key={item.key} className="flex gap-2 items-start">
              <div className="min-w-0 flex-1 space-y-1">
                <input
                  {...field(`name-${item.key}`)}
                  type="text"
                  value={item.name}
                  onChange={(e) => setItem(item.key, { name: e.target.value })}
                  placeholder="名前"
                  aria-label={`内訳${i + 1}の名前`}
                  className={inputStyle}
                />
                <ItemError id={id(`name-${item.key}`)} error={errors[`name-${item.key}`]} />
                <input
                  {...field(`price-${item.key}`)}
                  type="text"
                  inputMode="numeric"
                  value={item.price}
                  onChange={(e) => setItem(item.key, { price: e.target.value })}
                  placeholder="料金（税込・円）"
                  aria-label={`内訳${i + 1}の料金`}
                  className={inputStyle}
                />
                <ItemError id={id(`price-${item.key}`)} error={errors[`price-${item.key}`]} />
              </div>
              <button
                id={id(`remove-${item.key}`)}
                type="button"
                onClick={() => removeItem(i)}
                disabled={submitting}
                aria-label={`内訳${i + 1}を外す`}
                className="min-h-[44px] shrink-0 text-sm text-red-600 hover:text-red-800 underline px-2"
              >
                外す
              </button>
            </li>
          ))}
        </ul>

        <div className="mt-3 space-y-2">
          {isFull && <p className="text-xs text-gray-600">内訳は{MAX_ITEMS}件まで登録できます。</p>}
          {menus.length > 0 && (
            <div>
              <label htmlFor={id('menu')} className="block text-sm text-gray-700 mb-1">
                メニューから追加
              </label>
              <div className="flex gap-2">
                <select
                  id={id('menu')}
                  value={menuId}
                  onChange={(e) => setMenuId(e.target.value)}
                  disabled={submitting || isFull}
                  className={`${inputStyle} min-h-[44px] min-w-0 flex-1`}
                >
                  {menus.map((m) => (
                    <option key={m.id} value={m.id}>
                      {m.name}
                    </option>
                  ))}
                </select>
                <SecondaryButton type="button" onClick={addMenu} disabled={submitting || isFull} className="shrink-0">
                  追加
                </SecondaryButton>
              </div>
            </div>
          )}
          <SecondaryButton
            id={id('add')}
            type="button"
            onClick={() => addItem({ menuId: null, name: '', price: '', durationMinutes: null }, true)}
            disabled={submitting || isFull}
          >
            その他を追加
          </SecondaryButton>
        </div>
      </div>

      <div>
        <Field
          id={id('totalPrice')}
          label="合計（税込・円）"
          error={errors.totalPrice}
          hint={`内訳の合計：${formatPrice(itemsTotal)}`}
        >
          <input
            {...field('totalPrice', true)}
            type="text"
            inputMode="numeric"
            value={form.totalPrice}
            onChange={(e) => set({ totalPrice: e.target.value })}
            className={inputStyle}
          />
        </Field>
        {isDifferent && (
          <p className="text-xs text-amber-700 mt-1">
            内訳の合計と違います。値引きなどがなければ、「この金額にする」を押してください。
          </p>
        )}
        <button
          type="button"
          onClick={() => set({ totalPrice: String(itemsTotal) })}
          disabled={submitting}
          className="min-h-[44px] text-sm text-blue-600 hover:text-blue-800 underline"
        >
          この金額にする
        </button>
      </div>

      <Field id={id('content')} label="施術内容" error={errors.content}>
        <textarea
          {...field('content')}
          value={form.content}
          onChange={(e) => set({ content: e.target.value })}
          rows={3}
          className={`${inputStyle} resize-y`}
        />
      </Field>

      <Field id={id('note')} label="メモ" error={errors.note}>
        <textarea
          {...field('note')}
          value={form.note}
          onChange={(e) => set({ note: e.target.value })}
          rows={3}
          className={`${inputStyle} resize-y`}
        />
      </Field>

      <ApiErrorMessage message={apiError} />

      <div className="flex gap-3 justify-end">
        <SecondaryButton type="button" onClick={() => (dirty ? setConfirming(true) : onCancel())} disabled={submitting}>
          やめる
        </SecondaryButton>
        <PrimaryButton id={id('save')} type="button" onClick={handleSave} disabled={submitting}>
          {submitting ? '保存しています…' : '保存する'}
        </PrimaryButton>
      </div>

      {confirming && (
        <Dialog
          ref={dialogRef}
          label="直した内容を消しますか？"
          submitting={false}
          onClose={() => setConfirming(false)}
        >
          <p className="text-sm text-gray-800 mb-4">直した内容を消しますか？</p>
          <div className="flex gap-3 justify-end">
            <SecondaryButton type="button" onClick={() => dialogRef.current?.close()}>
              編集に戻る
            </SecondaryButton>
            <PrimaryButton type="button" onClick={onCancel}>
              消す
            </PrimaryButton>
          </div>
        </Dialog>
      )}
    </div>
  )
}

function ItemError({ id, error }: { id: string; error: string | undefined }) {
  if (!error) return null
  return (
    <p id={`${id}-error`} className="text-xs text-red-600">
      {error}
    </p>
  )
}

// ---------- one treatment record ----------

type RecordCardProps = {
  record: TreatmentRecord
  isSaved: boolean
  editDisabled: boolean
  onEdit: () => void
}

// The heading and every row use the same columns, so that they line up
const COLUMNS = 'md:grid md:grid-cols-[9.5rem_minmax(0,1fr)_6rem_8.25rem_6.5rem_5.5rem] md:gap-x-3'

// On narrow screens the label is on the left of the value. On wide screens it is
// only for screen readers, because the heading shows it.
function Cell({ label, className = '', children }: { label: string; className?: string; children: ReactNode }) {
  return (
    <div className={`flex gap-3 md:block md:py-3 ${className}`}>
      <span className="w-16 shrink-0 text-gray-500 md:sr-only">{label}</span>
      <span className="min-w-0">{children}</span>
    </div>
  )
}

function RecordCard({ record, isSaved, editDisabled, onEdit }: RecordCardProps) {
  return (
    <div className="border border-gray-200 rounded-lg px-4 py-3 bg-white text-sm text-gray-700 break-words md:py-1">
      <div className={COLUMNS}>
        <h4 className="font-medium text-gray-800 md:py-3">{jaYearDate(record.visitedOn)}</h4>
        <Cell label="メニュー">{record.items.map((item) => item.name).join('、') || 'なし'}</Cell>
        <Cell label="時間">{record.startTime ? `${record.startTime}〜${record.endTime}` : '―'}</Cell>
        <Cell label="合計" className="md:text-right">
          {record.totalPrice === null ? '未入力' : formatPrice(record.totalPrice)}
        </Cell>
        <Cell label="担当">{record.staffName}</Cell>
        <div className="md:text-right">
          <button
            id={`edit-${record.id}`}
            type="button"
            onClick={onEdit}
            disabled={editDisabled}
            className="min-h-[44px] text-blue-600 hover:text-blue-800 underline disabled:opacity-40"
          >
            編集する
          </button>
          {isSaved && (
            <p aria-hidden className="text-xs text-green-700">
              保存しました。
            </p>
          )}
        </div>
      </div>

      {/* Read before every treatment, so these are never folded */}
      {record.content && <p className="whitespace-pre-wrap">施術内容：{record.content}</p>}
      {record.note && <p className="whitespace-pre-wrap">メモ：{record.note}</p>}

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
          <p className="whitespace-pre-wrap">予約時のご要望：{record.requestNote || 'なし'}</p>
        </div>
      </details>
    </div>
  )
}

// ---------- page ----------

function Customer() {
  const { slug, customerId } = useParams<{ slug: string; customerId: string }>()
  // The record that was just made by "来店完了にする"
  const newRecordId = useSearchParams().get('record')

  const [detail, setDetail] = useState<CustomerDetail | null>(null)
  const [errorStatus, setErrorStatus] = useState<number | null>(null)
  // null = no editing, 'customer' = customer form, record id = record form
  const [editingId, setEditingId] = useState<string | null>(null)
  const [completed, setCompleted] = useState(false)
  const [savedId, setSavedId] = useState<string | null>(null)
  const [customerSaved, setCustomerSaved] = useState(false)
  // whose button gets the focus next: 'customer' or a record id
  const [focusId, setFocusId] = useState<string | null>(null)

  const load = useCallback(async () => {
    setErrorStatus(null)
    const result = await getCustomer(slug, customerId)
    if (result.ok) setDetail(result.data)
    else setErrorStatus(result.status)
  }, [slug, customerId])

  useEffect(() => {
    load()
  }, [load])

  useEffect(() => {
    if (!newRecordId || !detail?.records.some((r) => r.id === newRecordId)) return
    setEditingId(newRecordId)
    setCompleted(true)
    // Reloading must not show the message again
    window.history.replaceState(null, '', window.location.pathname)
  }, [detail, newRecordId])

  useEffect(() => {
    if (!focusId) return
    document.getElementById(`edit-${focusId}`)?.focus()
    setFocusId(null)
  }, [focusId])

  function closeRecordForm(recordId: string, isSaved: boolean) {
    setEditingId(null)
    setCompleted(false)
    setSavedId(isSaved ? recordId : null)
    setFocusId(recordId)
  }

  function handleRecordSaved(updated: TreatmentRecord) {
    setDetail((prev) => prev && { ...prev, records: prev.records.map((r) => (r.id === updated.id ? updated : r)) })
    closeRecordForm(updated.id, true)
  }

  function closeCustomerForm(isSaved: boolean) {
    setEditingId(null)
    setCustomerSaved(isSaved)
    setFocusId('customer')
  }

  function handleCustomerSaved(customer: CustomerInfo, samePhone: CustomerSamePhone[]) {
    setDetail((prev) => prev && { ...prev, customer, samePhone })
    closeCustomerForm(true)
  }

  const backLink = (
    <Link
      href={`/admin/${slug}/customers`}
      className="min-h-[44px] inline-flex items-center text-sm text-blue-600 hover:text-blue-800 underline"
    >
      顧客の一覧へ
    </Link>
  )

  if (errorStatus !== null) {
    return (
      <div className="space-y-2">
        {backLink}
        <p className="text-sm text-gray-700">
          {errorStatus === 404 ? 'お客様が見つかりませんでした。' : '顧客を取得できませんでした。'}
        </p>
        {errorStatus !== 404 && (
          <SecondaryButton type="button" onClick={load}>
            もう一度試す
          </SecondaryButton>
        )}
      </div>
    )
  }
  if (!detail) return <p className="text-sm text-gray-500">読み込み中...</p>

  const { customer, samePhone, upcoming, records, staff, menus } = detail
  const anyEditing = editingId !== null

  return (
    <div className="space-y-6 break-words">
      <div>
        {backLink}
        <h2 className="text-xl font-semibold text-gray-800">{customer.nameKana} 様</h2>
      </div>

      {samePhone.length > 0 && (
        <p className="text-sm text-amber-800 bg-amber-50 border border-amber-200 rounded px-3 py-1">
          同じ電話番号のお客様がいます：
          {samePhone.map((c, i) => (
            <span key={c.id}>
              {i > 0 && '、'}
              <Link
                href={`/admin/${slug}/customers/${c.id}`}
                className="min-h-[44px] inline-flex items-center underline text-blue-600 hover:text-blue-800"
              >
                {c.nameKana} 様
              </Link>
            </span>
          ))}
        </p>
      )}

      <section>
        {/* Always present, so that screen readers notice the new text */}
        <div role="status" className="sr-only">
          {customerSaved && '基本情報を保存しました。'}
        </div>
        {editingId === 'customer' ? (
          <CustomerForm
            slug={slug}
            customer={customer}
            onSaved={handleCustomerSaved}
            onCancel={() => closeCustomerForm(false)}
          />
        ) : (
          <div className="border border-gray-200 rounded-lg px-4 py-4 bg-white text-sm text-gray-700">
            <div className="flex items-center justify-between gap-4 mb-2">
              <h3 className="font-semibold text-gray-800">基本情報</h3>
              <div className="shrink-0 text-right">
                <button
                  id="edit-customer"
                  type="button"
                  onClick={() => {
                    setCustomerSaved(false)
                    setSavedId(null)
                    setEditingId('customer')
                  }}
                  disabled={anyEditing}
                  className="min-h-[44px] text-blue-600 hover:text-blue-800 underline disabled:opacity-40"
                >
                  編集する
                </button>
                {customerSaved && (
                  <p aria-hidden className="text-xs text-green-700">
                    保存しました。
                  </p>
                )}
              </div>
            </div>
            <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1">
              <Info label="お名前（漢字）">{customer.name}</Info>
              <Info label="電話番号">{customer.phone}</Info>
              <Info label="メールアドレス">{customer.email}</Info>
              <Info label="問診">{customer.counselingNote}</Info>
              <Info label="メモ">{customer.note}</Info>
            </dl>
          </div>
        )}
      </section>

      <section>
        <h3 className="font-semibold text-gray-800 mb-3 text-sm">これからの予約</h3>
        {upcoming.length === 0 ? (
          <p className="text-sm text-gray-500">これからの予約はありません。</p>
        ) : (
          <ul className="space-y-2">
            {upcoming.map((res) => (
              <li key={res.id} className="border border-gray-200 rounded-lg px-4 py-3 bg-white text-sm text-gray-700">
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

      <section>
        <h3 className="font-semibold text-gray-800 mb-3 text-sm">施術履歴</h3>

        {/* Always present, so that screen readers notice the new text */}
        <div role="status">
          {completed && (
            <p className="text-sm text-green-700 bg-green-50 border border-green-200 rounded px-3 py-2 mb-3">
              来店完了にしました。予約と違う所があれば、直して保存してください。
            </p>
          )}
          {savedId && <span className="sr-only">施術記録を保存しました。</span>}
        </div>

        {records.length === 0 ? (
          <p className="text-sm text-gray-500">施術の記録はまだありません。</p>
        ) : (
          <>
            <div aria-hidden className={`hidden ${COLUMNS} px-4 pb-1 text-xs text-gray-500 border border-transparent`}>
              <span>来店日</span>
              <span>メニュー</span>
              <span>時間</span>
              <span className="text-right">合計</span>
              <span>担当</span>
            </div>
            <ul className="space-y-3 md:space-y-2">
              {records.map((record) => (
                <li key={record.id}>
                  {editingId === record.id ? (
                    <RecordForm
                      slug={slug}
                      record={record}
                      staff={staff}
                      menus={menus}
                      onSaved={handleRecordSaved}
                      onCancel={() => closeRecordForm(record.id, false)}
                    />
                  ) : (
                    <RecordCard
                      record={record}
                      isSaved={savedId === record.id}
                      editDisabled={anyEditing}
                      onEdit={() => {
                        setSavedId(null)
                        setCustomerSaved(false)
                        setEditingId(record.id)
                      }}
                    />
                  )}
                </li>
              ))}
            </ul>
          </>
        )}
      </section>
    </div>
  )
}

function Info({ label, children }: { label: string; children: ReactNode }) {
  return (
    <>
      <dt className="text-gray-500">{label}</dt>
      <dd className="min-w-0 whitespace-pre-wrap">{children || '未入力'}</dd>
    </>
  )
}

export default function CustomerPage() {
  return (
    <Suspense fallback={<p className="text-sm text-gray-500">読み込み中...</p>}>
      <Customer />
    </Suspense>
  )
}
