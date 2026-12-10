package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework-validators/boolvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/action"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/outscale/goutils/sdk/batch"
	"github.com/outscale/osc-sdk-go/v3/pkg/profile"
	"github.com/outscale/terraform-provider-outscale/internal/actions"
	"github.com/outscale/terraform-provider-outscale/internal/client"
	"github.com/outscale/terraform-provider-outscale/internal/framework/fwhelpers"
	"github.com/outscale/terraform-provider-outscale/internal/framework/fwhelpers/to"
	"github.com/outscale/terraform-provider-outscale/internal/services/oapi"
	"github.com/outscale/terraform-provider-outscale/internal/services/oks"
	"github.com/outscale/terraform-provider-outscale/internal/services/oos"
	"k8s.io/utils/keymutex"
)

var (
	_ provider.Provider                       = &FrameworkProvider{}
	_ provider.ProviderWithEphemeralResources = &FrameworkProvider{}
	_ provider.ProviderWithActions            = &FrameworkProvider{}
)

type FrameworkProvider struct {
	version     string
	onConfigure func(*client.Clients)
}

func New(version string) provider.Provider {
	return &FrameworkProvider{
		version: version,
	}
}

func NewWithConfigure(version string, on func(*client.Clients)) provider.Provider {
	return &FrameworkProvider{
		version:     version,
		onConfigure: on,
	}
}

type ProviderModel struct {
	AccessKey  types.String `tfsdk:"access_key_id"`
	SecretKey  types.String `tfsdk:"secret_key_id"`
	Region     types.String `tfsdk:"region"`
	API        types.List   `tfsdk:"api"`
	OKS        types.List   `tfsdk:"oks"`
	OOS        types.List   `tfsdk:"oos"`
	ConfigFile types.String `tfsdk:"config_file"`
	Profile    types.String `tfsdk:"profile"`
	Sanitize   types.Bool   `tfsdk:"sanitize"`

	// Deprecated
	X509KeyPath  types.String `tfsdk:"x509_key_path"`
	X509CertPath types.String `tfsdk:"x509_cert_path"`
	Endpoints    []Endpoints  `tfsdk:"endpoints"`
	Insecure     types.Bool   `tfsdk:"insecure"`
}

type APIModel struct {
	X509CertPath types.String `tfsdk:"x509_cert_path"`
	X509KeyPath  types.String `tfsdk:"x509_key_path"`
	Insecure     types.Bool   `tfsdk:"insecure"`
	Endpoint     types.String `tfsdk:"endpoint"`
	Region       types.String `tfsdk:"region"`
}

type OKSModel struct {
	Endpoint types.String `tfsdk:"endpoint"`
	Region   types.String `tfsdk:"region"`
}

type OOSModel struct {
	Endpoint types.String `tfsdk:"endpoint"`
	Region   types.String `tfsdk:"region"`
}

type Endpoints struct {
	API types.String `tfsdk:"api"`
	OKS types.String `tfsdk:"oks"`
	OOS types.String `tfsdk:"oos"`
}

func (p *FrameworkProvider) Metadata(ctx context.Context, req provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "outscale"
	resp.Version = p.version
}

