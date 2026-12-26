'use client'

import { useEffect, useState } from 'react'
import { useParams, useRouter } from 'next/navigation'

type DashboardData = {
  tenant: { id: string; slug: string; name: string }
  user: { id: string; name: string }
}

export default function AdminDashboardPage() {
  const params = useParams<{ slug: string }>()
  const router = useRouter()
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

  return (
    <div className="min-h-screen bg-gray-50">
      <header className="bg-white border-b border-gray-200 px-6 py-4 flex items-center justify-between">
        <h1 className="text-lg font-semibold text-gray-800">{data.tenant.name}</h1>
        <div className="flex items-center gap-4">
          <span className="text-sm text-gray-600">{data.user.name}</span>
          <button
            onClick={handleLogout}
            className="text-sm text-gray-500 hover:text-gray-700 underline"
          >
            ログアウト
          </button>
        </div>
        {logoutError && (
          <p role="alert" className="text-sm text-red-600 mt-1">{logoutError}</p>
        )}
      </header>

      <main className="p-6">
        <p className="text-sm text-gray-500">管理画面（準備中）</p>
      </main>
    </div>
  )
}
