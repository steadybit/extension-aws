// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2025 Steadybit GmbH

package extecs

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/aws-sdk-go-v2/service/ssm/types"
	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
	"github.com/steadybit/action-kit/go/action_kit_api/v2"
	"github.com/steadybit/action-kit/go/action_kit_sdk"
	"github.com/steadybit/extension-aws/v2/utils"
	extension_kit "github.com/steadybit/extension-kit"
	"github.com/steadybit/extension-kit/extbuild"
	"github.com/steadybit/extension-kit/extutil"
	"golang.org/x/exp/slices"
)

type HeartbeatConfig struct {
	Duration time.Duration
	Timeout  time.Duration
}

const (
	defaultHeartbeatDuration = 30 * time.Second
	defaultHeartbeatTimeout  = 15 * time.Second

	// commandGracePeriod covers the delivery of the command, the installation of dependencies and the cleanup, which all add to the attack duration.
	commandGracePeriod = 2 * time.Minute

	// stepNameToOutput is the step of the AWS owned AWSFIS-* documents that runs the attack. Its output is the one shown to the user.
	stepNameToOutput = "FaultInjection"
)

type ecsTaskSsmAction struct {
	clientProvider       func(account string, region string, role *string) (ecsTaskSsmApi, error)
	ecsClientProvider    func(account string, region string, role *string) (ecs.DescribeTasksAPIClient, error)
	description          action_kit_api.ActionDescription
	ssmCommandInvocation ssmCommandInvocation
	heartbeat            HeartbeatConfig
}

var (
	// Make sure lambdaAction implements all required interfaces
	_ action_kit_sdk.ActionWithStop[TaskSsmActionState]   = (*ecsTaskSsmAction)(nil)
	_ action_kit_sdk.ActionWithStatus[TaskSsmActionState] = (*ecsTaskSsmAction)(nil)

	errorManagedInstanceNotFound  = errors.New("managed instance for ECS task not found")
	errorManagedInstanceAmbiguous = errors.New("found multiple managed instances for ECS task")
	maxWaitForOutput              = 10 * time.Second
)

type TaskSsmActionState struct {
	ExecutionId       uuid.UUID
	Duration          time.Duration
	Account           string
	Region            string
	DiscoveredByRole  *string
	ClusterArn        string
	TaskArn           string
	ManagedInstanceId string
	CommandId         string
	Parameters        map[string][]string
	Comment           string
	CommandEnded      bool
	Deadline          time.Time
}

type ecsTaskSsmApi interface {
	SendCommand(ctx context.Context, params *ssm.SendCommandInput, optFns ...func(*ssm.Options)) (*ssm.SendCommandOutput, error)
	CancelCommand(ctx context.Context, params *ssm.CancelCommandInput, optFns ...func(*ssm.Options)) (*ssm.CancelCommandOutput, error)
	ssm.DescribeInstanceInformationAPIClient
	ssm.GetCommandInvocationAPIClient
}

type ssmCommandInvocation struct {
	documentVersion           string
	documentName              string
	getParameters             func(action_kit_api.PrepareActionRequestBody) (map[string][]string, error)
	updateHeartbeatParameters *func(map[string][]string) error
	// completesOnTaskStop is set for attacks that can make ECS stop the task. A stopping task is then the effect of the attack and not an error.
	completesOnTaskStop bool
}

var (
	heartbeatsMutex sync.Mutex
	heartbeats      = make(map[uuid.UUID]func())
)

func newEcsTaskSsmAction(makeDescription func() action_kit_api.ActionDescription, invocation ssmCommandInvocation) action_kit_sdk.ActionWithStop[TaskSsmActionState] {
	description := makeDescription()
	description.Version = extbuild.GetSemverVersionStringOrUnknown()
	description.Icon = new(ecsTaskIcon)
	description.TargetSelection = &action_kit_api.TargetSelection{
		TargetType: ecsTaskTargetId,
		SelectionTemplates: new([]action_kit_api.TargetSelectionTemplate{
			{
				Label:       "Cluster and service",
				Description: new("Find ECS task by cluster and service name"),
				Query:       "aws-ecs.cluster.name=\"\" and aws-ecs.service.name=\"\" and aws-ecs.task.amazon-ssm-agent=\"true\"",
			},
		}),
	}
	description.Technology = new("AWS")
	description.Category = new("ECS")
	description.Kind = action_kit_api.Attack
	description.TimeControl = action_kit_api.TimeControlInternal
	description.Status = &action_kit_api.MutatingEndpointReferenceWithCallInterval{
		CallInterval: new("5s"),
	}
	return &ecsTaskSsmAction{
		clientProvider:       defaultTaskSsmClientProvider,
		ecsClientProvider:    defaultTaskSsmEcsClientProvider,
		description:          description,
		ssmCommandInvocation: invocation,
		heartbeat: HeartbeatConfig{
			Duration: defaultHeartbeatDuration,
			Timeout:  defaultHeartbeatTimeout,
		},
	}
}

