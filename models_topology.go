package netdisco

import "encoding/json"

// NeighborMap preserves Netdisco's topology response. Links can refer to
// devices absent from Nodes after the server applies its filters.
type NeighborMap struct {
	Data       NeighborMapData `json:"data"`
	NumSizes   int64           `json:"numsizes"`
	NewNodes   *int64          `json:"newnodes,omitempty"`
	CenterNode *string         `json:"centernode,omitempty"`
}

// NeighborMapData contains unmodified topology nodes and links.
type NeighborMapData struct {
	Nodes []NeighborMapNode `json:"nodes"`
	Links []NeighborMapLink `json:"links"`
}

// NeighborMapNode is the map's presentation record, not an inventory Device.
// ColorValue, X and Y preserve numeric or string JSON exactly. InfoString is
// server-generated HTML; callers must choose their own rendering policy.
type NeighborMapNode struct {
	ID            string          `json:"ID"`
	SizeValue     float64         `json:"SIZEVALUE"`
	ColorValue    json.RawMessage `json:"COLORVALUE,omitempty"`
	Label         string          `json:"LABEL"`
	OriginalLabel string          `json:"ORIG_LABEL"`
	InfoString    string          `json:"INFOSTRING"`
	Link          string          `json:"LINK"`
	Fixed         *int64          `json:"fixed,omitempty"`
	X             json.RawMessage `json:"x,omitempty"`
	Y             json.RawMessage `json:"y,omitempty"`
}

// NeighborMapLink represents a deduplicated link between device IPs.
type NeighborMapLink struct {
	FromID     string `json:"FROMID"`
	ToID       string `json:"TOID"`
	InfoString string `json:"INFOSTRING"`
	Speed      string `json:"SPEED"`
}
