export const demoSalonSlug = 'sample-nail'

export function DemoBanner() {
  if (process.env.DEMO_MODE !== 'true') return null
  return (
    <>
      <style dangerouslySetInnerHTML={{
        __html: [
          ':root { --demo-banner-h: 3rem; }',
          '@media (max-width: 359px) { :root { --demo-banner-h: 3.75rem; } }',
          '@media (min-width: 720px) { :root { --demo-banner-h: 1.75rem; } }',
          'html { scroll-padding-top: calc(var(--demo-banner-h) + 4rem); }',
        ].join(' '),
      }} />
      <div
        className="fixed top-0 left-0 right-0 z-[100] text-center text-xs font-light tracking-widest py-1.5 px-4"
        style={{ backgroundColor: '#2a1a0e', color: '#c4b5ab', minHeight: 'var(--demo-banner-h)' }}
      >
        デモサイトです。架空の店舗のため、実際の予約はできません。本物の個人情報は入力しないでください。
      </div>
    </>
  )
}
