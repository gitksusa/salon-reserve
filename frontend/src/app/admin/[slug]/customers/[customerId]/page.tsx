import { redirect } from 'next/navigation'

type Props = {
  params: Promise<{ slug: string; customerId: string }>
}

export default async function CustomerPage({ params }: Props) {
  const { slug, customerId } = await params
  redirect(`/admin/${slug}/customers?customer=${customerId}`)
}
