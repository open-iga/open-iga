package workflow_engine

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/dbos-inc/dbos-transact-golang/dbos"
	"github.com/google/uuid"
	"github.com/open-iga/core/internal/domain"
	"github.com/open-iga/core/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

// calls records which steps ran. A step fails when its name is in failing.
type calls struct {
	mutex   sync.Mutex
	names   []string
	failing map[string]bool
}

func (c *calls) run(_ context.Context, step domain.WorkflowStep) error {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	c.names = append(c.names, step.Name)
	if c.failing[step.Name] {
		return errors.New("boom")
	}
	return nil
}

func (c *calls) count(name string) int {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	count := 0
	for _, recorded := range c.names {
		if recorded == name {
			count++
		}
	}
	return count
}

func step(name string) domain.WorkflowStep {
	return domain.WorkflowStep{Name: name, System: "s", TenantId: uuid.New(), Resource: "r", Kind: domain.EntitlementKind, Action: "discover"}
}

func run(workflowType domain.WorkflowType, stepNames ...string) domain.WorkflowRun {
	return stagedRun(workflowType, stepNames)
}

// stagedRun puts the step names of each list in the stage of the list's index.
func stagedRun(workflowType domain.WorkflowType, stages ...[]string) domain.WorkflowRun {
	workflowRun := domain.WorkflowRun{Type: workflowType, Steps: nil}
	for stage, stepNames := range stages {
		for _, stepName := range stepNames {
			stagedStep := step(stepName)
			stagedStep.Stage = stage
			workflowRun.Steps = append(workflowRun.Steps, stagedStep)
		}
	}

	return workflowRun
}

func getStepStatuses(state domain.WorkflowRunState) map[string]domain.WorkflowStepStatus {
	result := map[string]domain.WorkflowStepStatus{}
	for _, step := range state.Steps {
		result[step.Name] = step.Status
	}
	return result
}

