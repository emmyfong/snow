package home

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/exp/golden"
)

func TestUpdateHintGivesWayToNotice(t *testing.T) {
	m := screen(80, 24)
	m.SetUpdateVersion("v0.2.0")
	m.SetNotice("Could not open the session.")
	content := m.View().Content
	if !strings.Contains(content, "Could not open the session.") || strings.Contains(content, "snow update") {
		t.Fatal("the update hint hid the session notice")
	}
}

func TestUpdateHintGolden80x24(t *testing.T)  { updateHintGolden(t, 80, 24) }
func TestUpdateHintGolden120x40(t *testing.T) { updateHintGolden(t, 120, 40) }

func updateHintGolden(t *testing.T, cols, rows int) {
	t.Helper()
	m := screen(cols, rows, session("api", time.Minute, 1))
	m.SetUpdateVersion("v0.2.0")
	golden.RequireEqual(t, m.View().Content)
}
