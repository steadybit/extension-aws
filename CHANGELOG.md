# Changelog

## Unreleased

- fix: release binaries are no longer built with coverage instrumentation; it was meant for e2e test builds only
- feat(chart): optional NetworkPolicy that only admits the Steadybit agent to the extension port (`networkPolicy.create` or `global.networkPolicy.create`, off by default)

## v2.5.5

- fix: the DynamoDB attack "Change read/write table capacity" reports that the table is throttled only once AWS has applied the reduced capacity, instead of as soon as AWS accepted the request
- fix: on stop, the DynamoDB attack "Change read/write table capacity" waits up to 20 seconds until AWS has restored the capacity. If it isn't restored by then, the attack reports an error, so the agent retries the stop
- fix: stopping the DynamoDB attack "Change read/write table capacity" while AWS is still applying the reduced capacity waits for that change before it restores the capacity, instead of failing
- fix: attacks that only trigger a change in AWS report what AWS answered: the EC2 instance states before and after the request ("Change instance state", "Trigger EKS node group instance termination"), the current status ("Trigger DB cluster failover", "Trigger DB instance reboot", "Trigger DB instance stop", "Trigger ElastiCache failover", "Stop task") or the cluster operation ("Trigger MSK broker reboot"). They still don't wait for the change
- fix: "Change instance state" and "Trigger EKS node group instance termination" log a warning if an instance was already in the requested state, so the request changed nothing
- fix: "Trigger DB instance stop" reports that the stop is triggered, not that the instance is stopped

### Dependency updates