func TestEngine(t *testing.T) {
	ctx := context.Background()
	container, err := postgres.Run(ctx, "postgres:18.3-alpine3.23",
		postgres.WithDatabase("open_iga"), postgres.WithUsername("test"), postgres.WithPassword("test"), postgres.BasicWaitStrategies())
	require.NoError(t, err)
	t.Cleanup(func() { _ = container.Terminate(ctx) })
	databaseUrl, err := container.ConnectionString(ctx)
	require.NoError(t, err)

	launch := func(t *testing.T, runner domain.WorkflowStepRunner) *Engine {
		engine := NewEngine(databaseUrl, testutil.NewTestLogger())
		require.NoError(t, engine.Launch(ctx, runner, nil, nil))
		t.Cleanup(func() { engine.Shutdown(5 * time.Second) })
		return engine
	}
	waitFor := func(t *testing.T, engine *Engine, runId string, want map[string]domain.WorkflowStepStatus) {
		require.Eventually(t, func() bool {
			state, err := engine.Get(ctx, runId)
			return err == nil && assert.ObjectsAreEqual(want, getStepStatuses(state))
		}, 15*time.Second, 100*time.Millisecond)
	}

	t.Run("a failed step stops no other step", func(t *testing.T) {
		recorded := &calls{failing: map[string]bool{"aws": true}}
		engine := launch(t, recorded.run)
		require.NoError(t, engine.Start(ctx, "fail-run", run(domain.WorkflowTypeDiscovery, "aws", "github")))

		waitFor(t, engine, "fail-run", map[string]domain.WorkflowStepStatus{"aws": domain.WorkflowStepFailed, "github": domain.WorkflowStepSucceeded})
		assert.Equal(t, 1, recorded.count("aws"), "a failed step is not retried")
	})

	t.Run("a stage starts after every step of the stage before it succeeded", func(t *testing.T) {
		recorded := &calls{}
		engine := launch(t, recorded.run)
		require.NoError(t, engine.Start(ctx, "staged-run", stagedRun(domain.WorkflowTypeDiscovery, []string{"sync-a", "sync-b"}, []string{"detect"})))

		waitFor(t, engine, "staged-run", map[string]domain.WorkflowStepStatus{"sync-a": domain.WorkflowStepSucceeded, "sync-b": domain.WorkflowStepSucceeded, "detect": domain.WorkflowStepSucceeded})
		recorded.mutex.Lock()
		defer recorded.mutex.Unlock()
		assert.Equal(t, "detect", recorded.names[2], "detect runs last")
	})

	t.Run("a failed step skips the next stage", func(t *testing.T) {
		recorded := &calls{failing: map[string]bool{"sync-a": true}}
		engine := launch(t, recorded.run)
		require.NoError(t, engine.Start(ctx, "stopped-run", stagedRun(domain.WorkflowTypeDiscovery, []string{"sync-a", "sync-b"}, []string{"detect"})))

		waitFor(t, engine, "stopped-run", map[string]domain.WorkflowStepStatus{"sync-a": domain.WorkflowStepFailed, "sync-b": domain.WorkflowStepSucceeded, "detect": domain.WorkflowStepSkipped})
		assert.Never(t, func() bool { return recorded.count("detect") > 0 }, time.Second, 100*time.Millisecond)
	})

	t.Run("launch saves the cron of each built-in workflow, which fires the starter", func(t *testing.T) {
		started := make(chan string, 10)
		starter := func(_ context.Context, workflowName string) error {
			started <- workflowName
			return nil
		}
		everySecond := map[domain.WorkflowType]domain.WorkflowTypeSpec{domain.WorkflowTypeDiscovery: {Action: "discover", Kind: domain.EntitlementKind, DefaultCron: "* * * * * *"}}
		first := NewEngine(databaseUrl, testutil.NewTestLogger())
		require.NoError(t, first.Launch(ctx, nil, everySecond, starter))
		assert.Equal(t, string(domain.WorkflowTypeDiscovery), <-started)
		first.Shutdown(5 * time.Second)

		second := NewEngine(databaseUrl, testutil.NewTestLogger())
		require.NoError(t, second.Launch(ctx, nil, domain.ListWorkflowTypes(), starter))
		t.Cleanup(func() { second.Shutdown(5 * time.Second) })
		saved, err := dbos.GetSchedule(second.dbosCtx, string(domain.WorkflowTypeDiscovery))
		require.NoError(t, err)
		assert.Equal(t, "0 0 0 * * *", saved.Schedule, "a new cron in the code replaces the saved one")
	})

	t.Run("launch fails for a cron that is not valid", func(t *testing.T) {
		invalid := map[domain.WorkflowType]domain.WorkflowTypeSpec{"broken": {Action: "discover", Kind: domain.EntitlementKind, DefaultCron: "not a cron"}}
		engine := NewEngine(databaseUrl, testutil.NewTestLogger())
		assert.Error(t, engine.Launch(ctx, nil, invalid, nil))
	})

	t.Run("a workflow runs one run at a time and does not slow other workflows", func(t *testing.T) {
		recorded := &calls{}
		releaseSlowStep := make(chan struct{})

		var releaseOnce sync.Once
		release := func() { releaseOnce.Do(func() { close(releaseSlowStep) }) }
		defer release()

		runner := func(stepCtx context.Context, workflowStep domain.WorkflowStep) error {
			_ = recorded.run(stepCtx, workflowStep)
			if workflowStep.Name == "slow" {
				<-releaseSlowStep
			}

			return nil
		}
		engine := NewEngine(databaseUrl, testutil.NewTestLogger())
		require.NoError(t, engine.Launch(ctx, runner, domain.ListWorkflowTypes(), nil))
		t.Cleanup(func() { engine.Shutdown(5 * time.Second) })

		require.NoError(t, engine.Start(ctx, "queue-first", run(domain.WorkflowTypeDiscovery, "slow")))
		require.Eventually(t, func() bool { return recorded.count("slow") == 1 }, 15*time.Second, 50*time.Millisecond)
		require.NoError(t, engine.Start(ctx, "queue-second", run(domain.WorkflowTypeDiscovery, "fast")))
		require.NoError(t, engine.Start(ctx, "queue-identity-sync", run(domain.WorkflowTypeIdentitySync, "personio")))

		require.Eventually(t, func() bool { return recorded.count("personio") == 1 }, 15*time.Second, 50*time.Millisecond, "identity-sync has its own queue")
		assert.Never(t, func() bool { return recorded.count("fast") > 0 }, time.Second, 100*time.Millisecond, "the second discovery run waits for the first")

		release()
		require.Eventually(t, func() bool { return recorded.count("fast") == 1 }, 15*time.Second, 50*time.Millisecond)
	})

	t.Run("rejects an invalid run", func(t *testing.T) {
		engine := launch(t, (&calls{}).run)
		assert.ErrorIs(t, engine.Start(ctx, "bad-step-run", run(domain.WorkflowTypeDiscovery, "a/b")), domain.ErrInvalidWorkflow)
		assert.ErrorIs(t, engine.Start(ctx, "bad-name-run", run("onboarding", "a")), domain.ErrInvalidWorkflow)
	})

	t.Run("an unknown run is not found", func(t *testing.T) {
		engine := launch(t, (&calls{}).run)
		_, err := engine.Get(ctx, "no-such-run")
		assert.ErrorIs(t, err, domain.ErrWorkflowRunNotFound)
	})
}
