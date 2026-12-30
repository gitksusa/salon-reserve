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
      <div className="min-h-screen flex items-center justify-center text-gray-500 text-sm">
        読み込み中...
      </div>
    )
  }

  if (error) {
    return (
      <div className="min-h-screen flex items-center justify-center">
        <p className="text-red-600 text-sm">{error}</p>
      </div>
    )
  }

  if (!data) return null

  const reservationsPath = `/admin/${params.slug}/reservations`
  const customersPath = `/admin/${params.slug}/customers`
  const menusPath = `/admin/${params.slug}/menus`

  return (
    <div className="min-h-screen bg-gray-50">
      <header className="bg-white border-b border-gray-200 px-4 sm:px-6 py-4">
        <div className="max-w-screen-xl mx-auto flex items-center justify-between gap-4">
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
          <div className="max-w-screen-xl mx-auto">
            <p role="alert" className="text-sm text-red-600 mt-1">{logoutError}</p>
          </div>
        )}
      </header>

      <nav className="bg-white border-b border-gray-200">
        <div className="max-w-screen-xl mx-auto px-4 sm:px-6 flex">
          <Link
            href={reservationsPath}
            aria-current={pathname.startsWith(reservationsPath) ? 'page' : undefined}
            className="min-h-[44px] flex items-center px-4 text-sm border-b-2 transition-colors aria-[current=page]:border-blue-600 aria-[current=page]:text-blue-600 border-transparent text-gray-600 hover:text-gray-900"
          >
            予約
          </Link>
          <Link
            href={customersPath}
            aria-current={pathname.startsWith(customersPath) ? 'page' : undefined}
            className="min-h-[44px] flex items-center px-4 text-sm border-b-2 transition-colors aria-[current=page]:border-blue-600 aria-[current=page]:text-blue-600 border-transparent text-gray-600 hover:text-gray-900"
          >
            顧客
          </Link>
          <Link
            href={menusPath}
            aria-current={pathname.startsWith(menusPath) ? 'page' : undefined}
            className="min-h-[44px] flex items-center px-4 text-sm border-b-2 transition-colors aria-[current=page]:border-blue-600 aria-[current=page]:text-blue-600 border-transparent text-gray-600 hover:text-gray-900"
          >
            メニュー
          </Link>
        </div>
      </nav>

      <main className="max-w-screen-xl mx-auto px-4 sm:px-6 py-6 w-full">
        {children}
      </main>
    </div>
  )
}
