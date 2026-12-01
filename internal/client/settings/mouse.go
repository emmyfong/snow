package settings

import (
	tea "charm.land/bubbletea/v2"
	"github.com/emmyfong/snow/internal/client/ui"
)

func (m *Model) updateMouse(msg tea.MouseMsg) tea.Cmd {
	if click, ok := msg.(tea.MouseClickMsg); ok {
		return m.updateClick(click)
	}
	if m.active {
		return m.groups[m.selected].Update(msg)
	}
	return nil
}

func (m *Model) updateClick(click tea.MouseClickMsg) tea.Cmd {
	w, h := ui.Size(m.box())
	if w == 0 {
		return nil
	}
	x := click.X - max((m.cols-w)/2, 0)
	y := click.Y - max((m.rows-h)/2, 0)
	if click.Button == tea.MouseLeft && x >= 1 && x < w-1 && y == h-2 {
		if m.active {
			return m.leaveGroup()
		}
		return m.clickListFooter(x-2, w-3)
	}

	detailWidth, listRows := m.groupSize()
	if y < 1 || y > listRows {
		return nil
	}
	listWidth := groupListWidth(w)
	if m.active {
		detailX := 1 + listWidth + 3
		if x >= detailX && x < detailX+detailWidth {
			click.X, click.Y = x-detailX, y-1
			return m.groups[m.selected].Update(click)
		}
		return nil
	}
	if click.Button == tea.MouseLeft && x >= 1 && x < 1+listWidth {
		first, last := ui.ListWindow(len(m.groups), m.selected, listRows)
		if index := first + y - 1; index < last {
			m.selected, m.active = index, true
		}
	}
	return nil
}

func (m *Model) clickListFooter(x, width int) tea.Cmd {
	for _, span := range ui.HintSpans(m.footerHints(), width) {
		if x < span.X || x >= span.X+span.W {
			continue
		}
		if len(m.groups) > 0 && span.Index == 0 {
			m.active = true
			return nil
		}
		return closeSettings
	}
	return nil
}