func (e *ecsTaskSsmAction) NewEmptyState() TaskSsmActionState {
	return TaskSsmActionState{}
}

func (e *ecsTaskSsmAction) Describe() action_kit_api.ActionDescription {
	return e.description
}

func (e *ecsTaskSsmAction) Prepare(ctx context.Context, state *TaskSsmActionState, request action_kit_api.PrepareActionRequestBody) (*action_kit_api.PrepareResult, error) {
	state.ExecutionId = request.ExecutionId
	state.Duration = time.Duration(extutil.ToInt64(request.Config["duration"])) * time.Millisecond
	state.Account = extutil.MustHaveValue(request.Target.Attributes, "aws.account")[0]
	state.Region = extutil.MustHaveValue(request.Target.Attributes, "aws.region")[0]
	state.DiscoveredByRole = utils.GetOptionalTargetAttribute(request.Target.Attributes, "extension-aws.discovered-by-role")
	state.ClusterArn = extutil.MustHaveValue(request.Target.Attributes, "aws-ecs.cluster.arn")[0]
	state.TaskArn = extutil.MustHaveValue(request.Target.Attributes, "aws-ecs.task.arn")[0]

	if parameters, err := e.ssmCommandInvocation.getParameters(request); err == nil {
		state.Parameters = parameters
	} else {
		return nil, err
	}

	if request.ExecutionContext != nil && request.ExecutionContext.ExecutionId != nil && request.ExecutionContext.ExperimentKey != nil {
		state.Comment = fmt.Sprintf("Steadybit Experiment %s #%d", *request.ExecutionContext.ExperimentKey, *request.ExecutionContext.ExecutionId)
	} else {
		state.Comment = "Steadybit Experiment"
	}

	client, err := e.clientProvider(state.Account, state.Region, state.DiscoveredByRole)
	if err != nil {
		return nil, err
	}

	if managedInstanceId, err := e.findManagedInstance(ctx, client, state.TaskArn); err == nil {
		state.ManagedInstanceId = managedInstanceId
	} else {
		prepareErr := extension_kit.ToError(fmt.Sprintf("Failed to find managed instance for ECS task %s", state.TaskArn), err)

		if errors.Is(err, errorManagedInstanceNotFound) {
			if slices.Contains(request.Target.Attributes["aws-ecs.task.enable-execute-command"], "true") {
				prepareErr.Detail = new("The task has the enable-execute-command set, this may prevent the amazon-ssm-agent from running.")
			} else {
				prepareErr.Detail = new("Make sure that the \"amazon-ssm-agent\" is added to the task definition and running.")
			}
		}
		return nil, prepareErr
	}

	return nil, nil
}

