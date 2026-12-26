---
page_title: "hostup_ssh_key Resource"
description: "Manage an OpenSSH public key in the account inventory."
---

# hostup_ssh_key

```terraform
variable "public_key_file" {
  type = string
}

resource "hostup_ssh_key" "deploy" {
  name       = "deploy"
  public_key = trimspace(file(var.public_key_file))
}
```

Supply a `name` and one OpenSSH `public_key` line from a public .pub file. The resource exposes `id` and the API's optional `fingerprint`. Renaming updates the label. Changing the public key replaces the inventory entry.

Deleting a saved key leaves it installed on any servers that already use it. Manage [VPS login access](https://hostup.se/en/support/ssh-keys/) separately.

## Import

Set `SSH_KEY_ID` to the saved key's `ssh_` identifier and run the following.

```sh
terraform import hostup_ssh_key.deploy "$SSH_KEY_ID"
```
