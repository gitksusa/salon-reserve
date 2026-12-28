import Image from "next/image"
import type { HeroContent, PublicSalonImageEntry } from "@/types/site-content"

type Props = {
  content?: HeroContent
  backgroundImage?: PublicSalonImageEntry
}

export default function HeroBlock({ content, backgroundImage }: Props) {
  const hasImage = !!backgroundImage

  return (
    <section
      id="hero"
      className="relative min-h-svh flex items-center justify-center"
      style={{ paddingTop: 'calc(4rem + var(--demo-banner-h, 0px))' }}
    >
      {hasImage ? (
        <>
          <Image
            src={backgroundImage.src}
            alt={backgroundImage.alt}
            fill
            className="object-cover"
            priority
          />
          {/* オーバーレイと画像上の文字色は実画像追加時に視認性を確認すること */}
          <div className="absolute inset-0 bg-black/35" />
        </>
      ) : (
        <div
          className="absolute inset-0"
          style={{ background: "linear-gradient(to bottom, var(--mood-bg-alt), var(--mood-bg))" }}
        />
      )}

      <div className="relative z-10 text-center px-6 max-w-3xl">
        {content?.headline && (
          <h1
            className="text-4xl md:text-6xl font-light tracking-widest mb-6"
            style={{ color: hasImage ? "#ffffff" : "var(--mood-heading)" }}
          >
            {content.headline}
          </h1>
        )}
        {content?.subcopy && (
          <p
            className="text-base md:text-xl font-light tracking-wide"
            style={{ color: hasImage ? "rgba(255,255,255,0.9)" : "var(--mood-fg)", whiteSpace: "pre-line" }}
          >
            {content.subcopy}
          </p>
        )}
      </div>
    </section>
  )
}
