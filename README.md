# Terraform provider for HostUp

An independent community provider for [HostUp API v2](https://developer.hostup.se/). Licensed under [MPL-2.0](LICENSE).

| Interface | Purpose |
| --- | --- |
| [hostup_vps_plan](docs/data-sources/vps_plan.md) | Read monthly catalog pricing, availability and machine size |
| [hostup_vps](docs/data-sources/vps.md) | Read an existing VPS by its service ID |
| [hostup_ssh_key](docs/resources/ssh_key.md) | Create, import, rename or delete a saved public key |
| [hostup_order_vps](docs/actions/order_vps.md) | Request one monthly VPS and an invoice through an explicit Terraform action |

The order action creates a real order. Review and pay the invoice in HostUp. Existing VPS subscriptions, renewals and cancellations remain under your control in HostUp. Terraform destroy does not cancel VPS billing.

## Try it locally

Use Go 1.26 or newer and Terraform 1.14 or newer. From a checkout, run the following in a POSIX shell. The CLI override applies only to the example command.

```sh
go test ./...
go build -o bin/terraform-provider-hostup .
cat > bin/dev.tfrc <<CONFIG
provider_installation {
  dev_overrides {
    "moakilodash/hostup" = "$PWD/bin"
  }
  direct {}
}
CONFIG
TF_CLI_CONFIG_FILE="$PWD/bin/dev.tfrc" terraform -chdir=examples/basic plan
```

The example reads the public catalog without credentials. For account operations, supply `HOSTUP_API_KEY` through your environment. Use the narrowest permissions for your task. See the [provider documentation](docs/index.md).

## Testing

The Go tests use a simulated HTTP transport. They exercise SSH key operations, pagination, authentication, price changes and order retries without modifying a HostUp account. The basic example performs a live catalog read. Run `go vet ./...` and `terraform fmt -check -recursive` before contributing.
