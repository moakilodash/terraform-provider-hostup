package provider

import (
	"context"
	"errors"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"golang.org/x/crypto/ssh"
)

type sshKeyResource struct{ c *client }
type keyModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	PublicKey   types.String `tfsdk:"public_key"`
	Fingerprint types.String `tfsdk:"fingerprint"`
}

func (*sshKeyResource) Metadata(_ context.Context, q resource.MetadataRequest, r *resource.MetadataResponse) {
	r.TypeName = q.ProviderTypeName + "_ssh_key"
}

func (*sshKeyResource) Schema(_ context.Context, _ resource.SchemaRequest, r *resource.SchemaResponse) {
	r.Schema = schema.Schema{Description: "An OpenSSH public key saved in the HostUp account inventory. This does not change access to deployed servers.", Attributes: map[string]schema.Attribute{
		"id":          schema.StringAttribute{Computed: true, PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}},
		"name":        schema.StringAttribute{Required: true},
		"public_key":  schema.StringAttribute{Required: true, Description: "One OpenSSH public key line. Changing key material replaces this entry.", PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()}},
		"fingerprint": schema.StringAttribute{Computed: true},
	}}
}

func (k *sshKeyResource) Configure(_ context.Context, q resource.ConfigureRequest, r *resource.ConfigureResponse) {
	if q.ProviderData == nil {
		return
	}
	var ok bool
	k.c, ok = q.ProviderData.(*client)
	if !ok {
		r.Diagnostics.AddError("Unexpected client type", "Check the installed provider version.")
	}
}

func (*sshKeyResource) ValidateConfig(ctx context.Context, q resource.ValidateConfigRequest, r *resource.ValidateConfigResponse) {
	var m keyModel
	r.Diagnostics.Append(q.Config.Get(ctx, &m)...)
	if r.Diagnostics.HasError() {
		return
	}
	if !m.Name.IsUnknown() && strings.TrimSpace(m.Name.ValueString()) == "" {
		r.Diagnostics.AddAttributeError(path.Root("name"), "Empty name", "Enter a label for this public key.")
	}
	if !m.PublicKey.IsUnknown() {
		s := m.PublicKey.ValueString()
		if !validKey(s) {
			r.Diagnostics.AddAttributeError(path.Root("public_key"), "Expected one OpenSSH public key", "Use trimspace(file(...)) on the public .pub file. Never supply a private key.")
		}
	}
}

func (k *sshKeyResource) Create(ctx context.Context, q resource.CreateRequest, r *resource.CreateResponse) {
	var m keyModel
	r.Diagnostics.Append(q.Plan.Get(ctx, &m)...)
	if r.Diagnostics.HasError() {
		return
	}
	var v publicKey
	if err := k.c.call(ctx, "POST", "ssh-keys", map[string]string{"name": m.Name.ValueString(), "publicKey": m.PublicKey.ValueString()}, &v); err != nil {
		r.Diagnostics.AddError("Cannot create public key", err.Error())
		return
	}
	if !sshID.MatchString(v.ID) {
		r.Diagnostics.AddError("Missing key ID", "Check the HostUp account before retrying.")
		return
	}
	m.ID = types.StringValue(v.ID)
	m.Fingerprint = types.StringPointerValue(v.Fingerprint)
	r.Diagnostics.Append(r.State.Set(ctx, &m)...)
}

func (k *sshKeyResource) Read(ctx context.Context, q resource.ReadRequest, r *resource.ReadResponse) {
	var m keyModel
	r.Diagnostics.Append(q.State.Get(ctx, &m)...)
	if r.Diagnostics.HasError() {
		return
	}
	v, err := k.c.key(ctx, m.ID.ValueString())
	if errors.Is(err, errMissing) {
		r.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		r.Diagnostics.AddError("Cannot read public key", err.Error())
		return
	}
	if v.PublicKey == "" || v.Name == "" {
		r.Diagnostics.AddError("Incomplete key response", "Expected a public key and label from the account inventory.")
		return
	}
	m.Name = types.StringValue(v.Name)
	m.PublicKey = types.StringValue(v.PublicKey)
	m.Fingerprint = types.StringPointerValue(v.Fingerprint)
	r.Diagnostics.Append(r.State.Set(ctx, &m)...)
}

func (k *sshKeyResource) Update(ctx context.Context, q resource.UpdateRequest, r *resource.UpdateResponse) {
	var old, m keyModel
	r.Diagnostics.Append(q.State.Get(ctx, &old)...)
	r.Diagnostics.Append(q.Plan.Get(ctx, &m)...)
	if r.Diagnostics.HasError() {
		return
	}
	id := old.ID.ValueString()
	if !sshID.MatchString(id) {
		r.Diagnostics.AddError("Invalid key ID", "Check state before updating.")
		return
	}
	var v publicKey
	if err := k.c.call(ctx, "PATCH", "ssh-keys/"+id, map[string]string{"name": m.Name.ValueString()}, &v); err != nil {
		r.Diagnostics.AddError("Cannot rename public key", err.Error())
		return
	}
	if v.ID != id || v.Name != m.Name.ValueString() {
		r.Diagnostics.AddError("Unexpected rename response", "Verify the public key in HostUp.")
		return
	}
	m.ID = old.ID
	m.Fingerprint = old.Fingerprint
	r.Diagnostics.Append(r.State.Set(ctx, &m)...)
}

func (k *sshKeyResource) Delete(ctx context.Context, q resource.DeleteRequest, r *resource.DeleteResponse) {
	var m keyModel
	r.Diagnostics.Append(q.State.Get(ctx, &m)...)
	if r.Diagnostics.HasError() {
		return
	}
	id := m.ID.ValueString()
	if !sshID.MatchString(id) {
		r.Diagnostics.AddError("Invalid key ID", "Check state before deleting.")
		return
	}
	err := k.c.call(ctx, "DELETE", "ssh-keys/"+id, nil, nil)
	if err != nil && !errors.Is(err, errMissing) {
		r.Diagnostics.AddError("Cannot delete public key", err.Error())
	}
}

func (*sshKeyResource) ImportState(ctx context.Context, q resource.ImportStateRequest, r *resource.ImportStateResponse) {
	if !sshID.MatchString(q.ID) {
		r.Diagnostics.AddError("Invalid key ID", "Import with the ssh_ identifier from HostUp.")
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("id"), q, r)
}

func validKey(s string) bool {
	if strings.TrimSpace(s) != s || strings.ContainsAny(s, "\r\n") {
		return false
	}
	_, _, opts, rest, err := ssh.ParseAuthorizedKey([]byte(s))
	return err == nil && len(rest) == 0 && len(opts) == 0
}
