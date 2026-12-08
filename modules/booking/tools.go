package booking

import (
	"context"
	"errors"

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
	}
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
