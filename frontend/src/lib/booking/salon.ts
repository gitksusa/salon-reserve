import type { PublicTenantResponse } from '@/lib/server/fetch-public-salon'

// What the booking page needs to know about the salon. It can change while the page is open.
export type BookingSalon = {
  phone: string | undefined
  isStaffSelectionEnabled: boolean
  maxActiveReservations: number
  staff: PublicTenantResponse['staff']
  menus: PublicTenantResponse['menus']
}

export type MenuInfo = BookingSalon['menus'][number]

export function toBookingSalon(api: PublicTenantResponse): BookingSalon {
  return {
    phone: api.tenant.phoneNumber ?? undefined,
    isStaffSelectionEnabled: api.booking.isStaffSelectionEnabled,
    maxActiveReservations: api.booking.maxActiveReservations,
    staff: api.staff,
    menus: api.menus,
  }
}

export const NO_NOMINATION = 'none'

// NO_NOMINATION, the ID of a staff member, or null while the customer has to choose
export type StaffChoice = string | null

// pickStaff never turns a nomination into NO_NOMINATION: that is for the customer to decide.
export function pickStaff(choice: StaffChoice, salon: BookingSalon): StaffChoice {
  if (choice === null || choice === NO_NOMINATION) return choice
  return salon.isStaffSelectionEnabled && salon.staff.some((s) => s.id === choice) ? choice : null
}

export function sumMenus(menus: MenuInfo[]): { totalMinutes: number; totalPrice: number } {
  return {
    totalMinutes: menus.reduce((sum, m) => sum + m.durationMinutes, 0),
    totalPrice: menus.reduce((sum, m) => sum + m.price, 0),
  }
}
