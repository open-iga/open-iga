package workflow_engine

import (
	"fmt"

	"github.com/dbos-inc/dbos-transact-golang/dbos"
	"github.com/open-iga/core/internal/domain"
)

// applySchedules saves the default cron of each workflow type, replacing the saved one, so the code is the source of truth.
// A type with no cron gets no schedule.
func applySchedules(dbosCtx dbos.Context, workflowTypes map[domain.WorkflowType]domain.WorkflowTypeSpec) error {
	writeCtx, cancel := dbos.WithTimeout(dbosCtx, requestTimeout)
	defer cancel()

	specs := make([]dbos.ScheduleSpec, 0, len(workflowTypes))
	for workflowType, spec := range workflowTypes {
		if spec.DefaultCron == "" {
			continue
		}

		specs = append(specs, dbos.ScheduleSpec{
			ScheduleName:      string(workflowType),
			Schedule:          spec.DefaultCron,
			WorkflowName:      scheduledWorkflowName,
			Context:           string(workflowType),
			AutomaticBackfill: false,
			CronTimezone:      scheduleTimezone,
		})
	}

	if err := dbos.ApplySchedules(writeCtx, specs); err != nil {
		return fmt.Errorf("apply schedules: %w", err)
	}

	return nil
}
