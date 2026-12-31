# Source-extracted synthetic guard fixture. Never start the native app or any provider.
import sys, re, tempfile, pathlib, subprocess, os
root = pathlib.Path(sys.argv[1])
go = sys.argv[2]
base = root / 'desktop-native/internal/app'
wt = (base / 'hds_worktree.go').read_text()
accounts = (base / 'hds_accounts.go').read_text()
composer = (base / 'hdc_composer.go').read_text()

def fn(src, name):
    m = re.search(r'^func (?:\([^\n]*\) )?' + re.escape(name) + r'\([^\n]*\n[\s\S]*?^}', src, re.M)
    assert m, name
    return m[0]

candidate = 'func (a *App) hdsCreatePrepared(' in wt
create = fn(wt, 'hdsCreate')
if candidate:
    parts = [create, fn(wt, 'hdsCreatePrepared'), fn(wt + '\n' + accounts, 'hdsRejectAccount'),
             fn(wt + '\n' + accounts, 'accountPickerAvailable'), fn(wt + '\n' + accounts, 'hdsAccountSelectionMade')]
    adapter = '''
func qaSubmit(a *App, cr *hdsCreating, sel hdsSel) bool { return a.hdsLazySubmit(cr, sel) }
func qaPicker(cr *hdsCreating) bool { return cr.accountPickerAvailable() }
func qaPick(cr *hdsCreating, id string) { cr.account=id; cr.accountManualPaused=""; cr.hdsAccountSelectionMade() }
'''
else:
    # The baseline hdsCreate validates AFTER staging. Retain its exact
    # guard and replace only the real launch body with capture.
    create = create.split('\n\ts := &a.hds')[0] + '\n\ta.hdsCreateResolved(cr, worktree, resolvedAccount)\n}'
    parts = [create]
    adapter = '''
func qaSubmit(a *App, cr *hdsCreating, sel hdsSel) bool { before:=len(a.sent); a.hdsLazySubmit(cr, sel); return len(a.sent)>before }
func qaPicker(cr *hdsCreating) bool { return cr.pending=="" }
func qaPick(cr *hdsCreating, id string) { cr.account=id; cr.accountManualPaused=""; cr.err="" }
'''

parts += [fn(wt, 'hdsLazySubmit'), fn(composer, 'canSend'), fn(composer, 'hdcJoinMessage'),
          fn(accounts, 'hdsAccountStartAllowed'), fn(accounts, 'hdsAccountChoiceAllowed')]
if candidate and 'func hdsLaunchMatchesAccount(' in wt:
    parts.append(fn(wt, 'hdsLaunchMatchesAccount'))
actual = '\n\n'.join(parts).replace('herdr.ChatItem', 'qaChatItem').replace('herdr.KindUser', 'qaKindUser').replace('i18n.T', 'qaT')

stub = r'''package qa
import (
    "testing"
    "strings"
    "time"
)
const qaKindUser=1
const toastError=1
func qaT(key, fallback string, rest ...any) string {return fallback}
type qaChatItem struct {ID string; Kind int; Text string; Time time.Time}
type hdcAtt struct{id,path string}
type hdcDraft struct{text string; atts []*hdcAtt; caret int; err string; sending, focus bool; quote *int}
type qaWorkspace struct{ID,Machine string}
type qaSnapshot struct{w *qaWorkspace}
func(s qaSnapshot) FindWorkspace(id string)*qaWorkspace{return s.w}
type qaState struct{Snapshot qaSnapshot}
type hdsSel struct{State qaState}
type qaPop struct{open bool}
type qaLaunch struct{mpop,epop qaPop}
type hdsCreating struct{
    busy,worktree,lazy,accountRejected,pinBottom bool
    pending,pendingTyped,err,account,accountManualPaused string
    pendingAtts []*hdcAtt
    pendingItem qaChatItem
    draft *hdcDraft
    ws qaWorkspace
    launch *qaLaunch
    accountPop qaPop
    attempt int
}
type sentRecord struct{msg,account string; worktree bool}
type App struct{resolves,toasts int; sent []sentRecord; found,paused,known,stale,same bool}
func(a *App) showToast(s string){a.toasts++}
func(a *App) pushToast(level int,s,x string){a.toasts++}
func(a *App) hdsResolveAccount(cr *hdsCreating)(string,bool){
    a.resolves++
    id:=cr.account
    scope:="local\x00codex\x00"+id
    resolved:=""
    if hdsAccountChoiceAllowed(id,scope,cr.accountManualPaused,a.same,a.known,a.stale,a.found&&cr.ws.Machine=="",a.paused){resolved=id}
    return resolved,hdsAccountStartAllowed(id,resolved,cr.accountManualPaused,a.known,a.stale)
}
func(a *App) hdsCreateResolved(cr *hdsCreating, wt bool, id string){
    a.sent=append(a.sent,sentRecord{cr.pending,id,wt})
    cr.busy=true
    cr.attempt++
    cr.err=""
    if cr.draft!=nil {cr.draft.sending=true}
}
'''

