// The idempotency key of a reservation. It stays the same until the API has given a clear
// answer, also after a reload, so that sending again never makes a second reservation.
// Only the key is kept in the browser, never what the customer typed.

// For browsers that do not allow sessionStorage
const memory = new Map<string, string>()

const storageName = (slug: string) => `reserve-key:${slug}`

export function takeKey(slug: string): string {
  let key: string | null | undefined = memory.get(slug)
  try {
    key ??= sessionStorage.getItem(storageName(slug))
  } catch {}
  key ??= crypto.randomUUID()

  memory.set(slug, key)
  try {
    sessionStorage.setItem(storageName(slug), key)
  } catch {}
  return key
}

export function dropKey(slug: string) {
  memory.delete(slug)
  try {
    sessionStorage.removeItem(storageName(slug))
  } catch {}
}
