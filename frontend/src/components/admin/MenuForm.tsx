'use client'

import { useEffect, useRef, useState } from 'react'
import Link from 'next/link'
import { type AdminMenu, type MenuBody, createMenu, updateMenu } from '@/lib/admin/api'
import { normalizeNumeric, isIntegerBetween } from '@/lib/admin/input'
import { ApiErrorMessage, CloseLink, Field, LOGIN_EXPIRED, PANEL, PrimaryButton, SecondaryButton, inputStyle } from '@/components/admin/ui'
import { useIsOpenRef } from '@/components/admin/useIsOpenRef'
import { useLeaveWarning } from '@/components/admin/useLeaveWarning'

// ---------- form helpers ----------

type FormValues = {
  name: string
  description: string
  price: string
  durationMinutes: string
  isActive: boolean
}

type FieldName = 'name' | 'description' | 'price' | 'durationMinutes'
type FormErrors = Partial<Record<FieldName, string>>

const FIELD_NAMES: FieldName[] = ['name', 'description', 'price', 'durationMinutes']

const REQUIRED = '入力してください。'
const FIELD_MESSAGES: Record<FieldName, string> = {
  name: '50文字以内で入力してください。',
  description: '200文字以内で入力してください。',
  price: '0〜1,000,000の整数で入力してください。',
  durationMinutes: '5〜600の、5の倍数で入力してください。',
}

function validate(values: FormValues): FormErrors {
  const errors: FormErrors = {}
  const check = (field: FieldName, value: string, ok: boolean) => {
    if (value === '') errors[field] = REQUIRED
    else if (!ok) errors[field] = FIELD_MESSAGES[field]
  }

  const name = values.name.trim()
  const price = normalizeNumeric(values.price)
  const duration = normalizeNumeric(values.durationMinutes)
  check('name', name, [...name].length <= 50)
  check('price', price, isIntegerBetween(price, 0, 1_000_000))
  check('durationMinutes', duration, isIntegerBetween(duration, 5, 600) && Number(duration) % 5 === 0)
  if ([...values.description.trim()].length > 200) errors.description = FIELD_MESSAGES.description

  return errors
}

function apiErrorToMessage(status: number, error: string): string {
  if (status === 401) return LOGIN_EXPIRED
  if (status === 409 && error === 'version conflict')
    return 'ほかの画面で変更されています。入力した内容を控えてから、画面を読み込み直してください。'
  if (status === 404) return 'メニューが見つかりませんでした。画面を読み込み直してください。'
  if (status === 409) return 'メニューは100件まで登録できます。'
  if (status === 503) return '混み合っています。少し待ってから、もう一度保存してください。'
  return '保存できたか確認できませんでした。一覧を読み込み直して確かめてください。'
}

function fieldsToErrors(fields: string[]): FormErrors {
  return Object.fromEntries(
    FIELD_NAMES.filter((f) => fields.includes(f)).map((f) => [f, FIELD_MESSAGES[f]]),
  )
}

// ---------- panel ----------

type MenuFormProps = {
  slug: string
  menu: AdminMenu | null // null adds a new one
  listHref: string
  isSaved: boolean
  onChange: () => void
  // isOpen is false when another menu was opened while this one was being saved
  onSaved: (menu: AdminMenu, isOpen: boolean) => void
}

function toValues(menu: AdminMenu | null): FormValues {
  if (!menu) return { name: '', description: '', price: '', durationMinutes: '', isActive: true }
  return {
    name: menu.name,
    description: menu.description ?? '',
    price: String(menu.price),
    durationMinutes: String(menu.durationMinutes),
    isActive: menu.isActive,
  }
}

