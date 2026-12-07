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

# Globally unique names (web app, SQL server) carry the run ID so concurrent
# runs and orphans from failed teardowns don't collide.
variable "run_id" {
  type    = string
  default = "manual"
}

variable "location" {
  type    = string
  default = "eastus"
}

# SQL provisioning is restricted in eastus on the team-ce subscription.
variable "sql_location" {
  type    = string
  default = "westus2"
}

locals {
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

# SQL: the admin password can't be read back from Azure, so patch-state must
# take it from TF state. TDE and short-term retention are inline here but
# separate resources in azure-native.
resource "random_password" "sql" {
  length  = 24
  special = true
}

resource "azurerm_mssql_server" "sql" {
  name                          = "pti-e2e-sql-${var.run_id}-${var.sql_location}"
  resource_group_name           = azurerm_resource_group.main.name
  location                      = var.sql_location
  version                       = "12.0"
  administrator_login           = "ptiadmin"
  administrator_login_password  = random_password.sql.result
  minimum_tls_version           = "1.2"
  public_network_access_enabled = false
  tags                          = local.tags
}

resource "azurerm_mssql_database" "db" {
  name                                = "pti-e2e-db"
  server_id                           = azurerm_mssql_server.sql.id
  sku_name                            = "Basic"
  max_size_gb                         = 2
  storage_account_type                = "Local"
  transparent_data_encryption_enabled = true

  short_term_retention_policy {
    retention_days = 7
  }

  tags = local.tags
}

# Private endpoint with an inline DNS zone group (a separate
# PrivateDnsZoneGroup resource in azure-native).
resource "azurerm_private_endpoint" "sql" {
  name                = "pti-e2e-sql-pe"
  resource_group_name = azurerm_resource_group.main.name
  location            = azurerm_resource_group.main.location
  subnet_id           = module.network.endpoints_subnet_id

  private_service_connection {
    name                           = "sql"
    private_connection_resource_id = azurerm_mssql_server.sql.id
    subresource_names              = ["sqlServer"]
    is_manual_connection           = false
  }

  private_dns_zone_group {
    name                 = "default"
    private_dns_zone_ids = [module.network.sql_dns_zone_id]
  }

  tags = local.tags
}
