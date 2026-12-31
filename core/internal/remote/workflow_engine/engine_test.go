package workflow_engine

import (
	"context"
	"encoding/json"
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

// finish records the run as a call named "finish" and returns finishOutput. It fails when "finish" is in failing.
func (c *calls) finish(_ context.Context, _ domain.WorkflowRun, _ time.Time) (json.RawMessage, error) {
	if err := c.run(context.Background(), domain.WorkflowStep{Name: finishStepName, System: "", TenantId: uuid.Nil, Resource: "", Kind: "", Action: ""}); err != nil {
		return nil, err
	}

	return json.RawMessage(finishOutput), nil
}

const finishOutput = `{"findings":[]}`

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
	steps := make([]domain.WorkflowStep, 0, len(stepNames))
	for _, stepName := range stepNames {
		steps = append(steps, step(stepName))
	}

	return domain.WorkflowRun{Type: workflowType, Steps: steps}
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
	container, err := postgres.Run(ctx, "postgres:19.0-alpine3.23",
		postgres.WithDatabase("open_iga"), postgres.WithUsername("test"), postgres.WithPassword("test"), postgres.BasicWaitStrategies())
	require.NoError(t, err)
	t.Cleanup(func() { _ = container.Terminate(ctx) })
	databaseUrl, err := container.ConnectionString(ctx)
	require.NoError(t, err)

	launch := func(t *testing.T, recorded *calls) *Engine {
		engine := NewEngine(databaseUrl, testutil.NewTestLogger())
		require.NoError(t, engine.Launch(ctx, recorded.run, recorded.finish, nil, nil))
		t.Cleanup(func() { engine.Shutdown(5 * time.Second) })
		return engine
	}
	waitFor := func(t *testing.T, engine *Engine, runId string, want map[string]domain.WorkflowStepStatus) {
		require.Eventually(t, func() bool {
			state, err := engine.Get(ctx, runId)
			return err == nil && assert.ObjectsAreEqual(want, getStepStatuses(state))
		}, 15*time.Second, 100*time.Millisecond)
	}

	waitForRun := func(t *testing.T, engine *Engine, runId string, want domain.WorkflowStepStatus) {
		require.Eventually(t, func() bool {
			state, err := engine.Get(ctx, runId)
			return err == nil && state.Status == want
		}, 15*time.Second, 100*time.Millisecond)
	}

	t.Run("a failed step stops no other step", func(t *testing.T) {
		recorded := &calls{failing: map[string]bool{"aws": true}}
		engine := launch(t, recorded)
		require.NoError(t, engine.Start(ctx, "fail-run", run(domain.WorkflowTypeDiscovery, "aws", "github")))

		waitFor(t, engine, "fail-run", map[string]domain.WorkflowStepStatus{"aws": domain.WorkflowStepFailed, "github": domain.WorkflowStepSucceeded})
		assert.Equal(t, 1, recorded.count("aws"), "a failed step is not retried")
		assert.Never(t, func() bool { return recorded.count(finishStepName) > 0 }, time.Second, 100*time.Millisecond, "a failed step skips the finish")
	})

	t.Run("a run finishes after all its steps succeeded", func(t *testing.T) {
		recorded := &calls{}
		engine := launch(t, recorded)
		require.NoError(t, engine.Start(ctx, "finish-run", run(domain.WorkflowTypeIdentityDrift, "personio", "aws")))

		waitForRun(t, engine, "finish-run", domain.WorkflowStepSucceeded)
		state, err := engine.Get(ctx, "finish-run")
		require.NoError(t, err)
		assert.JSONEq(t, finishOutput, string(state.Output), "the run output is what the finish step returned")
		assert.Equal(t, 1, recorded.count("personio"))
		assert.Equal(t, 1, recorded.count("aws"))
	})

	t.Run("a failed finish step fails the run, though all steps succeeded", func(t *testing.T) {
		recorded := &calls{failing: map[string]bool{finishStepName: true}}
		engine := launch(t, recorded)
		require.NoError(t, engine.Start(ctx, "failed-finish-run", run(domain.WorkflowTypeIdentityDrift, "personio")))

		waitForRun(t, engine, "failed-finish-run", domain.WorkflowStepFailed)
		state, err := engine.Get(ctx, "failed-finish-run")
		require.NoError(t, err)
		assert.Contains(t, state.Error, "boom")
		assert.Empty(t, state.Output)
		assert.Equal(t, map[string]domain.WorkflowStepStatus{"personio": domain.WorkflowStepSucceeded}, getStepStatuses(state))
	})

	t.Run("launch saves the cron of each built-in workflow, which fires the starter", func(t *testing.T) {
		started := make(chan string, 10)
		starter := func(_ context.Context, workflowName string) error {
			started <- workflowName
			return nil
		}
		everySecond := map[domain.WorkflowType]domain.WorkflowTypeSpec{domain.WorkflowTypeDiscovery: {Action: "discover", Kind: domain.EntitlementKind, DefaultCron: "* * * * * *"}}
		first := NewEngine(databaseUrl, testutil.NewTestLogger())
		require.NoError(t, first.Launch(ctx, nil, nil, everySecond, starter))
		assert.Equal(t, string(domain.WorkflowTypeDiscovery), <-started)
		first.Shutdown(5 * time.Second)

		second := NewEngine(databaseUrl, testutil.NewTestLogger())
		daily := map[domain.WorkflowType]domain.WorkflowTypeSpec{domain.WorkflowTypeDiscovery: {Action: "discover", Kind: domain.EntitlementKind, DefaultCron: "0 0 0 * * *"}}
		require.NoError(t, second.Launch(ctx, nil, nil, daily, starter))
		t.Cleanup(func() { second.Shutdown(5 * time.Second) })
		saved, err := dbos.GetSchedule(second.dbosCtx, string(domain.WorkflowTypeDiscovery))
		require.NoError(t, err)
		assert.Equal(t, "0 0 0 * * *", saved.Schedule, "a new cron in the code replaces the saved one")
	})

	t.Run("launch fails for a cron that is not valid", func(t *testing.T) {
		invalid := map[domain.WorkflowType]domain.WorkflowTypeSpec{"broken": {Action: "discover", Kind: domain.EntitlementKind, DefaultCron: "not a cron"}}
		engine := NewEngine(databaseUrl, testutil.NewTestLogger())
		assert.Error(t, engine.Launch(ctx, nil, nil, invalid, nil))
	})

	t.Run("a workflow has one active run and does not block other workflows", func(t *testing.T) {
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
		workflowTypes := map[domain.WorkflowType]domain.WorkflowTypeSpec{domain.WorkflowTypeDiscovery: {}, domain.WorkflowTypeIdentitySync: {}}
		require.NoError(t, engine.Launch(ctx, runner, (&calls{}).finish, workflowTypes, nil))
		t.Cleanup(func() { engine.Shutdown(5 * time.Second) })

		require.NoError(t, engine.Start(ctx, "queue-first", run(domain.WorkflowTypeDiscovery, "slow")))
		require.Eventually(t, func() bool { return recorded.count("slow") == 1 }, 15*time.Second, 50*time.Millisecond)
		assert.ErrorIs(t, engine.Start(ctx, "queue-second", run(domain.WorkflowTypeDiscovery, "fast")), domain.ErrWorkflowRunActive)
		require.NoError(t, engine.Start(ctx, "queue-identity-sync", run(domain.WorkflowTypeIdentitySync, "personio")))
		require.Eventually(t, func() bool { return recorded.count("personio") == 1 }, 15*time.Second, 50*time.Millisecond, "identity-sync has its own queue")

		release()
		waitForRun(t, engine, "queue-first", domain.WorkflowStepSucceeded)
		require.NoError(t, engine.Start(ctx, "queue-third", run(domain.WorkflowTypeDiscovery, "fast")), "a run can start once the active run ended")
		require.Eventually(t, func() bool { return recorded.count("fast") == 1 }, 15*time.Second, 50*time.Millisecond)
	})

	t.Run("rejects an invalid run", func(t *testing.T) {
		engine := launch(t, &calls{})
		assert.ErrorIs(t, engine.Start(ctx, "bad-step-run", run(domain.WorkflowTypeDiscovery, "a/b")), domain.ErrInvalidWorkflow)
		assert.ErrorIs(t, engine.Start(ctx, "bad-name-run", run("onboarding", "a")), domain.ErrInvalidWorkflow)
	})

	t.Run("an unknown run is not found", func(t *testing.T) {
		engine := launch(t, &calls{})
		_, err := engine.Get(ctx, "no-such-run")
		assert.ErrorIs(t, err, domain.ErrWorkflowRunNotFound)
	})

	t.Run("a pending run resumes in a new engine on the same database", func(t *testing.T) {
		entered := make(chan struct{})
		release := make(chan struct{})
		var enteredOnce sync.Once
		blockingRunner := func(_ context.Context, _ domain.WorkflowStep) error {
			enteredOnce.Do(func() { close(entered) })
			<-release

			return nil
		}

		first := NewEngine(databaseUrl, testutil.NewTestLogger())
		require.NoError(t, first.Launch(ctx, blockingRunner, (&calls{}).finish, domain.ListWorkflowTypes(), nil))
		require.NoError(t, first.Start(ctx, "resume-run", run(domain.WorkflowTypeIdentityDrift, "slow")))

		select {
		case <-entered:
		case <-time.After(15 * time.Second):
			t.Fatal("step did not start in time")
		}

		first.Shutdown(100 * time.Millisecond)
		close(release)

		recorded := &calls{}
		second := NewEngine(databaseUrl, testutil.NewTestLogger())
		require.NoError(t, second.Launch(ctx, recorded.run, recorded.finish, domain.ListWorkflowTypes(), nil))
		t.Cleanup(func() { second.Shutdown(5 * time.Second) })

		waitForRun(t, second, "resume-run", domain.WorkflowStepSucceeded)
		assert.Equal(t, 1, recorded.count("slow"))
	})
}
