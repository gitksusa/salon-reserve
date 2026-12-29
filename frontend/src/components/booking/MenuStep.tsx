import { MAX_MENUS } from '@/lib/booking/menus'
import { formatPrice, formatDuration } from '@/lib/salon/format'

export type MenuInfo = {
  id: string
  name: string
  description: string | null
  price: number
  durationMinutes: number
}

type Props = {
  menus: MenuInfo[]
  selectedIds: string[]
  onChange: (ids: string[]) => void
  onNext: (ids: string[]) => void
}

export default function MenuStep({ menus, selectedIds, onChange, onNext }: Props) {
  if (menus.length === 0) {
    return (
      <div style={{ padding: '2rem 0', color: 'var(--mood-fg-muted)', textAlign: 'center' }}>
        現在、WEBで予約できるメニューがありません。
      </div>
    )
  }

  const atMax = selectedIds.length >= MAX_MENUS

  function toggle(id: string) {
    if (selectedIds.includes(id)) {
      onChange(selectedIds.filter((x) => x !== id))
    } else {
      if (atMax) return
      onChange([...selectedIds, id])
    }
  }

  const totalMinutes = menus
    .filter((m) => selectedIds.includes(m.id))
    .reduce((s, m) => s + m.durationMinutes, 0)
  const totalPrice = menus
    .filter((m) => selectedIds.includes(m.id))
    .reduce((s, m) => s + m.price, 0)

  return (
    <>
      <h1
        style={{
          fontFamily: 'var(--font-heading)',
          fontSize: '1.25rem',
          fontWeight: 500,
          color: 'var(--mood-heading)',
          marginBottom: '0.25rem',
        }}
      >
        メニューを選んでください
      </h1>
      <p style={{ fontSize: '0.875rem', color: 'var(--mood-fg-muted)', marginBottom: '1.25rem' }}>
        複数選べます。
      </p>

      <ul style={{ listStyle: 'none', padding: 0, margin: 0, display: 'flex', flexDirection: 'column', gap: '0.75rem' }}>
        {menus.map((m) => {
          const checked = selectedIds.includes(m.id)
          const disabled = !checked && atMax

          return (
            <li key={m.id}>
              <label
                htmlFor={`menu-${m.id}`}
                className="has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-offset-2 has-[:focus-visible]:outline-[var(--mood-accent)]"
                style={{
                  display: 'block',
                  cursor: disabled ? 'not-allowed' : 'pointer',
                  border: checked
                    ? '2px solid var(--mood-accent)'
                    : '1px solid var(--mood-border)',
                  borderRadius: '0.5rem',
                  padding: checked ? '0.75rem 0.9375rem' : '0.8125rem 1rem',
                  background: checked ? 'var(--mood-bg-alt)' : 'var(--mood-bg)',
                  opacity: disabled ? 0.45 : 1,
                  transition: 'border-color 0.15s, background 0.15s',
                }}
              >
                <input
                  type="checkbox"
                  id={`menu-${m.id}`}
                  checked={checked}
                  disabled={disabled}
                  onChange={() => toggle(m.id)}
                  style={{
                    position: 'absolute',
                    width: '1px',
                    height: '1px',
                    padding: 0,
                    margin: '-1px',
                    overflow: 'hidden',
                    clip: 'rect(0,0,0,0)',
                    whiteSpace: 'nowrap',
                    borderWidth: 0,
                  }}
                />
                <div style={{ display: 'flex', alignItems: 'flex-start', gap: '0.75rem' }}>
                  <span
                    aria-hidden="true"
                    style={{
                      flexShrink: 0,
                      marginTop: '2px',
                      width: '1.125rem',
                      height: '1.125rem',
                      borderRadius: '0.25rem',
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
                    {checked ? '✓' : ''}
                  </span>
                  <div style={{ flex: 1, minWidth: 0 }}>
                    <div
                      style={{
                        fontWeight: 500,
                        color: 'var(--mood-heading)',
                        marginBottom: '0.125rem',
                      }}
                    >
                      {m.name}
                    </div>
                    {m.description && (
                      <div
                        style={{
                          fontSize: '0.8125rem',
                          color: 'var(--mood-fg-muted)',
                          marginBottom: '0.375rem',
                          lineHeight: 1.5,
                        }}
                      >
                        {m.description}
                      </div>
                    )}
                    <div style={{ fontSize: '0.875rem', color: 'var(--mood-fg)' }}>
                      {formatPrice(m.price)}　{formatDuration(m.durationMinutes)}
                    </div>
                  </div>
                </div>
              </label>
            </li>
          )
        })}
      </ul>

      {atMax && (
        <p
          style={{
            marginTop: '1rem',
            fontSize: '0.875rem',
            color: 'var(--mood-fg-muted)',
            textAlign: 'center',
          }}
        >
          一度に選べるのは10件までです。
        </p>
      )}

      {/* fixed bottom bar */}
      <div
        style={{
          position: 'fixed',
          bottom: 0,
          left: 0,
          right: 0,
          zIndex: 40,
          background: 'var(--mood-bg-solid)',
          borderTop: '1px solid var(--mood-border)',
          padding: '0.75rem 1rem',
          paddingBottom: 'calc(0.75rem + env(safe-area-inset-bottom, 0px))',
        }}
      >
        <div style={{ maxWidth: '48rem', margin: '0 auto' }}>
          <div
            style={{
              fontSize: '0.875rem',
              color: 'var(--mood-fg-muted)',
              marginBottom: '0.5rem',
              minHeight: '1.25rem',
            }}
          >
            {selectedIds.length === 0 ? (
              'メニューを選んでください'
            ) : (
              <>
                合計　{formatDuration(totalMinutes)}　{formatPrice(totalPrice)}
              </>
            )}
          </div>
          <button
            type="button"
            disabled={selectedIds.length === 0}
            onClick={() => onNext(selectedIds)}
            style={{
              width: '100%',
              minHeight: '44px',
              borderRadius: '0.5rem',
              border: 'none',
              cursor: selectedIds.length === 0 ? 'not-allowed' : 'pointer',
              background:
                selectedIds.length === 0 ? 'var(--mood-border)' : 'var(--mood-accent)',
              color:
                selectedIds.length === 0 ? 'var(--mood-fg-muted)' : 'var(--mood-accent-fg)',
              fontSize: '1rem',
              fontWeight: 500,
              transition: 'background 0.15s',
            }}
          >
            日時を選ぶ
          </button>
        </div>
      </div>
    </>
  )
}
