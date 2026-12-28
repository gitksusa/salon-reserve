import Image from "next/image"
import type { FeaturesContent, PublicSalonImageEntry } from "@/types/site-content"
import SectionHeading from "@/components/salon/shared/SectionHeading"

type Props = {
  content?: FeaturesContent
  sectionPhoto?: PublicSalonImageEntry
}

export default function FeaturesBlock({ content, sectionPhoto }: Props) {
  const items = content?.items ?? []
  if (items.length === 0) return null

  return (
    <section id="features" className="py-24 px-6" style={{ backgroundColor: "var(--mood-bg-alt)" }}>
      <div className="max-w-3xl mx-auto">
        <SectionHeading title={content?.title || "選ばれる理由"} subtitle="Why Choose Us" />
        {sectionPhoto && (
          <div className="relative h-52 md:h-64 rounded-xl overflow-hidden mb-14">
            <Image
              src={sectionPhoto.src}
              alt={sectionPhoto.alt}
              fill
              sizes="(max-width: 768px) calc(100vw - 48px), 720px"
              className="object-cover"
            />
          </div>
        )}
        <div className="grid md:grid-cols-2 gap-6">
          {items.map((item, index) => (
            <div
              key={item.id}
              className="p-7 rounded-xl"
              style={{ backgroundColor: "var(--mood-bg)", border: "1px solid var(--mood-border)" }}
            >
              {/* 番号バッジ（正方形） */}
              <div
                className="w-9 h-9 border flex items-center justify-center text-xs font-light mb-5"
                style={{ borderColor: "var(--mood-accent)", color: "var(--mood-accent)" }}
              >
                {String(index + 1).padStart(2, "0")}
              </div>
              <h3
                className="font-light tracking-wide mb-3 text-lg"
                style={{ color: "var(--mood-heading)" }}
              >
                {item.heading}
              </h3>
              {item.body && (
                <p className="text-sm font-light leading-relaxed" style={{ color: "var(--mood-fg-muted)" }}>
                  {item.body}
                </p>
              )}
            </div>
          ))}
        </div>
      </div>
    </section>
  )
}
