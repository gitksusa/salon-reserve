'use client'

import { ReactNode, Ref, useEffect, useImperativeHandle, useRef } from 'react'

export const inputStyle =
  'w-full border border-gray-300 rounded px-3 py-2 text-base focus:outline-none focus:ring-2 focus:ring-blue-400'

type PrimaryButtonProps = React.ButtonHTMLAttributes<HTMLButtonElement> & {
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

type SecondaryButtonProps = React.ButtonHTMLAttributes<HTMLButtonElement> & {
  children: ReactNode
}

export function SecondaryButton({ children, className = '', ...props }: SecondaryButtonProps) {
  return (
    <button
      {...props}
      className={`min-h-[44px] border border-gray-300 bg-white hover:bg-gray-50 disabled:opacity-50 text-gray-700 text-sm font-medium px-5 rounded transition-colors ${className}`}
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

type ApiErrorMessageProps = {
  message: string
}

export function ApiErrorMessage({ message }: ApiErrorMessageProps) {
  if (!message) return null
  return (
    <p role="alert" className="text-sm text-red-600 bg-red-50 border border-red-200 rounded px-3 py-2">
      {message}
    </p>
  )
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
