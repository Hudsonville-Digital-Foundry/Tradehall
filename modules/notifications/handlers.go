package notifications

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"

	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"tradehall/core/models"
	"tradehall/core/preferences"
)

// kindChoice is one kind on the settings page, with whether the person gets it.
type kindChoice struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	On    bool   `json:"on"`
}

type overview struct {
	Kinds        []kindChoice `json:"kinds"`
	AssignedOnly bool         `json:"assigned_only"`
	Devices      []Device     `json:"devices"`
}

func overviewOf(ctx context.Context, user *models.User) (overview, error) {
	kinds, err := kindsFor(ctx, user)
	if err != nil {
		return overview{}, err
	}
	choices, err := choicesOf(ctx, user.ID)
	if err != nil {
		return overview{}, err
	}
	devices, err := devicesOf(ctx, user.ID)
	if err != nil {
		return overview{}, err
	}

	result := overview{Kinds: []kindChoice{}, AssignedOnly: choices.AssignedOnly, Devices: devices}
	quiet := map[string]int{}
	for _, kind := range kinds {
		if kind.Quiet {
			quiet[kind.Key] = 1
		}
		result.Kinds = append(result.Kinds, kindChoice{Key: kind.Key, Label: kind.Label, On: choices.wants(kind)})
	}

	// Kinds most people want come first, reminders email already covers after.
	slices.SortStableFunc(result.Kinds, func(a, b kindChoice) int { return cmp.Compare(quiet[a.Key], quiet[b.Key]) })

	return result, nil
}

func staff(r *web.Request) (*models.User, error) {
	user := models.CurrentUser(r)
	if !user.IsStaff() {
		return nil, &web.Error{Status: http.StatusForbidden}
	}

	return user, nil
}

func edit(r *web.Request) *web.Response {
	user, err := staff(r)
	if err != nil {
		return web.Fail(err)
	}
	result, err := overviewOf(r, user)
	if err != nil {
		return web.Fail(err)
	}
	key, err := PublicKey(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Notifications/Settings", inertia.Props{
		"kinds":         result.Kinds,
		"assigned_only": result.AssignedOnly,
		"devices":       result.Devices,
		"public_key":    key,
	})
}

// ChoicesForm is the settings page's form: every kind's switch, and the assigned-clients filter.
type ChoicesForm struct {
	Kinds        map[string]bool `json:"kinds"`
	AssignedOnly bool            `json:"assigned_only"`
}

func (f *ChoicesForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Kinds, rule.Func(func(_ context.Context, field validation.Field) error {
		if values, _ := field.Value.(map[string]bool); len(values) > 200 {
			return field.Fail("That's more notifications than there are.")
		}
		return nil
	})))
}

// saveChoices keeps only kinds the person may get, as changes from each kind's default.
func saveChoices(ctx context.Context, user *models.User, kinds map[string]bool, assignedOnly *bool) (Choices, error) {
	choices, err := choicesOf(ctx, user.ID)
	if err != nil {
		return choices, err
	}
	allowed, err := kindsFor(ctx, user)
	if err != nil {
		return choices, err
	}
	known := map[string]bool{}
	for _, kind := range allowed {
		known[kind.Key] = true
		on, given := kinds[kind.Key]
		switch {
		case !given:
		case on == !kind.Quiet:
			delete(choices.Kinds, kind.Key)
		default:
			choices.Kinds[kind.Key] = on
		}
	}
	for key := range kinds {
		if !known[key] {
			return choices, errUnknownKind{key}
		}
	}
	if assignedOnly != nil {
		choices.AssignedOnly = *assignedOnly
	}

	return choices, preferences.Put(ctx, user.ID, preferenceKey, choices)
}

type errUnknownKind struct{ key string }

func (e errUnknownKind) Error() string {
	return e.key + " isn't a notification you can get. notifications_get_settings lists them."
}

func update(r *web.Request) *web.Response {
	user, err := staff(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[ChoicesForm]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := saveChoices(r, user, form.Kinds, &form.AssignedOnly); err != nil {
		var unknown errUnknownKind
		if errors.As(err, &unknown) {
			return invalid("kinds", "One of those notifications isn't available to you.")
		}
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Notification choices saved.")

	return web.Back()
}

// DeviceForm is the push subscription the browser handed over.
type DeviceForm struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
	Name string `json:"name"`
}

func (f *DeviceForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Endpoint, rule.Required, rule.Max(2000), rule.Func(func(_ context.Context, field validation.Field) error {
			if endpoint, _ := field.Value.(string); !allowedEndpoint(endpoint) {
				return field.Fail("This browser's push service isn't one Tradehall knows.")
			}
			return nil
		})),
		rule.Field(&f.Keys.P256dh, rule.Required, rule.Max(200)),
		rule.Field(&f.Keys.Auth, rule.Required, rule.Max(100)),
		rule.Field(&f.Name, rule.Max(120)),
	)
}

func storeDevice(r *web.Request) *web.Response {
	user, err := staff(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[DeviceForm]()
	if err != nil {
		return web.Fail(err)
	}
	s := Subscription{Endpoint: form.Endpoint, Name: form.Name}
	s.Keys.P256dh, s.Keys.Auth = form.Keys.P256dh, form.Keys.Auth
	if _, err := encrypt([]byte("check"), s.Keys.P256dh, s.Keys.Auth); err != nil {
		return invalid("endpoint", "This browser handed over a broken subscription. Try again.")
	}
	if _, err := subscribe(r, user.ID, s); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Notifications are on for this device.")

	return web.Back()
}

func destroyDevice(r *web.Request) *web.Response {
	user, err := staff(r)
	if err != nil {
		return web.Fail(err)
	}
	id, err := strconv.ParseInt(r.PathValue("device"), 10, 64)
	if err != nil {
		return web.Fail(&web.Error{Status: http.StatusNotFound})
	}
	removed, err := forgetDevice(r, user.ID, id)
	if err != nil {
		return web.Fail(err)
	}
	if !removed {
		return web.Fail(&web.Error{Status: http.StatusNotFound})
	}
	inertia.Flash(r, "toast", "That device won't get notifications any more.")

	return web.Back()
}

func storeTest(r *web.Request) *web.Response {
	user, err := staff(r)
	if err != nil {
		return web.Fail(err)
	}
	sent, err := sendTest(r, user)
	if err != nil {
		return invalid("test", err.Error())
	}
	inertia.Flash(r, "toast", "Sent a test to "+plural(sent, "device")+".")

	return web.Back()
}

// sendTest pushes a test straight to each of the person's devices, rather than through the queue,
// so they hear back at once.
func sendTest(ctx context.Context, user *models.User) (int, error) {
	devices, err := devicesOf(ctx, user.ID)
	if err != nil {
		return 0, err
	}
	if len(devices) == 0 {
		return 0, errors.New("No devices have notifications on yet. Turn them on for this device first.")
	}

	sent := 0
	failures := []error{}
	for _, device := range devices {
		err := pushTo(ctx, device, Push{
			Title: "Notifications work", Body: "This is how Tradehall will let you know when a client needs you.",
			Path: "/settings/notifications", Tag: "test",
		})
		if err != nil {
			failures = append(failures, errors.New(device.Name+": "+err.Error()))
			continue
		}
		sent++
	}
	if sent == 0 {
		return 0, errors.Join(append([]error{errors.New("The test didn't reach any device.")}, failures...)...)
	}

	return sent, nil
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}

	return strconv.Itoa(n) + " " + word + "s"
}

func invalid(field, message string) *web.Response {
	var errs validation.Errors
	errs.Add(field, message)

	return web.Fail(&web.InputError{Fields: errs})
}
