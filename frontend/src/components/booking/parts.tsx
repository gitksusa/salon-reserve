import type { CSSProperties, ReactNode } from 'react'

// Parts shared by the sections, the confirmation and the done screen

export function SummaryRow({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div
      style={{
        display: 'grid',
        gridTemplateColumns: '7rem minmax(0, 1fr)',
        gap: '0 0.75rem',
        padding: '0.625rem 0',
        borderBottom: '1px solid var(--mood-border)',
        fontSize: '0.9375rem',
      }}
    >
      <dt style={{ fontSize: '0.8125rem', lineHeight: '1.5rem', color: 'var(--mood-fg-muted)', fontWeight: 400 }}>
        {label}
      </dt>
      <dd
        style={{
          color: 'var(--mood-fg)',
          margin: 0,
          whiteSpace: 'pre-wrap',
          overflowWrap: 'anywhere',
        }}
      >
        {children}
      </dd>
    </div>
  )
}

export const headingStyle: CSSProperties = {
  fontFamily: 'var(--font-heading)',
  fontSize: '1.25rem',
  fontWeight: 500,
  color: 'var(--mood-heading)',
  marginBottom: '1rem',
}

export const noticeStyle: CSSProperties = {
  marginBottom: '0.75rem',
  padding: '0.75rem',
  background: 'var(--mood-bg-alt)',
  border: '2px solid var(--mood-heading)',
  borderRadius: '0.375rem',
  fontSize: '0.875rem',
  color: 'var(--mood-heading)',
  fontWeight: 500,
}

export const optionListStyle: CSSProperties = {
  listStyle: 'none',
  padding: 0,
  margin: 0,
  display: 'flex',
  flexDirection: 'column',
  gap: '0.75rem',
}

// Only for screen readers and the keyboard
export const hiddenStyle: CSSProperties = {
  position: 'absolute',
  width: '1px',
  height: '1px',
  padding: 0,
  margin: '-1px',
  overflow: 'hidden',
  clip: 'rect(0,0,0,0)',
  whiteSpace: 'nowrap',
  borderWidth: 0,
}

export const primaryBtnStyle: CSSProperties = {
  width: '100%',
  minHeight: '44px',
  borderRadius: '0.5rem',
  border: 'none',
  cursor: 'pointer',
  background: 'var(--mood-accent)',
  color: 'var(--mood-accent-fg)',
  fontSize: '1rem',
  fontWeight: 500,
}

export const linkBtnStyle: CSSProperties = {
  background: 'none',
  border: 'none',
  cursor: 'pointer',
  color: 'var(--mood-heading)',
  textDecoration: 'underline',
  textUnderlineOffset: '2px',
  fontSize: '0.875rem',
  padding: 0,
  minHeight: '44px',
  display: 'inline-flex',
  alignItems: 'center',
}
