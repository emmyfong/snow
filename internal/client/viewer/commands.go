package viewer

import (
	"github.com/emmyfong/snow/pkg/api"
	"slices"
	"strconv"
)

func (m *Model) command(d *document, command string) api.Message {
	switch command {
	case "w", "wq":
		if d.saving != "" {
			d.notice = "Save in progress"
			return nil
		}
		if d.reason != "" {
			d.notice = d.reason
			return nil
		}
		req := m.SavePath(m.st.Path, command == "wq")
		if req == nil {
			return nil
		}
		return req
	case "q":
		if d.buffer.Dirty() {
			d.notice = "Unsaved edits. Use :w to save or :q! to drop them."
			return nil
		}
		return m.tabAction(api.ViewerActCloseTab, m.st.Active)
	case "q!":
		action := m.tabAction(api.ViewerActCloseTab, m.st.Active).(*api.SidePaneAction)
		action.Args["discard"] = "true"
		return action
	case "e!":
		if d.saving != "" {
			d.notice = "Save in progress"
			return nil
		}
		return m.requestText(m.st.Path, d)
	default:
		d.notice = "Unknown command: " + command
	}
	return nil
}

// Saved updates the acknowledged revision, even if the user has switched tabs.
func (m *Model) Saved(msg *api.FileSaved) api.Message {
	d := m.documents[msg.Path]
	if d == nil || d.saving == "" || d.saving != msg.RequestID {
		return nil
	}
	d.saving = ""
	if msg.Code != "" || msg.Error != "" {
		d.notice = msg.Error
		if msg.Code == api.CodeChangedOnDisk {
			d.notice = "Not saved: the file changed on disk. :e! reloads it and drops your edits."
		}
		d.closeAfter = false
		d.sent = ""
		return nil
	}
	d.hash = msg.Hash
	d.buffer.MarkSaved(d.sent)
	d.sent = ""
	d.notice = "Saved"
	closeTab := d.closeAfter
	d.closeAfter = false
	if closeTab && !d.buffer.Dirty() {
		idx := slices.IndexFunc(m.st.Tabs, func(tab api.ViewerTab) bool { return tab.Path == msg.Path })
		return m.tabAction(api.ViewerActCloseTab, idx)
	}
	return nil
}

// Unsaved returns the dirty paths in tab order.
func (m *Model) Unsaved() []string {
	var paths []string
	for _, tab := range m.st.Tabs {
		d := m.documents[tab.Path]
		if d != nil && d.buffer != nil && d.buffer.Dirty() {
			paths = append(paths, tab.Path)
		}
	}
	return paths
}

// SavePath requests a save of the current contents of a specific tab.
func (m *Model) SavePath(path string, closeAfter bool) *api.FileSave {
	d := m.documents[path]
	if d == nil || d.buffer == nil || d.reason != "" || d.saving != "" {
		return nil
	}
	text := d.buffer.Text()
	if len(text) > api.MaxEditBytes {
		d.notice = "Not saved: file is larger than 512 KiB"
		m.note = d.notice
		return nil
	}
	m.sequence++
	d.saving = strconv.FormatUint(m.sequence, 10)
	d.sent = text
	d.closeAfter = closeAfter
	return &api.FileSave{Pane: m.id, RequestID: d.saving, Path: path, Text: []byte(d.sent), BaseHash: d.hash}
}

// DirtyUpdate reports a change of this client's dirty mark once.
func (m *Model) DirtyUpdate(path string) *api.SidePaneAction {
	d := m.documents[path]
	if d == nil || d.buffer == nil || d.reportedDirty == d.buffer.Dirty() {
		return nil
	}
	idx := slices.IndexFunc(m.st.Tabs, func(t api.ViewerTab) bool { return t.Path == path })
	if idx < 0 {
		return nil
	}
	d.reportedDirty = d.buffer.Dirty()
	return &api.SidePaneAction{Pane: m.id, Action: api.ViewerActMarkDirty, Args: map[string]string{api.ArgViewerTab: strconv.Itoa(idx), api.ArgPath: path, "dirty": strconv.FormatBool(d.reportedDirty)}}
}

// CurrentPath returns the active viewer tab's path.
func (m *Model) CurrentPath() string { return m.st.Path }
