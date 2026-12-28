"use client"

import { useState } from "react"
import BookingCta from "@/components/salon/shared/BookingCta"

type NavItem = { label: string; href: string }

type Props = {
  navItems: NavItem[]
  ctaText?: string
  lineUrl?: string
  webUrl?: string
  webText?: string
}

export default function HamburgerMenu({ navItems, ctaText, lineUrl, webUrl, webText }: Props) {
  const [open, setOpen] = useState(false)

  const handleNavClick = () => setOpen(false)

  const hasAnyCta = !!ctaText || !!webUrl

  return (
    <>
      {/* FAB — bottom right */}
      <button
        onClick={() => setOpen((v) => !v)}
        aria-label={open ? "メニューを閉じる" : "メニューを開く"}
        aria-expanded={open}
        className="fixed z-50 right-4 bottom-[calc(6rem+env(safe-area-inset-bottom,0px))] md:bottom-8 w-14 h-14 rounded-full shadow-xl flex items-center justify-center transition-transform active:scale-95"
        style={{ backgroundColor: "var(--mood-accent)", color: "var(--mood-accent-fg)" }}
      >
        {open ? (
          <svg width="20" height="20" viewBox="0 0 20 20" fill="none" aria-hidden>
            <line x1="4" y1="4" x2="16" y2="16" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" />
            <line x1="16" y1="4" x2="4" y2="16" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" />
          </svg>
        ) : (
          <svg width="20" height="20" viewBox="0 0 20 20" fill="none" aria-hidden>
            <line x1="3" y1="6" x2="17" y2="6" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" />
            <line x1="3" y1="10" x2="17" y2="10" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" />
            <line x1="3" y1="14" x2="17" y2="14" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" />
          </svg>
        )}
      </button>

      {/* Backdrop */}
      {open && (
        <div
          className="fixed inset-0 z-40 bg-black/30"
          onClick={() => setOpen(false)}
          aria-hidden
        />
      )}

      {/* Drawer */}
      <nav
        role="dialog"
        aria-modal="true"
        aria-label="ナビゲーション"
        className={`fixed right-0 bottom-0 z-50 w-[21rem] max-w-[92vw] flex flex-col shadow-2xl transition-transform duration-300 ease-out ${
          open ? "translate-x-0" : "translate-x-full"
        }`}
        style={{ top: "var(--demo-banner-h, 0px)", backgroundColor: "var(--mood-bg-solid)" }}
      >
        {/* Header */}
        <div
          className="h-16 flex items-center justify-between px-6 border-b"
          style={{ borderColor: "var(--mood-border)" }}
        >
          <span className="text-sm font-light tracking-widest" style={{ color: "var(--mood-fg-muted)" }}>
            MENU
          </span>
          <button
            onClick={() => setOpen(false)}
            aria-label="閉じる"
            className="w-8 h-8 flex items-center justify-center rounded-full transition hover:brightness-90"
            style={{ color: "var(--mood-fg-muted)" }}
          >
            <svg width="16" height="16" viewBox="0 0 16 16" fill="none" aria-hidden>
              <line x1="2" y1="2" x2="14" y2="14" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" />
              <line x1="14" y1="2" x2="2" y2="14" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" />
            </svg>
          </button>
        </div>

        {/* Links */}
        <ul className="flex-1 overflow-y-auto py-6 px-6 space-y-1">
          {navItems.map((item) => (
            <li key={item.href}>
              <a
                href={item.href}
                onClick={handleNavClick}
                className="flex items-center gap-3 py-3 text-sm font-light tracking-wider transition-colors hover:opacity-70"
                style={{ color: "var(--mood-fg)" }}
              >
                <span
                  className="w-4 h-px flex-shrink-0"
                  style={{ backgroundColor: "var(--mood-accent)" }}
                  aria-hidden
                />
                {item.label}
              </a>
            </li>
          ))}
        </ul>

        {/* CTA at bottom */}
        {hasAnyCta && (
          <div
            className="px-3 pb-[calc(1.5rem+env(safe-area-inset-bottom,0px))] pt-4 border-t"
            style={{ borderColor: "var(--mood-border)" }}
            onClick={handleNavClick}
          >
            <BookingCta
              text={ctaText}
              lineUrl={lineUrl}
              webUrl={webUrl}
              webText={webText}
              layout="row"
            />
          </div>
        )}
      </nav>
    </>
  )
}
