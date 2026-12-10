package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/outscale/goutils/sdk/batch"
	"github.com/outscale/osc-sdk-go/v3/pkg/profile"
	"github.com/outscale/terraform-provider-outscale/internal/client"
	"github.com/outscale/terraform-provider-outscale/internal/services/oapi"
	"github.com/outscale/terraform-provider-outscale/version"
)

func deprecatedMsg(attr string, alternative ...string) string {
	base := "'%s' attribute is deprecated"
	if len(alternative) > 0 {
		base += ": " + alternative[0]
	}

	return fmt.Sprintf(base+". It will be removed in the next major version of the provider.", attr)
}

// Provider ...
func Provider() *schema.Provider {
	return &schema.Provider{
		Schema: map[string]*schema.Schema{
			"access_key_id": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "The Access Key ID for API operations.",
			},
			"secret_key_id": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "The Secret Key ID for API operations.",
			},
			"region": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "The Region for API operations.",
			},
			"endpoints": {
				Type:       schema.TypeSet,
				Optional:   true,
				Deprecated: deprecatedMsg("endpoints", "use the 'api' or 'oks' block for per-service configuration"),
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"api": {
							Type:        schema.TypeString,
							Optional:    true,
							Description: "The Endpoint for Outscale API operations.",
						},
						"oks": {
							Type:        schema.TypeString,
							Optional:    true,
							Description: "The Endpoint for OKS API operations.",
						},
					},
				},
			},
			"api": {
				Type:     schema.TypeList,
				Optional: true,
				MaxItems: 1,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"endpoint": {
							Type:     schema.TypeString,
							Optional: true,
						},
						"region": {
							Type:     schema.TypeString,
							Optional: true,
						},
						"x509_cert_path": {
							Type:        schema.TypeString,
							Optional:    true,
							Description: "Path to the x509 certificate",
							Deprecated:  deprecatedMsg("x509_cert_path"),
						},
						"x509_key_path": {
							Type:        schema.TypeString,
							Optional:    true,
							Description: "Path to the x509 key",
							Deprecated:  deprecatedMsg("x509_key_path"),
						},
						"insecure": {
							Type:        schema.TypeBool,
							Optional:    true,
							Description: "TLS insecure connection",
						},
					},
				},
			},
			"oks": {
				Type:     schema.TypeList,
				Optional: true,
				MaxItems: 1,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"endpoint": {
							Type:     schema.TypeString,
							Optional: true,
						},
						"region": {
							Type:     schema.TypeString,
							Optional: true,
						},
					},
				},
			},
			"oos": {
				Type:     schema.TypeList,
				Optional: true,
				MaxItems: 1,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"endpoint": {
							Type:     schema.TypeString,
							Optional: true,
						},
						"region": {
							Type:     schema.TypeString,
							Optional: true,
						},
					},
				},
			},
			"x509_cert_path": {
				Type:        schema.TypeString,
				Optional:    true,
				Deprecated:  deprecatedMsg("x509_cert_path"),
				Description: "Path to the x509 certificate for IaaS API operations.",
			},
			"x509_key_path": {
				Type:        schema.TypeString,
				Optional:    true,
				Deprecated:  deprecatedMsg("x509_key_path"),
				Description: "Path to the x509 key for IaaS API operations.",
			},
			"config_file": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "Path to the configuration file in which you have defined your credentials.",
			},
			"profile": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "Name of your profile in which you define your credencial",
			},
			"sanitize": {
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     true,
				Description: "Sanitize sensitive data in the logs. Defaults to true.",
			},
			"insecure": {
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Deprecated:  deprecatedMsg("insecure", "use the 'api' or 'oks' block for per-service configuration"),
				Description: "TLS insecure connection for IaaS API operations.",
			},
		},

		ResourcesMap: map[string]*schema.Resource{
			"outscale_vm":                       oapi.ResourceOutscaleVM(),
			"outscale_image":                    oapi.ResourceOutscaleImage(),
			"outscale_tag":                      oapi.ResourceOutscaleTags(),
			"outscale_nic":                      oapi.ResourceOutscaleNic(),
			"outscale_image_launch_permission":  oapi.ResourceOutscaleImageLaunchPermission(),
			"outscale_nic_link":                 oapi.ResourceOutscaleNetworkInterfaceAttachment(),
			"outscale_nic_private_ip":           oapi.ResourceOutscaleNetworkInterfacePrivateIP(),
			"outscale_load_balancer_attributes": oapi.ResourceOutscaleLoadBalancerAttributes(),
			"outscale_image_export_task":        oapi.ResourceOutscaleImageExportTask(),
			"outscale_snapshot_export_task":     oapi.ResourceOutscaleSnapshotExportTask(),
		},
		DataSourcesMap: map[string]*schema.Resource{
			"outscale_vm":                            oapi.DataSourceOutscaleVM(),
			"outscale_vms":                           oapi.DataSourceOutscaleVMS(),
			"outscale_security_group":                oapi.DataSourceOutscaleSecurityGroup(),
			"outscale_security_groups":               oapi.DataSourceOutscaleSecurityGroups(),
			"outscale_image":                         oapi.DataSourceOutscaleImage(),
			"outscale_images":                        oapi.DataSourceOutscaleImages(),
			"outscale_tag":                           oapi.DataSourceOutscaleTag(),
			"outscale_tags":                          oapi.DataSourceOutscaleTags(),
			"outscale_public_ip":                     oapi.DataSourceOutscalePublicIP(),
			"outscale_public_ips":                    oapi.DataSourceOutscalePublicIPS(),
			"outscale_volume":                        oapi.DataSourceOutscaleVolume(),
			"outscale_volumes":                       oapi.DataSourceOutscaleVolumes(),
			"outscale_nat_service":                   oapi.DataSourceOutscaleNatService(),
			"outscale_nat_services":                  oapi.DataSourceOutscaleNatServices(),
			"outscale_keypair":                       oapi.DataSourceOutscaleKeyPair(),
			"outscale_keypairs":                      oapi.DataSourceOutscaleKeyPairs(),
			"outscale_vm_state":                      oapi.DataSourceOutscaleVMState(),
			"outscale_vm_states":                     oapi.DataSourceOutscaleVMStates(),
			"outscale_internet_service":              oapi.DataSourceOutscaleInternetService(),
			"outscale_internet_services":             oapi.DataSourceOutscaleInternetServices(),
			"outscale_subnet":                        oapi.DataSourceOutscaleSubnet(),
			"outscale_subnets":                       oapi.DataSourceOutscaleSubnets(),
			"outscale_net":                           oapi.DataSourceOutscaleVpc(),
			"outscale_nets":                          oapi.DataSourceOutscaleVpcs(),
			"outscale_net_attributes":                oapi.DataSourceOutscaleVpcAttr(),
			"outscale_route_table":                   oapi.DataSourceOutscaleRouteTable(),
			"outscale_route_tables":                  oapi.DataSourceOutscaleRouteTables(),
			"outscale_snapshot":                      oapi.DataSourceOutscaleSnapshot(),
			"outscale_snapshots":                     oapi.DataSourceOutscaleSnapshots(),
			"outscale_net_peering":                   oapi.DataSourceOutscaleNetPeering(),
			"outscale_net_peerings":                  oapi.DataSourceOutscaleNetPeerings(),
			"outscale_nics":                          oapi.DataSourceOutscaleNics(),
			"outscale_nic":                           oapi.DataSourceOutscaleNic(),
			"outscale_client_gateway":                oapi.DataSourceOutscaleClientGateway(),
			"outscale_client_gateways":               oapi.DataSourceOutscaleClientGateways(),
			"outscale_virtual_gateway":               oapi.DataSourceOutscaleVirtualGateway(),
			"outscale_virtual_gateways":              oapi.DataSourceOutscaleVirtualGateways(),
			"outscale_vpn_connection":                oapi.DataSourceOutscaleVPNConnection(),
			"outscale_vpn_connections":               oapi.DataSourceOutscaleVPNConnections(),
			"outscale_access_key":                    oapi.DataSourceOutscaleAccessKey(),
			"outscale_access_keys":                   oapi.DataSourceOutscaleAccessKeys(),
			"outscale_dhcp_option":                   oapi.DataSourceOutscaleDHCPOption(),
			"outscale_dhcp_options":                  oapi.DataSourceOutscaleDHCPOptions(),
			"outscale_load_balancer":                 oapi.DataSourceOutscaleLoadBalancer(),
			"outscale_load_balancer_listener_rule":   oapi.DataSourceOutscaleLoadBalancerLDRule(),
			"outscale_load_balancer_listener_rules":  oapi.DataSourceOutscaleLoadBalancerLDRules(),
			"outscale_load_balancer_tags":            oapi.DataSourceOutscaleLBUTags(),
			"outscale_load_balancer_vm_health":       oapi.DataSourceOutscaleLoadBalancerVmsHeals(),
			"outscale_load_balancers":                oapi.DataSourceOutscaleLoadBalancers(),
			"outscale_vm_types":                      oapi.DataSourceOutscaleVMTypes(),
			"outscale_net_access_point":              oapi.DataSourceOutscaleNetAccessPoint(),
			"outscale_net_access_points":             oapi.DataSourceOutscaleNetAccessPoints(),
			"outscale_flexible_gpu":                  oapi.DataSourceOutscaleFlexibleGpu(),
			"outscale_flexible_gpus":                 oapi.DataSourceOutscaleFlexibleGpus(),
			"outscale_subregions":                    oapi.DataSourceOutscaleSubregions(),
			"outscale_regions":                       oapi.DataSourceOutscaleRegions(),
			"outscale_net_access_point_services":     oapi.DataSourceOutscaleNetAccessPointServices(),
			"outscale_flexible_gpu_catalog":          oapi.DataSourceOutscaleFlexibleGpuCatalog(),
			"outscale_product_type":                  oapi.DataSourceOutscaleProductType(),
			"outscale_product_types":                 oapi.DataSourceOutscaleProductTypes(),
			"outscale_quotas":                        oapi.DataSourceOutscaleQuotas(),
			"outscale_image_export_task":             oapi.DataSourceOutscaleImageExportTask(),
			"outscale_image_export_tasks":            oapi.DataSourceOutscaleImageExportTasks(),
			"outscale_server_certificate":            oapi.DataSourceOutscaleServerCertificate(),
			"outscale_server_certificates":           oapi.DataSourceOutscaleServerCertificates(),
			"outscale_snapshot_export_task":          oapi.DataSourceOutscaleSnapshotExportTask(),
			"outscale_snapshot_export_tasks":         oapi.DataSourceOutscaleSnapshotExportTasks(),
			"outscale_ca":                            oapi.DataSourceOutscaleCa(),
			"outscale_cas":                           oapi.DataSourceOutscaleCas(),
			"outscale_api_access_rule":               oapi.DataSourceOutscaleApiAccessRule(),
			"outscale_api_access_rules":              oapi.DataSourceOutscaleApiAccessRules(),
			"outscale_api_access_policy":             oapi.DataSourceOutscaleApiAccessPolicy(),
			"outscale_public_catalog":                oapi.DataSourceOutscalePublicCatalog(),
			"outscale_account":                       oapi.DataSourceAccount(),
			"outscale_accounts":                      oapi.DataSourceAccounts(),
			"outscale_users":                         oapi.DataSourceUsers(),
			"outscale_user":                          oapi.DataSourceUser(),
			"outscale_user_groups":                   oapi.DataSourceUserGroups(),
			"outscale_user_groups_per_user":          oapi.DataSourceUserGroupsPerUser(),
			"outscale_user_group":                    oapi.DataSourceUserGroup(),
			"outscale_policy":                        oapi.DataSourcePolicy(),
			"outscale_policies":                      oapi.DataSourcePolicies(),
			"outscale_policies_linked_to_user":       oapi.DataSourcePoliciesLinkedToUser(),
			"outscale_entities_linked_to_policy":     oapi.DataSourceEntitiesLinkedToPolicy(),
			"outscale_policies_linked_to_user_group": oapi.DataSourcePoliciesLinkedToUserGroup(),
		},

		ConfigureContextFunc: providerConfigureClient,
	}
}

