import type { Metadata } from 'next'
import { fetchPublicSalon } from '@/lib/server/fetch-public-salon'
import { DemoBanner } from '@/lib/demo'
import { resolveMood } from '@/lib/salon/mood'
import { pickMenuIds } from '@/lib/booking/menus'
import BookingPage from '@/components/booking/BookingPage'
import type { Step } from '@/components/booking/StepIndicator'

export const dynamic = 'force-dynamic'

type Props = {
  params: Promise<{ slug: string }>
  searchParams: Promise<{ mood?: string; step?: string | string[]; menu?: string | string[] }>
}

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { slug } = await params
  if (!/^[a-z0-9-]+$/.test(slug)) return {}
  const noindex = process.env.DEMO_MODE === 'true'
  const api = await fetchPublicSalon(slug)
  return {
    title: `WEB予約 | ${api.tenant.name}`,
    robots: noindex ? { index: false, follow: false } : undefined,
  }
}

export default async function ReservePage({ params, searchParams }: Props) {
  const { slug } = await params
  const sp = await searchParams

  const DEMO_MODE = process.env.DEMO_MODE === 'true'

  // fetchPublicSalon calls notFound() on 404
  const api = await fetchPublicSalon(slug)

  const mood = resolveMood(api.site.mood, typeof sp.mood === 'string' ? sp.mood : undefined, DEMO_MODE)

  // Parse and validate step/menu params from URL
  const rawMenu = sp.menu
  const menuArr = Array.isArray(rawMenu) ? rawMenu : rawMenu ? [rawMenu] : []
  const validMenuIds = pickMenuIds(menuArr, api.menus)

  const rawStep = Array.isArray(sp.step) ? sp.step[0] : sp.step
  // The chosen time and the customer info are not in the URL, so info and confirm start from time
  const initialStep: Step =
    validMenuIds.length > 0 && ['time', 'info', 'confirm'].includes(rawStep ?? '') ? 'time' : 'menu'

  return (
    <>
      <DemoBanner />
      <BookingPage
        slug={slug}
        tenantName={api.tenant.name}
        phone={api.tenant.phoneNumber ?? undefined}
        menus={api.menus}
        mood={mood}
        demoMode={DEMO_MODE}
        initialStep={initialStep}
        initialMenuIds={validMenuIds}
      />
    </>
  )
}
