package event

import "encoding/json"

const (
	ReceiptCreated = "receipt.created"
	CatalogChanged = "catalog.changed"
	ImageDelete    = "image.delete"
)

type Event struct {
	ID       string
	Kind     string
	Payload  json.RawMessage
	Attempts int
	LeaseID  string
}
