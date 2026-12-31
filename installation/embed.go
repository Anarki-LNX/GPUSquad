// Package installation contains the service files that the program installs.
package installation

import "embed"

// Files are the templates; @UID@ and similar marks are filled in when installing.
//
//go:embed *.service *.socket *.timer *.vorlage *.md *.rules
var Files embed.FS
