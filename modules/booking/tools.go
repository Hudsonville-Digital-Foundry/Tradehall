package booking

import (
	"context"
	"errors"
	"slices"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"tradehall/core/tools"
)

func allTools() []tools.Tool {
	id := map[string]any{"type": "integer"}

	return []tools.Tool{
		{
			Name: "booking_list", Module: "booking", Title: "List bookings",
			Description: "Upcoming bookings from the public booking page, soonest first, with who booked, their notes, " +
				"and lead_id. Times are UTC.",
			Schema:     map[string]any{"type": "object", "properties": map[string]any{}},
			Permission: viewAppointments, Effect: tools.Read, Run: listTool,
		},
		{
			Name: "booking_list_open_times", Module: "booking", Title: "List open booking times",
			Description: "The times a service can still be booked, by day, in UTC, with the business's time zone. " +
				"Blocked dates and busy times on connected calendars are already left out. " +
				"Share the booking page link rather than booking for someone.",
			Schema:     map[string]any{"type": "object", "properties": map[string]any{"service_id": id}},
			Permission: viewAppointments, Effect: tools.Read, Run: openTimesTool,
		},
		{
			Name: "booking_cancel", Module: "booking", Title: "Cancel a booking",
			Description: "Cancel an upcoming booking. The person who booked is emailed. Confirm with the user first.",
			Schema:      map[string]any{"type": "object", "properties": map[string]any{"appointment_id": id}, "required": []string{"appointment_id"}},
			Permission:  manageBooking, Effect: tools.Write, Run: cancelTool,
		},
		{
			Name: "booking_list_calendars", Module: "booking", Title: "List connected calendars and blocked dates",
			Description: "The calendars whose busy times the booking page keeps free (whose they are, where they're from, " +
				"when each was last read, and any error), and the whole days nobody can book. Secret addresses aren't shown.",
			Schema:     map[string]any{"type": "object", "properties": map[string]any{}},
			Permission: manageBooking, Effect: tools.Read, Run: listCalendarsTool,
		},
		{
			Name: "booking_add_calendar", Module: "booking", Title: "Connect a calendar",
			Description: "Connect one of the user's own calendars by its secret iCal address (Google: Settings › Secret address in iCal " +
				"format; Outlook: a published calendar's ICS link), so its busy times stay off the booking page. The calendar is read " +
				"at once; a bad address returns an error that says what to fix. It's saved as the calling user's.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"url":  map[string]any{"type": "string", "description": "The secret https:// or webcal:// address."},
				"name": map[string]any{"type": "string", "description": "Optional, such as Personal or Work."},
			}, "required": []string{"url"}},
			Permission: manageBooking, Effect: tools.Write, Run: addCalendarTool,
		},
		{
			Name: "booking_sync_calendars", Module: "booking", Title: "Read connected calendars now",
			Description: "Read every connected calendar's busy times now instead of waiting for the 15-minute refresh.",
			Schema:      map[string]any{"type": "object", "properties": map[string]any{}},
			Permission:  manageBooking, Effect: tools.Write, Run: syncCalendarsTool,
		},
		{
			Name: "booking_block_dates", Module: "booking", Title: "Block whole days from booking",
			Description: "Add days nobody can book, such as holidays or vacation, in the business's time zone. " +
				"Existing bookings on those days stay.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"dates": map[string]any{"type": "array", "items": map[string]any{"type": "object", "properties": map[string]any{
					"date":  map[string]any{"type": "string", "description": "YYYY-MM-DD"},
					"label": map[string]any{"type": "string", "description": "Optional, such as Christmas."},
				}, "required": []string{"date"}}},
			}, "required": []string{"dates"}},
			Permission: manageBooking, Effect: tools.Write, Run: blockDatesTool,
		},
		{
			Name: "booking_unblock_dates", Module: "booking", Title: "Open blocked days again",
			Description: "Remove days from the blocked list so they can be booked again.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"dates": map[string]any{"type": "array", "items": map[string]any{"type": "string", "description": "YYYY-MM-DD"}},
			}, "required": []string{"dates"}},
			Permission: manageBooking, Effect: tools.Write, Run: unblockDatesTool,
		},
	}
}

func listCalendarsTool(ctx context.Context, _ tools.Invocation) (any, error) {
	calendars, err := listCalendars(ctx)
	if err != nil {
		return nil, err
	}
	options, err := CurrentOptions(ctx)
	if err != nil {
		return nil, err
	}

	return map[string]any{"calendars": calendars, "blocked_dates": options.BlockedDates, "timezone": options.Timezone}, nil
}

