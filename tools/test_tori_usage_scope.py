# Execute the actual local Usage renderer and toolbar control flow with
# synthetic values and synchronous inert UI stubs; never initialize App,
# run a provider, make a request, or launch a GUI.
import os
import pathlib
import re
import subprocess
import sys
import tempfile

root = pathlib.Path(sys.argv[1])
go = sys.argv[2]
base = root / "desktop-native/internal/app"
usage = (base / "settings_usage.go").read_text()
filters = (base / "ux25_usagefilter.go").read_text()
grid = (base / "settings_grid.go").read_text()


def fn(src, name):
    m = re.search(r"^func (?:\([^\n]*\) )?" + re.escape(name) + r"\([^\n]*\n[\s\S]*?^}", src, re.M)
    assert m, name
    return m[0]


render = fn(usage, "settingsUsage")
periods = re.search(r"^var usSPeriods = .*?$", usage, re.M)
period_w = re.search(r"^\s*usSPeriodW\s*=\s*(\d+)", usage, re.M)
assert periods and period_w
actual = "\n\n".join(
    [render, fn(filters, "usSKey"), fn(filters, "usSFilterOpts"), fn(filters, "ux25UsageFilter")]
    + [fn(grid, name) for name in ("sgStack", "sgToolbar", "sgBlock")]
)
# Only namespace substitutions: extracted method bodies and callback
# ordering are otherwise exact.
for old, new in {
    "ui.Context": "qaContext",
    "theme.Palette": "qaPalette",
    "ui.Element": "qaElement",
    "ui.Box": "qaBox",
    "ui.Row": "qaRow",
    "ui.Column": "qaColumn",
    "ui.Center": "qaCenter",
    "ui.Stretch": "qaStretch",
    "ui.Cmd": "qaCmd",
    "ui.Shift": "qaShift",
    "ui.Key1": "qaKey1",
    "ui.Key(": "qaKey(",
    "i18n.T": "qaT",
    "api.UsageStats": "qaStats",
    "api.UsageByModel": "qaModel",
}.items():
    actual = actual.replace(old, new)

stub = r'''package fixture
import (
    "errors"
    "maps"
    "reflect"
    "testing"
)
type qaPalette struct{}
type qaKey int
const (qaCmd=1; qaShift=2; qaKey1 qaKey=10; qaCenter=0; qaStretch=1; sgInlineX=8; sgCardGap=16; sgProbeBlock=0)
type qaContext struct{a *App; hotkey qaKey}
func(c *qaContext) Shortcut(_ int,k qaKey)bool{return c.hotkey==k}
func(c *qaContext) Key(_ any)*qaContext{return c}
type qaElement struct{}
func(qaElement) Grow(_ float32)qaElement{return qaElement{}}
func(qaElement) Width(_ float32)qaElement{return qaElement{}}
func(qaElement) Gap(_ float32)qaElement{return qaElement{}}
func(qaElement) AlignSelf(_ int)qaElement{return qaElement{}}
func(qaElement) AlignItems(_ int)qaElement{return qaElement{}}
func(qaElement) Clip()qaElement{return qaElement{}}
func(qaElement) Children(f func())qaElement{f();return qaElement{}}
func qaBox(_ *qaContext)qaElement{return qaElement{}}
func qaRow(_ *qaContext)qaElement{return qaElement{}}
func qaColumn(_ *qaContext)qaElement{return qaElement{}}
func sgMark(_ int,e qaElement)qaElement{return e}
func qaT(key,fallback string,_ ...any)string{if fallback!=""{return fallback};return key}
type qaModel struct{ProviderID,ModelID,ProviderName string}
type qaStats struct {
    id string
    Summary struct{MessageCount float64}
    ActivityData []int
    ByDate []int
    ByModel []qaModel
}
type usSState struct{
    started bool
    period,filter,last string // last exists only to replay the original renderer
    known []qaModel
    stats map[string]*qaStats
    errs map[string]error
    loading map[string]bool
}
type selOpt struct{value,label string}
type settingsWindow struct{state *usSState; picks map[string]string}
func(s *settingsWindow)sSelect(_ *qaContext,_ *qaPalette,id,value string,opts []selOpt)(string,bool){
    picked,ok:=s.picks[id]
    if !ok{return "",false}
    delete(s.picks,id)
    for _,option:=range opts {if option.value==picked{return picked,true}}
    panic("test selected absent option: "+id)
}
type qaFetch struct{key string;force bool}
type App struct{
    sw settingsWindow
    requests []qaFetch
    migration int
    drawn []string
}
func pageState[T any](s *settingsWindow,_ string)*T{return any(s.state).(*T)}
func(a *App)usSFetchMigration(_ *usSState){a.migration++}
func(a *App)usSFetchStats(st *usSState,period string,force bool){a.requests=append(a.requests,qaFetch{usSKey(period,st.filter),force})}
func(a *App)usSMigrationBanner(_ *qaContext,_ *qaPalette,_ *usSState){}
func(a *App)usSSummary(_ *qaContext,_ *qaPalette,d *qaStats){a.drawn=append(a.drawn,"summary:"+d.id)}
func(a *App)usSHeatmap(_ *qaContext,_ *qaPalette,_ *usSState,d []int){a.drawn=append(a.drawn,"heatmap:"+string(rune(d[0])))}
func(a *App)usSCostChart(_ *qaContext,_ *qaPalette,_ *usSState,d []int){a.drawn=append(a.drawn,"chart:"+string(rune(d[0])))}
func(a *App)usSBreakdown(_ *qaContext,_ *qaPalette,_ *usSState,d *qaStats){a.drawn=append(a.drawn,"breakdown:"+d.id)}
func(a *App)usSTable(_ *qaContext,_ *qaPalette,_ *usSState,d []qaModel){a.drawn=append(a.drawn,"table:"+d[0].ModelID)}
func sGroup(_ *qaContext,_ *qaPalette,_ string,f func())qaElement{f();return qaElement{}}
func usSCard(_ *qaContext,_ *qaPalette,_ string,f func())qaElement{f();return qaElement{}}
func sgSection(_ *qaContext,_ *qaPalette,_ string,f func())qaElement{f();return qaElement{}}
func sgCardBox(_ *qaContext,_ *qaPalette)qaElement{return qaElement{}}
func sLoadingRow(c *qaContext,_ *qaPalette){c.a.drawn=append(c.a.drawn,"loading")}
func sEmptyRow(c *qaContext,_ *qaPalette,title,desc string){
    if title=="Error"{c.a.drawn=append(c.a.drawn,"error:"+desc)}else{c.a.drawn=append(c.a.drawn,"empty")}
}
func d6ErrText(e error)string{return e.Error()}
'''

