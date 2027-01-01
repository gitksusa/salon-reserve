import Link from 'next/link'

type Props = {
  text?: string
  lineUrl?: string
  webUrl?: string
  webText?: string
  layout?: 'row' | 'column'
  className?: string
}

const BTN =
  'inline-flex items-center justify-center px-1 py-3 rounded-full text-[13px] font-light tracking-normal transition hover:brightness-90 bg-[var(--mood-accent)] text-[var(--mood-accent-fg)]'

export default function BookingCta({
  text,
  lineUrl,
  webUrl,
  webText = 'WEB予約する',
  layout = 'row',
  className = '',
}: Props) {
  const hasLine = !!text
  const hasWeb = !!webUrl

  if (!hasLine && !hasWeb) return null

  const single = !(hasLine && hasWeb)

  const containerClass =
    layout === 'column'
      ? `flex flex-col gap-2 w-full ${className}`
      : single
        ? `flex justify-center ${className}`
        : `booking-cta-row ${className}`

  const btnClass = single && layout === 'row' ? `${BTN} w-full max-w-[240px]` : `${BTN} w-full`

  return (
    <div className={containerClass}>
      {hasLine && (
        lineUrl
          ? (
            <a href={lineUrl} target="_blank" rel="noopener noreferrer" className={btnClass}>
              {text}
            </a>
          )
          : (
            <button type="button" className={btnClass}>
              {text}
            </button>
          )
      )}
      {hasWeb && (
        <Link href={webUrl} className={btnClass}>
          {webText}
        </Link>
      )}
    </div>
  )
}
