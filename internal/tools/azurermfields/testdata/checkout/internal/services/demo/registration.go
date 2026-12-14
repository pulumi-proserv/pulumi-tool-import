package demo

func (r Registration) SupportedResources() map[string]*pluginsdk.Resource {
	return map[string]*pluginsdk.Resource{
		"azurerm_demo_thing": resourceDemoThing(),
	}
}

func (r Registration) Resources() []sdk.Resource {
	return []sdk.Resource{
		DemoAppResource{},
	}
}
