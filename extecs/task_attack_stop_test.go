// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2023 Steadybit GmbH

package extecs

import (
	"context"
	"errors"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	"github.com/aws/aws-sdk-go-v2/service/ecs/types"
	"github.com/steadybit/action-kit/go/action_kit_api/v2"
	"github.com/steadybit/extension-kit/extutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestEcsTaskStopAction_Prepare(t *testing.T) {
	action := ecsTaskStopAction{}

	tests := []struct {
		name        string
		requestBody action_kit_api.PrepareActionRequestBody
		wantedError error
		wantedState *TaskStopState
	}{
		{
			name: "Should return config",
			requestBody: extutil.JsonMangle(action_kit_api.PrepareActionRequestBody{
				Config: map[string]any{},
				Target: new(action_kit_api.Target{
					Attributes: map[string][]string{
						"aws-ecs.cluster.arn": {"my-cluster-arn"},
						"aws-ecs.task.arn":    {"my-task-arn"},
						"aws.account":         {"42"},
						"aws.region":          {"us-west-1"},
					},
				}),
			}),

			wantedState: &TaskStopState{
				Account:    "42",
				Region:     "us-west-1",
				ClusterArn: "my-cluster-arn",
				TaskArn:    "my-task-arn",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			//Given
			state := action.NewEmptyState()
			request := tt.requestBody
			//When
			_, err := action.Prepare(context.Background(), &state, request)

			//Then
			if tt.wantedError != nil {
				assert.EqualError(t, err, tt.wantedError.Error())
			}
			if tt.wantedState != nil {
				assert.NoError(t, err)
				assert.Equal(t, tt.wantedState.Account, state.Account)
				assert.Equal(t, tt.wantedState.Region, state.Region)
				assert.Equal(t, tt.wantedState.ClusterArn, state.ClusterArn)
				assert.EqualValues(t, tt.wantedState.TaskArn, state.TaskArn)
			}
		})
	}
}

type ecsClientApiMock struct {
	mock.Mock
}

func (m *ecsClientApiMock) DescribeTasks(ctx context.Context, params *ecs.DescribeTasksInput, optFns ...func(*ecs.Options)) (*ecs.DescribeTasksOutput, error) {
	args := m.Called(ctx, params)
	return args.Get(0).(*ecs.DescribeTasksOutput), nil
}

func (m *ecsClientApiMock) StopTask(ctx context.Context, params *ecs.StopTaskInput, optFns ...func(*ecs.Options)) (*ecs.StopTaskOutput, error) {
	args := m.Called(ctx, params)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*ecs.StopTaskOutput), args.Error(1)
}

func TestEcsTaskStopAction_Start(t *testing.T) {
	// Given
	api := new(ecsClientApiMock)
	api.On("StopTask", mock.Anything, mock.MatchedBy(func(params *ecs.StopTaskInput) bool {
		require.Equal(t, "my-task-arn", *params.Task)
		require.Equal(t, "my-cluster-arn", *params.Cluster)
		return true
	})).Return(&ecs.StopTaskOutput{Task: &types.Task{LastStatus: new("RUNNING"), DesiredStatus: new("STOPPED")}}, nil)
	api.On("DescribeTasks", mock.Anything, mock.Anything).Return(&ecs.DescribeTasksOutput{
		Tasks: []types.Task{
			{
				LastStatus: new("RUNNING"),
			},
		},
	})

	action := ecsTaskStopAction{clientProvider: func(account string, region string, role *string) (ecsTaskStopApi, error) {
		return api, nil
	}}

	// When
	result, err := action.Start(context.Background(), &TaskStopState{
		Account:    "42",
		ClusterArn: "my-cluster-arn",
		TaskArn:    "my-task-arn",
	})

	// Then
	assert.NoError(t, err)
	require.NotNil(t, result)
	assert.Equal(t, `Stop of ECS task my-task-arn triggered; AWS reports the status "RUNNING" and the desired status "STOPPED"`, (*result.Messages)[0].Message)

	api.AssertExpectations(t)
}

