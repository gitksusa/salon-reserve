import { MAX_MENUS } from '@/lib/booking/menus'
import type { MenuInfo } from '@/lib/booking/salon'
import { formatPrice, formatDuration } from '@/lib/salon/format'
import OptionCard from './OptionCard'
import { optionListStyle } from './parts'

type Props = {
  menus: MenuInfo[]
  selectedIds: string[]
  disabled: boolean
  onChange: (ids: string[]) => void
}

export default function MenuSection({ menus, selectedIds, disabled, onChange }: Props) {
  const atMax = selectedIds.length >= MAX_MENUS

  function toggle(id: string) {
    if (selectedIds.includes(id)) {
      onChange(selectedIds.filter((x) => x !== id))
    } else {
      if (atMax) return
      onChange([...selectedIds, id])
    }
  }

  return (
    <>
      <p style={{ fontSize: '0.875rem', color: 'var(--mood-fg-muted)', marginBottom: '0.75rem' }}>
        複数選べます。
      </p>

      <ul style={optionListStyle}>
        {menus.map((m) => {
          const checked = selectedIds.includes(m.id)
          return (
            <li key={m.id}>
              <OptionCard
                type="checkbox"
                id={`menu-${m.id}`}
                name="menu"
                title={m.name}
                description={m.description}
                checked={checked}
                disabled={disabled || (!checked && atMax)}
                onChange={() => toggle(m.id)}
              >
                <div style={{ fontSize: '0.875rem', color: 'var(--mood-fg)', marginTop: '0.25rem' }}>
                  {formatPrice(m.price)}　{formatDuration(m.durationMinutes)}
                </div>
              </OptionCard>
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
    </>
  )
}
