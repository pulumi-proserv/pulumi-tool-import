package demo

type DemoAppModel struct {
	Name          string `tfschema:"name"`
	ZipDeployFile string `tfschema:"zip_deploy_file"`
	AppSetting    string `tfschema:"app_setting"`
	Token         string `tfschema:"token"`
}

type DemoAppResource struct{}

func (r DemoAppResource) Arguments() map[string]*pluginsdk.Schema {
	return map[string]*pluginsdk.Schema{
		"zip_deploy_file": {Type: pluginsdk.TypeString, Optional: true},
		"app_setting":     {Type: pluginsdk.TypeString, Optional: true},
		"token":           {Type: pluginsdk.TypeString, Optional: true, Default: "abc"},
	}
}

func (r DemoAppResource) ModelObject() interface{} { return &DemoAppModel{} }

func (r DemoAppResource) ResourceType() string { return "azurerm_demo_app" }

func (r DemoAppResource) Create() sdk.ResourceFunc {
	return sdk.ResourceFunc{Func: func(ctx context.Context, metadata sdk.ResourceMetaData) error {
		x := DemoAppModel{Token: "created"}
		_ = x
		return nil
	}}
}

func (r DemoAppResource) Read() sdk.ResourceFunc {
	return sdk.ResourceFunc{Func: func(ctx context.Context, metadata sdk.ResourceMetaData) error {
		state := DemoAppModel{
			Name: "x",
		}
		if deployFile, ok := metadata.ResourceData.Get("zip_deploy_file").(string); ok {
			state.ZipDeployFile = deployFile
		}
		state.AppSetting = flattenSetting()
		return metadata.Encode(&state)
	}}
}
