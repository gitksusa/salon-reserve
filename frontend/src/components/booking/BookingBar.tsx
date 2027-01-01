import type { ReactNode, Ref } from 'react'
import { primaryBtnStyle } from './parts'

type Props = {
  text: ReactNode
  // Without it there is only the text
  action: { label: string; disabled?: boolean; onClick: () => void } | null
  buttonRef: Ref<HTMLButtonElement>
}

// The fixed bar at the bottom. Its edges are the same as those of the page.
export default function BookingBar({ text, action, buttonRef }: Props) {
  return (
    <div
      style={{
        position: 'fixed',
        bottom: 0,
        left: 0,
        right: 0,
        zIndex: 40,
        background: 'var(--mood-bg-solid)',
        borderTop: '1px solid var(--mood-border)',
      }}
    >
      <div
        style={{
          maxWidth: '48rem',
          margin: '0 auto',
          padding: '0.75rem 16px',
          paddingBottom: 'calc(0.75rem + env(safe-area-inset-bottom, 0px))',
        }}
      >
        {/* Always two lines high, so that the bar does not move */}
        <div
          role="status"
          style={{
            display: 'flex',
            flexDirection: 'column',
            justifyContent: 'center',
            minHeight: '3rem',
            lineHeight: '1.5rem',
            marginBottom: '0.5rem',
            fontSize: '0.875rem',
            color: 'var(--mood-fg)',
          }}
        >
          {text}
        </div>
        {action && (
          <button
            ref={buttonRef}
            type="button"
            onClick={action.onClick}
            disabled={action.disabled}
            style={{ ...primaryBtnStyle, ...(action.disabled && { opacity: 0.6, cursor: 'default' }) }}
          >
            {action.label}
          </button>
        )}
      </div>
    </div>
  )
}
