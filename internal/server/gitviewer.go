package server

import (
	"fmt"
	"path/filepath"

	"github.com/emmyfong/snow/internal/files"
	"github.com/emmyfong/snow/pkg/api"
)

func (st *state) gitOpenViewer(c *client, p *pane, g *gitPane, path string) {
	distro, _ := st.srv.profileDistro(p.sideFrom)
	folder, relative, err := gitViewerFile(p.folder(), distro, g.state.Worktrees, path)
	if err != nil {
		st.enqueue(c, &api.Error{Code: api.CodeCommandFailed, Message: err.Error()})
		return
	}
	st.run(c, st.sessions[c.session], &api.Command{Op: api.OpOpenFile, Target: p.id, Args: map[string]string{
		api.ArgFolder: folder, api.ArgPath: relative, api.ArgPreview: "1",
	}})
}

func gitViewerFile(folder, distro string, worktrees []api.GitWorktree, path string) (string, string, error) {
	if !validTreePath(path) {
		return "", "", fmt.Errorf("open in viewer: %q is not a path below the repository", path)
	}
	from := files.OSPath(folder, distro)
	var root, osRoot string
	for _, wt := range worktrees {
		base := files.OSPath(wt.Path, distro)
		rel, err := filepath.Rel(base, from)
		if err == nil && (rel == "." || validTreePath(filepath.ToSlash(rel))) && len(base) > len(osRoot) {
			root, osRoot = wt.Path, base
		}
	}
	if root == "" {
		return "", "", fmt.Errorf("open in viewer: the git pane has no matching checkout")
	}
	rel, err := filepath.Rel(from, filepath.Join(osRoot, filepath.FromSlash(path)))
	if err == nil && validTreePath(filepath.ToSlash(rel)) {
		return folder, filepath.ToSlash(rel), nil
	}
	return root, path, nil
}
