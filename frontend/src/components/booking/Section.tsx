import type { ReactNode, RefObject } from 'react'
import { linkBtnStyle, noticeStyle } from './parts'

// A message below the heading of one section
export type Notice = {
  text: string
  onRetry?: () => void
}

type Props = {
  id: string
  title: string
  headingRef: RefObject<HTMLHeadingElement | null>
  notice: Notice | undefined
  children: ReactNode
}

// Not a <section>: the dark mood of the HP has its own look for that
export default function Section({ id, title, headingRef, notice, children }: Props) {
  return (
    <div style={{ marginBottom: '2.5rem' }}>
      <h2
        id={id}
        ref={headingRef}
        tabIndex={-1}
        style={{
          fontFamily: 'var(--font-heading)',
          fontSize: '1.125rem',
          fontWeight: 500,
          color: 'var(--mood-heading)',
          marginBottom: '0.75rem',
        }}
      >
        {title}
      </h2>
      {notice && (
        <div role="alert" style={noticeStyle}>
          <p>{notice.text}</p>
          {notice.onRetry && (
            <button type="button" onClick={notice.onRetry} style={linkBtnStyle}>
              もう一度試す
            </button>
          )}
        </div>
      )}
      {children}
    </div>
  )
}
