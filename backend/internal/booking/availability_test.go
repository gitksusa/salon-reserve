package booking_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/gitksusa/salon-reserve/backend/internal/booking"
	"github.com/gitksusa/salon-reserve/backend/internal/model"
)

var jst = time.FixedZone("Asia/Tokyo", 9*60*60)

// at parses "YYYY-MM-DD HH:MM" in JST.
func at(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", s, jst)
	if err != nil {
		panic(err)
	}
	return t
}

func span(start, end string) []booking.Interval {
	return []booking.Interval{{Start: at(start), End: at(end)}}
}

// 担当者ごとの埋まっている時間
type busy = map[string][]booking.Interval

// params は、営業10:00〜19:00、日曜定休、締切24時間の店を表す。
func params(now string, minutes int, b busy) booking.Params {
	return booking.Params{
		Now:            at(now),
		OpenMinutes:    10 * 60,
		CloseMinutes:   19 * 60,
		ClosedWeekdays: []int{0},
		CutoffHours:    24,
		TotalMinutes:   minutes,
		Busy:           b,
	}
}

// 1つの枠の判定。ケースを増やすときは、cases に1行足す。
func TestSlotResult(t *testing.T) {
	const wed = "2027-01-06 09:00" // 1/6は水曜

	nobody := busy{}
	two := busy{"A": nil, "B": nil}
	oneBusyToday := busy{"A": span("2027-01-06 13:00", "2027-01-06 14:00")}
	twoBusyToday := busy{"A": span("2027-01-06 13:00", "2027-01-06 14:00"), "B": nil}

	cases := []struct {
		name    string
		now     string // 今の時刻
		start   string // 予約を始める時刻
		minutes int    // 合計の施術時間
		busy    busy
		want    booking.SlotStatus
	}{
		{"締切前", wed, "2027-01-07 10:00", 60, two, booking.StatusAvailable},
		{"締切を過ぎた", wed, "2027-01-06 10:00", 60, two, booking.StatusPhone},
		{"締切ちょうど", "2027-01-06 10:00", "2027-01-07 10:00", 60, two, booking.StatusAvailable},
		{"締切を1分過ぎた", "2027-01-06 10:01", "2027-01-07 10:00", 60, two, booking.StatusPhone},
		{"締切を1分過ぎた日の次の枠", "2027-01-06 10:01", "2027-01-07 10:30", 60, two, booking.StatusAvailable},

		{"ちょうど閉店に終わる", wed, "2027-01-07 18:00", 60, two, booking.StatusAvailable},
		{"閉店を過ぎる", wed, "2027-01-07 18:30", 60, two, booking.StatusClosed},
		{"締切より閉店の判定が先", wed, "2027-01-06 18:30", 60, two, booking.StatusClosed},
		{"150分でちょうど閉店", wed, "2027-01-07 16:30", 150, two, booking.StatusAvailable},
		{"150分で閉店を過ぎる", wed, "2027-01-07 17:00", 150, two, booking.StatusClosed},
		{"45分で閉店前に終わる", wed, "2027-01-07 18:00", 45, two, booking.StatusAvailable},
		{"45分で閉店を過ぎる", wed, "2027-01-07 18:30", 45, two, booking.StatusClosed},

		{"開店前", wed, "2027-01-08 09:30", 60, two, booking.StatusClosed},
		{"深夜", wed, "2027-01-08 03:00", 60, two, booking.StatusClosed},
		{"30分刻みではない", wed, "2027-01-08 10:17", 60, two, booking.StatusClosed},
		{"定休日", wed, "2027-01-10 10:00", 60, two, booking.StatusClosed},
		{"今と同じ時刻", "2027-01-06 12:00", "2027-01-06 12:00", 60, two, booking.StatusClosed},
		{"今の次の枠", "2027-01-06 12:00", "2027-01-06 12:30", 60, two, booking.StatusPhone},
		{"60日先", "2027-01-07 09:00", "2027-03-08 10:00", 60, two, booking.StatusAvailable},
		{"61日先", "2027-01-07 09:00", "2027-03-09 10:00", 60, two, booking.StatusClosed},

		{"担当者が0人", wed, "2027-01-07 10:00", 60, nobody, booking.StatusFull},
		{"満席は電話より先", wed, "2027-01-06 13:00", 60, oneBusyToday, booking.StatusFull},
		{"電話は残りわずかより先", wed, "2027-01-06 13:00", 60, twoBusyToday, booking.StatusPhone},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := booking.SlotResult(params(tc.now, tc.minutes, tc.busy), at(tc.start))
			assert.Equal(t, tc.want, got)
		})
	}
}

