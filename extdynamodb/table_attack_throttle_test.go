// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 Steadybit GmbH

package extdynamodb

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	ddbtypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/aws/smithy-go"
	"github.com/steadybit/action-kit/go/action_kit_api/v2"
	"github.com/steadybit/extension-kit/extutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func newThrottleRequest(read, write int) action_kit_api.PrepareActionRequestBody {
	return extutil.JsonMangle(action_kit_api.PrepareActionRequestBody{
		Config: map[string]any{"readCapacity": read, "writeCapacity": write},
		Target: new(action_kit_api.Target{
			Attributes: map[string][]string{
				"aws.account":                      {"42"},
				"aws.region":                       {"us-east-1"},
				"aws.dynamodb.table.name":          {"my-table"},
				"extension-aws.discovered-by-role": {"arn:role"},
			},
		}),
	})
}

func newThrottleAttack(api *ddbApiMock) tableThrottleAttack {
	return tableThrottleAttack{
		restoreWait:         200 * time.Millisecond,
		restorePollInterval: time.Millisecond,
		clientProvider:      func(account string, region string, role *string) (DynamodbApi, error) { return api, nil },
	}
}

func TestThrottlePrepareCapturesTableAndGsiCapacity(t *testing.T) {
	api := new(ddbApiMock)
	api.On("DescribeTable", mock.Anything, mock.Anything).Return(&dynamodb.DescribeTableOutput{
		Table: &ddbtypes.TableDescription{
			TableName:          aws.String("my-table"),
			BillingModeSummary: &ddbtypes.BillingModeSummary{BillingMode: ddbtypes.BillingModeProvisioned},
			ProvisionedThroughput: &ddbtypes.ProvisionedThroughputDescription{
				ReadCapacityUnits:  aws.Int64(100),
				WriteCapacityUnits: aws.Int64(50),
			},
			GlobalSecondaryIndexes: []ddbtypes.GlobalSecondaryIndexDescription{
				{
					IndexName: aws.String("gsi-1"),
					ProvisionedThroughput: &ddbtypes.ProvisionedThroughputDescription{
						ReadCapacityUnits:  aws.Int64(20),
						WriteCapacityUnits: aws.Int64(10),
					},
				},
			},
		},
	}, nil)
	a := newThrottleAttack(api)
	state := a.NewEmptyState()
	_, err := a.Prepare(context.Background(), &state, newThrottleRequest(1, 1))
	require.NoError(t, err)
	assert.Equal(t, int64(100), state.OriginalReadCapacity)
	assert.Equal(t, int64(50), state.OriginalWriteCapacity)
	assert.Equal(t, [2]int64{20, 10}, state.OriginalGsiCapacity["gsi-1"])
	assert.Equal(t, int64(1), state.TargetReadCapacity)
	assert.Equal(t, int64(1), state.TargetWriteCapacity)
}

func TestThrottlePrepareRejectsNoOpCapacityChange(t *testing.T) {
	api := new(ddbApiMock)
	api.On("DescribeTable", mock.Anything, mock.Anything).Return(&dynamodb.DescribeTableOutput{
		Table: &ddbtypes.TableDescription{
			TableName:          aws.String("my-table"),
			BillingModeSummary: &ddbtypes.BillingModeSummary{BillingMode: ddbtypes.BillingModeProvisioned},
			ProvisionedThroughput: &ddbtypes.ProvisionedThroughputDescription{
				ReadCapacityUnits:  aws.Int64(1),
				WriteCapacityUnits: aws.Int64(1),
			},
		},
	}, nil)
	a := newThrottleAttack(api)
	state := a.NewEmptyState()
	_, err := a.Prepare(context.Background(), &state, newThrottleRequest(1, 1))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "already equals current capacity")
}

