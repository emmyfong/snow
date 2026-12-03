package home

import "github.com/emmyfong/snow/internal/client/ui"

func (m *Model) paste(text string) {
	switch {
	case m.dialog != nil:
		m.dialog.Paste(text)
	case m.confirm != nil, m.themePick != nil, m.help:
	case m.naming != nil:
		m.notice, m.tip = "", ""
		m.naming.name += ui.PasteLine(text)
	default:
		m.notice, m.tip = "", ""
		m.setInput(m.input + ui.PasteLine(text))
	}
}
