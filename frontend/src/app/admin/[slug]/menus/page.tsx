'use client'

import { Suspense, useCallback, useEffect, useRef, useState } from 'react'
import Link from 'next/link'
import { useParams, usePathname, useRouter, useSearchParams } from 'next/navigation'
import { type AdminMenu, listMenus } from '@/lib/admin/api'
import { formatDuration, formatPrice } from '@/lib/salon/format'
import { LIST, RowArrow, SecondaryButton, Skeleton } from '@/components/admin/ui'
import { MenuForm } from '@/components/admin/MenuForm'
import { useCloseOnBlank } from '@/components/admin/useCloseOnBlank'
import { useReturnToRow } from '@/components/admin/useReturnToRow'

function ListSkeleton() {
  return (
    <div role="status">
      <span className="sr-only">読み込み中...</span>
      <div className={LIST}>
        {[0, 1, 2, 3, 4].map((n) => (
          <div key={n} className="px-4 py-3">
            <Skeleton className="h-15 w-full" />
          </div>
        ))}
      </div>
    </div>
  )
}

// On a wide list the heading and every row use the same columns, so that they line up
const COLUMNS =
  '@2xl:grid @2xl:grid-cols-[minmax(0,3fr)_minmax(0,4fr)_8rem_5rem_4rem] @2xl:items-center @2xl:gap-x-4'

