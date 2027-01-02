'use client'

import { useEffect, useRef, useState } from 'react'
import { updateCustomer, type CustomerBody, type CustomerInfo, type CustomerSamePhone } from '@/lib/admin/api'
import { sanitizeText, sanitizeName } from '@/lib/admin/input'
import { normalizeKana, normalizePhone, isValidEmail, isValidKana, isValidPhone } from '@/lib/booking/customer'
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

type FormState = {
  sei: string
  mei: string
  name: string
  phone: string
  email: string
  counselingNote: string
  note: string
}

type FormErrors = Partial<Record<keyof FormState, string>>

const REQUIRED = '入力してください。'
const KANA_ERROR = 'カタカナで、30文字以内で入力してください。'
const NAME_ERROR = '50文字以内で入力してください。'
const PHONE_ERROR = '電話番号は、0から始まる10桁か11桁の数字で入力してください。'
const EMAIL_ERROR = 'メールアドレスの形を確認してください。'
const TEXT_ERROR = '2000文字以内で入力してください。'

// For a field that only the server found to be wrong, by its name in the API
const SERVER_ERRORS: Record<string, FormErrors> = {
  lastNameKana: { sei: KANA_ERROR },
  firstNameKana: { mei: KANA_ERROR },
  name: { name: NAME_ERROR },
  phone: { phone: PHONE_ERROR },
  email: { email: EMAIL_ERROR },
  counselingNote: { counselingNote: TEXT_ERROR },
  note: { note: TEXT_ERROR },
}

function initialForm(customer: CustomerInfo): FormState {
  const kana = customer.nameKana ?? ''
  const spaceIdx = kana.indexOf(' ')
  const sei = spaceIdx >= 0 ? kana.slice(0, spaceIdx) : kana
  const mei = spaceIdx >= 0 ? kana.slice(spaceIdx + 1) : ''
  return {
    sei,
    mei,
    name: customer.name ?? '',
    phone: customer.phone ?? '',
    email: customer.email ?? '',
    counselingNote: customer.counselingNote ?? '',
    note: customer.note ?? '',
  }
}

function apiErrorToMessage(status: number, error: string): string {
  if (status === 401) return LOGIN_EXPIRED
  if (status === 409 && error === 'customer exists')
    return 'カナ氏名と電話番号が同じお客様が、すでに登録されています。'
  if (status === 409 && error === 'version conflict')
    return 'ほかの画面で変更されています。入力した内容を控えてから、画面を読み込み直してください。'
  if (status === 404) return 'お客様が見つかりませんでした。画面を読み込み直してください。'
  if (status === 503) return '混み合っています。少し待ってから、もう一度保存してください。'
  return '保存できたか確認できませんでした。画面を読み込み直して確かめてください。'
}

type Props = {
  slug: string
  customer: CustomerInfo
  hasDatedCounseling?: boolean
  // isOpen is false when the form was closed while it was being saved
  onSaved: (customer: CustomerInfo, samePhone: CustomerSamePhone[], isOpen: boolean) => void
  onCancel: () => void
}

