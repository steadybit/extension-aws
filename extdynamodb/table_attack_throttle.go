// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 Steadybit GmbH

package extdynamodb

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	ddbtypes "github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
	"github.com/aws/smithy-go"
	"github.com/rs/zerolog/log"
	"github.com/steadybit/action-kit/go/action_kit_api/v2"
	"github.com/steadybit/action-kit/go/action_kit_sdk"
	"github.com/steadybit/extension-aws/v2/utils"
	extension_kit "github.com/steadybit/extension-kit"
	"github.com/steadybit/extension-kit/extbuild"
	"github.com/steadybit/extension-kit/extutil"
)

const (
	// maxReadFailures is how many reads of the table may fail in a row before the step reports an error.
	maxReadFailures = 3
	// restoreWait is how long Stop waits for AWS to restore the capacity. It stays below the agent's 30-second limit per call.
	restoreWait = 20 * time.Second
	// restorePollInterval is the time between two reads of the table while Stop waits.
	restorePollInterval = 2 * time.Second
)

type tableThrottleAttack struct {
	clientProvider      func(account string, region string, role *string) (DynamodbApi, error)
	restoreWait         time.Duration
	restorePollInterval time.Duration
}

var (
	_ action_kit_sdk.Action[TableThrottleAttackState]           = (*tableThrottleAttack)(nil)
	_ action_kit_sdk.ActionWithStatus[TableThrottleAttackState] = (*tableThrottleAttack)(nil)
	_ action_kit_sdk.ActionWithStop[TableThrottleAttackState]   = (*tableThrottleAttack)(nil)
)

func NewTableThrottleAttack() action_kit_sdk.ActionWithStop[TableThrottleAttackState] {
	return &tableThrottleAttack{
		restoreWait:         restoreWait,
		restorePollInterval: restorePollInterval,
		clientProvider: func(account string, region string, role *string) (DynamodbApi, error) {
			awsAccess, err := utils.GetAwsAccess(account, region, role)
			if err != nil {
				return nil, err
			}
			return dynamodb.NewFromConfig(awsAccess.AwsConfig), nil
		},
	}
}

func (a *tableThrottleAttack) NewEmptyState() TableThrottleAttackState {
	return TableThrottleAttackState{}
}

func (a *tableThrottleAttack) Describe() action_kit_api.ActionDescription {
	return action_kit_api.ActionDescription{
		Id:    fmt.Sprintf("%s.throttle", tableTargetId),
		Label: "Change read/write table capacity",
		Description: "Temporarily lowers a PROVISIONED-mode DynamoDB table's read + write capacity (and the capacity of each GSI) to force ProvisionedThroughputExceededException. " +
			"Validates client retry / backoff logic and circuit breakers. Original capacities are restored on stop. " +
			"Tables in PAY_PER_REQUEST mode are not supported (no fixed capacity to lower). If the table has Application Auto Scaling, the autoscaler will eventually scale back up; " +
			"the attack still exercises the throttle path during the autoscaler's reaction window.",
		Version: extbuild.GetSemverVersionStringOrUnknown(),
		Icon:    new(dynamodbIcon),
		TargetSelection: new(action_kit_api.TargetSelection{
			TargetType: tableTargetId,
			SelectionTemplates: new([]action_kit_api.TargetSelectionTemplate{
				{
					Label:       "Table name",
					Description: new("Find DynamoDB table by name"),
					Query:       "aws.dynamodb.table.name=\"\"",
				},
			}),
		}),
		Technology:  new("AWS"),
		Category:    new("DynamoDB"),
		TimeControl: action_kit_api.TimeControlExternal,
		Kind:        action_kit_api.Attack,
		Parameters: []action_kit_api.ActionParameter{
			{
				Name:         "duration",
				Label:        "Duration",
				Description:  new("How long the lowered capacity stays in effect. Originals restored on stop."),
				Type:         action_kit_api.ActionParameterTypeDuration,
				DefaultValue: new("60s"),
				Order:        new(1),
				Required:     new(true),
			},
			{
				Name:         "readCapacity",
				Label:        "Target read capacity (RCU)",
				Description:  new("New ReadCapacityUnits for the table and each GSI. Use 1 for aggressive throttling."),
				Type:         action_kit_api.ActionParameterTypeInteger,
				DefaultValue: new("1"),
				Order:        new(2),
				Required:     new(true),
				MinValue:     new(1),
			},
			{
				Name:         "writeCapacity",
				Label:        "Target write capacity (WCU)",
				Description:  new("New WriteCapacityUnits for the table and each GSI. Use 1 for aggressive throttling."),
				Type:         action_kit_api.ActionParameterTypeInteger,
				DefaultValue: new("1"),
				Order:        new(3),
				Required:     new(true),
				MinValue:     new(1),
			},
		},
		Status: &action_kit_api.MutatingEndpointReferenceWithCallInterval{
			CallInterval: new("5s"),
		},
		Stop: new(action_kit_api.MutatingEndpointReference{}),
	}
}

