# Source-extracted synthetic scope regression. Never run native UI or a provider.
import sys,re,pathlib,tempfile,os,subprocess
root=pathlib.Path(sys.argv[1]); go=sys.argv[2]
d=root/'desktop-native/internal/app'
sources={p.name:p.read_text() for p in d.glob('*.go') if not p.name.endswith('_test.go')}
q=sources['quota_glance.go']
source='\n'.join(sources.values())

def fn(name):
    m=re.search(r'^func (?:\([^\n]*\) )?'+re.escape(name)+r'\([^\n]*\n[\s\S]*?^}',source,re.M)
    assert m,name
    return m[0]
def decl(name):
    m=re.search(r'^type '+name+r' struct \{\n[\s\S]*?^}',source,re.M)
    assert m,name
    return m[0]
names=['quotaKiroTerminalCount','quotaKiroSelected','quotaPanelAvailable','quotaCanFetch','quotaHere','quotaOf','quotaForHost','quotaDisconnect','quotaComplete','cachedAt']
parts=[decl('quotaFrom')]+[fn(n) for n in names]
actual='\n\n'.join(parts)
subs={
 'herdr.LocalHostID':'qaLocalHostID', 'herdr.TunnelReady':'qaTunnelReady',
 'herdr.State':'qaState','herdr.Pane':'qaPane','herdr.Workspace':'qaWorkspace','herdr.Store':'qaStore','herdr.Host':'qaHost',
 'api.QuotaAccount':'qaQuotaAccount','api.QuotaReply':'qaQuotaReply','api.Client':'qaClient',
 'api.QuotaPath':'qaQuotaPath','api.BrOaMissing':'qaBrOaMissing',
}
for a,b in subs.items():actual=actual.replace(a,b)

stub=r'''package fixture
import (
    "context"
    "encoding/json"
    "net/http"
    "reflect"
    "strings"
    "slices"
    "testing"
    "time"
)
const qaLocalHostID="local"
const qaTunnelReady="ready"
const featQuota="quota"
const quotaEvery=time.Minute
type quotaError string
func (e quotaError) Error()string{return string(e)}
const errQuotaStatus=quotaError("quotas: not answered")
type qaPane struct{ID,WorkspaceID,Agent,SessionAgent,Title string; Sleeping bool; Disconnected *int}
type qaWorkspace struct{ID,Machine string; Also []string}
type qaSnapshot struct{Panes []qaPane; Workspaces []qaWorkspace}
func(s qaSnapshot) FindWorkspace(id string)*qaWorkspace{
    for i:=range s.Workspaces{w:=&s.Workspaces[i];if w.ID==id||slices.Contains(w.Also,id){return w}}
    return nil
}
type qaState struct{Connected,Live bool;Snapshot qaSnapshot}
type qaTunnelStatus struct{State string; Repair bool}
type qaHost struct{ID,Label string;Remote bool;Status *qaTunnelStatus}
type qaHostsState struct{Selected string;Ready bool;Hosts []qaHost}
type qaRegistry struct{state qaHostsState;stores map[string]*qaStore}
func(r *qaRegistry) State()qaHostsState{return r.state}
func(r *qaRegistry) Running(id string)*qaStore{return r.stores[id]}
type qaStore struct{Backend *qaBackend;state qaState}
func(s *qaStore) State()qaState{return s.state}
type hdsSel struct{Reg *qaRegistry;Hosts qaHostsState;Host *qaHost;Store *qaStore;State qaState;Pane *qaPane}
type qaResponse struct{Status int;OK bool;Raw []byte}
type qaBackend struct{HostID string;status,calls int;method,path string;body []byte}
func(b *qaBackend) Request(_ context.Context, method,path string,_,_ any)(qaResponse,error){
    b.calls++;b.method=method;b.path=path
    return qaResponse{Status:b.status,OK:b.status>=200&&b.status<300,Raw:b.body},nil
}
type qaQuotaAccount struct{ID,Provider string}
type qaQuotaReply struct{Accounts []qaQuotaAccount;Pending bool}
type qaClient struct{calls int;status int}
func(c *qaClient) Quotas(_ context.Context,_ bool)(qaQuotaReply,error){c.calls++;if c.status==404||c.status==403{return qaQuotaReply{},errQuotaStatus};return qaQuotaReply{Accounts:[]qaQuotaAccount{{ID:"local-private"}}},nil}
func qaBrOaMissing(err error)bool{return err==errQuotaStatus}
func qaQuotaPath(refresh bool)(string,string){if refresh{return "POST","/api/quotas/refresh"};return "GET","/api/quotas"}
type quotaGlance struct{from map[string]*quotaFrom}
type qaSidebar struct{quota quotaGlance}
type App struct{client *qaClient; sb qaSidebar; disabled bool; hostAsked []string}
func(a *App) featOn(id string)bool{return !a.disabled}
func(a *App) quotaBy(host string,makeAsk func()func(context.Context,bool)(qaQuotaReply,bool,error))*quotaFrom{
    if a.disabled{return nil}
    a.hostAsked=append(a.hostAsked,host)
    f:=a.quotaForHost(host)
    f.ask=makeAsk()
    if f.ask==nil{return nil}
    f.disconnected=false
    return f
}
'''

