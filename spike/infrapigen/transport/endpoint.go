// Package transport is the spike stub of internal/transport: the one
// definition type both generation tracks produce values of. No registry, no
// init(): definitions are package-level values passed directly to Do.
package transport

// Op binds one upstream operation to its request and response payload types.
// Req is struct{} when the operation takes no body.
type Op[Req, Res any] struct {
	Op     string // closed set: "cerberus/infrapi:CreateOrgVdc"
	Method string
	Path   string // template; placeholders filled per call by name
	Docs   string // full documentation URL
}
