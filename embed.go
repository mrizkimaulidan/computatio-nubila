package main

import "embed"

// templatesFS embeds the templates directory so they can be compiled into the binary.
//
//go:embed templates/* templates/*/*
var templatesFS embed.FS
