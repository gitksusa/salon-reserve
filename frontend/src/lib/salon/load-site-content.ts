import 'server-only'
import type {
  SiteContent,
  ContentTemplate,
  SalonImages,
  SalonImageEntry,
  PublicSalonImages,
  PublicSalonImageEntry,
  PublicBeforeAfterPair,
} from '@/types/site-content'
import type { PublicTenantResponse } from '@/lib/server/fetch-public-salon'

import { siteTemplate as sampleNailTemplate } from '@/content/sample-nail'
import { siteTemplate as defaultTemplate } from '@/content/default'

const VALID_CLASSIFICATIONS = [
  'background_atmosphere',
  'actual_content',
  'treatment_result',
] as const satisfies readonly SalonImageEntry['classification'][]

function narrowClassification(value: string): SalonImageEntry['classification'] {
  const found = VALID_CLASSIFICATIONS.find((c) => c === value)
  if (!found) throw new Error(`Invalid classification: "${value}"`)
  return found
}

function narrowImages(images: SalonImages): SalonImages {
  return {
    ...images,
    images: images.images?.map((img) => ({
      ...img,
      classification: narrowClassification(img.classification),
    })),
  }
}

function toPublicSalonImages(images: SalonImages): PublicSalonImages {
  const publicImages: PublicSalonImageEntry[] | undefined = images.images?.map((entry) => ({
    id: entry.id,
    section_id: entry.section_id,
    image_role: entry.image_role,
    src: entry.src,
    alt: entry.alt,
    classification: entry.classification,
    ...(entry.caption !== undefined ? { caption: entry.caption } : {}),
    ...(entry.display_order !== undefined ? { display_order: entry.display_order } : {}),
  }))

  const publicBeforeAfter: PublicBeforeAfterPair[] | undefined = images.before_after?.map(
    (pair) => ({
      id: pair.id,
      type: pair.type,
      ...(pair.category !== undefined ? { category: pair.category } : {}),
      before: pair.before ? { src: pair.before.src, alt: pair.before.alt } : null,
      after: pair.after ? { src: pair.after.src, alt: pair.after.alt } : null,
      duration_months: pair.duration_months,
      sessions: pair.sessions,
      caption: pair.caption,
    })
  )

  return {
    ...(images.og_image !== undefined
      ? { og_image: { src: images.og_image.src, alt: images.og_image.alt } }
      : {}),
    ...(publicImages !== undefined ? { images: publicImages } : {}),
    ...(publicBeforeAfter !== undefined ? { before_after: publicBeforeAfter } : {}),
  }
}

const WEEKDAY_NAMES = ['日曜', '月曜', '火曜', '水曜', '木曜', '金曜', '土曜']

function formatClosedDays(days: number[]): string {
  if (days.length === 0) return 'なし'
  return days.map((d) => WEEKDAY_NAMES[d] ?? `${d}曜`).join('・')
}

function formatPrice(yen: number): string {
  return `¥${yen.toLocaleString('ja-JP')}（税込）`
}

function formatDuration(minutes: number): string {
  return `${minutes}分`
}

export function loadContentTemplate(slug: string): ContentTemplate {
  if (slug === 'sample-nail') return sampleNailTemplate
  return defaultTemplate
}

export function buildSiteContent(
  api: PublicTenantResponse,
  template: ContentTemplate,
  lineUrl: string | undefined,
): { content: SiteContent; images: PublicSalonImages } {
  const narrowed = narrowImages(template.images)

  const content: SiteContent = {
    siteInfo: {
      displayName: api.tenant.name,
      slug: api.tenant.slug,
      seo: {
        title: template.siteInfo.seo.title || api.tenant.name,
        description: template.siteInfo.seo.description,
      },
      address: template.siteInfo.address,
      nearestStation: template.siteInfo.nearestStation,
      instagram: template.siteInfo.instagram,
      businessHours: `${api.booking.openTime}〜${api.booking.closeTime}`,
      closedDays: formatClosedDays(api.booking.closedWeekdays),
      phone: api.tenant.phoneNumber ?? undefined,
    },
    sections: {
      hero: template.sections.hero !== undefined
        ? {
            ...template.sections.hero,
            headline: template.sections.hero.headline ?? api.tenant.name,
          }
        : undefined,
      concept: template.sections.concept,
      features: template.sections.features,
      gallery: template.sections.gallery,
      staff: api.staff.length > 0
        ? {
            title: template.sections.staff?.title,
            members: api.staff.map((s) => ({
              id: s.id,
              name: s.name,
              bio: s.profile ?? undefined,
            })),
          }
        : undefined,
      menu: api.menus.length > 0
        ? {
            title: template.sections.menu?.title,
            categories: [
              {
                id: 'api-items',
                category_name: '',
                items: api.menus.map((m) => ({
                  id: m.id,
                  name: m.name,
                  price: formatPrice(m.price),
                  duration: formatDuration(m.durationMinutes),
                  description: m.description ?? undefined,
                })),
              },
            ],
          }
        : undefined,
      voice: template.sections.voice,
      access: template.sections.access,
      reservation: template.sections.reservation
        ? {
            title: template.sections.reservation.title,
            body: template.sections.reservation.body,
            cta_text: template.sections.reservation.cta_text,
            phone_note: template.sections.reservation.phone_note,
            web_text: template.sections.reservation.web_text || 'WEB予約する',
            line_url: lineUrl,
            web_url: `/${api.tenant.slug}/reserve`,
          }
        : undefined,
      faq: template.sections.faq,
    },
  }

  return { content, images: toPublicSalonImages(narrowed) }
}
