// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2023 Steadybit GmbH

package extec2

import (
	"context"
	"errors"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/steadybit/action-kit/go/action_kit_api/v2"
	extension_kit "github.com/steadybit/extension-kit"
	"github.com/steadybit/extension-kit/extutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestEc2InstanceStateAction_Prepare(t *testing.T) {
	action := ec2InstanceStateAction{}

	tests := []struct {
		name        string
		requestBody action_kit_api.PrepareActionRequestBody
		wantedError error
		wantedState *InstanceStateChangeState
	}{
		{
			name: "Should return config",
			requestBody: extutil.JsonMangle(action_kit_api.PrepareActionRequestBody{
				Config: map[string]any{
					"action": "stop",
				},
				Target: new(action_kit_api.Target{
					Attributes: map[string][]string{
						"aws-ec2.instance.id": {"my-instance"},
						"aws.account":         {"42"},
						"aws.region":          {"us-west-1"},
					},
				}),
			}),

			wantedState: &InstanceStateChangeState{
				Account:    "42",
				Action:     "stop",
				Region:     "us-west-1",
				InstanceId: "my-instance",
			},
		},
		{
			name: "Should return error if action is missing",
			requestBody: extutil.JsonMangle(action_kit_api.PrepareActionRequestBody{
				Config: map[string]any{},
				Target: new(action_kit_api.Target{
					Attributes: map[string][]string{
						"aws-ec2.instance.id": {"my-instance"},
						"aws.account":         {"42"},
						"aws.region":          {"us-west-1"},
					},
				}),
			}),
			wantedError: extension_kit.ToError("Missing attack action parameter", nil),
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
				assert.Equal(t, tt.wantedState.InstanceId, state.InstanceId)
				assert.EqualValues(t, tt.wantedState.Action, state.Action)
			}
		})
	}
}

type ec2ClientApiMock struct {
	mock.Mock
}

func (m *ec2ClientApiMock) StopInstances(ctx context.Context, params *ec2.StopInstancesInput, _ ...func(*ec2.Options)) (*ec2.StopInstancesOutput, error) {
	args := m.Called(ctx, params)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*ec2.StopInstancesOutput), args.Error(1)
}

func (m *ec2ClientApiMock) TerminateInstances(ctx context.Context, params *ec2.TerminateInstancesInput, _ ...func(*ec2.Options)) (*ec2.TerminateInstancesOutput, error) {
	args := m.Called(ctx, params)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*ec2.TerminateInstancesOutput), args.Error(1)
}

func (m *ec2ClientApiMock) RebootInstances(ctx context.Context, params *ec2.RebootInstancesInput, _ ...func(*ec2.Options)) (*ec2.RebootInstancesOutput, error) {
	args := m.Called(ctx, params)
	return nil, args.Error(1)
}

func (m *ec2ClientApiMock) StartInstances(ctx context.Context, params *ec2.StartInstancesInput, optFns ...func(*ec2.Options)) (*ec2.StartInstancesOutput, error) {
	args := m.Called(ctx, params)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*ec2.StartInstancesOutput), args.Error(1)
}

func TestEc2InstanceStateAction_Stop(t *testing.T) {
	// Given
	api := new(ec2ClientApiMock)
	api.On("StopInstances", mock.Anything, mock.MatchedBy(func(params *ec2.StopInstancesInput) bool {
		require.Equal(t, "dev-worker-1", params.InstanceIds[0])
		require.Equal(t, false, *params.Hibernate)
		return true
	})).Return(nil, nil)

	action := ec2InstanceStateAction{clientProvider: func(account string, region string, role *string) (ec2InstanceStateChangeApi, error) {
		return api, nil
	}}

	// When
	result, err := action.Start(context.Background(), &InstanceStateChangeState{
		Account:    "42",
		Region:     "us-west-1",
		InstanceId: "dev-worker-1",
		Action:     "stop",
	})

	// Then
	assert.NoError(t, err)
	assert.Nil(t, result)

	api.AssertExpectations(t)
}

func TestEc2InstanceStateAction_Hibernate(t *testing.T) {
	// Given
	api := new(ec2ClientApiMock)
	api.On("StopInstances", mock.Anything, mock.MatchedBy(func(params *ec2.StopInstancesInput) bool {
		require.Equal(t, "dev-worker-1", params.InstanceIds[0])
		require.Equal(t, true, *params.Hibernate)
		return true
	})).Return(nil, nil)
	action := ec2InstanceStateAction{clientProvider: func(account string, region string, role *string) (ec2InstanceStateChangeApi, error) {
		return api, nil
	}}

	// When
	result, err := action.Start(context.Background(), &InstanceStateChangeState{
		Account:    "42",
		Region:     "us-west-1",
		InstanceId: "dev-worker-1",
		Action:     "hibernate",
	})

	// Then
	assert.NoError(t, err)
	assert.Nil(t, result)

	api.AssertExpectations(t)
}

func TestEc2InstanceStateAction_Terminate(t *testing.T) {
	// Given
	api := new(ec2ClientApiMock)
	api.On("TerminateInstances", mock.Anything, mock.MatchedBy(func(params *ec2.TerminateInstancesInput) bool {
		require.Equal(t, "dev-worker-1", params.InstanceIds[0])
		return true
	})).Return(nil, nil)
	action := ec2InstanceStateAction{clientProvider: func(account string, region string, role *string) (ec2InstanceStateChangeApi, error) {
		return api, nil
	}}

	// When
	result, err := action.Start(context.Background(), &InstanceStateChangeState{
		Account:    "42",
		Region:     "us-west-1",
		InstanceId: "dev-worker-1",
		Action:     "terminate",
	})

	// Then
	assert.NoError(t, err)
	assert.Nil(t, result)

	api.AssertExpectations(t)
}

