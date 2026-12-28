import "@/styles/salon-lp.css"
import Image from "next/image"
import { Shippori_Mincho, Dancing_Script, Prata } from "next/font/google"
import type { SiteInfo, SiteContent, PublicSalonImages } from "@/types/site-content"
import SalonHeader from "@/components/salon/shared/SalonHeader"
import StickyBookingBar from "@/components/salon/shared/StickyBookingBar"
import HamburgerMenu from "@/components/salon/shared/HamburgerMenu"
import SalonFooter from "@/components/salon/shared/SalonFooter"
import HeroBlock from "@/components/salon/blocks/HeroBlock"
import ConcernBlock from "@/components/salon/blocks/ConcernBlock"
import ProfileBlock from "@/components/salon/blocks/ProfileBlock"
import BeforeAfterBlock from "@/components/salon/blocks/BeforeAfterBlock"
import FeaturesBlock from "@/components/salon/blocks/FeaturesBlock"
import FlowBlock from "@/components/salon/blocks/FlowBlock"
import MenuBlock from "@/components/salon/blocks/MenuBlock"
import VoiceBlock from "@/components/salon/blocks/VoiceBlock"
import FaqBlock from "@/components/salon/blocks/FaqBlock"
import ReservationBlock from "@/components/salon/blocks/ReservationBlock"
import AccessBlock from "@/components/salon/blocks/AccessBlock"

const mincho = Shippori_Mincho({
  subsets: ["latin"],
  weight: ["400", "500"],
  variable: "--font-mincho",
  display: "swap",
})

const dancing = Dancing_Script({
  subsets: ["latin"],
  weight: ["400"],
  variable: "--font-dancing",
  display: "swap",
})

const prata = Prata({
  subsets: ["latin"],
  weight: ["400"],
  variable: "--font-prata",
  display: "swap",
})

type Props = {
  siteInfo: SiteInfo
  sections: SiteContent["sections"]
  images: PublicSalonImages
  mood?: string
}

