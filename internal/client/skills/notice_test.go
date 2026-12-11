package skills

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"
	"github.com/emmyfong/snow/internal/client/theme"
	"github.com/emmyfong/snow/internal/client/ui"
	"github.com/emmyfong/snow/pkg/api"
)

func TestSkillsPaneNoticeDetails(t *testing.T) {
	for _, width := range []int{22, 40, 80} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			m := New(7, theme.Default())
			m.SetSize(width, 24)
			st := sample()
			st.Notice = "Backup: /archive/" + strings.Repeat("old/", 50) + "SKILL.md; Recovery original: /project/" + strings.Repeat("retained/", 50) + "RECOVERY_END"
			m.SetState(st)
			m.Key(tea.Key{Code: 'n', Text: "n"})
			if view := ansi.Strip(strings.Join(m.View(), "\n")); !strings.Contains(view, "Backup:") {
				t.Fatalf("notice start missing:\n%s", view)
			}
			m.Scroll(-1000)
			if view := ansi.Strip(strings.Join(m.View(), "\n")); !strings.Contains(strings.Join(strings.Fields(strings.ReplaceAll(view, "│", "")), ""), "RECOVERY_END") {
				t.Fatalf("recovery path cannot be read:\n%s", view)
			}
			m.Key(tea.Key{Code: tea.KeyPgUp})
			m.Scroll(1000)
			if view := ansi.Strip(strings.Join(m.View(), "\n")); !strings.Contains(view, "Backup:") {
				t.Fatalf("notice did not scroll back:\n%s", view)
			}
			m.Key(tea.Key{Code: tea.KeyEscape})
			m.Click(2, m.noticeY())
			if !m.noticeOpen {
				t.Fatal("notice preview click did not open details")
			}
			opts := m.noticeOptions()
			w, h := ui.Size(ui.ChoiceBox(m.th, opts))
			for _, sp := range ui.ChoiceButtons(opts) {
				m.Click(max((width-w)/2, 0)+sp.X, max((m.height-h)/2, 0)+sp.Y)
			}
			if m.noticeOpen {
				t.Fatal("Close click kept notice open")
			}
		})
	}
}

func TestSkillsNoticeTitleAndOldServer(t *testing.T) {
	for _, tt := range []struct{ title, want string }{{"Skill update failed", "Skill update failed"}, {"", "Notice"}} {
		m := New(7, theme.Default())
		m.SetSize(80, 24)
		m.SetState(api.SkillsState{NoticeTitle: tt.title, Notice: "permission denied"})
		if got := ansi.Strip(m.noticeOptions().Title); got != tt.want {
			t.Fatalf("title = %q, want %q", got, tt.want)
		}
		if !strings.Contains(ansi.Strip(strings.Join(m.noticeOptions().Body, " ")), "permission denied") {
			t.Fatal("notice cause is missing")
		}
		if strings.Contains(strings.ToLower(ansi.Strip(strings.Join(m.noticeOptions().Body, " "))), strings.ToLower(tt.want)) {
			t.Fatalf("notice body repeats title %q", tt.want)
		}
	}
}

func TestSkillsPaneNoticeGolden(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {120, 40}} {
		for _, details := range []bool{false, true} {
			t.Run(fmt.Sprintf("%dx%d/details=%v", size[0], size[1], details), func(t *testing.T) {
				m := New(7, theme.Default())
				m.SetSize(size[0], size[1])
				st := sample()
				st.NoticeTitle = "Skill replaced"
				st.Notice = "Backup: /home/u/.snow/skill-backups/review-20261202T183000Z; Recovery original: /work/snow/.claude/skills/.review-recovery-123456789"
				m.SetState(st)
				if details {
					m.Key(tea.Key{Code: 'n', Text: "n"})
				}
				view := strings.Join(m.View(), "\n")
				t.Log("\n" + view)
				golden.RequireEqual(t, view)
			})
		}
	}
}
