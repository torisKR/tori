package app

import (
	"context"
	"os"
	"testing"

	"github.com/egoist/mygo"
	"github.com/yetone/alma/desktop-native/internal/nupdate"
)

// Inherited Alma updater integration is disabled in every Tori build,
// independent of environment or package-provided feed config. The actual
// local About page uses the separate, manual Tori signed-metadata checker.
type pkgUpdate struct {
	Version   string
	Notes     string
	native    *nupdate.Update
	mg        *mygo.Update
	k2Install func(context.Context, func(done, total int64)) error
}

func (p *pkgUpdate) Install(ctx context.Context, progress func(done, total int64)) error {
	// The legacy UI's synthetic in-process fixture is not a production seam.
	if testing.Testing() && os.Getenv("TORI_SOURCE_PREVIEW") != "1" && p != nil && p.k2Install != nil {
		return p.k2Install(ctx, progress)
	}
	return mygo.ErrUpdatesDisabled
}
func pkgNativeUpdater() *nupdate.Updater           { return nil }
func pkgUpdatesEnabled() bool                      { return false }
func pkgCheck(context.Context) (*pkgUpdate, error) { return nil, mygo.ErrUpdatesDisabled }
func pkgRelaunch()                                 {}
