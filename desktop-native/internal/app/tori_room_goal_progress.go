package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"github.com/yetone/alma/desktop-native/internal/api"
	"github.com/yetone/alma/desktop-native/internal/i18n"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

type roomGoalProgressState int

const (
	goalProgressDone roomGoalProgressState = iota
	goalProgressRunning
	goalProgressReview
	goalProgressWaiting
	goalProgressFailed
	goalProgressBlocked
	goalProgressTodo
	goalProgressUnknown
	goalProgressStates
)

type roomGoalProgress struct {
	counts  [goalProgressStates]int
	total   int
	hasRuns bool
}

// roomGoalProgressOf counts the board's reported tasks, not predicted work.
// Keep an unknown status separate and reuse the existing run-column scan.
func roomGoalProgressOf(tasks []api.BotGoalTask) (s roomGoalProgress) {
	s.total = len(tasks)
	for i := range tasks {
		t := &tasks[i]
		var state roomGoalProgressState
		switch t.Status {
		case "done":
			state = goalProgressDone
		case "running":
			state = goalProgressRunning
		case "review":
			state = goalProgressReview
		case "waiting_approval":
			state = goalProgressWaiting
		case "failed":
			state = goalProgressFailed
		case "blocked":
			state = goalProgressBlocked
		case "todo":
			state = goalProgressTodo
		default:
			state = goalProgressUnknown
		}
		s.counts[state]++
		s.hasRuns = s.hasRuns || t.RunThreadID != nil && *t.RunThreadID != ""
	}
	return s
}

var goalProgressLabels = [goalProgressStates]struct{ key, fallback string }{
	{"bots.goal.taskStatus.done", "Done"},
	{"bots.goal.taskStatus.running", "Running"},
	{"bots.goal.taskStatus.review", "In review"},
	{"bots.goal.taskStatus.waiting_approval", "Waiting approval"},
	{"bots.goal.taskStatus.failed", "Failed"},
	{"bots.goal.taskStatus.blocked", "Blocked"},
	{"bots.goal.taskStatus.todo", "To do"},
	{"artifactsUi.unknownStatus", "Unknown"},
}

// These original semantic accents are decorative; text always uses the current
// theme's card foreground. Paired dark/light swatches contrast with the default
// card surfaces. No status or completion information is conveyed by color alone.
var goalProgressColors = [2][goalProgressStates]ui.Color{
	{ui.RGB(8, 127, 91), ui.RGB(35, 100, 198), ui.RGB(118, 84, 178), ui.RGB(158, 101, 0), ui.RGB(196, 58, 68), ui.RGB(161, 61, 105), ui.RGB(113, 122, 138), ui.RGB(75, 85, 99)},
	{ui.RGB(74, 212, 154), ui.RGB(117, 167, 255), ui.RGB(195, 168, 248), ui.RGB(244, 186, 99), ui.RGB(255, 146, 155), ui.RGB(233, 160, 207), ui.RGB(155, 167, 186), ui.RGB(184, 194, 207)},
}

func roomGoalProgressColor(p *theme.Palette, state roomGoalProgressState) ui.Color {
	if p.Dark {
		return goalProgressColors[1][state]
	}
	return goalProgressColors[0][state]
}

func roomGoalProgressLabel(state roomGoalProgressState) string {
	l := goalProgressLabels[state]
	return i18n.T(l.key, l.fallback)
}

// roomGoalProgressView is a static, bounded presentation of the same board.
// No state, timers, image assets, or actions: it is rebuilt only when the
// existing board is drawn. Even a large task list adds at most eight segments.
func roomGoalProgressView(c *ui.Context, p *theme.Palette, s roomGoalProgress) {
	if s.total == 0 {
		return
	}
	ui.Column(c.Key("tori-goal-progress")).FillWidth().Padding(8).Gap(6).
		Radius(8).Background(p.Card).Border(1, p.Border).Margin(5, 0, 0, 0).Children(func() {
		ui.Row(c.Key("summary")).FillWidth().AlignItems(ui.Center).Gap(5).Children(func() {
			ui.Box(c.Key("dot")).Size(8, 8).Radius(3).Background(roomGoalProgressColor(p, goalProgressDone)).Shrink(0)
			ui.Text(c.Key("value"), fmt.Sprintf("%s  %d / %d", roomGoalProgressLabel(goalProgressDone), s.counts[goalProgressDone], s.total)).
				FontSize(13).LineHeight(1.4).FontWeight(600).FontFeatures("tnum").
				TextColor(p.CardForeground).MinWidth(0).Shrink(1)
		})
		ui.Row(c.Key("strip")).FillWidth().Height(8).Radius(4).Clip().Background(p.Muted).Children(func() {
			for state, n := range s.counts {
				if n > 0 {
					ui.Box(c.Key(state)).Height(8).Basis(0).Grow(float32(n)).
						Background(roomGoalProgressColor(p, roomGoalProgressState(state)))
				}
			}
		})
		if s.counts[goalProgressDone] == s.total {
			return
		}
		ui.Row(c.Key("legend")).FillWidth().Wrap().GapX(12).GapY(4).Children(func() {
			for state := goalProgressRunning; state < goalProgressStates; state++ {
				n := s.counts[state]
				if n == 0 {
					continue
				}
				ui.Row(c.Key(state)).AlignItems(ui.Center).Gap(4).MaxWidthPercent(100).Children(func() {
					ui.Box(c.Key("dot")).Size(7, 7).Radius(2).Background(roomGoalProgressColor(p, state)).Shrink(0)
					ui.Text(c.Key("count"), fmt.Sprintf("%s %d", roomGoalProgressLabel(state), n)).
						FontSize(11).LineHeight(15.5 / 11).FontFeatures("tnum").TextColor(p.CardForeground).MinWidth(0).Shrink(1)
				})
			}
		})
	})
}
