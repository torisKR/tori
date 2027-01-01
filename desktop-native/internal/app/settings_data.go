package app

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/yetone/alma/desktop-native/internal/api"
	"github.com/yetone/alma/desktop-native/internal/i18n"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

// The Data section: the backup (its export asks which parts in a dialog)
// and the database's size, Cloud Sync, then conversation briefs,
// crystallization and Rearview (settings_data_cards.go).

func init() { settingsPages["data"] = (*App).settingsData }

// dataSExportKeys are the backup's sections, in the dialog's order.
var dataSExportKeys = []string{"settings", "providers", "threads", "promptApps", "prompts", "workspaces", "mcpServers", "customThemes", "memories"}

type dataSState struct {
	// Export / import
	exportOpen bool
	exportPres presence
	exclude    map[string]bool // the sections switched off
	exporting  bool
	importing  bool

	// Rearview
	rvLoaded, rvLoading bool
	rvStatus            *api.RearviewStatus
	rvEntries           []api.RearviewEntry
	freezing            bool
	frozenPath          string

	// Crystal and ThreadBrief
	cards map[string]*dataSCfgCard
}

const dataSExportKey = "dataS-export"

// dataSDataState is the section's state; the export picker starts with
// everything selected.
func (a *App) dataSDataState() *dataSState {
	st := pageState[dataSState](&a.sw, "data")
	if st.exclude == nil {
		st.exclude = map[string]bool{}
	}
	if st.cards == nil {
		st.cards = map[string]*dataSCfgCard{}
	}
	return st
}

// dataSAlertBox is the renderer's alert(): a native message box over the
// Settings window.
func (a *App) dataSAlertBox(typ mygo.MessageType, msg string) {
	parent := a.sw.win
	go func() {
		_, _ = mygo.Dialog.Message(mygo.MessageOptions{Parent: parent, Type: typ, Message: msg,
			Buttons: []string{i18n.T("common.ok", "OK")}})
	}()
}

func (a *App) settingsData(c *ui.Context, p *theme.Palette) {
	st := a.dataSDataState()
	sgStack(c, func() {
		a.dataSBackupGroup(c, p, st)
		a.dataSCloudGroup(c, p)
		a.dataSShared(c, p)
		a.dataSBriefs(c, p, st)
		a.dataSCrystal(c, p, st)
		a.dataSRearview(c, p, st)
	})
	a.dataSExportDialog(c, p, st)
	a.dataSToaster(c, p)
}

// ---- Cloud Sync ----

// ---- Data Management ----

// ---- Export ----

func (a *App) dataSExportDialog(c *ui.Context, p *theme.Palette, st *dataSState) {
	T := i18n.T
	selected := 0
	for _, k := range dataSExportKeys {
		if !st.exclude[k] {
			selected++
		}
	}
	closeFn := func() { st.exportOpen = false }
	a.dataSDialog(c, p, dataSExportKey, &st.exportPres, st.exportOpen, 364,
		T("settings.data.selectExportData", "What to export"), "", closeFn,
		func() {
			// The rows' fill reaches past the words, which start where the
			// title does.
			ui.Column(c).Margin(-sgStep8, 0).Padding(0, sgDialogPad-sgStep8).MinHeight(0).Shrink(1).Children(func() {
				ui.Scroll(c.Key("dataS-export-list")).MaxHeight(360).Shrink(1).Children(func() {
					ui.Column(c).Children(func() {
						for _, k := range dataSExportKeys {
							note := ""
							if k == "providers" {
								note = T("settings.data.exportOptionDesc.providers", "with API keys")
							}
							if dataSExportOption(c.Key("opt-"+k), p, T("settings.data.exportOption."+k, k), note, !st.exclude[k]).Clicked() {
								st.exclude[k] = !st.exclude[k]
							}
						}
					})
				})
			})
		},
		func() {
			all := selected == len(dataSExportKeys)
			label := T("settings.data.selectAll", "Select all")
			if all {
				label = T("settings.data.selectNone", "Select none")
			}
			if sButton(c.Key("dataS-all"), p, btnGhost, label, false).Margin(0, 0, 0, -sgButtonX).Clicked() {
				st.exclude = map[string]bool{}
				for _, k := range dataSExportKeys {
					st.exclude[k] = all
				}
			}
			ui.Box(c).Grow(1)
			if sButton(c.Key("dataS-export-cancel"), p, btnOutline, T("common.cancel", "Cancel"), false).Clicked() && st.exportOpen {
				closeFn()
			}
			if sButton(c.Key("dataS-export-go"), p, btnPrimary, T("settings.data.export", "Export"), selected == 0).Clicked() && st.exportOpen {
				a.dataSExport(st)
			}
		})
}

