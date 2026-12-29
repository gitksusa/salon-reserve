export default function BookingHeader({
  slug,
  tenantName,
}: {
  slug: string
  tenantName: string
}) {
  return (
    <header
      style={{
        position: 'sticky',
        top: 'var(--demo-banner-h, 0px)',
        zIndex: 50,
        background: 'var(--mood-bg-solid)',
        borderBottom: '1px solid var(--mood-border)',
        height: '3rem',
        display: 'flex',
        alignItems: 'center',
      }}
    >
      <div
        style={{
          maxWidth: '48rem',
          width: '100%',
          margin: '0 auto',
          padding: '0 16px',
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between',
        }}
      >
        <span
          style={{
            fontWeight: 500,
            color: 'var(--mood-heading)',
            fontSize: '0.9375rem',
          }}
        >
          {tenantName}
        </span>
        <a
          href={`/${slug}`}
          style={{
            color: 'var(--mood-fg-muted)',
            fontSize: '0.875rem',
            textDecoration: 'underline',
            textUnderlineOffset: '2px',
            minHeight: '44px',
            display: 'inline-flex',
            alignItems: 'center',
          }}
        >
          HPに戻る
        </a>
      </div>
    </header>
  )
}
