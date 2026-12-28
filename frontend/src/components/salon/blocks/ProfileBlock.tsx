import Image from "next/image"
import type { StaffContent, PublicSalonImageEntry } from "@/types/site-content"
import SectionHeading from "@/components/salon/shared/SectionHeading"

type Props = {
  content?: StaffContent
  photo?: PublicSalonImageEntry
}

function PersonIcon() {
  return (
    <div
      className="w-16 h-16 rounded-full border flex items-center justify-center mx-auto mb-3"
      style={{ borderColor: "var(--mood-accent)" }}
    >
      <svg
        width="28"
        height="28"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="1"
        strokeLinecap="round"
        strokeLinejoin="round"
        style={{ color: "var(--mood-accent)" }}
        aria-hidden
      >
        <circle cx="12" cy="8" r="4" />
        <path d="M4 20c0-4 3.6-7 8-7s8 3 8 7" />
      </svg>
    </div>
  )
}

export default function ProfileBlock({ content, photo }: Props) {
  const members = content?.members ?? []
  if (members.length === 0) return null

  if (members.length === 1) {
    const member = members[0]
    const bioLines = member.bio
      ? member.bio.split(/(?<=。)/).filter((s) => s.trim().length > 0)
      : []

    return (
      <section id="profile" className="py-24 px-6" style={{ backgroundColor: "var(--mood-bg)" }}>
        <div className="max-w-2xl mx-auto">
          {content?.title && (
            <SectionHeading title={content.title} subtitle="Our Staff" />
          )}

          {photo ? (
            <div className="relative w-full rounded-2xl overflow-hidden mb-10" style={{ height: "420px" }}>
              <Image
                src={photo.src}
                alt={photo.alt}
                fill
                sizes="(max-width: 768px) calc(100vw - 48px), 672px"
                className="object-cover object-top"
                priority={false}
              />
              <div
                className="absolute inset-x-0 bottom-0 h-24"
                style={{ background: "linear-gradient(to top, var(--mood-bg), transparent)" }}
                aria-hidden
              />
            </div>
          ) : (
            <div
              className="w-full rounded-2xl border-2 border-dashed flex flex-col items-center justify-center mb-10"
              style={{ height: "240px", borderColor: "var(--mood-border)" }}
            >
              <PersonIcon />
            </div>
          )}

          {bioLines.length > 0 && (
            <div className="space-y-3 mb-10">
              {bioLines.map((line, i) => (
                <p
                  key={i}
                  className="font-light leading-loose"
                  style={{ color: "var(--mood-fg)" }}
                >
                  {line}
                </p>
              ))}
            </div>
          )}

          <div className="text-right">
            {member.role && (
              <p
                className="text-xs tracking-widest mb-1"
                style={{ color: "var(--mood-accent)" }}
              >
                {member.role}
              </p>
            )}
            <p
              className="text-xl font-light tracking-widest"
              style={{ color: "var(--mood-heading)" }}
            >
              {member.name}
            </p>
          </div>
        </div>
      </section>
    )
  }

  return (
    <section id="profile" className="py-24 px-6" style={{ backgroundColor: "var(--mood-bg)" }}>
      <div className="max-w-3xl mx-auto">
        {content?.title && (
          <SectionHeading title={content.title} subtitle="Our Staff" />
        )}

        <div className="grid grid-cols-1 md:grid-cols-2 gap-6">
          {members.map((member) => {
            const bioLines = member.bio
              ? member.bio.split(/(?<=。)/).filter((s) => s.trim().length > 0)
              : []

            return (
              <div
                key={member.id}
                className="rounded-2xl p-6 text-center"
                style={{ border: "1px solid var(--mood-border)", backgroundColor: "var(--mood-bg-alt)" }}
              >
                <PersonIcon />
                {member.role && (
                  <p
                    className="text-xs tracking-widest mb-1"
                    style={{ color: "var(--mood-accent)" }}
                  >
                    {member.role}
                  </p>
                )}
                <p
                  className="text-lg font-light tracking-widest mb-3"
                  style={{ color: "var(--mood-heading)" }}
                >
                  {member.name}
                </p>
                {bioLines.length > 0 && (
                  <div className="text-left space-y-2">
                    {bioLines.map((line, i) => (
                      <p
                        key={i}
                        className="text-sm font-light leading-relaxed"
                        style={{ color: "var(--mood-fg)" }}
                      >
                        {line}
                      </p>
                    ))}
                  </div>
                )}
              </div>
            )
          })}
        </div>
      </div>
    </section>
  )
}
