---
page_title: "hostup_vps Data Source"
description: "Look up an existing HostUp VPS by service ID."
---

# hostup_vps

```terraform
variable "vps_id" {
  type = string
}

data "hostup_vps" "app" {
  id = var.vps_id
}
```

Use the `vps_` service ID from [List VPS instances](https://developer.hostup.se/endpoints/vps-services/get-v2-vps/). Returned fields are `name`, `status`, `primary_ip`, `operating_system`, `cpu_cores`, `memory_gb` and `storage_gb`. Pending services may lack a primary address. Size fields reflect the service API response.
