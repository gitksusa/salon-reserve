type NavItem = { label: string; href: string }

type Props = {
  displayName: string
  tagline?: string
  navItems: NavItem[]
}

export default function SalonHeader({ displayName, tagline, navItems }: Props) {
  return (
    <header
      className="fixed left-0 right-0 z-50 border-b border-[var(--mood-border)]"
      style={{ top: "var(--demo-banner-h, 0px)", backgroundColor: "var(--mood-bg-glass)", backdropFilter: "blur(8px)" }}
    >
      <div className="max-w-5xl mx-auto px-4 md:px-6 h-14 md:h-16 flex items-center gap-3 md:gap-6">
        {/* ロゴ＋タグライン */}
        <a href="#" className="flex-shrink-0 flex flex-col leading-none hover:brightness-90 transition">
          <span
            className="text-base md:text-lg font-light tracking-widest"
            style={{ color: "var(--mood-heading)" }}
          >
            {displayName}
          </span>
          {tagline && (
            <span
              className="whitespace-nowrap text-[8px] md:text-[10px] font-light tracking-[0.15em] mt-0.5"
              style={{ color: "var(--mood-fg-muted)" }}
            >
              〜{tagline}〜
            </span>
          )}
        </a>

        {/*
          スマホ: left→right の横スクロール（justify-end を外すことで overflow が右方向に流れる）
          デスクトップ: md:justify-end で右寄せ
        */}
        <nav className="flex items-center gap-3 md:gap-8 overflow-x-auto scrollbar-none flex-1 min-w-0 md:justify-end">
          {navItems.map((item) => (
            <a
              key={item.href}
              href={item.href}
              className="flex-shrink-0 text-[11px] md:text-sm font-light tracking-wide transition-colors"
              style={{ color: "var(--mood-fg-muted)" }}
            >
              {item.label}
            </a>
          ))}
        </nav>
      </div>
    </header>
  )
}
