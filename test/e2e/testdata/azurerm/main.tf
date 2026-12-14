terraform {
  required_providers {
    azurerm = {
      source  = "hashicorp/azurerm"
      version = "~> 4.0"
    }
    random = {
      source  = "hashicorp/random"
      version = "~> 3.6"
    }
  }
}

# Credentials come from the environment (ARM_* via ESC team-ce/azure/team-ce).
provider "azurerm" {
  features {}
  use_oidc = true
}

# Globally unique names (web app, storage account) carry the run ID so concurrent
# runs and orphans from failed teardowns don't collide.
variable "run_id" {
  type    = string
  default = "manual"
}

variable "location" {
  type    = string
  default = "eastus"
}

locals {
  # Storage account names: 3-24 lowercase letters and digits.
  storage_name = substr("ptie2e${replace(lower(var.run_id), "/[^a-z0-9]/", "")}", 0, 24)
  tags = {
    purpose = "pulumi-tool-import-e2e"
    run_id  = var.run_id
  }
}

resource "azurerm_resource_group" "main" {
  name     = "pti-e2e-${var.run_id}"
  location = var.location
  tags     = local.tags
}

module "network" {
  source              = "./modules/network"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  tags                = local.tags
}

# App Service: plan + Linux web app. In azure-native these are AppServicePlan
# and WebApp; in azurerm the web app is split by OS.
resource "azurerm_service_plan" "app" {
  name                = "pti-e2e-plan"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  os_type             = "Linux"
  sku_name            = "B1"
  tags                = local.tags
}

resource "azurerm_linux_web_app" "app" {
  name                = "pti-e2e-app-${var.run_id}"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  service_plan_id     = azurerm_service_plan.app.id
  https_only          = true

  site_config {
    always_on = false
    application_stack {
      node_version = "20-lts"
    }
  }

  app_settings = {
    EXAMPLE_SETTING = "value"
  }

  tags = local.tags
}

# A secret Azure never returns: container group secure environment variables
# are write-only, so patch-state must take the value from TF state (the same
# case as a SQL admin password, without SQL's provisioning time).
resource "random_password" "app" {
  length  = 24
  special = true
}

resource "azurerm_container_group" "worker" {
  name                = "pti-e2e-worker"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  os_type             = "Linux"
  ip_address_type     = "None"
  restart_policy      = "Never"

  container {
    name   = "worker"
    image  = "mcr.microsoft.com/azuredocs/aci-helloworld:latest"
    cpu    = "0.5"
    memory = "0.5"

    environment_variables = {
      MODE = "e2e"
    }
    secure_environment_variables = {
      API_KEY = random_password.app.result
    }
  }

  tags = local.tags
}

# Storage account: the private endpoint target.
resource "azurerm_storage_account" "data" {
  name                          = local.storage_name
  resource_group_name           = azurerm_resource_group.main.name
  location                      = azurerm_resource_group.main.location
  account_tier                  = "Standard"
  account_replication_type      = "LRS"
  min_tls_version               = "TLS1_2"
  public_network_access_enabled = false
  tags                          = local.tags
}

# Private endpoint with an inline DNS zone group (a separate
# PrivateDnsZoneGroup resource in azure-native).
resource "azurerm_private_endpoint" "data" {
  name                = "pti-e2e-blob-pe"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  subnet_id           = module.network.endpoints_subnet_id

  private_service_connection {
    name                           = "blob"
    private_connection_resource_id = azurerm_storage_account.data.id
    subresource_names              = ["blob"]
    is_manual_connection           = false
  }

  private_dns_zone_group {
    name                 = "default"
    private_dns_zone_ids = [module.network.blob_dns_zone_id]
  }

  tags = local.tags
}
