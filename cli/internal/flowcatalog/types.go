package flowcatalog

// CatalogResponse is the unified palette for Flow Studio and fabrik flow list.
type CatalogResponse struct {
	Agents      []CatalogAgent      `json:"agents"`
	Skills      []CatalogSkill      `json:"skills"`
	NativeTools []CatalogNativeTool `json:"native_tools"`
	Presets     []CatalogPreset     `json:"presets"`
}

type CatalogAgent struct {
	ID            string `json:"id"`
	Title         string `json:"title"`
	Category      string `json:"category"`
	ExecutionLane string `json:"execution_lane"`
	Description   string `json:"description"`
	Icon          string `json:"icon"`
}

type CatalogSkill struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Source  string `json:"source"`
	Summary string `json:"summary"`
	Scope   string `json:"scope,omitempty"`
}

type CatalogNativeTool struct {
	Kind        string `json:"kind"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Icon        string `json:"icon"`
}

// CatalogPreset summarizes a built-in workflow blueprint in the catalog.
type CatalogPreset struct {
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Category    string `json:"category,omitempty"`
}
