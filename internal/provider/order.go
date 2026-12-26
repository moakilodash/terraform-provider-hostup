package provider

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/action"
	"github.com/hashicorp/terraform-plugin-framework/action/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// A fixed-price order creates an invoice. Payment and service termination stay in HostUp.
type orderAction struct{ c *client }
type orderConfig struct {
	Host     types.String  `tfsdk:"hostname"`
	Plan     types.String  `tfsdk:"plan_slug"`
	OS       types.String  `tfsdk:"os"`
	Key      types.String  `tfsdk:"ssh_key_id"`
	Currency types.String  `tfsdk:"currency"`
	Total    types.Float64 `tfsdk:"approved_total"`
	Attempt  types.String  `tfsdk:"attempt_key"`
}

func (*orderAction) Metadata(_ context.Context, q action.MetadataRequest, r *action.MetadataResponse) {
	r.TypeName = q.ProviderTypeName + "_order_vps"
}

func (a *orderAction) Configure(_ context.Context, q action.ConfigureRequest, r *action.ConfigureResponse) {
	if q.ProviderData == nil {
		return
	}
	var ok bool
	a.c, ok = q.ProviderData.(*client)
	if !ok {
		r.Diagnostics.AddError("Unexpected client type", "Check the installed provider version.")
	}
}

func (*orderAction) Schema(_ context.Context, _ action.SchemaRequest, r *action.SchemaResponse) {
	r.Schema = schema.Schema{Description: "Submit one monthly VPS order for manual invoice payment.", Attributes: map[string]schema.Attribute{
		"hostname":       schema.StringAttribute{Required: true},
		"plan_slug":      schema.StringAttribute{Required: true},
		"os":             schema.StringAttribute{Required: true},
		"ssh_key_id":     schema.StringAttribute{Required: true},
		"currency":       schema.StringAttribute{Required: true},
		"approved_total": schema.Float64Attribute{Required: true},
		"attempt_key":    schema.StringAttribute{Required: true, Description: "A new UUIDv7 per order, reused on retry for up to 45 minutes."},
	}}
}

func (a *orderAction) Invoke(ctx context.Context, q action.InvokeRequest, r *action.InvokeResponse) {
	var cfg orderConfig
	r.Diagnostics.Append(q.Config.Get(ctx, &cfg)...)
	if r.Diagnostics.HasError() {
		return
	}
	id, err := a.c.order(ctx, cfg, time.Now())
	if err != nil {
		r.Diagnostics.AddError("Check HostUp orders before retrying", err.Error())
		return
	}
	r.SendProgress(action.InvokeProgressEvent{Message: "Order " + id + " submitted. Review the invoice in HostUp before payment."})
}

var (
	uuid7    = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$")
	hostname = regexp.MustCompile("^[a-zA-Z0-9]([a-zA-Z0-9-]*[a-zA-Z0-9])?$")
	orderID  = regexp.MustCompile("^ord_[A-Za-z0-9]+$")
)

func validateIntent(name, attempt string, now time.Time) error {
	if !uuid7.MatchString(attempt) {
		return errors.New("use a lowercase UUIDv7 as the attempt key")
	}
	millis, _ := strconv.ParseInt(strings.ReplaceAll(attempt[:13], "-", ""), 16, 64)
	age := now.Sub(time.UnixMilli(millis))
	if age < 0 || age > 45*time.Minute {
		return errors.New("attempt key outside the 45 minute retry window")
	}
	if len(name) > 63 || len(name) < 3 {
		return errors.New("hostname must be 3 to 63 characters")
	}
	for _, label := range strings.Split(name, ".") {
		if !hostname.MatchString(label) {
			return errors.New("invalid hostname label")
		}
	}
	return nil
}

func (c *client) order(ctx context.Context, cfg orderConfig, now time.Time) (string, error) {
	name, attempt := cfg.Host.ValueString(), cfg.Attempt.ValueString()
	if err := validateIntent(name, attempt, now); err != nil {
		return "", err
	}
	total, currency := cfg.Total.ValueFloat64(), cfg.Currency.ValueString()
	if total <= 0 || len(currency) != 3 || cfg.Plan.ValueString() == "" || cfg.OS.ValueString() == "" {
		return "", errors.New("set the plan, OS, positive approved total and three-letter currency")
	}
	var servers struct{ Data []struct{ ID string } }
	if err := c.call(ctx, "GET", "vps?name="+url.QueryEscape(name), nil, &servers); err != nil {
		return "", err
	}
	if servers.Data == nil || len(servers.Data) != 0 {
		return "", errors.New("could not confirm a free VPS name")
	}
	key, err := c.key(ctx, cfg.Key.ValueString())
	if err != nil {
		return "", err
	}
	if !validKey(strings.TrimSpace(key.PublicKey)) {
		return "", errors.New("invalid saved public key")
	}
	item := map[string]any{
		"type": "vps", "billingCycle": "monthly", "productSlug": cfg.Plan.ValueString(),
		"os": cfg.OS.ValueString(), "customHostname": name,
		"configurableOptions": map[string][]string{"sshKeyIds": {key.ID}},
	}
	payload := map[string]any{"items": []any{item}}
	var bill struct {
		CurrencyCode string
		Total        float64
		Items        []struct {
			ProductSlug, BillingCycle, Type string
			Quantity                        int
			SetupAmount                     float64
		}
	}
	if err := c.call(ctx, "POST", "orders/preview", payload, &bill); err != nil {
		return "", err
	}
	if len(bill.Items) != 1 {
		return "", errors.New("expected exactly one item in preview")
	}
	line := bill.Items[0]
	if line.Type != "vps" || line.Quantity != 1 || line.ProductSlug != cfg.Plan.ValueString() || line.BillingCycle != "monthly" || line.SetupAmount != 0 {
		return "", errors.New("unexpected order terms or setup charge")
	}
	if bill.Total != total || bill.CurrencyCode != currency {
		return "", fmt.Errorf("preview was %s %g. No order placed", bill.CurrencyCode, bill.Total)
	}
	payload["attemptKey"] = attempt
	var response struct {
		ID      string
		Invoice *struct {
			Amount       float64
			CurrencyCode string
		}
	}
	if err := c.call(ctx, "POST", "orders", payload, &response); err != nil {
		return "", err
	}
	if !orderID.MatchString(response.ID) || response.Invoice == nil || response.Invoice.Amount != total || response.Invoice.CurrencyCode != currency {
		return "", errors.New("order sent, but invoice is missing or differs from preview. Inspect the dashboard")
	}
	return response.ID, nil
}