func TestThrottlePrepareAllowsNoOpWhenGsiNeedsChange(t *testing.T) {
	api := new(ddbApiMock)
	api.On("DescribeTable", mock.Anything, mock.Anything).Return(&dynamodb.DescribeTableOutput{
		Table: &ddbtypes.TableDescription{
			TableName:          aws.String("my-table"),
			BillingModeSummary: &ddbtypes.BillingModeSummary{BillingMode: ddbtypes.BillingModeProvisioned},
			ProvisionedThroughput: &ddbtypes.ProvisionedThroughputDescription{
				ReadCapacityUnits:  aws.Int64(1),
				WriteCapacityUnits: aws.Int64(1),
			},
			GlobalSecondaryIndexes: []ddbtypes.GlobalSecondaryIndexDescription{
				{
					IndexName: aws.String("gsi-1"),
					ProvisionedThroughput: &ddbtypes.ProvisionedThroughputDescription{
						ReadCapacityUnits:  aws.Int64(10),
						WriteCapacityUnits: aws.Int64(10),
					},
				},
			},
		},
	}, nil)
	a := newThrottleAttack(api)
	state := a.NewEmptyState()
	_, err := a.Prepare(context.Background(), &state, newThrottleRequest(1, 1))
	require.NoError(t, err)
}

func TestThrottlePrepareRejectsPayPerRequest(t *testing.T) {
	api := new(ddbApiMock)
	api.On("DescribeTable", mock.Anything, mock.Anything).Return(&dynamodb.DescribeTableOutput{
		Table: &ddbtypes.TableDescription{
			TableName:          aws.String("my-table"),
			BillingModeSummary: &ddbtypes.BillingModeSummary{BillingMode: ddbtypes.BillingModePayPerRequest},
		},
	}, nil)
	a := newThrottleAttack(api)
	state := a.NewEmptyState()
	_, err := a.Prepare(context.Background(), &state, newThrottleRequest(1, 1))
	require.Error(t, err)
}

func TestThrottleStartUpdatesTableAndGsis(t *testing.T) {
	api := new(ddbApiMock)
	api.On("UpdateTable", mock.Anything, mock.MatchedBy(func(p *dynamodb.UpdateTableInput) bool {
		require.Equal(t, "my-table", aws.ToString(p.TableName))
		require.NotNil(t, p.ProvisionedThroughput)
		require.Equal(t, int64(1), aws.ToInt64(p.ProvisionedThroughput.ReadCapacityUnits))
		require.Equal(t, int64(2), aws.ToInt64(p.ProvisionedThroughput.WriteCapacityUnits))
		require.Len(t, p.GlobalSecondaryIndexUpdates, 1)
		require.Equal(t, "gsi-1", aws.ToString(p.GlobalSecondaryIndexUpdates[0].Update.IndexName))
		require.Equal(t, int64(1), aws.ToInt64(p.GlobalSecondaryIndexUpdates[0].Update.ProvisionedThroughput.ReadCapacityUnits))
		require.Equal(t, int64(2), aws.ToInt64(p.GlobalSecondaryIndexUpdates[0].Update.ProvisionedThroughput.WriteCapacityUnits))
		return true
	})).Return(&dynamodb.UpdateTableOutput{}, nil)
	a := newThrottleAttack(api)
	state := TableThrottleAttackState{
		TableName: "my-table", Account: "42", Region: "us-east-1",
		OriginalReadCapacity: 100, OriginalWriteCapacity: 50,
		OriginalGsiCapacity: map[string][2]int64{"gsi-1": {20, 10}},
		TargetReadCapacity:  1, TargetWriteCapacity: 2,
	}
	_, err := a.Start(context.Background(), &state)
	require.NoError(t, err)
	api.AssertExpectations(t)
}

func throttledState() TableThrottleAttackState {
	return TableThrottleAttackState{
		TableName:            "my-table",
		OriginalReadCapacity: 100, OriginalWriteCapacity: 50,
		OriginalGsiCapacity: map[string][2]int64{"gsi-1": {20, 10}},
		TargetReadCapacity:  1, TargetWriteCapacity: 1,
		ThrottleRequested: true,
	}
}

