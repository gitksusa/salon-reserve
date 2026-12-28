import { notFound } from 'next/navigation'
import type { Metadata } from 'next'
import TrustTemplatePage from '@/components/salon/templates/TrustTemplatePage'
import { loadContentTemplate, buildSiteContent } from '@/lib/salon/load-site-content'
import { fetchPublicSalon } from '@/lib/server/fetch-public-salon'
import { DemoBanner } from '@/lib/demo'

export const dynamic = 'force-dynamic'

type Props = {
  params: Promise<{ slug: string }>
  searchParams: Promise<{ mood?: string }>
}

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { slug } = await params
  if (!/^[a-z0-9-]+$/.test(slug)) return {}
  const template = loadContentTemplate(slug)
  const title = template.siteInfo.seo.title || (await fetchPublicSalon(slug)).tenant.name
  const noindex = process.env.DEMO_MODE === 'true'
  return {
    title,
    description: template.siteInfo.seo.description,
    robots: noindex ? { index: false, follow: false } : undefined,
  }
}

export default async function SalonPage({ params, searchParams }: Props) {
  const { slug } = await params
  const { mood: moodParam } = await searchParams

  const DEMO_MODE = process.env.DEMO_MODE === 'true'
  const rawLineUrl = process.env.LINE_URL ?? ''
  const lineUrl = rawLineUrl.startsWith('https://') ? rawLineUrl : undefined

  const api = await fetchPublicSalon(slug)

  if (api.site.templateType !== 'trust') notFound()

  const template = loadContentTemplate(slug)
  const { content, images } = buildSiteContent(api, template, lineUrl)

  const VALID_MOODS = ['cream', 'russet', 'dark']
  const moodFromParam = DEMO_MODE && moodParam && VALID_MOODS.includes(moodParam) ? moodParam : undefined
  const moodClass = moodFromParam === 'cream' ? undefined : (moodFromParam ?? (api.site.mood ?? undefined))

  return (
    <>
      <DemoBanner />
      <TrustTemplatePage
        siteInfo={content.siteInfo}
        sections={content.sections}
        images={images}
        mood={moodClass}
      />
    </>
  )
}
