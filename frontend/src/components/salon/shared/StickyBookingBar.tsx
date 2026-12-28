import BookingCta from '@/components/salon/shared/BookingCta'

type Props = {
  text?: string
  lineUrl?: string
  webUrl?: string
  webText?: string
}

export default function StickyBookingBar({ text, lineUrl, webUrl, webText }: Props) {
  const hasLine = !!text
  const hasWeb = !!webUrl
  if (!hasLine && !hasWeb) return null

  return (
    <div
      className="fixed bottom-0 left-0 right-0 z-50 md:hidden px-4 pt-3 border-t border-[var(--mood-border)]"
      style={{
        backgroundColor: 'var(--mood-bg-glass)',
        backdropFilter: 'blur(8px)',
        paddingBottom: 'calc(0.75rem + env(safe-area-inset-bottom, 0px))',
      }}
    >
      <BookingCta
        text={text}
        lineUrl={lineUrl}
        webUrl={webUrl}
        webText={webText}
        layout="row"
      />
    </div>
  )
}
