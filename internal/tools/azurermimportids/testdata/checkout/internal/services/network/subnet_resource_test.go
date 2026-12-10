package network_test

func TestAccSubnet_basic(t *testing.T) {
	data := acceptance.BuildTestData(t, "azurerm_subnet", "test")
	r := SubnetResource{}

	data.ResourceTest(t, r, []acceptance.TestStep{
		{
			Config: r.basic(data),
		},
		data.ImportStep(),
	})
}

func TestAccSubnet_requiresImport(t *testing.T) {
	data := acceptance.BuildTestData(t, "azurerm_subnet", "test")
	data.ResourceTest(t, r, []acceptance.TestStep{
		data.RequiresImportErrorStep(r.requiresImport),
	})
}

func TestAccSubnetNoImport_basic(t *testing.T) {
	data := acceptance.BuildTestData(t, "azurerm_subnet_no_import", "test")
	data.ResourceTest(t, r, []acceptance.TestStep{
		{Config: r.basic(data)},
	})
}

func TestAccSubnetOverride_basic(t *testing.T) {
	data := acceptance.BuildTestData(t, "azurerm_subnet_override", "test")
	data.ResourceTest(t, r, []acceptance.TestStep{
		{Config: r.basic(data)},
		data.ImportStep(),
		{
			ResourceName:  data.ResourceName,
			ImportState:   true,
			ImportStateId: "/custom/id",
			ExpectError:   regexp.MustCompile("bad"),
		},
	})
}

func TestAccSubnetPositiveOverride_basic(t *testing.T) {
	data := acceptance.BuildTestData(t, "azurerm_subnet_positive", "test")
	data.ResourceTest(t, r, []acceptance.TestStep{
		{Config: r.basic(data)},
		{
			ResourceName:  data.ResourceName,
			ImportState:   true,
			ImportStateId: "/custom/id",
		},
	})
}
