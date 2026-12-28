import Image from "next/image"
import type { ConceptContent, PublicSalonImageEntry } from "@/types/site-content"
import SectionHeading from "@/components/salon/shared/SectionHeading"

type Props = {
  content?: ConceptContent
  backgroundImage?: PublicSalonImageEntry
}

export default function ConcernBlock({ content, backgroundImage }: Props) {
  const problems = content?.problems ?? []
  if (!content?.title && !content?.body && problems.length === 0) return null

  return (
    <section
      id="concerns"
      className="relative py-24 px-6 overflow-hidden"
      style={{ backgroundColor: "var(--mood-bg-alt)" }}
    >
      {backgroundImage && (
        <Image
          src={backgroundImage.src}
          alt=""
          fill
          className="object-cover opacity-[0.10]"
          aria-hidden
        />
      )}
      <div className="relative max-w-2xl mx-auto">
        <SectionHeading
          title={content?.title || "お悩みはありませんか？"}
          subtitle="Your Concerns"
        />

        {content?.body && (
          <p
            className="font-light leading-loose text-center mb-12"
            style={{ color: "var(--mood-fg)" }}
          >
            {content.body}
          </p>
        )}

        {problems.length > 0 && (
          <div
            className="rounded-2xl overflow-hidden"
            style={{ border: "1px solid var(--mood-accent)" }}
          >
            <div
              className="px-6 py-4 flex items-center gap-3"
              style={{ backgroundColor: "var(--mood-accent)", color: "var(--mood-accent-fg)" }}
            >
              <svg
                width="16"
                height="16"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                strokeWidth="1.5"
                strokeLinecap="round"
                strokeLinejoin="round"
                aria-hidden
              >
                <circle cx="12" cy="12" r="10" />
                <path d="M8 12l3 3 5-5" />
              </svg>
              <p className="text-sm font-light tracking-wide">
                こんなお悩みはありませんか？
              </p>
            </div>

            {problems.map((p, index) => (
              <div
                key={p.id}
                className="flex items-center gap-5 px-6 py-5"
                style={{
                  backgroundColor:
                    index % 2 === 0 ? "var(--mood-bg)" : "var(--mood-bg-alt)",
                  borderBottom:
                    index < problems.length - 1
                      ? "1px solid var(--mood-border)"
                      : undefined,
                }}
              >
                <span
                  className="flex-shrink-0 w-9 h-9 flex items-center justify-center"
                  style={{
                    backgroundColor: "var(--mood-accent)",
                    color: "var(--mood-accent-fg)",
                  }}
                >
                  <svg
                    width="14"
                    height="14"
                    viewBox="0 0 24 24"
                    fill="none"
                    stroke="currentColor"
                    strokeWidth="2.5"
                    strokeLinecap="round"
                    strokeLinejoin="round"
                    aria-hidden
                  >
                    <path d="M5 12l5 5L20 7" />
                  </svg>
                </span>
                <span
                  className="font-light leading-relaxed"
                  style={{ color: "var(--mood-fg)" }}
                >
                  {p.text}
                </span>
              </div>
            ))}
          </div>
        )}
      </div>
    </section>
  )
}
