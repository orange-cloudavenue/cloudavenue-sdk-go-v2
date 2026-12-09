package iaas

import (
	"encoding/json"
	"reflect"
	"testing"
)

// TestVdcFlexCharacteristicRoundTrip is the realistic provider scenario: the
// live Read body carries the known flex characteristics plus one the SDK has
// never seen. The wire envelope must preserve the unknown one verbatim, so a
// subsequent Update cannot drop it, and the known values stay dispatchable by
// name.
func TestVdcFlexCharacteristicRoundTrip(t *testing.T) {
	body := []byte(`{
		"id": "urn:vdc:1",
		"name": "myvdc",
		"serviceCharacteristic": [
			{"name": "DISPONIBILITY_CLASS", "value": "ONE_ROOM"},
			{"name": "STORAGES", "value": [{"limit": 100, "type": "SSD", "unit": "GB"}]},
			{"name": "SOMETHING_NEW", "value": {"nested": [1, 2, 3], "keep": "me"}}
		]
	}`)

	var vdc IaasV1ReadVdcFlexTmfService
	if err := json.Unmarshal(body, &vdc); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got := len(vdc.ServiceCharacteristic); got != 3 {
		t.Fatalf("characteristics: got %d, want 3", got)
	}

	// Dispatch by name is the client layer's job; the envelope only exposes name.
	seen := map[string]bool{}
	for _, c := range vdc.ServiceCharacteristic {
		seen[c.Name] = true
	}
	for _, want := range []string{"DISPONIBILITY_CLASS", "STORAGES", "SOMETHING_NEW"} {
		if !seen[want] {
			t.Errorf("characteristic %q not dispatchable by name", want)
		}
	}

	// The unknown value survives byte-for-byte: this is what makes
	// read-modify-write lossless.
	out, err := json.Marshal(vdc)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var rt IaasV1ReadVdcFlexTmfService
	if err := json.Unmarshal(out, &rt); err != nil {
		t.Fatalf("re-unmarshal: %v", err)
	}
	unknown := rt.ServiceCharacteristic[2]
	if unknown.Name != "SOMETHING_NEW" {
		t.Fatalf("unknown characteristic name: got %q", unknown.Name)
	}
	// Nothing is dropped from the unknown value: compare semantically, since
	// encoding/json re-compacts whitespace on marshal (canonicalisation, not
	// data loss).
	var got, want any
	if err := json.Unmarshal(unknown.Value, &got); err != nil {
		t.Fatalf("unknown value is not valid JSON: %v", err)
	}
	if err := json.Unmarshal([]byte(`{"nested": [1, 2, 3], "keep": "me"}`), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("unknown value not preserved:\n got %#v\nwant %#v", got, want)
	}
}
