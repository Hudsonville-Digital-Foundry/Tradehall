package models

import (
	"fmt"
	"strings"

	"go.laravel.com/sms"
)

// PhoneNumber puts a number in E.164 form. Numbers written without a country code are taken as
// US or Canadian, which is how most contacts' phones are typed in.
func PhoneNumber(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", false
	}
	if strings.HasPrefix(raw, "+") {
		number, err := sms.Normalize(raw)
		return number, err == nil
	}
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, raw)
	switch {
	case len(digits) == 10 && digits[0] >= '2':
		return "+1" + digits, true
	case len(digits) == 11 && digits[0] == '1':
		return "+" + digits, true
	}

	return "", false
}

// FormatPhone writes a North American number as (616) 555-0100 and leaves others as they are.
func FormatPhone(number string) string {
	if len(number) == 12 && strings.HasPrefix(number, "+1") {
		return fmt.Sprintf("(%s) %s-%s", number[2:5], number[5:8], number[8:])
	}

	return number
}