var userAgent = "terraform-provider-outscale/" + version.Version

func buildOSCConfig(d *schema.ResourceData) profile.Options {
	base := profile.Options{
		Overrides: profile.Fields{
			AccessKey: d.Get("access_key_id").(string),
			SecretKey: d.Get("secret_key_id").(string),
			Endpoints: make(map[profile.OscService]string),
		},
	}

	if blocks, ok := d.Get("api").([]any); ok && len(blocks) > 0 {
		if api, ok := blocks[0].(map[string]any); ok {
			base.Overrides.Endpoints[profile.OscServiceApi], _ = api["endpoint"].(string)
			base.Overrides.Region, _ = api["region"].(string)
			base.Overrides.X509ClientCert, _ = api["x509_cert_path"].(string)
			base.Overrides.X509ClientKey, _ = api["x509_key_path"].(string)
		}
	}

	// fallback to deprecated configuration
	if base.Overrides.Endpoints[profile.OscServiceApi] == "" {
		endpointsSet := d.Get("endpoints").(*schema.Set)
		for _, endpointsSetI := range endpointsSet.List() {
			if endpoints, ok := endpointsSetI.(map[string]any); ok {
				if v, ok := endpoints["api"].(string); ok && v != "" {
					base.Overrides.Endpoints[profile.OscServiceApi] = v
				}
			}
		}
	}
	if base.Overrides.X509ClientCert == "" {
		base.Overrides.X509ClientCert = d.Get("x509_cert_path").(string)
	}
	if base.Overrides.X509ClientKey == "" {
		base.Overrides.X509ClientKey = d.Get("x509_key_path").(string)
	}
	if base.Overrides.Region == "" {
		base.Overrides.Region = d.Get("region").(string)
	}

	// we need to get rawconfig to detect if a value is unset
	raw := d.GetRawConfig()
	if raw.IsKnown() && !raw.IsNull() {
		if value := raw.GetAttr("config_file"); value.IsKnown() && !value.IsNull() {
			base.FilePath = new(value.AsString())
		}
		if value := raw.GetAttr("profile"); value.IsKnown() && !value.IsNull() {
			base.ProfileName = new(value.AsString())
		}
		if api := raw.GetAttr("api"); api.IsKnown() && !api.IsNull() {
			blocks := api.AsValueSlice()
			if len(blocks) > 0 && blocks[0].IsKnown() && !blocks[0].IsNull() {
				if value := blocks[0].GetAttr("insecure"); value.IsKnown() && !value.IsNull() {
					base.Overrides.TlsSkipVerify = new(value.True())
				}
			}
		}
		if base.Overrides.TlsSkipVerify == nil {
			if value := raw.GetAttr("insecure"); value.IsKnown() && !value.IsNull() {
				base.Overrides.TlsSkipVerify = new(value.True())
			}
		}
	}

	return base
}

func providerConfigureClient(ctx context.Context, d *schema.ResourceData) (any, diag.Diagnostics) {
	opts := client.Options{
		UserAgent: userAgent,
		Sanitize:  d.Get("sanitize").(bool),
	}
	oscConfig := buildOSCConfig(d)

	osc, _, err := client.NewOSCClient(ctx, oscConfig, opts)
	if err != nil {
		return nil, diag.FromErr(err)
	}

	clients := &client.Clients{
		OSC: osc,
	}

	// Create a long-lived context for batchers with tflog subsystem configured
	// Each provider call uses a new context from the provider's global context
	// Configure's ctx does not work as it gets cancelled after Configure completes
	batcherCtx := context.WithoutCancel(ctx)

	clients.VmBatcher = batch.NewVmBatcherByID(oapi.BatcherInterval, clients.OSC)
	go clients.VmBatcher.Run(batcherCtx)

	clients.VolumeBatcher = batch.NewVolumeBatcherByID(oapi.BatcherInterval, clients.OSC)
	go clients.VolumeBatcher.Run(batcherCtx)

	return clients, nil
}