- github.com/aws/aws-sdk-go-v2/* (34 modules)
- github.com/aws/smithy-go v1.29.0 → v1.31.2
- github.com/steadybit/action-kit/go/action_kit_test v1.4.18 → v1.4.19

## v2.5.4

- fix: when the availability zones or VPCs can't be refreshed, the last known ones are kept, so availability zone targets, `aws.zone.id` and `aws.vpc.name` no longer disappear until the next successful refresh. If no zones are known yet, the availability zone discovery reports an error instead of an empty list
- fix: an ECS task attack that is stopped before its duration ends (e.g. because a check failed or the run was canceled) is reported as canceled instead of errored
- fix: the ECS task attacks "Stress CPU", "Stress memory", "Stress IO", "Fill disk" and "Stop process" show the output and error details of the SSM command again. AWS had renamed the step in its documents
- fix: ECS task attacks using the SSM agent no longer keep running for hours if the task is stopped or the SSM agent is gone. They don't start on a task that is already being stopped, report an error if the task is stopped during the attack ("Stop process" completes instead), and end with an error if the SSM command is still running 2 minutes after the attack duration
- fix: the ECS task attacks "Block traffic", "Block DNS", "Delay outgoing traffic" and "Drop outgoing traffic" no longer end with an error after about 60 seconds if their duration is longer
- fix: the ECS task attack "Stop task" reports "Task not running" if ECS is already stopping the task or no longer knows it, instead of reporting success or an AWS error

### Dependency updates

- github.com/aws/aws-sdk-go-v2/* (34 modules)
- github.com/aws/smithy-go v1.28.13 → v1.29.0
- github.com/steadybit/action-kit/go/action_kit_test v1.4.17 → v1.4.18
- github.com/steadybit/discovery-kit/go/discovery_kit_api v1.8.0 → v1.9.0
- golang.org/x/crypto v0.59.0 → v0.60.0
- golang.org/x/net v0.63.0 → v0.64.0
- k8s.io/api v0.37.2 → v0.37.3
- k8s.io/apimachinery v0.37.2 → v0.37.3
- k8s.io/client-go v0.37.2 → v0.37.3
- k8s.io/streaming v0.37.2 → v0.37.3

## v2.5.3

- fix: hints and error details state the fact or the next step directly, without "please"
- fix: texts quote values and labels with double quotes instead of single quotes
- fix: prefill query labels name what the query is filled with, without a leading "By" (e.g. "Prefill query with: Table name")
- fix: trigger action labels read in natural word order and name their service: "Trigger EKS node group instance termination", "Trigger ElastiCache failover", "Trigger MSK broker reboot", "Trigger DB cluster failover"
- fix: the Lambda "Fill diskspace" action is now called "Fill disk", like the other fill disk actions; the ElastiCache target type is called "ElastiCache node group"
- fix: wording of the ECS percentage parameter descriptions
- fix: sentence case for all user-visible labels, following the [wording guide](https://github.com/steadybit/extension-kit/blob/main/docs/wording.md)

### Dependency updates

- alpine 3.24 → 3.25
- github.com/aws/aws-sdk-go-v2/* (32 modules)
- github.com/aws/smithy-go v1.28.11 → v1.28.13
- github.com/cenkalti/backoff/v7 v7.0.3 (added)
- github.com/ebitengine/purego v0.10.1 → v0.11.2
- github.com/elastic/go-sysinfo v1.15.5 → v1.16.0
- github.com/getkin/kin-openapi v0.153.0 → v0.154.0
- github.com/grpc-ecosystem/grpc-gateway/v2 v2.31.0 → v2.34.0
- github.com/steadybit/action-kit/go/action_kit_sdk v1.4.3 → v1.4.4
- github.com/steadybit/discovery-kit/go/discovery_kit_sdk v1.6.0 → v1.6.1
- github.com/steadybit/extension-kit v1.13.2 → v1.13.4
- go.opentelemetry.io/auto/sdk v1.2.1 → v1.2.2
- go.opentelemetry.io/otel/* v1.47.0 → v1.48.0 (7 modules)
- go.yaml.in/yaml/v3 v3.0.5 → v3.0.6
- golang.org/x/crypto v0.58.0 → v0.59.0
- golang.org/x/exp v0.0.0-20260908205506-85c1c2202aba → v0.0.0-20261113113407-e3970619a1a4
- golang.org/x/net v0.62.0 → v0.63.0
- golang.org/x/term v0.47.0 → v0.48.0
- google.golang.org/genproto/* v0.0.0-20260928230214-8a89bd6388cc → v0.0.0-20261202194610-22e8acf14972 (2 modules)
- google.golang.org/grpc v1.84.0 → v1.85.0

## v2.5.2

- chore(deps): bump extension-kit to v1.13.1 and discovery-kit SDK to v1.5.1
- chore(deps): bump the aws-sdk group with 25 updates
- chore(deps): update action_kit_sdk to v1.4.3 and discovery_kit_sdk to v1.5.2
- chore(deps): update discovery_kit_sdk to v1.5.3
- chore(deps): update discovery_kit_sdk to v1.6.0
- chore: fail the EC2 state attack for an unknown action
- chore: fill in account and region in FIS error titles
- chore: lowercase the discovery error strings
- chore: name the alb discovery in its error
- chore: report a discovery error when every AWS account fails
- chore: report a failed blackhole rollback after a failed start
- chore: spell AWS service names in the discovery permission hints
- chore: stop passing the unused token to ghcr-cleanup (#1074)
- fix: a failed rollback of the blackhole attack and an unknown EC2 state action are reported as errors; FIS experiment titles show account and region; discovery reports an error when every account fails
- fix: targets no longer disappear while the extension runs its first discovery after a restart. Until that discovery has finished, the extension tells the agent that it is not ready yet instead of reporting no targets, and the agent keeps the targets it already had. Needs [agent 2.5.1](https://changelog.steadybit.com/#agent-2.5.1) or later.

## v2.5.1

- chore(deps): bump github.com/KimMachineGun/automemlimit
- chore(deps): bump github.com/steadybit/action-kit/go/action_kit_test
- chore(deps): bump github.com/steadybit/extension-kit
- chore(deps): bump the aws-sdk group with 13 updates
- chore(deps): bump the aws-sdk group with 25 updates
- chore: remove invalid artifacthub.io/images annotation
- ci: CLA check with a GitHub App token (#1063)
- ci: restart test environments without the deployer token (#1069)
- ci: stop passing unused secrets to the shared workflow (#1065)
- feat: identify the extension's AWS API calls with the AWS Partner Revenue Measurement user agent of the Steadybit Marketplace product (opt out with `aws.partnerRevenueMeasurement.enabled=false` / `STEADYBIT_EXTENSION_PARTNER_REVENUE_MEASUREMENT_DISABLED=true`)
- feat: send the AWS Partner Revenue Measurement user agent (#1070)

## v2.5.0

- chore(deps): bump github.com/steadybit/extension-kit
- chore(deps): bump github.com/testcontainers/testcontainers-go/modules/localstack
- chore(deps): bump golang.org/x/net to v0.62.0
- chore(deps): bump the aws-sdk group with 23 updates
- chore(deps): bump the aws-sdk group with 24 updates
- chore(deps): bump the steadybit group with 2 updates
- feat: show the IP/CIDR filter of the ECS network attacks in a Traffic Filter group
- feat: the ECS task network delay and loss attacks show their IP Address/CIDR filter in a "Traffic Filter" group on platforms that support parameter groups
- fix(chart): raise default memory to 48Mi request / 128Mi limit (#1058)
- fix(chart): raise default memory to 48Mi request / 128Mi limit (was 16Mi / 32Mi), which got the extension OOM-killed during discovery

## v2.4.38

- chore(deps): bump github.com/aws/aws-sdk-go-v2 from 1.47.4 to 1.47.5
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/apigateway
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/elasticache
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/kafka
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/lambda
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/resourcegroupstaggingapi
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/sqs
- chore(deps): bump github.com/aws/smithy-go from 1.28.6 to 1.28.7

## v2.4.37

- build(docker): build with golang:1.27-alpine to pick up Go patch releases
- chore(deps): bump github.com/KimMachineGun/automemlimit
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/autoscaling
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/dynamodb
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/ecs
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/resourcegroupstaggingapi
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/ssm
- chore(deps): bump github.com/aws/smithy-go from 1.28.5 to 1.28.6
- chore(deps): bump github.com/steadybit/action-kit/go/action_kit_test

## v2.4.36

- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/autoscaling
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/lambda
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/mq
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/sqs
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/ssm
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/sts

## v2.4.35

- chore(deps): bump golang.org/x/net to v0.61.0
- chore(deps): update go toolchain to 1.27.2

## v2.4.34

- chore(deps): bump github.com/aws/aws-sdk-go-v2/credentials
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/apigateway
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/applicationautoscaling
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/kafka
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/resourcegroupstaggingapi
- chore(deps): bump github.com/steadybit/action-kit/go/action_kit_test
- chore(deps): bump goreleaser/goreleaser from v2.18.2 to v2.18.3

## v2.4.33

- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/ecs
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/eks
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/elasticache
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/eventbridge
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/mq
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/rds
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/sqs
- chore(deps): bump github.com/aws/smithy-go from 1.28.1 to 1.28.2

## v2.4.32

- chore(deps): bump github.com/aws/aws-sdk-go-v2/config
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/apigateway
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/apigatewayv2
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/dynamodb
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/eks
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/elasticache
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/ssm

## v2.4.31

- Add OpenTelemetry tracing support
- Tolerate a prepare request without an experiment key in the ALB static-response attack
- Tolerate stale subnets when mapping NAT gateway AZs
- Depend on extension-kit v1.12.1
- Update dependencies

## v2.4.30

- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/autoscaling
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/dynamodb
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/ec2
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/fis
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/rds
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/sts
- chore(deps): bump goreleaser/goreleaser from v2.18.0 to v2.18.1

## v2.4.29

- chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/ec2/imds
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/apigatewayv2
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/lambda
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/mq
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/sqs
- chore(deps): bump github.com/aws/smithy-go from 1.27.8 to 1.28.1
- chore(deps): bump github.com/stretchr/testify from 1.11.1 to 1.12.1
- chore(deps): bump github.com/testcontainers/testcontainers-go/modules/localstack
- chore(deps): bump goreleaser/goreleaser from v2.17.1 to v2.18.0

## v2.4.28

- chore(deps): bump github.com/aws/aws-sdk-go-v2 from 1.43.6 to 1.43.7
- chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/ec2/imds
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/apigateway
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/ecs
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/kafka
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/rds
- chore(deps): bump github.com/moby/go-archive from 0.2.0 to 0.3.0
- chore(deps): bump github.com/steadybit/discovery-kit/go/discovery_kit_test
- chore(deps): bump github.com/testcontainers/testcontainers-go

## v2.4.27

- chore(deps): bump steadybit kits and drop Go patch pin (#961)
- chore(deps): pin goreleaser build toolchain to go1.26.6
- chore(deps): use go-version-file, drop patch pin (go 1.26) (#960)

## v2.4.26

- chore(deps): bump github.com/aws/aws-sdk-go-v2 from 1.43.4 to 1.43.5
- chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/ec2/imds
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/apigateway
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/autoscaling
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/eventbridge
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/kafka
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/sqs

## v2.4.25

- chore(deps): bump github.com/aws/aws-sdk-go-v2 from 1.43.2 to 1.43.4
- chore(deps): bump github.com/aws/aws-sdk-go-v2/config
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/apigatewayv2
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/dynamodb
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/fis
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/mq
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/rds

## v2.4.24

- chore(deps): bump github.com/aws/aws-sdk-go-v2/config
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/apigateway
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/apigatewayv2
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/applicationautoscaling
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/ec2
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/lambda
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/rds
- feat: support filtering targets out of discovery
- fix: rename aws.zone label to "Zone" for consistency across cloud extensions

## v2.4.23

- chore(deps): update dependencies

## v2.4.22

- chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/ec2/imds
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/applicationautoscaling
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/dynamodb
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/ec2
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/ecs
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/eks
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/fis
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/sqs
- chore(deps): bump github.com/getkin/kin-openapi from 0.138.0 to 0.144.0
- chore(deps): bump goreleaser/goreleaser from v2.17.0 to v2.17.1

## v2.4.21

- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/apigatewayv2
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/autoscaling
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/dynamodb
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/elasticache
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/kafka
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/lambda
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/rds
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/sts
- ci: skip build on .trivyignore.yml-only changes [skip ci]

## v2.4.20

- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/apigatewayv2
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/applicationautoscaling
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/ec2
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/fis
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/lambda
- chore(deps): bump go to 1.26.5 (#907)
- chore(deps): bump golang.org/x/crypto from 0.51.0 to 0.52.0
- refactor: register extension index via exthttp.RegisterRevisionedHandler (#909)

## v2.4.19

- chore(deps): bump github.com/aws/aws-sdk-go-v2/config
- chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/ec2/imds
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/apigateway
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/dynamodb
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/ec2
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/ecs
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/eks
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/elasticache
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/kafka
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/mq
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/ssm
- chore(deps): bump github.com/aws/smithy-go from 1.27.1 to 1.27.3
- chore(deps): bump github.com/steadybit/action-kit/go/action_kit_sdk
- chore(deps): bump goreleaser/goreleaser from v2.16.0 to v2.17.0
- chore: add Claude Code workflows (#889)
- chore: silence SonarQube finding on secrets: inherit in Claude workflows
- fix: guard the ECS SSM heartbeat map with a mutex to prevent a `concurrent map writes` crash when multiple ECS task attacks run concurrently
- fix: prevent concurrent map writes crash in ECS SSM heartbeat (#890)

## v2.4.18

- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/apigateway
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/dynamodb
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/ec2
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/eks
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/kafka
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/mq
- chore(deps): bump github.com/steadybit/extension-kit
- chore(deps): bump github.com/testcontainers/testcontainers-go/modules/localstack
- chore(deps): bump golang.org/x/net to v0.55.0 (CVE-2026-39821) (#878)

## v2.4.17

- chore(deps): bump alpine from 3.23 to 3.24
- chore(deps): bump github.com/aws/aws-sdk-go-v2/credentials
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/apigatewayv2
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/ec2
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/fis
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/lambda

## v2.4.16

- chore(deps): bump github.com/aws/aws-sdk-go-v2 from 1.41.7 to 1.41.9
- chore(deps): bump github.com/aws/aws-sdk-go-v2 from 1.41.9 to 1.41.12
- chore(deps): bump github.com/aws/aws-sdk-go-v2/feature/ec2/imds
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/apigateway
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/apigatewayv2
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/ecs
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/elasticache
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/eventbridge
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/kafka
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/lambda
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/mq
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/sqs
- chore(deps): bump github.com/aws/aws-sdk-go-v2/service/sts
- chore: update to go 1.26.4
- feat: add weekly auto patch-release workflow

## v2.4.15

- Add discovery for 11 new AWS services: API Gateway, ASG, DynamoDB, EBS, EKS cluster + node group, EventBridge Rule, Amazon MQ Broker, NAT Gateway, NLB, SQS
- Add attacks: Suspend ASG Processes, Trigger EKS Nodegroup Terminate Instance, Trigger MQ Broker Reboot, Disable EventBridge Rule, Throttle API Gateway (REST v1 + HTTP v2), Change Queue Visibility Timeout, Change Read/Write Table Capacity
- Fix DynamoDB throttle attack to reject no-op capacity changes at Prepare
- Fix API Gateway HTTP v2 throttle to restore account defaults on stop
- Rename API Gateway Stage target to API Gateway
- Update dependencies

## v2.4.14

- Bump Go to 1.26.3
- Update dependencies

## v2.4.13

- Bump Go to 1.26.2
- Update dependencies

## v2.4.12

- Bump Go to 1.25.9
- Add tag per arn for elb rules
- Update dependencies

## v2.4.10

- feat(chart): split image.name into image.registry + image.name
- Support global.priorityClassName
- Support enrichment for argo rollouts
- Update alpine packages in Docker image to address CVEs
- Update dependencies

## v2.4.9

- Update dependencies

## v2.4.8

- Update dependencies

## v2.4.7

- Update dependencies

## v2.4.6

- Update dependencies

## v2.4.5

- Add AWS ECS Fargate network attacks
- Add Windows host enrichment rule
- Update dependencies

## v2.4.4

- Update dependencies
- Add support for GovCloud arns

## v2.4.3

- Fixed a bug where the extension `aws.zone.id` was not set for all targets

## v2.4.2

- Update dependencies

## v2.4.1

- Added optional [tag filtering](README.md#tag-filters) for all discoveries
- Added an [advanced method](README.md#advanced-assume-role-configuration) to configure role assuming for the extension.
- include tags in the discovery of MSK clusters (requires new permission `tag:GetResources`)
- include tags in the discovery of Elasticache (requires new permission `tag:GetResources`)
- Update dependencies

## v2.4.0

- ignore ecs services and tasks with a tag `steadybit.com/discovery-disabled` set to `true`
- don't cache zones forever (for example removed permissions should lead to removed targets in the platform)
- include tags in the discovery of Lambda functions (requires new permission `tag:GetResources`)
- add vpc name to targets (requires new permission `ec2:DescribeVpcs`, can be disabled by `STEADYBIT_EXTENSION_DISCOVERY_DISABLED_VPC`)
- add subnet target discovery
- Update dependencies

## v2.3.6

- Use uid instead of name for user statement in Dockerfile

## v2.3.5

- Multi region support
- EC2 Instance State Attack allows to start a stopped instance

## v2.3.4

- Don't fail AWS Blackhole if account != service owner
- Update dependencies

## v2.3.3

- Added MSK Support
	- Discovery of MSK Brokers
 	- Action to trigger a reboot of a broker
- Added Elasticache support
	- Discovery of Elasticache Nodegroups
	- Action to trigger a failover of a nodegroup
- Fix graceful shutdown
- Fix `categroy` and `technology` of ECS Stop Task attack
- Update dependencies (go 1.23)

## v2.3.2

- Update dependencies
- Update docs and parameters for Lamba Attacks to use https://github.com/steadybit/failure-lambda
- Prevent concurrent executions of Lambda Attacks with the same Failure-SSM-Parameter

## v2.3.1

- Fix ECS Stop Task Action

## v2.3.0

- Update dependencies (go 1.22)
- Revisited AZ Blackhole attack
  - Reduced amount of required API calls
  - Added tests for rollback behaviour
  - Fixed a bug where an unused network acl wasn't deleted
- Added ECS Support
  - Discovery for Tasks and Services
  - Action to stop a Task
  - Action to scale a Service
  - Actions to inject CPU/IO/memory stress or disk fill for a Task using SSM see [README-ecs-ssm-setup.md](./README-ecs-ssm-setup.md) for the necessary setup
  - Check Service Task count
  - Service Event Log
  - Requires new permissions (or needs to be disabled via `STEADYBIT_EXTENSION_DISCOVERY_DISABLED_ECS`)
    ```
    "ecs:ListClusters",
    "ecs:ListTasks",
    "ecs:DescribeTasks",
    "ecs:ListServices",
    "ecs:DescribeServices",
    "ecs:StopTask",
    "ecs:UpdateService"
    ```
- Added ELB Support
  - Discovery for Application Load Balancers
  - Action to return a static response for a Load Balancer Listener
  - Requires new permissions (or needs to be disabled via `STEADYBIT_EXTENSION_DISCOVERY_DISABLED_ELB`)
    ```
    "elasticloadbalancing:DescribeLoadBalancers",
    "elasticloadbalancing:DescribeListeners",
    "elasticloadbalancing:DescribeTags",
    "elasticloadbalancing:DescribeRules",
    "elasticloadbalancing:SetRulePriorities",
    "elasticloadbalancing:CreateRule",
    "elasticloadbalancing:DeleteRule",
    "elasticloadbalancing:AddTags",
    "elasticloadbalancing:RemoveTags"
    ```

## v2.2.25

- Update dependencies
- Add Force Failover parameter to Trigger RDS Instance Reboot

## v2.2.24

- Make attribute for EC2 data enrichment configurable via `STEADYBIT_EXTENSION_ENRICH_EC2_DATA_MATCHER_ATTRIBUTE`
- Update dependencies

## v2.2.23

- Update dependencies

## v2.2.22

- Update dependencies

## v2.2.21

- Update discovery_kit_sdk to v1.0.5, to resolve error in caching discovery
- Update dependencies

## v2.2.20

- consume RDS instance and cluster tags
- Update dependencies

## v2.2.19

- Update dependencies

## v2.2.18

- Update dependencies
- fixed enrichment for jvm instances

## v2.2.17

- ignore erroneous roleArns during initialization

## v2.2.16

- use discovery_kit_sdk for discoveries
- add `aws.zone.id` to ec2- and rds-instances
- added `aws.zone.id` to all enrichment rules

## v2.2.15

- Added `pprof` endpoints for debugging purposes
- Update dependencies
- Enrichment for kubernetes-statefulsets, -daemonsets, -nodes and -pods

## v2.2.14

- Possibility to exclude attributes from discovery

## v2.2.13

- Fix: `slice index out of range` error in discovery

## v2.2.12

- Fix: `DiscoveryDisabled*`-Properties are working again

## v2.2.11

- Make Discovery Intervals configurable
- Keep a copy of current targets in discoveries and call aws apis not in the context of the agent request.
- Allow parallel API calls using a configurable amount of worker threads via `STEADYBIT_EXTENSION_WORKER_THREADS`

## v2.2.10

- Add enrichment rules for kubernetes deployments
- Make targets to recieve EC2 data configurable via `STEADYBIT_EXTENSION_ENRICH_EC2_DATA_FOR_TARGET_TYPES`

## v2.2.9

- user service icons for actions

## v2.2.8

- collect EC2 instance state in discovery

## v2.2.7

- update dependencies

## v2.2.5

- migration to new unified steadybit actionIds and targetTypes
- added hint to aws account lookup of the agent in case of an error

## v2.2.4

- update dependencies

## v2.2.3

- replace RDS instance downtime attack with RDS instance stop attack

## v2.2.2

 - add RDS instance downtime attack
 - add RDS cluster failover attack
 - add RDS cluster discovery

## v2.2.1

- Add linux package build

## v2.2.0

- Prefix label attributes at ec2 target discovery with `aws-ec2.`.

## v2.1.1

- Support read only file system
- Update dependencies

## v2.1.0

- Support Readiness & Liveness probes (requires helm chart version >= 2.0.0)
- Refactored to use `action_kit_sdk` and thus use the extended rollback safety while having connection issues
- Added Lambda discovery & actions (requires new permissions)

## v2.0.0

- Renamed attack `ec2-instance.state` to `com.github.steadybit.extension_aws.ec2_instance.state`
- Added EC2-Instance discovery
- Added Zone-Discovery and Availability Zone Blackhole attack
- Added AWS FIS-Experiment discovery and AWS FIS-Experiment action

## v1.8.0

- Print build information on extension startup.

## v1.7.1

 - Add missing `kind` field to both actions.

## v1.7.0

 - Support creation of a TLS server through the environment variables `STEADYBIT_EXTENSION_TLS_SERVER_CERT` and `STEADYBIT_EXTENSION_TLS_SERVER_KEY`. Both environment variables must refer to files containing the certificate and key in PEM format.
 - Support mutual TLS through the environment variable `STEADYBIT_EXTENSION_TLS_CLIENT_CAS`. The environment must refer to a comma-separated list of files containing allowed clients' CA certificates in PEM format.

## v1.6.0

 - Support for AWS role assumption. This permits one extension instance from gathering data from multiple AWS accounts. To configure this, you must set the `STEADYBIT_EXTENSION_ASSUME_ROLES` environment variable to a comma-separated list of role ARNs. Example: `STEADYBIT_EXTENSION_ASSUME_ROLES='arn:aws:iam::1111111111:role/steadybit-extension-aws,arn:aws:iam::22222222:role/steadybit-extension-aws'`.

## v1.5.0

 - Support for the `STEADYBIT_LOG_FORMAT` env variable. When set to `json`, extensions will log JSON lines to stderr.

## v1.4.0

 - Restrict discovery execution to AWS agents to avoid common issues.
 - The log level can now be configured through the `STEADYBIT_LOG_LEVEL` environment variable.

## v1.3.0

 - Expose AWS RDS instance status in target table

## v1.2.0

 - Report AWS RDS instance status

## v1.1.0

 - EC2 instance state attacks, i.e., EC2 instance stop, reboot, hibernate and terminate.

## v1.0.0

 - Initial release
