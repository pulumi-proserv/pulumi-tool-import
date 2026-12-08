package demo

func flattenDemoThing(d *pluginsdk.ResourceData, props interface{}) error {
	return d.Set("helper_set", "read")
}
