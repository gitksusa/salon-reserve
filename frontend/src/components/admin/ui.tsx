'use client'

import { ReactNode, Ref, useEffect, useImperativeHandle, useRef } from 'react'

// A list whose rows are divided by thin lines
export const LIST = 'divide-y divide-gray-200 border-y border-gray-200'

// The part on the right of a list. It stays in view and scrolls by itself. The padding
// keeps focus rings visible.
export const PANEL = 'lg:sticky lg:top-6 lg:max-h-[calc(100vh-3rem)] lg:overflow-y-auto lg:p-1 lg:-m-1'

export const inputStyle =
  'w-full border border-gray-300 rounded px-3 py-2 text-base focus:outline-none focus:ring-2 focus:ring-blue-400'

type PrimaryButtonProps = React.ButtonHTMLAttributes<HTMLButtonElement> & {
  ref?: Ref<HTMLButtonElement>
  children: ReactNode
}

export function PrimaryButton({ children, className = '', ...props }: PrimaryButtonProps) {
  return (
    <button
      {...props}
      className={`min-h-[44px] bg-blue-600 hover:bg-blue-700 disabled:opacity-50 text-white text-sm font-medium px-5 rounded transition-colors ${className}`}
    >
      {children}
    </button>
  )
}

const TONE_CLASSES = {
  neutral: 'border-gray-300 text-gray-700 hover:bg-gray-50',
  success: 'border-green-600 text-green-700 hover:bg-green-50',
  danger: 'border-red-400 text-red-700 hover:bg-red-50',
}

type SecondaryButtonProps = React.ButtonHTMLAttributes<HTMLButtonElement> & {
  children: ReactNode
  tone?: keyof typeof TONE_CLASSES
}

export function SecondaryButton({ children, tone = 'neutral', className = '', ...props }: SecondaryButtonProps) {
  return (
    <button
      {...props}
      className={`min-h-[44px] border bg-white disabled:opacity-50 text-sm font-medium px-5 rounded transition-colors ${TONE_CLASSES[tone]} ${className}`}
    >
      {children}
    </button>
  )
}

type FieldProps = {
  id: string
  label: string
  required?: boolean
  error?: string
  hint?: string
  children: ReactNode
}

export function Field({ id, label, required = false, error, hint, children }: FieldProps) {
  return (
    <div>
      <div className="flex items-center gap-2 mb-1">
        <label htmlFor={id} className="text-sm text-gray-700">
          {label}
        </label>
        <span className="text-xs px-1.5 py-0.5 rounded bg-gray-100 text-gray-500">
          {required ? '必須' : '任意'}
        </span>
      </div>
      {hint && (
        <p id={`${id}-hint`} className="text-xs text-gray-500 mb-1">
          {hint}
        </p>
      )}
      {children}
      {error && (
        <p id={`${id}-error`} className="text-xs text-red-600 mt-1">
          {error}
        </p>
      )}
    </div>
  )
}

// A form shows this message when a save was refused with 401
export const LOGIN_EXPIRED =
  'ログインの期限が切れたため、保存できませんでした。入力した内容は残っています。別のタブでログインし直してから、この画面でもう一度保存してください。'

type ApiErrorMessageProps = {
  message: string
}

export function ApiErrorMessage({ message }: ApiErrorMessageProps) {
  if (!message) return null
  return (
    <div role="alert" className="text-sm text-red-600 bg-red-50 border border-red-200 rounded px-3 py-2">
      <p>{message}</p>
      {message === LOGIN_EXPIRED && (
        <a href="/login" target="_blank" className="min-h-[44px] inline-flex items-center underline">
          別のタブでログインする
        </a>
      )}
    </div>
  )
}

// RowArrow is at the right end of a row that opens something. The row handles the click.
export function RowArrow() {
  return (
    <span aria-hidden className="pointer-events-none absolute right-4 top-3 text-lg leading-6 text-gray-400">
      ›
    </span>
  )
}

// Skeleton is a gray box in the place of something that is still loading.
export function Skeleton({ className }: { className: string }) {
  return <div aria-hidden className={`rounded bg-gray-200 ${className}`} />
}

export type DialogHandle = {
  // Closing gives the focus back to the button that opened the dialog
  close: () => void
}

type DialogProps = {
  ref: Ref<DialogHandle>
  label: string
  submitting: boolean
  onClose: () => void
  children: ReactNode
}

// Dialog opens when it is rendered. It cannot be closed while submitting.
export function Dialog({ ref, label, submitting, onClose, children }: DialogProps) {
  const dialogRef = useRef<HTMLDialogElement>(null)

  useImperativeHandle(ref, () => ({ close: () => dialogRef.current?.close() }), [])

  useEffect(() => {
    dialogRef.current?.showModal()
  }, [])

  return (
    <dialog
      ref={dialogRef}
      aria-label={label}
      className="m-auto w-full max-w-lg rounded-lg shadow-xl p-0 backdrop:bg-black/40"
      onCancel={(e) => {
        if (submitting) e.preventDefault()
      }}
      onClose={onClose}
      // Some browsers close on the second Escape even when "cancel" is prevented
      {...{ closedby: submitting ? 'none' : 'closerequest' }}
    >
      <div className="px-6 py-5">{children}</div>
    </dialog>
  )
}
