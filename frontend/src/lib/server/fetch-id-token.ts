const METADATA_IDENTITY_URL =
  'http://metadata.google.internal/computeMetadata/v1/instance/service-accounts/default/identity'

export async function fetchIdToken(audience: string): Promise<string> {
  const res = await fetch(`${METADATA_IDENTITY_URL}?audience=${encodeURIComponent(audience)}`, {
    headers: { 'Metadata-Flavor': 'Google' },
    cache: 'no-store',
  })
  if (!res.ok) throw new Error(`metadata server returned ${res.status}`)
  return res.text()
}
