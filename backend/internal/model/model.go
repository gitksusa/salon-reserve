package model

import "time"

type AvailabilitySettings struct {
	TenantID                string
	OpenMinutes             int
	CloseMinutes            int
	ClosedWeekdays          []int
	CutoffHours             int
	IsStaffSelectionEnabled bool
}

type MenuAvail struct {
	Price           int
	DurationMinutes int
}

type ReservationBusy struct {
	StaffID string
	StartAt time.Time
	EndAt   time.Time
}

type AvailabilityResponse struct {
	From         string     `json:"from"`
	TotalMinutes int        `json:"totalMinutes"`
	TotalPrice   int        `json:"totalPrice"`
	Days         []AvailDay `json:"days"`
}

type AvailDay struct {
	Date    string      `json:"date"`
	Weekday int         `json:"weekday"`
	Slots   []AvailSlot `json:"slots"`
}

type AvailSlot struct {
	Time   string `json:"time"`
	Status string `json:"status"`
}

type User struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	Password  string    `json:"-"`
	Enabled   bool      `json:"enabled"`
	CreatedAt time.Time `json:"createdAt"`
}

type Tenant struct {
	ID   string `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
}

type TenantMembership struct {
	ID   string `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
	Role string `json:"role"`
}

type PublicTenant struct {
	Tenant  PublicTenantInfo  `json:"tenant"`
	Site    PublicSiteInfo    `json:"site"`
	Booking PublicBookingInfo `json:"booking"`
	Staff   []PublicStaff     `json:"staff"`
	Menus   []PublicMenu      `json:"menus"`
}

type PublicTenantInfo struct {
	Slug        string  `json:"slug"`
	Name        string  `json:"name"`
	PhoneNumber *string `json:"phoneNumber"`
}

type PublicSiteInfo struct {
	TemplateType string  `json:"templateType"`
	Mood         *string `json:"mood"`
}

type PublicBookingInfo struct {
	OpenTime                string `json:"openTime"`
	CloseTime               string `json:"closeTime"`
	ClosedWeekdays          []int  `json:"closedWeekdays"`
	IsStaffSelectionEnabled bool   `json:"isStaffSelectionEnabled"`
	MaxActiveReservations   int    `json:"maxActiveReservations"`
}

type PublicStaff struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Profile *string `json:"profile"`
}

type PublicMenu struct {
	ID              string  `json:"id"`
	Name            string  `json:"name"`
	Description     *string `json:"description"`
	Price           int     `json:"price"`
	DurationMinutes int     `json:"durationMinutes"`
}

// MenuRow is returned by the shared menu query used by both availability and reservation.
type MenuRow struct {
	ID              string
	Name            string
	Price           int
	DurationMinutes int
}

// CreateReservationInput carries all validated inputs for reservation creation.
type CreateReservationInput struct {
	TenantID         string
	MenuIDs          []string
	StartAt          time.Time
	TotalMinutes     int    // from client, comparison only
	TotalPrice       int    // from client, comparison only
	NameKana         string // "セイ メイ" combined
	Phone            string // normalized digits only
	Email            string
	ContactMethod    string
	VisitType        string
	RequestNote      *string
	IdempotencyKey   string
	NominatedStaffID string // empty means no nomination
}

// AdminMenu is returned by the admin menu API.
type AdminMenu struct {
	ID              string  `json:"id"`
	Name            string  `json:"name"`
	Description     *string `json:"description"`
	Price           int     `json:"price"`
	DurationMinutes int     `json:"durationMinutes"`
	IsActive        bool    `json:"isActive"`
	UpdatedAt       string  `json:"updatedAt"`
}

// MenuInput holds validated inputs for menu create and update.
type MenuInput struct {
	UpdatedAt       string // of the menu that was opened, only for an update
	Name            string
	Description     *string
	Price           int
	DurationMinutes int
	IsActive        bool
}

// ReservationItem is a single menu item in the reservation response.
type ReservationItem struct {
	Name            string `json:"name"`
	Price           int    `json:"price"`
	DurationMinutes int    `json:"durationMinutes"`
}

// AdminReservationItem is a menu item returned in the admin reservation API.
type AdminReservationItem struct {
	MenuID          *string `json:"menuId"`
	Name            string  `json:"name"`
	Price           int     `json:"price"`
	DurationMinutes int     `json:"durationMinutes"`
}

