export function formatPrice(yen: number): string {
  return `¥${yen.toLocaleString('ja-JP')}（税込）`
}

export function formatDuration(minutes: number): string {
  return `${minutes}分`
}
