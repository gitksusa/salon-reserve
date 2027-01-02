'use client'

import { useEffect, useRef, useState } from 'react'
import {
  type AdminMenuRef,
  type AdminReservation,
  type AdminReservationDraft,
  type AdminStaffRef,
  type ApiResult,
  type TreatmentRecord,
  type TreatmentRecordItem,
} from '@/lib/admin/api'
import { normalizeNumeric, isIntegerBetween, sanitizeText, sanitizeName } from '@/lib/admin/input'
import { formatJaDate, weekdayFromDate } from '@/lib/booking/dates'
import { formatPrice } from '@/lib/salon/format'
import {
  ApiErrorMessage,
  Dialog,
  Field,
  LOGIN_EXPIRED,
  PrimaryButton,
  SecondaryButton,
  inputStyle,
  type DialogHandle,
} from '@/components/admin/ui'
import { useIsOpenRef } from '@/components/admin/useIsOpenRef'
import { useLeaveWarning } from '@/components/admin/useLeaveWarning'

function jaDate(date: string): string {
  return formatJaDate(date, weekdayFromDate(date))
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
  counselingNote: string
  items: ItemRow[]
}

// "items" is an error of the whole list. "name-3" and "price-3" belong to the row with key 3.
type FormErrors = Partial<Record<string, string>>

const REQUIRED = '入力してください。'
const PRICE_ERROR = '0〜1,000,000の整数で入力してください。'
const TOTAL_ERROR = '0〜20,000,000の整数で入力してください。'
const TEXT_ERROR = '2000文字以内で入力してください。'

// For a field that only the server found to be wrong
const SERVER_ERRORS: FormErrors = {
  staffId: '選び直してください。',
  totalPrice: TOTAL_ERROR,
  content: TEXT_ERROR,
  note: TEXT_ERROR,
  counselingNote: TEXT_ERROR,
  items: '内訳を確かめてください。',
}

function initialForm(record: TreatmentRecord | AdminReservationDraft): FormState {
  return {
    staffId: record.staffId,
    totalPrice: record.totalPrice === null ? '' : String(record.totalPrice),
    content: record.content ?? '',
    note: record.note ?? '',
    counselingNote: record.counselingNote ?? '',
    items: record.items.map((item, key) => ({ ...item, key, price: String(item.price) })),
  }
}

function initialFormFromReservation(res: AdminReservation): FormState {
  if (res.draft) return initialForm(res.draft)
  return {
    staffId: res.staffId,
    totalPrice: String(res.totalPrice),
    content: '',
    note: '',
    counselingNote: '',
    items: res.menus.map((m, key) => ({
      key,
      menuId: m.menuId,
      name: m.name,
      price: String(m.price),
      durationMinutes: m.durationMinutes,
    })),
  }
}

const isPrice = (s: string) => isIntegerBetween(normalizeNumeric(s), 0, 1_000_000)
// The largest total that the items can have
const isTotal = (s: string) => isIntegerBetween(normalizeNumeric(s), 0, MAX_ITEMS * 1_000_000)

function validate(form: FormState): FormErrors {
  const errors: FormErrors = {}
  if (normalizeNumeric(form.totalPrice) !== '' && !isTotal(form.totalPrice)) errors.totalPrice = TOTAL_ERROR
  if ([...sanitizeText(form.content)].length > 2000) errors.content = TEXT_ERROR
  if ([...sanitizeText(form.note)].length > 2000) errors.note = TEXT_ERROR
  if ([...sanitizeText(form.counselingNote)].length > 2000) errors.counselingNote = TEXT_ERROR
  for (const item of form.items) {
    const name = sanitizeName(item.name)
    if (name === '') errors[`name-${item.key}`] = REQUIRED
    else if ([...name].length > 50) errors[`name-${item.key}`] = '50文字以内で入力してください。'

    if (normalizeNumeric(item.price) === '') errors[`price-${item.key}`] = REQUIRED
    else if (!isPrice(item.price)) errors[`price-${item.key}`] = PRICE_ERROR
  }
  return errors
}