tests = r'''
func scenario(text string)(*App,*hdsCreating,*hdcAtt){
    att:=&hdcAtt{"f1","/fixture/path with space.png"}
    a:=&App{known:true,same:true}
    cr:=&hdsCreating{
        lazy:true,worktree:true,account:"removed",ws:qaWorkspace{ID:"original"},
        draft:&hdcDraft{text:text,atts:[]*hdcAtt{att},caret:3,err:"prior draft note"},
        launch:&qaLaunch{qaPop{true},qaPop{true}},
    }
    return a,cr,att
}
func assertDraft(t *testing.T,d *hdcDraft,text string,att *hdcAtt){
    t.Helper()
    if d.text!=text||len(d.atts)!=1||d.atts[0]!=att||d.caret!=3||d.err!="prior draft note"||d.sending{t.Fatalf("draft differs: %+v",d)}
}
func TestInvalidInitial(t *testing.T){
    for _,text:=range []string{"  original text  ",""}{
        label:="text+attachment";if text==""{label="attachment only"}
        t.Run(label,func(t *testing.T){
            a,cr,att:=scenario(text)
            want:=hdcJoinMessage(cr.draft.atts,text)
            accepted:=qaSubmit(a,cr,hdsSel{})
            assertDraft(t,cr.draft,text,att)
            if accepted||cr.pending!=""||cr.pendingTyped!=""||len(cr.pendingAtts)!=0||cr.pendingItem!=(qaChatItem{})||cr.busy||cr.attempt!=0||len(a.sent)!=0||a.resolves!=1||a.toasts!=1||!cr.accountRejected||!qaPicker(cr)||cr.err==""{
                t.Fatalf("rejected preflight staged/started, hid picker, or skipped guard: %+v %+v",cr,a)
            }
            qaPick(cr,"replacement")
            a.found=true
            if cr.err!=""||cr.accountRejected{t.Fatalf("initial selection not cleared: %+v",cr)}
            accepted=qaSubmit(a,cr,hdsSel{})
            if !accepted||len(a.sent)!=1||a.sent[0]!=(sentRecord{want,"replacement",true})||a.resolves!=2||cr.pendingTyped!=text||len(cr.pendingAtts)!=1||cr.pendingAtts[0]!=att||cr.draft.text!=""||len(cr.draft.atts)!=0{
                t.Fatalf("replacement send mismatch: %+v %+v",cr,a)
            }
            if qaSubmit(a,cr,hdsSel{})||len(a.sent)!=1||a.resolves!=2{t.Fatal("duplicate normal submission")}
        })
    }
}
func TestInvalidRetryWithSecondDraft(t *testing.T){
    for _,secondText:=range []string{"second",""}{
        t.Run("second:"+secondText,func(t *testing.T){
            a,cr,first:=scenario("first")
            a.found=true
            if !qaSubmit(a,cr,hdsSel{}){t.Fatal("initial valid dispatch not accepted")}
            old:=cr.pending
            item:=cr.pendingItem
            cr.busy=false
            cr.draft.sending=false
            second:=&hdcAtt{"f2","/fixture/next.png"}
            cr.draft.text=secondText
            cr.draft.atts=[]*hdcAtt{second}
            cr.draft.caret=3
            cr.draft.err="prior draft note"
            cr.err="initial dispatch failed"
            a.found=false
            a.hdsCreate(cr,true)
            assertDraft(t,cr.draft,secondText,second)
            if len(a.sent)!=1||cr.pending!=old||cr.pendingItem!=item||cr.pendingTyped!="first"||len(cr.pendingAtts)!=1||cr.pendingAtts[0]!=first||cr.busy||a.resolves!=2||cr.err==""||!cr.accountRejected||!qaPicker(cr){
                t.Fatalf("retry lost queues, hid picker or launched: %+v %+v",cr,a)
            }
            qaPick(cr,"replacement")
            a.found=true
            if cr.err==""{t.Fatal("replacement cleared retry card")}
            if qaSubmit(a,cr,hdsSel{}){t.Fatal("ordinary composer accepted while pending")}
            assertDraft(t,cr.draft,secondText,second)
            if len(a.sent)!=1||cr.pending!=old||a.resolves!=2{
                t.Fatalf("composer replaced pending: %+v %+v",cr,a)
            }
            a.hdsCreate(cr,true)
            if cr.draft.text!=secondText||len(cr.draft.atts)!=1||cr.draft.atts[0]!=second||cr.draft.caret!=3||cr.draft.err!="prior draft note"{t.Fatal("retry damaged second draft")}
            if len(a.sent)!=2||a.sent[1]!=(sentRecord{old,"replacement",true})||cr.pendingItem!=item||a.resolves!=3{
                t.Fatalf("retry did not send captured pending once: %+v %+v",cr,a)
            }
            a.hdsCreate(cr,true)
            if len(a.sent)!=2||a.resolves!=3{t.Fatal("busy retry dispatched twice")}
        })
    }
}
func TestExplicitPausedManual(t *testing.T){
    for _,tc:=range []struct{same,found,stale,allowed bool}{
        {true,true,false,true},{false,true,false,false},{true,false,false,false},{true,true,true,false},
    }{
        a,cr,att:=scenario("paused text")
        cr.account="paused"
        cr.accountManualPaused="local\x00codex\x00paused"
        a.found=tc.found
        a.paused=true
        a.same=tc.same
        a.stale=tc.stale
        accepted:=qaSubmit(a,cr,hdsSel{})
        if tc.allowed {
            if !accepted||len(a.sent)!=1||a.sent[0].account!="paused"||a.resolves!=1{t.Fatalf("authorized explicit pause rejected: %+v",a)}
        }else{
            assertDraft(t,cr.draft,"paused text",att)
            if accepted||len(a.sent)!=0||cr.pending!=""{t.Fatal("invalid manual paused grant")}
        }
    }
}
func TestBusyAttachmentOnly(t *testing.T){
    a,cr,att:=scenario("")
    cr.busy=true
    if qaSubmit(a,cr,hdsSel{}){t.Fatal("busy submit accepted")}
    assertDraft(t,cr.draft,"",att)
    if len(a.sent)!=0||a.resolves!=0||cr.pending!=""{t.Fatal("busy attachment-only staged or dispatched")}
}
func TestWorkspaceRefreshBeforeResolution(t *testing.T){
    a,cr,att:=scenario("still editable")
    a.found=true
    cr.account="registered"
    sel:=hdsSel{qaState{qaSnapshot{&qaWorkspace{ID:"original",Machine:"remote"}}}}
    if qaSubmit(a,cr,sel){t.Fatal("local ID accepted with updated remote workspace")}
    assertDraft(t,cr.draft,"still editable",att)
    if len(a.sent)!=0||a.resolves!=1||cr.pending!=""||cr.ws.Machine!="remote"{t.Fatal("workspace refresh or account validation order incorrect")}
}
func TestUploadingAttachment(t *testing.T){
    a,cr,att:=scenario("wait")
    att.path=""
    if qaSubmit(a,cr,hdsSel{}){t.Fatal("uploading attachment accepted")}
    assertDraft(t,cr.draft,"wait",att)
    if len(a.sent)!=0||a.resolves!=0||cr.pending!=""{t.Fatal("uploading draft staged or dispatched")}
}
'''

