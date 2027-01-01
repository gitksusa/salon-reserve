'use client'

import { Suspense, useCallback, useEffect, useRef, useState } from 'react'
import Link from 'next/link'
import { useParams, usePathname, useSearchParams } from 'next/navigation'
import {
  searchCustomers,
  type CustomerInfo,
  type CustomerList,
  type CustomerSort,
  type KanaRow,
} from '@/lib/admin/api'
import { formatJaDate, weekdayFromDate } from '@/lib/booking/dates'
import { LIST, PrimaryButton, RowArrow, SecondaryButton, Skeleton, inputStyle } from '@/components/admin/ui'
import { CustomerPanel } from '@/components/admin/CustomerPanel'
import { useCloseOnBlank } from '@/components/admin/useCloseOnBlank'
import { useReturnToRow } from '@/components/admin/useReturnToRow'

type Search = { query: string; page: number; sort: CustomerSort }

const KANA_ROWS = ['ア', 'カ', 'サ', 'タ', 'ナ', 'ハ', 'マ', 'ヤ', 'ラ', 'ワ']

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

// On a wide list the heading and every row use the same columns, so that they line up
const COLUMNS =
  '@2xl:grid @2xl:grid-cols-[minmax(0,5fr)_minmax(0,3fr)_minmax(0,4fr)_4rem] @2xl:items-center @2xl:gap-x-4'