func (a *tableThrottleAttack) Prepare(ctx context.Context, state *TableThrottleAttackState, request action_kit_api.PrepareActionRequestBody) (*action_kit_api.PrepareResult, error) {
	state.Account = extutil.MustHaveValue(request.Target.Attributes, "aws.account")[0]
	state.Region = extutil.MustHaveValue(request.Target.Attributes, "aws.region")[0]
	state.TableName = extutil.MustHaveValue(request.Target.Attributes, "aws.dynamodb.table.name")[0]
	state.DiscoveredByRole = utils.GetOptionalTargetAttribute(request.Target.Attributes, "extension-aws.discovered-by-role")

	read := int64(extutil.ToInt(request.Config["readCapacity"]))
	write := int64(extutil.ToInt(request.Config["writeCapacity"]))
	if read < 1 || write < 1 {
		return nil, extension_kit.ToError("readCapacity and writeCapacity must be >= 1", nil)
	}
	state.TargetReadCapacity = read
	state.TargetWriteCapacity = write

	client, err := a.clientProvider(state.Account, state.Region, state.DiscoveredByRole)
	if err != nil {
		return nil, extension_kit.ToError(fmt.Sprintf("Failed to initialize DynamoDB client for AWS account %s", state.Account), err)
	}
	out, err := client.DescribeTable(ctx, &dynamodb.DescribeTableInput{TableName: aws.String(state.TableName)})
	if err != nil {
		return nil, extension_kit.ToError(fmt.Sprintf("Failed to describe DynamoDB table %s", state.TableName), err)
	}
	if out.Table == nil {
		return nil, extension_kit.ToError(fmt.Sprintf("DynamoDB table %s not found", state.TableName), nil)
	}

	// PAY_PER_REQUEST tables have no fixed capacity; reject.
	if out.Table.BillingModeSummary != nil && out.Table.BillingModeSummary.BillingMode == ddbtypes.BillingModePayPerRequest {
		return nil, extension_kit.ExtensionError{Title: fmt.Sprintf("DynamoDB table %s is in PAY_PER_REQUEST mode", state.TableName), Detail: new("The throttle attack only supports PROVISIONED tables.")}
	}

	if pt := out.Table.ProvisionedThroughput; pt != nil {
		state.OriginalReadCapacity = aws.ToInt64(pt.ReadCapacityUnits)
		state.OriginalWriteCapacity = aws.ToInt64(pt.WriteCapacityUnits)
	}
	state.OriginalGsiCapacity = make(map[string][2]int64)
	for _, gsi := range out.Table.GlobalSecondaryIndexes {
		if gsi.IndexName == nil || gsi.ProvisionedThroughput == nil {
			continue
		}
		state.OriginalGsiCapacity[*gsi.IndexName] = [2]int64{
			aws.ToInt64(gsi.ProvisionedThroughput.ReadCapacityUnits),
			aws.ToInt64(gsi.ProvisionedThroughput.WriteCapacityUnits),
		}
	}

	// Reject up front if the requested capacity matches the current capacity for both the table and
	// every GSI. AWS UpdateTable rejects no-op throughput changes with ValidationException; surfacing
	// that as a Prepare error is clearer than letting it fail mid-experiment at Start.
	if state.TargetReadCapacity == state.OriginalReadCapacity && state.TargetWriteCapacity == state.OriginalWriteCapacity {
		needsGsiChange := false
		for _, rw := range state.OriginalGsiCapacity {
			if rw[0] != state.TargetReadCapacity || rw[1] != state.TargetWriteCapacity {
				needsGsiChange = true
				break
			}
		}
		if !needsGsiChange {
			return nil, extension_kit.ExtensionError{Title: fmt.Sprintf("Target capacity already equals current capacity for table %s", state.TableName), Detail: new(fmt.Sprintf("RCU=%d, WCU=%d. Pick different values to throttle the table.", state.TargetReadCapacity, state.TargetWriteCapacity))}
		}
	}

	return &action_kit_api.PrepareResult{
		Messages: new([]action_kit_api.Message{{
			Level:   extutil.Ptr(action_kit_api.Info),
			Message: fmt.Sprintf("Will throttle table %s to RCU=%d WCU=%d (was RCU=%d WCU=%d) and %d GSI(s) to the same values.", state.TableName, state.TargetReadCapacity, state.TargetWriteCapacity, state.OriginalReadCapacity, state.OriginalWriteCapacity, len(state.OriginalGsiCapacity)),
		}}),
	}, nil
}