func table(status ddbtypes.TableStatus, read, write, gsiRead, gsiWrite int64) *dynamodb.DescribeTableOutput {
	throughput := func(read, write int64) *ddbtypes.ProvisionedThroughputDescription {
		return &ddbtypes.ProvisionedThroughputDescription{ReadCapacityUnits: aws.Int64(read), WriteCapacityUnits: aws.Int64(write)}
	}
	return &dynamodb.DescribeTableOutput{Table: &ddbtypes.TableDescription{
		TableStatus:           status,
		ProvisionedThroughput: throughput(read, write),
		GlobalSecondaryIndexes: []ddbtypes.GlobalSecondaryIndexDescription{
			{IndexName: aws.String("gsi-1"), IndexStatus: ddbtypes.IndexStatus(status), ProvisionedThroughput: throughput(gsiRead, gsiWrite)},
		},
	}}
}

var (
	updatingTable  = table(ddbtypes.TableStatusUpdating, 100, 50, 20, 10)
	throttledTable = table(ddbtypes.TableStatusActive, 1, 1, 1, 1)
	originalTable  = table(ddbtypes.TableStatusActive, 100, 50, 20, 10)
	scaledTable    = table(ddbtypes.TableStatusActive, 7, 7, 20, 10)

	errInUse    = &ddbtypes.ResourceInUseException{}
	errNoChange = &smithy.GenericAPIError{Code: "ValidationException", Message: "The provisioned throughput for the table will not change."}
)

// describe lets DescribeTable return the given tables one after the other; the last one is returned forever.
func describe(api *ddbApiMock, tables ...*dynamodb.DescribeTableOutput) {
	for i, out := range tables {
		call := api.On("DescribeTable", mock.Anything, mock.Anything).Return(out, nil)
		if i < len(tables)-1 {
			call.Once()
		}
	}
}

func TestThrottleStatusReportsAppliedCapacityOnce(t *testing.T) {
	api := new(ddbApiMock)
	describe(api, originalTable, updatingTable, throttledTable)
	a := newThrottleAttack(api)
	state := throttledState()

	for range 2 {
		result, err := a.Status(context.Background(), &state)
		require.NoError(t, err)
		assert.False(t, result.Completed)
		assert.Nil(t, result.Messages)
	}

	result, err := a.Status(context.Background(), &state)
	require.NoError(t, err)
	assert.False(t, result.Completed)
	require.NotNil(t, result.Messages)
	assert.Equal(t, "Throttled table my-table to RCU=1 WCU=1", (*result.Messages)[0].Message)

	result, err = a.Status(context.Background(), &state)
	require.NoError(t, err)
	assert.Nil(t, result.Messages)
	api.AssertNumberOfCalls(t, "DescribeTable", 3)
}

func TestThrottleStatusFailsAtThirdFailedRead(t *testing.T) {
	api := new(ddbApiMock)
	api.On("DescribeTable", mock.Anything, mock.Anything).Return(nil, errors.New("unavailable"))
	a := newThrottleAttack(api)
	state := throttledState()
	for range 2 {
		result, err := a.Status(context.Background(), &state)
		require.NoError(t, err)
		assert.False(t, result.Completed)
	}
	_, err := a.Status(context.Background(), &state)
	assert.ErrorContains(t, err, "Failed to describe DynamoDB table my-table")
}