// 予約が入っているときの判定。Aは13:00〜14:00、Bは13:30〜14:30が埋まっている。
func TestSlotResult_Busy(t *testing.T) {
	a := span("2027-01-07 13:00", "2027-01-07 14:00")
	b := span("2027-01-07 13:30", "2027-01-07 14:30")

	const (
		full      = booking.StatusFull
		few       = booking.StatusFew
		available = booking.StatusAvailable
	)

	cases := []struct {
		start string
		onlyA booking.SlotStatus // Aだけ埋まり、Bは空き
		both  booking.SlotStatus // AもBも埋まりあり
		solo  booking.SlotStatus // 担当者がAの1人だけ
	}{
		{"12:00", available, available, available},
		{"12:30", few, few, full},
		{"13:00", few, full, full},
		{"13:30", few, full, full},
		{"14:00", available, few, available},
		{"14:30", available, available, available},
	}

	for _, tc := range cases {
		t.Run(tc.start, func(t *testing.T) {
			judge := func(b busy) booking.SlotStatus {
				return booking.SlotResult(params("2027-01-06 09:00", 60, b), at("2027-01-07 "+tc.start))
			}
			assert.Equal(t, tc.onlyA, judge(busy{"A": a, "B": nil}), "Aだけ埋まり")
			assert.Equal(t, tc.both, judge(busy{"A": a, "B": b}), "AもBも埋まりあり")
			assert.Equal(t, tc.solo, judge(busy{"A": a}), "担当者がAの1人だけ")
		})
	}
}

// 表の形。7日分、1日18枠（10:00〜18:30）。
func TestBuildTable(t *testing.T) {
	p := params("2027-01-06 09:00", 60, busy{"A": nil, "B": nil})
	p.From = at("2027-01-07 00:00")

	days := booking.BuildTable(p)

	assert.Len(t, days, 7)
	assert.Equal(t, "2027-01-07", days[0].Date)
	assert.Equal(t, 4, days[0].Weekday) // 木曜
	assert.Len(t, days[0].Slots, 18)
	assert.Equal(t, booking.DaySlot{Time: "10:00", Status: booking.StatusAvailable}, days[0].Slots[0])
	assert.Equal(t, booking.DaySlot{Time: "18:30", Status: booking.StatusClosed}, days[0].Slots[17])

	// 定休日（1/10 日曜）も同じ枠を並べ、すべて受付時間外にする
	assert.Equal(t, 0, days[3].Weekday)
	assert.Len(t, days[3].Slots, 18)
	for _, s := range days[3].Slots {
		assert.Equal(t, booking.StatusClosed, s.Status)
	}
}

func TestBusyByStaffAndFirstFreeStaff(t *testing.T) {
	reserved := []model.ReservationBusy{
		{StaffID: "a", StartAt: at("2027-01-08 10:00"), EndAt: at("2027-01-08 11:00")},
		{StaffID: "left", StartAt: at("2027-01-08 10:00"), EndAt: at("2027-01-08 11:00")},
	}
	staff := []string{"a", "b", "c"}
	p := booking.Params{TotalMinutes: 60, Busy: booking.BusyByStaff(staff, reserved)}

	// Everyone active is listed, and staff who are no longer active are not
	if len(p.Busy) != 3 || len(p.Busy["a"]) != 1 || len(p.Busy["b"]) != 0 {
		t.Fatalf("unexpected busy times: %v", p.Busy)
	}
	for _, tt := range []struct {
		start string
		staff []string
		want  string
	}{
		{"2027-01-08 10:30", staff, "b"},
		{"2027-01-08 11:00", staff, "a"},
		{"2027-01-08 10:30", []string{"a"}, ""},
	} {
		got, ok := booking.FirstFreeStaff(p, tt.staff, at(tt.start))
		if got != tt.want || ok != (tt.want != "") {
			t.Errorf("%s %v: got %q, %v", tt.start, tt.staff, got, ok)
		}
	}
}
