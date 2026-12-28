import Image from "next/image"
import type { MenuContent, PublicSalonImageEntry } from "@/types/site-content"
import SectionHeading from "@/components/salon/shared/SectionHeading"

type Props = {
  content: MenuContent
  ctaText?: string
  lineUrl?: string
  sectionPhoto?: PublicSalonImageEntry
}

export default function MenuBlock({ content, sectionPhoto }: Props) {
  const categories = content.categories ?? []
  if (categories.length === 0) return null

  return (
    <section id="menu" className="py-24 px-6" style={{ backgroundColor: "var(--mood-bg)" }}>
      <div className="max-w-3xl mx-auto">
        <SectionHeading title={content.title || "メニュー・料金"} subtitle="Menu & Price" />
        {sectionPhoto && (
          <div className="relative h-48 md:h-56 rounded-xl overflow-hidden mb-12">
            <Image
              src={sectionPhoto.src}
              alt={sectionPhoto.alt}
              fill
              sizes="(max-width: 768px) calc(100vw - 48px), 720px"
              className="object-cover"
            />
          </div>
        )}
        <div className="space-y-12">
          {categories.map((category) => (
            <div key={category.id}>
              {category.category_name && (
                <h3
                  className="text-xs font-light tracking-widest uppercase mb-6 pb-2 border-b"
                  style={{
                    color: "var(--mood-fg-muted)",
                    borderColor: "var(--mood-border)",
                  }}
                >
                  {category.category_name}
                </h3>
              )}
              <div className="space-y-5">
                {category.items.map((item) => (
                  <div key={item.id} className="flex items-start justify-between gap-4">
                    <div className="flex-1">
                      <p
                        className="font-light tracking-wide"
                        style={{ color: "var(--mood-fg)" }}
                      >
                        {item.name}
                      </p>
                      {item.description && (
                        <p
                          className="mt-1 text-sm font-light"
                          style={{ color: "var(--mood-fg-muted)" }}
                        >
                          {item.description}
                        </p>
                      )}
                      {item.recommendedFor && item.recommendedFor.length > 0 && (
                        <div className="mt-1 flex flex-wrap gap-1">
                          {item.recommendedFor.map((tag) => (
                            <span
                              key={tag}
                              className="text-xs px-2 py-0.5 rounded-full"
                              style={{
                                backgroundColor: "var(--mood-bg-alt)",
                                color: "var(--mood-fg-muted)",
                              }}
                            >
                              {tag}
                            </span>
                          ))}
                        </div>
                      )}
                    </div>
                    <div className="flex-shrink-0 text-right">
                      <p
                        className="font-light tracking-wide"
                        style={{ color: "var(--mood-fg)" }}
                      >
                        {item.price}
                      </p>
                      {item.duration && (
                        <p
                          className="text-xs font-light mt-0.5"
                          style={{ color: "var(--mood-fg-muted)" }}
                        >
                          {item.duration}
                        </p>
                      )}
                    </div>
                  </div>
                ))}
              </div>
            </div>
          ))}
        </div>
      </div>
    </section>
  )
}