export function CustomerForm({ slug, customer, hasDatedCounseling = false, onSaved, onCancel }: Props) {
  const [initial] = useState(() => initialForm(customer))
  const [form, setForm] = useState(initial)
  const [errors, setErrors] = useState<FormErrors>({})
  const [apiError, setApiError] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const [focusId, setFocusId] = useState<string | null>(null)
  const boxRef = useRef<HTMLDivElement>(null)
  const headingRef = useRef<HTMLHeadingElement>(null)
  const dialogRef = useRef<DialogHandle>(null)
  const isOpenRef = useIsOpenRef()

  const id = (name: string) => `customer-${name}`
  const dirty = JSON.stringify(form) !== JSON.stringify(initial)

  const phoneChanged = form.phone !== initial.phone
  const emailChanged = form.email !== initial.email

  useLeaveWarning(dirty, submitting)

  useEffect(() => {
    headingRef.current?.focus()
  }, [])

  useEffect(() => {
    boxRef.current?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus()
  }, [errors])

  useEffect(() => {
    if (!focusId) return
    document.getElementById(focusId)?.focus()
    setFocusId(null)
  }, [focusId])

  function set(patch: Partial<FormState>) {
    setForm((f) => ({ ...f, ...patch }))
  }

  function field(name: keyof FormState, hasHint = false) {
    const describedBy = [
      hasHint && `${id(name)}-hint`,
      errors[name] && `${id(name)}-error`,
    ]
      .filter(Boolean)
      .join(' ')
    return {
      id: id(name),
      disabled: submitting,
      'aria-invalid': !!errors[name],
      'aria-describedby': describedBy || undefined,
    }
  }

  function validate(): FormErrors {
    const found: FormErrors = {}
    const sei = normalizeKana(form.sei)
    const mei = normalizeKana(form.mei)
    if (!sei) found.sei = REQUIRED
    else if (!isValidKana(sei)) found.sei = KANA_ERROR
    if (!mei) found.mei = REQUIRED
    else if (!isValidKana(mei)) found.mei = KANA_ERROR

    if ([...sanitizeName(form.name)].length > 50) found.name = NAME_ERROR

    // Empty is allowed: it clears the value
    if (phoneChanged && form.phone.trim() !== '' && !isValidPhone(normalizePhone(form.phone))) {
      found.phone = PHONE_ERROR
    }
    const email = form.email.trim()
    if (emailChanged && email !== '' && (email.includes('***') || !isValidEmail(email))) {
      found.email = EMAIL_ERROR
    }

    const counselingNote = sanitizeText(form.counselingNote)
    if ([...counselingNote].length > 2000) found.counselingNote = TEXT_ERROR
    const note = sanitizeText(form.note)
    if ([...note].length > 2000) found.note = TEXT_ERROR

    return found
  }

  async function handleSave() {
    if (submitting) return
    const found = validate()
    setErrors(found)
    setApiError('')
    if (Object.keys(found).length > 0) return

    const sei = normalizeKana(form.sei)
    const mei = normalizeKana(form.mei)

    const body: CustomerBody = {
      updatedAt: customer.updatedAt,
      lastNameKana: sei,
      firstNameKana: mei,
      name: sanitizeName(form.name) || null,
      counselingNote: sanitizeText(form.counselingNote) || null,
      note: sanitizeText(form.note) || null,
    }

    if (phoneChanged) body.phone = normalizePhone(form.phone)
    if (emailChanged) body.email = form.email.trim()

    setSubmitting(true)
    const result = await updateCustomer(slug, customer.id, body)
    setSubmitting(false)

    if (result.ok) {
      onSaved(result.data.customer, result.data.samePhone, isOpenRef.current)
      return
    }
    const rejected: FormErrors = Object.assign({}, ...result.fields.map((f) => SERVER_ERRORS[f]))
    if (result.status === 400 && Object.keys(rejected).length > 0) {
      setErrors(rejected)
    } else {
      setApiError(apiErrorToMessage(result.status, result.error))
      setFocusId(id('save'))
    }
  }

  const hintFor = (shown: string) =>
    shown.includes('*') ? '一部を隠しています。変えるときは、消してから全部入力してください。' : undefined
  const phoneHint = hintFor(initial.phone)
  const emailHint = hintFor(initial.email)

  return (
    <div ref={boxRef} className="border border-gray-200 rounded-xl px-4 py-4 bg-white space-y-4">
      <h3 ref={headingRef} tabIndex={-1} className="font-semibold text-gray-800">
        基本情報
      </h3>

      <p className="text-xs text-gray-600">
        カナ氏名と電話番号は、WEB予約が同じお客様のものかを見分けるために使います。
      </p>

      <div className="grid gap-3 sm:grid-cols-2">
        <Field id={id('sei')} label="セイ" required error={errors.sei}>
          <input
            {...field('sei')}
            type="text"
            value={form.sei}
            onChange={(e) => set({ sei: e.target.value })}
            className={inputStyle}
          />
        </Field>
        <Field id={id('mei')} label="メイ" required error={errors.mei}>
          <input
            {...field('mei')}
            type="text"
            value={form.mei}
            onChange={(e) => set({ mei: e.target.value })}
            className={inputStyle}
          />
        </Field>
      </div>

      <Field id={id('name')} label="お名前（漢字）" error={errors.name}>
        <input
          {...field('name')}
          type="text"
          value={form.name}
          onChange={(e) => set({ name: e.target.value })}
          className={inputStyle}
        />
      </Field>

      <Field id={id('phone')} label="電話番号" error={errors.phone} hint={phoneHint}>
        <input
          {...field('phone', !!phoneHint)}
          type="tel"
          value={form.phone}
          onChange={(e) => set({ phone: e.target.value })}
          className={inputStyle}
        />
      </Field>

      <Field id={id('email')} label="メールアドレス" error={errors.email} hint={emailHint}>
        <input
          {...field('email', !!emailHint)}
          type="email"
          value={form.email}
          onChange={(e) => set({ email: e.target.value })}
          className={inputStyle}
        />
      </Field>

      <Field
        id={id('counselingNote')}
        label="問診"
        error={errors.counselingNote}
        hint={hasDatedCounseling ? '日付のある問診は、施術記録に書いたものです。基本情報の画面の、それぞれの「編集する」から直せます。' : undefined}
      >
        <textarea
          {...field('counselingNote', hasDatedCounseling)}
          value={form.counselingNote}
          onChange={(e) => set({ counselingNote: e.target.value })}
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
              直した内容を消す
            </PrimaryButton>
          </div>
        </Dialog>
      )}
    </div>
  )
}
