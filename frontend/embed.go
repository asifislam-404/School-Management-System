package frontend

import "embed"

// Files contains the server-rendered templates and browser assets.
//go:embed *.html css js vendor/face-api
var Files embed.FS