function Menus() {
  const { slug } = useParams<{ slug: string }>()
  const pathname = usePathname()
  const router = useRouter()
  const searchParams = useSearchParams()
  const selectedMenu = searchParams.get('menu')

  const [menus, setMenus] = useState<AdminMenu[] | null>(null)
  const [loadError, setLoadError] = useState(false)
  const [loading, setLoading] = useState(true)
  // the menu that was just saved
  const [savedId, setSavedId] = useState<string | null>(null)

  const requestRef = useRef<AbortController | null>(null)

  const load = useCallback(async () => {
    requestRef.current?.abort()
    const request = new AbortController()
    requestRef.current = request
    setLoading(true)
    setLoadError(false)
    const result = await listMenus(slug, request.signal)
    if (request.signal.aborted) return // a newer list is on the way
    requestRef.current = null
    if (result.ok) setMenus(result.data.menus)
    else setLoadError(true)
    setLoading(false)
  }, [slug])

  useEffect(() => {
    load()
    return () => requestRef.current?.abort()
  }, [load])

  useReturnToRow(selectedMenu)

  const isNew = selectedMenu === 'new'
  const openedMenu = menus?.find((m) => m.id === selectedMenu)
  // Until the list is loaded there is nothing else to show
  const isListHidden = isNew || (selectedMenu !== null && menus !== null)

  useCloseOnBlank(selectedMenu !== null ? pathname : null)

  // After a new menu was added, its own form opens and still shows the message
  useEffect(() => {
    setSavedId((id) => (id === selectedMenu ? id : null))
  }, [selectedMenu])

  function handleSaved(menu: AdminMenu, isOpen: boolean) {
    // By now the same menu can have been changed again
    if (!isOpen) {
      load()
      return
    }
    setMenus((prev) => {
      if (!prev) return prev
      return prev.some((m) => m.id === menu.id) ? prev.map((m) => (m.id === menu.id ? menu : m)) : [...prev, menu]
    })
    // A list that was requested before the save would not have the change
    if (!menus || requestRef.current) load()
    setSavedId(menu.id)
    if (selectedMenu !== menu.id) router.replace(`${pathname}?menu=${menu.id}`, { scroll: false })
  }

  return (
    // Below lg only one column is visible. The list is hidden, not removed, so that it
    // does not load again.
    <div>
      {/* Always present and visible, so that screen readers notice the new text */}
      <div role="status" className="sr-only">
        {savedId && '保存しました。'}
      </div>

      <div className={`flex items-center justify-between mb-4 ${isListHidden ? 'max-lg:hidden' : ''}`}>
        <h2 className="text-xl font-semibold text-gray-800">メニュー</h2>
        <Link
          id="row-link-new"
          href={`${pathname}?menu=new`}
          scroll={false}
          aria-current={isNew ? 'true' : undefined}
          className="min-h-[44px] inline-flex items-center bg-blue-600 hover:bg-blue-700 text-white text-sm font-medium px-5 rounded-full transition-colors"
        >
          メニューを追加
        </Link>
      </div>

      <div className="lg:flex lg:gap-6">
        <div className={`min-w-0 ${isListHidden ? 'max-lg:hidden' : ''} ${selectedMenu !== null ? 'lg:w-72 lg:shrink-0' : 'flex-1'}`}>
          {loading && menus === null && <ListSkeleton />}

          {!loading && loadError && (
            <div className="space-y-2">
              <p className="text-sm text-gray-700">メニューを取得できませんでした。</p>
              <SecondaryButton onClick={load}>もう一度試す</SecondaryButton>
            </div>
          )}

          {!loadError && menus !== null && menus.length === 0 && (
            <p className="text-sm text-gray-500">メニューはまだありません。</p>
          )}

          {!loadError && menus !== null && menus.length > 0 && (
            <div className="@container">
              <div
                aria-hidden
                className={`hidden border-t border-gray-200 bg-gray-50 py-2 pl-4 pr-10 text-xs text-gray-500 ${COLUMNS}`}
              >
                <span>メニュー名</span>
                <span>説明</span>
                <span className="text-right">料金</span>
                <span className="text-right">時間</span>
                <span>WEB予約</span>
              </div>
              <ul className={LIST}>
                {menus.map((menu) => {
                  const isSelected = menu.id === selectedMenu
                  return (
                    <li
                      key={menu.id}
                      className={`relative text-sm text-gray-700 ${
                        isSelected ? 'bg-blue-50' : menu.isActive ? 'bg-white hover:bg-gray-50' : 'bg-gray-100'
                      }`}
                    >
                      <Link
                        id={`row-link-${menu.id}`}
                        href={`${pathname}?menu=${menu.id}`}
                        scroll={false}
                        aria-current={isSelected ? 'true' : undefined}
                        className={`block break-words py-3 pl-4 pr-10 @2xl:min-h-13 @2xl:py-2 ${COLUMNS}`}
                      >
                        <div className="flex flex-wrap items-center gap-2">
                          <span className="min-w-0 font-medium text-gray-800">{menu.name}</span>
                          {!menu.isActive && (
                            <span className="rounded bg-gray-600 px-1.5 py-0.5 text-xs text-white @2xl:hidden">停止中</span>
                          )}
                        </div>
                        <p className="mt-1 whitespace-pre-wrap text-xs text-gray-500 empty:mt-0 @2xl:mt-0 @2xl:line-clamp-2">
                          {menu.description}
                        </p>
                        {/* One line on a narrow list, two columns on a wide one */}
                        <div className="mt-1 text-xs text-gray-600 @2xl:contents @2xl:text-sm">
                          <span className="@2xl:text-right">{formatPrice(menu.price)}</span>
                          <span className="ml-3 @2xl:ml-0 @2xl:text-right">{formatDuration(menu.durationMinutes)}</span>
                        </div>
                        <span className={`hidden @2xl:inline ${menu.isActive ? 'text-green-700' : 'text-gray-500'}`}>
                          {menu.isActive ? '受付中' : '停止中'}
                        </span>
                      </Link>
                      <RowArrow />
                    </li>
                  )
                })}
              </ul>
            </div>
          )}
        </div>

        {(isNew || openedMenu) && (
          <MenuForm
            key={selectedMenu}
            slug={slug}
            menu={openedMenu ?? null}
            listHref={pathname}
            isSaved={savedId === selectedMenu}
            onChange={() => setSavedId(null)}
            onSaved={handleSaved}
          />
        )}

        {selectedMenu && !isNew && menus && !openedMenu && (
          <div data-keep className="min-w-0 flex-1">
            <p className="text-sm text-gray-700">メニューが見つかりませんでした。</p>
            <Link
              href={pathname}
              scroll={false}
              className="min-h-[44px] inline-flex items-center text-sm text-blue-600 hover:text-blue-800 underline"
            >
              メニューの一覧へ
            </Link>
          </div>
        )}
      </div>
    </div>
  )
}

export default function MenusPage() {
  return (
    <Suspense>
      <Menus />
    </Suspense>
  )
}
