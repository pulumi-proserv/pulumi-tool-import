package demo_test

func TestAccDemoThing_basic(t *testing.T) {
	data := acceptance.BuildTestData(t, "azurerm_demo_thing", "test")
	data.ResourceTest(t, r, []acceptance.TestStep{
		data.ImportStep("password", "create_mode"),
		data.ImportStep("license_type", "keep_flag", "helper_set", "secret_wo", "nested.0.value", "custom_data"),
		data.ImportStep(ignored...),
	})
}

func TestAccDemoApp_basic(t *testing.T) {
	data := acceptance.BuildTestData(t, "azurerm_demo_app", "test")
	data.ResourceTest(t, r, []acceptance.TestStep{
		data.ImportStep("zip_deploy_file", "app_setting", "token", "password"),
	})
}
