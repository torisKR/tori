"""Run the actual desktop preference path helpers with a synthetic sidecar.

Only these leaf functions are extracted: importing the native app can run
initializers, and an installer/real home is never exercised by this gate.
"""
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile

ROOT = Path(sys.argv[1]) / 'desktop-native/internal/app'
GO = sys.argv[2]
HELPERS = {
    'gwcap.go': ('gwcDataDir', False, ''),
    'composer_state.go': ('cmpPrefsPath', False, 'native-composer.json'),
    'palette.go': ('recentPath', False, 'native-palette-recent.json'),
    'sidebar_personal.go': ('persMainCachePath', True, 'native-personal-main.json'),
    'team_nicknames.go': ('teamNicksPath', True, 'native-team-nicknames.json'),
    'tc_bg.go': ('tcBgDir', False, 'theme-backgrounds'),
    'bz_pip.go': ('bzPipStatePath', False, 'pip-stack-state.json'),
    'chatview_crew.go': ('cvCrewWidthPath', False, 'native-crew-panel-width.json'),
    'chatview_debug.go': ('cvDbgGeoPath', False, 'native-debug-panel-geometry.json'),
    'chatview_updater.go': ('cvLocalPath', True, 'native-local-storage.json'),
    'app_icon_sync.go': ('appIconStampPath', False, 'bundle-icon.json'),
}
parts = []
rows = []
for path, (name, isvar, suffix) in HELPERS.items():
    data = (ROOT / path).read_text()
    if isvar:
        pattern = rf'(?ms)^(?P<indent>[ \t]*)(?:var )?{name}[ \t]*= func\(\) string \{{\n.*?^(?P=indent)\}}$'
        m = re.search(pattern, data)
        if not m:
            raise SystemExit(f'missing actual helper {name}')
        parts.append('var ' + m.group().strip().removeprefix('var '))
    else:
        pattern = rf'(?ms)^func {name}\(\) string \{{\n.*?^\}}'
        m = re.search(pattern, data)
        if not m:
            raise SystemExit(f'missing actual helper {name}')
        parts.append(m.group())
    rows.append('{"'+name+'", '+name+', "'+suffix+'"},')
source = 'package probe\nimport ("os"; "path/filepath")\nvar sidecar struct{ DataDir func() string }\n'+'\n'.join(parts)
tests = '''package probe
import("testing"; "path/filepath")
func TestPreferenceRootRefusal(t *testing.T) {
    tmp := t.TempDir()
    t.Setenv("HOME",tmp); t.Setenv("XDG_CONFIG_HOME",filepath.Join(tmp,"config"))
    valid := filepath.Join(tmp,"config","Tori")
    cfg := filepath.Join(tmp,"config")
    cases := []struct{name string; call func()string; suffix string}{
'''+ '\n'.join(rows) + '''
    }
    for _, c := range cases { t.Run(c.name,func(t *testing.T){
       t.Setenv("TORI_SOURCE_PREVIEW","1")
       sidecar.DataDir = func()string{return ""}
       if got := c.call(); got != "" {t.Errorf("preview fell back: %q",got)}
       sidecar.DataDir = func()string{return valid}
       if got := c.call(); got != filepath.Join(valid,c.suffix) {t.Errorf("valid path: %q",got)}
       t.Setenv("TORI_SOURCE_PREVIEW","")
       sidecar.DataDir = func()string{return ""}
       if got := c.call(); got != filepath.Join(cfg,"alma",c.suffix) {t.Errorf("ordinary fallback changed: %q",got)}
    }) }
}
'''
with tempfile.TemporaryDirectory(prefix='tori-native-fallback-') as tmp:
    p = Path(tmp)
    (p/'helpers.go').write_text(source)
    (p/'helpers_test.go').write_text(tests)
    env = dict(os.environ, GO111MODULE='off', GOTOOLCHAIN='local', GOPROXY='off')
    subprocess.run([GO,'test','-count=1','-v','helpers.go','helpers_test.go'],cwd=tmp,env=env,check=True)
