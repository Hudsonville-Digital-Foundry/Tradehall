package notifications

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/urls"

	"tradehall/core"
	"tradehall/core/access"
	"tradehall/core/branding"
	"tradehall/core/models"
	"tradehall/core/notify"
	"tradehall/core/preferences"
	"tradehall/core/signals"
)

const preferenceKey = "notifications"

// Choices are what a person turned on and off under Settings > Notifications.
type Choices struct {
	// Kinds holds the kinds a person changed from their default, on or off.
	Kinds map[string]bool `json:"kinds"`
	// AssignedOnly leaves out notifications about clients the person isn't assigned to.
	AssignedOnly bool `json:"assigned_only"`
}

func choicesOf(ctx context.Context, userID int64) (Choices, error) {
	choices, _, err := preferences.Get[Choices](ctx, userID, preferenceKey)
	if choices.Kinds == nil {
		choices.Kinds = map[string]bool{}
	}

	return choices, err
}

func (c Choices) wants(kind notify.Kind) bool {
	if on, changed := c.Kinds[kind.Key]; changed {
		return on
	}

	return !kind.Quiet
}

// kindsFor are the kinds the person may get, by permission.
func kindsFor(ctx context.Context, user *models.User) ([]notify.Kind, error) {
	kinds := []notify.Kind{}
	for _, kind := range core.RegistryFrom(ctx).Notifications() {
		if kind.Permission != "" {
			allowed, err := user.Can(ctx, kind.Permission)
			if err != nil {
				return nil, err
			}
			if !allowed {
				continue
			}
		}
		kinds = append(kinds, kind)
	}

	return kinds, nil
}

func kindByKey(ctx context.Context, key string) (notify.Kind, bool) {
	for _, kind := range core.RegistryFrom(ctx).Notifications() {
		if kind.Key == key {
			return kind, true
		}
	}

	return notify.Kind{}, false
}

// fromSignal turns a signal into a notification on the page it's about.
func fromSignal(ctx context.Context, signal signals.Signal) error {
	kind, ok := core.RegistryFrom(ctx).Signal(signal.Key)
	if !ok {
		return nil
	}

	title := kind.Label
	if signal.ClientID != nil {
		client, err := model.Find[models.Client](ctx, *signal.ClientID)
		if err != nil && !db.IsNotFound(err) {
			return err
		}
		if err == nil {
			title = client.Name
		}
	}

	return deliver(ctx, notify.Note{
		Kind:     signal.Key,
		Title:    title,
		Body:     signal.Summary,
		Path:     fillPath(kind.Path, signal.Data),
		ClientID: signal.ClientID,
	})
}

// fillPath puts the signal's records into a path such as /tickets/{ticket_id}. A path whose record
// is missing falls back to the dashboard rather than a broken link.
func fillPath(path string, data map[string]any) string {
	if path == "" {
		return "/dashboard"
	}
	for key, value := range data {
		path = strings.ReplaceAll(path, "{"+key+"}", fmt.Sprint(value))
	}
	if strings.Contains(path, "{") {
		return "/dashboard"
	}

	return path
}

func fromNote(ctx context.Context, note notify.Note) error {
	return deliver(ctx, note)
}

// deliver queues the note for every device of everyone who should get it.
func deliver(ctx context.Context, note notify.Note) error {
	kind, ok := kindByKey(ctx, note.Kind)
	if !ok {
		slog.WarnContext(ctx, "notifications: no module lists this kind, so it went nowhere", "kind", note.Kind)
		return nil
	}

	query := model.Query[Device]()
	if len(note.UserIDs) > 0 {
		query = query.WhereIn("user_id", note.UserIDs)
	}
	devices, err := query.OrderBy("id").Get(ctx)
	if err != nil || len(devices) == 0 {
		return err
	}

	decided := map[int64]bool{}
	for _, device := range devices {
		wanted, seen := decided[device.UserID]
		if !seen {
			if wanted, err = wants(ctx, device.UserID, kind, note); err != nil {
				return err
			}
			decided[device.UserID] = wanted
		}
		if !wanted {
			continue
		}
		job := Push{DeviceID: device.ID, Title: note.Title, Body: note.Body, Path: note.Path, Tag: note.Kind + ":" + note.Path}
		if _, err := queue.Dispatch(ctx, job); err != nil {
			return err
		}
	}

	return nil
}

// wants says whether the person should get the note: an active staff member who turned the kind
// on and may see what it's about.
func wants(ctx context.Context, userID int64, kind notify.Kind, note notify.Note) (bool, error) {
	user, err := model.Find[models.User](ctx, userID)
	if db.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !user.IsStaff() || !user.IsActive() || user.IsServiceAccount() {
		return false, nil
	}

	choices, err := choicesOf(ctx, user.ID)
	if err != nil || !choices.wants(kind) {
		return false, err
	}

	if kind.Permission != "" {
		allowed, err := user.Can(ctx, kind.Permission)
		if err != nil || !allowed {
			return false, err
		}
	}
	if note.ClientID == nil {
		return true, nil
	}
	if kind.Permission != "" {
		allowed, err := access.MayUseForClient(ctx, &user, kind.Permission, *note.ClientID)
		if err != nil || !allowed {
			return false, err
		}
	}
	if choices.AssignedOnly {
		assigned, err := models.AssignedClientIDs(ctx, &user)
		if err != nil {
			return false, err
		}
		return slices.Contains(assigned, *note.ClientID), nil
	}

	return true, nil
}

// Push sends one notification to one device.
type Push struct {
	DeviceID int64
	Title    string
	Body     string
	Path     string
	Tag      string
	Urgent   bool
}

func (Push) JobName() string { return "notifications.push" }

func (Push) JobOptions() queue.Options {
	return queue.Options{Tries: 3, Backoff: []time.Duration{30 * time.Second, 2 * time.Minute}, Timeout: time.Minute}
}

func (j Push) Handle(ctx context.Context) error {
	device, err := model.Find[Device](ctx, j.DeviceID)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}

	return pushTo(ctx, device, j)
}

// payload is what the service worker reads to show the notification.
type payload struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url"`
	Tag   string `json:"tag,omitempty"`
}

func pushTo(ctx context.Context, device Device, j Push) error {
	key, err := signingKey(ctx)
	if err != nil {
		return err
	}
	content, err := json.Marshal(payload{
		Title: truncate(oneLine(j.Title), 80),
		Body:  truncate(oneLine(j.Body), 300),
		URL:   j.Path,
		Tag:   truncate(j.Tag, 120),
	})
	if err != nil {
		return err
	}

	err = sendPush(ctx, key, subject(ctx), pushMessage{
		Endpoint: device.Endpoint, P256dh: device.P256dh, Auth: device.Auth,
		Payload: content, Urgent: j.Urgent,
	})
	if errors.Is(err, errGone) {
		slog.InfoContext(ctx, "notifications: forgetting a device that unsubscribed", "device", device.ID, "error", err)
		_, err := model.Query[Device]().WhereEq("id", device.ID).Delete(ctx)
		return err
	}

	return errors.Join(err, markSent(ctx, device, err))
}

// subject is who the push services can contact about Tradehall's pushes: the support email when
// branding has one, otherwise the app's address.
func subject(ctx context.Context) string {
	if brand, err := branding.Current(ctx); err == nil && brand.SupportEmail != nil && *brand.SupportEmail != "" {
		return "mailto:" + *brand.SupportEmail
	}

	return strings.TrimSuffix(urls.To(ctx, "/"), "/")
}

func oneLine(text string) string {
	return strings.Join(strings.Fields(text), " ")
}
