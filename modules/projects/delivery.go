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
	"tradehall/core/models"
)

func MoveTask(ctx context.Context, task *Task, status TaskStatus) error {
	return model.Update(ctx, task, db.Values{"status": status})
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

	return db.Transaction(ctx, func(ctx context.Context) error {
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
}

func SetStatus(ctx context.Context, project *Project, status ProjectStatus) error {
	return model.Update(ctx, project, db.Values{"status": status})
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
