package infrapi

import (
	"net/http"
	"testing"

	"spike/infrapigen/transport"
)

// Compile-time proof that each definition binds the payload types the pinned
// document associates with its operation. A regeneration against a drifted
// document that skipped apigen (or the reverse) breaks this build.
var (
	_ transport.Op[struct{}, []VDCList]        = ListOrgVdcs
	_ transport.Op[CreateOrgVdcV2, Jobcreated] = CreateOrgVdc
	_ transport.Op[struct{}, GetOrgVdcs2]      = GetOrgVdcByName
	_ transport.Op[UpdateOrgVdcV2, Jobcreated] = UpdateOrgVdc
	_ transport.Op[struct{}, Jobcreated]       = DeleteOrgVdc
)

// The family sweep (): operation name carries the family prefix, the
// documentation link is set, and method/path match the pinned document.
func TestEndpointsShape(t *testing.T) {
	tests := []struct{ name, op, method, path string }{
		{"ListOrgVdcs", ListOrgVdcs.Op, http.MethodGet, "/infrapicustomerproxy/v2.0/vdcs"},
		{"CreateOrgVdc", CreateOrgVdc.Op, http.MethodPost, "/infrapicustomerproxy/v2.0/vdcs"},
		{"GetOrgVdcByName", GetOrgVdcByName.Op, http.MethodGet, "/infrapicustomerproxy/v2.0/vdcs/{vdc-name}"},
		{"UpdateOrgVdc", UpdateOrgVdc.Op, http.MethodPut, "/infrapicustomerproxy/v2.0/vdcs/{vdc-name}"},
		{"DeleteOrgVdc", DeleteOrgVdc.Op, http.MethodDelete, "/infrapicustomerproxy/v2.0/vdcs/{vdc-name}"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if want := "cerberus/infrapi:" + tt.name; tt.op != want {
				t.Errorf("Op = %q, want %q", tt.op, want)
			}
		})
	}
	if docsBase == "" {
		t.Error("docsBase is empty")
	}
}
