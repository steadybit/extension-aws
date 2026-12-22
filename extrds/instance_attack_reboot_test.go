// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2023 Steadybit GmbH

package extrds

import (
	"context"
	"errors"
	"github.com/aws/aws-sdk-go-v2/service/rds"
	"github.com/aws/aws-sdk-go-v2/service/rds/types"
	"github.com/steadybit/action-kit/go/action_kit_api/v2"
	"github.com/steadybit/extension-kit/extutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestPrepareInstanceReboot(t *testing.T) {
	// Given
	requestBody := extutil.JsonMangle(action_kit_api.PrepareActionRequestBody{
		Config: map[string]any{
			"force-failover": true,
		},
		Target: new(action_kit_api.Target{
			Attributes: map[string][]string{
				"aws.rds.instance.id": {"my-instance"},
				"aws.account":         {"42"},
				"aws.region":          {"us-west-1"},
			},
		}),
	})

	attack := rdsInstanceRebootAttack{}
	state := attack.NewEmptyState()

	// When
	_, err := attack.Prepare(context.Background(), &state, requestBody)

	// Then
	assert.NoError(t, err)
	assert.Equal(t, "my-instance", state.DBInstanceIdentifier)
	assert.Equal(t, "42", state.Account)
	assert.Equal(t, "us-west-1", state.Region)
	assert.Equal(t, true, state.ForceFailover)
}

func TestStartInstanceReboot(t *testing.T) {
	// Given
	api := new(rdsDBInstanceApiMock)
	api.On("RebootDBInstance", mock.Anything, mock.MatchedBy(func(params *rds.RebootDBInstanceInput) bool {
		require.Equal(t, "dev-db", *params.DBInstanceIdentifier)
		require.Equal(t, true, *params.ForceFailover)
		return true
	}), mock.Anything).Return(&rds.RebootDBInstanceOutput{DBInstance: &types.DBInstance{DBInstanceStatus: new("rebooting")}}, nil)
	state := RdsInstanceAttackState{
		DBInstanceIdentifier: "dev-db",
		Account:              "42",
		Region:               "us-west-1",
		ForceFailover:        true,
	}
	action := rdsInstanceRebootAttack{clientProvider: func(account string, region string, role *string) (rdsDBInstanceApi, error) {
		return api, nil
	}}

	// When
	result, err := action.Start(context.Background(), &state)

	// Then
	assert.NoError(t, err)
	api.AssertExpectations(t)
	require.NotNil(t, result)
	assert.Equal(t, `Database instance dev-db reboot triggered; AWS reports the instance status "rebooting"`, (*result.Messages)[0].Message)
}

func TestStartInstanceRebootForwardRebootError(t *testing.T) {
	// Given
	api := new(rdsDBInstanceApiMock)
	api.On("RebootDBInstance", mock.Anything, mock.Anything, mock.Anything).Return(nil, errors.New("expected"))
	state := RdsInstanceAttackState{
		DBInstanceIdentifier: "dev-db",
	}
	action := rdsInstanceRebootAttack{clientProvider: func(account string, region string, role *string) (rdsDBInstanceApi, error) {
		return api, nil
	}}

	// When
	_, err := action.Start(context.Background(), &state)

	// Then
	assert.ErrorContains(t, err, "Failed to reboot database instance")
	api.AssertExpectations(t)
}
