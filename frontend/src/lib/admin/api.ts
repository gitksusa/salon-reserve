export type AdminMenu = {
  id: string
  name: string
  description: string | null
  price: number
  durationMinutes: number
  isActive: boolean
  updatedAt: string
}

export type MenuBody = {
  name: string
  description?: string | null
  price: number
  durationMinutes: number
  isActive: boolean
}

export type AdminReservationItem = {
  menuId: string | null
  name: string
  price: number
  durationMinutes: number
}

export type ReservedItem = {
  menuId: string | null
  name: string
  price: number
}

export type AdminReservationDraft = {
  staffId: string
  staffName: string
  totalPrice: number | null
  content: string | null
  note: string | null
  counselingNote: string | null
  items: TreatmentRecordItem[]
}

export type CounselingNoteEntry = {
  note: string
  visitedOn: string | null
}

export type AdminReservation = {
  id: string
  kind: 'booking' | 'block'
  source: 'web' | 'owner'
  status: 'confirmed' | 'completed' | 'cancelled'
  version: number
  date: string
  startTime: string
  endTime: string
  staffId: string
  staffName: string
  isNominated: boolean
  nameKana: string | null
  phone: string | null
  email: string | null
  contactMethod: 'email' | 'phone' | null
  visitType: 'first' | 'repeat' | null
  requestNote: string | null
  menus: AdminReservationItem[]
  totalPrice: number
  createdAt: string
  customerId: string | null
  treatmentRecordId: string | null
  draft: AdminReservationDraft | null
  counselingNotes: CounselingNoteEntry[]
  customerNote: string | null
  lastVisitedOn: string | null
}

type ApiOk<T> = { ok: true; data: T }
type ApiErr = { ok: false; status: number; error: string; fields: string[] }
export type ApiResult<T> = ApiOk<T> | ApiErr

async function apiFetch<T>(
  path: string,
  options: RequestInit & { staysOn401?: boolean } = {},
): Promise<ApiResult<T>> {
  const controller = new AbortController()
  const timer = setTimeout(() => controller.abort(), 30_000)
  // The caller can cancel too, for example when another week is opened
  options.signal?.addEventListener('abort', () => controller.abort(), { once: true })
  try {
    const res = await fetch(path, { ...options, signal: controller.signal, cache: 'no-store' })
    // A form stays, so that what was typed is not lost
    if (res.status === 401 && !options.staysOn401) {
      window.location.replace('/login')
      return { ok: false, status: 401, error: '', fields: [] }
    }
    let json: Record<string, unknown>
    try {
      json = (await res.json()) as Record<string, unknown>
    } catch {
      return { ok: false, status: 0, error: '', fields: [] }
    }
    if (!res.ok) {
      return {
        ok: false,
        status: res.status,
        error: typeof json.error === 'string' ? json.error : '',
        fields: Array.isArray(json.fields)
          ? (json.fields as string[])
          : [],
      }
    }
    return { ok: true, data: json as T }
  } catch {
    return { ok: false, status: 0, error: '', fields: [] }
  } finally {
    clearTimeout(timer)
  }
}

export async function listMenus(
  slug: string,
  signal: AbortSignal,
): Promise<ApiResult<{ menus: AdminMenu[] }>> {
  return apiFetch<{ menus: AdminMenu[] }>(
    `/api/admin/tenants/${encodeURIComponent(slug)}/menus`,
    { signal },
  )
}

export async function createMenu(
  slug: string,
  body: MenuBody,
): Promise<ApiResult<{ menu: AdminMenu }>> {
  return apiFetch<{ menu: AdminMenu }>(
    `/api/admin/tenants/${encodeURIComponent(slug)}/menus`,
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
      staysOn401: true,
    },
  )
}

