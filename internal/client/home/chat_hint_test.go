package home

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/golden"
)

func TestNewNameHintExplainsCreation(t *testing.T) {
	m := screen(80, 24, session("existing", time.Minute, 1))
	typeText(m, "demo")
	if view := ansi.Strip(m.View().Content); !strings.Contains(view, "enter create demo in Chat") {
		t.Fatalf("new-name hint must name the session and Chat:\n%s", view)
	}
}

func TestTypedNameHintGolden80x24(t *testing.T)  { typedNameHintGolden(t, 80, 24) }
func TestTypedNameHintGolden120x40(t *testing.T) { typedNameHintGolden(t, 120, 40) }

func typedNameHintGolden(t *testing.T, cols, rows int) {
	m := screen(cols, rows)
	typeText(m, "demo")
	golden.RequireEqual(t, m.View().Content)
}
