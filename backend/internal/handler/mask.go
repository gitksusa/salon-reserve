package handler

import "strings"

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
