---
page_title: "hostup_order_vps Action"
description: "Submit a fixed monthly VPS order and review the invoice manually."
---

# hostup_order_vps

Invoking this action places a real [HostUp order](https://developer.hostup.se/guides/order-a-vps/). It requests one monthly VPS with a saved SSH key. It never pays the invoice. Terraform does not track the resulting subscription as a managed resource.

```terraform
variable "order" {
  type = object({
    hostname       = string
    plan_slug      = string
    os             = string
    ssh_key_id     = string
    currency       = string
    approved_total = number
    attempt_key    = string
  })
}

action "hostup_order_vps" "app" {
  config {
    hostname       = var.order.hostname
    plan_slug      = var.order.plan_slug
    os             = var.order.os
    ssh_key_id     = var.order.ssh_key_id
    currency       = var.order.currency
    approved_total = var.order.approved_total
    attempt_key    = var.order.attempt_key
  }
}
```

Choose an unused hostname, a plan slug and an OS value from the catalog. Supply an existing `ssh_` ID. Review the tax-inclusive price in HostUp and enter its exact amount and currency. The action checks the preview at invocation and stops on a setup fee or a price mismatch. HostUp prices the order again on submission, so check the invoice before payment.

Generate one UUIDv7 for `attempt_key` with a tool such as `uuidgen -7` and save it outside version control. The provider accepts it for 45 minutes. Keep the same value for retries of that order. Never generate a fresh value automatically during a run. Check the dashboard after any timeout, missing invoice or error. If the attempt has expired, reconcile the order before creating another.

Review the plan before invoking the action explicitly.

```sh
terraform plan -invoke=action.hostup_order_vps.app
terraform apply -invoke=action.hostup_order_vps.app
```

After payment, use the service ID with the `hostup_vps` data source. Use HostUp to cancel a subscription.
