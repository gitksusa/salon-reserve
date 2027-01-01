import type { Metadata } from 'next'
import { fetchPublicSalon } from '@/lib/server/fetch-public-salon'
import { DemoBanner } from '@/lib/demo'
import { resolveMood } from '@/lib/salon/mood'
import { pickMenuIds } from '@/lib/booking/menus'
import { NO_NOMINATION, toBookingSalon } from '@/lib/booking/salon'
import BookingPage from '@/components/booking/BookingPage'

export const dynamic = 'force-dynamic'

type Props = {
  params: Promise<{ slug: string }>
  searchParams: Promise<{ mood?: string; staff?: string | string[]; menu?: string | string[] }>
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
  const salon = toBookingSalon(api)

  const mood = resolveMood(api.site.mood, typeof sp.mood === 'string' ? sp.mood : undefined, DEMO_MODE)

  return (
    <>
      <DemoBanner />
      <BookingPage
        slug={slug}
        tenantName={api.tenant.name}
        initialSalon={salon}
        mood={mood}
        demoMode={DEMO_MODE}
        initialMenuIds={pickMenuIds([sp.menu ?? []].flat(), salon.menus)}
        requestedStaff={[sp.staff ?? []].flat()[0] || NO_NOMINATION}
      />
    </>
  )
}
