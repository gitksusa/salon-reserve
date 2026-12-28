import Link from "next/link"

export default function SlugNotFound() {
  return (
    <main className="min-h-screen flex items-center justify-center p-6">
      <div className="max-w-sm w-full text-center space-y-4">
        <p className="text-5xl font-light">404</p>
        <p className="text-sm text-gray-500">お探しのページが見つかりませんでした。</p>
        <Link href="/" className="inline-block text-sm underline underline-offset-2">
          トップへ戻る
        </Link>
      </div>
    </main>
  )
}
