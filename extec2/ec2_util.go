package extec2

import (
	"context"
	"errors"
	"fmt"
	"github.com/aws/aws-sdk-go-v2/aws"
	awshttp "github.com/aws/aws-sdk-go-v2/aws/transport/http"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/rs/zerolog/log"
	"github.com/steadybit/discovery-kit/go/discovery_kit_api"
	"github.com/steadybit/extension-aws/v2/config"
	"github.com/steadybit/extension-aws/v2/utils"
	"sync"
	"time"
)

var (
	Util *util
)

type util struct {
	zones sync.Map
	vpcs  sync.Map
}

func InitializeEc2Util() {
	Util = &util{
		zones: sync.Map{},
		vpcs:  sync.Map{},
	}
	_, _ = utils.ForEveryConfiguredAwsAccess(InitEc2UtilForAccount, context.Background(), "availability zone")
}

// RefreshVpcNamesPeriodically keeps the VPC names up to date while the availability zone discovery, which refreshes
// them otherwise, is disabled.
func RefreshVpcNamesPeriodically(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		log.Warn().Msgf("The availability zone discovery interval is %s, so the vpc names are not refreshed after the start.", interval)
		return
	}
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_, _ = utils.ForEveryConfiguredAwsAccess(func(account *utils.AwsAccess, ctx context.Context) ([]discovery_kit_api.Target, error) {
					initVpcCache(ec2.NewFromConfig(account.AwsConfig), account.AccountNumber, account.Region, ctx)
					return nil, nil
				}, ctx, "vpc")
			}
		}
	}()
}

// InitEc2UtilForAccount refreshes the availability zones and VPCs of the account. It returns an error if the
// availability zones could not be loaded and there are none from an earlier refresh.
func InitEc2UtilForAccount(account *utils.AwsAccess, ctx context.Context) ([]discovery_kit_api.Target, error) {
	zonesErr := initZonesCache(ec2.NewFromConfig(account.AwsConfig), account.AccountNumber, account.Region, ctx)
	initVpcCache(ec2.NewFromConfig(account.AwsConfig), account.AccountNumber, account.Region, ctx)
	return nil, zonesErr
}

type AZDescribeAvailabilityZonesApi interface {
	DescribeAvailabilityZones(ctx context.Context, params *ec2.DescribeAvailabilityZonesInput, optFns ...func(*ec2.Options)) (*ec2.DescribeAvailabilityZonesOutput, error)
}

// initZonesCache loads the availability zones of the account and region. If that fails, the zones of the last
// successful refresh are kept, because zones rarely change and an empty list would remove them and the zone id of
// other targets. Without an earlier refresh, the error is returned.
func initZonesCache(client AZDescribeAvailabilityZonesApi, awsAccountNumber string, region string, ctx context.Context) error {
	key := awsAccountNumber + "-" + region
	output, err := client.DescribeAvailabilityZones(ctx, &ec2.DescribeAvailabilityZonesInput{
		AllAvailabilityZones: aws.Bool(false),
	})
	if err != nil {
		var re *awshttp.ResponseError
		if errors.As(err, &re) && re.HTTPStatusCode() == 403 {
			log.Error().Msgf("Not Authorized to discover availability zones for account %s and region %s. If this is intended, you can disable the discovery by setting STEADYBIT_EXTENSION_DISCOVERY_DISABLED_ZONE=true. Details: %s", awsAccountNumber, region, re.Error())
			Util.zones.Store(key, []types.AvailabilityZone{})
			return nil
		}
		if _, ok := Util.zones.Load(key); ok {
			log.Warn().Err(err).Msgf("Failed to refresh the availability zones for account %s and region %s, keeping the zones of the last successful refresh.", awsAccountNumber, region)
			return nil
		}
		return fmt.Errorf("failed to load the availability zones: %w", err)
	}
	Util.zones.Store(key, output.AvailabilityZones)
	return nil
}

// initVpcCache loads the VPCs of the account and region, which give targets their aws.vpc.name. If that fails, the
// VPCs of the last successful refresh are kept, so that aws.vpc.name doesn't change to the bare VPC id.
func initVpcCache(client ec2.DescribeVpcsAPIClient, awsAccountNumber string, region string, ctx context.Context) {
	key := awsAccountNumber + "-" + region
	if config.Config.DiscoveryDisabledVpc {
		Util.vpcs.Store(key, []types.Vpc{})
		return
	}
	output, err := client.DescribeVpcs(ctx, &ec2.DescribeVpcsInput{})
	if err != nil {
		var re *awshttp.ResponseError
		if errors.As(err, &re) && re.HTTPStatusCode() == 403 {
			log.Error().Msgf("Not Authorized to discover vpcs for account %s and region %s. If this is intended, you can disable the discovery by setting STEADYBIT_EXTENSION_DISCOVERY_DISABLED_VPC=true. Details: %s", awsAccountNumber, region, re.Error())
			Util.vpcs.Store(key, []types.Vpc{})
			return
		}
		if _, ok := Util.vpcs.Load(key); ok {
			log.Warn().Err(err).Msgf("Failed to refresh the vpcs for account %s and region %s, keeping the vpcs of the last successful refresh.", awsAccountNumber, region)
			return
		}
		log.Error().Err(err).Msgf("Failed to load vpcs for account %s and region %s, so aws.vpc.name shows the vpc id until they can be loaded.", awsAccountNumber, region)
		return
	}
	Util.vpcs.Store(key, output.Vpcs)
}

type GetZoneUtil interface {
	GetZone(awsAccountNumber string, region string, awsZone string) *types.AvailabilityZone
}

func (zones *util) GetZones(account *utils.AwsAccess) []types.AvailabilityZone {
	awsAccountNumber := account.AccountNumber
	region := account.Region
	value, ok := zones.zones.Load(awsAccountNumber + "-" + region)
	if !ok {
		return []types.AvailabilityZone{}
	}
	return value.([]types.AvailabilityZone)
}

type GetVpcNameUtil interface {
	GetVpcName(awsAccountNumber string, region string, vpcId string) string
}

func (zones *util) GetVpcName(awsAccountNumber string, region string, vpcId string) string {
	value, ok := zones.vpcs.Load(awsAccountNumber + "-" + region)
	if !ok {
		return vpcId
	}
	for _, vpc := range value.([]types.Vpc) {
		if aws.ToString(vpc.VpcId) == vpcId {
			for _, tag := range vpc.Tags {
				if aws.ToString(tag.Key) == "Name" {
					return aws.ToString(tag.Value) + " (" + vpcId + ")"
				}
			}
		}
	}
	return vpcId
}

type GetZonesUtil interface {
	GetZones(account *utils.AwsAccess) []types.AvailabilityZone
}

func (zones *util) GetZone(awsAccountNumber string, region string, awsZone string) *types.AvailabilityZone {
	value, ok := zones.zones.Load(awsAccountNumber + "-" + region)
	if !ok {
		return nil
	}
	for _, zone := range value.([]types.AvailabilityZone) {
		if aws.ToString(zone.ZoneName) == awsZone {
			return &zone
		}
	}
	return nil
}
