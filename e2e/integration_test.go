// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2024 Steadybit GmbH

package e2e

import (
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"github.com/steadybit/action-kit/go/action_kit_test/e2e"
	actValidate "github.com/steadybit/action-kit/go/action_kit_test/validate"
	disValidate "github.com/steadybit/discovery-kit/go/discovery_kit_test/validate"
	"github.com/stretchr/testify/assert"
)

func TestWithMinikube(t *testing.T) {
	extFactory := e2e.HelmExtensionFactory{
		Name: "extension-aws",
		Port: 8085,
		ExtraArgs: func(m *e2e.Minikube) []string {
			return []string{
				"--set", "logging.level=INFO",
				"--set", "extraEnv[0].name=STEADYBIT_EXTENSION_AWS_ENDPOINT_OVERRIDE",
				"--set", "extraEnv[0].value=http://localstack.default.svc.cluster.local:4566",
				"--set", "extraEnv[1].name=AWS_REGION",
				"--set", "extraEnv[1].value=us-east-1",
				"--set", "extraEnv[2].name=AWS_ACCESS_KEY_ID",
				"--set", "extraEnv[2].value=test",
				"--set", "extraEnv[3].name=AWS_SECRET_ACCESS_KEY",
				"--set", "extraEnv[3].value=test",
				"--set", "aws.discovery.disabled.ecs=false", //disabled by default
				"--set", "aws.discovery.disabled.elb=false", //disabled by default
			}
		},
	}

	e2e.WithMinikube(t, e2e.DefaultMinikubeOpts().AfterStart(helmInstallLocalStack), &extFactory, []e2e.WithMinikubeTestCase{
		{
			Name: "validate discovery",
			Test: validateDiscovery,
		},
		{
			Name: "validate actions",
			Test: validateActions,
		},
	})
}

func helmInstallLocalStack(minikube *e2e.Minikube) error {
	if err := minikube.PullImage("localstack/localstack:4.14.0"); err != nil {
		return fmt.Errorf("failed to pre-pull localstack image: %w", err)
	}
	out, err := exec.Command("helm", "repo", "add", "localstack", "https://localstack.github.io/helm-charts").CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to add helm repo: %s: %s", err, out)
	}
	out, err = exec.Command("helm",
		"upgrade", "--install",
		"--kube-context", minikube.Profile,
		"--set", "image.repository=localstack/localstack",
		"--set", "image.tag=4.14.0",
		"--set", "image.pullPolicy=IfNotPresent",
		"--set", "debug=true",
		"--set", "startServices=lambda\\,ec2",
		"--namespace=default",
		"localstack", "localstack/localstack", "--wait",
		"--timeout", "10m").CombinedOutput()
	if err != nil {
		debugOut, _ := exec.Command("kubectl", "--context", minikube.Profile, "describe", "pods", "-l", "app.kubernetes.io/name=localstack", "-n", "default").CombinedOutput()
		eventsOut, _ := exec.Command("kubectl", "--context", minikube.Profile, "get", "events", "-n", "default", "--sort-by=.lastTimestamp").CombinedOutput()
		return fmt.Errorf("failed to install helm chart: %s: %s\n\npod describe:\n%s\n\nevents:\n%s", err, out, debugOut, eventsOut)
	}
	return nil
}

func validateDiscovery(t *testing.T, _ *e2e.Minikube, e *e2e.Extension) {
	err := disValidate.ValidateEndpointReferences("/", e.Client)
	if err == nil {
		return
	}

	isIgnored := func(s string) bool {
		ignorable := []string{
			//localstack OSS does not support these services, so we ignore the errors from failed discoveries
			"GET /com.steadybit.extension_aws.rds.instance/discovery/discovered-targets",
			"GET /com.steadybit.extension_aws.rds.cluster/discovery/discovered-targets",
			"GET /com.steadybit.extension_aws.fis-experiment-template/discovery/discovered-targets",
			"GET /com.steadybit.extension_aws.ecs-service/discovery/discovered-targets",
			"GET /com.steadybit.extension_aws.alb/discovery/discovered-targets",
			"GET /com.steadybit.extension_aws.ecs-task/discovery/discovered-targets",
			"GET /com.steadybit.extension_aws.elasticache.node-group/discovery/discovered-targets",
			"GET /com.steadybit.extension_aws.msk.cluster.broker/discovery/discovered-targets",
			//localstack only starts lambda and ec2, so these discoveries report the failed API call as an error
			"GET /com.steadybit.extension_aws.dynamodb.table/discovery/discovered-targets",
			"GET /com.steadybit.extension_aws.eks.cluster/discovery/discovered-targets",
			"GET /com.steadybit.extension_aws.eks.nodegroup/discovery/discovered-targets",
			"GET /com.steadybit.extension_aws.asg/discovery/discovered-targets",
			"GET /com.steadybit.extension_aws.mq.broker/discovery/discovered-targets",
			"GET /com.steadybit.extension_aws.eventbridge.rule/discovery/discovered-targets",
			"GET /com.steadybit.extension_aws.apigateway/discovery/discovered-targets",
			"GET /com.steadybit.extension_aws.sqs.queue/discovery/discovered-targets",
			"GET /com.steadybit.extension_aws.nlb/discovery/discovered-targets",
		}
		for _, i := range ignorable {
			if strings.Contains(err.Error(), i) {
				return true
			}
		}
		return false
	}

	errs := err.(interface{ Unwrap() []error }).Unwrap()
	for _, err = range errs {
		if !isIgnored(err.Error()) {
			assert.Fail(t, fmt.Sprintf("Received unexpected error:\n%+v", err))
		}
	}
}

func validateActions(t *testing.T, _ *e2e.Minikube, e *e2e.Extension) {
	assert.NoError(t, actValidate.ValidateEndpointReferences("/", e.Client))
}
