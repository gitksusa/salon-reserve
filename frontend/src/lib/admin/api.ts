export type AdminMenu = {
  id: string
  name: string
  description: string | null
  price: number
  durationMinutes: number
  isActive: boolean
}

export type MenuBody = {
  name: string
  description?: string | null
  price: number
  durationMinutes: number
  isActive: boolean
}

type ApiOk<T> = { ok: true; data: T }
type ApiErr = { ok: false; status: number; error: string; fields: string[] }
type ApiResult<T> = ApiOk<T> | ApiErr

async function apiFetch<T>(
  path: string,
  options?: RequestInit,
): Promise<ApiResult<T>> {
  const controller = new AbortController()
  const timer = setTimeout(() => controller.abort(), 30_000)
  try {
    const res = await fetch(path, { ...options, signal: controller.signal })
    if (res.status === 401) {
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

export async function listMenus(slug: string): Promise<ApiResult<{ menus: AdminMenu[] }>> {
  return apiFetch<{ menus: AdminMenu[] }>(
    `/api/admin/tenants/${encodeURIComponent(slug)}/menus`,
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
    },
  )
}

export async function updateMenu(
  slug: string,
  menuId: string,
  body: MenuBody,
): Promise<ApiResult<{ menu: AdminMenu }>> {
  return apiFetch<{ menu: AdminMenu }>(
    `/api/admin/tenants/${encodeURIComponent(slug)}/menus/${encodeURIComponent(menuId)}`,
    {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    },
  )
}
