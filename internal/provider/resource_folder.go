package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ resource.Resource = &FolderResource{}
var _ resource.ResourceWithImportState = &FolderResource{}

type FolderResource struct {
	client *client
}

func NewFolderResource() resource.Resource {
	return &FolderResource{}
}

type folderResourceModel struct {
	ID                types.String `tfsdk:"id"`
	Label             types.String `tfsdk:"label"`
	Path              types.String `tfsdk:"path"`
	Type              types.String `tfsdk:"type"`
	Devices           types.List   `tfsdk:"devices"`
	FSWatcherEnabled  types.Bool   `tfsdk:"fs_watcher_enabled"`
	RescanIntervalS   types.Int64  `tfsdk:"rescan_interval_s"`
	IgnoreDelete      types.Bool   `tfsdk:"ignore_delete"`
	IgnorePermissions types.Bool   `tfsdk:"ignore_permissions"`
}

func (r *FolderResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_folder"
}

func (r *FolderResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A Syncthing folder (share). id must match Syncthing's own folder id.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Required:    true,
				Description: "Folder id, e.g. \"tv\". Immutable - changing it replaces the folder.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"label": schema.StringAttribute{
				Required:    true,
				Description: "Display label shown in Syncthing's UI.",
			},
			"path": schema.StringAttribute{
				Required:    true,
				Description: "Filesystem path inside the Syncthing container/host, e.g. \"/tv\".",
			},
			"type": schema.StringAttribute{
				Required:    true,
				Description: "One of sendreceive, sendonly, receiveonly.",
			},
			"devices": schema.ListAttribute{
				Required:    true,
				ElementType: types.StringType,
				Description: "Device IDs this folder is shared with (besides this instance itself).",
			},
			"fs_watcher_enabled": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
				Description: "Whether Syncthing watches the filesystem for changes instead of relying solely on periodic rescans.",
			},
			"rescan_interval_s": schema.Int64Attribute{
				Optional:    true,
				Computed:    true,
				Default:     int64default.StaticInt64(3600),
				Description: "Periodic full rescan interval, in seconds.",
			},
			"ignore_delete": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
				Description: "When true, deletions on other devices are not propagated to this instance's copy of the folder - the local file is kept instead of being removed. Meaningful on receiveonly/sendreceive folders; has no effect on a sendonly folder since it never receives changes.",
			},
			"ignore_permissions": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
				Description: "When true, Syncthing neither syncs nor enforces permission bits - received files are created per the local umask instead of reproducing the source's modes. Load-bearing on receiveonly folders fed from hosts with restrictive umasks (the 2026-08-23 incident: seedbox-sourced 640 files were unreadable by the uid-568 arrs until this was enabled).",
			},
		},
	}
}

func (r *FolderResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *FolderResource) modelToFolder(ctx context.Context, m folderResourceModel) (*folder, error) {
	var deviceIDs []string
	if err := m.Devices.ElementsAs(ctx, &deviceIDs, false); err != nil {
		return nil, fmt.Errorf("reading devices list: %v", err)
	}
	devices := make([]folderDevice, len(deviceIDs))
	for i, id := range deviceIDs {
		devices[i] = folderDevice{DeviceID: id}
	}
	return &folder{
		ID:               m.ID.ValueString(),
		Label:            m.Label.ValueString(),
		Path:             m.Path.ValueString(),
		Type:             m.Type.ValueString(),
		Devices:          devices,
		FSWatcherEnabled: m.FSWatcherEnabled.ValueBool(),
		RescanIntervalS:  m.RescanIntervalS.ValueInt64(),
		IgnoreDelete:     m.IgnoreDelete.ValueBool(),
		IgnorePerms:      m.IgnorePermissions.ValueBool(),
	}, nil
}

func (r *FolderResource) folderToModel(ctx context.Context, f *folder) (folderResourceModel, error) {
	deviceIDs := make([]string, len(f.Devices))
	for i, d := range f.Devices {
		deviceIDs[i] = d.DeviceID
	}
	devicesList, diags := types.ListValueFrom(ctx, types.StringType, deviceIDs)
	if diags.HasError() {
		return folderResourceModel{}, fmt.Errorf("converting devices list: %v", diags)
	}
	return folderResourceModel{
		ID:                types.StringValue(f.ID),
		Label:             types.StringValue(f.Label),
		Path:              types.StringValue(f.Path),
		Type:              types.StringValue(f.Type),
		Devices:           devicesList,
		FSWatcherEnabled:  types.BoolValue(f.FSWatcherEnabled),
		RescanIntervalS:   types.Int64Value(f.RescanIntervalS),
		IgnoreDelete:      types.BoolValue(f.IgnoreDelete),
		IgnorePermissions: types.BoolValue(f.IgnorePerms),
	}, nil
}

func (r *FolderResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan folderResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	f, err := r.modelToFolder(ctx, plan)
	if err != nil {
		resp.Diagnostics.AddError("Error building folder", err.Error())
		return
	}
	if err := r.client.createFolder(f); err != nil {
		resp.Diagnostics.AddError("Error creating folder", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *FolderResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state folderResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	f, err := r.client.getFolder(state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error reading folder", err.Error())
		return
	}
	if f.ID == "" {
		resp.State.RemoveResource(ctx)
		return
	}

	model, err := r.folderToModel(ctx, f)
	if err != nil {
		resp.Diagnostics.AddError("Error decoding folder", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, model)...)
}

func (r *FolderResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan folderResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	f, err := r.modelToFolder(ctx, plan)
	if err != nil {
		resp.Diagnostics.AddError("Error building folder", err.Error())
		return
	}
	if err := r.client.updateFolder(f); err != nil {
		resp.Diagnostics.AddError("Error updating folder", err.Error())
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *FolderResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state folderResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := r.client.deleteFolder(state.ID.ValueString()); err != nil {
		resp.Diagnostics.AddError("Error deleting folder", err.Error())
		return
	}
}

func (r *FolderResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
