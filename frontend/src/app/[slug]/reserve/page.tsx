import type { Metadata } from 'next'
import { fetchPublicSalon } from '@/lib/server/fetch-public-salon'
import { DemoBanner } from '@/lib/demo'

export const dynamic = 'force-dynamic'

type Props = {
  params: Promise<{ slug: string }>
}

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { slug } = await params
  if (!/^[a-z0-9-]+$/.test(slug)) return {}
  const noindex = process.env.DEMO_MODE === 'true'
  return {
    title: `WEB予約`,
    robots: noindex ? { index: false, follow: false } : undefined,
  }
}

export default async function ReservePage({ params }: Props) {
  const { slug } = await params

  const api = await fetchPublicSalon(slug)

  return (
    <>
      <DemoBanner />
      <main
        className="min-h-screen flex items-center justify-center p-6"
        style={{ paddingTop: 'calc(1.5rem + var(--demo-banner-h, 0px))' }}
      >
        <div className="max-w-md w-full text-center space-y-4">
          <h1 className="text-2xl font-light tracking-widest">WEB予約</h1>
          <p className="text-sm text-gray-500">{api.tenant.name}</p>
          <p className="text-sm text-gray-400">予約フォームは準備中です。</p>
          <a
            href={`/${slug}`}
            className="inline-block mt-4 text-sm underline underline-offset-2"
          >
            ← サロントップに戻る
          </a>
        </div>
      </main>
    </>
  )
}
