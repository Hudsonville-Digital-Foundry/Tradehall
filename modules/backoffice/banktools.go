package backoffice

import (
	"context"
	"slices"

	"tradehall/core/tools"
)

func bankTools() []tools.Tool {
	review := map[string]any{"type": "string", "enum": reviews}

	return []tools.Tool{
		{
			Name: "backoffice_list_bank_accounts", Module: "backoffice", Title: "List linked bank accounts",
			Description: "Bank and card accounts linked through Stripe Financial Connections: institution, name, last 4, status, balance and when the bank " +
				"reported it, last sync and any sync error, plus the Stripe account's own balance and latest payouts. Linking a new bank needs a person " +
				"in the browser (Back office > Bank).",
			Schema:     map[string]any{"type": "object", "properties": map[string]any{}},
			Permission: ViewPermission, Effect: tools.Read, Run: listBankAccountsTool,
		},
		{
			Name: "backoffice_list_bank_transactions", Module: "backoffice", Title: "List bank transactions",
			Description: "Transactions from linked accounts, newest first; amount is negative for money out. show: review (charges nobody has called " +
				"business or personal yet, the default), business, personal, ignored, money_in, or all. Also filter by account_id, month (2027-01), " +
				"search (in the description), or unmatched (business charges with no budget line). Each has a suggested merchant for a rule.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"show": map[string]any{"type": "string", "enum": shows}, "account_id": map[string]any{"type": "integer"},
				"month": map[string]any{"type": "string"}, "search": map[string]any{"type": "string"}, "unmatched": map[string]any{"type": "boolean"},
				"limit": map[string]any{"type": "integer", "minimum": 1, "maximum": transactionLimit},
			}},
			Permission: ViewPermission, Effect: tools.Read, Run: listBankTransactionsTool,
		},
		{
			Name: "backoffice_review_bank_transactions", Module: "backoffice", Title: "Mark bank transactions business or personal",
			Description: "Decide transactions: business (optionally under a budget line, cost_id from backoffice_list_costs), personal, ignored " +
				"(transfers between own accounts, refunds), or unreviewed to undo. Set remember_as to a piece of the description, such as \"meijer\", " +
				"to decide later transactions containing it the same way; it also applies to those still waiting. Ask the user before saving a rule.",
			Schema: map[string]any{"type": "object", "properties": map[string]any{
				"transaction_ids": map[string]any{"type": "array", "items": map[string]any{"type": "integer"}},
				"review":          review, "cost_id": map[string]any{"type": "integer"},
				"remember_as": map[string]any{"type": "string"},
			}, "required": []string{"review"}},
			Permission: ManagePermission, Effect: tools.Write, Run: reviewBankTransactionsTool,
		},
		{
			Name: "backoffice_sync_bank", Module: "backoffice", Title: "Sync linked bank accounts",
			Description: "Read new transactions and balances from linked accounts now, and the Stripe balance. It also runs hourly; banks post new " +
				"transactions to Stripe about once a day, and a fresh balance is asked for at most once a day since Stripe charges for each.",
			Schema:     map[string]any{"type": "object", "properties": map[string]any{}},
			Permission: ManagePermission, Effect: tools.Write, Run: syncBankTool,
		},
		{
			Name: "backoffice_list_bank_rules", Module: "backoffice", Title: "List bank rules",
			Description: "Rules that decide new bank transactions whose description contains a pattern: business (with a budget line), personal, or ignored.",
			Schema:      map[string]any{"type": "object", "properties": map[string]any{}},
			Permission:  ViewPermission, Effect: tools.Read, Run: listBankRulesTool,
		},
		{
			Name: "backoffice_delete_bank_rule", Module: "backoffice", Title: "Delete a bank rule",
			Description: "Stop a rule deciding new transactions. Transactions it already decided keep their decision.",
			Schema:      map[string]any{"type": "object", "properties": map[string]any{"rule_id": map[string]any{"type": "integer"}}, "required": []string{"rule_id"}},
			Permission:  ManagePermission, Effect: tools.Write, Run: deleteBankRuleTool,
		},
	}
}

func listBankAccountsTool(ctx context.Context, _ tools.Invocation) (any, error) {
	accounts, err := bankAccounts(ctx)
	if err != nil {
		return nil, err
	}
	snapshot, err := CurrentStripeSnapshot(ctx)
	if err != nil {
		return nil, err
	}
	missing, err := BankReady(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"accounts": accounts, "stripe": snapshot}
	if missing != "" {
		out["setup_needed"] = missing
	}

	return out, nil
}

func listBankTransactionsTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[struct {
		Show      string `json:"show"`
		AccountID int64  `json:"account_id"`
		Month     string `json:"month"`
		Search    string `json:"search"`
		Unmatched bool   `json:"unmatched"`
		Limit     int    `json:"limit"`
	}](call)
	if err != nil {
		return nil, err
	}
	if input.Show != "" && !slices.Contains(shows, input.Show) {
		return nil, tools.InvalidInput("show must be one of review, business, personal, ignored, money_in, all")
	}
	filter := TransactionFilter{Show: input.Show, Account: input.AccountID, Month: input.Month, Search: input.Search, Unmatched: input.Unmatched}
	limit := input.Limit
	if limit <= 0 || limit > transactionLimit {
		limit = 50
	}
	list, err := transactions(ctx, filter, limit)
	if err != nil {
		return nil, err
	}

	return map[string]any{"transactions": transactionRows(list)}, nil
}

func reviewBankTransactionsTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[struct {
		TransactionIDs []int64 `json:"transaction_ids"`
		Review         string  `json:"review"`
		CostID         *int64  `json:"cost_id"`
		RememberAs     string  `json:"remember_as"`
	}](call)
	if err != nil {
		return nil, err
	}
	if len(input.TransactionIDs) == 0 && input.RememberAs == "" {
		return nil, tools.InvalidInput("give transaction_ids, remember_as, or both")
	}
	changed, err := ReviewTransactions(ctx, ReviewDecision{IDs: input.TransactionIDs, Review: Review(input.Review), CostID: input.CostID, RememberAs: input.RememberAs})
	if err != nil {
		return nil, err
	}
	waiting, err := waitingCount(ctx)
	if err != nil {
		return nil, err
	}

	return map[string]any{"changed": changed, "still_waiting": waiting}, nil
}

func syncBankTool(ctx context.Context, _ tools.Invocation) (any, error) {
	syncErr := SyncAllBanks(ctx)
	accounts, err := bankAccounts(ctx)
	if err != nil {
		return nil, err
	}
	waiting, err := waitingCount(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"accounts": accounts, "waiting_for_review": waiting}
	if syncErr != nil {
		out["problem"] = syncErr.Error()
	}

	return out, nil
}

func listBankRulesTool(ctx context.Context, _ tools.Invocation) (any, error) {
	rules, err := bankRules(ctx)
	if err != nil {
		return nil, err
	}

	return map[string]any{"rules": rules}, nil
}

func deleteBankRuleTool(ctx context.Context, call tools.Invocation) (any, error) {
	input, err := tools.Input[struct {
		RuleID int64 `json:"rule_id"`
	}](call)
	if err != nil {
		return nil, err
	}
	rule, err := findBankRule(ctx, input.RuleID)
	if err != nil {
		return nil, tools.NotFound("bank rule")
	}
	if err := RemoveBankRule(ctx, rule); err != nil {
		return nil, err
	}

	return map[string]any{"deleted": rule.ID}, nil
}
