package provider

import (
	"context"
	"os"

	"github.com/hashicorp/terraform-plugin-framework/action"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

type hostupProvider struct{ version string }

func New(version string) func() provider.Provider {
	return func() provider.Provider { return &hostupProvider{version: version} }
}

func (p *hostupProvider) Metadata(_ context.Context, _ provider.MetadataRequest, r *provider.MetadataResponse) {
	r.TypeName, r.Version = "hostup", p.version
}

func (*hostupProvider) Schema(_ context.Context, _ provider.SchemaRequest, r *provider.SchemaResponse) {
	r.Schema = schema.Schema{Description: "Community provider for HostUp API v2. Set HOSTUP_API_KEY for account resources."}
}

func (*hostupProvider) Configure(_ context.Context, _ provider.ConfigureRequest, r *provider.ConfigureResponse) {
	c := newClient(os.Getenv("HOSTUP_API_KEY"))
	r.DataSourceData, r.ResourceData = c, c
	r.ActionData = c
}

func (*hostupProvider) DataSources(context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		func() datasource.DataSource { return &vpsData{} },
		func() datasource.DataSource { return &planData{} },
	}
}

func (*hostupProvider) Resources(context.Context) []func() resource.Resource {
	return []func() resource.Resource{func() resource.Resource { return &sshKeyResource{} }}
}

func (*hostupProvider) Actions(context.Context) []func() action.Action {
	return []func() action.Action{func() action.Action { return &orderAction{} }}
}