export default function TrustTemplatePage({ siteInfo, sections, images, mood }: Props) {
  const ctaText = sections.reservation?.cta_text ?? ""
  const lineUrl = sections.reservation?.line_url ?? ""
  const webUrl = sections.reservation?.web_url ?? ""
  const webText = sections.reservation?.web_text ?? "WEB予約する"

  const headerTagline = siteInfo.seo.title
    .split(" | ")[0]
    .replace(siteInfo.displayName, "")
    .trim() || undefined

  const hasMenu = !!(sections.menu?.categories?.length)
  const hasVoice = !!(sections.voice?.items?.length)
  const hasFlow = !!(sections.features?.steps?.length)
  const hasFaq = !!(sections.faq?.items?.length)
  const hasBeforeAfter = !!(images.before_after?.some(p => p.before && p.after))
  const hasConcept = !!(sections.concept?.title || sections.concept?.problems?.length)
  const hasFeatures = !!(sections.features?.title || sections.features?.items?.length)
  const hasStaff = !!(sections.staff?.members?.length)

  const navItems = [
    ...(hasMenu ? [{ label: "メニュー", href: "#menu" }] : []),
    ...(hasVoice ? [{ label: "お客様の声", href: "#voice" }] : []),
    ...(hasFaq ? [{ label: "よくある質問", href: "#faq" }] : []),
    { label: "ご予約", href: "#reservation" },
    { label: "店舗情報", href: "#access" },
  ]

  const footerNavItems = [
    { label: "ホーム", href: "#" },
    ...(hasConcept ? [{ label: "お悩み", href: "#concerns" }] : []),
    ...(hasStaff ? [{ label: "スタッフ紹介", href: "#profile" }] : []),
    ...(hasBeforeAfter ? [{ label: "ビフォーアフター", href: "#before-after" }] : []),
    ...(hasFeatures ? [{ label: "選ばれる理由", href: "#features" }] : []),
    ...(hasFlow ? [{ label: "施術の流れ", href: "#flow" }] : []),
    ...(hasMenu ? [{ label: "メニュー・料金", href: "#menu" }] : []),
    ...(hasVoice ? [{ label: "お客様の声", href: "#voice" }] : []),
    ...(hasFaq ? [{ label: "よくある質問", href: "#faq" }] : []),
    { label: "ご予約", href: "#reservation" },
    { label: "店舗情報", href: "#access" },
  ]

  const heroImage = images.images?.find(
    (img) => img.section_id === "hero" && img.image_role === "hero_background"
  )
  const staffPhoto = images.images?.find(
    (img) => img.section_id === "staff" && img.image_role === "staff_photo"
  )
  const featuresPhoto = images.images?.find(
    (img) => img.section_id === "features" && img.image_role === "section_photo"
  )
  const menuPhoto = images.images?.find(
    (img) => img.section_id === "menu" && img.image_role === "section_photo"
  )
  const flowPhotos = images.images
    ?.filter((img) => img.section_id === "flow" && img.image_role === "flow_step")
    .sort((a, b) => (a.display_order ?? 0) - (b.display_order ?? 0))
  const voiceBg = images.images?.find(
    (img) => img.section_id === "voice" && img.image_role === "section_background"
  )
  const voicePhotos = images.images
    ?.filter((img) => img.section_id === "voice" && img.image_role === "voice_item")
    .sort((a, b) => (a.display_order ?? 0) - (b.display_order ?? 0))

  const moodClass = mood && mood !== 'cream' ? `mood-${mood}` : ''

  return (
    <div
      className={`salon-lp ${moodClass} ${mincho.variable} ${dancing.variable} ${prata.variable} pb-[calc(6rem+env(safe-area-inset-bottom,0px))] md:pb-0`}
    >
      {voiceBg && (
        <div
          className="salon-lp-texture absolute inset-0 overflow-hidden pointer-events-none select-none"
          style={{ opacity: "var(--mood-texture-opacity, 0.07)" }}
          aria-hidden
        >
          <Image
            src={voiceBg.src}
            alt=""
            fill
            sizes="100vw"
            className="object-cover"
          />
        </div>
      )}

      <SalonHeader
        displayName={siteInfo.displayName}
        tagline={headerTagline}
        navItems={navItems}
      />

      <StickyBookingBar
        text={ctaText || undefined}
        lineUrl={lineUrl || undefined}
        webUrl={webUrl || undefined}
        webText={webText}
      />

      <HamburgerMenu
        navItems={navItems}
        ctaText={ctaText || undefined}
        lineUrl={lineUrl || undefined}
        webUrl={webUrl || undefined}
        webText={webText}
      />

      <main>
        <HeroBlock
          content={sections.hero}
          backgroundImage={heroImage}
        />

        <ConcernBlock content={sections.concept} />

        <ProfileBlock content={sections.staff} photo={staffPhoto} />

        <BeforeAfterBlock
          gallery={sections.gallery}
          pairs={images.before_after}
        />

        <FeaturesBlock content={sections.features} sectionPhoto={featuresPhoto} />

        {hasFlow && <FlowBlock content={sections.features} photos={flowPhotos} />}

        {hasMenu && (
          <MenuBlock
            content={sections.menu!}
            sectionPhoto={menuPhoto}
          />
        )}

        <VoiceBlock
          content={sections.voice}
          backgroundImage={voiceBg}
          itemPhotos={voicePhotos}
        />

        <FaqBlock content={sections.faq} />

        <ReservationBlock
          content={sections.reservation}
          phone={siteInfo.phone}
        />

        <AccessBlock
          content={sections.access}
          displayName={siteInfo.displayName}
          siteInfo={siteInfo}
          lineUrl={lineUrl || undefined}
          ctaText={ctaText || undefined}
          webUrl={webUrl || undefined}
          webText={webText}
        />
      </main>

      <SalonFooter
        siteInfo={siteInfo}
        navItems={footerNavItems}
        lineUrl={lineUrl || undefined}
        ctaText={ctaText || undefined}
        webUrl={webUrl || undefined}
        webText={webText}
      />
    </div>
  )
}