func (e *ecsTaskSsmAction) Start(ctx context.Context, state *TaskSsmActionState) (*action_kit_api.StartResult, error) {
	client, err := e.clientProvider(state.Account, state.Region, state.DiscoveredByRole)
	if err != nil {
		return nil, err
	}

	// The discovered target may be outdated. If the task is already being stopped, its SSM agent goes away before the command ends.
	status, err := e.getTaskStatus(ctx, state)
	if err != nil {
		return nil, extension_kit.ToError(fmt.Sprintf("Failed to describe ECS task \"%s\"", state.TaskArn), err)
	}
	if status.last != "RUNNING" || status.desired == "STOPPED" {
		return &action_kit_api.StartResult{
			Error: &action_kit_api.ActionKitError{
				Title:  "Task not running",
				Detail: new(fmt.Sprintf("State of task %s was %s (desired state: %s).", state.TaskArn, status.last, status.desired)),
				Status: extutil.Ptr(action_kit_api.Failed),
			},
		}, nil
	}

	output, err := client.SendCommand(ctx, &ssm.SendCommandInput{
		DocumentName:    &e.ssmCommandInvocation.documentName,
		DocumentVersion: &e.ssmCommandInvocation.documentVersion,
		InstanceIds:     []string{state.ManagedInstanceId},
		Parameters:      state.Parameters,
		Comment:         new(shorten(state.Comment, 100)),
		TimeoutSeconds:  new(int32(30)),
	}, func(options *ssm.Options) {
		options.ClientLogMode = aws.LogRequestWithBody | aws.LogResponseWithBody
	})

	result := &action_kit_api.StartResult{Messages: &[]action_kit_api.Message{}}
	if err == nil {
		e.startHeartbeat(state)
		state.CommandId = *output.Command.CommandId
		state.Deadline = time.Now().Add(state.Duration + commandGracePeriod)
		result.Messages = utils.AppendInfof(result.Messages, "Sent SSM command (%s) on ECS task %s using document %s(%s) parameters %+v", state.CommandId, state.TaskArn, e.ssmCommandInvocation.documentName, e.ssmCommandInvocation.documentVersion, state.Parameters)
	} else {
		result.Error = &action_kit_api.ActionKitError{
			Title:  fmt.Sprintf("Failed to start %s on ECS task %s", e.description.Label, state.TaskArn),
			Detail: new(fmt.Sprintf("Sending SSM command on ECS task %s failed. Using document %s(%s) and parameters %+v: %s", state.TaskArn, e.ssmCommandInvocation.documentName, e.ssmCommandInvocation.documentVersion, state.Parameters, err.Error())),
		}
	}

	return result, nil
}

func shorten(s string, i int) string {
	if len(s) > i {
		return s[:i]
	}
	return s
}

func (e *ecsTaskSsmAction) Status(ctx context.Context, state *TaskSsmActionState) (*action_kit_api.StatusResult, error) {
	client, err := e.clientProvider(state.Account, state.Region, state.DiscoveredByRole)
	if err != nil {
		return nil, err
	}

	output, err := client.GetCommandInvocation(ctx, &ssm.GetCommandInvocationInput{CommandId: &state.CommandId, InstanceId: &state.ManagedInstanceId})
	if err != nil && !isErrInvocationDoesNotExist(err) {
		return nil, extension_kit.ToError(fmt.Sprintf("Failed to get status for %s on ECS task %s", e.description.Label, state.TaskArn), err)
	}

	if hasEnded(output) {
		state.CommandEnded = true
		rMsg, rErr := e.evaluateResultForCommand(ctx, client, state, output, false)
		return &action_kit_api.StatusResult{Completed: true, Messages: rMsg, Error: rErr}, nil
	}

	// A command is stuck "InProgress" until its own timeout of several hours once the SSM agent is gone. The managed instance can't be relied on to notice this,
	// as it stays registered unless the sidecar deregisters it.
	// The state of an attack started by an extension version without these checks has neither a cluster nor a deadline.
	if state.ClusterArn == "" {
		log.Debug().Msgf("No cluster known for ECS task %s, can't check if it is still running", state.TaskArn)
	} else if status, err := e.getTaskStatus(ctx, state); err != nil {
		log.Warn().Err(err).Msgf("Failed to describe ECS task %s, can't check if it is still running", state.TaskArn)
	} else if status.isShuttingDown() {
		if e.ssmCommandInvocation.completesOnTaskStop {
			return e.completeOnTaskStop(ctx, client, state, status), nil
		}
		return nil, extension_kit.ExtensionError{
			Title:  fmt.Sprintf("ECS task %s was stopped during %s", state.TaskArn, e.description.Label),
			Detail: new(fmt.Sprintf("The state of the task is %s.", status.last)),
		}
	}

	if !state.Deadline.IsZero() && time.Now().After(state.Deadline) {
		return nil, extension_kit.ExtensionError{
			Title:  fmt.Sprintf("%s on ECS task %s did not end in time", e.description.Label, state.TaskArn),
			Detail: new(fmt.Sprintf("SSM command (%s) is still running %.0f minutes after the attack should have ended. The amazon-ssm-agent may no longer be running.", state.CommandId, commandGracePeriod.Minutes())),
		}
	}

	if isErrInvocationDoesNotExist(err) {
		return nil, nil
	}

	if _, err := e.findManagedInstance(ctx, client, state.TaskArn); err != nil {
		if errors.Is(err, errorManagedInstanceNotFound) {
			return nil, extension_kit.ToError(fmt.Sprintf("Managed instance for %s on ECS task %s went offline during attack", e.description.Label, state.TaskArn), err)
		} else {
			return nil, extension_kit.ToError(fmt.Sprintf("Check on managed instance for %s on ECS task %s failed", e.description.Label, state.TaskArn), err)
		}
	}

	return nil, nil
}

