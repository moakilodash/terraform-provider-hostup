terraform {
  required_version = ">= 1.14"
  required_providers {
    hostup = {
      source = "moakilodash/hostup"
    }
  }
}

data "hostup_vps_plan" "small" {
  slug = "vps-xs"
}

output "monthly_price_before_tax" {
  value = {
    currency = data.hostup_vps_plan.small.currency
    amount   = data.hostup_vps_plan.small.monthly_amount
  }
}
