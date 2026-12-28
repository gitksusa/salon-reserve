import type { SiteInfo } from "@/types/site-content"

type NavItem = { label: string; href: string }

type Props = {
  siteInfo: SiteInfo
  navItems?: NavItem[]
  lineUrl?: string
  ctaText?: string
  webUrl?: string
  webText?: string
}

export default function SalonFooter({ siteInfo, navItems = [], lineUrl, ctaText, webUrl, webText = 'WEB予約する' }: Props) {
  const showLineLink = !!ctaText
  const showWebLink = !!webUrl

  return (
    <footer
      className="py-16 px-6"
      style={{
        backgroundColor: "var(--mood-footer-bg)",
        color: "var(--mood-footer-fg)",
      }}
    >
      <div className="max-w-4xl mx-auto">
        <p
          className="text-xl font-light tracking-widest mb-10"
          style={{ color: "var(--mood-footer-fg)" }}
        >
          {siteInfo.displayName}
        </p>

        {navItems.length > 0 && (
          <nav className="grid grid-cols-2 md:grid-cols-3 gap-x-6 gap-y-3 mb-10">
            {navItems.map((item) => (
              <a
                key={item.href}
                href={item.href}
                className="text-sm font-light tracking-wide transition hover:brightness-125"
                style={{ color: "var(--mood-footer-fg-muted)" }}
              >
                {item.label}
              </a>
            ))}
          </nav>
        )}

        <div
          className="pt-8 flex flex-col md:flex-row items-center justify-between gap-4 text-xs"
          style={{
            borderTopColor: "var(--mood-footer-border)",
            borderTopWidth: "1px",
            borderTopStyle: "solid",
            color: "var(--mood-footer-fg-muted)",
          }}
        >
          <div className="flex gap-6">
            {showLineLink && (
              lineUrl
                ? (
                  <a href={lineUrl} target="_blank" rel="noopener noreferrer" className="hover:brightness-125 transition">
                    {ctaText}
                  </a>
                )
                : (
                  <button type="button" className="hover:brightness-125 transition">
                    {ctaText}
                  </button>
                )
            )}
            {showWebLink && (
              <a href={webUrl} className="hover:brightness-125 transition">
                {webText}
              </a>
            )}
            {siteInfo.instagram && (
              <a
                href={siteInfo.instagram}
                target="_blank"
                rel="noopener noreferrer"
                className="hover:brightness-125 transition"
              >
                Instagram
              </a>
            )}
          </div>
          <p>© {new Date().getFullYear()} {siteInfo.displayName}</p>
        </div>
      </div>
    </footer>
  )
}
