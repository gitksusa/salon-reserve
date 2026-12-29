export const VALID_MOODS = ['cream', 'russet', 'dark'] as const

export function resolveMood(
  apiMood: string | null,
  moodParam: string | undefined,
  demoMode: boolean,
): string | undefined {
  const fromParam =
    demoMode && moodParam && (VALID_MOODS as readonly string[]).includes(moodParam)
      ? moodParam
      : undefined
  return fromParam === 'cream' ? undefined : (fromParam ?? (apiMood ?? undefined))
}

export function moodToClass(mood: string | undefined): string {
  return mood && mood !== 'cream' ? `mood-${mood}` : ''
}
