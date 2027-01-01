import type { Ref } from 'react'
import {
  MAX_NOTE_LENGTH,
  noteLength,
  type CustomerErrors,
  type CustomerField,
  type CustomerForm,
} from '@/lib/booking/customer'
import { hiddenStyle } from './parts'

type Props = {
  formRef: Ref<HTMLFormElement>
  form: CustomerForm
  errors: CustomerErrors
  onChange: (patch: Partial<CustomerForm>) => void
  onFocus: () => void
  onSubmit: () => void
}

export default function InfoSection({ formRef, form, errors, onChange, onFocus, onSubmit }: Props) {
  // Attributes shared by all text fields
  function field(name: 'sei' | 'mei' | 'phone' | 'email' | 'requestNote') {
    return {
      id: `info-${name}`,
      name,
      value: form[name],
      onChange: (e: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) =>
        onChange({ [name]: e.target.value }),
      'aria-invalid': !!errors[name],
      'aria-describedby': errors[name] ? `err-${name}` : undefined,
      className:
        'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--mood-accent)]',
      style: inputStyle(!!errors[name]),
    }
  }

  const noteLen = noteLength(form.requestNote)

  return (
    // Enter is left to the browser, which ignores it while Japanese text is being converted
    <form
      ref={formRef}
      onFocus={onFocus}
      onSubmit={(e) => {
        e.preventDefault()
        onSubmit()
      }}
      noValidate
    >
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
          onChange={(contactMethod) => onChange({ contactMethod })}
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
          onChange={(visitType) => onChange({ visitType })}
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

        {/* Without it, Enter would do nothing. The one to see is in the fixed bar. */}
        <button type="submit" tabIndex={-1} aria-hidden style={hiddenStyle} />
      </form>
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
