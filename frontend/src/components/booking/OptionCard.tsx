import type { ReactNode } from 'react'
import { hiddenStyle } from './parts'

type Props = {
  type: 'radio' | 'checkbox'
  id: string
  name: string
  title: string
  description?: string | null
  checked: boolean
  disabled: boolean
  onChange: () => void
  children?: ReactNode
}

// One choice as a card. The whole card can be pressed.
export default function OptionCard({
  type,
  id,
  name,
  title,
  description,
  checked,
  disabled,
  onChange,
  children,
}: Props) {
  return (
    <label
      htmlFor={id}
      className="has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-offset-2 has-[:focus-visible]:outline-[var(--mood-accent)]"
      style={{
        display: 'block',
        position: 'relative',
        cursor: disabled ? 'not-allowed' : 'pointer',
        border: checked ? '2px solid var(--mood-accent)' : '1px solid var(--mood-border)',
        borderRadius: '0.5rem',
        padding: checked ? '0.75rem 0.9375rem' : '0.8125rem 1rem',
        background: checked ? 'var(--mood-bg-alt)' : 'var(--mood-bg)',
        opacity: disabled ? 0.45 : 1,
        transition: 'border-color 0.15s, background 0.15s',
      }}
    >
      <input
        type={type}
        id={id}
        name={name}
        checked={checked}
        disabled={disabled}
        onChange={onChange}
        style={hiddenStyle}
      />
      <div style={{ display: 'flex', alignItems: 'flex-start', gap: '0.75rem' }}>
        <span
          aria-hidden="true"
          style={{
            flexShrink: 0,
            marginTop: '2px',
            width: '1.125rem',
            height: '1.125rem',
            borderRadius: type === 'radio' ? '50%' : '0.25rem',
            border: checked ? 'none' : '1.5px solid var(--mood-border)',
            background: checked ? 'var(--mood-accent)' : 'transparent',
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'center',
            color: 'var(--mood-accent-fg)',
            fontSize: '0.75rem',
            fontWeight: 700,
          }}
        >
          {checked && '✓'}
        </span>
        <div style={{ flex: 1, minWidth: 0 }}>
          <div style={{ fontWeight: 500, color: 'var(--mood-heading)' }}>{title}</div>
          {description && (
            <div
              style={{
                fontSize: '0.8125rem',
                color: 'var(--mood-fg-muted)',
                marginTop: '0.125rem',
                lineHeight: 1.5,
              }}
            >
              {description}
            </div>
          )}
          {children}
        </div>
      </div>
    </label>
  )
}