func (p *FrameworkProvider) Schema(ctx context.Context, req provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Blocks: map[string]schema.Block{
			"endpoints": schema.SetNestedBlock{
				Validators: []validator.Set{
					setvalidator.ConflictsWith(path.MatchRoot("api"), path.MatchRoot("oks")),
				},
				DeprecationMessage: deprecatedMsg("endpoints", "use the 'api' or 'oks' block for per-service configuration"),
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"api": schema.StringAttribute{
							Optional:    true,
							Description: "The Endpoint for Outscale API operations.",
						},
						"oks": schema.StringAttribute{
							Optional:    true,
							Description: "The Endpoint for OKS API operations.",
						},
					},
				},
			},
			"api": schema.ListNestedBlock{
				Validators: []validator.List{
					listvalidator.SizeAtMost(1),
				},
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"endpoint": schema.StringAttribute{
							Optional: true,
						},
						"region": schema.StringAttribute{
							Optional: true,
						},
						"x509_cert_path": schema.StringAttribute{
							Optional:           true,
							Description:        "Path to the x509 certificate",
							DeprecationMessage: deprecatedMsg("x509_cert_path"),
						},
						"x509_key_path": schema.StringAttribute{
							Optional:           true,
							Description:        "Path to the x509 key",
							DeprecationMessage: deprecatedMsg("x509_key_path"),
						},
						"insecure": schema.BoolAttribute{
							Optional:    true,
							Description: "TLS insecure connection",
						},
					},
				},
			},
			"oks": schema.ListNestedBlock{
				Validators: []validator.List{
					listvalidator.SizeAtMost(1),
				},
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"endpoint": schema.StringAttribute{
							Optional: true,
						},
						"region": schema.StringAttribute{
							Optional: true,
						},
					},
				},
			},
			"oos": schema.ListNestedBlock{
				Validators: []validator.List{
					listvalidator.SizeAtMost(1),
				},
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"endpoint": schema.StringAttribute{
							Optional: true,
						},
						"region": schema.StringAttribute{
							Optional: true,
						},
					},
				},
			},
		},

		Attributes: map[string]schema.Attribute{
			"access_key_id": schema.StringAttribute{
				Optional:    true,
				Description: "The Access Key ID for API operations.",
			},
			"secret_key_id": schema.StringAttribute{
				Optional:    true,
				Description: "The Secret Key ID for API operations.",
			},
			"region": schema.StringAttribute{
				Optional:    true,
				Description: "The Region for API operations.",
			},
			"config_file": schema.StringAttribute{
				Optional:    true,
				Description: "Path to the configuration file in which you have defined your credentials.",
			},
			"profile": schema.StringAttribute{
				Optional:    true,
				Description: "Name of your profile in which you define your credencial",
			},
			"sanitize": schema.BoolAttribute{
				Optional:    true,
				Description: "Sanitize sensitive data in the logs. Defaults to true.",
			},
			// Deprecated attributes
			"x509_cert_path": schema.StringAttribute{
				Optional:           true,
				DeprecationMessage: deprecatedMsg("x509_cert_path"),
				Description:        "Path to the x509 certificate for IaaS API operations.",
				Validators: []validator.String{
					stringvalidator.ConflictsWith(path.MatchRoot("api"), path.MatchRoot("oks")),
				},
			},
			"x509_key_path": schema.StringAttribute{
				Optional:           true,
				DeprecationMessage: deprecatedMsg("x509_key_path"),
				Description:        "Path to the x509 key for IaaS API operations.",
				Validators: []validator.String{
					stringvalidator.ConflictsWith(path.MatchRoot("api"), path.MatchRoot("oks")),
				},
			},
			"insecure": schema.BoolAttribute{
				Optional:           true,
				DeprecationMessage: deprecatedMsg("insecure", "use the 'api' or 'oks' block for per-service configuration"),
				Description:        "TLS insecure connection for IaaS API operations.",
				Validators: []validator.Bool{
					boolvalidator.ConflictsWith(path.MatchRoot("api"), path.MatchRoot("oks")),
				},
			},
		},
	}
}

func (p *FrameworkProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var config ProviderModel
	diag := req.Config.Get(ctx, &config)
	if fwhelpers.CheckDiags(resp, diag) {
		return
	}

	// Framework Schema does not handles default values.
	// If not set during Configure, we set them
	if !fwhelpers.IsSet(config.Sanitize) {
		config.Sanitize = types.BoolValue(true)
	}

	clients, err := config.newClients(ctx)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to create Client",
			err.Error(),
		)
		return
	}

	// Create a long-lived context for batchers with tflog subsystem configured
	// Each provider call uses a new context from the provider's global context
	// Configure's ctx does not work as it gets cancelled after Configure completes
	batcherCtx := context.WithoutCancel(ctx)

	clients.VolumeBatcher = batch.NewVolumeBatcherByID(oapi.BatcherInterval, clients.OSC)
	go clients.VolumeBatcher.Run(batcherCtx)

	clients.SecurityGroupBatcher = batch.NewSecurityGroupBatcherByID(oapi.BatcherInterval, clients.OSC)
	go clients.SecurityGroupBatcher.Run(batcherCtx)

	clients.NetBatcher = batch.NewNetBatcherByID(oapi.BatcherInterval, clients.OSC)
	go clients.NetBatcher.Run(batcherCtx)

	clients.SubnetBatcher = batch.NewSubnetBatcherByID(oapi.BatcherInterval, clients.OSC)
	go clients.SubnetBatcher.Run(batcherCtx)

	clients.KeyMutex = keymutex.NewHashed(0)

	resp.DataSourceData = *clients
	resp.ResourceData = *clients
	resp.EphemeralResourceData = *clients
	resp.ActionData = clients

	if p.onConfigure != nil {
		p.onConfigure(clients)
	}
}

func (p *FrameworkProvider) DataSources(ctx context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		oapi.NewDataSourceQuota,

		oks.NewDataSourceOKSQuotas,
		oks.NewDataSourceOKSKubeconfig,
		oks.NewDataSourceCRDTemplates,
	}
}

