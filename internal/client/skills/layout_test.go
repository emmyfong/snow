package skills

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/pkg/api"
)

func TestSkillsPaneCompleteStatus(t *testing.T) {
	for _, width := range []int{22, 36, 40, 48, 56, 80} {
		for _, copyStatus := range []string{"same as global", "differs from global", "project only", "not copied here"} {
			for _, state := range []string{"installed", "enabled", "observed use", "unknown", "unsupported"} {
				t.Run(fmt.Sprintf("%d/%s/%s", width, copyStatus, state), func(t *testing.T) {
					m := New(7, theme.Default())
					m.SetSize(width, 24)
					m.SetState(api.SkillsState{Rows: []api.SkillRow{{Name: "レビュー", Copy: copyStatus, State: state}}})
					lines := m.View()
					view := ansi.Strip(strings.Join(lines, "\n"))
					if !strings.Contains(view, copyStatus) {
						t.Fatalf("copy status is clipped:\n%s", view)
					}
					if width >= 40 && !strings.Contains(view, state) {
						t.Fatalf("runtime state is clipped:\n%s", view)
					}
					if width >= 40 && state == "unknown" && !strings.Contains(view, "unknown (unavailable)") {
						t.Fatalf("unavailable state is clipped:\n%s", view)
					}
					if len(lines) != 24 {
						t.Fatalf("height=%d", len(lines))
					}
					for _, line := range lines {
						if got := ansi.StringWidth(line); got != width {
							t.Fatalf("width=%d, want %d", got, width)
						}
					}
				})
			}
		}
	}
}

func TestSkillsPaneWrappedRowClicks(t *testing.T) {
	for _, width := range []int{22, 40, 48} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			m := New(7, theme.Default())
			m.SetSize(width, 30)
			m.SetState(sample())
			m.Click(2, 8)
			if m.selected != 1 {
				t.Fatalf("clicked second line of second row: selected=%d", m.selected)
			}
			m.Scroll(-4)
			if m.selected != 5 {
				t.Fatalf("scroll selected=%d", m.selected)
			}
			if view := ansi.Strip(strings.Join(m.View(), "\n")); !strings.Contains(view, "unsafe") {
				t.Fatalf("selected row scrolled out of view:\n%s", view)
			}
		})
	}
}

func TestSkillsPaneSplitGolden(t *testing.T) {
	drawGolden(t, sample(), [][2]int{{40, 24}, {48, 24}, {56, 24}})
}

func TestSkillsPaneBlankListRowDoesNotSelect(t *testing.T) {
	m := New(7, theme.Default())
	m.SetSize(40, 24)
	m.SetState(sample())
	m.Click(2, 5+m.listHeight()-1)
	if m.selected != 0 {
		t.Fatalf("blank row selected a hidden skill: %d", m.selected)
	}
}
