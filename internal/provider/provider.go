package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Ensure SyncthingProvider satisfies the expected interfaces.
var _ provider.Provider = &SyncthingProvider{}

type SyncthingProvider struct {
	// version is set by goreleaser/main.go at build time; unused for a
	// local-only provider but kept for parity with the framework scaffold.
	version string
}

type syncthingProviderModel struct {
	Endpoint types.String `tfsdk:"endpoint"`
	APIKey   types.String `tfsdk:"api_key"`
}

func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &SyncthingProvider{version: version}
	}
}

func (p *SyncthingProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "syncthing"
	resp.Version = p.version
}

func (p *SyncthingProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a Syncthing instance's folders and devices declaratively, against its REST config API.",
		Attributes: map[string]schema.Attribute{
			"endpoint": schema.StringAttribute{
				Required:    true,
				Description: "Base URL of the Syncthing instance, e.g. https://syncthing.costascomputers.com",
			},
			"api_key": schema.StringAttribute{
				Required:    true,
				Sensitive:   true,
				Description: "Syncthing REST API key (Settings > General > API Key in its GUI).",
			},
		},
	}
}

func (p *SyncthingProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var data syncthingProviderModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	c := newClient(data.Endpoint.ValueString(), data.APIKey.ValueString())
	resp.ResourceData = c
}

func (p *SyncthingProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		NewFolderResource,
		NewDeviceResource,
	}
}

func (p *SyncthingProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return nil
}