export async function updateMenu(
  slug: string,
  menuId: string,
  // updatedAt of the menu that was opened, so that changes by others are not lost
  body: MenuBody & { updatedAt: string },
): Promise<ApiResult<{ menu: AdminMenu }>> {
  return apiFetch<{ menu: AdminMenu }>(
    `/api/admin/tenants/${encodeURIComponent(slug)}/menus/${encodeURIComponent(menuId)}`,
    {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
      staysOn401: true,
    },
  )
}

export type AdminReservationList = {
  now: string
  today: string
  from?: string // only for the list by date
  reservations: AdminReservation[]
}

export type AdminScheduleStaff = {
  id: string
  name: string
}

export type AdminSchedule = {
  now: string
  today: string
  from: string
  days: number
  openTime: string
  closeTime: string
  closedWeekdays: number[]
  staff: AdminScheduleStaff[]
  reservations: AdminReservation[]
}

// The next three do not go to the login page on 401: a form can be open beside the list.
// from: the first of the 7 days, or null for today
export async function listReservationsByDate(
  slug: string,
  from: string | null,
  signal: AbortSignal,
): Promise<ApiResult<AdminReservationList>> {
  const query = from === null ? '' : `?from=${encodeURIComponent(from)}`
  return apiFetch<AdminReservationList>(
    `/api/admin/tenants/${encodeURIComponent(slug)}/reservations${query}`,
    { signal, staysOn401: true },
  )
}

export async function listRecentReservations(
  slug: string,
  signal: AbortSignal,
): Promise<ApiResult<AdminReservationList>> {
  return apiFetch<AdminReservationList>(
    `/api/admin/tenants/${encodeURIComponent(slug)}/reservations/recent`,
    { signal, staysOn401: true },
  )
}

// from and days as they are in the URL. The API refuses wrong ones.
export async function getSchedule(
  slug: string,
  from: string | null,
  days: string | null,
  signal: AbortSignal,
): Promise<ApiResult<AdminSchedule>> {
  const params = new URLSearchParams()
  if (from !== null) params.set('from', from)
  if (days !== null) params.set('days', days)
  const query = params.toString()
  return apiFetch<AdminSchedule>(
    `/api/admin/tenants/${encodeURIComponent(slug)}/reservations/schedule${query ? `?${query}` : ''}`,
    { signal, staysOn401: true },
  )
}

export type CustomerSummary = {
  id: string
  nameKana: string
  name: string | null
  phone: string | null
  lastVisitedOn: string | null
  visitCount: number
}

export type CustomerSamePhone = {
  id: string
  nameKana: string
}

export type CustomerInfo = {
  id: string
  nameKana: string
  name: string | null
  phone: string | null
  email: string | null
  counselingNote: string | null
  note: string | null
  updatedAt: string
}

export type TreatmentRecordItem = {
  menuId: string | null
  name: string
  price: number
  durationMinutes: number | null
}

export type TreatmentRecord = {
  id: string
  visitedOn: string
  staffId: string
  staffName: string
  totalPrice: number | null
  content: string | null
  note: string | null
  counselingNote: string | null
  requestNote: string | null
  reservationId: string | null
  updatedAt: string
  startTime: string | null
  endTime: string | null
  reservationVersion: number | null
  items: TreatmentRecordItem[]
  reservedItems: ReservedItem[] | null
  isItemAdded: boolean
  isItemChanged: boolean
}

export type AdminStaffRef = {
  id: string
  name: string
}

export type AdminMenuRef = {
  id: string
  name: string
  price: number
  durationMinutes: number
}

export type CustomerDetail = {
  customer: CustomerInfo
  samePhone: CustomerSamePhone[]
  upcoming: AdminReservation[]
  records: TreatmentRecord[]
  staff: AdminStaffRef[]
  menus: AdminMenuRef[]
}

export type CustomerSort = 'kana' | 'visitedDesc' | 'visitedAsc'

// Where the customers of a row of the kana table (ア, カ, サ, ...) begin
export type KanaRow = {
  row: string
  page: number
  customerId: string
}

