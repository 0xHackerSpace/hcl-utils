// Package ows adds the Open Workflow Specification 0.8 profile: it maps a
// document written with HCL blocks onto the workflow shape the specification
// defines, validates it against the official schemas, and reports the rules no
// schema can express.
//
// The profile is not an input or output format. OWS describes the shape of a
// document, not its serialization, so a workflow is still published as JSON or
// YAML.
package ows

// Profile is the only profile name the CLI accepts today.
const Profile = "ows@0.8"

// Profiles lists every accepted profile name.
func Profiles() []string { return []string{Profile} }
