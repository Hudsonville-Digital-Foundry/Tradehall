package monitoring

import (
	"fmt"
	"strconv"
	"strings"
)

var weekdays = []string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}

// describeCron puts the common five-field UTC expressions into words, and returns others as they
// are.
func describeCron(expression string) string {
	fields := strings.Fields(expression)
	if len(fields) != 5 {
		return expression
	}
	minute, hour, day, month, weekday := fields[0], fields[1], fields[2], fields[3], fields[4]
	if day != "*" || month != "*" {
		return expression
	}

	if hour == "*" && weekday == "*" {
		switch {
		case minute == "*":
			return "Every minute"
		case strings.HasPrefix(minute, "*/"):
			return fmt.Sprintf("Every %s minutes", strings.TrimPrefix(minute, "*/"))
		case number(minute):
			return fmt.Sprintf("Hourly at :%02s", minute)
		}
		return expression
	}
	if !number(minute) || !number(hour) {
		return expression
	}
	at := fmt.Sprintf("%02s:%02s UTC", hour, minute)
	if weekday == "*" {
		return "Daily at " + at
	}
	if n, err := strconv.Atoi(weekday); err == nil && n >= 0 && n < 7 {
		return fmt.Sprintf("%ss at %s", weekdays[n], at)
	}

	return expression
}

func number(field string) bool {
	_, err := strconv.Atoi(field)

	return err == nil
}
