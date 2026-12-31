'use client'

import { useCallback, useEffect, useRef, useState } from 'react'
import { useParams } from 'next/navigation'
import Link from 'next/link'
import { searchCustomers, type CustomerList } from '@/lib/admin/api'
import { formatJaDate, weekdayFromDate } from '@/lib/booking/dates'
import { PrimaryButton, SecondaryButton, inputStyle } from '@/components/admin/ui'

type Search = { query: string; page: number }

export default function CustomersPage() {
  const { slug } = useParams<{ slug: string }>()

  const [input, setInput] = useState('')
  const [search, setSearch] = useState<Search>({ query: '', page: 1 })
  // What is on the screen now. It stays while the next list is loading.
  const [shown, setShown] = useState<(Search & CustomerList) | null>(null)
  const [loading, setLoading] = useState(true)
  const [loadFailed, setLoadFailed] = useState(false)
  const requestRef = useRef<AbortController | null>(null)

  const load = useCallback(async () => {
    requestRef.current?.abort()
    const request = new AbortController()
    requestRef.current = request
    setLoading(true)

    const result = await searchCustomers(slug, search.query, search.page, request.signal)
    if (request.signal.aborted) return // another search was started
    setLoading(false)
    setLoadFailed(!result.ok)
    if (result.ok) setShown({ ...search, ...result.data })
  }, [slug, search])

  useEffect(() => {
    load()
    return () => requestRef.current?.abort()
  }, [load])

  function handleSearch(e: React.FormEvent) {
    e.preventDefault()
    setSearch({ query: input.trim(), page: 1 })
  }

  return (
    <>
      <h2 className="text-xl font-semibold text-gray-800 mb-6">顧客</h2>

      <form onSubmit={handleSearch} className="flex gap-3 items-end mb-6">
        <div className="min-w-0 flex-1">
          <label htmlFor="customer-search" className="block text-sm text-gray-700 mb-1">
            カナ氏名か電話番号
          </label>
          <input
            id="customer-search"
            type="text"
            maxLength={50}
            autoComplete="off"
            value={input}
            onChange={(e) => setInput(e.target.value)}
            className={inputStyle}
          />
        </div>
        <PrimaryButton type="submit" className="shrink-0">
          検索する
        </PrimaryButton>
      </form>

      {loading && !shown && <p className="text-sm text-gray-500">読み込み中...</p>}

      {!loading && loadFailed && (
        <div className="space-y-2">
          <p className="text-sm text-gray-700">顧客を取得できませんでした。</p>
          <SecondaryButton type="button" onClick={load}>
            もう一度試す
          </SecondaryButton>
        </div>
      )}

      {shown && !(loadFailed && !loading) && (
        // inert: nothing can be pressed while the next list is loading
        <div inert={loading} className={loading ? 'opacity-50' : undefined}>
          {shown.customers.length === 0 ? (
            <p className="text-sm text-gray-500">
              {shown.query === '' ? 'お客様はまだいません。' : '見つかりませんでした。'}
            </p>
          ) : (
            <ul className="space-y-3">
              {shown.customers.map((c) => (
                <li key={c.id}>
                  <Link
                    href={`/admin/${slug}/customers/${c.id}`}
                    className="block border border-gray-200 rounded-lg px-4 py-3 bg-white hover:bg-gray-50 text-sm text-gray-700 break-words"
                  >
                    <p className="text-base font-medium text-gray-800">{c.nameKana} 様</p>
                    {c.name && <p>{c.name}</p>}
                    {c.phone && <p>{c.phone}</p>}
                    <p>
                      {c.lastVisitedOn
                        ? `前回の来店　${formatJaDate(c.lastVisitedOn, weekdayFromDate(c.lastVisitedOn))}`
                        : '来店の記録はありません'}
                    </p>
                    <p>来店{c.visitCount}回</p>
                  </Link>
                </li>
              ))}
            </ul>
          )}

          {(shown.page > 1 || shown.hasNext) && (
            <div className="flex gap-3 mt-4">
              {shown.page > 1 && (
                <SecondaryButton
                  type="button"
                  onClick={() => setSearch({ query: shown.query, page: shown.page - 1 })}
                >
                  前の50件
                </SecondaryButton>
              )}
              {shown.hasNext && (
                <SecondaryButton
                  type="button"
                  onClick={() => setSearch({ query: shown.query, page: shown.page + 1 })}
                >
                  次の50件
                </SecondaryButton>
              )}
            </div>
          )}
        </div>
      )}
    </>
  )
}
