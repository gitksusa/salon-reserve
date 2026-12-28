export type SeoMeta = {
  title: string
  description?: string
}

export type SiteInfo = {
  displayName: string
  slug: string
  seo: SeoMeta
  phone?: string
  address?: string
  businessHours?: string
  closedDays?: string
  nearestStation?: string
  instagram?: string
}

// --- Section content types ---

export type HeroContent = {
  headline?: string
  subcopy?: string
  cta_text?: string
}

export type ProblemItem = {
  id: string
  text: string
}

export type ConceptContent = {
  title?: string
  body?: string
  problems?: ProblemItem[]
}

export type FeatureItem = {
  id: string
  heading: string
  body?: string
}

export type FlowStep = {
  id: string
  step: string
  heading: string
  body?: string
}

export type FeaturesContent = {
  title?: string
  items?: FeatureItem[]
  steps?: FlowStep[]
}

export type GalleryContent = {
  title?: string
  note?: string
}

export type MenuItemEntry = {
  id: string
  name: string
  price: string
  duration?: string
  description?: string
  recommendedFor?: string[]
}

export type MenuCategory = {
  id: string
  category_name: string
  items: MenuItemEntry[]
}

export type MenuContent = {
  title?: string
  categories?: MenuCategory[]
}

export type StaffMember = {
  id: string
  name: string
  role?: string
  bio?: string
}

export type StaffContent = {
  title?: string
  members?: StaffMember[]
}

export type VoiceItem = {
  id: string
  customer_label: string
  title?: string
  body: string
}

export type VoiceContent = {
  title?: string
  note?: string
  items?: VoiceItem[]
}

export type AccessContent = {
  map_note?: string
  map_url?: string
  maps_link?: string
}

export type ReservationContent = {
  title?: string
  body?: string
  cta_text?: string
  line_url?: string
  web_url?: string
  web_text?: string
  phone_note?: string
}

export type CampaignContent = {
  title?: string
  body?: string
  period?: string
  cta_text?: string
}

export type FaqItem = {
  id: string
  question: string
  answer: string
}

export type FaqContent = {
  title?: string
  items?: FaqItem[]
}

export type RecruitCtaContent = {
  title?: string
  body?: string
  cta_text?: string
}

// --- Root type for site content ---

export type SiteContent = {
  siteInfo: SiteInfo
  sections: {
    hero?: HeroContent
    concept?: ConceptContent
    features?: FeaturesContent
    gallery?: GalleryContent
    menu?: MenuContent
    staff?: StaffContent
    voice?: VoiceContent
    access?: AccessContent
    reservation?: ReservationContent
    campaign?: CampaignContent
    faq?: FaqContent
    recruit_cta?: RecruitCtaContent
  }
}

// --- Types for images ---

export type ImageRef = {
  src: string
  alt: string
}

export type SalonImageEntry = {
  id: string
  section_id: string
  image_role: string
  src: string
  alt: string
  caption?: string
  classification: "background_atmosphere" | "actual_content" | "treatment_result"
  source_note?: string
  display_order?: number
}

export type BeforeAfterImageRef = {
  src: string
  alt: string
  source_note?: string
}

export type BeforeAfterPair = {
  id: string
  type: "before_after_pair"
  category?: string
  before: BeforeAfterImageRef | null
  after: BeforeAfterImageRef | null
  duration_months: number | null
  sessions: number | null
  caption: string
}

export type SalonImages = {
  og_image?: ImageRef
  images?: SalonImageEntry[]
  before_after?: BeforeAfterPair[]
}

// --- Content template (content files, without API-provided fields) ---

export type ContentTemplate = {
  siteInfo: {
    slug: string
    seo: SeoMeta
    address?: string
    nearestStation?: string
    instagram?: string
  }
  sections: {
    hero?: HeroContent
    concept?: ConceptContent
    features?: FeaturesContent
    gallery?: GalleryContent
    staff?: { title?: string }
    menu?: { title?: string }
    voice?: VoiceContent
    access?: AccessContent
    reservation?: {
      title?: string
      body?: string
      cta_text?: string
      phone_note?: string
      web_text?: string
    }
    faq?: FaqContent
  }
  images: SalonImages
}

// --- Public image types (source_note removed) ---

export type PublicSalonImageEntry = Omit<SalonImageEntry, "source_note">

export type PublicBeforeAfterImageRef = Omit<BeforeAfterImageRef, "source_note">

export type PublicBeforeAfterPair = Omit<BeforeAfterPair, "before" | "after"> & {
  before: PublicBeforeAfterImageRef | null
  after: PublicBeforeAfterImageRef | null
}

export type PublicSalonImages = {
  og_image?: ImageRef
  images?: PublicSalonImageEntry[]
  before_after?: PublicBeforeAfterPair[]
}
