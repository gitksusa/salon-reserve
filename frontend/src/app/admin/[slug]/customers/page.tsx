'use client'

import { Suspense, useCallback, useEffect, useRef, useState } from 'react'
import Link from 'next/link'
import { useParams, usePathname, useSearchParams } from 'next/navigation'
import { searchCustomers, type CustomerInfo, type CustomerList } from '@/lib/admin/api'
import { formatJaDate, weekdayFromDate } from '@/lib/booking/dates'
import { LIST, PrimaryButton, RowArrow, SecondaryButton, Skeleton, inputStyle } from '@/components/admin/ui'
import { CustomerPanel } from '@/components/admin/CustomerPanel'
import { useReturnToRow } from '@/components/admin/useReturnToRow'

type Search = { query: string; page: number }

function ListSkeleton() {
  return (
    <div role="status">
      <span className="sr-only">読み込み中...</span>
      <div className={LIST}>
        {[0, 1, 2, 3, 4].map((n) => (
          <div key={n} className="px-4 py-3">
            <Skeleton className="h-21 w-full" />
          </div>
        ))}
      </div>
    </div>
  )
}

function Customers() {
  const { slug } = useParams<{ slug: string }>()
  const pathname = usePathname()
  const searchParams = useSearchParams()
  const selectedCustomer = searchParams.get('customer')

  const [input, setInput] = useState('')
  const [search, setSearch] = useState<Search>({ query: '', page: 1 })
  // What is on the screen now. It stays while the next list is loading.
  const [shown, setShown] = useState<(Search & CustomerList) | null>(null)
  const [loading, setLoading] = useState(true)
  const [loadFailed, setLoadFailed] = useState(false)
  const requestRef = useRef<AbortController | null>(null)
  // Changing this loads the same list again
  const [loadCount, setLoadCount] = useState(0)

  const load = useCallback(async () => {
    requestRef.current?.abort()
    const request = new AbortController()
    requestRef.current = request
    setLoading(true)

    const result = await searchCustomers(slug, search.query, search.page, request.signal)
    if (request.signal.aborted) return // another search was started
    requestRef.current = null
    setLoading(false)
    setLoadFailed(!result.ok)
    if (result.ok) setShown({ ...search, ...result.data })
  }, [slug, search])

  useEffect(() => {
    load()
    return () => requestRef.current?.abort()
  }, [load, loadCount])

  useReturnToRow(selectedCustomer)

  function handleSearch(e: React.FormEvent) {
    e.preventDefault()
    setSearch({ query: input.trim(), page: 1 })
  }

  function handleCustomerSaved(customer: CustomerInfo, isOpen: boolean) {
    // A list that was requested before the save would not have the change. A late answer can
    // be older than another save.
    if (requestRef.current || !isOpen) setLoadCount((n) => n + 1)
    if (!isOpen) return
    setShown(
      (prev) =>
        prev && {
          ...prev,
          customers: prev.customers.map((c) =>
            c.id === customer.id
              ? { ...c, nameKana: customer.nameKana, name: customer.name, phone: customer.phone }
              : c,
          ),
        },
    )
  }

  return (
    // Below lg only one column is visible. The list is hidden, not removed, so that it
    // does not load again.
    <div className="lg:flex lg:gap-6">
      <div className={`min-w-0 lg:w-88 lg:shrink-0 ${selectedCustomer ? 'max-lg:hidden' : ''}`}>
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

        {loading && !shown && <ListSkeleton />}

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
              <ul className={LIST}>
                {shown.customers.map((c) => {
                  const isSelected = c.id === selectedCustomer
                  return (
                    <li
                      key={c.id}
                      className={`relative text-sm text-gray-700 ${isSelected ? 'bg-blue-50' : 'bg-white hover:bg-gray-50'}`}
                    >
                      <Link
                        id={`row-link-${c.id}`}
                        href={`${pathname}?customer=${c.id}`}
                        scroll={false}
                        aria-current={isSelected ? 'true' : undefined}
                        className="block break-words py-3 pl-4 pr-10"
                      >
                        <p className="font-medium text-base text-gray-800">{c.nameKana} 様</p>
                        {c.name && <p>{c.name}</p>}
                        {c.phone && <p>{c.phone}</p>}
                        <p>
                          {c.lastVisitedOn
                            ? `前回の来店　${formatJaDate(c.lastVisitedOn, weekdayFromDate(c.lastVisitedOn))}`
                            : '来店の記録はありません'}
                        </p>
                        <p>来店{c.visitCount}回</p>
                      </Link>
                      <RowArrow />
                    </li>
                  )
                })}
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
      </div>

      {selectedCustomer ? (
        <CustomerPanel
          key={selectedCustomer}
          slug={slug}
          customerId={selectedCustomer}
          backLink={
            <Link
              href={pathname}
              scroll={false}
              className="min-h-[44px] inline-flex items-center text-sm text-blue-600 hover:text-blue-800 underline lg:hidden"
            >
              顧客の一覧へ
            </Link>
          }
          customerHref={(id) => `${pathname}?customer=${id}`}
          focusName
          onCustomerSaved={handleCustomerSaved}
        />
      ) : (
        <p className="hidden lg:block text-sm text-gray-500">お客様を選んでください。</p>
      )}
    </div>
  )
}

export default function CustomersPage() {
  return (
    <Suspense>
      <Customers />
    </Suspense>
  )
}