type dataSOptBgKey struct{}

// dataSExportOption is one part of the backup: a check box and its name,
// the whole row to click.
func dataSExportOption(c *ui.Context, p *theme.Palette, label, note string, on bool) ui.Element {
	b := ui.ButtonBase(c).Height(sgStep20+sgStep12).Padding(0, sgStep8).Gap(sgCheckX).Justify(ui.Start).AlignItems(ui.Center).Radius(swCardRadius).Label(label)
	bg := ui.Transparent
	if b.Hovered() {
		bg = rowHover(p)
	}
	b.Background(bg).Transition(colorFade(hoverDuration))
	return b.Children(func() {
		sCheckMark(c, p, on, b.Pressed())
		ui.Text(c, label).FontSize(textSm).LineHeight(lhSm).TextColor(p.Foreground)
		if note != "" {
			ui.Text(c, note).FontSize(textXs).LineHeight(lhXs).TextColor(p.MutedForeground)
		}
	})
}

// dataSExport is handleExportData: the dialog closes, the ZIP of the
// selected sections downloads and a save panel names where it goes.
func (a *App) dataSExport(st *dataSState) {
	if a.client == nil {
		return
	}
	var include []string
	for _, k := range dataSExportKeys {
		if !st.exclude[k] {
			include = append(include, k)
		}
	}
	st.exportOpen, st.exporting = false, true
	client, parent := a.client, a.sw.win
	go func() {
		data, err := client.ExportData(a.ctx, include)
		if err == nil {
			var path string
			path, err = mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: parent,
				DefaultPath: "alma-backup-" + time.Now().UTC().Format("2006-01-02") + ".zip",
				Filters:     []mygo.FileFilter{{Name: "ZIP", Extensions: []string{"zip"}}}})
			if err == nil && path != "" {
				err = os.WriteFile(path, data, 0o644)
			}
		}
		a.update(func() {
			st.exporting = false
			if err != nil {
				a.dataSAlertBox(mygo.MessageError, i18n.T("settings.data.exportFailed", "Failed to export data")+": "+d6ErrText(err))
			}
		})
	}()
}

// ---- Import ----

// dataSImportFiles are the sections a backup ZIP holds as <name>.json.
var dataSImportFiles = []string{"providers", "threads", "promptApps", "prompts", "workspaces", "mcpServers", "customThemes", "memories", "settings"}

// dataSReadBackup turns a backup file into the import body: a ZIP's
// manifest version and section files, or a legacy JSON backup as is.
func dataSReadBackup(path string, raw []byte) (map[string]any, error) {
	if !strings.HasSuffix(strings.ToLower(path), ".zip") {
		var body map[string]any
		if err := json.Unmarshal(raw, &body); err != nil {
			return nil, err
		}
		return body, nil
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, err
	}
	files := map[string]*zip.File{}
	for _, f := range zr.File {
		files[f.Name] = f
	}
	read := func(name string) (any, bool, error) {
		f := files[name]
		if f == nil {
			return nil, false, nil
		}
		r, err := f.Open()
		if err != nil {
			return nil, false, err
		}
		defer r.Close()
		b, err := io.ReadAll(r)
		if err != nil {
			return nil, false, err
		}
		var v any
		if err := json.Unmarshal(b, &v); err != nil {
			return nil, false, err
		}
		return v, true, nil
	}
	data := map[string]any{}
	body := map[string]any{"version": 1, "data": data}
	if m, ok, err := read("manifest.json"); err != nil {
		return nil, err
	} else if ok {
		if mm, _ := m.(map[string]any); mm != nil {
			body["version"] = mm["version"]
		}
	}
	for _, name := range dataSImportFiles {
		v, ok, err := read(name + ".json")
		if err != nil {
			return nil, err
		}
		if ok {
			data[name] = v
		}
	}
	return body, nil
}