func (e *ecsTaskSsmAction) completeOnTaskStop(ctx context.Context, client ecsTaskSsmApi, state *TaskSsmActionState, status ecsTaskStatus) *action_kit_api.StatusResult {
	if _, err := client.CancelCommand(ctx, &ssm.CancelCommandInput{CommandId: &state.CommandId, InstanceIds: []string{state.ManagedInstanceId}}); err != nil {
		log.Warn().Err(err).Msgf("Failed to cancel SSM command (%s) on stopped ECS task %s", state.CommandId, state.TaskArn)
	}
	state.CommandEnded = true
	return &action_kit_api.StatusResult{
		Completed: true,
		Messages:  utils.AppendInfof(nil, "ECS task %s is %s, the result of SSM command (%s) is not available", state.TaskArn, status.last, state.CommandId),
	}
}

func (e *ecsTaskSsmAction) Stop(ctx context.Context, state *TaskSsmActionState) (*action_kit_api.StopResult, error) {
	e.stopHeartbeat(state)

	if state.CommandEnded || state.CommandId == "" {
		return nil, nil
	}

	client, err := e.clientProvider(state.Account, state.Region, state.DiscoveredByRole)
	if err != nil {
		return nil, err
	}

	result := &action_kit_api.StopResult{
		Messages: utils.AppendInfof(nil, "Cancelling SSM command (%s) for %s on ECS task %s", state.CommandId, e.description.Label, state.TaskArn),
	}

	if _, err := client.CancelCommand(ctx, &ssm.CancelCommandInput{CommandId: &state.CommandId, InstanceIds: []string{state.ManagedInstanceId}}); err != nil {
		return nil, extension_kit.ToError(fmt.Sprintf("Failed to cancel SSM command (%s) for %s on ECS task %s", state.CommandId, e.description.Label, state.TaskArn), err)
	}

	output, err := ssm.NewCommandExecutedWaiter(client, withCommandStatusRetryable()).WaitForOutput(ctx, &ssm.GetCommandInvocationInput{CommandId: &state.CommandId, InstanceId: &state.ManagedInstanceId}, maxWaitForOutput)
	if err != nil {
		return nil, extension_kit.ToError(fmt.Sprintf("Failed to await end of %s on ECS task %s", e.description.Label, state.TaskArn), err)
	}

	rMsg, rErr := e.evaluateResultForCommand(ctx, client, state, output, true)
	result.Messages = new(append(*result.Messages, *rMsg...))
	result.Error = rErr
	return result, nil
}

