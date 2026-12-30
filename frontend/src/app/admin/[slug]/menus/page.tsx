'use client'

import { useCallback, useEffect, useRef, useState } from 'react'
import { useParams } from 'next/navigation'
import { AdminMenu, listMenus, createMenu, updateMenu, MenuBody } from '@/lib/admin/api'
import { formatPrice, formatDuration } from '@/lib/salon/format'
import { PrimaryButton, SecondaryButton, Field, ApiErrorMessage, inputStyle } from '@/components/admin/ui'

// ---------- form helpers ----------

function normalizeNumeric(s: string): string {
  return s
    .replace(/[０-９]/g, (c) => String.fromCharCode(c.charCodeAt(0) - 0xfee0))
    .replace(/,|，/g, '')
    .trim()
}

type FormValues = {
  name: string
  description: string
  price: string
  durationMinutes: string
  isActive: boolean
}

type FieldName = 'name' | 'description' | 'price' | 'durationMinutes'
type FormErrors = Partial<Record<FieldName, string>>

// In the order they appear on the screen
const FIELD_NAMES: FieldName[] = ['name', 'description', 'price', 'durationMinutes']

const REQUIRED = '入力してください。'
const FIELD_MESSAGES: Record<FieldName, string> = {
  name: '50文字以内で入力してください。',
  description: '200文字以内で入力してください。',
  price: '0〜1,000,000の整数で入力してください。',
  durationMinutes: '5〜600の、5の倍数で入力してください。',
}

