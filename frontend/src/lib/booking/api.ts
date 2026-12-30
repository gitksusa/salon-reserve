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

export type ReservationInfo = {
  date: string
  startTime: string
  endTime: string
  staffName: string
  menus: Array<{ name: string; price: number; durationMinutes: number }>
  totalMinutes: number
  totalPrice: number
}

export type CreateReservationBody = {
  menuIds: string[]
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
  | { ok: true; reservation: ReservationInfo }
  // status 0: no usable answer, so the reservation may or may not have been saved
  | { ok: false; status: number; error: string; fields: string[] }

export async function createReservation(
  slug: string,
  body: CreateReservationBody,
  signal: AbortSignal,
): Promise<CreateReservationResult> {
  try {
    const res = await fetch(`/api/public/tenants/${encodeURIComponent(slug)}/reservations`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
      signal,
      cache: 'no-store',
    })
    const data = (await res.json()) as {
      reservation?: ReservationInfo
      error?: string
      fields?: string[]
    }
    if (res.ok && data.reservation) return { ok: true, reservation: data.reservation }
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
