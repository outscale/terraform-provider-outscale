package client

import (
	"context"
	"fmt"
	"regexp"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/outscale/goutils/sdk/batch"
	"github.com/outscale/goutils/sdk/sanitize"
	"github.com/outscale/osc-sdk-go/services/oks/v3"
	"github.com/outscale/osc-sdk-go/services/oos/v3"
	"github.com/outscale/osc-sdk-go/v3/pkg/options"
	"github.com/outscale/osc-sdk-go/v3/pkg/profile"

	"github.com/outscale/osc-sdk-go/services/osc/v3"
	"github.com/outscale/terraform-provider-outscale/internal/logging"
	"k8s.io/utils/keymutex"
)

type Clients struct {
	OKS *oks.Client
	OSC *osc.Client
	OOS *oos.Client

	Profiles map[profile.OscService]LoadedProfile

	// OSC API Batchers
	VmBatcher            *batch.BatcherByID[osc.Vm]
	VolumeBatcher        *batch.BatcherByID[osc.Volume]
	SecurityGroupBatcher *batch.BatcherByID[osc.SecurityGroup]
	NetBatcher           *batch.BatcherByID[osc.Net]
	SubnetBatcher        *batch.BatcherByID[osc.Subnet]

	KeyMutex keymutex.KeyMutex
}

type LoadedProfile struct {
	Profile     *profile.Profile
	Explanation profile.Explanation
}

// Defines provider-specific client options
type Options struct {
	UserAgent string
	Sanitize  bool
}

var hostRegex = regexp.MustCompile(`^(?:https://)?api\.[a-z0-9-]+\.outscale\.com$`)

func NewOSCClient(ctx context.Context, profileOpts profile.Options, opts Options) (*osc.Client, LoadedProfile, error) {
	loaded, err := LoadProfile(ctx, profile.OscServiceApi, profileOpts)
	if err != nil {
		return nil, loaded, fmt.Errorf("new osc profile: %w", err)
	}

	// SDKv2 handled endpoint as the host of the client, so we normalize it to a full endpoint to be backward compatible
	if hostRegex.MatchString(loaded.Profile.Endpoints[profile.OscServiceApi]) {
		loaded.Profile.Endpoints[profile.OscServiceApi] = fmt.Sprintf("%s://api.%s.outscale.com/api/v1", loaded.Profile.Protocol, loaded.Profile.Region)
	}

	logger := options.WithLogging(logging.NewTflogWrapper(opts.Sanitize))
	agent := options.WithUseragent(opts.UserAgent)

	osc, err := osc.NewClient(loaded.Profile, agent, logger)

	if opts.Sanitize {
		loaded.Profile = sanitize.Sanitize(loaded.Profile)
	}

	return osc, loaded, err
}

func NewOKSClient(ctx context.Context, profileOpts profile.Options, opts Options) (*oks.Client, LoadedProfile, error) {
	loaded, err := LoadProfile(ctx, profile.OscServiceOKS, profileOpts)
	if err != nil {
		return nil, loaded, fmt.Errorf("new oks profile: %w", err)
	}

	logger := options.WithLogging(logging.NewTflogWrapper(opts.Sanitize))
	agent := options.WithUseragent(opts.UserAgent)

	oks, err := oks.NewClient(loaded.Profile, agent, logger)

	if opts.Sanitize {
		loaded.Profile = sanitize.Sanitize(loaded.Profile)
	}

	return oks, loaded, err
}

func NewOOSClient(ctx context.Context, profileOpts profile.Options, opts Options) (*oos.Client, LoadedProfile, error) {
	loaded, err := LoadProfile(ctx, profile.OscServiceOOS, profileOpts)
	if err != nil {
		return nil, loaded, fmt.Errorf("new oos profile: %w", err)
	}

	s3opts := []config.LoadOptionsFunc{
		logging.WithSmithyTFLogMiddleware(),
		config.WithLogger(logging.NewSmithyTFLogWrapper()),
		config.WithClientLogMode(aws.LogRetries),
		config.WithAppID(opts.UserAgent),
		oos.WithUseragent(opts.UserAgent),
	}

	oos, err := oos.NewClient(ctx, loaded.Profile, s3opts...)

	if opts.Sanitize {
		loaded.Profile = sanitize.Sanitize(loaded.Profile)
	}

	return oos, loaded, err
}

func LoadProfile(ctx context.Context, service profile.OscService, opts profile.Options) (LoadedProfile, error) {
	var loaded LoadedProfile

	optsFunc := func(target *profile.Options) error {
		*target = opts
		return nil
	}

	var explanation profile.Explanation
	sdkProfile, err := profile.NewWith(optsFunc, profile.ExplainTo(&explanation))
	if err != nil {
		return loaded, err
	}

	fields := map[string]any{
		"service":      service,
		"profile_name": sdkProfile.Name,
		"sources":      explanation.Sources,
	}
	if explanation.File != nil {
		fields["config_file"] = *explanation.File
	}
	tflog.Info(ctx, "Loaded profile explanation", fields)

	loaded.Profile = sdkProfile
	loaded.Explanation = explanation

	return loaded, nil
}
