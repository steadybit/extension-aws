// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2026 Steadybit GmbH

package extecs

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	"github.com/steadybit/action-kit/go/action_kit_api/v2"
	"github.com/steadybit/extension-kit/extutil"
)

type ecsTaskStatus struct {
	last    string
	desired string
}

// isRunning is false as soon as ECS has been asked to stop the task, even if the task is still RUNNING.
func (s ecsTaskStatus) isRunning() bool {
	return s.last == "RUNNING" && s.desired != "STOPPED"
}

// isShuttingDown is false for DEACTIVATING: the containers, including the SSM agent, keep running while the task is removed from its load balancer.
func (s ecsTaskStatus) isShuttingDown() bool {
	return s.last == "STOPPING" || s.last == "DEPROVISIONING" || s.last == "STOPPED"
}

func getEcsTaskStatus(ctx context.Context, client ecs.DescribeTasksAPIClient, clusterArn string, taskArn string) (ecsTaskStatus, error) {
	output, err := client.DescribeTasks(ctx, &ecs.DescribeTasksInput{
		Cluster: &clusterArn,
		Tasks:   []string{taskArn},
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

func newTaskNotRunningError(taskArn string, status ecsTaskStatus) *action_kit_api.ActionKitError {
	return &action_kit_api.ActionKitError{
		Title:  "Task not running",
		Detail: new(fmt.Sprintf("State of task %s was %s (desired state: %s).", taskArn, status.last, status.desired)),
		Status: extutil.Ptr(action_kit_api.Failed),
	}
}
