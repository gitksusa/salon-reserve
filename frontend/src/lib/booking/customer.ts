// Values as typed by the customer
export type CustomerForm = {
  sei: string
  mei: string
  phone: string
  email: string
  contactMethod: '' | 'email' | 'phone'
  visitType: '' | 'first' | 'repeat'
  requestNote: string
}

export type CustomerField = keyof CustomerForm

// Values as shown on the confirmation screen and sent to the API
export type NormalizedCustomerInput = CustomerForm & {
  contactMethod: 'email' | 'phone'
  visitType: 'first' | 'repeat'
}

export type CustomerErrors = Partial<Record<CustomerField, string>>

export const EMPTY_CUSTOMER_FORM: CustomerForm = {
  sei: '',
  mei: '',
  phone: '',
  email: '',
  contactMethod: '',
  visitType: '',
  requestNote: '',
}

// In the order they appear on the screen
export const CUSTOMER_FIELDS = [
  'sei',
  'mei',
  'phone',
  'email',
  'contactMethod',
  'visitType',
  'requestNote',
] as const satisfies readonly CustomerField[]

export const MAX_NOTE_LENGTH = 500

const REQUIRED = '入力してください。'

export const FIELD_MESSAGES: Record<CustomerField, string> = {
  sei: 'カタカナで、30文字以内で入力してください。',
  mei: 'カタカナで、30文字以内で入力してください。',
  phone: '電話番号は、0から始まる10桁か11桁の数字で入力してください。',
  email: 'メールアドレスの形を確認してください。',
  contactMethod: '選んでください。',
  visitType: '選んでください。',
  requestNote: '500文字以内で入力してください。',
}

const API_FIELDS: Record<string, CustomerField> = {
  lastNameKana: 'sei',
  firstNameKana: 'mei',
  phone: 'phone',
  email: 'email',
  contactMethod: 'contactMethod',
  visitType: 'visitType',
  requestNote: 'requestNote',
}

// formFields turns the field names of an API error into form fields. It returns
// null when the customer cannot fix all of them on the form.
export function formFields(apiFields: string[]): CustomerField[] | null {
  const fields = apiFields.map((f) => API_FIELDS[f])
  return fields.length > 0 && fields.every((f) => f !== undefined) ? fields : null
}

export function noteLength(note: string): number {
  return Array.from(note.trim()).length
}

export function normalizeKana(s: string): string {
  // half-width kana to full-width, then hiragana to katakana
  return s
    .trim()
    .normalize('NFKC')
    .replace(/[ぁ-ゖ]/g, (c) => String.fromCharCode(c.charCodeAt(0) + 0x60))
}

export function normalizePhone(s: string): string {
  return s.normalize('NFKC').replace(/[\s()\-‐‑‒–—―−ー]/g, '')
}

export function isValidKana(s: string): boolean {
  return /^[ァ-ヶー]{1,30}$/.test(s)
}

export function isValidPhone(s: string): boolean {
  return /^0[0-9]{9,10}$/.test(s)
}

export function isValidEmail(s: string): boolean {
  return s.length <= 254 && /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(s)
}

// The same rules as the API (backend/internal/handler/public.go)
export function validateCustomer(form: CustomerForm): {
  normalized: NormalizedCustomerInput | null
  errors: CustomerErrors
} {
  const { contactMethod, visitType } = form
  const sei = normalizeKana(form.sei)
  const mei = normalizeKana(form.mei)
  const phone = normalizePhone(form.phone)
  const email = form.email.trim()

  const errors: CustomerErrors = {}
  const check = (field: CustomerField, value: string, ok: boolean) => {
    if (value === '') errors[field] = REQUIRED
    else if (!ok) errors[field] = FIELD_MESSAGES[field]
  }

  check('sei', sei, isValidKana(sei))
  check('mei', mei, isValidKana(mei))
  check('phone', form.phone.trim(), isValidPhone(phone))
  check('email', email, isValidEmail(email))
  if (contactMethod === '') errors.contactMethod = FIELD_MESSAGES.contactMethod
  if (visitType === '') errors.visitType = FIELD_MESSAGES.visitType
  if (noteLength(form.requestNote) > MAX_NOTE_LENGTH) errors.requestNote = FIELD_MESSAGES.requestNote

  if (contactMethod === '' || visitType === '' || Object.keys(errors).length > 0) {
    return { normalized: null, errors }
  }
  return {
    normalized: {
      sei,
      mei,
      phone,
      email,
      contactMethod,
      visitType,
      requestNote: form.requestNote.trim(),
    },
    errors,
  }
}
