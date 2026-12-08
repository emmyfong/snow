package server

import (
	"fmt"
	"path/filepath"
	"strconv"

	"github.com/emmyfong/snow/internal/files"
	"github.com/emmyfong/snow/internal/layout"
	"github.com/emmyfong/snow/pkg/api"
)

// openFile shows cmd's path in the viewer of its window. It selects the
// file in the files pane when the window has one, opens the viewer beside
// target when it has none, and opens the requested tab.
func (st *state) openFile(sess *session, cmd *api.Command) error {
	w, source := sess.findPane(cmd.Target)
	if w == nil {
		return fmt.Errorf("no window holds pane %d", cmd.Target)
	}
	rel := cmd.Args[api.ArgPath]
	if !validTreePath(rel) {
		return fmt.Errorf("open-file: %q is not a path below the folder", rel)
	}
	if len(rel) > api.MaxViewerTabPath {
		return fmt.Errorf("open-file: the path is longer than %d bytes", api.MaxViewerTabPath)
	}
	preview := cmd.Args[api.ArgPreview] == "1"
	stayInFiles := preview && source.kind() == api.PaneFiles
	if sourceSidebar, ok := source.side.(*sidebarPane); ok {
		stayInFiles = preview && sourceSidebar.view == api.PaneFiles
	}
	line := 0
	if s := cmd.Args[api.ArgLine]; s != "" {
		line, _ = strconv.Atoi(s)
	}
	profile, folder := st.newPaneArgs(sess, cmd, cmd.Target)
	if fp, tree := filesInWindow(w); fp != nil {
		if selection, ok := st.fileInSideFolder(rel, folder, profile, fp); ok {
			if err := tree.Act(api.FilesActSelect, map[string]string{api.ArgPath: selection}); err != nil {
				st.srv.log.Warn("select the file in the files pane", "pane", fp.id, "err", err)
			}
		}
	}
	vid, ok := w.paneOfKind(api.PaneViewer)
	if ok {
		vp := w.panes[vid]
		relative, inside := st.fileInSideFolder(rel, folder, profile, vp)
		if !inside {
			return fmt.Errorf("the viewer shows %s, not %s", vp.folder(), folder)
		}
		rel = relative
		if w.tree.Zoomed != 0 && int(w.tree.Zoomed) != vid {
			w.tree.Unzoom()
		}
	} else {
		if err := st.splitPane(sess, w, cmd.Target, layout.Right, api.PaneViewer, profile, folder); err != nil {
			return fmt.Errorf("open the viewer: %w", err)
		}
		vid = w.focused
	}
	vp := w.panes[vid]
	v, ok := vp.side.(*viewerPane)
	if !ok {
		return fmt.Errorf("viewer pane %d is not a viewer", vid)
	}
	if err := v.open(rel, line, preview); err != nil {
		return err
	}
	vp.sideRev++
	w.focused = vid
	if stayInFiles {
		w.focused = cmd.Target
	}
	sess.active = w.index
	return nil
}

func filesInWindow(w *window) (*pane, sidePane) {
	if id, ok := w.paneOfKind(api.PaneFiles); ok {
		p := w.panes[id]
		return p, p.side
	}
	if id, ok := w.paneOfKind(api.PaneSidebar); ok {
		p := w.panes[id]
		if sidebar, ok := p.side.(*sidebarPane); ok {
			return p, sidebar.files
		}
	}
	return nil, nil
}

// fileInSideFolder carries a path to a side pane's root while keeping the
// file in the same environment and below the side pane's folder.
func (st *state) fileInSideFolder(rel, folder, profile string, p *pane) (string, bool) {
	source, _ := st.srv.profileDistro(profile)
	target, _ := st.srv.profileDistro(p.sideFrom)
	if source != target {
		return "", false
	}
	if folder == p.folder() {
		return rel, true
	}
	file := filepath.Join(files.OSPath(folder, source), filepath.FromSlash(rel))
	relative, err := filepath.Rel(files.OSPath(p.folder(), target), file)
	relative = filepath.ToSlash(relative)
	return relative, err == nil && len(relative) <= api.MaxViewerTabPath && validTreePath(relative)
}
