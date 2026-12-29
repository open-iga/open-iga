package application

import (
	"context"
	"testing"

	"github.com/open-iga/core/internal/common"
	"github.com/open-iga/core/internal/contract"
	"github.com/open-iga/core/internal/domain"
	"github.com/open-iga/core/internal/testutil"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestNewLeanApplication(t *testing.T) {
	t.Run("starts without calling EnsureAdmin", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		t.Cleanup(ctrl.Finish)

		managedSystemRepo := testutil.NewMockManagedSystemRepository(ctrl)
		identityRepo := testutil.NewMockIdentityRepository(ctrl)
		workflowEngine := testutil.NewMockWorkflowEngine(ctrl)

		managedSystemRepo.EXPECT().ListManagedSystems(gomock.Any()).Return(nil, nil)

		launched := make(chan struct{})
		workflowEngine.EXPECT().
			Launch(gomock.Any(), gomock.Any(), gomock.Any(), domain.ListWorkflowTypes(), gomock.Any()).
			DoAndReturn(func(context.Context, domain.WorkflowStepRunner, domain.WorkflowRunFinisher, map[domain.WorkflowType]domain.WorkflowTypeSpec, domain.ScheduledWorkflowStarter) error {
				close(launched)

				return nil
			})

		remotes := &contract.RuntimeRemote{WorkflowEngine: workflowEngine}
		repositories := &contract.Repository{
			IdentityRepository:      identityRepo,
			ManagedSystemRepository: managedSystemRepo,
		}

		t.Setenv("DATABASE_URL", "postgres://lean:lean@127.0.0.1:54320/open_iga")
		config, err := common.NewLeanAppConfig()
		require.NoError(t, err)

		app, err := NewLeanApplication(context.Background(), config, testutil.NewTestLogger(), remotes, repositories)

		require.NoError(t, err)
		require.NotNil(t, app)
		<-launched
	})
}
