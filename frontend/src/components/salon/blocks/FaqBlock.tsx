import type { FaqContent } from "@/types/site-content"
import SectionHeading from "@/components/salon/shared/SectionHeading"

type Props = {
  content?: FaqContent
}

export default function FaqBlock({ content }: Props) {
  const items = content?.items ?? []
  if (items.length === 0) return null

  return (
    <section id="faq" className="py-24 px-6" style={{ backgroundColor: "var(--mood-bg-alt)" }}>
      <div className="max-w-2xl mx-auto">
        <SectionHeading title={content?.title || "よくある質問"} subtitle="Frequently Asked" />
        <div className="space-y-8">
          {items.map((item) => (
            <div
              key={item.id}
              className="rounded-xl overflow-hidden"
              style={{ border: "1px solid var(--mood-border)" }}
            >
              {/* 質問 */}
              <div
                className="flex items-start gap-4 px-6 py-5"
                style={{ backgroundColor: "var(--mood-bg)" }}
              >
                <span
                  className="flex-shrink-0 w-8 h-8 rounded-full border flex items-center justify-center text-sm font-light"
                  style={{ borderColor: "var(--mood-accent)", color: "var(--mood-accent)" }}
                >
                  Q
                </span>
                <p
                  className="font-light tracking-wide leading-relaxed pt-1"
                  style={{ color: "var(--mood-heading)" }}
                >
                  {item.question}
                </p>
              </div>
              {/* 回答 */}
              <div
                className="flex items-start gap-4 px-6 py-5"
                style={{ backgroundColor: "var(--mood-bg-alt)" }}
              >
                <span
                  className="flex-shrink-0 w-8 h-8 rounded-full flex items-center justify-center text-sm font-light"
                  style={{ backgroundColor: "var(--mood-accent)", color: "var(--mood-accent-fg)" }}
                >
                  A
                </span>
                <p
                  className="text-sm font-light leading-relaxed pt-1"
                  style={{ color: "var(--mood-fg)" }}
                >
                  {item.answer}
                </p>
              </div>
            </div>
          ))}
        </div>
      </div>
    </section>
  )
}