// cancelledByStop is set when Stop has cancelled the command itself: the Cancelled status is then the expected
// end of the attack and not an error, so the agent reports the step as canceled instead of errored.
func (e *ecsTaskSsmAction) evaluateResultForCommand(ctx context.Context, client ecsTaskSsmApi, state *TaskSsmActionState, output *ssm.GetCommandInvocationOutput, cancelledByStop bool) (*action_kit_api.Messages, *action_kit_api.ActionKitError) {
	status := string(output.Status)
	if output.StatusDetails != nil {
		status = *output.StatusDetails
	}
	messages := utils.AppendInfof(nil, "SSM command (%s) using document %s(%s) ended with rc=%d and status %s", state.CommandId, e.ssmCommandInvocation.documentName, e.ssmCommandInvocation.documentVersion, output.ResponseCode, status)

	stepOutput, err := client.GetCommandInvocation(ctx, &ssm.GetCommandInvocationInput{CommandId: &state.CommandId, InstanceId: &state.ManagedInstanceId, PluginName: new(stepNameToOutput)})
	if err == nil {
		if stepOutput.StandardOutputContent != nil {
			messages = utils.AppendInfof(messages, "%s stdout:\n%s", state.CommandId, *stepOutput.StandardOutputContent)
		}
		if stepOutput.StandardErrorContent != nil {
			messages = utils.AppendInfof(messages, "%s stderr:\n%s", state.CommandId, *stepOutput.StandardErrorContent)
		}
	} else {
		messages = utils.AppendWarnf(messages, "Failed to read output for step %s: %v", stepNameToOutput, err)
	}

	var resultError *action_kit_api.ActionKitError
	if output.Status != types.CommandInvocationStatusSuccess && !(cancelledByStop && output.Status == types.CommandInvocationStatusCancelled) {
		resultError = &action_kit_api.ActionKitError{
			Title: fmt.Sprintf("Ended SSM command %s on ECS task %s with status %s", e.description.Label, state.TaskArn, status),
		}
		if stepOutput != nil && stepOutput.StandardOutputContent != nil {
			if strings.Contains(*stepOutput.StandardOutputContent, "Another stress-ng command is running, exiting...") {
				resultError.Detail = new("Parallel stress attack already running on this instance")
			} else {
				resultError.Detail = new(*stepOutput.StandardOutputContent)
			}
		}
	}

	return messages, resultError
}

func (e *ecsTaskSsmAction) findManagedInstance(ctx context.Context, client ecsTaskSsmApi, taskArn string) (string, error) {
	output, err := client.DescribeInstanceInformation(ctx, &ssm.DescribeInstanceInformationInput{
		Filters: []types.InstanceInformationStringFilter{
			{Key: new("tag:ECS_TASK_ARN"), Values: []string{taskArn}},
		},
	})
	if err != nil {
		return "", err
	}

	if len(output.InstanceInformationList) == 1 && output.InstanceInformationList[0].InstanceId != nil {
		return *output.InstanceInformationList[0].InstanceId, nil
	} else if len(output.InstanceInformationList) > 1 {
		return "", errorManagedInstanceAmbiguous
	} else {
		return "", errorManagedInstanceNotFound
	}
}

type ecsTaskStatus struct {
	last    string
	desired string
}

// isShuttingDown is false for DEACTIVATING: the containers, including the SSM agent, keep running while the task is removed from its load balancer.
func (s ecsTaskStatus) isShuttingDown() bool {
	return s.last == "STOPPING" || s.last == "DEPROVISIONING" || s.last == "STOPPED"
}

func (e *ecsTaskSsmAction) getTaskStatus(ctx context.Context, state *TaskSsmActionState) (ecsTaskStatus, error) {
	client, err := e.ecsClientProvider(state.Account, state.Region, state.DiscoveredByRole)
	if err != nil {
		return ecsTaskStatus{}, err
	}

	output, err := client.DescribeTasks(ctx, &ecs.DescribeTasksInput{
		Cluster: &state.ClusterArn,
		Tasks:   []string{state.TaskArn},
	})
	if err != nil {
		return ecsTaskStatus{}, err
	}

	if len(output.Tasks) == 1 {
		return ecsTaskStatus{last: aws.ToString(output.Tasks[0].LastStatus), desired: aws.ToString(output.Tasks[0].DesiredStatus)}, nil
	}
	// ECS forgets stopped tasks after a while.
	if len(output.Failures) == 1 && aws.ToString(output.Failures[0].Reason) == "MISSING" {
		return ecsTaskStatus{last: "STOPPED", desired: "STOPPED"}, nil
	}
	return ecsTaskStatus{}, fmt.Errorf("unexpected response: %d tasks, %d failures", len(output.Tasks), len(output.Failures))
}