// AdminReservation is a reservation returned in the admin reservation API.
type AdminReservation struct {
	ID                string                 `json:"id"`
	Kind              string                 `json:"kind"`
	Source            string                 `json:"source"`
	Status            string                 `json:"status"`
	Version           int                    `json:"version"`
	Date              string                 `json:"date"`
	StartTime         string                 `json:"startTime"`
	EndTime           string                 `json:"endTime"`
	StaffID           string                 `json:"staffId"`
	StaffName         string                 `json:"staffName"`
	IsNominated       bool                   `json:"isNominated"`
	NameKana          *string                `json:"nameKana"`
	Phone             *string                `json:"phone"`
	Email             *string                `json:"email"`
	ContactMethod     *string                `json:"contactMethod"`
	VisitType         *string                `json:"visitType"`
	RequestNote       *string                `json:"requestNote"`
	Menus             []AdminReservationItem `json:"menus"`
	TotalPrice        int                    `json:"totalPrice"`
	CreatedAt         string                 `json:"createdAt"`
	CustomerID        *string                `json:"customerId"`
	TreatmentRecordID *string                `json:"treatmentRecordId"`
	CounselingNotes   []CounselingNoteEntry  `json:"counselingNotes"`
	CustomerNote      *string                `json:"customerNote"`
	LastVisitedOn     *string                `json:"lastVisitedOn"`
	// nil when no draft, when not confirmed, or when kind is block
	Draft *AdminReservationDraft `json:"draft"`
}

// CounselingNoteEntry is a counseling note of a customer. VisitedOn is nil for the one that
// is not from a visit.
type CounselingNoteEntry struct {
	Note      string  `json:"note"`
	VisitedOn *string `json:"visitedOn"`
}

// AdminScheduleStaff is a row of the schedule.
type AdminScheduleStaff struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// AdminSchedule has the reservations of some days, and what is needed to draw them.
type AdminSchedule struct {
	Now            string               `json:"now"`
	Today          string               `json:"today"`
	From           string               `json:"from"`
	Days           int                  `json:"days"`
	OpenTime       string               `json:"openTime"`
	CloseTime      string               `json:"closeTime"`
	ClosedWeekdays []int                `json:"closedWeekdays"`
	Staff          []AdminScheduleStaff `json:"staff"`
	Reservations   []AdminReservation   `json:"reservations"`
}

// AdminReservationDraft is a saved draft of a treatment record for a confirmed booking.
type AdminReservationDraft struct {
	TreatmentRecordContent
	StaffName string `json:"staffName"`
}

// ReservationInfo is the reservation data returned in the API response.
type ReservationInfo struct {
	Date         string            `json:"date"`
	StartTime    string            `json:"startTime"`
	EndTime      string            `json:"endTime"`
	StaffName    string            `json:"staffName"`
	IsNominated  bool              `json:"isNominated"`
	Menus        []ReservationItem `json:"menus"`
	TotalMinutes int               `json:"totalMinutes"`
	TotalPrice   int               `json:"totalPrice"`
}

// CustomerSearch says which customers to list. Empty fields are not used.
type CustomerSearch struct {
	NameKana   string // part of the name in katakana, without spaces
	Name       string // the same words, but with hiragana as typed
	Phone      string // digits only
	ExactPhone bool   // compare all digits, not a part of them
	Page       int    // from 1
	Sort       string // one of CustomerSorts
}

// CustomerSorts are by the name in kana, and by the last visit, newest or oldest first.
var CustomerSorts = []string{SortKana, SortVisitedDesc, SortVisitedAsc}

const (
	SortKana        = "kana"
	SortVisitedDesc = "visitedDesc"
	SortVisitedAsc  = "visitedAsc"
)

// KanaRow tells where the customers of one row of the kana table (ア, カ, サ, ...)
// begin in a list sorted by kana.
type KanaRow struct {
	Row        string `json:"row"`
	Page       int    `json:"page"`
	CustomerID string `json:"customerId"`
}

// CustomerSummary is one row in the customer search result.
type CustomerSummary struct {
	ID            string  `json:"id"`
	NameKana      string  `json:"nameKana"`
	Name          *string `json:"name"`
	Phone         *string `json:"phone"`
	LastVisitedOn *string `json:"lastVisitedOn"`
	VisitCount    int     `json:"visitCount"`
}

// CustomerSamePhone is a customer with the same phone number.
type CustomerSamePhone struct {
	ID       string `json:"id"`
	NameKana string `json:"nameKana"`
}

