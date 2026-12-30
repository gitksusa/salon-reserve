'use client'

import { useEffect, useRef, useState } from 'react'
import { formatJaDate, formatTimeRange } from '@/lib/booking/dates'
import { formatPrice, formatDuration } from '@/lib/salon/format'
import {
  CUSTOMER_FIELDS,
  FIELD_MESSAGES,
  MAX_NOTE_LENGTH,
  noteLength,
  validateCustomer,
  type CustomerErrors,
  type CustomerField,
  type CustomerForm,
} from '@/lib/booking/customer'
import type { MenuInfo } from './MenuStep'
import type { SelectedSlot } from './TimeStep'
import { fixedBarStyle, headingStyle, linkBtnStyle, primaryBtnStyle } from './parts'

type Props = {
  selectedSlot: SelectedSlot
  totalMinutes: number
  totalPrice: number
  selectedMenus: MenuInfo[]
  form: CustomerForm
  rejectedFields: CustomerField[]
  onChange: (patch: Partial<CustomerForm>) => void
  onChangeTime: () => void
  onNext: () => void
}

export default function InfoStep({
  selectedSlot,
  totalMinutes,
  totalPrice,
  selectedMenus,
  form,
  rejectedFields,
  onChange,
  onChangeTime,
  onNext,
}: Props) {
  const [errors, setErrors] = useState<CustomerErrors>(() =>
    Object.fromEntries(rejectedFields.map((f) => [f, FIELD_MESSAGES[f]])),
  )
  const formRef = useRef<HTMLFormElement>(null)

  function focusFirst(fields: CustomerErrors) {
    const first = CUSTOMER_FIELDS.find((f) => fields[f])
    if (first) formRef.current?.querySelector<HTMLElement>(`[name="${first}"]`)?.focus()
  }

  useEffect(() => {
    focusFirst(errors)
    // only for the fields rejected by the API, when the screen opens
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  function change(patch: Partial<CustomerForm>) {
    onChange(patch)
    setErrors((prev) => {
      const next = { ...prev }
      for (const field of Object.keys(patch) as CustomerField[]) delete next[field]
      return next
    })
  }

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    const { normalized, errors: found } = validateCustomer(form)
    setErrors(found)
    if (normalized) onNext()
    else focusFirst(found)
  }

  // Attributes shared by all text fields
  function field(name: 'sei' | 'mei' | 'phone' | 'email' | 'requestNote') {
    return {
      id: `info-${name}`,
      name,
      value: form[name],
      onChange: (e: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) =>
        change({ [name]: e.target.value }),
      'aria-invalid': !!errors[name],
      'aria-describedby': errors[name] ? `err-${name}` : undefined,
      className:
        'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--mood-accent)]',
      style: inputStyle(!!errors[name]),
    }
  }

  const noteLen = noteLength(form.requestNote)
  const menuNames = selectedMenus.map((m) => m.name).join('、')

  return (
    <>
      <h1 style={headingStyle}>お客様情報を入力してください</h1>

      <div style={{ marginBottom: '1.25rem', fontSize: '0.875rem', color: 'var(--mood-fg)' }}>
        <div style={{ fontWeight: 500, color: 'var(--mood-heading)', marginBottom: '0.125rem' }}>
          {formatJaDate(selectedSlot.date, selectedSlot.weekday)}
          {formatTimeRange(selectedSlot.time, totalMinutes)}
        </div>
        <div>
          {menuNames}　{formatDuration(totalMinutes)}　{formatPrice(totalPrice)}
        </div>
        <button type="button" onClick={onChangeTime} style={linkBtnStyle}>
          日時を変える
        </button>
      </div>

      {/* Enter is left to the browser, which ignores it while Japanese text is being converted */}
      <form ref={formRef} onSubmit={handleSubmit} noValidate>
        <div className="grid gap-x-4 sm:grid-cols-2">
          <Field name="sei" label="セイ" error={errors.sei}>
            <input {...field('sei')} type="text" placeholder="ヤマダ" autoComplete="off" required />
          </Field>
          <Field name="mei" label="メイ" error={errors.mei}>
            <input {...field('mei')} type="text" placeholder="ハナコ" autoComplete="off" required />
          </Field>
        </div>

        <Field name="phone" label="電話番号" error={errors.phone}>
          <input
            {...field('phone')}
            type="tel"
            placeholder="09012345678"
            autoComplete="tel-national"
            required
          />
        </Field>

        <Field name="email" label="メールアドレス" error={errors.email}>
          <input
            {...field('email')}
            type="email"
            placeholder="hanako@example.com"
            autoComplete="email"
            required
          />
        </Field>

        <RadioGroup
          name="contactMethod"
          label="ご希望の連絡方法"
          options={[
            ['email', 'メール'],
            ['phone', '電話'],
          ]}
          value={form.contactMethod}
          error={errors.contactMethod}
          onChange={(contactMethod) => change({ contactMethod })}
        />

        <RadioGroup
          name="visitType"
          label="ご来店"
          options={[
            ['first', 'はじめて'],
            ['repeat', '2回目以降'],
          ]}
          value={form.visitType}
          error={errors.visitType}
          onChange={(visitType) => change({ visitType })}
        />

        <Field name="requestNote" label="ご要望" optional error={errors.requestNote}>
          <textarea
            {...field('requestNote')}
            rows={4}
            style={{ ...inputStyle(!!errors.requestNote), resize: 'vertical', minHeight: '6rem' }}
          />
          <div
            style={{
              textAlign: 'right',
              fontSize: '0.75rem',
              color: noteLen > MAX_NOTE_LENGTH ? 'var(--mood-heading)' : 'var(--mood-fg-muted)',
            }}
          >
            {noteLen} / {MAX_NOTE_LENGTH}
          </div>
        </Field>

        <div style={fixedBarStyle}>
          <div style={{ maxWidth: '48rem', margin: '0 auto' }}>
            <button type="submit" style={primaryBtnStyle}>
              確認する
            </button>
          </div>
        </div>
      </form>
    </>
  )
}

function Field({
  name,
  label,
  optional = false,
  error,
  children,
}: {
  name: CustomerField
  label: string
  optional?: boolean
  error: string | undefined
  children: React.ReactNode
}) {
  return (
    <div style={{ marginBottom: '1.25rem' }}>
      <label htmlFor={`info-${name}`} style={labelStyle}>
        {label}
        <Badge>{optional ? '任意' : '必須'}</Badge>
      </label>
      {children}
      <ErrorMessage name={name} error={error} />
    </div>
  )
}

function RadioGroup<V extends string>({
  name,
  label,
  options,
  value,
  error,
  onChange,
}: {
  name: CustomerField
  label: string
  options: [V, string][]
  value: V | ''
  error: string | undefined
  onChange: (value: V) => void
}) {
  return (
    <fieldset
      role="radiogroup"
      aria-required="true"
      aria-invalid={!!error}
      aria-describedby={error ? `err-${name}` : undefined}
      style={{
        border: error ? '2px solid var(--mood-heading)' : '1px solid var(--mood-border)',
        borderRadius: '0.375rem',
        padding: '0.25rem 0.75rem',
        marginBottom: '1.25rem',
      }}
    >
      <legend style={{ ...labelStyle, marginBottom: 0, paddingInline: '0.25rem' }}>
        {label}
        <Badge>必須</Badge>
      </legend>
      <div style={{ display: 'flex', flexWrap: 'wrap', gap: '0 0.5rem' }}>
        {options.map(([v, text]) => (
          <label
            key={v}
            className="has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-offset-2 has-[:focus-visible]:outline-[var(--mood-accent)]"
            style={{
              display: 'inline-flex',
              alignItems: 'center',
              gap: '0.375rem',
              cursor: 'pointer',
              fontSize: '1rem',
              color: 'var(--mood-fg)',
              minHeight: '44px',
              paddingRight: '1rem',
            }}
          >
            <input
              type="radio"
              name={name}
              value={v}
              checked={value === v}
              onChange={() => onChange(v)}
              style={{ width: '1.125rem', height: '1.125rem', accentColor: 'var(--mood-accent)' }}
            />
            {text}
          </label>
        ))}
      </div>
      <ErrorMessage name={name} error={error} />
    </fieldset>
  )
}

function Badge({ children }: { children: React.ReactNode }) {
  return (
    <span
      style={{
        marginLeft: '0.375rem',
        fontSize: '0.6875rem',
        border: '1px solid var(--mood-border)',
        borderRadius: '0.25rem',
        padding: '0 0.25rem',
        verticalAlign: 'middle',
      }}
    >
      {children}
    </span>
  )
}

function ErrorMessage({ name, error }: { name: CustomerField; error: string | undefined }) {
  if (!error) return null
  return (
    <p
      id={`err-${name}`}
      style={{
        marginTop: '0.25rem',
        fontSize: '0.8125rem',
        color: 'var(--mood-heading)',
        fontWeight: 500,
      }}
    >
      {error}
    </p>
  )
}

const labelStyle: React.CSSProperties = {
  display: 'block',
  fontSize: '0.875rem',
  fontWeight: 500,
  color: 'var(--mood-heading)',
  marginBottom: '0.375rem',
}

function inputStyle(hasError: boolean): React.CSSProperties {
  return {
    display: 'block',
    width: '100%',
    minHeight: '44px',
    // smaller text makes iPhones zoom in
    fontSize: '1rem',
    color: 'var(--mood-fg)',
    background: 'var(--mood-bg)',
    border: hasError ? '2px solid var(--mood-heading)' : '1px solid var(--mood-border)',
    borderRadius: '0.375rem',
    padding: '0.5rem 0.75rem',
    boxSizing: 'border-box',
  }
}
