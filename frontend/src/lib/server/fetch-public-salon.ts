import 'server-only'
import { cache } from 'react'
import { notFound } from 'next/navigation'
import { fetchIdToken } from '@/lib/server/fetch-id-token'

export type PublicTenantResponse = {
  tenant: {
    slug: string
    name: string
    phoneNumber: string | null
  }
  site: {
    templateType: string
    mood: string | null
  }
  booking: {
    openTime: string
    closeTime: string
    closedWeekdays: number[]
    isStaffSelectionEnabled: boolean
    maxActiveReservations: number
  }
  staff: {
    id: string
    name: string
    profile: string | null
  }[]
  menus: {
    id: string
    name: string
    description: string | null
    price: number
    durationMinutes: number
  }[]
}

// 1回の表示の中で複数回呼んでも、APIへの通信は1回にする
export const fetchPublicSalon = cache(async (slug: string): Promise<PublicTenantResponse> => {
  if (!/^[a-z0-9-]+$/.test(slug)) notFound()

  const API_BASE = process.env.API_BASE_URL
  if (!API_BASE) throw new Error('API_BASE_URL is not configured')

  const headers: HeadersInit = {}
  if (process.env.API_AUTH === 'google') {
    const token = await fetchIdToken(API_BASE)
    headers['X-Serverless-Authorization'] = `Bearer ${token}`
  }

  let res: Response
  try {
    res = await fetch(`${API_BASE}/api/public/tenants/${encodeURIComponent(slug)}`, {
      headers,
      cache: 'no-store',
    })
  } catch (err) {
    throw new Error(`Failed to reach backend: ${err}`)
  }

  if (res.status === 404) notFound()
  if (!res.ok) throw new Error(`API returned ${res.status} for slug "${slug}"`)

  return res.json() as Promise<PublicTenantResponse>
})
