package notifications

import (
	"context"
	"errors"
	"slices"
	"strings"

	"go.laravel.com/model"

	"tradehall/core/models"
	"tradehall/core/notify"
	"tradehall/core/tools"
)

// messageKind is a note someone sends with notifications_send, such as an agent flagging something.
const messageKind = "notifications.message"

func (*Notifications) Notifications() []notify.Kind {
	return []notify.Kind{{Key: messageKind, Label: "Someone or an agent sends you a note"}}
}

func allTools() []tools.Tool {
	empty := map[string]any{"type": "object", "properties": map[string]any{}}

	return []tools.Tool{
		{
			Name: "notifications_get_settings", Module: "notifications", Title: "Get my notification settings",
			Description: "Which phone and browser notifications the person gets (each kind by key, on or off), whether they " +
				"only get them for clients assigned to them, and the devices notifications are on for.",
			Schema: empty, Effect: tools.Read, Run: getSettingsTool,
		},
		{
			Name: "notifications_update_settings", Module: "notifications", Title: "Change my notification settings",
			Description: "Turn kinds of phone and browser notification on or off for the person, by key from " +
				"notifications_get_settings, and choose whether they only get them for clients assigned to them. Kinds " +
				"left out stay as they are. Turning notifications on for a new device happens in the browser, under " +
				"Settings > Notifications.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"kinds": map[string]any{
						"type": "object", "description": "Kind keys to true (on) or false (off).",
						"additionalProperties": map[string]any{"type": "boolean"},
					},
					"assigned_only": map[string]any{"type": "boolean", "description": "Only notify about clients the person is assigned to."},
				},
			},
			Effect: tools.Write, Run: updateSettingsTool,
		},
		{
			Name: "notifications_remove_device", Module: "notifications", Title: "Stop notifications on a device",
			Description: "Stop sending notifications to one of the person's devices, by ID from notifications_get_settings.",
			Schema: map[string]any{
				"type":       "object",
				"properties": map[string]any{"device_id": map[string]any{"type": "integer"}},
				"required":   []string{"device_id"},
			},
			Effect: tools.Write, Run: removeDeviceTool,
		},
		{
			Name: "notifications_send_test", Module: "notifications", Title: "Send me a test notification",
			Description: "Send a test notification to every device the person turned notifications on for, and say which " +
				"ones it reached. It buzzes their phone, so only send it when they ask.",
			Schema: empty, Effect: tools.Write, Run: sendTestTool,
		},
		{
			Name: "notifications_send", Module: "notifications", Title: "Notify staff",
			Description: "Send a phone and browser notification to staff members, by user ID (users_list finds them), or to " +
				"the person themselves when user_ids is left out. It reaches only people who turned on \"" +
				"Someone or an agent sends you a note\" and have a device set up. It buzzes their phones, so keep it to " +
				"things that need someone soon, and confirm with the user first unless they asked for it.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"user_ids": map[string]any{"type": "array", "items": map[string]any{"type": "integer"}},
					"title":    map[string]any{"type": "string", "description": "A few words, such as the client's name."},
					"body":     map[string]any{"type": "string", "description": "One or two sentences."},
					"path":     map[string]any{"type": "string", "description": "The Tradehall page it opens, such as /tickets/12. Defaults to the dashboard."},
				},
				"required": []string{"title", "body"},
			},
			Effect: tools.Write, Run: sendTool,
		},
	}
}

func getSettingsTool(ctx context.Context, call tools.Invocation) (any, error) {
	if !call.User.IsStaff() {
		return nil, errors.New("notifications are for staff")
	}

	return overviewOf(ctx, call.User)
}

func updateSettingsTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[struct {
		Kinds        map[string]bool `json:"kinds"`
		AssignedOnly *bool           `json:"assigned_only"`
	}](call)
	if err != nil {
		return nil, err
	}
	if !call.User.IsStaff() {
		return nil, errors.New("notifications are for staff")
	}
	if _, err := saveChoices(ctx, call.User, input.Kinds, input.AssignedOnly); err != nil {
		return nil, err
	}

	return overviewOf(ctx, call.User)
}

func removeDeviceTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[struct {
		DeviceID int64 `json:"device_id"`
	}](call)
	if err != nil {
		return nil, err
	}
	removed, err := forgetDevice(ctx, call.User.ID, input.DeviceID)
	if err != nil {
		return nil, err
	}
	if !removed {
		return nil, errors.New("no device of yours has that ID; notifications_get_settings lists them")
	}

	return map[string]string{"removed": "That device won't get notifications any more."}, nil
}

func sendTestTool(ctx context.Context, call tools.Invocation) (any, error) {
	sent, err := sendTest(ctx, call.User)
	if err != nil {
		return nil, err
	}

	return map[string]string{"sent": "Sent a test to " + plural(sent, "device") + "."}, nil
}

func sendTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[struct {
		UserIDs []int64 `json:"user_ids"`
		Title   string  `json:"title"`
		Body    string  `json:"body"`
		Path    string  `json:"path"`
	}](call)
	if err != nil {
		return nil, err
	}
	input.Title, input.Body = strings.TrimSpace(input.Title), strings.TrimSpace(input.Body)
	if input.Title == "" || input.Body == "" {
		return nil, errors.New("give a title and a body")
	}
	if input.Path == "" {
		input.Path = "/dashboard"
	}
	if !strings.HasPrefix(input.Path, "/") || strings.HasPrefix(input.Path, "//") || strings.Contains(input.Path, `\`) {
		return nil, errors.New("path must be a Tradehall page, such as /tickets/12")
	}
	if len(input.UserIDs) == 0 {
		input.UserIDs = []int64{call.User.ID}
	}
	slices.Sort(input.UserIDs)
	input.UserIDs = slices.Compact(input.UserIDs)
	people, err := model.Query[models.User]().WhereIn("id", input.UserIDs).WhereNull("client_id").Get(ctx)
	if err != nil {
		return nil, err
	}
	if len(people) != len(input.UserIDs) {
		return nil, errors.New("every user_id must be a staff member; users_list finds them")
	}

	err = notify.Send(ctx, notify.Note{Kind: messageKind, Title: input.Title, Body: input.Body, Path: input.Path, UserIDs: input.UserIDs})
	if err != nil {
		return nil, err
	}

	return map[string]string{"sent": "Sent to everyone of them who has notifications set up for notes."}, nil
}
