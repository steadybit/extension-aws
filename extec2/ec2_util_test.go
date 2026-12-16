package extec2

import (
	"context"
	"errors"
	"net/http"

	awshttp "github.com/aws/aws-sdk-go-v2/aws/transport/http"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
	smithyhttp "github.com/aws/smithy-go/transport/http"
	"github.com/steadybit/extension-aws/v2/utils"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"sync"
	"testing"
)

type ec2UtilsClientMock struct {
	mock.Mock
}

func (m *ec2UtilsClientMock) DescribeAvailabilityZones(ctx context.Context, params *ec2.DescribeAvailabilityZonesInput, optFns ...func(*ec2.Options)) (*ec2.DescribeAvailabilityZonesOutput, error) {
	args := m.Called(ctx, params, optFns)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*ec2.DescribeAvailabilityZonesOutput), args.Error(1)
}

func TestAwsZones(t *testing.T) {
	// Given
	Util = &util{
		zones: sync.Map{},
	}
	mockedApi42 := new(ec2UtilsClientMock)
	mockedReturnValue42 := ec2.DescribeAvailabilityZonesOutput{
		AvailabilityZones: []types.AvailabilityZone{
			{
				ZoneName:   new("eu-central-1a"),
				RegionName: new("eu-central-1"),
				ZoneId:     new("euc1-az1"),
			},
			{
				ZoneName:   new("eu-central-1b"),
				RegionName: new("eu-central-1"),
				ZoneId:     new("euc1-az3"),
			},
		},
	}
	mockedApi42.On("DescribeAvailabilityZones", mock.Anything, mock.Anything, mock.Anything).Return(&mockedReturnValue42, nil)

	mockedApi4711 := new(ec2UtilsClientMock)
	mockedReturnValue4711 := ec2.DescribeAvailabilityZonesOutput{
		AvailabilityZones: []types.AvailabilityZone{},
	}
	mockedApi4711.On("DescribeAvailabilityZones", mock.Anything, mock.Anything, mock.Anything).Return(&mockedReturnValue4711, nil)

	// When
	initZonesCache(mockedApi42, "42", "eu-central-1", context.Background())
	initZonesCache(mockedApi4711, "4711", "eu-central-1", context.Background())

	// Then
	assert.Equal(t, &mockedReturnValue42.AvailabilityZones[0], Util.GetZone("42", "eu-central-1", "eu-central-1a"))
	assert.Nil(t, Util.GetZone("42", "eu-central-1", "eu-central-1c"))
	assert.Nil(t, Util.GetZone("4711", "eu-central-1", "eu-central-1a"))

	assert.Equal(t, mockedReturnValue42.AvailabilityZones, Util.GetZones(&utils.AwsAccess{AccountNumber: "42", Region: "eu-central-1"}))
	assert.Equal(t, []types.AvailabilityZone{}, Util.GetZones(&utils.AwsAccess{AccountNumber: "4711", Region: "eu-central-1"}))
	assert.Equal(t, []types.AvailabilityZone{}, Util.GetZones(&utils.AwsAccess{AccountNumber: "0815", Region: "eu-central-1"}))
}

type vpcClientMock struct {
	mock.Mock
}

func (m *vpcClientMock) DescribeVpcs(ctx context.Context, params *ec2.DescribeVpcsInput, optFns ...func(*ec2.Options)) (*ec2.DescribeVpcsOutput, error) {
	args := m.Called(ctx, params, optFns)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*ec2.DescribeVpcsOutput), args.Error(1)
}

func forbidden() error {
	return &awshttp.ResponseError{ResponseError: &smithyhttp.ResponseError{
		Response: &smithyhttp.Response{Response: &http.Response{StatusCode: 403}},
		Err:      errors.New("not authorized"),
	}}
}

var testZones = []types.AvailabilityZone{{ZoneName: new("eu-central-1a"), RegionName: new("eu-central-1"), ZoneId: new("euc1-az2")}}

func TestZonesRefreshFailureKeepsTheLastZones(t *testing.T) {
	Util = &util{}
	api := new(ec2UtilsClientMock)
	api.On("DescribeAvailabilityZones", mock.Anything, mock.Anything, mock.Anything).Return(&ec2.DescribeAvailabilityZonesOutput{AvailabilityZones: testZones}, nil).Once()
	api.On("DescribeAvailabilityZones", mock.Anything, mock.Anything, mock.Anything).Return(nil, errors.New("throttled")).Once()

	require.NoError(t, initZonesCache(api, "42", "eu-central-1", context.Background()))
	require.NoError(t, initZonesCache(api, "42", "eu-central-1", context.Background()))

	assert.Equal(t, testZones, Util.GetZones(&utils.AwsAccess{AccountNumber: "42", Region: "eu-central-1"}))
	assert.Equal(t, "euc1-az2", *Util.GetZone("42", "eu-central-1", "eu-central-1a").ZoneId)
}

func TestZonesLoadFailureWithoutEarlierZonesReportsAnError(t *testing.T) {
	Util = &util{}
	api := new(ec2UtilsClientMock)
	api.On("DescribeAvailabilityZones", mock.Anything, mock.Anything, mock.Anything).Return(nil, errors.New("throttled"))

	err := initZonesCache(api, "42", "eu-central-1", context.Background())

	assert.ErrorContains(t, err, "failed to load the availability zones: throttled")
	assert.Empty(t, Util.GetZones(&utils.AwsAccess{AccountNumber: "42", Region: "eu-central-1"}))
}

func TestZonesNotAuthorizedStoresNoZones(t *testing.T) {
	Util = &util{}
	api := new(ec2UtilsClientMock)
	api.On("DescribeAvailabilityZones", mock.Anything, mock.Anything, mock.Anything).Return(&ec2.DescribeAvailabilityZonesOutput{AvailabilityZones: testZones}, nil).Once()
	api.On("DescribeAvailabilityZones", mock.Anything, mock.Anything, mock.Anything).Return(nil, forbidden()).Once()

	require.NoError(t, initZonesCache(api, "42", "eu-central-1", context.Background()))
	require.NoError(t, initZonesCache(api, "42", "eu-central-1", context.Background()))

	assert.Empty(t, Util.GetZones(&utils.AwsAccess{AccountNumber: "42", Region: "eu-central-1"}))
}

func TestVpcRefreshFailureKeepsTheVpcName(t *testing.T) {
	Util = &util{}
	api := new(vpcClientMock)
	vpcs := []types.Vpc{{VpcId: new("vpc-1"), Tags: []types.Tag{{Key: new("Name"), Value: new("prod")}}}}
	api.On("DescribeVpcs", mock.Anything, mock.Anything, mock.Anything).Return(&ec2.DescribeVpcsOutput{Vpcs: vpcs}, nil).Once()
	api.On("DescribeVpcs", mock.Anything, mock.Anything, mock.Anything).Return(nil, errors.New("throttled")).Once()

	initVpcCache(api, "42", "eu-central-1", context.Background())
	initVpcCache(api, "42", "eu-central-1", context.Background())

	assert.Equal(t, "prod (vpc-1)", Util.GetVpcName("42", "eu-central-1", "vpc-1"))
}

func TestVpcLoadFailureWithoutEarlierVpcsFallsBackToTheId(t *testing.T) {
	Util = &util{}
	api := new(vpcClientMock)
	api.On("DescribeVpcs", mock.Anything, mock.Anything, mock.Anything).Return(nil, errors.New("throttled"))

	initVpcCache(api, "42", "eu-central-1", context.Background())

	assert.Equal(t, "vpc-1", Util.GetVpcName("42", "eu-central-1", "vpc-1"))
}