func TestEc2InstanceStateAction_Reboot(t *testing.T) {
	// Given
	api := new(ec2ClientApiMock)
	api.On("RebootInstances", mock.Anything, mock.MatchedBy(func(params *ec2.RebootInstancesInput) bool {
		require.Equal(t, "dev-worker-1", params.InstanceIds[0])
		return true
	})).Return(nil, nil)
	action := ec2InstanceStateAction{clientProvider: func(account string, region string, role *string) (ec2InstanceStateChangeApi, error) {
		return api, nil
	}}

	// When
	result, err := action.Start(context.Background(), &InstanceStateChangeState{
		Account:    "42",
		Region:     "us-west-1",
		InstanceId: "dev-worker-1",
		Action:     "reboot",
	})

	// Then
	assert.NoError(t, err)
	assert.Nil(t, result)

	api.AssertExpectations(t)
}

func TestEc2InstanceStateAction_Start(t *testing.T) {
	// Given
	api := new(ec2ClientApiMock)
	api.On("StartInstances", mock.Anything, mock.MatchedBy(func(params *ec2.StartInstancesInput) bool {
		require.Equal(t, "dev-worker-1", params.InstanceIds[0])
		return true
	})).Return(nil, nil)
	action := ec2InstanceStateAction{clientProvider: func(account string, region string, role *string) (ec2InstanceStateChangeApi, error) {
		return api, nil
	}}

	// When
	result, err := action.Start(context.Background(), &InstanceStateChangeState{
		Account:    "42",
		Region:     "us-west-1",
		InstanceId: "dev-worker-1",
		Action:     "start",
	})

	// Then
	assert.NoError(t, err)
	assert.Nil(t, result)

	api.AssertExpectations(t)
}

func TestStartInstanceStateChangeForwardsError(t *testing.T) {
	// Given
	api := new(ec2ClientApiMock)
	api.On("RebootInstances", mock.Anything, mock.MatchedBy(func(params *ec2.RebootInstancesInput) bool {
		require.Equal(t, "dev-worker-1", params.InstanceIds[0])
		return true
	})).Return(nil, errors.New("expected"))
	action := ec2InstanceStateAction{clientProvider: func(account string, region string, role *string) (ec2InstanceStateChangeApi, error) {
		return api, nil
	}}

	// When
	result, err := action.Start(context.Background(), &InstanceStateChangeState{
		Account:    "42",
		Region:     "us-west-1",
		InstanceId: "dev-worker-1",
		Action:     "reboot",
	})

	// Then
	assert.ErrorContains(t, err, "Failed to execute state change attack")
	assert.Nil(t, result)

	api.AssertExpectations(t)
}

func TestEc2InstanceStateAction_UnknownAction(t *testing.T) {
	// Given
	api := new(ec2ClientApiMock)
	action := ec2InstanceStateAction{clientProvider: func(account string, region string, role *string) (ec2InstanceStateChangeApi, error) {
		return api, nil
	}}

	// When
	result, err := action.Start(context.Background(), &InstanceStateChangeState{
		Account:    "42",
		Region:     "us-west-1",
		InstanceId: "dev-worker-1",
		Action:     "unsupported",
	})

	// Then
	assert.ErrorContains(t, err, "Unknown state change attack \"unsupported\" for instance \"dev-worker-1\"")
	assert.Nil(t, result)

	api.AssertExpectations(t)
}

func TestEc2InstanceStateAction_reportsStateChange(t *testing.T) {
	change := func(before, now types.InstanceStateName) []types.InstanceStateChange {
		return []types.InstanceStateChange{{
			InstanceId:    new("dev-worker-1"),
			PreviousState: &types.InstanceState{Name: before},
			CurrentState:  &types.InstanceState{Name: now},
		}}
	}
	tests := []struct {
		action  string
		call    string
		output  any
		level   action_kit_api.MessageLevel
		message string
	}{
		{"stop", "StopInstances", &ec2.StopInstancesOutput{StoppingInstances: change("running", "stopping")}, action_kit_api.Info, `EC2 instance dev-worker-1 changed from "running" to "stopping".`},
		{"hibernate", "StopInstances", &ec2.StopInstancesOutput{StoppingInstances: change("stopped", "stopped")}, action_kit_api.Warn, `EC2 instance dev-worker-1 was already in state "stopped"; the request changed nothing.`},
		{"terminate", "TerminateInstances", &ec2.TerminateInstancesOutput{TerminatingInstances: change("running", "shutting-down")}, action_kit_api.Info, `EC2 instance dev-worker-1 changed from "running" to "shutting-down".`},
		{"start", "StartInstances", &ec2.StartInstancesOutput{StartingInstances: change("stopped", "pending")}, action_kit_api.Info, `EC2 instance dev-worker-1 changed from "stopped" to "pending".`},
	}
	for _, tt := range tests {
		t.Run(tt.action, func(t *testing.T) {
			api := new(ec2ClientApiMock)
			api.On(tt.call, mock.Anything, mock.Anything).Return(tt.output, nil)
			action := ec2InstanceStateAction{clientProvider: func(account string, region string, role *string) (ec2InstanceStateChangeApi, error) {
				return api, nil
			}}

			result, err := action.Start(context.Background(), &InstanceStateChangeState{InstanceId: "dev-worker-1", Action: tt.action})

			require.NoError(t, err)
			require.Len(t, *result.Messages, 1)
			assert.Equal(t, tt.level, *(*result.Messages)[0].Level)
			assert.Equal(t, tt.message, (*result.Messages)[0].Message)
		})
	}
}