func (a *tableThrottleAttack) Start(ctx context.Context, state *TableThrottleAttackState) (*action_kit_api.StartResult, error) {
	client, err := a.clientProvider(state.Account, state.Region, state.DiscoveredByRole)
	if err != nil {
		return nil, extension_kit.ToError(fmt.Sprintf("Failed to initialize DynamoDB client for AWS account %s", state.Account), err)
	}
	if err := updateCapacity(ctx, client, state, state.TargetReadCapacity, state.TargetWriteCapacity, gsiTarget(state, state.TargetReadCapacity, state.TargetWriteCapacity)); err != nil {
		return nil, extension_kit.ToError(fmt.Sprintf("Failed to throttle DynamoDB table %s", state.TableName), err)
	}
	state.ThrottleRequested = true
	return &action_kit_api.StartResult{
		Messages: utils.AppendInfof(nil, "Throttling of table %s to RCU=%d WCU=%d requested; waiting for AWS to apply it.", state.TableName, state.TargetReadCapacity, state.TargetWriteCapacity),
	}, nil
}

// Status reports once that AWS applied the reduced capacity. The step itself ends with its duration.
func (a *tableThrottleAttack) Status(ctx context.Context, state *TableThrottleAttackState) (*action_kit_api.StatusResult, error) {
	if state.ThrottleReported {
		return &action_kit_api.StatusResult{Completed: false}, nil
	}
	table, err := a.readTable(ctx, state)
	if err != nil {
		state.ReadFailures++
		if state.ReadFailures >= maxReadFailures {
			return nil, extension_kit.ToError(fmt.Sprintf("Failed to describe DynamoDB table %s", state.TableName), err)
		}
		log.Warn().Err(err).Msgf("Failed to read DynamoDB table %s (%d of %d failed reads in a row); trying again.", state.TableName, state.ReadFailures, maxReadFailures)
		return &action_kit_api.StatusResult{Completed: false}, nil
	}
	state.ReadFailures = 0
	if !isActive(table) || !hasCapacity(table, state.TargetReadCapacity, state.TargetWriteCapacity, gsiTarget(state, state.TargetReadCapacity, state.TargetWriteCapacity)) {
		return &action_kit_api.StatusResult{Completed: false}, nil
	}
	state.ThrottleReported = true
	return &action_kit_api.StatusResult{
		Completed: false,
		Messages:  utils.AppendInfof(nil, "Throttled table %s to RCU=%d WCU=%d", state.TableName, state.TargetReadCapacity, state.TargetWriteCapacity),
	}, nil
}

// Stop restores the original capacity and waits until AWS has applied it. AWS rejects the change while another one is
// running, e.g. if the step is stopped right after its start; Stop then waits for that one first. If the time is up
// before the capacity is restored, it returns an error, so the agent retries the stop.
func (a *tableThrottleAttack) Stop(ctx context.Context, state *TableThrottleAttackState) (*action_kit_api.StopResult, error) {
	if err := a.restoreCapacity(ctx, state); err != nil {
		log.Error().Err(err).Msgf("Failed to restore DynamoDB table %s capacity", state.TableName)
		return nil, extension_kit.ToError(fmt.Sprintf("Failed to restore capacity on DynamoDB table %s", state.TableName), err)
	}
	return &action_kit_api.StopResult{
		Messages: utils.AppendInfof(nil, "Restored table %s capacity to RCU=%d WCU=%d", state.TableName, state.OriginalReadCapacity, state.OriginalWriteCapacity),
	}, nil
}

func (a *tableThrottleAttack) restoreCapacity(ctx context.Context, state *TableThrottleAttackState) error {
	client, err := a.clientProvider(state.Account, state.Region, state.DiscoveredByRole)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, a.restoreWait)
	defer cancel()

	requested := false // AWS accepted the restore in this call
	updating := false  // the table was seen updating after that
	var lastErr error
	for {
		table, err := describeTable(ctx, client, state.TableName)
		if err != nil {
			lastErr = err
		} else if !isActive(table) {
			updating = requested
			lastErr = nil
		} else {
			restored := hasCapacity(table, state.OriginalReadCapacity, state.OriginalWriteCapacity, state.OriginalGsiCapacity)
			switch {
			case restored && (requested || !state.ThrottleRequested):
				return nil
			case requested && updating:
				// AWS applied the restore, but the autoscaler has changed the capacity again since.
				return nil
			case !requested:
				// Also sent if the table looks restored: the read may be older than the throttling that was just requested.
				err := updateCapacity(ctx, client, state, state.OriginalReadCapacity, state.OriginalWriteCapacity, state.OriginalGsiCapacity)
				switch {
				case err == nil:
					requested = true
					lastErr = nil
				case isResourceInUse(err):
					lastErr = err
				case restored && isValidationError(err):
					// AWS rejects a change to the capacity the table already has: an earlier stop restored it.
					return nil
				default:
					return err
				}
			}
		}
		select {
		case <-ctx.Done():
			if lastErr != nil {
				return fmt.Errorf("the capacity wasn't restored within %s: %w", a.restoreWait, lastErr)
			}
			return fmt.Errorf("AWS is still updating the table after %s", a.restoreWait)
		case <-time.After(a.restorePollInterval):
		}
	}
}