func (e *ecsTaskSsmAction) startHeartbeat(state *TaskSsmActionState) {
	if e.ssmCommandInvocation.updateHeartbeatParameters == nil {
		return
	}

	heartbeatCtx, heartbeatCancel := context.WithTimeout(context.Background(), e.heartbeat.Timeout)
	heartbeatsMutex.Lock()
	heartbeats[state.ExecutionId] = heartbeatCancel
	heartbeatsMutex.Unlock()

	go func(parameters map[string][]string, ctx context.Context, cancel func()) {
		client, err := e.clientProvider(state.Account, state.Region, state.DiscoveredByRole)
		if err != nil {
			log.Warn().Err(err).Msgf("Failed to create heartbeat client for ECS task %s", state.TaskArn)
			return
		}

		ticker := time.NewTicker(e.heartbeat.Duration)
		defer ticker.Stop()
		defer cancel()

		for {
			select {
			case <-ctx.Done():
				log.Info().Msgf("Heartbeat stopped on ECS task %s", state.TaskArn)
				return
			case <-ticker.C:
				log.Info().Msgf("Sending heartbeat to ECS task %s", state.TaskArn)

				if err := (*e.ssmCommandInvocation.updateHeartbeatParameters)(parameters); err != nil {
					log.Warn().Err(err).Msgf("Failed to update heartbeat parameters for ECS task %s", state.TaskArn)
					return
				}
				_, err = client.SendCommand(ctx, &ssm.SendCommandInput{
					DocumentName:    &e.ssmCommandInvocation.documentName,
					DocumentVersion: &e.ssmCommandInvocation.documentVersion,
					InstanceIds:     []string{state.ManagedInstanceId},
					Parameters:      parameters,
					Comment:         new(shorten(state.Comment+" heartbeat", 100)),
					TimeoutSeconds:  new(int32(30)),
				})
				if err != nil {
					log.Warn().Err(err).Msgf("Failed to send heartbeat command to ECS task %s", state.TaskArn)
				}
			}
		}
	}(state.Parameters, heartbeatCtx, heartbeatCancel)
}

func (e *ecsTaskSsmAction) stopHeartbeat(state *TaskSsmActionState) {
	heartbeatsMutex.Lock()
	cancel, ok := heartbeats[state.ExecutionId]
	if ok {
		delete(heartbeats, state.ExecutionId)
	}
	heartbeatsMutex.Unlock()
	if ok {
		cancel()
	}
}

func hasEnded(output *ssm.GetCommandInvocationOutput) bool {
	return output != nil && (output.Status == types.CommandInvocationStatusSuccess || output.Status == types.CommandInvocationStatusFailed || output.Status == types.CommandInvocationStatusTimedOut || output.Status == types.CommandInvocationStatusCancelled)
}

func withCommandStatusRetryable() func(options *ssm.CommandExecutedWaiterOptions) {
	return func(options *ssm.CommandExecutedWaiterOptions) {
		options.Retryable = func(ctx context.Context, input *ssm.GetCommandInvocationInput, output *ssm.GetCommandInvocationOutput, err error) (bool, error) {
			if err != nil {
				if isErrInvocationDoesNotExist(err) {
					return true, nil
				} else if isErrInvalidPluginName(err) {
					return false, nil
				}
			}
			return !hasEnded(output), nil
		}
	}
}

func isErrInvocationDoesNotExist(err error) bool {
	var errorType *types.InvocationDoesNotExist
	return errors.As(err, &errorType)
}

func isErrInvalidPluginName(err error) bool {
	var errorType *types.InvalidPluginName
	return errors.As(err, &errorType)
}

func defaultTaskSsmClientProvider(account string, region string, role *string) (ecsTaskSsmApi, error) {
	awsAccess, err := utils.GetAwsAccess(account, region, role)
	if err != nil {
		return nil, err
	}
	return ssm.NewFromConfig(awsAccess.AwsConfig), nil
}

func defaultTaskSsmEcsClientProvider(account string, region string, role *string) (ecs.DescribeTasksAPIClient, error) {
	awsAccess, err := utils.GetAwsAccess(account, region, role)
	if err != nil {
		return nil, err
	}
	return ecs.NewFromConfig(awsAccess.AwsConfig), nil
}

func validateSourcesPattern(sources string) error {
	pattern := `^[0-9a-zA-Z./,-]+$`
	matched, err := regexp.MatchString(pattern, sources)
	if err != nil {
		return fmt.Errorf("failed to validate sources: %w", err)
	}
	if !matched {
		return fmt.Errorf("invalid sources: %q must match %q", sources, pattern)
	}
	return nil
}