// Digits only: Number() alone would also accept "1e3" and "0x10"
function isIntegerBetween(s: string, min: number, max: number): boolean {
  return /^[0-9]+$/.test(s) && Number(s) >= min && Number(s) <= max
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

function apiErrorToMessage(status: number): string {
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

// ---------- dialog ----------

type DialogMode = { kind: 'add' } | { kind: 'edit'; menu: AdminMenu }

type MenuDialogProps = {
  mode: DialogMode
  slug: string
  onClose: () => void
  onSaved: () => void
}

function MenuDialog({ mode, slug, onClose, onSaved }: MenuDialogProps) {
  const dialogRef = useRef<HTMLDialogElement>(null)
  const firstInputRef = useRef<HTMLInputElement>(null)
  const savedRef = useRef(false)
  const [submitting, setSubmitting] = useState(false)
  const [fieldErrors, setFieldErrors] = useState<FormErrors>({})
  const [apiError, setApiError] = useState('')

  const initial: FormValues =
    mode.kind === 'edit'
      ? {
          name: mode.menu.name,
          description: mode.menu.description ?? '',
          price: String(mode.menu.price),
          durationMinutes: String(mode.menu.durationMinutes),
          isActive: mode.menu.isActive,
        }
      : { name: '', description: '', price: '', durationMinutes: '', isActive: true }

  const [values, setValues] = useState<FormValues>(initial)

  useEffect(() => {
    dialogRef.current?.showModal()
    firstInputRef.current?.focus()
  }, [])

  // Move to the first error. This runs after the fields are enabled again.
  useEffect(() => {
    const first = FIELD_NAMES.find((f) => fieldErrors[f])
    if (first) document.getElementById(`menu-field-${first}`)?.focus()
  }, [fieldErrors])

  useEffect(() => {
    const dialog = dialogRef.current
    if (!dialog) return
    const handleCancel = (e: Event) => {
      if (submitting) e.preventDefault()
    }
    dialog.addEventListener('cancel', handleCancel)
    return () => dialog.removeEventListener('cancel', handleCancel)
  }, [submitting])

  function set(key: keyof FormValues, value: string | boolean) {
    setValues((v) => ({ ...v, [key]: value }))
  }

  function handleNativeClose() {
    if (!savedRef.current) onClose()
  }

  function handleCancelClick() {
    dialogRef.current?.close()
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
    setSubmitting(true)

    const desc = values.description.trim() || null
    const body: MenuBody = {
      name: values.name.trim(),
      description: desc,
      price: Number(normalizeNumeric(values.price)),
      durationMinutes: Number(normalizeNumeric(values.durationMinutes)),
      isActive: values.isActive,
    }

    const result =
      mode.kind === 'add'
        ? await createMenu(slug, body)
        : await updateMenu(slug, mode.menu.id, body)

    setSubmitting(false)

    if (!result.ok) {
      if (result.status === 400 && result.fields.length > 0) {
        setFieldErrors(fieldsToErrors(result.fields))
      } else {
        setApiError(apiErrorToMessage(result.status))
      }
      return
    }

    savedRef.current = true
    dialogRef.current?.close()
    onSaved()
  }

  return (
    <dialog
      ref={dialogRef}
      className="m-auto w-full max-w-lg rounded-lg shadow-xl p-0 backdrop:bg-black/40"
      onClose={handleNativeClose}
      // Some browsers close on the second Escape even when "cancel" is prevented
      {...{ closedby: submitting ? 'none' : 'closerequest' }}
    >
      <div className="px-6 py-5">
        <h2 className="text-base font-semibold text-gray-800 mb-4">
          {mode.kind === 'add' ? 'メニューを追加' : 'メニューを編集'}
        </h2>

        {mode.kind === 'edit' && (
          <p className="text-sm text-gray-600 bg-blue-50 border border-blue-200 rounded px-3 py-2 mb-4">
            変更は、次の予約から使われます。すでにある予約の内容は変わりません。
          </p>
        )}

        {apiError && (
          <div className="mb-4">
            <ApiErrorMessage message={apiError} />
          </div>
        )}

        <form onSubmit={handleSubmit} noValidate className="space-y-4">
          <Field id="menu-field-name" label="メニュー名" required error={fieldErrors.name}>
            <input
              ref={firstInputRef}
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

          <div className="flex justify-end gap-3 pt-2">
            <SecondaryButton type="button" onClick={handleCancelClick} disabled={submitting}>
              キャンセル
            </SecondaryButton>
            <PrimaryButton type="submit" disabled={submitting}>
              {submitting ? '保存しています…' : '保存する'}
            </PrimaryButton>
          </div>
        </form>
      </div>
    </dialog>
  )
}

// ---------- page ----------

export default function MenusPage() {
  const params = useParams<{ slug: string }>()
  const slug = params.slug

  const [menus, setMenus] = useState<AdminMenu[] | null>(null)
  const [loadError, setLoadError] = useState(false)
  const [loading, setLoading] = useState(true)

  const [dialogMode, setDialogMode] = useState<DialogMode | null>(null)
  const [triggerRef, setTriggerRef] = useState<HTMLElement | null>(null)
  const [savedMsg, setSavedMsg] = useState('')

  const load = useCallback(async () => {
    setLoading(true)
    setLoadError(false)
    const result = await listMenus(slug)
    if (result.ok) {
      setMenus(result.data.menus)
    } else {
      setLoadError(true)
    }
    setLoading(false)
  }, [slug])

  useEffect(() => {
    load()
  }, [load])

  function openAdd(e: React.MouseEvent<HTMLButtonElement>) {
    setSavedMsg('')
    setTriggerRef(e.currentTarget)
    setDialogMode({ kind: 'add' })
  }

  function openEdit(e: React.MouseEvent<HTMLButtonElement>, menu: AdminMenu) {
    setSavedMsg('')
    setTriggerRef(e.currentTarget)
    setDialogMode({ kind: 'edit', menu })
  }

  function handleClose() {
    setDialogMode(null)
    triggerRef?.focus()
  }

  function handleSaved() {
    setDialogMode(null)
    triggerRef?.focus()
    load()
    setSavedMsg('保存しました。')
  }

  return (
    <>
      <div className="flex items-center justify-between mb-6">
        <h2 className="text-xl font-semibold text-gray-800">メニュー</h2>
        <PrimaryButton onClick={openAdd}>メニューを追加</PrimaryButton>
      </div>

      {/* Always present, so that screen readers notice the new text */}
      <div role="status">
        {savedMsg && (
          <p className="text-sm text-green-700 bg-green-50 border border-green-200 rounded px-3 py-2 mb-4">
            {savedMsg}
          </p>
        )}
      </div>

      {/* While reloading, the list stays: the focus is on one of its buttons */}
      {loading && menus === null && (
        <p className="text-sm text-gray-500">読み込み中...</p>
      )}

      {!loading && loadError && (
        <div className="space-y-2">
          <p className="text-sm text-gray-700">メニューを取得できませんでした。</p>
          <SecondaryButton onClick={load}>もう一度試す</SecondaryButton>
        </div>
      )}

      {!loadError && menus !== null && menus.length === 0 && (
        <p className="text-sm text-gray-500">メニューはまだありません。</p>
      )}

      {!loadError && menus !== null && menus.length > 0 && (
        <ul className="space-y-3">
          {menus.map((menu) => (
            <li
              key={menu.id}
              className={`border border-gray-200 rounded-lg px-5 py-4 flex items-start justify-between gap-4 ${menu.isActive ? 'bg-white' : 'bg-gray-100'}`}
            >
              <div className="min-w-0">
                <div className="flex items-center gap-2 flex-wrap">
                  <span className="font-medium text-gray-800 text-sm break-words min-w-0">{menu.name}</span>
                  {menu.isActive ? (
                    <span className="text-xs px-1.5 py-0.5 rounded bg-blue-100 text-blue-700">受付中</span>
                  ) : (
                    <span className="text-xs px-1.5 py-0.5 rounded bg-gray-600 text-white">停止中</span>
                  )}
                </div>
                {menu.description && (
                  <p className="text-xs text-gray-500 mt-1 whitespace-pre-wrap">{menu.description}</p>
                )}
                <p className="text-xs text-gray-600 mt-1">
                  {formatPrice(menu.price)}　{formatDuration(menu.durationMinutes)}
                </p>
              </div>
              <button
                onClick={(e) => openEdit(e, menu)}
                className="min-h-[44px] shrink-0 text-sm text-blue-600 hover:text-blue-800 underline px-2"
              >
                編集
              </button>
            </li>
          ))}
        </ul>
      )}

      {dialogMode && (
        <MenuDialog
          mode={dialogMode}
          slug={slug}
          onClose={handleClose}
          onSaved={handleSaved}
        />
      )}
    </>
  )
}
