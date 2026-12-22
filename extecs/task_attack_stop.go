// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2024 Steadybit GmbH

package extecs

import (
	"context"
	"fmt"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	"github.com/steadybit/action-kit/go/action_kit_api/v2"
	"github.com/steadybit/action-kit/go/action_kit_sdk"
	"github.com/steadybit/extension-aws/v2/utils"
	extension_kit "github.com/steadybit/extension-kit"
	"github.com/steadybit/extension-kit/extbuild"
	"github.com/steadybit/extension-kit/extutil"
)

type ecsTaskStopAction struct {
	clientProvider func(account string, region string, role *string) (ecsTaskStopApi, error)
}

// Make sure lambdaAction implements all required interfaces
var _ action_kit_sdk.Action[TaskStopState] = (*ecsTaskStopAction)(nil)

type TaskStopState struct {
	Account          string
	Region           string
	DiscoveredByRole *string
	TaskArn          string
	ClusterArn       string
}

type ecsTaskStopApi interface {
	ecs.DescribeTasksAPIClient
	StopTask(ctx context.Context, params *ecs.StopTaskInput, optFns ...func(*ecs.Options)) (*ecs.StopTaskOutput, error)
}

func NewEcsTaskStopAction() action_kit_sdk.Action[TaskStopState] {
	return &ecsTaskStopAction{defaultTaskStopClientProvider}
}

func (e *ecsTaskStopAction) NewEmptyState() TaskStopState {
	return TaskStopState{}
}

func (e *ecsTaskStopAction) Describe() action_kit_api.ActionDescription {
	return action_kit_api.ActionDescription{
		Id:          fmt.Sprintf("%s.stop", ecsTaskTargetId),
		Label:       "Stop task",
		Description: "Stop an ECS task.",
		Version:     extbuild.GetSemverVersionStringOrUnknown(),
		Technology:  new("AWS"),
		Category:    new("ECS"),
		Icon:        new(ecsTaskIcon),
		TargetSelection: new(action_kit_api.TargetSelection{
			TargetType: ecsTaskTargetId,
			SelectionTemplates: new([]action_kit_api.TargetSelectionTemplate{
				{
					Label:       "Cluster and service",
					Description: new("Find ECS task by cluster and service name"),
					Query:       "aws-ecs.cluster.name=\"\" and aws-ecs.service.name=\"\"",
				},
			}),
		}),
		TimeControl: action_kit_api.TimeControlInstantaneous,
		Kind:        action_kit_api.Attack,
		Parameters:  []action_kit_api.ActionParameter{},
	}
}

func (e *ecsTaskStopAction) Prepare(_ context.Context, state *TaskStopState, request action_kit_api.PrepareActionRequestBody) (*action_kit_api.PrepareResult, error) {
	state.Account = extutil.MustHaveValue(request.Target.Attributes, "aws.account")[0]
	state.Region = extutil.MustHaveValue(request.Target.Attributes, "aws.region")[0]
	state.DiscoveredByRole = utils.GetOptionalTargetAttribute(request.Target.Attributes, "extension-aws.discovered-by-role")
	state.ClusterArn = extutil.MustHaveValue(request.Target.Attributes, "aws-ecs.cluster.arn")[0]
	state.TaskArn = extutil.MustHaveValue(request.Target.Attributes, "aws-ecs.task.arn")[0]
	return nil, nil
}

func (e *ecsTaskStopAction) Start(ctx context.Context, state *TaskStopState) (*action_kit_api.StartResult, error) {
	client, err := e.clientProvider(state.Account, state.Region, state.DiscoveredByRole)
	if err != nil {
		return nil, extension_kit.ToError(fmt.Sprintf("Failed to initialize ECS client for AWS account %s", state.Account), err)
	}

	status, err := getEcsTaskStatus(ctx, client, state.ClusterArn, state.TaskArn)
	if err != nil {
		return nil, extension_kit.ToError(fmt.Sprintf("Failed to describe ECS task \"%s\"", state.TaskArn), err)
	}
	if !status.isRunning() {
		return &action_kit_api.StartResult{Error: newTaskNotRunningError(state.TaskArn, status)}, nil
	}

	output, err := client.StopTask(ctx, &ecs.StopTaskInput{
		Cluster: &state.ClusterArn,
		Task:    &state.TaskArn,
	})
	if err != nil {
		return nil, extension_kit.ToError(fmt.Sprintf("Failed to stop ECS task \"%s\"", state.TaskArn), err)
	}

	reported := ""
	if output != nil && output.Task != nil {
		last, desired := aws.ToString(output.Task.LastStatus), aws.ToString(output.Task.DesiredStatus)
		if last != "" && desired != "" {
			reported = fmt.Sprintf("; AWS reports the status \"%s\" and the desired status \"%s\"", last, desired)
		}
	}
	return &action_kit_api.StartResult{
		Messages: utils.AppendInfof(nil, "Stop of ECS task %s triggered%s", state.TaskArn, reported),
	}, nil
}

func defaultTaskStopClientProvider(account string, region string, role *string) (ecsTaskStopApi, error) {
	awsAccess, err := utils.GetAwsAccess(account, region, role)
	if err != nil {
		return nil, err
	}
	return ecs.NewFromConfig(awsAccess.AwsConfig), nil
}
