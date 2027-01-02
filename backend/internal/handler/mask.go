package handler

import (
	"regexp"
	"strings"

	"github.com/gitksusa/salon-reserve/backend/internal/model"
)

// Phone numbers and email addresses inside a text, also in full-width characters
var (
	phoneInTextRe = regexp.MustCompile(`(?:[+＋][8８][1１]|[0０])(?:[\s　()（）\-‐‑‒–—―−ー]*[0-9０-９]){9,10}`)
	emailInTextRe = regexp.MustCompile(`[A-Za-z0-9Ａ-Ｚａ-ｚ０-９._%+\-]+[@＠][A-Za-z0-9Ａ-Ｚａ-ｚ０-９.．\-]+`)
)

// maskPhone keeps the first 3 and the last 2 digits: "09012345678" → "090******78".
func maskPhone(phone string) string {
	if len(phone) <= 5 {
		return strings.Repeat("*", len(phone))
	}
	return phone[:3] + strings.Repeat("*", len(phone)-5) + phone[len(phone)-2:]
}

// maskEmail keeps the first character and the domain: "hanako@example.com" → "h***@example.com".
func maskEmail(email string) string {
	at := strings.LastIndex(email, "@")
	if at < 1 {
		return "***"
	}
	return string([]rune(email)[:1]) + "***" + email[at:]
}

// maskInPlace hides the phone number and the email address, when there are any.
func maskInPlace(phone, email *string) {
	if phone != nil {
		*phone = maskPhone(*phone)
	}
	if email != nil {
		*email = maskEmail(*email)
	}
}

// maskNote hides the phone numbers and the email addresses that a customer wrote
// into a text. Other ways to write them stay, so it is not a full protection.
func maskNote(note *string) {
	if note != nil {
		*note = emailInTextRe.ReplaceAllString(phoneInTextRe.ReplaceAllString(*note, "***"), "***")
	}
}

func maskReservation(r *model.AdminReservation) {
	maskInPlace(r.Phone, r.Email)
	maskNote(r.RequestNote)
	for i := range r.CounselingNotes {
		maskNote(&r.CounselingNotes[i].Note)
	}
	maskNote(r.CustomerNote)
}
