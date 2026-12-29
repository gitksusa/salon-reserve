export type SlotStatus = 'available' | 'few' | 'phone' | 'full' | 'closed'

export type AvailSlot = {
  time: string
  status: SlotStatus
}

export type AvailDay = {
  date: string
  weekday: number
  slots: AvailSlot[]
}

export type AvailabilityResponse = {
  from: string
  totalMinutes: number
  totalPrice: number
  days: AvailDay[]
}

export type FetchAvailError = Error & { status?: number }

export async function fetchAvailability(
  slug: string,
  menuIds: string[],
  from: string | undefined,
  signal: AbortSignal,
): Promise<AvailabilityResponse> {
  const params = new URLSearchParams()
  for (const id of menuIds) {
    params.append('menuId', id)
  }
  if (from !== undefined) {
    params.set('from', from)
  }
  const res = await fetch(
    `/api/public/tenants/${encodeURIComponent(slug)}/availability?${params.toString()}`,
    { signal, cache: 'no-store' },
  )
  if (!res.ok) {
    const err = new Error(`HTTP ${res.status}`) as FetchAvailError
    err.status = res.status
    throw err
  }
  return res.json() as Promise<AvailabilityResponse>
}