func dataSImportSummary(r *api.ImportResults) string {
	name := func(k string) string { return i18n.T("settings.data.exportOption."+k, "") }
	var out []string
	if r.Settings.Imported {
		out = append(out, name("settings"))
	}
	for _, l := range []struct {
		key string
		n   api.ImportCount
	}{
		{"providers", r.Providers}, {"threads", r.Threads}, {"promptApps", r.PromptApps}, {"prompts", r.Prompts},
		{"workspaces", r.Workspaces}, {"mcpServers", r.MCPServers}, {"customThemes", r.CustomThemes}, {"memories", r.Memories},
	} {
		switch {
		case l.n.Skipped > 0:
			out = append(out, i18n.T("settings.data.importLineSkipped", "", "name", name(l.key), "imported", l.n.Imported, "skipped", l.n.Skipped))
		case l.n.Imported > 0:
			out = append(out, i18n.T("settings.data.importLine", "", "name", name(l.key), "imported", l.n.Imported))
		}
	}
	return strings.Join(out, "\n")
}

// dataSImport is handleImportData: an open panel for a .zip or .json
// backup, the import, then its summary (or the failure) in a message box.
func (a *App) dataSImport(st *dataSState) {
	if a.client == nil || st.importing {
		return
	}
	client, parent := a.client, a.sw.win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: parent,
			Filters: []mygo.FileFilter{{Name: "Backup Files", Extensions: []string{"zip", "json"}}}})
		if err != nil || len(paths) == 0 {
			return // cancelled
		}
		a.update(func() { st.importing = true })
		var res *api.ImportResults
		raw, err := os.ReadFile(paths[0])
		if err == nil {
			var body map[string]any
			if body, err = dataSReadBackup(paths[0], raw); err == nil {
				res, err = client.ImportData(a.ctx, body)
			}
		}
		a.update(func() {
			st.importing = false
			if err != nil {
				a.dataSAlertBox(mygo.MessageError, i18n.T("settings.data.importFailed", "Failed to import data")+": "+d6ErrText(err))
				return
			}
			a.dataSAlertBox(mygo.MessageInfo, strings.TrimSpace(i18n.T("settings.data.importSuccess", "Data imported successfully")+"\n\n"+dataSImportSummary(res)))
			st.rvLoaded = false
		})
	}()
}

// The inherited cloud-sync feature remains unavailable in independent Tori.
// No polling, settings change, folder chooser or snapshot access.
func (a *App) dataSCloudGroup(c *ui.Context, p *theme.Palette) {
	sGroup(c.Key("cloud"), p, i18n.T("settings.data.cloudSync", "Cloud sync"), func() {
		sRowOf(c.Key("cloud-unavailable"), p, sRowSpec{
			title: i18n.T("settings.data.cloudSyncUnavailable", "Cloud sync is unavailable in this independent Tori build."),
			desc:  i18n.T("settings.data.cloudSyncUnavailableDescription", "Existing settings and files remain untouched."),
		})
	})
}

// siDataLoader2If is the spinner while busy, else no icon.
func siDataLoader2If(busy bool) *ui.SVG {
	if busy {
		return siDataLoader2
	}
	return nil
}

// dataSBackupGroup is the backup, out and in, and the database's size.
func (a *App) dataSBackupGroup(c *ui.Context, p *theme.Palette, st *dataSState) {
	T := i18n.T
	sGroup(c.Key("backup"), p, T("settings.data.dataManagement", "Backup"), func() {
		act := func(key, title, button string, busy bool) bool {
			clicked := false
			sRow(c.Key(key), p, title, "", func() {
				clicked = mgBtn(c.Key("go"), p, btnOpt{V: btnOutline, Icon: siDataLoader2If(busy), Spin: busy, Disabled: busy, Label: button}).Clicked()
			})
			return clicked
		}
		if act("export", T("settings.data.exportData", "Export data"), T("settings.data.exportButton", "Export…"), st.exporting) {
			st.exportOpen = true
		}
		if act("import", T("settings.data.importData", "Import data"), T("settings.data.importButton", "Import…"), st.importing) {
			a.dataSImport(st)
		}
		a.ux25Reclaim(c, p) // ux25_reclaim.go
	})
}