func (p *FrameworkProvider) Resources(ctx context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		oapi.NewResourceNet,
		oapi.NewResourceAccessKey,
		oapi.NewResourcefGPU,
		oapi.NewResourcefGPULink,
		oapi.NewResourceKeypair,
		oapi.NewResourceSubnet,
		oapi.NewResourceNetPeering,
		oapi.NewResourceNetPeeringAcceptation,
		oapi.NewResourceNetAttributes,
		oapi.NewResourceInternetService,
		oapi.NewResourceInternetServiceLink,
		oapi.NewResourceNetAccessPoint,
		oapi.NewResourceRoute,
		oapi.NewResourceRouteTable,
		oapi.NewResourceRouteTableLink,
		oapi.NewResourceMainRouteTableLink,
		oapi.NewResourceVolume,
		oapi.NewResourceVolumeLink,
		oapi.NewResourceLoadBalancer,
		oapi.NewResourceLBUVms,
		oapi.NewResourceLoadBalancerPolicy,
		oapi.NewResourceLoadBalancerListenerRule,
		oapi.NewResourceSecurityGroup,
		oapi.NewResourceSecurityGroupRule,
		oapi.NewResourcePolicy,
		oapi.NewResourcePolicyVersion,
		oapi.NewResourceUser,
		oapi.NewResourceUserGroup,
		oapi.NewResourceCa,
		oapi.NewResourceApiAccessRule,
		oapi.NewResourceApiAccessPolicy,
		oapi.NewResourcePublicIp,
		oapi.NewResourcePublicIpLink,
		oapi.NewResourceServerCertificate,
		oapi.NewResourceClientGateway,
		oapi.NewResourceVirtualGateway,
		oapi.NewResourceVirtualGatewayLink,
		oapi.NewResourceVirtualGatewayRoutePropagation,
		oapi.NewResourceDhcpOption,
		oapi.NewResourceNatService,
		oapi.NewResourceSnapshot,
		oapi.NewResourceSnapshotAttributes,
		oapi.NewResourceVPNConnection,
		oapi.NewResourceVPNConnectionRoute,

		oks.NewResourceProject,
		oks.NewResourceCluster,
		oks.NewResourceManifest,

		oos.NewResourceBucket,
		oos.NewResourceObject,
		oos.NewResourceObjectCopy,
		oos.NewResourceObjectRetention,
		oos.NewResourceBucketVersioning,
		oos.NewResourceBucketEncryption,
		oos.NewResourceBucketPolicy,
		oos.NewResourceBucketCors,
		oos.NewResourceBucketLifecycle,
		oos.NewResourcePresignedURL,
	}
}

func (p *FrameworkProvider) EphemeralResources(_ context.Context) []func() ephemeral.EphemeralResource {
	return []func() ephemeral.EphemeralResource{
		oapi.NewKeypairEphemeralResource,
	}
}

func (p *FrameworkProvider) Actions(_ context.Context) []func() action.Action {
	return []func() action.Action{
		actions.NewProfileExplain,
	}
}

func (data *ProviderModel) newClients(ctx context.Context) (*client.Clients, error) {
	base := profile.Options{
		Overrides: profile.Fields{
			AccessKey: data.AccessKey.ValueString(),
			SecretKey: data.SecretKey.ValueString(),
		},
	}

	// If Unknown, FW will return an empty string and default SDK value would be lost
	if !data.ConfigFile.IsUnknown() {
		base.FilePath = data.ConfigFile.ValueStringPointer()
	}
	if !data.Profile.IsUnknown() {
		base.ProfileName = data.Profile.ValueStringPointer()
	}

	oscConfig, diags := data.buildOSCConfig(ctx, base)
	if diags.HasError() {
		return nil, fmt.Errorf("failed to build osc config: %v", diags.Errors())
	}
	oksConfig, diags := data.buildOKSConfig(ctx, base)
	if diags.HasError() {
		return nil, fmt.Errorf("failed to build oks config: %v", diags.Errors())
	}
	oosConfig, diags := data.buildOOSConfig(ctx, base)
	if diags.HasError() {
		return nil, fmt.Errorf("failed to build oos config: %v", diags.Errors())
	}

	opts := client.Options{
		UserAgent: userAgent,
		Sanitize:  data.Sanitize.ValueBool(),
	}
	osc, oscProfile, err := client.NewOSCClient(ctx, oscConfig, opts)
	if err != nil {
		return nil, err
	}
	oks, oksProfile, err := client.NewOKSClient(ctx, oksConfig, opts)
	if err != nil {
		return nil, err
	}
	oos, oosProfile, err := client.NewOOSClient(ctx, oosConfig, opts)
	if err != nil {
		return nil, err
	}

	client := &client.Clients{
		OKS: oks,
		OSC: osc,
		OOS: oos,
		Profiles: map[profile.OscService]client.LoadedProfile{
			profile.OscServiceApi: oscProfile,
			profile.OscServiceOKS: oksProfile,
			profile.OscServiceOOS: oosProfile,
		},
	}

	return client, nil
}

