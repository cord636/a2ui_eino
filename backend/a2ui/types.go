package a2ui

import "encoding/json"

const StandardCatalogID = "https://a2ui.org/specification/v0_8/standard_catalog_definition.json"

// Message is the top-level A2UI v0.8 server-to-client envelope.
// Exactly one field should be populated.
type Message struct {
	BeginRendering  *BeginRenderingMsg  `json:"beginRendering,omitempty"`
	SurfaceUpdate   *SurfaceUpdateMsg   `json:"surfaceUpdate,omitempty"`
	DataModelUpdate *DataModelUpdateMsg `json:"dataModelUpdate,omitempty"`
	DeleteSurface   *DeleteSurfaceMsg   `json:"deleteSurface,omitempty"`
}

type BeginRenderingMsg struct {
	SurfaceID string `json:"surfaceId"`
	CatalogID string `json:"catalogId,omitempty"`
	Root      string `json:"root"`
}

type SurfaceUpdateMsg struct {
	SurfaceID  string      `json:"surfaceId"`
	Components []Component `json:"components"`
}

type DataModelUpdateMsg struct {
	SurfaceID string        `json:"surfaceId"`
	Path      string        `json:"path,omitempty"`
	Contents  []DataContent `json:"contents"`
}

type DeleteSurfaceMsg struct {
	SurfaceID string `json:"surfaceId"`
}

type Component struct {
	ID        string         `json:"id"`
	Weight    *float64       `json:"weight,omitempty"`
	Component ComponentValue `json:"component"`
}

type ComponentValue struct {
	Text   *TextComp   `json:"Text,omitempty"`
	Column *ColumnComp `json:"Column,omitempty"`
	Card   *CardComp   `json:"Card,omitempty"`
	Row    *RowComp    `json:"Row,omitempty"`
}

type StringValue struct {
	LiteralString string `json:"literalString,omitempty"`
	Path          string `json:"path,omitempty"`
}

type ChildrenValue struct {
	ExplicitList []string `json:"explicitList,omitempty"`
}

type TextComp struct {
	Text      StringValue `json:"text"`
	UsageHint string      `json:"usageHint,omitempty"`
}

type ColumnComp struct {
	Children ChildrenValue `json:"children"`
}

type CardComp struct {
	Child string `json:"child"`
}

type RowComp struct {
	Children ChildrenValue `json:"children"`
}

type DataContent struct {
	Key          string        `json:"key"`
	ValueString  string        `json:"valueString"`
	ValueNumber  *float64      `json:"valueNumber,omitempty"`
	ValueBoolean *bool         `json:"valueBoolean,omitempty"`
	ValueMap     []DataContent `json:"valueMap,omitempty"`
}

func Encode(msg Message) ([]byte, error) {
	data, err := json.Marshal(msg)
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}
