import type { PublicTenantResponse } from '@/lib/server/fetch-public-salon'
import { toBookingSalon, type BookingSalon } from './salon'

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

export type AvailabilityResult =
  | { ok: true; data: AvailabilityResponse }
  // status 0: no usable answer
  | { ok: false; status: number; error: string }

export type ReservationInfo = {
  date: string
  startTime: string
  endTime: string
  staffName: string
  isNominated: boolean
  menus: Array<{ name: string; price: number; durationMinutes: number }>
  totalMinutes: number
  totalPrice: number
}

export type CreateReservationBody = {
  menuIds: string[]
  staffId?: string // only when someone was nominated
  date: string
  time: string
  totalMinutes: number
  totalPrice: number
  lastNameKana: string
  firstNameKana: string
  phone: string
  email: string
  contactMethod: string
  visitType: string
  requestNote: string
  idempotencyKey: string
}

export type CreateReservationResult =
  // isNew is false when an earlier request with the same key had already made the reservation
  | { ok: true; reservation: ReservationInfo; isNew: boolean }
  // status 0: no usable answer, so the reservation may or may not have been saved
  | { ok: false; status: number; error: string; fields: string[] }

const TIMEOUT_MS = 30_000

// AbortSignal.timeout does not exist in Safari 15
function timeLimit(): AbortSignal {
  const controller = new AbortController()
  setTimeout(() => controller.abort(), TIMEOUT_MS)
  return controller.signal
}

export async function createReservation(
  slug: string,
  body: CreateReservationBody,
): Promise<CreateReservationResult> {
  try {
    const res = await fetch(`/api/public/tenants/${encodeURIComponent(slug)}/reservations`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
      signal: timeLimit(),
      cache: 'no-store',
    })
    const data = (await res.json()) as {
      reservation?: ReservationInfo
      error?: string
      fields?: string[]
    }
    if (res.ok && data.reservation) {
      return { ok: true, reservation: data.reservation, isNew: res.status === 201 }
    }
    return {
      ok: false,
      status: res.ok ? 0 : res.status,
      error: data.error ?? '',
      fields: data.fields ?? [],
    }
  } catch {
    return { ok: false, status: 0, error: '', fields: [] }
  }
}

export async function fetchAvailability(
  slug: string,
  query: { menuIds: string[]; staffId: string | undefined; from: string | undefined },
  signal: AbortSignal,
): Promise<AvailabilityResult> {
  const params = new URLSearchParams()
  for (const id of query.menuIds) {
    params.append('menuId', id)
  }
  if (query.staffId !== undefined) params.set('staffId', query.staffId)
  if (query.from !== undefined) params.set('from', query.from)
  try {
    const res = await fetch(
      `/api/public/tenants/${encodeURIComponent(slug)}/availability?${params.toString()}`,
      { signal, cache: 'no-store' },
    )
    const data = await res.json()
    if (res.ok) return { ok: true, data: data as AvailabilityResponse }
    return { ok: false, status: res.status, error: (data as { error?: string }).error ?? '' }
  } catch {
    return { ok: false, status: 0, error: '' }
  }
}

// fetchSalon reads the menus, the staff and the settings again. It returns null when it fails.
export async function fetchSalon(slug: string): Promise<BookingSalon | null> {
  try {
    const res = await fetch(`/api/public/tenants/${encodeURIComponent(slug)}`, {
      signal: timeLimit(),
      cache: 'no-store',
    })
    if (!res.ok) return null
    return toBookingSalon((await res.json()) as PublicTenantResponse)
  } catch {
    return null
  }
}
