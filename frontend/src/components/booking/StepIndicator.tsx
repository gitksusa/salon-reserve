export type Step = 'menu' | 'time' | 'info' | 'confirm' | 'done'

const STEPS = [
  { key: 'menu', label: 'メニュー' },
  { key: 'time', label: '日時' },
  { key: 'info', label: 'お客様情報' },
  { key: 'done', label: '完了' },
]

function stepToIndex(step: Step): number {
  if (step === 'menu') return 0
  if (step === 'time') return 1
  if (step === 'info' || step === 'confirm') return 2
  return 3 // done
}

export default function StepIndicator({ currentStep }: { currentStep: Step }) {
  const currentIndex = stepToIndex(currentStep)

  return (
    <nav aria-label="予約の手順" style={{ marginBottom: '1.5rem' }}>
      <ol
        style={{
          display: 'flex',
          gap: '0.375rem 0.625rem',
          listStyle: 'none',
          padding: 0,
          margin: 0,
          flexWrap: 'wrap',
        }}
      >
        {STEPS.map((s, i) => (
          <li
            key={s.key}
            aria-current={i === currentIndex ? 'step' : undefined}
            style={{
              display: 'flex',
              alignItems: 'center',
              gap: '0.1875rem',
              fontSize: '0.75rem',
              color: i === currentIndex ? 'var(--mood-heading)' : 'var(--mood-fg-muted)',
              fontWeight: i === currentIndex ? 500 : 400,
            }}
          >
            <span
              style={{
                display: 'inline-flex',
                alignItems: 'center',
                justifyContent: 'center',
                width: '1.25rem',
                height: '1.25rem',
                borderRadius: '50%',
                fontSize: '0.6875rem',
                background: i === currentIndex ? 'var(--mood-accent)' : 'transparent',
                color: i === currentIndex ? 'var(--mood-accent-fg)' : 'var(--mood-fg-muted)',
                border: i === currentIndex ? 'none' : '1px solid var(--mood-border)',
              }}
            >
              {i + 1}
            </span>
            {s.label}
          </li>
        ))}
      </ol>
    </nav>
  )
}
