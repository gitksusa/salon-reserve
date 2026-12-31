'use client'

import { useParams } from 'next/navigation'
import Link from 'next/link'
import { CustomerPanel } from '@/components/admin/CustomerPanel'

export default function CustomerPage() {
  const { slug, customerId } = useParams<{ slug: string; customerId: string }>()

  return (
    <CustomerPanel
      key={customerId}
      slug={slug}
      customerId={customerId}
      backLink={
        <Link
          href={`/admin/${slug}/customers`}
          className="min-h-[44px] inline-flex items-center text-sm text-blue-600 hover:text-blue-800 underline"
        >
          顧客の一覧へ
        </Link>
      }
      customerHref={(id) => `/admin/${slug}/customers/${id}`}
    />
  )
}
