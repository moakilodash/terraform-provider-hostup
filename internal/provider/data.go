package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type sizes struct {
	CPU     int64 `json:"cpuCores"`
	Memory  int64 `json:"memoryGb"`
	Storage int64 `json:"storageGb"`
}
type dataClient struct{ c *client }

func (d *dataClient) Configure(_ context.Context, q datasource.ConfigureRequest, r *datasource.ConfigureResponse) {
	if q.ProviderData == nil {
		return
	}
	var ok bool
	d.c, ok = q.ProviderData.(*client)
	if !ok {
		r.Diagnostics.AddError("Unexpected client type", "Check the installed provider version.")
	}
}

type vpsData struct{ dataClient }
type vmModel struct {
	ID      types.String `tfsdk:"id"`
	Name    types.String `tfsdk:"name"`
	IP      types.String `tfsdk:"primary_ip"`
	Status  types.String `tfsdk:"status"`
	OS      types.String `tfsdk:"operating_system"`
	CPU     types.Int64  `tfsdk:"cpu_cores"`
	Memory  types.Int64  `tfsdk:"memory_gb"`
	Storage types.Int64  `tfsdk:"storage_gb"`
}

func (*vpsData) Metadata(_ context.Context, q datasource.MetadataRequest, r *datasource.MetadataResponse) {
	r.TypeName = q.ProviderTypeName + "_vps"
}

func (*vpsData) Schema(_ context.Context, _ datasource.SchemaRequest, r *datasource.SchemaResponse) {
	r.Schema = schema.Schema{Description: "Read one existing VPS by its stable HostUp service ID.", Attributes: map[string]schema.Attribute{
		"id":               schema.StringAttribute{Required: true},
		"name":             schema.StringAttribute{Computed: true},
		"primary_ip":       schema.StringAttribute{Computed: true},
		"status":           schema.StringAttribute{Computed: true},
		"operating_system": schema.StringAttribute{Computed: true},
		"cpu_cores":        schema.Int64Attribute{Computed: true},
		"memory_gb":        schema.Int64Attribute{Computed: true},
		"storage_gb":       schema.Int64Attribute{Computed: true},
	}}
}

func (d *vpsData) Read(ctx context.Context, q datasource.ReadRequest, r *datasource.ReadResponse) {
	var m vmModel
	r.Diagnostics.Append(q.Config.Get(ctx, &m)...)
	if r.Diagnostics.HasError() {
		return
	}
	id := m.ID.ValueString()
	if !vpsID.MatchString(id) {
		r.Diagnostics.AddError("Invalid service ID", "Provide a vps_ identifier.")
		return
	}
	var v struct {
		ID, Name, ServiceStatus string
		PrimaryIP               *string
		OperatingSystem         struct{ DisplayName *string }
		Resources               sizes
	}
	if err := d.c.call(ctx, "GET", "vps/"+id, nil, &v); err != nil {
		r.Diagnostics.AddError("Cannot read VPS", err.Error())
		return
	}
	if v.ID != id || v.ServiceStatus == "" {
		r.Diagnostics.AddError("Unexpected VPS response", "Service ID or status did not match.")
		return
	}
	m.Name = types.StringValue(v.Name)
	m.Status = types.StringValue(v.ServiceStatus)
	m.IP = types.StringPointerValue(v.PrimaryIP)
	m.OS = types.StringPointerValue(v.OperatingSystem.DisplayName)
	m.CPU = types.Int64Value(v.Resources.CPU)
	m.Memory = types.Int64Value(v.Resources.Memory)
	m.Storage = types.Int64Value(v.Resources.Storage)
	r.Diagnostics.Append(r.State.Set(ctx, &m)...)
}

type planData struct{ dataClient }
type planModel struct {
	Slug      types.String  `tfsdk:"slug"`
	Available types.Bool    `tfsdk:"available"`
	CPU       types.Int64   `tfsdk:"cpu_cores"`
	Memory    types.Int64   `tfsdk:"memory_gb"`
	Storage   types.Int64   `tfsdk:"storage_gb"`
	Price     types.Float64 `tfsdk:"monthly_amount"`
	Currency  types.String  `tfsdk:"currency"`
}

func (*planData) Metadata(_ context.Context, q datasource.MetadataRequest, r *datasource.MetadataResponse) {
	r.TypeName = q.ProviderTypeName + "_vps_plan"
}

func (*planData) Schema(_ context.Context, _ datasource.SchemaRequest, r *datasource.SchemaResponse) {
	r.Schema = schema.Schema{Description: "Read one fixed-price monthly VPS catalog entry. Amounts exclude tax and options.", Attributes: map[string]schema.Attribute{
		"slug":           schema.StringAttribute{Required: true},
		"available":      schema.BoolAttribute{Computed: true},
		"cpu_cores":      schema.Int64Attribute{Computed: true},
		"memory_gb":      schema.Int64Attribute{Computed: true},
		"storage_gb":     schema.Int64Attribute{Computed: true},
		"monthly_amount": schema.Float64Attribute{Computed: true},
		"currency":       schema.StringAttribute{Computed: true},
	}}
}

func (d *planData) Read(ctx context.Context, q datasource.ReadRequest, r *datasource.ReadResponse) {
	var m planModel
	r.Diagnostics.Append(q.Config.Get(ctx, &m)...)
	if r.Diagnostics.HasError() {
		return
	}
	var page struct {
		Data []struct {
			Slug          string
			Available     bool
			Resources     sizes
			BillingCycles []struct {
				BillingCycle, CurrencyCode string
				Amount                     float64
			}
		}
	}
	if err := d.c.call(ctx, "GET", "products/vps", nil, &page); err != nil {
		r.Diagnostics.AddError("Cannot read catalog", err.Error())
		return
	}
	for _, p := range page.Data {
		if p.Slug != m.Slug.ValueString() {
			continue
		}
		for _, price := range p.BillingCycles {
			if price.BillingCycle != "monthly" {
				continue
			}
			m.Available = types.BoolValue(p.Available)
			m.CPU = types.Int64Value(p.Resources.CPU)
			m.Storage = types.Int64Value(p.Resources.Storage)
			m.Memory = types.Int64Value(p.Resources.Memory)
			m.Price = types.Float64Value(price.Amount)
			m.Currency = types.StringValue(price.CurrencyCode)
			r.Diagnostics.Append(r.State.Set(ctx, &m)...)
			return
		}
	}
	r.Diagnostics.AddError("Monthly plan not found", fmt.Sprintf("Check the plan slug %q.", m.Slug.ValueString()))
}