export type RecordFormBody = {
  staffId: string
  totalPrice: number | null
  content: string | null
  note: string | null
  counselingNote: string
  items: TreatmentRecordItem[]
}

function toBody(form: FormState): RecordFormBody {
  const total = normalizeNumeric(form.totalPrice)
  return {
    staffId: form.staffId,
    totalPrice: total === '' ? null : Number(total),
    content: sanitizeText(form.content) || null,
    note: sanitizeText(form.note) || null,
    counselingNote: sanitizeText(form.counselingNote),
    items: form.items.map((item) => ({
      menuId: item.menuId,
      name: sanitizeName(item.name),
      price: Number(normalizeNumeric(item.price)),
      durationMinutes: item.durationMinutes,
    })),
  }
}

function recordApiErrorToMessage(status: number, isNew: boolean): string {
  switch (status) {
    case 401:
      return LOGIN_EXPIRED
    case 404:
      return isNew
        ? '予約が見つかりませんでした。画面を読み込み直してください。'
        : '施術記録が見つかりませんでした。来店完了が取り消された可能性があります。画面を読み込み直してください。'
    case 409:
      return 'ほかの画面で変更されています。入力した内容を控えてから、画面を読み込み直してください。'
    case 503:
      return '混み合っています。少し待ってから、もう一度保存してください。'
    default:
      return '保存できたか確認できませんでした。画面を読み込み直して確かめてください。'
  }
}

type Source = { record: TreatmentRecord } | { reservation: AdminReservation }

type RecordFormProps<T> = {
  // A record to edit, or the reservation whose visit is completed by saving
  source: Source
  staff: AdminStaffRef[]
  menus: AdminMenuRef[]
  // The key is the same only when exactly the same content is sent again
  save: (source: Source, body: RecordFormBody, idempotencyKey: string) => Promise<ApiResult<T>>
  saveDraft?: (source: { reservation: AdminReservation }, body: RecordFormBody, idempotencyKey: string) => Promise<ApiResult<{ reservation: AdminReservation }>>
  // isOpen is false when the form was closed while it was being saved
  onSaved: (saved: T, isOpen: boolean) => void
  onDraftSaved?: (reservation: AdminReservation, isOpen: boolean) => void
  onCancel: () => void
  // When true, focus the counselingNote field on open instead of the heading
  focusCounseling?: boolean
}