// Give it another key for another menu.
export function MenuForm({ slug, menu, listHref, isSaved, onChange, onSaved }: MenuFormProps) {
  const headingRef = useRef<HTMLHeadingElement>(null)
  const saveRef = useRef<HTMLButtonElement>(null)
  const isOpenRef = useIsOpenRef()
  const [initial, setInitial] = useState(() => toValues(menu))
  const [updatedAt, setUpdatedAt] = useState(menu?.updatedAt ?? '')
  const [values, setValues] = useState(initial)
  const [submitting, setSubmitting] = useState(false)
  const [fieldErrors, setFieldErrors] = useState<FormErrors>({})
  const [apiError, setApiError] = useState('')
  const title = menu ? 'メニューを編集' : 'メニューを追加'

  useLeaveWarning(JSON.stringify(values) !== JSON.stringify(initial), submitting)

  useEffect(() => {
    headingRef.current?.focus()
  }, [])

  // These run after the fields and the button are enabled again
  useEffect(() => {
    const first = FIELD_NAMES.find((f) => fieldErrors[f])
    if (first) document.getElementById(`menu-field-${first}`)?.focus()
  }, [fieldErrors])
  useEffect(() => {
    if (isSaved || apiError) saveRef.current?.focus()
  }, [isSaved, apiError])

  function set(key: keyof FormValues, value: string | boolean) {
    setValues((v) => ({ ...v, [key]: value }))
    onChange()
  }

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    if (submitting) return

    const errors = validate(values)
    if (Object.keys(errors).length > 0) {
      setFieldErrors(errors)
      return
    }
    setFieldErrors({})
    setApiError('')
    onChange() // hide the message of the last time
    setSubmitting(true)

    const desc = values.description.trim() || null
    const body: MenuBody = {
      name: values.name.trim(),
      description: desc,
      price: Number(normalizeNumeric(values.price)),
      durationMinutes: Number(normalizeNumeric(values.durationMinutes)),
      isActive: values.isActive,
    }

    const result = menu ? await updateMenu(slug, menu.id, { ...body, updatedAt }) : await createMenu(slug, body)
    if (result.ok) {
      setInitial(toValues(result.data.menu))
      setValues(toValues(result.data.menu))
      setUpdatedAt(result.data.menu.updatedAt)
      onSaved(result.data.menu, isOpenRef.current)
      // A new menu stays disabled until its own form opens, so that it is not added twice
      if (!menu) return
    }
    setSubmitting(false)
    if (!result.ok) {
      if (result.status === 400 && result.fields.length > 0) {
        setFieldErrors(fieldsToErrors(result.fields))
      } else {
        setApiError(apiErrorToMessage(result.status, result.error))
      }
    }
  }

  return (
    <div data-keep className={`min-w-0 flex-1 ${PANEL}`}>
      <Link
        href={listHref}
        scroll={false}
        className="min-h-[44px] inline-flex items-center text-sm text-blue-600 hover:text-blue-800 underline lg:hidden"
      >
        メニューの一覧へ
      </Link>

      <div className="flex items-center justify-between gap-2 mb-4">
        <h2 ref={headingRef} tabIndex={-1} className="text-xl font-semibold text-gray-800">
          {title}
        </h2>
        <CloseLink href={listHref} />
      </div>

      {menu && (
        <p className="text-sm text-gray-600 bg-blue-50 border border-blue-200 rounded px-3 py-2 mb-4">
          変更は、次の予約から使われます。すでにある予約の内容は変わりません。
        </p>
      )}

      {apiError && (
        <div className="mb-4">
          <ApiErrorMessage message={apiError} />
        </div>
      )}

      <form onSubmit={handleSubmit} noValidate className="space-y-4 max-w-[520px]">
        <Field id="menu-field-name" label="メニュー名" required error={fieldErrors.name}>
          <input
            id="menu-field-name"
            type="text"
            value={values.name}
            onChange={(e) => set('name', e.target.value)}
            aria-invalid={!!fieldErrors.name}
            aria-describedby={fieldErrors.name ? 'menu-field-name-error' : undefined}
            disabled={submitting}
            className={inputStyle}
          />
        </Field>

        <Field id="menu-field-description" label="説明" error={fieldErrors.description}>
          <textarea
            id="menu-field-description"
            value={values.description}
            onChange={(e) => set('description', e.target.value)}
            aria-invalid={!!fieldErrors.description}
            aria-describedby={fieldErrors.description ? 'menu-field-description-error' : undefined}
            disabled={submitting}
            rows={3}
            className={`${inputStyle} resize-y`}
          />
        </Field>

        <Field id="menu-field-price" label="料金（税込・円）" required error={fieldErrors.price}>
          <input
            id="menu-field-price"
            type="text"
            inputMode="numeric"
            value={values.price}
            onChange={(e) => set('price', e.target.value)}
            aria-invalid={!!fieldErrors.price}
            aria-describedby={fieldErrors.price ? 'menu-field-price-error' : undefined}
            disabled={submitting}
            className={inputStyle}
          />
        </Field>

        <Field
          id="menu-field-durationMinutes"
          label="時間（分）"
          required
          error={fieldErrors.durationMinutes}
          hint="5分単位で入力してください。片付けの時間も含めます。"
        >
          <input
            id="menu-field-durationMinutes"
            type="text"
            inputMode="numeric"
            value={values.durationMinutes}
            onChange={(e) => set('durationMinutes', e.target.value)}
            aria-invalid={!!fieldErrors.durationMinutes}
            aria-describedby={`menu-field-durationMinutes-hint${
              fieldErrors.durationMinutes ? ' menu-field-durationMinutes-error' : ''
            }`}
            disabled={submitting}
            className={inputStyle}
          />
        </Field>

        <div>
          <label className="min-h-[44px] flex items-center gap-3 text-sm text-gray-700">
            <input
              id="menu-field-isActive"
              type="checkbox"
              checked={values.isActive}
              onChange={(e) => set('isActive', e.target.checked)}
              disabled={submitting}
              aria-describedby="menu-field-isActive-hint"
              className="h-5 w-5 shrink-0"
            />
            WEB予約で受け付ける
          </label>
          <p id="menu-field-isActive-hint" className="text-xs text-gray-500">
            外すと、HPと予約の画面に表示されません。
          </p>
        </div>

        <div className="flex items-center justify-end gap-3 pt-2">
          {isSaved && (
            <p aria-hidden className="text-xs text-green-700">
              保存しました。
            </p>
          )}
          {submitting ? (
            <SecondaryButton type="button" disabled>
              やめる
            </SecondaryButton>
          ) : (
            <Link
              href={listHref}
              scroll={false}
              className="min-h-[44px] inline-flex items-center border border-gray-300 bg-white text-sm font-medium px-5 rounded-full transition-colors text-gray-700 hover:bg-gray-50"
            >
              やめる
            </Link>
          )}
          <PrimaryButton ref={saveRef} type="submit" disabled={submitting}>
            {submitting ? '保存しています…' : '保存する'}
          </PrimaryButton>
        </div>
      </form>
    </div>
  )
}
