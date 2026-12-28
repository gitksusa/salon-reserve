import Image from "next/image"
import type { GalleryContent, PublicBeforeAfterPair } from "@/types/site-content"
import SectionHeading from "@/components/salon/shared/SectionHeading"

type Props = {
  gallery?: GalleryContent
  pairs?: PublicBeforeAfterPair[]
}

export default function BeforeAfterBlock({ gallery, pairs }: Props) {
  const completePairs = (pairs ?? []).filter((p) => p.before !== null && p.after !== null)

  if (completePairs.length === 0) return null

  const categories: { name: string; pairs: PublicBeforeAfterPair[] }[] = []
  for (const pair of completePairs) {
    const catName = pair.category ?? "施術事例"
    const existing = categories.find((c) => c.name === catName)
    if (existing) {
      existing.pairs.push(pair)
    } else {
      categories.push({ name: catName, pairs: [pair] })
    }
  }

  return (
    <section id="before-after" className="py-24" style={{ backgroundColor: "var(--mood-bg-alt)" }}>
      <div className="px-6">
        <div className="max-w-3xl mx-auto">
          <SectionHeading title={gallery?.title || "Before / After"} subtitle="Case Studies" />
          {gallery?.note && (
            <p className="mb-10 text-xs font-light leading-relaxed text-center" style={{ color: "var(--mood-fg-muted)" }}>
              {gallery.note}
            </p>
          )}
        </div>
      </div>

      <div className="space-y-10 px-6">
        {categories.map((cat) => (
          <div
            key={cat.name}
            className="max-w-3xl mx-auto rounded-2xl overflow-hidden"
            style={{ border: "1px solid var(--mood-border)" }}
          >
            <div
              className="px-6 py-4 text-center"
              style={{ backgroundColor: "var(--mood-bg-dark)", color: "var(--mood-bg-dark-fg)" }}
            >
              <p className="font-light tracking-widest text-sm">{cat.name}</p>
            </div>

            <div
              className="overflow-x-auto snap-x snap-mandatory"
              style={{ backgroundColor: "var(--mood-bg)" }}
            >
              <div className="flex gap-3 p-4" style={{ width: "max-content" }}>
                {cat.pairs.map((pair) => (
                  <div
                    key={pair.id}
                    className="snap-start flex-shrink-0 w-52 rounded-xl overflow-hidden flex flex-col"
                    style={{ border: "1px solid var(--mood-border)", backgroundColor: "var(--mood-bg-alt)" }}
                  >
                    <div
                      className="px-3 py-1.5 text-xs tracking-widest uppercase font-light"
                      style={{ backgroundColor: "var(--mood-bg-alt)", color: "var(--mood-fg-muted)" }}
                    >
                      Before
                    </div>
                    <div className="relative aspect-square">
                      <Image
                        src={pair.before!.src}
                        alt={pair.before!.alt}
                        fill
                        sizes="208px"
                        className="object-cover"
                      />
                    </div>

                    <div
                      className="px-3 py-1.5 text-xs tracking-widest uppercase font-light"
                      style={{ backgroundColor: "var(--mood-accent)", color: "var(--mood-accent-fg)" }}
                    >
                      After
                    </div>
                    <div className="relative aspect-square">
                      <Image
                        src={pair.after!.src}
                        alt={pair.after!.alt}
                        fill
                        sizes="208px"
                        className="object-cover"
                      />
                    </div>

                    <div className="px-3 py-3 flex-1 space-y-1">
                      {pair.caption && (
                        <p className="text-xs font-light leading-relaxed" style={{ color: "var(--mood-fg)" }}>
                          {pair.caption}
                        </p>
                      )}
                      {(pair.duration_months !== null || pair.sessions !== null) && (
                        <p className="text-xs font-light" style={{ color: "var(--mood-fg-muted)" }}>
                          {[
                            pair.duration_months !== null && `${pair.duration_months}ヶ月`,
                            pair.sessions !== null && `${pair.sessions}回施術`,
                          ].filter(Boolean).join(" / ")}
                        </p>
                      )}
                    </div>
                  </div>
                ))}

                <div className="flex-shrink-0 w-2" aria-hidden />
              </div>
            </div>

            {cat.pairs.length > 1 && (
              <div
                className="px-5 py-2 flex justify-end text-xs font-light tracking-wider"
                style={{ backgroundColor: "var(--mood-bg)", borderTop: "1px solid var(--mood-border)", color: "var(--mood-fg-muted)" }}
              >
                Scroll →
              </div>
            )}
          </div>
        ))}
      </div>
    </section>
  )
}
