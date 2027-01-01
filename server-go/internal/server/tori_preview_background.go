package server

import "github.com/yetone/alma/server-go/internal/toripreview"

// The preview is not an automatic-run or inherited-resource environment.
// The source-preview entrypoint sets the marker before constructing Server.
func previewBackgroundDisabled() bool { return toripreview.BackgroundDisabled() }
