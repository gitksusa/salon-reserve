type Props = {
  title: string
  subtitle?: string
  align?: "left" | "center"
}

export default function SectionHeading({ title, subtitle, align = "center" }: Props) {
  const alignClass = align === "center" ? "text-center items-center" : "text-left items-start"
  return (
    <div className={`mb-14 flex flex-col ${alignClass}`}>
      {subtitle && (
        <p
          className="text-xs tracking-[0.35em] uppercase mb-3 leading-none"
          style={{
            color: "var(--mood-accent)",
            fontFamily: "var(--font-display)",
            opacity: 0.75,
          }}
        >
          {subtitle}
        </p>
      )}
      <h2
        className="text-3xl md:text-4xl font-light tracking-widest"
        style={{ color: "var(--mood-heading)" }}
      >
        {title}
      </h2>
      <div
        className="mt-5 w-10 h-px"
        style={{ backgroundColor: "var(--mood-accent)" }}
        aria-hidden
      />
    </div>
  )
}