tests=r'''
func liveState()qaState{
    return qaState{Connected:true,Live:true,Snapshot:qaSnapshot{
        Workspaces:[]qaWorkspace{{ID:"hc:ws"},{ID:"hc:nested",Machine:"another-device"}},
        Panes:[]qaPane{{ID:"hc:p",WorkspaceID:"hc:ws",Agent:"kiro"}},
    }}
}
func TestTerminalTrustAndScope(t *testing.T){
    for _,tc:=range []struct{name,host,backend string;mut func(*qaState);want int}{
        {"remote own live","paired-a","paired-a",nil,1},
        {"local own live","local","local",nil,1},
        {"not connected","paired-a","paired-a",func(s *qaState){s.Connected=false},0},
        {"not live","paired-a","paired-a",func(s *qaState){s.Live=false},0},
        {"missing host","","paired-a",nil,0},
        {"wrong backend","paired-a","paired-b",nil,0},
        {"empty backend","paired-a","",nil,0},
        {"sleeping","paired-a","paired-a",func(s *qaState){s.Snapshot.Panes[0].Sleeping=true},0},
        {"disconnected shell","paired-a","paired-a",func(s *qaState){s.Snapshot.Panes[0].Disconnected=new(int)},0},
        {"session only","paired-a","paired-a",func(s *qaState){p:=&s.Snapshot.Panes[0];p.Agent="";p.SessionAgent="kiro"},0},
        {"title only","paired-a","paired-a",func(s *qaState){p:=&s.Snapshot.Panes[0];p.Agent="shell";p.Title="kiro"},0},
        {"other agent","paired-a","paired-a",func(s *qaState){s.Snapshot.Panes[0].Agent="codex"},0},
        {"case near miss","paired-a","paired-a",func(s *qaState){s.Snapshot.Panes[0].Agent="Kiro"},0},
        {"workspace on third computer","paired-a","paired-a",func(s *qaState){s.Snapshot.Panes[0].WorkspaceID="hc:nested"},0},
        {"missing workspace","paired-a","paired-a",func(s *qaState){s.Snapshot.Panes[0].WorkspaceID="missing"},0},
        {"empty workspace","paired-a","paired-a",func(s *qaState){s.Snapshot.Panes[0].WorkspaceID=""},0},
        {"no panes","paired-a","paired-a",func(s *qaState){s.Snapshot.Panes=nil},0},
        {"empty pane ID","paired-a","paired-a",func(s *qaState){s.Snapshot.Panes[0].ID=""},0},
        {"empty hc ID","paired-a","paired-a",func(s *qaState){s.Snapshot.Panes[0].ID="hc:"},0},
        {"slash-bearing ID","paired-a","paired-a",func(s *qaState){s.Snapshot.Panes[0].ID="hc:other/p"},0},
        {"whitespace ID","paired-a","paired-a",func(s *qaState){s.Snapshot.Panes[0].ID="hc: bad "},0},
        {"non-hc ID","paired-a","paired-a",func(s *qaState){s.Snapshot.Panes[0].ID="p"},0},
        {"duplicate pane","paired-a","paired-a",func(s *qaState){s.Snapshot.Panes=append(s.Snapshot.Panes,s.Snapshot.Panes[0])},1},
        {"conflicting duplicate pane","paired-a","paired-a",func(s *qaState){o:=s.Snapshot.Panes[0];o.Agent="codex";s.Snapshot.Panes=append(s.Snapshot.Panes,o)},0},
        {"duplicate workspace ambiguous","paired-a","paired-a",func(s *qaState){s.Snapshot.Workspaces=append(s.Snapshot.Workspaces,qaWorkspace{ID:"hc:ws"})},0},
        {"workspace alias","paired-a","paired-a",func(s *qaState){s.Snapshot.Workspaces[0].Also=[]string{"hc:alias"};s.Snapshot.Panes[0].WorkspaceID="hc:alias"},0},
        {"mixed valid+remote","paired-a","paired-a",func(s *qaState){s.Snapshot.Panes=append(s.Snapshot.Panes,qaPane{ID:"hc:p2",WorkspaceID:"hc:nested",Agent:"kiro"})},1},
        {"two valid terminals","paired-a","paired-a",func(s *qaState){s.Snapshot.Panes=append(s.Snapshot.Panes,qaPane{ID:"hc:p2",WorkspaceID:"hc:ws",Agent:"kiro"})},2},
    }{
        t.Run(tc.name,func(t *testing.T){s:=liveState();if tc.mut!=nil{tc.mut(&s)};if got:=quotaKiroTerminalCount(tc.host,tc.backend,s);got!=tc.want{t.Fatalf("count %d want %d",got,tc.want)}})
    }
}
func validSel()hdsSel{
    st:=&qaStore{Backend:&qaBackend{HostID:"paired-a",status:200},state:liveState()}
    host:=&qaHost{ID:"paired-a",Label:"MacBook",Remote:true}
    hs:=qaHostsState{Selected:"paired-a",Ready:true,Hosts:[]qaHost{*host}}
    reg:=&qaRegistry{state:hs,stores:map[string]*qaStore{"paired-a":st}}
    return hdsSel{Reg:reg,Hosts:hs,Host:host,Store:st,State:st.state}
}
func TestSelectedActualStore(t *testing.T){
    for _,tc:=range []struct{name string;mut func(*hdsSel);want int}{
        {"valid",nil,1},
        {"no registry",func(s *hdsSel){s.Reg=nil},0},
        {"no host",func(s *hdsSel){s.Host=nil},0},
        {"no store",func(s *hdsSel){s.Store=nil},0},
        {"no backend",func(s *hdsSel){s.Store.Backend=nil},0},
        {"other backend",func(s *hdsSel){s.Store.Backend.HostID="paired-b"},0},
        {"registry selection changed",func(s *hdsSel){s.Reg.state.Selected="paired-b"},0},
        {"registry detached",func(s *hdsSel){s.Reg.stores=nil},0},
        {"registry host removed",func(s *hdsSel){s.Reg.state.Hosts=nil},0},
        {"host type changed",func(s *hdsSel){s.Reg.state.Hosts[0].Remote=false},0},
        {"tunnel ready",func(s *hdsSel){s.Reg.state.Hosts[0].Status=&qaTunnelStatus{State:qaTunnelReady}},1},
        {"tunnel closed",func(s *hdsSel){s.Reg.state.Hosts[0].Status=&qaTunnelStatus{State:"closed"}},0},
        {"tunnel repair",func(s *hdsSel){s.Reg.state.Hosts[0].Status=&qaTunnelStatus{State:qaTunnelReady,Repair:true}},0},
        {"replaced store",func(s *hdsSel){s.Reg.stores["paired-a"]=&qaStore{Backend:&qaBackend{HostID:"paired-a"},state:liveState()}},0},
        {"actual store stale",func(s *hdsSel){s.Store.state.Live=false},0},
        {"actual store disconnected",func(s *hdsSel){s.Store.state.Connected=false},0},
        {"held pane only",func(s *hdsSel){p:=s.Store.state.Snapshot.Panes[0];s.Pane=&p;s.Store.state.Snapshot.Panes=nil},0},
        {"selected stale snapshot ignored",func(s *hdsSel){s.State=qaState{}},1},
    }{
        t.Run(tc.name,func(t *testing.T){s:=validSel();if tc.mut!=nil{tc.mut(&s)};if got:=quotaKiroSelected(s);got!=tc.want{t.Fatalf("count %d want %d",got,tc.want)}})
    }
}
func TestRemoteUnsupportedNoFallback(t *testing.T){
    for _,status:=range []int{403,404}{
        s:=validSel();s.Store.Backend.status=status
        a:=&App{client:&qaClient{}}
        f:=a.quotaOf(s)
        if f==nil{t.Fatal("remote frame lost")}
        if len(a.hostAsked)!=1||a.hostAsked[0]!="paired-a"||a.client.calls!=0{t.Fatalf("wrong host fallback: %+v",a)}
        f.accounts=[]qaQuotaAccount{{ID:"older-remote"}}
        f.lastOK=time.Date(2026,12,30,0,0,0,0,time.UTC)
        r,off,err:=f.ask(context.Background(),false)
        if !off||err==nil||s.Store.Backend.calls!=1||s.Store.Backend.method!="GET"||s.Store.Backend.path!="/api/quotas"||a.client.calls!=0{t.Fatalf("status %d did not map to unsupported remote correctly",status)}
        f.quotaComplete(r,off,err,time.Date(2026,12,31,0,0,0,0,time.UTC),f.generation)
        if !f.off||!f.quotaPanelAvailable()||f.quotaCanFetch()||len(f.accounts)>0||!f.lastOK.IsZero()||f.kiroReported!=1{t.Fatalf("remote %d not status only or allowed refresh: %+v",status,f)}
    }
}
func TestFirstEmptyDenialRequestsRedraw(t *testing.T){
    f:=&quotaFrom{remote:true}
    if !f.quotaComplete(qaQuotaReply{},true,errQuotaStatus,time.Now(),f.generation){t.Fatal("first empty unsupported response failed to trigger redraw")}
    if !f.off||!f.quotaPanelAvailable()||f.quotaCanFetch(){t.Fatal("wrong state after unsupported response")}
}
func TestLocalLegacyOffHidden(t *testing.T){
    a:=&App{client:&qaClient{status:404}}
    f:=a.quotaHere()
    r,off,err:=f.ask(context.Background(),false)
    f.quotaComplete(r,off,err,time.Time{},f.generation)
    if !f.off||f.quotaPanelAvailable()||f.quotaCanFetch()||a.client.calls!=1{t.Fatalf("local legacy off behavior changed: %+v",f)}
}
func TestRefreshGuardNormalAndUnavailable(t *testing.T){
    f:=&quotaFrom{ask:func(context.Context,bool)(qaQuotaReply,bool,error){return qaQuotaReply{},false,nil}}
    if !f.quotaPanelAvailable()||!f.quotaCanFetch(){t.Fatal("normal connected usage disabled")}
    for _,edit:=range []func(*quotaFrom){
        func(f *quotaFrom){f.busy=true},
        func(f *quotaFrom){f.disconnected=true},
        func(f *quotaFrom){f.ask=nil},
        func(f *quotaFrom){f.off=true},
    }{g:=*f;edit(&g);if g.quotaCanFetch(){t.Fatalf("unsafe refresh allowed: %+v",g)}}
    var absent *quotaFrom
    if absent.quotaPanelAvailable()||absent.quotaCanFetch(){t.Fatal("nil state visible/fetchable")}
}
func TestUnknownSelectedHostNeverFallsBack(t *testing.T){
    s:=validSel();s.Host=nil
    a:=&App{client:&qaClient{}}
    if f:=a.quotaOf(s);f!=nil||len(a.hostAsked)!=0||a.client.calls!=0{t.Fatalf("unknown selected host used local quota: %+v",f)}
}
func TestDisconnectClearsKiroAndRejectsLateReply(t *testing.T){
    s:=validSel();a:=&App{client:&qaClient{}};f:=a.quotaOf(s);generation:=f.generation
    if f.kiroReported!=1{t.Fatal("live report absent")}
    f.quotaDisconnect()
    if f.kiroReported!=0||f.quotaCanFetch()||f.generation==generation{t.Fatal("stale observation or fetch retained")}
    f.quotaComplete(qaQuotaReply{Accounts:[]qaQuotaAccount{{ID:"late"}}},false,nil,time.Now(),generation)
    if f.kiroReported!=0||len(f.accounts)!=0||!f.disconnected{t.Fatal("late response revived disconnected status")}
}
func TestInvalidRemoteStoreNeverFallsBack(t *testing.T){
    for _,edit:=range []func(*hdsSel){
        func(s *hdsSel){s.Store=nil},
        func(s *hdsSel){s.Store.Backend=nil},
        func(s *hdsSel){s.Store.Backend.HostID="paired-b"},
        func(s *hdsSel){s.Store.state.Connected=false},
    }{
        s:=validSel();edit(&s)
        a:=&App{client:&qaClient{}}
        f:=a.quotaOf(s)
        if f!=nil && (!f.disconnected||f.quotaCanFetch()||f.kiroReported!=0) || len(a.hostAsked)!=0 || a.client.calls!=0 {t.Fatalf("invalid remote fell back or enabled refresh: %+v %+v",f,a)}
    }
}
'''

