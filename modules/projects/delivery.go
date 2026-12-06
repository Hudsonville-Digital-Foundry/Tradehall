package projects

import (
	"context"
	"fmt"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"tradehall/core/activity"
	"tradehall/core/billing"
	"tradehall/core/catalog"
	"tradehall/core/models"
)

func MoveTask(ctx context.Context, task *Task, status TaskStatus) error {
	from := task.Status
	if err := model.Update(ctx, task, db.Values{"status": status}); err != nil || from == status {
		return err
	}

	return publishTask(ctx, "projects.task_moved", *task, map[string]any{"from": from, "to": status})
}

// CreateProject saves a new project and announces it.
func CreateProject(ctx context.Context, project *Project) error {
	if err := model.Create(ctx, project); err != nil {
		return err
	}

	return catalog.Publish(ctx, "projects.project_created", &project.ClientID, map[string]any{"project": project})
}

// AddTask saves a new task on a project and announces it.
func AddTask(ctx context.Context, task *Task) error {
	if err := model.Create(ctx, task); err != nil {
		return err
	}

	return publishTask(ctx, "projects.task_added", *task, nil)
}

// CompleteMilestone marks the milestone complete and, when it carries a fee, hands that fee to
// invoicing.
func CompleteMilestone(ctx context.Context, milestone *Milestone, by *models.User) error {
	if milestone.CompletedAt != nil {
		return nil
	}

	project, err := model.Find[Project](ctx, milestone.ProjectID)
	if err != nil {
		return err
	}

	err = db.Transaction(ctx, func(ctx context.Context) error {
		var billableItemID *int64
		if milestone.Amount.Sign() > 0 {
			item, err := billing.Record(ctx, billing.NewItem{
				ClientID:    project.ClientID,
				Source:      "projects",
				Description: project.Name + ": " + milestone.Name,
				Quantity:    numeric.FromInt(1),
				UnitPrice:   milestone.Amount,
			})
			if err != nil {
				return err
			}
			billableItemID = &item.ID
		}

		err := model.Update(ctx, milestone, db.Values{"completed_at": date.Now(ctx), "billable_item_id": billableItemID})
		if err != nil {
			return err
		}

		_, err = activity.Record(ctx, activity.Entry{
			ClientID:        project.ClientID,
			UserID:          &by.ID,
			Module:          "projects",
			Description:     fmt.Sprintf("Milestone \"%s\" completed on %s", milestone.Name, project.Name),
			URL:             projectPath(project),
			VisibleToClient: true,
		})

		return err
	})
	if err != nil {
		return err
	}

	return catalog.Publish(ctx, "projects.milestone_completed", &project.ClientID, map[string]any{
		"project": project, "milestone": milestone,
	})
}

func SetStatus(ctx context.Context, project *Project, status ProjectStatus) error {
	from := project.Status
	if err := model.Update(ctx, project, db.Values{"status": status}); err != nil || from == status || status != Completed {
		return err
	}

	return catalog.Publish(ctx, "projects.project_completed", &project.ClientID, map[string]any{"project": project})
}

// publishTask announces a task change with the task's project, so a script needs no lookup.
func publishTask(ctx context.Context, key string, task Task, extra map[string]any) error {
	project, err := model.Find[Project](ctx, task.ProjectID)
	if err != nil {
		return err
	}

	data := map[string]any{"project": project, "task": task}
	for name, value := range extra {
		data[name] = value
	}

	return catalog.Publish(ctx, key, &project.ClientID, data)
}

// MarkPaid marks milestones billed on this invoice as paid.
func MarkPaid(ctx context.Context, invoiceNumber string) error {
	items, err := model.Query[models.BillableItem]().WhereEq("billed_reference", invoiceNumber).Pluck[int64](ctx, "id")
	if err != nil || len(items) == 0 {
		return err
	}

	_, err = model.Query[Milestone]().
		WhereIn("billable_item_id", items).
		WhereNull("paid_at").
		Update(ctx, db.Values{"paid_at": date.Now(ctx)})

	return err
}

func projectPath(project Project) string {
	return fmt.Sprintf("/projects/%d", project.ID)
}
