---
page_title: "HostUp Provider"
description: "Read VPS information, manage saved SSH keys and submit monthly HostUp orders."
---

# HostUp Provider

This community provider uses the [HostUp API](https://developer.hostup.se/). It has no affiliation with HostUp. Use Terraform 1.14 or later.

```terraform
terraform {
  required_providers {
    hostup = {
      source = "moakilodash/hostup"
    }
  }
}

provider "hostup" {}
```

## Authentication

The public catalog works without a key. For account operations, set the environment variable `HOSTUP_API_KEY` using an [API key](https://developer.hostup.se/quickstart/). Treat every request as a production operation.

| Task | Permissions |
| --- | --- |
| Read an existing VPS | `read:services` |
| List saved SSH keys | `read:vm` |
| Manage saved SSH keys | `read:vm` and `write:account` |
| Order a monthly VPS | `read:services` and `write:orders` |

The provider has no token argument and sends requests only to the HostUp API. Protect state and plans because they can include service IDs, addresses, public keys and order details. The provider has no invoice payment operation.
