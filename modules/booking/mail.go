package booking

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/mail"
	"go.laravel.com/model"
	"go.laravel.com/urls"

	"tradehall/core/branding"
	"tradehall/core/catalog"
	"tradehall/core/signals"
)

// ConfirmationMail goes to the person who booked, with the time as a calendar file.
type ConfirmationMail struct {
	Business  string
	Service   string
	When      string
	Moved     bool
	Cancelled bool
	Reminder  bool
	ManageURL string
	Calendar  string
}

func (m ConfirmationMail) Build() mail.Message {
	subject := fmt.Sprintf("%s booked: %s", m.Service, m.When)
	switch {
	case m.Cancelled:
		subject = fmt.Sprintf("%s cancelled: %s", m.Service, m.When)
	case m.Moved:
		subject = fmt.Sprintf("%s moved to %s", m.Service, m.When)
	case m.Reminder:
		subject = fmt.Sprintf("Reminder: %s %s", m.Service, m.When)
	}
	message := mail.Message{Subject: subject, View: "booking::mail.confirmation", Data: m}
	if m.Calendar != "" {
		message.Attachments = []mail.Attachment{mail.AttachData([]byte(m.Calendar), "invite.ics").WithMime("text/calendar; charset=utf-8")}
	}

	return message
}

// StaffMail tells the business about a booking or cancellation.
type StaffMail struct {
	Service   string
	When      string
	Name      string
	Company   string
	Email     string
	Phone     string
	Notes     string
	Cancelled bool
	Moved     bool
	LeadURL   string
}

func (m StaffMail) Build() mail.Message {
	subject := fmt.Sprintf("New booking: %s, %s", m.Name, m.When)
	switch {
	case m.Cancelled:
		subject = fmt.Sprintf("Cancelled: %s, %s", m.Name, m.When)
	case m.Moved:
		subject = fmt.Sprintf("Moved: %s, now %s", m.Name, m.When)
	}

	return mail.Message{Subject: subject, View: "booking::mail.staff", Data: m}
}

func confirmation(ctx context.Context, appointment Appointment, service Service) (ConfirmationMail, Options, error) {
	options, err := CurrentOptions(ctx)
	if err != nil {
		return ConfirmationMail{}, options, err
	}
	brand, err := branding.Current(ctx)
	if err != nil {
		return ConfirmationMail{}, options, err
	}
	manage := urls.To(ctx, managePath(appointment))
	cancelled := appointment.Status == Cancelled

	return ConfirmationMail{
		Business: brand.Name, Service: service.Name, When: when(appointment.StartsAt, options.Location()),
		Cancelled: cancelled, ManageURL: manage,
		Calendar: calendar(brand.Name, map[bool]string{false: "PUBLISH", true: "CANCEL"}[cancelled], calendarEvent{
			UID: appointmentUID(appointment), Stamp: date.Now(ctx), Start: appointment.StartsAt, End: appointment.EndsAt,
			Summary: service.Name + " with " + brand.Name, Description: "Change or cancel: " + manage, URL: manage, Cancelled: cancelled,
		}),
	}, options, nil
}

func emailBooked(ctx context.Context, e AppointmentBooked) error {
	message, options, err := confirmation(ctx, e.Appointment, e.Service)
	if err != nil {
		return err
	}
	message.Moved = e.Moved != nil
	if err := mail.To(mail.Addr(e.Appointment.Email, e.Appointment.Name)).Queue(ctx, message); err != nil {
		return err
	}

	return emailStaff(ctx, options, e.Appointment, e.Service, false, e.Moved != nil)
}

func emailCancelled(ctx context.Context, e AppointmentCancelled) error {
	message, options, err := confirmation(ctx, e.Appointment, e.Service)
	if err != nil {
		return err
	}
	if err := mail.To(mail.Addr(e.Appointment.Email, e.Appointment.Name)).Queue(ctx, message); err != nil {
		return err
	}
	if e.ByStaff {
		return nil
	}

	return emailStaff(ctx, options, e.Appointment, e.Service, true, false)
}

func emailStaff(ctx context.Context, options Options, appointment Appointment, service Service, cancelled, moved bool) error {
	if options.NotifyEmail == "" {
		return nil
	}
	message := StaffMail{
		Service: service.Name, When: when(appointment.StartsAt, options.Location()), Name: appointment.Name,
		Email: appointment.Email, Cancelled: cancelled, Moved: moved,
		Company: deref(appointment.Company), Phone: deref(appointment.Phone), Notes: deref(appointment.Notes),
	}
	if appointment.LeadID != nil {
		message.LeadURL = urls.To(ctx, fmt.Sprintf("/leads/%d", *appointment.LeadID))
	}

	return mail.To(mail.Addr(options.NotifyEmail, "")).Queue(ctx, message)
}

// Remind emails everyone whose appointment starts within the next day, once.
func Remind(ctx context.Context) (int, error) {
	now := date.Now(ctx)
	due, err := model.Query[Appointment]().With("service").WhereEq("status", Booked).WhereNull("reminded_at").
		Where("starts_at", ">", now).Where("starts_at", "<=", now.Add(24*time.Hour)).Get(ctx)
	if err != nil {
		return 0, err
	}
	for _, appointment := range due {
		// A booking made inside the last day already has its confirmation.
		if appointment.CreatedAt.After(now.Add(-12 * time.Hour)) {
			if err := model.Update(ctx, &appointment, map[string]any{"reminded_at": now}); err != nil {
				return 0, err
			}
			continue
		}
		message, _, err := confirmation(ctx, appointment, *appointment.Service)
		if err != nil {
			return 0, err
		}
		message.Reminder = true
		message.Calendar = ""
		if err := mail.To(mail.Addr(appointment.Email, appointment.Name)).Queue(ctx, message); err != nil {
			return 0, err
		}
		if err := model.Update(ctx, &appointment, map[string]any{"reminded_at": now}); err != nil {
			return 0, err
		}
	}

	return len(due), nil
}

func publishBooked(ctx context.Context, e AppointmentBooked) error {
	key := "booking.appointment_booked"
	if e.Moved != nil {
		key = "booking.appointment_moved"
	}

	return catalog.Publish(ctx, key, nil, map[string]any{"appointment": e.Appointment, "service": e.Service})
}

func publishCancelled(ctx context.Context, e AppointmentCancelled) error {
	return catalog.Publish(ctx, "booking.appointment_cancelled", nil, map[string]any{
		"appointment": e.Appointment, "service": e.Service, "by_staff": e.ByStaff,
	})
}

func signalBooked(ctx context.Context, e AppointmentBooked) error {
	if e.Moved != nil {
		return nil
	}
	options, err := CurrentOptions(ctx)
	if err != nil {
		return err
	}
	summary := fmt.Sprintf("%s booked a %s for %s.", e.Appointment.Name, e.Service.Name, when(e.Appointment.StartsAt, options.Location()))
	if e.Appointment.Notes != nil && *e.Appointment.Notes != "" {
		summary += " They wrote: " + *e.Appointment.Notes
	}

	return signals.Send(ctx, "booking.appointment_booked", nil, summary, map[string]any{
		"appointment_id": e.Appointment.ID, "lead_id": e.Appointment.LeadID,
	})
}

func deref(s *string) string {
	if s == nil {
		return ""
	}

	return *s
}