// CustomerInfo is the basic info of one customer.
type CustomerInfo struct {
	ID             string  `json:"id"`
	NameKana       string  `json:"nameKana"`
	Name           *string `json:"name"`
	Phone          *string `json:"phone"`
	Email          *string `json:"email"`
	CounselingNote *string `json:"counselingNote"`
	Note           *string `json:"note"`
	UpdatedAt      string  `json:"updatedAt"`
}

// CustomerDetail is the full response for one customer.
type CustomerDetail struct {
	Customer  CustomerInfo        `json:"customer"`
	SamePhone []CustomerSamePhone `json:"samePhone"`
	Upcoming  []AdminReservation  `json:"upcoming"`
	Records   []TreatmentRecord   `json:"records"`
	Staff     []AdminStaffRef     `json:"staff"`
	Menus     []AdminMenuRef      `json:"menus"`
}

// TreatmentRecord is one treatment record in the customer response.
type TreatmentRecord struct {
	ID             string  `json:"id"`
	VisitedOn      string  `json:"visitedOn"`
	StaffID        string  `json:"staffId"`
	StaffName      string  `json:"staffName"`
	TotalPrice     *int    `json:"totalPrice"`
	Content        *string `json:"content"`
	Note           *string `json:"note"`
	CounselingNote *string `json:"counselingNote"`
	RequestNote    *string `json:"requestNote"`
	ReservationID  *string `json:"reservationId"`
	UpdatedAt      string  `json:"updatedAt"`
	StartTime      *string `json:"startTime"`
	EndTime        *string `json:"endTime"`
	// The reservation's version, which changes together with the record
	ReservationVersion *int                  `json:"reservationVersion"`
	Items              []TreatmentRecordItem `json:"items"`
	// nil when no reservation; otherwise the reserved menu items for comparison
	ReservedItems []ReservedItem `json:"reservedItems"`
	IsItemAdded   bool           `json:"isItemAdded"`
	IsItemChanged bool           `json:"isItemChanged"`
}

// ReservedItem is one menu item from the reservation, used for comparison with the record.
type ReservedItem struct {
	MenuID *string `json:"menuId"`
	Name   string  `json:"name"`
	Price  int     `json:"price"`
}

// TreatmentRecordItem is one item in a treatment record.
type TreatmentRecordItem struct {
	MenuID          *string `json:"menuId"`
	Name            string  `json:"name"`
	Price           int     `json:"price"`
	DurationMinutes *int    `json:"durationMinutes"`
}

// AdminStaffRef is a staff reference used in the admin customer API.
type AdminStaffRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// AdminMenuRef is a menu reference used in the admin customer API.
type AdminMenuRef struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Price           int    `json:"price"`
	DurationMinutes int    `json:"durationMinutes"`
}

// TreatmentRecordContent holds the treatment-record content fields shared by
// the update, complete, and draft endpoints. JSON tags are used for draft storage.
type TreatmentRecordContent struct {
	StaffID        string                     `json:"staffId"`
	TotalPrice     *int                       `json:"totalPrice"`
	Content        *string                    `json:"content"`
	Note           *string                    `json:"note"`
	CounselingNote *string                    `json:"counselingNote"`
	Items          []TreatmentRecordItemInput `json:"items"`
}

// TreatmentRecordInput holds validated inputs for treatment record update.
type TreatmentRecordInput struct {
	UpdatedAt string // what the record had when it was opened
	TreatmentRecordContent
}

// VisitInput holds validated inputs for completing a visit, or for saving its draft.
type VisitInput struct {
	Version        int
	IdempotencyKey string
	TreatmentRecordContent
}

// TreatmentRecordItemInput holds one item in a treatment record update.
type TreatmentRecordItemInput struct {
	MenuID          *string `json:"menuId"`
	Name            string  `json:"name"`
	Price           int     `json:"price"`
	DurationMinutes *int    `json:"durationMinutes"`
}

// CustomerInput holds validated inputs for customer update.
type CustomerInput struct {
	UpdatedAt      string // what the customer had when it was opened
	NameKana       string // combined "セイ メイ"
	Name           *string
	UpdatePhone    bool
	Phone          *string // only meaningful when UpdatePhone is true; nil means clear
	UpdateEmail    bool
	Email          *string // only meaningful when UpdateEmail is true; nil means clear
	CounselingNote *string
	Note           *string
}