// Give it another key for another record or reservation, so that no input is carried over.
export function RecordForm<T>({ staff, menus, onSaved, onDraftSaved, onCancel, ...props }: RecordFormProps<T>) {
  // Kept as it was opened: saving with a newer version than the input would overwrite others
  const [{ source: openedSource, save, saveDraft, focusCounseling }] = useState(props)
  // Saving a draft gives a new version of the reservation, which the next save must send
  const [source, setSource] = useState(openedSource)
  const isNew = 'reservation' in source
  const [initial, setInitial] = useState(() =>
    isNew ? initialFormFromReservation(source.reservation) : initialForm(source.record),
  )
  const initialStaffName = isNew
    ? (source.reservation.draft ?? source.reservation).staffName
    : source.record.staffName
  // The API was of an older version, without these, when this was loaded. By now it can be the
  // new one, which would delete what the form does not show.
  const isIncomplete = (isNew ? source.reservation.draft : source.record.counselingNote) === undefined
  const isEarly =
    isNew && Date.now() < Date.parse(`${source.reservation.date}T${source.reservation.startTime}:00+09:00`)
  const [form, setForm] = useState(initial)
  const completeSentRef = useRef({ content: '', key: '' })
  const draftSentRef = useRef({ content: '', key: '' })
  const isOpenRef = useIsOpenRef()
  const [errors, setErrors] = useState<FormErrors>({})
  const [apiError, setApiError] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [draftSubmitting, setDraftSubmitting] = useState(false)
  const [draftSaved, setDraftSaved] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const [menuId, setMenuId] = useState(menus[0]?.id ?? '')
  const [focusId, setFocusId] = useState<string | null>(null)
  const nextKey = useRef(initial.items.length)
  const boxRef = useRef<HTMLDivElement>(null)
  const headingRef = useRef<HTMLHeadingElement>(null)
  const dialogRef = useRef<DialogHandle>(null)

  const id = (name: string) => `record-${name}`
  const anySubmitting = submitting || draftSubmitting
  const dirty = JSON.stringify(form) !== JSON.stringify(initial)
  const isFull = form.items.length >= MAX_ITEMS
  const itemsTotal = form.items.reduce(
    (sum, item) => sum + (isPrice(item.price) ? Number(normalizeNumeric(item.price)) : 0),
    0,
  )
  const isDifferent = isTotal(form.totalPrice) && Number(normalizeNumeric(form.totalPrice)) !== itemsTotal
  // The list has only active staff, so the one that was chosen first may not be in it
  const staffOptions = staff.some((s) => s.id === initial.staffId)
    ? staff
    : [{ id: initial.staffId, name: initialStaffName }, ...staff]

  useLeaveWarning(dirty, anySubmitting)

  useEffect(() => {
    if (focusCounseling) {
      document.getElementById('record-counselingNote')?.focus()
    } else {
      headingRef.current?.focus()
    }
  }, [focusCounseling])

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
    setDraftSaved(false)
  }

  function setItem(key: number, patch: Partial<ItemRow>) {
    setForm((f) => ({ ...f, items: f.items.map((item) => (item.key === key ? { ...item, ...patch } : item)) }))
    setDraftSaved(false)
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
    if (anySubmitting) return
    const found = validate(form)
    setErrors(found)
    setApiError('')
    setDraftSaved(false)
    if (Object.keys(found).length > 0) return
    if (isIncomplete) {
      setApiError('保存済みの内容をすべて読み取れていないため、保存できません。入力した内容を控えてから、画面を読み込み直してください。')
      return
    }

    const body = toBody(form)
    const content = JSON.stringify(body)
    if (content !== completeSentRef.current.content) completeSentRef.current = { content, key: crypto.randomUUID() }

    setSubmitting(true)
    const result = await save(source, body, completeSentRef.current.key)
    setSubmitting(false)
    if (result.ok) {
      onSaved(result.data, isOpenRef.current)
    } else if (result.status === 400 && result.fields.some((f) => SERVER_ERRORS[f])) {
      setErrors(Object.fromEntries(result.fields.map((f) => [f, SERVER_ERRORS[f]])))
    } else {
      setApiError(recordApiErrorToMessage(result.status, isNew))
      setFocusId(id('save'))
    }
  }

  async function handleDraft() {
    if (anySubmitting || !saveDraft || !isNew) return
    const found = validate(form)
    setErrors(found)
    setApiError('')
    setDraftSaved(false)
    if (Object.keys(found).length > 0) return
    if (isIncomplete) {
      setApiError('保存済みの内容をすべて読み取れていないため、保存できません。入力した内容を控えてから、画面を読み込み直してください。')
      return
    }

    const body = toBody(form)
    const content = JSON.stringify(body)
    if (content !== draftSentRef.current.content) draftSentRef.current = { content, key: crypto.randomUUID() }

    setDraftSubmitting(true)
    const result = await saveDraft(source, body, draftSentRef.current.key)
    setDraftSubmitting(false)

    if (result.ok) {
      const { reservation } = result.data
      setSource({ reservation })
      setInitial(form)
      setDraftSaved(true)
      setFocusId(id('draft'))
      onDraftSaved?.(reservation, isOpenRef.current)
    } else if (result.status === 400 && result.fields.some((f) => SERVER_ERRORS[f])) {
      setErrors(Object.fromEntries(result.fields.map((f) => [f, SERVER_ERRORS[f]])))
    } else {
      setApiError(recordApiErrorToMessage(result.status, isNew))
      setFocusId(id('draft'))
    }
  }

  // What every field has in common
  function field(name: string, hasHint = false) {
    const describedBy = [hasHint && `${id(name)}-hint`, errors[name] && `${id(name)}-error`].filter(Boolean).join(' ')
    return {
      id: id(name),
      disabled: anySubmitting,
      'aria-invalid': !!errors[name],
      'aria-describedby': describedBy || undefined,
    }
  }

  return (
    <div ref={boxRef} className="@container border border-gray-200 rounded-xl px-4 py-4 bg-white space-y-4">
      <h4 ref={headingRef} tabIndex={-1} className="font-medium text-gray-800 text-sm">
        {jaDate(isNew ? source.reservation.date : source.record.visitedOn)}
      </h4>

      {isNew && (
        <p className="text-sm text-blue-800 bg-blue-50 rounded-lg px-3 py-2">
          {isEarly && 'まだ来店の時刻になっていません。'}
          予約と違う所を直して保存すると、来店完了になります。
        </p>
      )}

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
                disabled={anySubmitting}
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
                  disabled={anySubmitting || isFull}
                  className={`${inputStyle} min-h-[44px] min-w-0 flex-1`}
                >
                  {menus.map((m) => (
                    <option key={m.id} value={m.id}>
                      {m.name}
                    </option>
                  ))}
                </select>
                <SecondaryButton type="button" onClick={addMenu} disabled={anySubmitting || isFull} className="shrink-0">
                  追加
                </SecondaryButton>
              </div>
            </div>
          )}
          <SecondaryButton
            id={id('add')}
            type="button"
            onClick={() => addItem({ menuId: null, name: '', price: '', durationMinutes: null }, true)}
            disabled={anySubmitting || isFull}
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
        <button
          type="button"
          onClick={() => set({ totalPrice: String(itemsTotal) })}
          disabled={anySubmitting}
          className="min-h-[44px] text-sm text-blue-600 hover:text-blue-800 underline"
        >
          合計を{formatPrice(itemsTotal)}にする
        </button>
        {/* The space is always there, so that nothing moves while typing */}
        <p className="min-h-8 text-xs text-amber-700">
          {isDifferent && '内訳の合計と違います。値引きなどがなければ、上のボタンで合わせてください。'}
        </p>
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

      <div className="@sm:flex @sm:gap-3">
        <div className="@sm:flex-1">
          <Field id={id('note')} label="メモ" error={errors.note}>
            <textarea
              {...field('note')}
              value={form.note}
              onChange={(e) => set({ note: e.target.value })}
              rows={2}
              className={`${inputStyle} resize-y @sm:min-h-[5.5rem]`}
            />
          </Field>
        </div>
        <div className="mt-4 @sm:mt-0 @sm:flex-1">
          <Field id={id('counselingNote')} label="問診（今回わかったこと）" error={errors.counselingNote}>
            <textarea
              {...field('counselingNote')}
              value={form.counselingNote}
              onChange={(e) => set({ counselingNote: e.target.value })}
              rows={2}
              className={`${inputStyle} resize-y @sm:min-h-[5.5rem]`}
            />
          </Field>
        </div>
      </div>

      <ApiErrorMessage message={apiError} />

      {/* Always present, so that screen readers notice the new text */}
      {isNew && (
        <p role="status" className="min-h-5 text-sm text-green-700">
          {draftSaved && '一時保存しました。続きは後で書けます。'}
        </p>
      )}

      <div className="flex flex-wrap gap-3 justify-end">
        <SecondaryButton type="button" onClick={() => (dirty ? setConfirming(true) : onCancel())} disabled={anySubmitting}>
          やめる
        </SecondaryButton>
        {isNew && saveDraft && (
          <SecondaryButton id={id('draft')} type="button" onClick={handleDraft} disabled={anySubmitting}>
            {draftSubmitting ? '保存しています…' : '一時保存'}
          </SecondaryButton>
        )}
        <PrimaryButton id={id('save')} type="button" onClick={handleSave} disabled={anySubmitting}>
          {submitting ? '保存しています…' : isNew ? '保存して来店完了にする' : '保存する'}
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
              直した内容を消す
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