func (data *ProviderModel) buildOSCConfig(ctx context.Context, config profile.Options) (profile.Options, diag.Diagnostics) {
	var diags diag.Diagnostics
	config.Overrides.Endpoints = make(map[profile.OscService]string)

	if fwhelpers.IsSet(data.API) {
		apiModel, diag := to.Slice[APIModel](ctx, data.API)
		diags.Append(diag...)
		if diags.HasError() {
			return config, diags
		}

		if len(apiModel) > 0 {
			config.Overrides.Endpoints[profile.OscServiceApi] = apiModel[0].Endpoint.ValueString()
			config.Overrides.Region = apiModel[0].Region.ValueString()
			config.Overrides.X509ClientCert = apiModel[0].X509CertPath.ValueString()
			config.Overrides.X509ClientKey = apiModel[0].X509KeyPath.ValueString()

			if fwhelpers.IsSet(apiModel[0].Insecure) {
				config.Overrides.TlsSkipVerify = apiModel[0].Insecure.ValueBoolPointer()
			}
		}
	}
	// fallback to deprecated configuration
	if config.Overrides.Endpoints[profile.OscServiceApi] == "" && len(data.Endpoints) > 0 {
		config.Overrides.Endpoints[profile.OscServiceApi] = data.Endpoints[0].API.ValueString()
	}
	if config.Overrides.X509ClientCert == "" {
		config.Overrides.X509ClientCert = data.X509CertPath.ValueString()
	}
	if config.Overrides.X509ClientKey == "" {
		config.Overrides.X509ClientKey = data.X509KeyPath.ValueString()
	}
	if config.Overrides.TlsSkipVerify == nil && fwhelpers.IsSet(data.Insecure) {
		config.Overrides.TlsSkipVerify = data.Insecure.ValueBoolPointer()
	}

	// fallback to global attributes
	if config.Overrides.Region == "" && fwhelpers.IsSet(data.Region) {
		config.Overrides.Region = data.Region.ValueString()
	}

	return config, diags
}

func (data *ProviderModel) buildOKSConfig(ctx context.Context, config profile.Options) (profile.Options, diag.Diagnostics) {
	var diags diag.Diagnostics
	config.Overrides.Endpoints = make(map[profile.OscService]string)

	if fwhelpers.IsSet(data.OKS) {
		oksModel, diag := to.Slice[OKSModel](ctx, data.OKS)
		diags.Append(diag...)
		if diags.HasError() {
			return config, diags
		}

		if len(oksModel) > 0 {
			config.Overrides.Endpoints[profile.OscServiceOKS] = oksModel[0].Endpoint.ValueString()
			config.Overrides.Region = oksModel[0].Region.ValueString()
		}
	}
	// fallback to deprecated configuration
	if config.Overrides.Endpoints[profile.OscServiceOKS] == "" && len(data.Endpoints) > 0 {
		config.Overrides.Endpoints[profile.OscServiceOKS] = data.Endpoints[0].OKS.ValueString()
	}
	if config.Overrides.Region == "" {
		config.Overrides.Region = data.Region.ValueString()
	}

	return config, diags
}

func (data *ProviderModel) buildOOSConfig(ctx context.Context, config profile.Options) (profile.Options, diag.Diagnostics) {
	var diags diag.Diagnostics
	config.Overrides.Endpoints = make(map[profile.OscService]string)

	if fwhelpers.IsSet(data.OOS) {
		oosModel, diag := to.Slice[OOSModel](ctx, data.OOS)
		diags.Append(diag...)
		if diags.HasError() {
			return config, diags
		}

		if len(oosModel) > 0 {
			config.Overrides.Endpoints[profile.OscServiceOOS] = oosModel[0].Endpoint.ValueString()
			config.Overrides.Region = oosModel[0].Region.ValueString()
		}
	}
	// fallback to deprecated configuration
	if config.Overrides.Endpoints[profile.OscServiceOOS] == "" && len(data.Endpoints) > 0 {
		config.Overrides.Endpoints[profile.OscServiceOOS] = data.Endpoints[0].OOS.ValueString()
	}
	if config.Overrides.Region == "" {
		config.Overrides.Region = data.Region.ValueString()
	}

	return config, diags
}
