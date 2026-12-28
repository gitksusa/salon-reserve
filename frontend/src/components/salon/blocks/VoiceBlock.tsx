import Image from "next/image"
import type { VoiceContent, PublicSalonImageEntry } from "@/types/site-content"
import SectionHeading from "@/components/salon/shared/SectionHeading"

type Props = {
  content?: VoiceContent
  backgroundImage?: PublicSalonImageEntry
  itemPhotos?: PublicSalonImageEntry[]
}

export default function VoiceBlock({ content, backgroundImage, itemPhotos }: Props) {
  const items = content?.items ?? []
  if (items.length === 0) return null

  return (
    <section
      id="voice"
      className="relative py-24 px-6 overflow-hidden"
      style={{ backgroundColor: "var(--mood-bg)" }}
    >
      {backgroundImage && (
        <Image
          src={backgroundImage.src}
          alt=""
          fill
          className="object-cover opacity-[0.06]"
          aria-hidden
        />
      )}
      <div className="relative max-w-2xl mx-auto">
        <SectionHeading title={content?.title || "お客様の声"} subtitle="Customer Voice" />

        {content?.note && (
          <p className="mb-10 text-xs font-light leading-relaxed text-center" style={{ color: "var(--mood-fg-muted)" }}>
            {content.note}
          </p>
        )}

        <div className="space-y-8">
          {items.map((item, index) => {
            const photo = itemPhotos?.[index]
            const headerText = item.title ?? item.body.split("。")[0] + "。"
            return (
              <div
                key={item.id}
                className="rounded-2xl overflow-hidden"
                style={{ border: "1px solid var(--mood-border)" }}
              >
                <div
                  className="px-6 py-4"
                  style={{ backgroundColor: "var(--mood-accent)", color: "var(--mood-accent-fg)" }}
                >
                  <p className="font-light leading-relaxed text-sm tracking-wide">
                    {headerText}
                  </p>
                </div>

                {photo && (
                  <div className="relative h-52">
                    <Image
                      src={photo.src}
                      alt={photo.alt}
                      fill
                      sizes="(max-width: 768px) calc(100vw - 48px), 672px"
                      className="object-cover"
                    />
                  </div>
                )}

                <div
                  className="px-6 py-6"
                  style={{ backgroundColor: "var(--mood-bg-alt)" }}
                >
                  <p
                    className="text-sm font-light leading-loose mb-4"
                    style={{ color: "var(--mood-fg)" }}
                  >
                    {item.body}
                  </p>
                  <p
                    className="text-xs font-light text-right tracking-wider"
                    style={{ color: "var(--mood-fg-muted)" }}
                  >
                    — {item.customer_label}
                  </p>
                </div>
              </div>
            )
          })}
        </div>
      </div>
    </section>
  )
}
