package provider

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"golang.org/x/crypto/ssh"
)

type roundTrip func(*http.Request) *http.Response

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r), nil }

func response(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

func sample(t *testing.T) string {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key)))
}

func TestValidation(t *testing.T) {
	good := sample(t)
	if !validKey(good) {
		t.Fatal("valid key rejected")
	}
	for _, bad := range []string{"", good + "\n" + good, "no-pty " + good, "invalid"} {
		if validKey(bad) {
			t.Fatal("invalid key accepted")
		}
	}
}

func TestAuth(t *testing.T) {
	c := newClient("")
	c.http.Transport = roundTrip(func(r *http.Request) *http.Response {
		if r.URL.Path != "/api/v2/products/vps" || r.Header.Get("Authorization") != "" {
			t.Fatal("unexpected unauthenticated request")
		}
		return response(200, "{}")
	})
	if err := c.call(t.Context(), "GET", "products/vps", nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := c.call(t.Context(), "GET", "vps", nil, nil); err == nil {
		t.Fatal("missing token accepted")
	}
	c = newClient("example")
	c.http.Transport = roundTrip(func(r *http.Request) *http.Response {
		if r.Header.Get("Authorization") != "Bearer example" {
			t.Fatal("missing bearer header")
		}
		return response(403, "private server response")
	})
	err := c.call(t.Context(), "GET", "vps", nil, nil)
	if err == nil || strings.Contains(err.Error(), "private") || strings.Contains(err.Error(), "example") {
		t.Fatal("incorrect error handling")
	}
}

func TestPagination(t *testing.T) {
	c := newClient("example")
	c.http.Transport = roundTrip(func(r *http.Request) *http.Response {
		if r.URL.Query().Get("cursor") == "a+b" {
			return response(200, `{"data":[{"id":"ssh_matching"}],"hasMore":false}`)
		}
		return response(200, `{"data":[],"hasMore":true,"nextCursor":"a+b"}`)
	})
	if _, err := c.key(t.Context(), "ssh_matching"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.key(t.Context(), "ssh_absent"); !errors.Is(err, errMissing) {
		t.Fatal("expected missing key")
	}
	c.http.Transport = roundTrip(func(r *http.Request) *http.Response {
		return response(200, `{"data":[],"hasMore":true,"nextCursor":"same"}`)
	})
	if _, err := c.key(t.Context(), "ssh_missing"); err == nil {
		t.Fatal("looping cursor")
	}
}

func check(t *testing.T, diags diag.Diagnostics) {
	t.Helper()
	if diags.HasError() {
		t.Fatal(diags)
	}
}

func TestKeyLifecycle(t *testing.T) {
	ctx := context.Background()
	c := newClient("example")
	k := &sshKeyResource{c: c}
	pub := sample(t)
	saved := publicKey{ID: "ssh_sample", Name: "first", PublicKey: pub}
	var calls []string
	c.http.Transport = roundTrip(func(r *http.Request) *http.Response {
		call := r.Method + " " + r.URL.Path
		calls = append(calls, call)
		switch call {
		case "POST /api/v2/ssh-keys", "PATCH /api/v2/ssh-keys/ssh_sample":
			var attrs map[string]string
			if err := json.NewDecoder(r.Body).Decode(&attrs); err != nil {
				t.Fatal(err)
			}
			if r.Method == "POST" && attrs["publicKey"] != pub {
				t.Fatal("wrong public key")
			}
			if r.Method == "PATCH" && (len(attrs) != 1 || attrs["name"] != "second") {
				t.Fatal("rename must only patch name")
			}
			saved.Name = attrs["name"]
			b, _ := json.Marshal(saved)
			return response(200, string(b))
		case "GET /api/v2/ssh-keys":
			b, _ := json.Marshal([]publicKey{saved})
			return response(200, `{"data":`+string(b)+"}")
		case "DELETE /api/v2/ssh-keys/ssh_sample":
			return response(204, "")
		default:
			t.Fatalf("unexpected request %s", call)
			return nil
		}
	})
	var s resource.SchemaResponse
	k.Schema(ctx, resource.SchemaRequest{}, &s)
	plan := tfsdk.Plan{Schema: s.Schema}
	m := keyModel{Name: types.StringValue("first"), PublicKey: types.StringValue(pub)}
	check(t, plan.Set(ctx, &m))
	created := resource.CreateResponse{State: tfsdk.State{Schema: s.Schema}}
	k.Create(ctx, resource.CreateRequest{Plan: plan}, &created)
	check(t, created.Diagnostics)
	check(t, created.State.Get(ctx, &m))
	if m.ID.ValueString() != saved.ID {
		t.Fatal("missing ID")
	}
	m.Name = types.StringValue("second")
	check(t, plan.Set(ctx, &m))
	updated := resource.UpdateResponse{State: created.State}
	k.Update(ctx, resource.UpdateRequest{State: created.State, Plan: plan}, &updated)
	check(t, updated.Diagnostics)
	read := resource.ReadResponse{State: updated.State}
	k.Read(ctx, resource.ReadRequest{State: updated.State}, &read)
	check(t, read.Diagnostics)
	check(t, read.State.Get(ctx, &m))
	if m.Name.ValueString() != "second" {
		t.Fatal("unexpected remote name")
	}
	var deleted resource.DeleteResponse
	k.Delete(ctx, resource.DeleteRequest{State: read.State}, &deleted)
	check(t, deleted.Diagnostics)
	if len(calls) != 4 {
		t.Fatal(calls)
	}
}

func TestOrder(t *testing.T) {
	now := time.Now()
	timestamp := fmt.Sprintf("%012x", now.UnixMilli())
	attempt := timestamp[:8] + "-" + timestamp[8:] + "-7000-8000-000000000000"
	value := types.StringValue
	cfg := orderConfig{Host: value("app.example.org"), Plan: value("vps-demo"), OS: value("demo"),
		Key: value("ssh_example"), Currency: value("EUR"), Total: types.Float64Value(10), Attempt: value(attempt)}
	pub := sample(t)
	for _, tc := range []string{"existing", "expensive", "expired", "success", "changed invoice"} {
		t.Run(tc, func(t *testing.T) {
			c := newClient("example")
			writes := 0
			c.http.Transport = roundTrip(func(r *http.Request) *http.Response {
				switch r.URL.Path {
				case "/api/v2/vps":
					if tc == "existing" {
						return response(200, `{"data":[{"id":"vps_demo"}]}`)
					}
					return response(200, `{"data":[]}`)
				case "/api/v2/ssh-keys":
					return response(200, fmt.Sprintf(`{"data":[{"id":"ssh_example","publicKey":%q}]}`, pub))
				case "/api/v2/orders/preview":
					total := 10
					if tc == "expensive" {
						total = 11
					}
					return response(200, fmt.Sprintf(`{"currencyCode":"EUR","total":%d,"items":[{"quantity":1,"type":"vps","productSlug":"vps-demo","billingCycle":"monthly","setupAmount":0}]}`, total))
				case "/api/v2/orders":
					writes++
					var params struct {
						AttemptKey string
						Items      []struct {
							BillingCycle        string
							ConfigurableOptions struct{ SSHKeyIDs []string }
						}
					}
					if err := json.NewDecoder(r.Body).Decode(&params); err != nil {
						t.Fatal(err)
					}
					if params.AttemptKey != attempt || len(params.Items) != 1 || params.Items[0].BillingCycle != "monthly" || params.Items[0].ConfigurableOptions.SSHKeyIDs[0] != "ssh_example" {
						t.Fatal("wrong order")
					}
					if tc == "changed invoice" {
						return response(201, `{"id":"ord_example","invoice":{"amount":12,"currencyCode":"EUR"}}`)
					}
					return response(201, `{"id":"ord_example","invoice":{"amount":10,"currencyCode":"EUR"}}`)
				default:
					t.Fatal("unexpected API request")
					return nil
				}
			})
			at := now
			if tc == "expired" {
				at = now.Add(time.Hour)
			}
			_, err := c.order(t.Context(), cfg, at)
			if (err == nil) != (tc == "success") {
				t.Fatalf("unexpected outcome %v", err)
			}
			want := 0
			if tc == "success" || tc == "changed invoice" {
				want = 1
			}
			if writes != want {
				t.Fatalf("got %d writes, expected %d", writes, want)
			}
		})
	}
}