func TestEcsTaskStopAction_Start_should_not_stop_task_that_is_not_running(t *testing.T) {
	tests := []struct {
		name          string
		describeTasks *ecs.DescribeTasksOutput
		wantErr       string
	}{
		{name: "stop requested", describeTasks: describeTasksOutput("RUNNING", "STOPPED")},
		{name: "stopped", describeTasks: describeTasksOutput("STOPPED", "STOPPED")},
		{name: "missing", describeTasks: missingTask},
		{name: "unexpected response", describeTasks: &ecs.DescribeTasksOutput{}, wantErr: "Failed to describe ECS task \"my-task-arn\""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			api := new(ecsClientApiMock)
			api.On("DescribeTasks", mock.Anything, mock.Anything).Return(tt.describeTasks)
			action := ecsTaskStopAction{clientProvider: func(account string, region string, role *string) (ecsTaskStopApi, error) {
				return api, nil
			}}

			result, err := action.Start(context.Background(), &TaskStopState{
				Account:    "42",
				ClusterArn: "my-cluster-arn",
				TaskArn:    "my-task-arn",
			})

			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
			} else {
				require.NoError(t, err)
				require.NotNil(t, result)
				assert.Equal(t, "Task not running", result.Error.Title)
			}
			api.AssertNotCalled(t, "StopTask", mock.Anything, mock.Anything)
		})
	}
}

func TestEcsTaskStopActionForwardsError(t *testing.T) {
	// Given
	api := new(ecsClientApiMock)
	api.On("DescribeTasks", mock.Anything, mock.Anything).Return(&ecs.DescribeTasksOutput{
		Tasks: []types.Task{
			{
				LastStatus: new("RUNNING"),
			},
		},
	})
	api.On("StopTask", mock.Anything, mock.MatchedBy(func(params *ecs.StopTaskInput) bool {
		require.Equal(t, "my-task-arn", *params.Task)
		require.Equal(t, "my-cluster-arn", *params.Cluster)
		return true
	})).Return(&ecs.StopTaskOutput{}, errors.New("expected"))
	action := ecsTaskStopAction{clientProvider: func(account string, region string, role *string) (ecsTaskStopApi, error) {
		return api, nil
	}}

	// When
	result, err := action.Start(context.Background(), &TaskStopState{
		Account:    "42",
		ClusterArn: "my-cluster-arn",
		TaskArn:    "my-task-arn",
	})

	// Then
	assert.ErrorContains(t, err, "Failed to stop ECS task \"my-task-arn\"")
	assert.Nil(t, result)

	api.AssertExpectations(t)
}

func TestEcsTaskStopAction_Start_leavesOutMissingStatus(t *testing.T) {
	outputs := map[string]*ecs.StopTaskOutput{
		"no task":           {},
		"no status":         {Task: &types.Task{DesiredStatus: new("STOPPED")}},
		"no desired status": {Task: &types.Task{LastStatus: new("RUNNING")}},
	}
	for name, output := range outputs {
		t.Run(name, func(t *testing.T) {
			api := new(ecsClientApiMock)
			api.On("StopTask", mock.Anything, mock.Anything).Return(output, nil)
			api.On("DescribeTasks", mock.Anything, mock.Anything).Return(&ecs.DescribeTasksOutput{
				Tasks: []types.Task{{LastStatus: new("RUNNING")}},
			})
			action := ecsTaskStopAction{clientProvider: func(account string, region string, role *string) (ecsTaskStopApi, error) {
				return api, nil
			}}

			result, err := action.Start(context.Background(), &TaskStopState{ClusterArn: "my-cluster-arn", TaskArn: "my-task-arn"})

			require.NoError(t, err)
			assert.Equal(t, "Stop of ECS task my-task-arn triggered", (*result.Messages)[0].Message)
		})
	}
}
