import { Shippori_Mincho, Dancing_Script, Prata } from 'next/font/google'

export const mincho = Shippori_Mincho({
  subsets: ['latin'],
  weight: ['400', '500'],
  variable: '--font-mincho',
  display: 'swap',
})

export const dancing = Dancing_Script({
  subsets: ['latin'],
  weight: ['400'],
  variable: '--font-dancing',
  display: 'swap',
})

export const prata = Prata({
  subsets: ['latin'],
  weight: ['400'],
  variable: '--font-prata',
  display: 'swap',
})

export function fontVariables(): string {
  return `${mincho.variable} ${dancing.variable} ${prata.variable}`
}