if candidate and 'func hdsLaunchMatchesAccount(' in wt:
    tests += r"""
func TestCatalogAccountAffinity(t *testing.T) {
    for _,c:=range []struct{agent,previous,resolved string;want bool}{
        {"codex","a1","a1",true},{"codex","a1","a2",false},{"codex","a1","",false},
        {"codex","","a2",false},{"codex","","",true},{"claude","a1","a2",true},
    } {if got:=hdsLaunchMatchesAccount(c.agent,c.previous,c.resolved);got!=c.want{t.Fatalf("%+v got %v",c,got)}}
}
"""
    resolved=fn(wt,'hdsCreateResolved')
    assert 'hdsLaunchMatchesAccount(string(cr.agent), launch.account, resolvedAccount)' in resolved
    assert 'Account: resolvedAccount, Launch: launch.Args()' in resolved

with tempfile.TemporaryDirectory(prefix='tori-qa-') as p:
    p = pathlib.Path(p)
    (p / 'tmp').mkdir()
    (p / 'qa_test.go').write_text(stub+'\n'+adapter+'\n'+actual+'\n'+tests)
    env = dict(HOME=str(p), TMPDIR=str(p/'tmp'), GOCACHE=os.environ.get('GOCACHE', str(p/'cache')), GOTOOLCHAIN='local', GOENV='off', GOPROXY='off', CGO_ENABLED='0', GOSUMDB='off', PATH='/nonexistent')
    status = subprocess.call([go,'test','-count=10','-v','qa_test.go'], cwd=p, env=env)
    if status:
        sys.exit(status)
if candidate:
    ui = fn(wt, 'hdsLazyComposer')
    assert 'accountPickerAvailable()' in ui and 'hdsAccountChip(' in ui, 'picker helper not tied to actual composer'
    assert 'hdsAccountSelectionMade()' in fn(accounts, 'hdsAccountChip'), 'selection transition not tied to picker'
    assert re.search(r'if\s+a\.hdsLazySubmit\(|(?:accepted|sent|ok)\s*:=\s*a\.hdsLazySubmit\(', ui), 'composer must use accepted submit (attachment-only failure must not collapse)'
    print('PASS: UI source links to picker and selection transition; submit controls use actual acceptance. Native UI rendering not tested.')
