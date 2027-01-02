const WEEKDAY_JA = ['日', '月', '火', '水', '木', '金', '土']

// YYYY-MM-DD + n days → YYYY-MM-DD (UTC arithmetic, no browser timezone)
export function addDays(dateStr: string, n: number): string {
  const d = new Date(dateStr + 'T00:00:00Z')
  d.setUTCDate(d.getUTCDate() + n)
  return d.toISOString().slice(0, 10)
}

// weekdayFromDate computes the weekday (0=Sunday) from a YYYY-MM-DD string using UTC.
// A YYYY-MM-DD calendar date is unambiguous—no timezone conversion needed.
export function weekdayFromDate(dateStr: string): number {
  return new Date(dateStr + 'T00:00:00Z').getUTCDay()
}

// formatJaDate formats a date as "1月7日（木）"
export function formatJaDate(dateStr: string, weekday: number): string {
  const parts = dateStr.split('-')
  const m = parseInt(parts[1] ?? '1', 10)
  const d = parseInt(parts[2] ?? '1', 10)
  return `${m}月${d}日（${WEEKDAY_JA[weekday] ?? ''}）`
}

// formatJaYearDate formats a date as "2027年1月5日（火）"
export function formatJaYearDate(dateStr: string, weekday: number): string {
  const parts = dateStr.split('-')
  const y = parseInt(parts[0] ?? '0', 10)
  const m = parseInt(parts[1] ?? '1', 10)
  const d = parseInt(parts[2] ?? '1', 10)
  return `${y}年${m}月${d}日（${WEEKDAY_JA[weekday] ?? ''}）`
}

// formatCounselingDate formats a date as "2027/1/7"
export function formatCounselingDate(dateStr: string): string {
  return dateStr.split('-').map(Number).join('/')
}

// formatTimeRange returns "10:00〜11:00"
export function formatTimeRange(startTime: string, durationMinutes: number): string {
  const timeParts = startTime.split(':')
  const h = parseInt(timeParts[0] ?? '0', 10)
  const m = parseInt(timeParts[1] ?? '0', 10)
  const endMins = h * 60 + m + durationMinutes
  const eh = Math.floor(endMins / 60)
  const em = endMins % 60
  return `${startTime}〜${String(eh).padStart(2, '0')}:${String(em).padStart(2, '0')}`
}
