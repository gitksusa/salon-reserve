import { redirect } from "next/navigation"
import { demoSalonSlug } from "@/lib/demo"

export const dynamic = 'force-dynamic'

export default function RootPage() {
  if (process.env.DEMO_MODE === 'true') {
    redirect(`/${demoSalonSlug}`)
  }
  redirect("/login")
}
