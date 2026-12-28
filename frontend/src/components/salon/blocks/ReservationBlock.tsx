import type { ReservationContent } from "@/types/site-content"
import SectionHeading from "@/components/salon/shared/SectionHeading"
import BookingCta from "@/components/salon/shared/BookingCta"

type Props = {
  content?: ReservationContent
  phone?: string
}

export default function ReservationBlock({ content, phone }: Props) {
  const ctaText = content?.cta_text ?? ""
  const lineUrl = content?.line_url ?? ""
  const webUrl = content?.web_url ?? ""
  const webText = content?.web_text ?? "WEB予約する"

  const hasBooking = !!ctaText || !!webUrl

  const phoneNote = content?.phone_note
  const showPhone = !!(phone || phoneNote)

  return (
    <section id="reservation" className="py-24 px-6" style={{ backgroundColor: "var(--mood-bg)" }}>
      <div className="max-w-xl mx-auto text-center">
        <SectionHeading title={content?.title || "ご予約"} subtitle="Reservation" />
        {content?.body && (
          <p className="mb-10 font-light leading-relaxed" style={{ color: "var(--mood-fg)" }}>
            {content.body}
          </p>
        )}
        {hasBooking && (
          <div className="flex justify-center">
            <BookingCta
              text={ctaText || undefined}
              lineUrl={lineUrl || undefined}
              webUrl={webUrl || undefined}
              webText={webText}
              layout="row"
              className="w-full max-w-sm"
            />
          </div>
        )}
        {showPhone && (
          <p className="mt-8 text-sm font-light" style={{ color: "var(--mood-fg-muted)" }}>
            お電話でのお問い合わせ：
            {phone
              ? <a href={`tel:${phone}`} className="underline underline-offset-2">{phone}</a>
              : phoneNote
            }
          </p>
        )}
      </div>
    </section>
  )
}
