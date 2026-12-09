package access

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"tradehall/core/models"
)

// Reason is one grant that bears on a check, in words, and how it fared.
type Reason struct {
	models.Grant
	// Says is the grant's conditions in words, empty when it has none.
	Says string `json:"says"`
	// Outcome is Holds or Fails, or PerRecord when the answer turns on a record the check didn't
	// name.
	Outcome string `json:"outcome"`
	// Decides marks the grant the answer rests on: the deny that refused, or the first allow.
	Decides bool `json:"decides"`
}

const (
	Holds     = "holds"
	Fails     = "fails"
	PerRecord = "per_record"
)

// Explanation is the answer to whether someone may use a permission, with the grants behind it.
type Explanation struct {
	Allowed bool     `json:"allowed"`
	Active  bool     `json:"active"`
	Reasons []Reason `json:"reasons"`
}

// Explain answers whether the user may use the permission, on the record when one is given or
// on at least some records when it is nil, and lists each grant that covers the permission.
func Explain(ctx context.Context, user *models.User, permission string, record Record) (Explanation, error) {
	var allowed bool
	var err error
	if record == nil {
		allowed, err = Permits(ctx, user, permission)
	} else {
		allowed, err = Allows(ctx, user, permission, record)
	}
	if err != nil {
		return Explanation{}, err
	}
	grants, err := models.GrantsOf(ctx, user)
	if err != nil {
		return Explanation{}, err
	}
	subject, err := subjectOf(ctx, user)
	if err != nil {
		return Explanation{}, err
	}

	reasons := []Reason{}
	for _, grant := range grants {
		if !grant.Covers(permission) {
			continue
		}
		reason := Reason{Grant: grant, Says: Describe(grant.Conditions), Outcome: Fails}
		recordConditions, rest := splitConditions(grant.Conditions)
		switch {
		case record != nil && allHold(ctx, grant.Conditions, subject, record):
			reason.Outcome = Holds
		case record == nil && allHold(ctx, rest, subject, nil):
			reason.Outcome = Holds
			if len(recordConditions) > 0 {
				reason.Outcome = PerRecord
			}
		}
		reasons = append(reasons, reason)
	}

	decide := func(effect string, outcomes ...string) bool {
		for i, reason := range reasons {
			if reason.Effect == effect && slices.Contains(outcomes, reason.Outcome) {
				reasons[i].Decides = true
				return true
			}
		}
		return false
	}
	if !allowed {
		decide(models.Deny, Holds)
	} else if !decide(models.Allow, Holds) {
		decide(models.Allow, PerRecord)
	}

	return Explanation{Allowed: allowed, Active: user.IsActive(), Reasons: reasons}, nil
}

// Describe puts conditions in words, such as "on clients they're assigned to".
func Describe(conditions []models.Condition) string {
	parts := []string{}
	for _, c := range conditions {
		parts = append(parts, describe(c))
	}

	return strings.Join(parts, ", and ")
}

var phrases = map[string]string{
	"record.client_id in $subject.assigned_client_ids":     "on clients they're assigned to",
	"record.client_id not_in $subject.assigned_client_ids": "on clients they aren't assigned to",
	"record.client_id eq $subject.client_id":               "on their own client",
	"record.client_id in $subject.client_ids":              "on their own client and its sub-brands",
	"subject.is_billing eq true":                           "when they're a billing contact",
	"subject.is_primary eq true":                           "when they're the primary contact",
	"env.impersonating eq true":                            "while someone is viewing the portal as them",
}

var opWords = map[string]string{
	Eq: "is", Ne: "isn't", In: "is one of", NotIn: "isn't one of", Lt: "is under", Le: "is at most",
	Gt: "is over", Ge: "is at least", Null: "is empty", NotNull: "is set",
}

func describe(c models.Condition) string {
	key := fmt.Sprintf("%s %s %v", c.Attribute, c.Op, c.Value)
	if phrase, ok := phrases[key]; ok {
		return phrase
	}

	attribute := c.Attribute
	for prefix, owner := range map[string]string{recordPrefix: "the record's ", subjectPrefix: "their ", envPrefix: ""} {
		if strings.HasPrefix(attribute, prefix) {
			attribute = owner + strings.ReplaceAll(strings.TrimPrefix(attribute, prefix), "_", " ")
		}
	}
	words, ok := opWords[c.Op]
	if !ok {
		words = c.Op
	}
	if c.Op == Null || c.Op == NotNull {
		return "when " + attribute + " " + words
	}
	value := fmt.Sprint(c.Value)
	if text, ok := c.Value.(string); ok && strings.HasPrefix(text, "$") {
		value = describeReference(strings.TrimPrefix(text, "$"))
	}

	return "when " + attribute + " " + words + " " + value
}

func describeReference(path string) string {
	for prefix, owner := range map[string]string{recordPrefix: "the record's ", subjectPrefix: "their ", envPrefix: ""} {
		if strings.HasPrefix(path, prefix) {
			return owner + strings.ReplaceAll(strings.TrimPrefix(path, prefix), "_", " ")
		}
	}

	return path
}
