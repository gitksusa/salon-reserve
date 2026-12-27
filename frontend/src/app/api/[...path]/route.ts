import { NextRequest, NextResponse } from 'next/server'

const API_BASE = process.env.API_BASE_URL

const METADATA_IDENTITY_URL =
  'http://metadata.google.internal/computeMetadata/v1/instance/service-accounts/default/identity'

async function fetchIdToken(audience: string): Promise<string> {
  const res = await fetch(`${METADATA_IDENTITY_URL}?audience=${encodeURIComponent(audience)}`, {
    headers: { 'Metadata-Flavor': 'Google' },
    cache: 'no-store',
  })
  if (!res.ok) throw new Error(`metadata server returned ${res.status}`)
  return res.text()
}

type Params = { path: string[] }

// Status codes that must not carry a response body.
const NO_BODY_STATUSES = new Set([204, 304])

async function proxy(req: NextRequest, { params }: { params: Promise<Params> }): Promise<NextResponse> {
  if (!API_BASE) {
    return NextResponse.json({ error: 'API_BASE_URL is not configured' }, { status: 500 })
  }

  const { path } = await params

  // Reject traversal segments in decoded path components.
  for (const segment of path) {
    if (segment === '..' || segment === '.') {
      return NextResponse.json({ error: 'not found' }, { status: 404 })
    }
  }

  // Build target URL: encode each segment individually to prevent encoded-slash traversal.
  const encodedPath = path.map(encodeURIComponent).join('/')
  const targetPath = `/api/${encodedPath}`

  // Build the full URL including the raw query string to preserve duplicate params.
  const rawSearch = req.nextUrl.search // e.g. "?a=1&a=2"
  const targetURL = new URL(targetPath + rawSearch, API_BASE)

  // Verify the resolved path stays within /api/ after URL normalization.
  if (!targetURL.pathname.startsWith('/api/')) {
    return NextResponse.json({ error: 'not found' }, { status: 404 })
  }

  const headers = new Headers()
  const contentType = req.headers.get('content-type')
  if (contentType) headers.set('content-type', contentType)

  // Forward cookies from browser to backend.
  const cookie = req.headers.get('cookie')
  if (cookie) headers.set('cookie', cookie)

  const hasBody = req.method !== 'GET' && req.method !== 'HEAD'
  const body = hasBody ? await req.arrayBuffer() : undefined

  let upstream: Response
  try {
    if (process.env.API_AUTH === 'google') {
      headers.set('x-serverless-authorization', `Bearer ${await fetchIdToken(API_BASE)}`)
    }

    upstream = await fetch(targetURL.toString(), {
      method: req.method,
      headers,
      body: body ? Buffer.from(body) : undefined,
      redirect: 'manual', // do not follow redirects; forward status and Location as-is
    })
  } catch (err) {
    console.error('proxy fetch error:', err)
    return NextResponse.json({ error: 'upstream unreachable' }, { status: 502 })
  }

  // Responses without a body (204, 304).
  if (NO_BODY_STATUSES.has(upstream.status)) {
    const res = new NextResponse(null, {
      status: upstream.status,
      statusText: upstream.statusText,
    })
    forwardResponseHeaders(upstream, res)
    return res
  }

  const responseBody = await upstream.arrayBuffer()
  const res = new NextResponse(responseBody, {
    status: upstream.status,
    statusText: upstream.statusText,
  })
  forwardResponseHeaders(upstream, res)
  return res
}

function forwardResponseHeaders(upstream: Response, res: NextResponse): void {
  upstream.headers.forEach((value, key) => {
    const lower = key.toLowerCase()
    if (lower === 'set-cookie') {
      res.headers.append('set-cookie', value)
    } else if (lower === 'content-type') {
      res.headers.set('content-type', value)
    } else if (lower === 'location') {
      res.headers.set('location', value)
    }
  })
}

export const GET     = proxy
export const POST    = proxy
export const PUT     = proxy
export const PATCH   = proxy
export const DELETE  = proxy
export const OPTIONS = proxy
