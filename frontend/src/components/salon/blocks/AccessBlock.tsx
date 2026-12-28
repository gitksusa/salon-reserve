import type { AccessContent, SiteInfo } from "@/types/site-content"
import SectionHeading from "@/components/salon/shared/SectionHeading"
import BookingCta from "@/components/salon/shared/BookingCta"

type Props = {
  content?: AccessContent
  displayName: string
  siteInfo?: Pick<SiteInfo, "address" | "phone" | "businessHours" | "closedDays" | "nearestStation">
  lineUrl?: string
  ctaText?: string
  webUrl?: string
  webText?: string
}

export default function AccessBlock({ content, displayName, siteInfo, lineUrl, ctaText, webUrl, webText }: Props) {
  const hasMap = !!content?.map_url
  const hasMapButton = !!(content?.map_url || content?.maps_link)
  const mapsLinkUrl = content?.maps_link ?? content?.map_url ?? undefined

  const infoRows = [
    siteInfo?.address && { label: "住所", value: siteInfo.address },
    siteInfo?.nearestStation && { label: "アクセス", value: siteInfo.nearestStation },
    siteInfo?.businessHours && { label: "営業時間", value: siteInfo.businessHours },
    siteInfo?.closedDays && { label: "定休日", value: siteInfo.closedDays },
    siteInfo?.phone && { label: "TEL", value: siteInfo.phone },
  ].filter(Boolean) as { label: string; value: string }[]

  return (
    <section
      id="access"
      className="py-24 px-6"
      style={{ backgroundColor: "var(--mood-bg-alt)" }}
    >
      <div className="max-w-2xl mx-auto">
        <SectionHeading title="店舗情報" subtitle="Access & Info" />

        <p
          className="text-center text-xl font-light tracking-widest mb-8"
          style={{ color: "var(--mood-heading)" }}
        >
          {displayName}
        </p>

        {infoRows.length > 0 && (
          <div
            className="rounded-xl overflow-hidden mb-10"
            style={{ border: "1px solid var(--mood-border)" }}
          >
            {infoRows.map((row, i) => (
              <div
                key={row.label}
                className="flex gap-4 px-5 py-4 text-sm font-light"
                style={{
                  backgroundColor: i % 2 === 0 ? "var(--mood-bg)" : "var(--mood-bg-alt)",
                  borderBottom: i < infoRows.length - 1 ? "1px solid var(--mood-border)" : undefined,
                }}
              >
                <span
                  className="flex-shrink-0 w-20 tracking-wider"
                  style={{ color: "var(--mood-accent)" }}
                >
                  {row.label}
                </span>
                <span style={{ color: "var(--mood-fg)" }}>{row.value}</span>
              </div>
            ))}
          </div>
        )}

        {hasMap && (
          <div className="mb-6">
            <div className="rounded-xl overflow-hidden" style={{ height: "280px" }}>
              <iframe
                src={content!.map_url!}
                width="100%"
                height="100%"
                className="w-full h-full"
                loading="lazy"
                referrerPolicy="no-referrer-when-downgrade"
                title="店舗地図"
              />
            </div>
            {mapsLinkUrl && (
              <div className="flex justify-end mt-1.5">
                <a
                  href={mapsLinkUrl}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="text-xs font-light tracking-wider flex items-center gap-1 transition hover:brightness-75"
                  style={{ color: "var(--mood-accent)" }}
                >
                  Google マップで開く
                  <svg width="11" height="11" viewBox="0 0 12 12" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden>
                    <path d="M3 9L9 3M9 3H5M9 3V7" />
                  </svg>
                </a>
              </div>
            )}
          </div>
        )}

        {content?.map_note && (
          <p
            className="text-xs font-light leading-relaxed mb-6 text-center"
            style={{ color: "var(--mood-fg-muted)" }}
          >
            {content.map_note}
          </p>
        )}

        <div className="space-y-3">
          {hasMapButton && mapsLinkUrl && (
            <a
              href={mapsLinkUrl}
              target="_blank"
              rel="noopener noreferrer"
              className="flex items-center justify-between w-full px-6 py-4 rounded-full font-light tracking-wide transition hover:brightness-90"
              style={{ backgroundColor: "var(--mood-accent)", color: "var(--mood-accent-fg)" }}
            >
              <span className="flex items-center gap-2">
                <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden>
                  <path d="M12 2C8.13 2 5 5.13 5 9c0 5.25 7 13 7 13s7-7.75 7-13c0-3.87-3.13-7-7-7z"/>
                  <circle cx="12" cy="9" r="2.5"/>
                </svg>
                Googleマップで確認
              </span>
              <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden>
                <path d="M9 18l6-6-6-6"/>
              </svg>
            </a>
          )}

          <BookingCta
            text={ctaText}
            lineUrl={lineUrl}
            webUrl={webUrl}
            webText={webText}
            layout="column"
          />
        </div>
      </div>
    </section>
  )
}