# When candidate implementation lacks a stdlib dependency, avoid unused Go imports
# in fixture only; never change extracted body.
stub+='\nvar _ = strings.HasPrefix\nvar _ = http.StatusForbidden\nvar _ = json.Unmarshal\nvar _ = reflect.DeepEqual\n'
with tempfile.TemporaryDirectory(prefix='tori-kiro-qa-') as p:
    p=pathlib.Path(p)
    (p/'go.mod').write_text('module fixture\n\ngo 1.20\n')
    (p/'fixture_test.go').write_text(stub+'\n'+actual+'\n'+tests)
    (p/'tmp').mkdir()
    env=dict(HOME=str(p),TMPDIR=str(p/'tmp'),GOCACHE=os.environ.get('GOCACHE',str(p/'cache')),GOTOOLCHAIN='local',GOENV='off',GOPROXY='off',CGO_ENABLED='0',GOSUMDB='off',PATH='/nonexistent',GOMAXPROCS='2')
    status=subprocess.call([go,'test','-v','./...'],cwd=p,env=env)
    if status:sys.exit(status)

fetch=fn('quotaFetch')
panel=fn('quotaPanel')
marks=fn('quotaMarks')
assert 'quotaCanFetch()' in fetch,'actual refresh guard not linked'
assert 'quotaCanFetch()' in panel,'actual button disablement not linked'
assert 'quotaPanelAvailable()' in marks,'actual status-only panel visibility not linked'
assert 'f.kiroReported = quotaKiroSelected(sel)' in fn('quotaOf'),'selected terminal helper not linked to quota view'
assert 'pairedUnavailable' in panel and 'list = nil' in marks,'unsupported remote must render status and no usage rows'
assert 'kiroTerminalReported' in panel and 'f.kiroReported > 0' in panel,'reported terminal status not connected to panel'
print('PASS: source linkage; native UI rendering intentionally not executed.')
