// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: 2023 Steadybit GmbH

package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/KimMachineGun/automemlimit" // By default, it sets `GOMEMLIMIT` to 90% of cgroup's memory limit.
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/steadybit/action-kit/go/action_kit_api/v2"
	"github.com/steadybit/action-kit/go/action_kit_sdk"
	"github.com/steadybit/discovery-kit/go/discovery_kit_api"
	"github.com/steadybit/discovery-kit/go/discovery_kit_sdk"
	"github.com/steadybit/extension-aws/v2/config"
	"github.com/steadybit/extension-aws/v2/extapigateway"
	"github.com/steadybit/extension-aws/v2/extasg"
	"github.com/steadybit/extension-aws/v2/extdynamodb"
	"github.com/steadybit/extension-aws/v2/extec2"
	"github.com/steadybit/extension-aws/v2/extecs"
	"github.com/steadybit/extension-aws/v2/exteks"
	"github.com/steadybit/extension-aws/v2/extelasticache"
	"github.com/steadybit/extension-aws/v2/extelb"
	"github.com/steadybit/extension-aws/v2/exteventbridge"
	"github.com/steadybit/extension-aws/v2/extfis"
	"github.com/steadybit/extension-aws/v2/extlambda"
	"github.com/steadybit/extension-aws/v2/extmq"
	"github.com/steadybit/extension-aws/v2/extmsk"
	"github.com/steadybit/extension-aws/v2/extrds"
	"github.com/steadybit/extension-aws/v2/extsqs"
	"github.com/steadybit/extension-aws/v2/utils"
	"github.com/steadybit/extension-kit/extbuild"
	"github.com/steadybit/extension-kit/exthealth"
	"github.com/steadybit/extension-kit/exthttp"
	"github.com/steadybit/extension-kit/extlogging"
	"github.com/steadybit/extension-kit/extotel"
	"github.com/steadybit/extension-kit/extruntime"
	"github.com/steadybit/extension-kit/extsignals"
)

func main() {
	extlogging.InitZeroLog()

	// Export OpenTelemetry traces when an OTLP endpoint is configured, so an
	// operator debugging a slow or timing-out action can see what happened inside
	// this extension. Off, and free, until OTEL_EXPORTER_OTLP_ENDPOINT is set —
	// see the extension-kit README for the full set of variables.
	extotel.InitOpenTelemetry()
	extbuild.PrintBuildInformation()
	extruntime.LogRuntimeInformation(zerolog.DebugLevel)
	exthealth.StartProbes(8086)
	exthealth.SetReady(false)

	ctx := context.Background()
	awsConfigForRootAccount, err := awsconfig.LoadDefaultConfig(ctx)
	if err != nil {
		log.Fatal().Err(err).Msgf("Failed to load AWS configuration")
	}

	config.ParseConfiguration(awsConfigForRootAccount.Region)

	utils.InitializeAwsAccess(config.Config, awsConfigForRootAccount)
	extec2.InitializeEc2Util()

	ctx, cancel := SignalCanceledContext()

	registerHandlers(ctx)

	extsignals.AddSignalHandler(extsignals.SignalHandler{
		Handler: func(signal os.Signal) {
			cancel()
		},
		Order: extsignals.OrderStopCustom,
		Name:  "custom-extension-aws",
	})
	extsignals.ActivateSignalHandlers()

	action_kit_sdk.RegisterCoverageEndpoints()
	exthealth.SetReady(true)

	exthttp.Listen(exthttp.ListenOpts{
		Port: 8085,
	})
}

func SignalCanceledContext() (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.Background())
	c := make(chan os.Signal, 1)
	signal.Notify(c, syscall.SIGINT, syscall.SIGTERM, syscall.SIGUSR1)

	go func() {
		select {
		case <-c:
			cancel()
		case <-ctx.Done():
		}
	}()

	return ctx, func() {
		signal.Stop(c)
		cancel()
	}
}

