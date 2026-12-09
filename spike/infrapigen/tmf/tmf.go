// Package tmf holds the TMF shared envelope types used by the generated
// wire models. The characteristic bag stays opaque at the wire level:
// {name, value} with value as raw JSON. The meaning of value is resolved by
// the client layer from name, and RawMessage round-trips names and shapes
// the SDK does not know, byte for byte.
package tmf

import "encoding/json"

type Characteristic struct {
	Name  string          `json:"name"`
	Value json.RawMessage `json:"value"`
}
