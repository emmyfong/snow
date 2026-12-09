package server

import (
	"errors"
	"fmt"
	"github.com/emmyfong/snow/pkg/api"
	"strconv"
)

func (p *viewerPane) markDirty(c *client, args map[string]string) error {
	i, err := strconv.Atoi(args[api.ArgViewerTab])
	if err != nil || i < 0 || i >= len(p.tabs) || p.tabs[i].Path != args[api.ArgPath] {
		return fmt.Errorf("viewer tab changed")
	}
	tab := &p.tabs[i]
	switch args["dirty"] {
	case "true":
		if p.dirty == nil {
			p.dirty = make(map[string]map[*client]bool)
		}
		if p.dirty[tab.Path] == nil {
			p.dirty[tab.Path] = make(map[*client]bool)
		}
		p.dirty[tab.Path][c] = true
		tab.Preview = false
	case "false":
		delete(p.dirty[tab.Path], c)
	default:
		return fmt.Errorf("invalid dirty flag")
	}
	tab.Dirty = len(p.dirty[tab.Path]) != 0
	if !tab.Dirty {
		delete(p.dirty, tab.Path)
	}
	return nil
}
func (st *state) clearViewerMarks(c *client) {
	sess := st.sessions[c.session]
	if sess == nil {
		return
	}
	for _, w := range sess.windows {
		for _, p := range w.panes {
			v, ok := p.side.(*viewerPane)
			if !ok {
				continue
			}
			for i := range v.tabs {
				path := v.tabs[i].Path
				if !v.dirty[path][c] {
					continue
				}
				delete(v.dirty[path], c)
				v.tabs[i].Dirty = len(v.dirty[path]) != 0
				if !v.tabs[i].Dirty {
					delete(v.dirty, path)
				}
				p.sideRev++
			}
		}
	}
}

var errOtherViewerEdits = errors.New("another client has unsaved edits in this viewer")

func (p *viewerPane) otherEdits(c *client, path string) bool {
	for file, owners := range p.dirty {
		if path != "" && file != path {
			continue
		}
		for owner := range owners {
			if owner != c {
				return true
			}
		}
	}
	return false
}
func (w *window) otherViewerEdits(c *client) bool {
	for _, p := range w.panes {
		if v, ok := p.side.(*viewerPane); ok && v.otherEdits(c, "") {
			return true
		}
	}
	return false
}
func (sess *session) otherViewerEdits(c *client) bool {
	for _, w := range sess.windows {
		if w.otherViewerEdits(c) {
			return true
		}
	}
	return false
}
