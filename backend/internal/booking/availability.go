package booking

import (
	"slices"
	"time"

	"github.com/gitksusa/salon-reserve/backend/internal/model"
)

type SlotStatus string

const (
	StatusClosed    SlotStatus = "closed"
	StatusFull      SlotStatus = "full"
	StatusPhone     SlotStatus = "phone"
	StatusFew       SlotStatus = "few"
	StatusAvailable SlotStatus = "available"
)

// Interval is a half-open time interval [Start, End).
type Interval struct {
	Start time.Time
	End   time.Time
}

// slotInterval is the spacing between bookable start times.
const slotInterval = 30 * time.Minute

// maxDaysAhead is how many days from today can be booked.
const maxDaysAhead = 60

// Params holds the inputs needed to judge slots and to build an availability table.
type Params struct {
	Now            time.Time
	From           time.Time // first day of the 7-day window (date only, JST)
	OpenMinutes    int       // minutes from midnight for open time
	CloseMinutes   int       // minutes from midnight for close time
	ClosedWeekdays []int     // 0=Sunday
	CutoffHours    int       // web_cutoff_hours
	TotalMinutes   int       // sum of selected menu durations
	// Busy has one entry per active staff member, even when they have no
	// reservations. The number of entries is the number of active staff.
	Busy map[string][]Interval
}

// DaySlot is a single time slot within a day.
type DaySlot struct {
	Time   string // "HH:MM"
	Status SlotStatus
}

// Day represents one day's availability.
type Day struct {
	Date    string // "YYYY-MM-DD"
	Weekday int    // 0=Sunday
	Slots   []DaySlot
}

var jst = time.FixedZone("Asia/Tokyo", 9*60*60)

// SlotResult judges a single start time. Rules are checked in order and the
// first match wins. p.From is not used.
//
// It does not assume that start came from BuildTable, so a start time outside
// business hours or off the 30-minute grid is also closed.
func SlotResult(p Params, start time.Time) SlotStatus {
	end := start.Add(time.Duration(p.TotalMinutes) * time.Minute)
	day := midnightJST(start)
	openAt := day.Add(time.Duration(p.OpenMinutes) * time.Minute)
	closeAt := day.Add(time.Duration(p.CloseMinutes) * time.Minute)

	switch {
	case slices.Contains(p.ClosedWeekdays, int(day.Weekday())),
		start.Before(openAt),
		end.After(closeAt),
		start.Sub(openAt)%slotInterval != 0,
		!start.After(p.Now),
		day.After(midnightJST(p.Now).AddDate(0, 0, maxDaysAhead)):
		return StatusClosed
	}

	free := countAvailable(start, end, p.Busy)
	switch {
	case free == 0:
		return StatusFull
	case start.Sub(p.Now) < time.Duration(p.CutoffHours)*time.Hour:
		return StatusPhone
	case len(p.Busy) >= 2 && free == 1:
		return StatusFew
	}
	return StatusAvailable
}

// BusyByStaff groups reserved times by active staff member. Reservations of
// staff who are not in staffIDs are ignored.
func BusyByStaff(staffIDs []string, reserved []model.ReservationBusy) map[string][]Interval {
	busy := make(map[string][]Interval, len(staffIDs))
	for _, id := range staffIDs {
		busy[id] = nil
	}
	for _, r := range reserved {
		if _, ok := busy[r.StaffID]; ok {
			busy[r.StaffID] = append(busy[r.StaffID], Interval{Start: r.StartAt, End: r.EndAt})
		}
	}
	return busy
}

// FirstFreeStaff returns the first of staffIDs who is free from start for
// p.TotalMinutes, or false when nobody is.
func FirstFreeStaff(p Params, staffIDs []string, start time.Time) (string, bool) {
	end := start.Add(time.Duration(p.TotalMinutes) * time.Minute)
	for _, id := range staffIDs {
		if !hasOverlap(start, end, p.Busy[id]) {
			return id, true
		}
	}
	return "", false
}

// midnightJST returns 00:00 JST of the day that contains t.
func midnightJST(t time.Time) time.Time {
	y, m, d := t.In(jst).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, jst)
}

// countAvailable returns how many staff have no overlap with [slotStart, slotEnd).
func countAvailable(slotStart, slotEnd time.Time, busy map[string][]Interval) int {
	count := 0
	for _, intervals := range busy {
		if !hasOverlap(slotStart, slotEnd, intervals) {
			count++
		}
	}
	return count
}

// hasOverlap returns true if [slotStart, slotEnd) overlaps any interval in the list.
// Overlap is half-open: [a, b) overlaps [c, d) iff a < d && c < b.
func hasOverlap(slotStart, slotEnd time.Time, intervals []Interval) bool {
	for _, iv := range intervals {
		if slotStart.Before(iv.End) && iv.Start.Before(slotEnd) {
			return true
		}
	}
	return false
}

// BuildTable builds a 7-day availability table starting from p.From.
func BuildTable(p Params) []Day {
	days := make([]Day, 0, 7)
	first := midnightJST(p.From)

	for i := range 7 {
		day := first.AddDate(0, 0, i)
		openAt := day.Add(time.Duration(p.OpenMinutes) * time.Minute)
		closeAt := day.Add(time.Duration(p.CloseMinutes) * time.Minute)

		slots := []DaySlot{}
		for t := openAt; t.Before(closeAt); t = t.Add(slotInterval) {
			slots = append(slots, DaySlot{Time: t.Format("15:04"), Status: SlotResult(p, t)})
		}

		days = append(days, Day{
			Date:    day.Format("2006-01-02"),
			Weekday: int(day.Weekday()),
			Slots:   slots,
		})
	}

	return days
}
