package model

import "time"

type AvailabilitySettings struct {
	TenantID       string
	OpenMinutes    int
	CloseMinutes   int
	ClosedWeekdays []int
	CutoffHours    int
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
	OpenTime       string `json:"openTime"`
	CloseTime      string `json:"closeTime"`
	ClosedWeekdays []int  `json:"closedWeekdays"`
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
	TenantID       string
	MenuIDs        []string
	StartAt        time.Time
	TotalMinutes   int    // from client, comparison only
	TotalPrice     int    // from client, comparison only
	NameKana       string // "セイ メイ" combined
	Phone          string // normalized digits only
	Email          string
	ContactMethod  string
	VisitType      string
	RequestNote    *string
	IdempotencyKey string
}

// AdminMenu is returned by the admin menu API.
type AdminMenu struct {
	ID              string  `json:"id"`
	Name            string  `json:"name"`
	Description     *string `json:"description"`
	Price           int     `json:"price"`
	DurationMinutes int     `json:"durationMinutes"`
	IsActive        bool    `json:"isActive"`
}

// MenuInput holds validated inputs for menu create and update.
type MenuInput struct {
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
	Name            string `json:"name"`
	Price           int    `json:"price"`
	DurationMinutes int    `json:"durationMinutes"`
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
}

// ReservationInfo is the reservation data returned in the API response.
type ReservationInfo struct {
	Date         string            `json:"date"`
	StartTime    string            `json:"startTime"`
	EndTime      string            `json:"endTime"`
	StaffName    string            `json:"staffName"`
	Menus        []ReservationItem `json:"menus"`
	TotalMinutes int               `json:"totalMinutes"`
	TotalPrice   int               `json:"totalPrice"`
}
