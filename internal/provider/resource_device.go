package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ resource.Resource = &DeviceResource{}
var _ resource.ResourceWithImportState = &DeviceResource{}

type DeviceResource struct {
	client *client
}

func NewDeviceResource() resource.Resource {
	return &DeviceResource{}
}

type deviceResourceModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Addresses   types.List   `tfsdk:"addresses"`
	Introducer  types.Bool   `tfsdk:"introducer"`
	Compression types.String `tfsdk:"compression"`
	Paused      types.Bool   `tfsdk:"paused"`
}

func (r *DeviceResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_device"
}

func (r *DeviceResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A Syncthing remote device this instance can share folders with.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Required:    true,
				Description: "Syncthing device ID. Immutable - changing it replaces the device.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "Display name shown in Syncthing's UI.",
			},
			"addresses": schema.ListAttribute{
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Description: "Addresses to try connecting to. Defaults to [\"dynamic\"] (global discovery).",
			},
			"introducer": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
				Description: "Whether this device is trusted to introduce other devices.",
			},
			"compression": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString("metadata"),
				Description: "One of always, metadata, never.",
			},
			"paused": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
				Description: "Whether syncing with this device is paused.",
			},
		},
	}
}

func (r *DeviceResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Resource Configure Type", fmt.Sprintf("expected *client, got %T", req.ProviderData))
		return
	}
	r.client = c
}

func (r *DeviceResource) modelToDevice(ctx context.Context, m deviceResourceModel) (*device, error) {
	var addresses []string
	if m.Addresses.IsUnknown() || m.Addresses.IsNull() {
		addresses = []string{"dynamic"}
	} else if err := m.Addresses.ElementsAs(ctx, &addresses, false); err != nil {
		return nil, fmt.Errorf("reading addresses list: %v", err)
	}
	return &device{
		DeviceID:    m.ID.ValueString(),
		Name:        m.Name.ValueString(),
		Addresses:   addresses,
		Introducer:  m.Introducer.ValueBool(),
		Compression: m.Compression.ValueString(),
		Paused:      m.Paused.ValueBool(),
	}, nil
}

func (r *DeviceResource) deviceToModel(ctx context.Context, d *device) (deviceResourceModel, error) {
	addressesList, diags := types.ListValueFrom(ctx, types.StringType, d.Addresses)
	if diags.HasError() {
		return deviceResourceModel{}, fmt.Errorf("converting addresses list: %v", diags)
	}
	return deviceResourceModel{
		ID:          types.StringValue(d.DeviceID),
		Name:        types.StringValue(d.Name),
		Addresses:   addressesList,
		Introducer:  types.BoolValue(d.Introducer),
		Compression: types.StringValue(d.Compression),
		Paused:      types.BoolValue(d.Paused),
	}, nil
}

func (r *DeviceResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan deviceResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	d, err := r.modelToDevice(ctx, plan)
	if err != nil {
		resp.Diagnostics.AddError("Error building device", err.Error())
		return
	}
	if err := r.client.createDevice(d); err != nil {
		resp.Diagnostics.AddError("Error creating device", err.Error())
		return
	}

	model, err := r.deviceToModel(ctx, d)
	if err != nil {
		resp.Diagnostics.AddError("Error decoding device", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

func (r *DeviceResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state deviceResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	d, err := r.client.getDevice(state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error reading device", err.Error())
		return
	}
	if d.DeviceID == "" {
		resp.State.RemoveResource(ctx)
		return
	}

	model, err := r.deviceToModel(ctx, d)
	if err != nil {
		resp.Diagnostics.AddError("Error decoding device", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

func (r *DeviceResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan deviceResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	d, err := r.modelToDevice(ctx, plan)
	if err != nil {
		resp.Diagnostics.AddError("Error building device", err.Error())
		return
	}
	if err := r.client.updateDevice(d); err != nil {
		resp.Diagnostics.AddError("Error updating device", err.Error())
		return
	}

	model, err := r.deviceToModel(ctx, d)
	if err != nil {
		resp.Diagnostics.AddError("Error decoding device", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

func (r *DeviceResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state deviceResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.client.deleteDevice(state.ID.ValueString()); err != nil {
		resp.Diagnostics.AddError("Error deleting device", err.Error())
		return
	}
}

func (r *DeviceResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
