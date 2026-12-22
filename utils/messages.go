// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2024 Steadybit GmbH
package utils

import (
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/steadybit/action-kit/go/action_kit_api/v2"
)

func AppendInfof(messages *action_kit_api.Messages, format string, args ...any) *action_kit_api.Messages {
	return AppendMessagef(messages, action_kit_api.Info, format, args...)
}

func AppendWarnf(messages *action_kit_api.Messages, format string, args ...any) *action_kit_api.Messages {
	return AppendMessagef(messages, action_kit_api.Warn, format, args...)
}

func AppendMessagef(messages *action_kit_api.Messages, level action_kit_api.MessageLevel, format string, args ...any) *action_kit_api.Messages {
	if messages == nil {
		messages = &action_kit_api.Messages{}
	}
	return new(append(*messages, action_kit_api.Message{Level: &level, Message: fmt.Sprintf(format, args...)}))
}

// ReportedStatus returns a message suffix with the status AWS reports for the subject in its response, e.g.
// `; AWS reports the cluster status "failing-over"`. It is empty if AWS reported none.
func ReportedStatus(subject string, status *string) string {
	if status == nil || *status == "" {
		return ""
	}
	return fmt.Sprintf("; AWS reports the %s status \"%s\"", subject, *status)
}

// AppendInstanceStateChanges adds a message per EC2 instance with its state before and after the request. It is a
// warning if the state is the same, because the request then changed nothing.
func AppendInstanceStateChanges(messages *action_kit_api.Messages, changes []types.InstanceStateChange) *action_kit_api.Messages {
	for _, change := range changes {
		if change.PreviousState == nil || change.CurrentState == nil {
			continue
		}
		id, before, now := aws.ToString(change.InstanceId), change.PreviousState.Name, change.CurrentState.Name
		if before == now {
			messages = AppendWarnf(messages, "EC2 instance %s was already in state \"%s\"; the request changed nothing.", id, now)
		} else {
			messages = AppendInfof(messages, "EC2 instance %s changed from \"%s\" to \"%s\".", id, before, now)
		}
	}
	return messages
}
