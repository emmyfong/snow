package session

import (
	"fmt"
	"github.com/emmyfong/snow/internal/client/confirm"
	"github.com/emmyfong/snow/pkg/api"
	"slices"
	"strings"
)

type dirtyFile struct {
	pane int
	path string
}
type pendingClose struct {
	files    []dirtyFile
	requests map[dirtyFile]string
	proceed  func()
}

func (m *Model) dirtyFiles(include func(int, string) bool) []dirtyFile {
	var files []dirtyFile
	for id, own := range m.own {
		if v, ok := own.(viewerPane); ok {
			for _, path := range v.Unsaved() {
				if include(id, path) {
					files = append(files, dirtyFile{id, path})
				}
			}
		}
	}
	slices.SortFunc(files, func(a, b dirtyFile) int {
		if a.pane != b.pane {
			return a.pane - b.pane
		}
		return strings.Compare(a.path, b.path)
	})
	return files
}

// GuardLeave asks about all local edits before leaving the current session.
func (m *Model) GuardLeave(proceed func()) bool {
	return m.askUnsaved(m.dirtyFiles(func(int, string) bool { return true }), proceed)
}

func (m *Model) askUnsaved(files []dirtyFile, proceed func()) bool {
	if len(files) == 0 {
		return false
	}
	var names []string
	for _, file := range files[:min(3, len(files))] {
		names = append(names, file.path)
	}
	question := strings.Join(names, ", ")
	if len(files) > 3 {
		question += fmt.Sprintf(" and %d more", len(files)-3)
	}
	question += ": unsaved edits."
	m.confirm = &confirmation{popup: confirm.NewChoice("Unsaved edits", question, "Save", "Discard", "d"), choice: func(save bool) {
		if !save {
			proceed()
			return
		}
		pending := &pendingClose{files: files, requests: map[dirtyFile]string{}, proceed: proceed}
		for _, file := range files {
			v, ok := m.own[file.pane].(viewerPane)
			if !ok {
				continue
			}
			req := v.SavePath(file.path, false)
			if req == nil {
				m.notice = v.Note()
				if m.notice == "" {
					m.notice = "Save in progress. Try closing again after it finishes."
				}
				return
			}
			pending.requests[file] = req.RequestID
			m.send(req)
		}
		m.saveBeforeClose = pending
	}}
	return true
}
func (m *Model) savedBeforeClose(msg *api.FileSaved) {
	pending := m.saveBeforeClose
	if pending == nil {
		return
	}
	file := dirtyFile{msg.Pane, msg.Path}
	if pending.requests[file] != msg.RequestID {
		return
	}
	if msg.Error != "" || msg.Code != "" {
		m.saveBeforeClose = nil
		m.notice = "Close cancelled. " + msg.Error
		return
	}
	if v, ok := m.own[file.pane].(viewerPane); ok && slices.Contains(v.Unsaved(), file.path) {
		m.saveBeforeClose = nil
		m.notice = "Close cancelled. The file has newer edits."
		return
	}
	delete(pending.requests, file)
	if len(pending.requests) == 0 {
		m.saveBeforeClose = nil
		for _, f := range pending.files {
			if v, ok := m.own[f.pane].(viewerPane); ok && slices.Contains(v.Unsaved(), f.path) {
				m.notice = "Close cancelled. The file has newer edits."
				return
			}
		}
		pending.proceed()
	}
}