export type CustomerList = { customers: CustomerSummary[]; hasNext: boolean; kanaRows: KanaRow[] }

// POST, so that names and phone numbers do not appear in URLs and logs
export async function searchCustomers(
  slug: string,
  search: { query: string; page: number; sort: CustomerSort },
  signal: AbortSignal,
): Promise<ApiResult<CustomerList>> {
  return apiFetch<CustomerList>(
    `/api/admin/tenants/${encodeURIComponent(slug)}/customers/search`,
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(search),
      signal,
    },
  )
}

export async function getCustomer(
  slug: string,
  customerId: string,
): Promise<ApiResult<CustomerDetail>> {
  return apiFetch<CustomerDetail>(
    `/api/admin/tenants/${encodeURIComponent(slug)}/customers/${encodeURIComponent(customerId)}`,
  )
}

export type CustomerBody = {
  updatedAt: string
  lastNameKana: string
  firstNameKana: string
  name?: string | null
  phone?: string
  email?: string
  counselingNote?: string | null
  note?: string | null
}

export type CustomerUpdateResult = {
  customer: CustomerInfo
  samePhone: CustomerSamePhone[]
}

export async function updateCustomer(
  slug: string,
  customerId: string,
  body: CustomerBody,
): Promise<ApiResult<CustomerUpdateResult>> {
  return apiFetch<CustomerUpdateResult>(
    `/api/admin/tenants/${encodeURIComponent(slug)}/customers/${encodeURIComponent(customerId)}`,
    {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
      staysOn401: true,
    },
  )
}

export type TreatmentRecordBody = {
  updatedAt: string // of the record that was opened, so that changes by others are not lost
  staffId: string
  totalPrice: number | null
  content: string | null
  note: string | null
  counselingNote: string
  items: TreatmentRecordItem[]
}

export async function updateTreatmentRecord(
  slug: string,
  recordId: string,
  body: TreatmentRecordBody,
): Promise<ApiResult<{ record: TreatmentRecord }>> {
  return apiFetch<{ record: TreatmentRecord }>(
    `/api/admin/tenants/${encodeURIComponent(slug)}/treatment-records/${encodeURIComponent(recordId)}`,
    {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
      staysOn401: true,
    },
  )
}

export type CompleteReservationBody = {
  version: number
  idempotencyKey: string
  staffId: string
  totalPrice: number | null
  content: string | null
  note: string | null
  counselingNote: string
  items: TreatmentRecordItem[]
}

export type SaveDraftBody = {
  version: number
  idempotencyKey: string
  staffId: string
  totalPrice: number | null
  content: string | null
  note: string | null
  counselingNote: string
  items: TreatmentRecordItem[]
}

export async function completeReservation(
  slug: string,
  reservationId: string,
  body: CompleteReservationBody,
): Promise<ApiResult<{ reservation: AdminReservation }>> {
  return apiFetch<{ reservation: AdminReservation }>(
    `/api/admin/tenants/${encodeURIComponent(slug)}/reservations/${encodeURIComponent(reservationId)}/complete`,
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
      staysOn401: true,
    },
  )
}

export async function saveDraft(
  slug: string,
  reservationId: string,
  body: SaveDraftBody,
): Promise<ApiResult<{ reservation: AdminReservation }>> {
  return apiFetch<{ reservation: AdminReservation }>(
    `/api/admin/tenants/${encodeURIComponent(slug)}/reservations/${encodeURIComponent(reservationId)}/draft`,
    {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
      staysOn401: true,
    },
  )
}

export async function reopenReservation(
  slug: string,
  reservationId: string,
  version: number,
): Promise<ApiResult<{ reservation: AdminReservation }>> {
  return apiFetch<{ reservation: AdminReservation }>(
    `/api/admin/tenants/${encodeURIComponent(slug)}/reservations/${encodeURIComponent(reservationId)}/reopen`,
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ version }),
    },
  )
}
