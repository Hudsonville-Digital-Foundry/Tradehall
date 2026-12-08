package booking

// timezones are the zones offered in Settings > Booking: the US and Canada first, then a few
// others. Any IANA name works in the stored setting.
var timezones = []string{
	"America/New_York", "America/Detroit", "America/Indiana/Indianapolis", "America/Chicago", "America/Denver",
	"America/Phoenix", "America/Los_Angeles", "America/Anchorage", "Pacific/Honolulu", "America/Halifax",
	"America/Toronto", "America/Winnipeg", "America/Edmonton", "America/Vancouver",
	"Europe/London", "Europe/Dublin", "Europe/Paris", "Europe/Berlin", "Australia/Sydney", "UTC",
}
