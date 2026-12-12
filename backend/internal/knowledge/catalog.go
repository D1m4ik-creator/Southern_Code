// Package knowledge defines the application's contract for searching reference documents.
package knowledge

type Catalog interface {
	Search(kind, query string, limit int) []Hit
	Stats() Stats
}

type Stats struct {
	Tools           int    `json:"tools"`
	EquipmentPages  int    `json:"equipment_pages"`
	ToolsSource     string `json:"tools_source"`
	EquipmentSource string `json:"equipment_source"`
	HandbookPages   int    `json:"handbook_pages"`
	CapabilityLines int    `json:"capability_lines"`
}

type Hit struct {
	Kind     string   `json:"kind"`
	Text     string   `json:"text"`
	Source   string   `json:"source"`
	Quantity *float64 `json:"quantity,omitempty"`
}
