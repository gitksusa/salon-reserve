// Full-width digits become ASCII, commas and spaces around are removed
export function normalizeNumeric(s: string): string {
  return s
    .replace(/[０-９]/g, (c) => String.fromCharCode(c.charCodeAt(0) - 0xfee0))
    .replace(/,|，/g, '')
    .trim()
}

// Digits only: Number() alone would also accept "1e3" and "0x10"
export function isIntegerBetween(s: string, min: number, max: number): boolean {
  return /^[0-9]+$/.test(s) && Number(s) >= min && Number(s) <= max
}