tests = r'''
func stats(id string,count float64)*qaStats{
    d:=&qaStats{id:id};d.Summary.MessageCount=count
    if count>0{
        d.ActivityData=[]int{int(id[0])}
        d.ByDate=[]int{int(id[0]),int(id[0])}
        d.ByModel=[]qaModel{{ModelID:id}}
    }
    return d
}
func rendered(id string)[]string{return []string{"summary:"+id,"heatmap:"+id,"chart:"+id,"breakdown:"+id,"table:"+id}}
func fixture(period,filter,last string,cache map[string]*qaStats)*App{
    return &App{sw:settingsWindow{state:&usSState{started:true,period:period,filter:filter,last:last,
        stats:cache,errs:map[string]error{},loading:map[string]bool{},known:[]qaModel{{"a","x","A"},{"b","y","B"}}},picks:map[string]string{}}}
}
func run(t *testing.T,a *App,hotkey qaKey,period,filter string,want []string,requests []qaFetch){
    t.Helper()
    st:=a.sw.state
    data,errs,loading:=maps.Clone(st.stats),maps.Clone(st.errs),maps.Clone(st.loading)
    known:=append([]qaModel(nil),st.known...)
    a.drawn=nil;a.requests=nil
    a.settingsUsage(&qaContext{a:a,hotkey:hotkey},&qaPalette{})
    if st.period!=period||st.filter!=filter{t.Errorf("scope got %q %q want %q %q",st.period,st.filter,period,filter)}
    if !reflect.DeepEqual(a.requests,requests){t.Errorf("request callback arguments got %+v want %+v",a.requests,requests)}
    if !reflect.DeepEqual(a.drawn,want){t.Errorf("panels got %q want %q",a.drawn,want)}
    if !reflect.DeepEqual(data,st.stats)||!reflect.DeepEqual(errs,st.errs)||!reflect.DeepEqual(loading,st.loading)||!reflect.DeepEqual(known,st.known){
        t.Error("presentation mutated cache, errors, loading or menu inventory")
    }
}
func TestUsageExactScope(t *testing.T){
    const month="month"
    const day="day"
    const aFilter="p:a"
    const bFilter="p:b"
    const model="m:b\x00y"
    m,d,p,q,x,e:=stats("M",10),stats("D",20),stats("P",30),stats("Q",40),stats("X",50),stats("E",0)
    missing:=[]string{"loading"}
    t.Run("cold startup",func(t *testing.T){
        a:=fixture("","","",nil);a.sw.state.started=false
        run(t,a,0,month,"",missing,[]qaFetch{{month,false}})
        if a.migration!=1{t.Errorf("startup migration=%d",a.migration)}
    })
    t.Run("warm exact",func(t *testing.T){run(t,fixture(month,"","",map[string]*qaStats{month:m}),0,month,"",rendered("M"),nil)})
    t.Run("pending different period",func(t *testing.T){run(t,fixture(day,"",month,map[string]*qaStats{month:m}),0,day,"",missing,nil)})
    t.Run("same build uncached period",func(t *testing.T){
        a:=fixture(month,"",month,map[string]*qaStats{month:m});a.sw.picks["usage-period"]=day
        run(t,a,0,day,"",missing,[]qaFetch{{day,false}})
    })
    t.Run("same build cached period",func(t *testing.T){
        a:=fixture(month,"",month,map[string]*qaStats{month:m,day:d});a.sw.picks["usage-period"]=day
        run(t,a,0,day,"",rendered("D"),[]qaFetch{{day,false}})
    })
    t.Run("all to provider pending",func(t *testing.T){
        a:=fixture(month,"",month,map[string]*qaStats{month:m});a.sw.picks["usage-filter"]=bFilter
        run(t,a,0,month,bFilter,missing,[]qaFetch{{usSKey(month,bFilter),false}})
    })
    t.Run("provider A to B cached",func(t *testing.T){
        a:=fixture(month,aFilter,usSKey(month,aFilter),map[string]*qaStats{usSKey(month,aFilter):p,usSKey(month,bFilter):q})
        a.sw.picks["usage-filter"]=bFilter
        run(t,a,0,month,bFilter,rendered("Q"),[]qaFetch{{usSKey(month,bFilter),false}})
    })
    t.Run("previous empty must not imply new empty",func(t *testing.T){
        run(t,fixture(month,model,month,map[string]*qaStats{month:e}),0,month,model,missing,nil)
    })
    t.Run("exact zero remains empty",func(t *testing.T){
        run(t,fixture(month,model,month,map[string]*qaStats{month:m,usSKey(month,model):e}),0,month,model,[]string{"empty","breakdown:E"},nil)
    })
    t.Run("current error without cache",func(t *testing.T){
        a:=fixture(day,"",month,map[string]*qaStats{month:m});a.sw.state.errs[day]=errors.New("selected error")
        run(t,a,0,day,"",[]string{"error:selected error"},nil)
    })
    t.Run("current error with cache",func(t *testing.T){
        a:=fixture(day,"",month,map[string]*qaStats{month:m,day:d});a.sw.state.errs[day]=errors.New("selected error")
        run(t,a,0,day,"",[]string{"error:selected error"},nil)
    })
    t.Run("same key cached refresh",func(t *testing.T){
        a:=fixture(day,"",month,map[string]*qaStats{month:m,day:d});a.sw.state.loading[day]=true
        run(t,a,0,day,"",rendered("D"),nil)
    })
    t.Run("late result for prior period",func(t *testing.T){
        a:=fixture(day,"",month,map[string]*qaStats{})
        run(t,a,0,day,"",missing,nil)
        a.sw.state.stats[month]=m
        run(t,a,0,day,"",missing,nil)
        a.sw.state.stats[day]=d
        run(t,a,0,day,"",rendered("D"),nil)
    })
    t.Run("exact model key and nearby provider",func(t *testing.T){
        run(t,fixture(month,model,usSKey(month,bFilter),map[string]*qaStats{usSKey(month,bFilter):q,usSKey(month,model):x}),0,month,model,rendered("X"),nil)
    })
    t.Run("other key no active fetch",func(t *testing.T){
        run(t,fixture(day,"",month,map[string]*qaStats{month:m}),0,day,"",missing,nil)
    })
    t.Run("same build selected error",func(t *testing.T){
        a:=fixture(month,"",month,map[string]*qaStats{month:m});a.sw.state.errs[day]=errors.New("day only")
        a.sw.picks["usage-period"]=day
        run(t,a,0,day,"",[]string{"error:day only"},[]qaFetch{{day,false}})
    })
    t.Run("simultaneous filter and period callbacks",func(t *testing.T){
        a:=fixture(month,"",month,map[string]*qaStats{month:m,usSKey(month,bFilter):q,usSKey(day,bFilter):x})
        a.sw.picks["usage-period"]=day;a.sw.picks["usage-filter"]=bFilter
        run(t,a,0,day,bFilter,rendered("X"),[]qaFetch{{usSKey(month,bFilter),false},{usSKey(day,bFilter),false}})
    })
    t.Run("shortcut same key request order",func(t *testing.T){
        a:=fixture(month,"",month,map[string]*qaStats{month:m,day:d})
        run(t,a,qaKey1,day,"",rendered("D"),[]qaFetch{{day,false}})
    })
    t.Run("other scope error never shown",func(t *testing.T){
        a:=fixture(day,"",month,map[string]*qaStats{month:m});a.sw.state.errs[month]=errors.New("prior error")
        run(t,a,0,day,"",missing,nil)
    })
}
'''

with tempfile.TemporaryDirectory(prefix="tori-usage-scope-") as work:
    scratch = pathlib.Path(work)
    (scratch / "tmp").mkdir()
    (scratch / "usage_scope_test.go").write_text(
        stub + "\nconst usSPeriodW=" + period_w[1] + "\n" + periods[0] + "\n" + actual + "\n" + tests
    )
    env = {
        "HOME": work, "TMPDIR": str(scratch / "tmp"), "PATH": "/nonexistent",
        "GO111MODULE": "off", "GOTOOLCHAIN": "local", "GOENV": "off", "GOWORK": "off",
        "GOPROXY": "off", "GOSUMDB": "off", "CGO_ENABLED": "0",
        "GOCACHE": os.environ["GOCACHE"], "GOMAXPROCS": "2",
    }
    subprocess.run([go, "test", "-count=1", "-v", "usage_scope_test.go"], cwd=work, env=env, check=True)
