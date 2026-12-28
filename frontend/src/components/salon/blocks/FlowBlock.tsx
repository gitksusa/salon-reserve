import Image from "next/image"
import type { FeaturesContent, PublicSalonImageEntry } from "@/types/site-content"
import SectionHeading from "@/components/salon/shared/SectionHeading"

type Props = {
  content?: FeaturesContent
  photos?: PublicSalonImageEntry[]
}

export default function FlowBlock({ content, photos }: Props) {
  const steps = content?.steps ?? []
  if (steps.length === 0) return null

  // ステップを2つずつの行に分割
  const rows: (typeof steps)[] = []
  for (let i = 0; i < steps.length; i += 2) {
    rows.push(steps.slice(i, i + 2))
  }

  return (
    <section id="flow" className="py-24 px-6" style={{ backgroundColor: "var(--mood-bg)" }}>
      <div className="max-w-2xl mx-auto">
        <SectionHeading title="施術の流れ" subtitle="Treatment Flow" />

        <div>
          {rows.map((row, rowIndex) => (
            <div key={rowIndex}>
              {/* ステップ行（2列グリッド） */}
              <div className="relative grid grid-cols-2 gap-4">
                {row.map((step, colIndex) => {
                  const stepIndex = rowIndex * 2 + colIndex
                  const photo = photos?.[stepIndex]
                  const isOnlyInRow = row.length === 1

                  return (
                    <div
                      key={step.id}
                      className={`rounded-2xl overflow-hidden flex flex-col${isOnlyInRow ? " col-span-2 max-w-xs mx-auto w-full" : ""}`}
                      style={{
                        border: "1px solid var(--mood-border)",
                        backgroundColor: "var(--mood-bg-alt)",
                      }}
                    >
                      <div className="px-4 pt-5 pb-4 flex-1">
                        <p className="mb-2" style={{ color: "var(--mood-accent)" }}>
                          <span className="text-xs tracking-widest uppercase font-light">
                            STEP
                          </span>
                          <span
                            className="text-3xl font-light ml-1"
                            style={{ fontFamily: "var(--font-heading)" }}
                          >
                            {stepIndex + 1}
                          </span>
                        </p>
                        <h3
                          className="text-sm font-light tracking-wide leading-snug mb-2"
                          style={{ color: "var(--mood-heading)" }}
                        >
                          {step.heading}
                        </h3>
                        {step.body && (
                          <p
                            className="text-xs font-light leading-relaxed"
                            style={{ color: "var(--mood-fg-muted)" }}
                          >
                            {step.body}
                          </p>
                        )}
                      </div>

                      {photo && (
                        <div className="relative h-44 flex-shrink-0">
                          <Image
                            src={photo.src}
                            alt={photo.alt}
                            fill
                            sizes="(max-width: 768px) 45vw, 320px"
                            className="object-cover object-top"
                          />
                        </div>
                      )}
                    </div>
                  )
                })}

                {/* 行内（1→2, 3→4, 5→6）の → 矢印 */}
                {row.length === 2 && (
                  <div
                    className="absolute top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2 z-10 pointer-events-none"
                    aria-hidden
                  >
                    <div
                      className="w-7 h-7 rounded-full flex items-center justify-center"
                      style={{
                        backgroundColor: "var(--mood-bg)",
                        border: "1px solid var(--mood-border)",
                      }}
                    >
                      <svg
                        width="13"
                        height="13"
                        viewBox="0 0 14 14"
                        fill="none"
                        stroke="currentColor"
                        strokeWidth="1.5"
                        strokeLinecap="round"
                        strokeLinejoin="round"
                        style={{ color: "var(--mood-accent)" }}
                      >
                        <path d="M 1 7 L 11 7" />
                        <path d="M 7 3 L 12 7 L 7 11" />
                      </svg>
                    </div>
                  </div>
                )}
              </div>

              {/* 行間（2→3, 4→5, 6→7）の↙バッジ — 右列側に配置して斜めの流れを表現 */}
              {rowIndex < rows.length - 1 && (
                <div className="relative h-10 my-1" aria-hidden>
                  <div
                    className="absolute top-1/2 -translate-y-1/2 -translate-x-1/2"
                    style={{ left: "50%" }}
                  >
                    <div
                      className="w-7 h-7 rounded-full flex items-center justify-center"
                      style={{
                        backgroundColor: "var(--mood-bg)",
                        border: "1px solid var(--mood-border)",
                      }}
                    >
                      <svg
                        width="13"
                        height="13"
                        viewBox="0 0 14 14"
                        fill="none"
                        stroke="currentColor"
                        strokeWidth="1.5"
                        strokeLinecap="round"
                        strokeLinejoin="round"
                        style={{ color: "var(--mood-accent)" }}
                      >
                        {/* ↙ 斜め矢印 */}
                        <path d="M 11 3 L 3 11" />
                        <path d="M 3 7 L 3 11 L 7 11" />
                      </svg>
                    </div>
                  </div>
                </div>
              )}
            </div>
          ))}
        </div>
      </div>
    </section>
  )
}