func TestThrottleStop(t *testing.T) {
	tests := []struct {
		name string
		// tables DescribeTable returns, the last one forever
		tables []*dynamodb.DescribeTableOutput
		// updates are the answers to UpdateTable, the last one forever
		updates     []error
		notStarted  bool
		wantUpdates int
		wantErr     string
	}{
		{name: "waits until the capacity is restored", tables: []*dynamodb.DescribeTableOutput{throttledTable, throttledTable, updatingTable, originalTable}, updates: []error{nil}, wantUpdates: 1},
		{name: "waits for a running throttling first", tables: []*dynamodb.DescribeTableOutput{updatingTable, throttledTable, updatingTable, originalTable}, updates: []error{nil}, wantUpdates: 1},
		{name: "outdated read right after the start", tables: []*dynamodb.DescribeTableOutput{originalTable, updatingTable, throttledTable, updatingTable, originalTable}, updates: []error{errInUse, nil}, wantUpdates: 2},
		{name: "restored by an earlier stop", tables: []*dynamodb.DescribeTableOutput{originalTable}, updates: []error{errNoChange}, wantUpdates: 1},
		{name: "throttling was never requested", tables: []*dynamodb.DescribeTableOutput{originalTable}, notStarted: true},
		{name: "autoscaler changes the restored capacity", tables: []*dynamodb.DescribeTableOutput{throttledTable, updatingTable, scaledTable}, updates: []error{nil}, wantUpdates: 1},
		{name: "still updating when the time is up", tables: []*dynamodb.DescribeTableOutput{throttledTable, updatingTable}, updates: []error{nil}, wantUpdates: 1, wantErr: "still updating the table"},
		{name: "rejected", tables: []*dynamodb.DescribeTableOutput{throttledTable}, updates: []error{errors.New("denied")}, wantUpdates: 1, wantErr: "denied"},
		{name: "validation error on a throttled table", tables: []*dynamodb.DescribeTableOutput{throttledTable}, updates: []error{errNoChange}, wantUpdates: 1, wantErr: "will not change"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			api := new(ddbApiMock)
			describe(api, tt.tables...)
			for i, err := range tt.updates {
				call := api.On("UpdateTable", mock.Anything, mock.MatchedBy(func(p *dynamodb.UpdateTableInput) bool {
					gsi := p.GlobalSecondaryIndexUpdates[0].Update.ProvisionedThroughput
					return aws.ToInt64(p.ProvisionedThroughput.ReadCapacityUnits) == 100 && aws.ToInt64(p.ProvisionedThroughput.WriteCapacityUnits) == 50 &&
						aws.ToInt64(gsi.ReadCapacityUnits) == 20 && aws.ToInt64(gsi.WriteCapacityUnits) == 10
				})).Return(&dynamodb.UpdateTableOutput{}, err)
				if i < len(tt.updates)-1 {
					call.Once()
				}
			}
			a := newThrottleAttack(api)
			state := throttledState()
			state.ThrottleRequested = !tt.notStarted

			result, err := a.Stop(context.Background(), &state)

			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
			} else {
				require.NoError(t, err)
				assert.Equal(t, "Restored table my-table capacity to RCU=100 WCU=50", (*result.Messages)[0].Message)
			}
			api.AssertNumberOfCalls(t, "UpdateTable", tt.wantUpdates)
		})
	}
}

func TestThrottleStopFailsIfTableCannotBeRead(t *testing.T) {
	api := new(ddbApiMock)
	api.On("DescribeTable", mock.Anything, mock.Anything).Return(nil, errors.New("unavailable"))
	a := newThrottleAttack(api)
	state := throttledState()
	_, err := a.Stop(context.Background(), &state)
	assert.ErrorContains(t, err, "unavailable")
	api.AssertNotCalled(t, "UpdateTable", mock.Anything, mock.Anything)
}

func TestThrottleStartForwardsError(t *testing.T) {
	api := new(ddbApiMock)
	api.On("UpdateTable", mock.Anything, mock.Anything).Return(nil, errors.New("boom"))
	a := newThrottleAttack(api)
	state := TableThrottleAttackState{TableName: "t", TargetReadCapacity: 1, TargetWriteCapacity: 1}
	_, err := a.Start(context.Background(), &state)
	assert.Error(t, err)
}
