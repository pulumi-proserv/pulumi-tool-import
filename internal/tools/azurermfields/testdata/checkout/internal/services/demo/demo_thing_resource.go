package demo

func resourceDemoThing() *pluginsdk.Resource {
	return &pluginsdk.Resource{
		Create: resourceDemoThingCreate,
		Read:   resourceDemoThingRead,
		Importer: pluginsdk.ImporterValidatingResourceIdThen(func(id string) error { return nil }, func(ctx context.Context, d *pluginsdk.ResourceData, meta interface{}) ([]*pluginsdk.ResourceData, error) {
			d.Set("create_mode", "Default")
			return []*pluginsdk.ResourceData{d}, nil
		}),
		Schema: map[string]*pluginsdk.Schema{
			"password": {
				Type:      pluginsdk.TypeString,
				Optional:  true,
				Sensitive: true,
			},
			"create_mode": {
				Type:     pluginsdk.TypeString,
				Optional: true,
			},
			"license_type": {
				Type:     pluginsdk.TypeString,
				Optional: true,
			},
			"keep_flag": {
				Type:     pluginsdk.TypeBool,
				Optional: true,
				Default:  true,
			},
			"helper_set": {
				Type:     pluginsdk.TypeString,
				Optional: true,
			},
			"custom_data": base64.OptionalSchema(false),

			"secret_wo": {
				Type:      pluginsdk.TypeString,
				Optional:  true,
				WriteOnly: true,
			},
		},
	}
}

func resourceDemoThingCreate(d *pluginsdk.ResourceData, meta interface{}) error {
	d.Set("helper_set", "created")
	return resourceDemoThingRead(d, meta)
}

func resourceDemoThingRead(d *pluginsdk.ResourceData, meta interface{}) error {
	if props != nil {
		d.Set("license_type", props.LicenseType)
	} else {
		d.Set("license_type", d.Get("license_type").(string))
	}
	d.Set("keep_flag", d.Get("keep_flag"))
	return flattenDemoThing(d, props)
}
