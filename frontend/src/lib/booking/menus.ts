export const MAX_MENUS = 10

// URLのメニューIDから、店舗にあるものだけを重複なしで取り出す（最大10件）
export function pickMenuIds(ids: string[], menus: { id: string }[]): string[] {
  return [...new Set(ids)].filter((id) => menus.some((m) => m.id === id)).slice(0, MAX_MENUS)
}
