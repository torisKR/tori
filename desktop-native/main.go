//go:build !js

// Alma desktop, native: the Alma desktop app drawn by MyGo on the GPU,
// talking to the Alma backend (alma-server / the Electron main process) over
// its HTTP and WebSocket API.
package main

import (
	"context"
	"log"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/yetone/alma/desktop-native/internal/app"
	"github.com/yetone/alma/desktop-native/internal/herdr"
	"github.com/yetone/alma/desktop-native/internal/nupdate"
	"github.com/yetone/alma/desktop-native/internal/sidecar"
)

func main() {
	if handled, code := toriPreviewPreflightDispatch(os.Args[1:], os.Environ, os.UserHomeDir, os.Stdout, os.Stderr); handled {
		os.Exit(code)
	}
	_ = os.Setenv("TORI_SOURCE_PREVIEW", "1")
	// Fail before data paths, logs, platform setup or backend discovery.
	if err := sidecar.PreviewLaunchEnvError(); err != nil {
		log.Print(err)
		os.Exit(1)
	}
	_ = os.Unsetenv("ALMA_DATA_DIR")
	if d := sidecar.DataDir(); d != "" {
		_ = os.Setenv("ALMA_DATA_DIR", d)
	}
	app.LaunchMark("main")     // launch_trace.go: ALMA_LAUNCH_TRACE only
	nupdate.KeepInheritedFDs() // nupdate/sl1_inherited_fds_linux.go: an AppImage runtime's keepalive pipe stays out of every child
	if exe, err := os.Executable(); err == nil {
		// z1_runasnode.go: Electron-era helpers (computer-use MCP) run
		// Alma as Node; they must not start a second app.
		if code, ok := sidecar.Z1RunAsNode(exe, os.Args[1:]); ok {
			os.Exit(code)
		}
	}
	if len(os.Args) > 1 && os.Args[1] == herdr.SlVDHelperArg {
		// sl_vdisplay_darwin.go: the display at the phone's shape lives in
		// this process; Alma ends it by closing our stdin.
		os.Exit(herdr.SlVDHelperMain(os.Args[2:], os.Stdin, os.Stdout))
	}
	if len(os.Args) > 1 && os.Args[1] == herdr.SlVDProbeArg {
		os.Exit(herdr.SlVDProbeMain(os.Stdout)) // the helper's look at the displays
	}
	if !mygo.App.RequestSingleInstanceLock() {
		return // the first instance takes our arguments (OnSecondInstance)
	}
	app.Fa6Logs()   // fa6_logs.go: userData/logs/native.log, main-crash.log
	app.LcInstall() // lc_lifecycle.go: userData/lifecycle.log
	// No migration from upstream Alma data in Tori.
	// Do not touch existing Alma Windows shortcuts in Tori preview.
	app.InitMemoryPolicy() // mem_cache.go: default GOMEMLIMIT + periodic heap release (Discord: xiaoyumuxi)
	// A frame that stalls goes to native.log with what it did — how long
	// text layout took and the largest text it laid out — so a reported
	// beachball can be matched to its cause (Discord: Sloan).
	ui.LogSlowFrames(300 * time.Millisecond)
	a := app.New()
	a.MenusRegisterOpenHandlers()             // capture macOS cold-launch Finder "Open With" / Dock drops before Run
	var server atomic.Pointer[sidecar.Server] // set as soon as it is spawned: a quit while it starts stops it too
	a.SetSidecarHolder(&server)               // settings_daemon.go: live sidecar <-> background daemon handoff
	launchSettings := app.Gd1Prefetch()       // gd1_launch.go: the remembered launch target, read before any window

	mygo.App.WhenReady(func() {
		app.N1ProbeWindowRadius()             // n1_wincorners.go: the system's corners on macOS 26+
		app.N1LaunchCorners(launchSettings()) // n1_wincorners.go: or the large ones the user keeps
		opts := mygo.WindowOptions{
			Title:                "Tori",
			Width:                1200,
			Height:               800,
			MinWidth:             500, // a third of the screen in Split View; the sidebar steps aside (sidebar_narrow.go)
			MinHeight:            600,
			StateKey:             "main",
			TitleBarStyle:        mygo.TitleBarHidden,
			TrafficLightPosition: &mygo.Point{X: 19, Y: 21},
			HideWindowButtons:    runtime.GOOS != "darwin", // frame:false: the view draws the controls (gwmine_controls.go)
			BackgroundColor:      "light-dark(#ffffff, #282c34)",
			CornerRadius:         app.VbWindowCornerRadius(), // Layout.tsx rounded-[26px] on macOS
			Vibrancy:             app.VbMainVibrancy(),       // Mica on Windows 11 (vb_window.go)
			Content:              ui.View(a.View),
		}
		sidecar.PrewarmPath()
		a.Gd1LaunchTheme(launchSettings()) // gd1_launch_theme.go: open in Alma's theme, not the system's
		opts.BackgroundColor = a.WindowBackground()
		opensLocal := true
		if opensLocal && a.StartMinimized(launchSettings()) { // menus_a3.go: Start minimized
			opensLocal = false // shown (or minimized) by the launch, not at once
		}
		silentRestore := opensLocal && a.UpdRestoreSilentLaunch()
		first := opts
		first.Hidden = !opensLocal || silentRestore // a remembered host opens instead (or asks first); silent OS-workspace restore shows inactive
		win := mygo.NewWindow(first)
		win.OnReadyToShow(func() { app.LaunchMark("first-frame") })
		a.C3SetMainWindowFactory(func() *mygo.Window { // tray Show Alma recreates a destroyed window
			o := opts
			o.Content = ui.View(a.View)
			o.BackgroundColor = a.WindowBackground()
			return mygo.NewWindow(o)
		})
		a.Attach(win)
		// Tori preview opens local only; remembered remote sessions are not launched.
		if silentRestore {
			win.ShowInactive()
		}
		a.SetupSystem()
		// The alma command (internal/sidecar/fa6_cli.go).
		// Do not install or overwrite the upstream CLI.
		// wb1_webprune.go: earlier versions' Web UI files an in-place NSIS update kept.
		if exe, err := os.Executable(); err == nil {
			go sidecar.Wb1PruneWeb(exe)
		}
		a.BackendDeadline() // bk_wait.go: no endless spinner
		go func() {
			env := sync.OnceValue(app.SafeStorageEnv) // ss_server_key.go: the secrets table's keychain key
			go env()                                  // asked now, waited for only when the server starts
			s, err := sidecar.StartWith(context.Background(), sidecar.Options{
				Attach:          true,
				Output:          app.Fa6LogOutput(),
				EnvLater:        env,
				AppVersion:      mygo.App.Version(),
				KeychainService: sidecar.DetectKeychainService(),
				OnSpawn:         func(s *sidecar.Server) { server.Store(s) },
			})
			if err != nil {
				log.Printf("backend: %v", err)
				win.Update(func() { a.SetBackendError(err) })
				a.Gd1ShowLocal()
				return
			}
			server.Store(s)
			a.Connect(s.BaseURL)
			a.ServerProblem(s.Problem) // server_problem.go: an update left the old server, or none
		}()
	})
	mygo.App.OnQuit(func() {
		app.LocalFlush() // local_store.go: the last moment's drafts and settings, before any wait
		a.Close()
		app.LocalFlush() // and what closing changed
		if s := server.Load(); s != nil && s.Owned {
			s.Stop()
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Println(err)
		os.Exit(1)
	}
}
