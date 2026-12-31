// Package brand holds the names. It is the only place in the Go code where they
// are defined; the web UI receives the visible one through the API.
package brand

// Title is the name that people see.
const Title = "GPUSquad"

// Name is the technical name: the command, the services, the accounts and the
// folders. An installed computer has to be moved before it can change.
const Name = "kiserver"

// Version is the program version, see CHANGELOG.md.
const Version = "0.1.0"
