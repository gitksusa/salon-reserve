'use client'

import { useEffect, useState } from 'react'
import { useParams, useRouter, usePathname } from 'next/navigation'
import Link from 'next/link'

type DashboardData = {
  tenant: { id: string; slug: string; name: string }
  user: { id: string; name: string }
}

export default function AdminLayout({ children }: { children: React.ReactNode }) {
  const params = useParams<{ slug: string }>()
  const router = useRouter()
  const pathname = usePathname()
  const [data, setData] = useState<DashboardData | null>(null)
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)
  const [logoutError, setLogoutError] = useState('')

  useEffect(() => {
    fetch(`/api/admin/tenants/${params.slug}`)
      .then(async (res) => {
        if (res.status === 401) {
          router.replace('/login')
          return
        }
        if (res.status === 404) {
          setError('店舗が見つかりません')
          return
        }
        if (!res.ok) {
          setError('データの取得に失敗しました')
          return
        }
        setData(await res.json())
      })
      .catch(() => setError('通信エラーが発生しました'))
      .finally(() => setLoading(false))
  }, [params.slug, router])

  async function handleLogout() {
    setLogoutError('')
    try {
      const res = await fetch('/api/auth/logout', { method: 'POST' })
      if (!res.ok) {
        setLogoutError('ログアウトできませんでした。もう一度お試しください')
        return
      }
      router.replace('/login')
    } catch {
      setLogoutError('ログアウトできませんでした。もう一度お試しください')
    }
  }

  if (loading) {
    return (
      <div className="admin min-h-screen bg-[#f0f4fa] flex items-center justify-center text-gray-500 text-sm">
        読み込み中...
      </div>
    )
  }

  if (error) {
    return (
      <div className="admin min-h-screen bg-[#f0f4fa] flex items-center justify-center">
        <p className="text-red-600 text-sm">{error}</p>
      </div>
    )
  }

  if (!data) return null

  const reservationsPath = `/admin/${params.slug}/reservations`
  const customersPath = `/admin/${params.slug}/customers`
  const menusPath = `/admin/${params.slug}/menus`

  const navLinkClass =
    'flex min-h-[52px] flex-1 flex-col items-center justify-center gap-0.5 rounded-2xl text-xs text-gray-700 transition-colors hover:bg-gray-100 aria-[current=page]:bg-blue-100 aria-[current=page]:font-semibold aria-[current=page]:text-blue-800 lg:min-h-12 lg:flex-none lg:flex-row lg:justify-start lg:gap-3 lg:rounded-l-none lg:rounded-r-full lg:pl-6 lg:text-sm'

  return (
    <div className="admin flex min-h-screen flex-col bg-[#f0f4fa]">
      <header className="mx-auto w-full max-w-[1600px] px-4 py-2 lg:px-6">
        <div className="flex items-center justify-between gap-4">
          <h1 className="text-lg font-semibold text-gray-800">{data.tenant.name}</h1>
          <div className="flex shrink-0 items-center gap-2 sm:gap-4">
            <span className="text-sm text-gray-600">{data.user.name}</span>
            <button
              onClick={handleLogout}
              className="min-h-[44px] text-sm text-gray-500 hover:text-gray-700 underline px-2"
            >
              ログアウト
            </button>
          </div>
        </div>
        {logoutError && (
          <p role="alert" className="text-sm text-red-600 mt-1">{logoutError}</p>
        )}
      </header>

      <div className="mx-auto flex w-full max-w-[1600px] flex-1 gap-3 lg:pb-4 lg:pr-4">
        <nav
          aria-label="管理画面"
          className="z-20 flex gap-1 max-lg:fixed max-lg:inset-x-0 max-lg:bottom-0 max-lg:border-t max-lg:border-gray-200 max-lg:bg-white max-lg:px-2 max-lg:pt-1 max-lg:pb-[calc(env(safe-area-inset-bottom)+0.25rem)] lg:sticky lg:top-4 lg:w-[168px] lg:shrink-0 lg:flex-col lg:self-start"
        >
          <Link
            href={reservationsPath}
            aria-current={pathname.startsWith(reservationsPath) ? 'page' : undefined}
            className={navLinkClass}
          >
            <svg aria-hidden width="20" height="20" viewBox="0 0 20 20" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round">
              <rect x="2.5" y="3.5" width="15" height="14" rx="1.5" />
              <line x1="2.5" y1="7.5" x2="17.5" y2="7.5" />
              <line x1="6.5" y1="1.5" x2="6.5" y2="5.5" />
              <line x1="13.5" y1="1.5" x2="13.5" y2="5.5" />
            </svg>
            <span>予約</span>
          </Link>
          <Link
            href={customersPath}
            aria-current={pathname.startsWith(customersPath) ? 'page' : undefined}
            className={navLinkClass}
          >
            <svg aria-hidden width="20" height="20" viewBox="0 0 20 20" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round">
              <circle cx="10" cy="7" r="3.5" />
              <path d="M3 18c0-3.866 3.134-7 7-7s7 3.134 7 7" />
            </svg>
            <span>顧客</span>
          </Link>
          <Link
            href={menusPath}
            aria-current={pathname.startsWith(menusPath) ? 'page' : undefined}
            className={navLinkClass}
          >
            <svg aria-hidden width="20" height="20" viewBox="0 0 20 20" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round">
              <line x1="4" y1="5" x2="16" y2="5" />
              <line x1="4" y1="10" x2="16" y2="10" />
              <line x1="4" y1="15" x2="16" y2="15" />
            </svg>
            <span>メニュー</span>
          </Link>
        </nav>

        <main className="min-w-0 flex-1 bg-white px-4 pt-4 pb-[calc(env(safe-area-inset-bottom)+5.5rem)] max-lg:rounded-t-2xl lg:rounded-2xl lg:px-6 lg:pb-4">
          {children}
        </main>
      </div>
    </div>
  )
}