type addCalendarRequest struct {
	URL  string `json:"url"`
	Name string `json:"name"`
}

func addCalendarTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[addCalendarRequest](call)
	if err != nil {
		return nil, err
	}
	if call.User == nil {
		return nil, &tools.Error{Kind: tools.KindFailed, Message: "A calendar has to belong to a signed-in person."}
	}
	calendar, err := AddCalendar(ctx, call.User.ID, input.Name, input.URL)
	if bad := (*BadAddress)(nil); errors.As(err, &bad) {
		return nil, &tools.Error{Kind: tools.KindFailed, Message: bad.Message}
	} else if err != nil {
		return nil, err
	}

	return map[string]any{"calendar": calendar}, nil
}

func syncCalendarsTool(ctx context.Context, _ tools.Invocation) (any, error) {
	read, failed, err := SyncCalendars(ctx)
	if err != nil {
		return nil, err
	}
	calendars, err := listCalendars(ctx)
	if err != nil {
		return nil, err
	}

	return map[string]any{"read": read, "failed": failed, "calendars": calendars}, nil
}

type blockDatesRequest struct {
	Dates []BlockedDate `json:"dates"`
}

func blockDatesTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[blockDatesRequest](call)
	if err != nil {
		return nil, err
	}
	options, err := CurrentOptions(ctx)
	if err != nil {
		return nil, err
	}
	kept := slices.DeleteFunc(slices.Clone(options.BlockedDates), func(b BlockedDate) bool {
		return slices.ContainsFunc(input.Dates, func(n BlockedDate) bool { return strings.TrimSpace(n.Date) == b.Date })
	})

	return saveBlockedDates(ctx, options, append(kept, input.Dates...))
}

type unblockDatesRequest struct {
	Dates []string `json:"dates"`
}

func unblockDatesTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[unblockDatesRequest](call)
	if err != nil {
		return nil, err
	}
	options, err := CurrentOptions(ctx)
	if err != nil {
		return nil, err
	}
	kept := slices.DeleteFunc(slices.Clone(options.BlockedDates), func(b BlockedDate) bool {
		return slices.Contains(input.Dates, b.Date)
	})

	return saveBlockedDates(ctx, options, kept)
}

func saveBlockedDates(ctx context.Context, options Options, dates []BlockedDate) (any, error) {
	cleaned, err := cleanBlockedDates(dates)
	if err != nil {
		return nil, &tools.Error{Kind: tools.KindFailed, Message: err.Error()}
	}
	options.BlockedDates = cleaned
	if err := SaveOptions(ctx, options); err != nil {
		return nil, err
	}

	return map[string]any{"blocked_dates": cleaned, "timezone": options.Timezone}, nil
}

func listTool(ctx context.Context, _ tools.Invocation) (any, error) {
	upcoming, err := model.Query[Appointment]().With("service").WhereEq("status", Booked).
		Where("starts_at", ">", date.Now(ctx)).OrderBy("starts_at").Limit(100).Get(ctx)
	if err != nil {
		return nil, err
	}

	return map[string]any{"appointments": upcoming}, nil
}

type openTimesRequest struct {
	ServiceID *int64 `json:"service_id"`
}

func openTimesTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[openTimesRequest](call)
	if err != nil {
		return nil, err
	}
	query := model.Query[Service]().WhereEq("active", true).OrderBy("id")
	if input.ServiceID != nil {
		query = query.WhereEq("id", *input.ServiceID)
	}
	service, err := query.First(ctx)
	if db.IsNotFound(err) {
		return nil, tools.NotFound("service")
	} else if err != nil {
		return nil, err
	}
	options, err := CurrentOptions(ctx)
	if err != nil {
		return nil, err
	}
	days, err := Slots(ctx, options, service, 0)
	if err != nil {
		return nil, err
	}

	return map[string]any{"service": service, "timezone": options.Timezone, "enabled": options.Enabled, "days": days}, nil
}

type cancelRequest struct {
	AppointmentID int64 `json:"appointment_id"`
}

func cancelTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[cancelRequest](call)
	if err != nil {
		return nil, err
	}
	appointment, err := model.Find[Appointment](ctx, input.AppointmentID)
	if db.IsNotFound(err) {
		return nil, tools.NotFound("appointment")
	} else if err != nil {
		return nil, err
	}
	if err := Cancel(ctx, &appointment, true); errors.Is(err, ErrClosed) {
		return nil, &tools.Error{Kind: tools.KindFailed, Message: "Only an upcoming booking can be cancelled."}
	} else if err != nil {
		return nil, err
	}

	return map[string]any{"appointment": appointment}, nil
}