func registerHandlers(ctx context.Context) {
	cfg := config.Config
	discovery_kit_sdk.Register(utils.NewCommonAttributeDescriber())

	if !cfg.DiscoveryDisabledApigateway {
		discovery_kit_sdk.Register(extapigateway.NewApigatewayDiscovery(ctx))
		action_kit_sdk.RegisterAction(extapigateway.NewApigatewayThrottleAttack())
	}

	if !cfg.DiscoveryDisabledAsg {
		discovery_kit_sdk.Register(extasg.NewAsgDiscovery(ctx))
		action_kit_sdk.RegisterAction(extasg.NewAsgSuspendProcessesAttack())
	}

	if !cfg.DiscoveryDisabledRds {
		discovery_kit_sdk.Register(extrds.NewRdsInstanceDiscovery(ctx))
		action_kit_sdk.RegisterAction(extrds.NewRdsInstanceRebootAttack())
		action_kit_sdk.RegisterAction(extrds.NewRdsInstanceStopAttack())

		discovery_kit_sdk.Register(extrds.NewRdsClusterDiscovery(ctx))
		action_kit_sdk.RegisterAction(extrds.NewRdsClusterFailoverAttack())
	}

	if !cfg.DiscoveryDisabledZone {
		discovery_kit_sdk.Register(extec2.NewAzDiscovery(ctx))
		action_kit_sdk.RegisterAction(extec2.NewAzBlackholeAction())
	} else if !cfg.DiscoveryDisabledVpc {
		extec2.RefreshVpcNamesPeriodically(ctx, time.Duration(cfg.DiscoveryIntervalZone)*time.Second)
	}

	if !cfg.DiscoveryDisabledSubnet {
		discovery_kit_sdk.Register(extec2.NewSubnetDiscovery(ctx))
		action_kit_sdk.RegisterAction(extec2.NewSubnetBlackholeAction())
	}

	if !cfg.DiscoveryDisabledEc2 {
		discovery_kit_sdk.Register(extec2.NewEc2InstanceDiscovery(ctx))
		action_kit_sdk.RegisterAction(extec2.NewEc2InstanceStateAction())
	}

	if !cfg.DiscoveryDisabledNatGateway {
		discovery_kit_sdk.Register(extec2.NewNatGatewayDiscovery(ctx))
	}

	if !cfg.DiscoveryDisabledEbs {
		discovery_kit_sdk.Register(extec2.NewEbsVolumeDiscovery(ctx))
	}

	if !cfg.DiscoveryDisabledSqs {
		discovery_kit_sdk.Register(extsqs.NewQueueDiscovery(ctx))
		action_kit_sdk.RegisterAction(extsqs.NewQueueVisibilityTimeoutAttack())
	}

	if !cfg.DiscoveryDisabledEventbridge {
		discovery_kit_sdk.Register(exteventbridge.NewRuleDiscovery(ctx))
		action_kit_sdk.RegisterAction(exteventbridge.NewRuleDisableAttack())
	}

	if !cfg.DiscoveryDisabledFis {
		discovery_kit_sdk.Register(extfis.NewFisTemplateDiscovery(ctx))
		action_kit_sdk.RegisterAction(extfis.NewFisExperimentAction())
	}

	if !cfg.DiscoveryDisabledMq {
		discovery_kit_sdk.Register(extmq.NewBrokerDiscovery(ctx))
		action_kit_sdk.RegisterAction(extmq.NewBrokerRebootAttack())
	}

	if !cfg.DiscoveryDisabledMsk {
		discovery_kit_sdk.Register(extmsk.NewMskClusterDiscovery(ctx))
		action_kit_sdk.RegisterAction(extmsk.NewMskRebootBrokerAttack())
	}

	if !cfg.DiscoveryDisabledLambda {
		discovery_kit_sdk.Register(extlambda.NewLambdaDiscovery(ctx))
		action_kit_sdk.RegisterAction(extlambda.NewInjectStatusCodeAction())
		action_kit_sdk.RegisterAction(extlambda.NewInjectExceptionAction())
		action_kit_sdk.RegisterAction(extlambda.NewInjectLatencyAction())
		action_kit_sdk.RegisterAction(extlambda.NewFillDiskspaceAction())
		action_kit_sdk.RegisterAction(extlambda.NewDenylistAction())
	}

	if !cfg.DiscoveryDisabledEcs {
		serviceDiscoveryPoller := extecs.NewServiceDescriptionPoller()
		serviceDiscoveryPoller.Start(ctx)

		discovery_kit_sdk.Register(extecs.NewEcsTaskDiscovery(ctx))
		discovery_kit_sdk.Register(extecs.NewEcsServiceDiscovery(ctx))
		action_kit_sdk.RegisterAction(extecs.NewEcsTaskStopAction())
		action_kit_sdk.RegisterAction(extecs.NewEcsServiceScaleAction())
		action_kit_sdk.RegisterAction(extecs.NewEcsTaskStopProcessAction())
		action_kit_sdk.RegisterAction(extecs.NewEcsTaskStressCpuAction())
		action_kit_sdk.RegisterAction(extecs.NewEcsTaskStressMemoryAction())
		action_kit_sdk.RegisterAction(extecs.NewEcsTaskStressIoAction())
		action_kit_sdk.RegisterAction(extecs.NewEcsTaskFillDiskAction())
		action_kit_sdk.RegisterAction(extecs.NewEcsTaskNetworkBlockholePortAction())
		action_kit_sdk.RegisterAction(extecs.NewEcsTaskNetworkDnsAction())
		action_kit_sdk.RegisterAction(extecs.NewEcsTaskNetworkDelayAction())
		action_kit_sdk.RegisterAction(extecs.NewEcsTaskNetworkLossAction())
		action_kit_sdk.RegisterAction(extecs.NewEcsServiceEventLogAction(serviceDiscoveryPoller))
		action_kit_sdk.RegisterAction(extecs.NewEcsServiceTaskCountCheckAction(serviceDiscoveryPoller))
	}

	if !cfg.DiscoveryDisabledDynamodb {
		discovery_kit_sdk.Register(extdynamodb.NewTableDiscovery(ctx))
		action_kit_sdk.RegisterAction(extdynamodb.NewTableThrottleAttack())
	}

	if !cfg.DiscoveryDisabledEks {
		discovery_kit_sdk.Register(exteks.NewEksClusterDiscovery(ctx))
		discovery_kit_sdk.Register(exteks.NewEksNodegroupDiscovery(ctx))
		action_kit_sdk.RegisterAction(exteks.NewEksNodegroupTerminateInstancesAttack())
	}

	if !cfg.DiscoveryDisabledElasticache {
		discovery_kit_sdk.Register(extelasticache.NewElasticacheReplicationGroupDiscovery(ctx))
		action_kit_sdk.RegisterAction(extelasticache.NewElasticacheNodeGroupFailoverAttack())
	}

	if !cfg.DiscoveryDisabledElb {
		discovery_kit_sdk.Register(extelb.NewAlbDiscovery(ctx))
		action_kit_sdk.RegisterAction(extelb.NewAlbStaticResponseAction())
		discovery_kit_sdk.Register(extelb.NewNlbDiscovery(ctx))
	}

	exthttp.RegisterRevisionedHandler("/", getExtensionList)
}

type ExtensionListResponse struct {
	action_kit_api.ActionList
	discovery_kit_api.DiscoveryList
}

func getExtensionList() ExtensionListResponse {
	return ExtensionListResponse{
		ActionList:    action_kit_sdk.GetActionList(),
		DiscoveryList: discovery_kit_sdk.GetDiscoveryList(),
	}
}
