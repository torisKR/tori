package app

import (
	"bytes"
	"context"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"log"
	"math"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/yetone/alma/desktop-native/internal/api"
	"github.com/yetone/alma/desktop-native/internal/i18n"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

// A bot's own picture (Discord: kazu, aike888): its avatar is a face token
// with the picture's id after it, "f:cloud:happy:<id>". The face is what an
// app from before pictures draws, and what stands in when the picture can't
// be had. An id names a picture's content (server-go bots/picture.go), so
// one store serves every window and every computer.

const (
	botPicSize  = 320
	botPicLimit = 4 << 20
	botPicAgain = time.Minute // a picture that didn't come is asked for again

	// A large roster must not launch a GET/decode for every picture at once.
	botPicParallel    = 4
	botPicDirectLimit = 32  // visible demands queued ahead of the roster
	botPicRetryLimit  = 256 // recent retry stamps, not a history of every avatar
)

var botPicID = regexp.MustCompile(`^[0-9a-f]{32}$`)

var botPics struct {
	sync.Mutex
	img     map[string]ui.ImageSource
	loading map[string]int
}

// botPicture is picture id, and whether it is on its way.
func botPicture(id string) (img ui.ImageSource, coming bool) {
	botPics.Lock()
	defer botPics.Unlock()
	return botPics.img[id], botPics.loading[id] > 0
}

func botPictureKeep(id string, img ui.ImageSource) {
	botPics.Lock()
	defer botPics.Unlock()
	if botPics.img == nil {
		botPics.img = map[string]ui.ImageSource{}
	}
	botPics.img[id] = img
}

func botPictureLoading(id string, by int) {
	botPics.Lock()
	defer botPics.Unlock()
	n := botPics.loading[id] + by
	if n <= 0 {
		delete(botPics.loading, id)
		return
	}
	if botPics.loading == nil {
		botPics.loading = map[string]int{}
	}
	botPics.loading[id] = n
}

// All admission state stays on the App's UI thread. The roster cursor keeps
// only a reference to the last accepted roster, not a waiter or copied ID
// for each picture. Direct demand comes from rendered chat/avatar views.
type botPicFetchState struct {
	scope                       roomReadScope
	active                      map[*botPicRead]struct{}
	direct                      []string
	roster                      []api.BotProfile
	rosterNext, rosterRemaining int
	preferRoster                bool
	retryBlockedUntil           time.Time
}

type botPicRead struct {
	id          string
	scope       roomReadScope
	cancel      context.CancelFunc
	stopLoading func() bool
	releaseOnce sync.Once
}

// releaseLoading is also used by context cancellation, since a closed window
// can discard the UI callback. It must not decrement another read's count.
func (r *botPicRead) releaseLoading() {
	r.releaseOnce.Do(func() { botPictureLoading(r.id, -1) })
}

// Retire queued work immediately on a source change. A canceled read still
// owns an active slot until its worker (including decode) has returned to
// the UI; replacement requests cannot temporarily exceed the same cap.
func (a *App) botPicInvalidate() {
	p := &a.bots.picFetch
	for r := range p.active {
		r.cancel()
		r.releaseLoading()
	}
	p.scope = roomReadScope{}
	clear(p.direct)
	p.direct = p.direct[:0]
	p.roster = nil
	p.rosterNext, p.rosterRemaining = 0, 0
	p.preferRoster = false
	p.retryBlockedUntil = time.Time{}
	a.bots.picAsked = nil
}

// The same transport may already have a new session before the UI has
// accepted its connection callback. Do not launch reads in that gap.
func (a *App) botPicPrepare() bool {
	scope := a.botsRoomScope()
	if a.bots.picFetch.scope != scope {
		a.botPicInvalidate()
		a.bots.picFetch.scope = scope
	}
	return scope.client != nil && a.ctx != nil && a.ctx.Err() == nil &&
		scope.session == a.bots.roomSession
}

type botPicAdmission uint8

const (
	botPicSkip botPicAdmission = iota // present, in progress or in per-ID cooldown
	botPicReady
	botPicWait // retry metadata is full of recent stamps
)

func (a *App) botPicStatus(id string) botPicAdmission {
	if id == "" {
		return botPicSkip
	}
	if img, _ := botPicture(id); img != nil {
		return botPicSkip
	}
	p := &a.bots.picFetch
	for r := range p.active {
		if r.scope == p.scope && r.id == id {
			return botPicSkip
		}
	}
	now := time.Now()
	if at, ok := a.bots.picAsked[id]; ok {
		if now.Sub(at) < botPicAgain {
			return botPicSkip
		}
		return botPicReady // a known ID needs no extra metadata
	}
	if len(a.bots.picAsked) < botPicRetryLimit {
		return botPicReady
	}
	// If more than the bounded number of pictures is failing in the
	// retry interval, do not evict a recent stamp and make a request
	// storm on repeated renders/roster refreshes. Pending work stays
	// queued. A normal future demand after expiry can resume it; there
	// is deliberately no idle retry timer.
	if !p.retryBlockedUntil.After(now) {
		var earliest time.Time
		for _, at := range a.bots.picAsked {
			if earliest.IsZero() || at.Before(earliest) {
				earliest = at
			}
		}
		p.retryBlockedUntil = earliest.Add(botPicAgain)
	}
	if p.retryBlockedUntil.After(now) {
		return botPicWait
	}
	return botPicReady
}

// Stamp only a real started request. Admission ensures there is an expired
// entry available when inserting a new ID at capacity; never discard a
// recent failed request to immediately retry it on the next render.
func (a *App) botPicRemember(id string, now time.Time) {
	asked := a.bots.picAsked
	if asked == nil {
		asked = make(map[string]time.Time)
		a.bots.picAsked = asked
	}
	if _, ok := asked[id]; !ok && len(asked) >= botPicRetryLimit {
		var oldest string
		var at time.Time
		for k, t := range asked {
			if oldest == "" || t.Before(at) {
				oldest, at = k, t
			}
		}
		delete(asked, oldest)
	}
	asked[id] = now
	a.bots.picFetch.retryBlockedUntil = time.Time{}
}

// botPicNeed is invoked on render for avatars outside the roster, or to
// prioritize a visible roster avatar. The small direct FIFO is bounded;
// when saturated a rendered avatar keeps its face fallback and can request
// again on the next update. Bulk roster demand is never truncated here.
func (a *App) botPicNeed(avatars ...*string) {
	if !a.botPicPrepare() {
		return
	}
	p := &a.bots.picFetch
	for _, av := range avatars {
		if av == nil {
			continue
		}
		id := botAvatarPicture(*av)
		if a.botPicStatus(id) == botPicSkip {
			continue
		}
		if !slices.Contains(p.direct, id) && len(p.direct) < botPicDirectLimit {
			p.direct = append(p.direct, id)
		}
		// Pump while admitting a batch; no batch of rendered demands can
		// take more than the active limit in the first place.
		a.botPicPump()
	}
	// A normal render may also resume overflow previously held in
	// cooldown even when this particular avatar is already available.
	a.botPicPump()
}

func (a *App) botPicNeedAll(list []api.BotProfile) {
	if !a.botPicPrepare() {
		return
	}
	// A fresh roster supersedes the previous unexamined list, but keep
	// the cyclic position within this scope. Repeated server refreshes
	// cannot repeatedly put the same failed prefix ahead of its suffix.
	p := &a.bots.picFetch
	p.roster = list
	p.rosterRemaining = len(list)
	if len(list) == 0 {
		p.roster, p.rosterNext = nil, 0
	} else {
		p.rosterNext %= len(list)
	}
	a.botPicPump()
}

func (a *App) botPicTakeDirect() string {
	p := &a.bots.picFetch
	for len(p.direct) > 0 {
		id := p.direct[0]
		status := a.botPicStatus(id)
		if status == botPicWait {
			return ""
		}
		copy(p.direct, p.direct[1:])
		p.direct[len(p.direct)-1] = ""
		p.direct = p.direct[:len(p.direct)-1]
		if status == botPicReady {
			return id
		}
	}
	return ""
}

func (a *App) botPicTakeRoster() string {
	p := &a.bots.picFetch
	for p.rosterRemaining > 0 && len(p.roster) > 0 {
		var id string
		if av := p.roster[p.rosterNext].Avatar; av != nil {
			id = botAvatarPicture(*av)
		}
		status := a.botPicStatus(id)
		if status == botPicWait {
			return ""
		}
		p.rosterNext = (p.rosterNext + 1) % len(p.roster)
		p.rosterRemaining--
		if p.rosterRemaining == 0 {
			p.roster = nil
		}
		if status == botPicReady {
			return id
		}
	}
	return ""
}

func (a *App) botPicPump() {
	if !a.botPicPrepare() {
		return
	}
	p := &a.bots.picFetch
	for len(p.active) < botPicParallel {
		// Alternate direct/roster admissions when both have work, so
		// repeated chat frames cannot starve hidden settings avatars.
		var id string
		if p.preferRoster {
			if id = a.botPicTakeRoster(); id != "" {
				p.preferRoster = false
			} else {
				id = a.botPicTakeDirect()
			}
		} else {
			if id = a.botPicTakeDirect(); id != "" {
				p.preferRoster = true
			} else {
				id = a.botPicTakeRoster()
			}
		}
		if id == "" {
			return
		}
		a.botPicStart(id)
	}
}

func (a *App) botPicStart(id string) {
	p := &a.bots.picFetch
	ctx, cancel := context.WithCancel(a.ctx)
	r := &botPicRead{id: id, scope: p.scope, cancel: cancel}
	if p.active == nil {
		p.active = make(map[*botPicRead]struct{})
	}
	p.active[r] = struct{}{}
	a.botPicRemember(id, time.Now())
	botPictureLoading(id, 1)
	r.stopLoading = context.AfterFunc(ctx, r.releaseLoading)
	client := r.scope.client
	go func() {
		// The timeout is a child, so its normal completion does not
		// release loading before the UI can publish the decoded image.
		fetchCtx, fetchCancel := context.WithTimeout(ctx, 20*time.Second)
		defer fetchCancel()
		raw, err := client.ArtFetchBytes(fetchCtx, client.BotPictureURL(id), botPicLimit)
		var img ui.ImageSource
		if err == nil && ctx.Err() == nil {
			img, err = ui.DecodeImage(raw)
		}
		if err != nil && ctx.Err() == nil {
			log.Printf("bot picture: %v", err)
		}
		a.update(func() {
			delete(a.bots.picFetch.active, r)
			if r.scope == a.botsRoomScope() && r.scope == a.bots.picFetch.scope &&
				r.scope.session == a.bots.roomSession && ctx.Err() == nil && img != nil {
				botPictureKeep(id, img)
				delete(a.bots.picAsked, id)
			}
			// Preserve the visible loading→picture transition on normal
			// success. On cancellation the same release is idempotent.
			r.stopLoading()
			r.releaseLoading()
			cancel()
			a.botPicPump()
		})
	}()
}

// botAvatarPicture is the picture id in an avatar; "" without one.
func botAvatarPicture(raw string) string {
	s := strings.TrimSpace(raw)
	if !strings.HasPrefix(s, "f:") {
		return ""
	}
	if parts := strings.Split(s[2:], ":"); len(parts) >= 3 && botPicID.MatchString(parts[2]) {
		return parts[2]
	}
	return ""
}

// botPictureView draws spec's picture; false when the face is to stand in.
// A picture has no face to show a mood with, so a dot on its rim does.
func botPictureView(c *ui.Context, p *theme.Palette, spec botAvatarSpec, size float32, mood botMood) (ui.Element, bool) {
	if spec.picture == "" {
		return ui.Element{}, false
	}
	img, coming := botPicture(spec.picture)
	switch {
	case img != nil:
		if mood == botMoodIdle {
			return ui.Image(c, img).Size(size, size).Shrink(0).Radius(size / 2).Fit(ui.Cover), true
		}
		return ui.Box(c).Size(size, size).Shrink(0).PassThrough().Children(func() {
			pic := ui.Image(c.Key("pic"), img).Absolute().Top(0).Left(0).Size(size, size).Radius(size / 2).Fit(ui.Cover)
			if mood == botMoodSleep {
				pic.Opacity(0.55)
				return
			}
			botPictureDot(c.Key("dot"), p, size, mood)
		}), true
	case coming: // no face for the blink it takes to come
		return ui.Box(c).Size(size, size).Shrink(0).Radius(size / 2).Background(p.Foreground.Alpha(0.06)), true
	}
	return ui.Element{}, false
}

// botPictureDot is the mood's dot at the top right, where a face has its
// badge: blue for something new, red for a failure, and ink that breathes
// while the bot is at work.
func botPictureDot(c *ui.Context, p *theme.Palette, size float32, mood botMood) {
	still := c.Preferences().ReduceMotion || w3On()
	ink, edge := p.Foreground, p.Background
	switch mood {
	case botMoodNotify:
		ink = botBadgeColor
	case botMoodError:
		ink = p.Destructive
	}
	ui.Box(c).Absolute().Top(0).Left(0).Size(size, size).PassThrough().Draw(func(pt *ui.Painter, r ui.Rect) {
		rad := max(2.5, size*0.14)
		x, y := r.X+size*0.86, r.Y+size*0.14
		alpha := float32(1)
		if mood == botMoodThinking && !still {
			alpha = 0.65 + 0.35*float32(math.Sin(float64(pt.Now().UnixMilli()%1600)/1600*2*math.Pi))
			pt.AnimationFrameRate(30)
		}
		pt.FillCircle(x, y, rad+max(1, size*0.05), edge)
		pt.FillCircle(x, y, rad, ink.Alpha(alpha))
	})
}

// botPicPickHook stands in for the file picker in tests.
var botPicPickHook func() string

var botPicExtensions = []string{"png", "jpg", "jpeg", "webp", "gif"}

// botPicPick has the user pick a picture for a bot; got gets its id on the
// UI thread once the server keeps it.
func (a *App) botPicPick(got func(id string)) {
	client := a.client
	if client == nil {
		return
	}
	win := a.win
	hook := botPicPickHook
	go func() {
		path := ""
		if hook != nil {
			path = hook()
		} else {
			paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Filters: []mygo.FileFilter{{Name: "Images", Extensions: botPicExtensions}}})
			if err != nil {
				a.update(func() { a.showError(d6ErrText(err)) })
				return
			}
			if len(paths) > 0 {
				path = paths[0]
			}
		}
		if path == "" {
			return
		}
		raw, err := os.ReadFile(path)
		var small []byte
		var img ui.ImageSource
		if err == nil {
			small, err = botPicSquare(raw)
		}
		if err == nil {
			img, err = ui.DecodeImage(small)
		}
		if err != nil {
			log.Printf("bot picture: %v", err)
			a.update(func() {
				a.showError(i18n.T("settings.bots.pictureUnreadable", "This picture can't be read. Use a PNG, JPEG, WebP or GIF."))
			})
			return
		}
		ctx, cancel := context.WithTimeout(a.ctx, time.Minute)
		defer cancel()
		id, err := client.SaveBotPicture(ctx, small)
		a.update(func() {
			if err != nil {
				a.showError(d6ErrText(err))
				return
			}
			botPictureKeep(id, img)
			got(id)
		})
	}()
}

// botPicSquare is raw's middle square, no larger than an avatar needs.
func botPicSquare(raw []byte) ([]byte, error) {
	src, _, err := ui.DecodeUpright(raw)
	if err != nil {
		return nil, err
	}
	b := src.Bounds()
	n := min(b.Dx(), b.Dy())
	if n <= 0 {
		return nil, image.ErrFormat
	}
	sq := image.NewRGBA(image.Rect(0, 0, n, n))
	draw.Draw(sq, sq.Rect, src, image.Pt(b.Min.X+(b.Dx()-n)/2, b.Min.Y+(b.Dy()-n)/2), draw.Src)
	out := cmpScale(sq, min(n, botPicSize), min(n, botPicSize))
	var buf bytes.Buffer
	if out.Opaque() {
		err = jpeg.Encode(&buf, out, &jpeg.Options{Quality: 92})
	} else {
		err = png.Encode(&buf, out)
	}
	return buf.Bytes(), err
}