function Customers() {
  const { slug } = useParams<{ slug: string }>()
  const pathname = usePathname()
  const searchParams = useSearchParams()
  const selectedCustomer = searchParams.get('customer')

  const [input, setInput] = useState('')
  const [search, setSearch] = useState<Search>({ query: '', page: 1, sort: 'kana' })
  // What is on the screen now. It stays while the next list is loading.
  const [shown, setShown] = useState<(Search & CustomerList) | null>(null)
  const [loading, setLoading] = useState(true)
  const [loadFailed, setLoadFailed] = useState(false)
  const requestRef = useRef<AbortController | null>(null)
  // Changing this loads the same list again
  const [loadCount, setLoadCount] = useState(0)
  // The customer to go to, as soon as the list with them is on the screen
  const [jumpTo, setJumpTo] = useState<string | null>(null)

  const load = useCallback(async () => {
    requestRef.current?.abort()
    const request = new AbortController()
    requestRef.current = request
    setLoading(true)

    const result = await searchCustomers(slug, search, request.signal)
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
  useCloseOnBlank(selectedCustomer ? pathname : null)

  const shownPage = shown?.page
  useEffect(() => {
    if (!jumpTo || loading || loadFailed || shownPage !== search.page) return
    const link = document.getElementById(`row-link-${jumpTo}`)
    link?.scrollIntoView({ block: 'start' })
    link?.focus({ preventScroll: true })
    setJumpTo(null)
  }, [jumpTo, loading, loadFailed, shownPage, search.page])

  function handleSearch(e: React.FormEvent) {
    e.preventDefault()
    openList({ query: input.trim(), page: 1 })
  }

  // What is not given stays the same
  function openList(next: Partial<Search>) {
    setSearch((prev) => ({ ...prev, ...next }))
    setJumpTo(null)
  }

  function handleKanaRow({ page, customerId }: KanaRow) {
    if (page !== search.page) openList({ page })
    setJumpTo(customerId)
  }

  const sortButton = (sort: CustomerSort, text: string, label: string) => (
    <button
      type="button"
      aria-label={label}
      aria-pressed={search.sort === sort}
      onClick={() => openList({ sort, page: 1 })}
      className="h-11 min-w-11 rounded border border-gray-300 bg-white px-3 hover:bg-gray-50 aria-pressed:border-blue-600 aria-pressed:bg-blue-50 aria-pressed:font-medium aria-pressed:text-blue-700"
    >
      {text}
    </button>
  )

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
    <div>
      <div className={`mb-4 flex flex-wrap items-end gap-x-6 gap-y-3 ${selectedCustomer ? 'max-lg:hidden' : ''}`}>
        <h2 className="text-xl font-semibold text-gray-800 max-sm:w-full sm:pb-2">顧客</h2>

        <form onSubmit={handleSearch} className="flex w-full max-w-[460px] items-end gap-3 sm:w-auto sm:flex-1">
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

        <div role="group" aria-label="並び順" className="flex items-center gap-2 text-sm text-gray-700 sm:ml-auto">
          {sortButton('kana', '50音', '50音順')}
          <span aria-hidden className="ml-2">
            来店
          </span>
          {sortButton('visitedDesc', '新', '来店が新しい順')}
          {sortButton('visitedAsc', '古', '来店が古い順')}
        </div>
      </div>

      <div className="lg:flex lg:gap-6">
        <div className={`min-w-0 ${selectedCustomer ? 'max-lg:hidden lg:w-72 lg:shrink-0' : 'flex-1'}`}>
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
                <div className="flex gap-2">
                  {shown.sort === 'kana' && (
                    <nav aria-label="50音で移る" className="sticky top-6 shrink-0 self-start">
                      {KANA_ROWS.map((row) => {
                        const kanaRow = shown.kanaRows.find((k) => k.row === row)
                        return (
                          <button
                            key={row}
                            type="button"
                            aria-label={`${row}行`}
                            disabled={!kanaRow}
                            onClick={() => kanaRow && handleKanaRow(kanaRow)}
                            className="block h-11 w-10 rounded text-sm text-blue-600 hover:bg-gray-100 disabled:bg-transparent disabled:text-gray-300"
                          >
                            {row}
                          </button>
                        )
                      })}
                    </nav>
                  )}
                  <div className="@container min-w-0 flex-1">
                    <div
                      aria-hidden
                      className={`hidden border-t border-gray-200 bg-gray-50 py-2 pl-4 pr-10 text-xs text-gray-500 ${COLUMNS}`}
                    >
                      <span>お客様</span>
                      <span>電話番号</span>
                      <span>前回の来店</span>
                      <span className="text-right">来店</span>
                    </div>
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
                              className={`block break-words py-3 pl-4 pr-10 @2xl:min-h-13 @2xl:py-2 ${COLUMNS}`}
                            >
                              <div>
                                <p className="text-base font-medium text-gray-800 @2xl:text-sm">{c.nameKana} 様</p>
                                {c.name && <p className="@2xl:text-xs @2xl:text-gray-500">{c.name}</p>}
                              </div>
                              <p>{c.phone}</p>
                              {c.lastVisitedOn ? (
                                <p>
                                  <span className="@2xl:sr-only">前回の来店　</span>
                                  {formatJaDate(c.lastVisitedOn, weekdayFromDate(c.lastVisitedOn))}
                                </p>
                              ) : (
                                <p>
                                  <span className="@2xl:hidden">来店の記録はありません</span>
                                  <span className="hidden @2xl:inline">なし</span>
                                </p>
                              )}
                              <p className="@2xl:text-right">
                                <span className="@2xl:sr-only">来店</span>
                                {c.visitCount}回
                              </p>
                            </Link>
                            <RowArrow />
                          </li>
                        )
                      })}
                    </ul>
                  </div>
                </div>
              )}

              {(shown.page > 1 || shown.hasNext) && (
                <div className="flex gap-3 mt-4">
                  {shown.page > 1 && (
                    <SecondaryButton type="button" onClick={() => openList({ page: shown.page - 1 })}>
                      前の50件
                    </SecondaryButton>
                  )}
                  {shown.hasNext && (
                    <SecondaryButton type="button" onClick={() => openList({ page: shown.page + 1 })}>
                      次の50件
                    </SecondaryButton>
                  )}
                </div>
              )}
            </div>
          )}
        </div>

        {selectedCustomer && (
          <CustomerPanel
            key={selectedCustomer}
            slug={slug}
            customerId={selectedCustomer}
            closeHref={pathname}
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
        )}
      </div>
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
