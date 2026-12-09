package server

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/emmyfong/snow/internal/files"
	"github.com/emmyfong/snow/pkg/api"
)

// viewerRoot only opens folders for tabs owned by the requesting session.
// Disk access runs on the connection reader outside the state goroutine.
func (s *Server) viewerRoot(c *client, pane int, path string) (*os.Root, error) {
	if !validTreePath(path) || !filepath.IsLocal(filepath.FromSlash(path)) {
		return nil, errors.New("invalid viewer file path")
	}
	var folder, profile string
	s.call(func(st *state) {
		p := st.paneOf(c, pane)
		if p == nil {
			return
		}
		v, ok := p.side.(*viewerPane)
		if ok && slices.ContainsFunc(v.tabs, func(tab api.ViewerTab) bool { return tab.Path == path }) {
			folder, profile = v.state.Folder, p.sideFrom
		}
	})
	if folder == "" {
		return nil, errors.New("file is not open in this viewer")
	}
	distro, _ := s.distroOf(profile)
	root, err := os.OpenRoot(files.OSPath(folder, distro))
	if err != nil {
		return nil, fmt.Errorf("open viewer folder: %w", err)
	}
	return root, nil
}

func (s *Server) fileText(c *client, req *api.FileTextRequest) {
	reply := &api.FileText{RequestID: req.RequestID, Pane: req.Pane, Path: req.Path}
	root, err := s.viewerRoot(c, req.Pane, req.Path)
	if err == nil {
		var doc files.Editable
		doc, err = files.ReadEditable(root, filepath.FromSlash(req.Path))
		err = errors.Join(err, root.Close())
		reply.Text, reply.Hash, reply.CRLF, reply.ReadOnly = doc.Text, doc.Hash, doc.CRLF, doc.ReadOnly
	}
	if err != nil {
		reply.ReadOnly = err.Error()
	}
	s.reply(c, reply)
}
