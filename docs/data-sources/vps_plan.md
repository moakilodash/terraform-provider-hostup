---
page_title: "hostup_vps_plan Data Source"
description: "Look up a monthly VPS plan."
---

# hostup_vps_plan

```terraform
data "hostup_vps_plan" "small" {
  slug = "vps-xs"
}
```

Set `slug` to a plan identifier from the [catalog](https://cloud.hostup.se/api/v2/products/vps). The result includes `available`, `cpu_cores`, `memory_gb`, `storage_gb`, `monthly_amount` and `currency`. Prices exclude tax and add-ons. The public catalog may use a different currency from your account.
