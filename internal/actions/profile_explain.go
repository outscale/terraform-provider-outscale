package actions

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/hashicorp/terraform-plugin-framework/action"
	"github.com/outscale/terraform-provider-outscale/internal/client"
)

type profileExplainAction struct {
	meta *client.Clients
}

func NewProfileExplain() action.Action {
	return &profileExplainAction{}
}

func (d *profileExplainAction) Configure(ctx context.Context, req action.ConfigureRequest, resp *action.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	clients, ok := req.ProviderData.(*client.Clients)

	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Action Configure Type",
			fmt.Sprintf("Expected *client.Clients, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)

		return
	}

	d.meta = clients
}

func (r *profileExplainAction) Metadata(ctx context.Context, req action.MetadataRequest, resp *action.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_profile_explain"
}

func (a *profileExplainAction) Schema(ctx context.Context, req action.SchemaRequest, resp *action.SchemaResponse) {
}

func (d *profileExplainAction) Invoke(ctx context.Context, req action.InvokeRequest, resp *action.InvokeResponse) {
	check := func(err error) {
		if err != nil {
			resp.Diagnostics.AddError("Unable to build profile explanation table", err.Error())
		}
	}

	for _, service := range slices.Sorted(maps.Keys(d.meta.Profiles)) {
		profile := d.meta.Profiles[service]
		values := *profile.Profile

		var message strings.Builder
		_, err := fmt.Fprintf(&message, "\nProfile explanation for %s Client:\n", strings.ToUpper(service))
		check(err)

		table := tabwriter.NewWriter(&message, 0, 0, 2, ' ', 0)
		_, err = fmt.Fprintln(table, "Field\tSource\tValue")
		check(err)

		row := func(field string, value any) {
			if source, ok := profile.Explanation.Sources[field]; ok {
				_, err := fmt.Fprintf(table, "%s\t%s\t%v\n", field, source, value)
				check(err)
			}
		}

		row("AccessKey", values.AccessKey)
		row("SecretKey", values.SecretKey)
		row("Login", values.Login)
		row("Password", values.Password)
		row("Protocol", values.Protocol)
		row("Region", values.Region)
		row("X509ClientCert", values.X509ClientCert)
		row("X509ClientCertB64", values.X509ClientCertB64)
		row("X509ClientKey", values.X509ClientKey)
		row("X509ClientKeyB64", values.X509ClientKeyB64)
		row("TlsSkipVerify", *values.TlsSkipVerify)
		for _, name := range slices.Sorted(maps.Keys(values.Endpoints)) {
			row("Endpoints."+name, values.Endpoints[name])
		}
		err = table.Flush()
		check(err)

		if profile.Explanation.File != nil {
			_, err := fmt.Fprintf(&message, "\nConfiguration file: %s\nProfile name: %s", *profile.Explanation.File, profile.Profile.Name)
			check(err)
		}

		if resp.Diagnostics.HasError() {
			return
		}

		resp.SendProgress(action.InvokeProgressEvent{
			Message: message.String(),
		})
	}
}
