import type { Metadata } from "next"
import { HistoryGuard } from "@/components/HistoryGuard"
import "./globals.css"

export const metadata: Metadata = {
  title: "サロン予約管理",
  description: "サロン向け予約・顧客管理",
  robots: { index: false, follow: false },
}

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode
}>) {
  return (
    <html lang="ja">
      <body>
        <HistoryGuard />
        {children}
      </body>
    </html>
  )
}