func isResourceInUse(err error) bool {
	var inUse *ddbtypes.ResourceInUseException
	return errors.As(err, &inUse)
}

func isValidationError(err error) bool {
	var apiErr smithy.APIError
	return errors.As(err, &apiErr) && apiErr.ErrorCode() == "ValidationException"
}

func (a *tableThrottleAttack) readTable(ctx context.Context, state *TableThrottleAttackState) (*ddbtypes.TableDescription, error) {
	client, err := a.clientProvider(state.Account, state.Region, state.DiscoveredByRole)
	if err != nil {
		return nil, err
	}
	return describeTable(ctx, client, state.TableName)
}

func describeTable(ctx context.Context, client DynamodbApi, tableName string) (*ddbtypes.TableDescription, error) {
	out, err := client.DescribeTable(ctx, &dynamodb.DescribeTableInput{TableName: aws.String(tableName)})
	if err != nil {
		return nil, err
	}
	if out.Table == nil {
		return nil, errors.New("AWS returned no table")
	}
	return out.Table, nil
}

// isActive reports whether AWS is neither updating the table nor one of its GSIs.
func isActive(table *ddbtypes.TableDescription) bool {
	for _, gsi := range table.GlobalSecondaryIndexes {
		if gsi.IndexStatus != ddbtypes.IndexStatusActive {
			return false
		}
	}
	return table.TableStatus == ddbtypes.TableStatusActive
}

// hasCapacity reports whether the table has the given capacity and each GSI in gsiCapacity the one given for it.
func hasCapacity(table *ddbtypes.TableDescription, read, write int64, gsiCapacity map[string][2]int64) bool {
	matches := func(pt *ddbtypes.ProvisionedThroughputDescription, read, write int64) bool {
		return pt != nil && aws.ToInt64(pt.ReadCapacityUnits) == read && aws.ToInt64(pt.WriteCapacityUnits) == write
	}
	for _, gsi := range table.GlobalSecondaryIndexes {
		if want, ok := gsiCapacity[aws.ToString(gsi.IndexName)]; ok && !matches(gsi.ProvisionedThroughput, want[0], want[1]) {
			return false
		}
	}
	return matches(table.ProvisionedThroughput, read, write)
}

// gsiTarget builds a per-GSI capacity map setting every GSI to the same (read,write) tuple.
func gsiTarget(state *TableThrottleAttackState, read, write int64) map[string][2]int64 {
	out := make(map[string][2]int64, len(state.OriginalGsiCapacity))
	for name := range state.OriginalGsiCapacity {
		out[name] = [2]int64{read, write}
	}
	return out
}

func updateCapacity(ctx context.Context, client DynamodbApi, state *TableThrottleAttackState, read, write int64, gsiCapacity map[string][2]int64) error {
	input := &dynamodb.UpdateTableInput{
		TableName: aws.String(state.TableName),
		ProvisionedThroughput: &ddbtypes.ProvisionedThroughput{
			ReadCapacityUnits:  aws.Int64(read),
			WriteCapacityUnits: aws.Int64(write),
		},
	}
	if len(gsiCapacity) > 0 {
		updates := make([]ddbtypes.GlobalSecondaryIndexUpdate, 0, len(gsiCapacity))
		for name, rw := range gsiCapacity {
			n := name
			updates = append(updates, ddbtypes.GlobalSecondaryIndexUpdate{
				Update: &ddbtypes.UpdateGlobalSecondaryIndexAction{
					IndexName: &n,
					ProvisionedThroughput: &ddbtypes.ProvisionedThroughput{
						ReadCapacityUnits:  aws.Int64(rw[0]),
						WriteCapacityUnits: aws.Int64(rw[1]),
					},
				},
			})
		}
		input.GlobalSecondaryIndexUpdates = updates
	}
	_, err := client.UpdateTable(ctx, input)
	return err
}
