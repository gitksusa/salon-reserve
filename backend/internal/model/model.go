package model

import "time"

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
