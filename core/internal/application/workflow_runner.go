package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/open-iga/core/internal/domain"
)

var errCursorRepeated = errors.New("connector returned a cursor it already returned")

// ExecuteConnectorOperation is the runner the workflow engine launches with: it runs the step's connector operation.
// It calls the connector again with the cursor it returns, until it returns none.
func (w *WorkflowService) ExecuteConnectorOperation(ctx context.Context, step domain.WorkflowStep) error {
	ref := domain.OperationRef{TenantId: step.TenantId, Cursor: ""}

	// A buggy connector can return a cursor again; without this check the loop would never end.
	seenCursors := map[string]bool{}
	for {
		output, err := w.connectorService.Execute(ctx, step.System, step.Resource, step.Kind, step.Action, ref)
		if err != nil {
			return fmt.Errorf("run step %q: %w", step.Name, err)
		}

		nextCursor, err := w.saveResult(ctx, step, output)
		if err != nil {
			return fmt.Errorf("run step %q: %w", step.Name, err)
		}

		if nextCursor == "" {
			return nil
		}

		if seenCursors[nextCursor] {
			return fmt.Errorf("run step %q: %w: %q", step.Name, errCursorRepeated, nextCursor)
		}

		seenCursors[nextCursor] = true
		ref.Cursor = nextCursor
	}
}

// saveResult saves what the operation returned and gives the next cursor, empty when there is none.
func (w *WorkflowService) saveResult(ctx context.Context, step domain.WorkflowStep, output domain.ConnectorOutput) (string, error) {
	switch {
	case step.Kind == domain.EntitlementKind && step.Action == "discover":
		return w.saveDiscoveredEntitlements(ctx, step, output)
	case step.Kind == domain.IdentityKind && step.Action == "list":
		return w.saveSourceIdentities(ctx, step, output)
	case step.Kind == domain.AccountActionKind && step.Action == "list":
		return w.saveDiscoveredAccounts(ctx, step, output)
	default:
		return "", nil
	}
}

// saveDiscoveredEntitlements saves one page into the catalog. Saving a page again only updates its rows, so a replay is safe.
func (w *WorkflowService) saveDiscoveredEntitlements(ctx context.Context, step domain.WorkflowStep, output domain.ConnectorOutput) (string, error) {
	page, ok := output.(domain.EntitlementDiscoverOutput)
	if !ok {
		return "", fmt.Errorf("unexpected output %T", output)
	}

	for _, discovered := range page.Entitlements {
		if _, err := w.entitlementCatalogRepository.UpsertEntitlementCatalog(ctx, step.TenantId, step.Resource, discovered); err != nil {
			return "", fmt.Errorf("save entitlement: %w", err)
		}
	}

	return page.NextCursor, nil
}

// saveSourceIdentities saves one page of people of a source tenant. A person without an email, or with the email of
// another person of the tenant, is skipped and logged, so one wrong record does not stop the sync.
func (w *WorkflowService) saveSourceIdentities(ctx context.Context, step domain.WorkflowStep, output domain.ConnectorOutput) (string, error) {
	page, ok := output.(domain.IdentityListOutput)
	if !ok {
		return "", fmt.Errorf("unexpected output %T", output)
	}

	for _, person := range page.Identities {
		if person.Email == "" {
			w.logger.Warn("skipped a source person without an email", "system", step.System, "tenant", step.TenantId, "person", person.IdentityID)

			continue
		}

		err := w.identityRepository.SaveSourceIdentity(ctx, step.TenantId, person)
		if errors.Is(err, domain.ErrIdentityLinkedToOtherSourcePerson) {
			w.logger.Warn("skipped a source person whose email another person has", "system", step.System, "tenant", step.TenantId, "person", person.IdentityID, "err", err)

			continue
		}

		if err != nil {
			return "", fmt.Errorf("save source person: %w", err)
		}
	}

	return page.NextCursor, nil
}

// saveDiscoveredAccounts saves one page of accounts of a sink tenant, also accounts without an email. A replay only updates the rows.
func (w *WorkflowService) saveDiscoveredAccounts(ctx context.Context, step domain.WorkflowStep, output domain.ConnectorOutput) (string, error) {
	page, ok := output.(domain.AccountListOutput)
	if !ok {
		return "", fmt.Errorf("unexpected output %T", output)
	}

	for _, listed := range page.Accounts {
		if _, err := w.accountRepository.UpsertDiscoveredAccount(ctx, step.TenantId, step.Resource, listed); err != nil {
			return "", fmt.Errorf("save account: %w", err)
		}
	}

	return page.NextCursor, nil
}

// FinishWorkflowRun is the finisher the workflow engine launches with: it runs after all steps of a run succeeded.
func (w *WorkflowService) FinishWorkflowRun(ctx context.Context, run domain.WorkflowRun, startedAt time.Time) (json.RawMessage, error) {
	if run.Type == domain.WorkflowTypeIdentityDrift {
		return w.detectIdentityDrift(ctx, startedAt)
	}

	return nil, nil
}

// detectIdentityDrift finds the enabled human accounts whose owner left the HR source or that have no owner.
// Only rows the run saw count, so a deleted account or a person removed from HR does not count as present.
func (w *WorkflowService) detectIdentityDrift(ctx context.Context, startedAt time.Time) (json.RawMessage, error) {
	findings, err := w.accountRepository.ListIdentityDrift(ctx, startedAt)
	if err != nil {
		return nil, fmt.Errorf("detect identity drift: %w", err)
	}

	report, err := json.Marshal(domain.IdentityDriftReport{DetectedAt: time.Now().UTC(), Findings: findings})
	if err != nil {
		return nil, fmt.Errorf("encode identity drift report: %w", err)
	}

	return report, nil
}
