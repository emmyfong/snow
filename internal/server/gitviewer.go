package server

import (
	"path/filepath"

	"github.com/emmyfong/snow/internal/files"
	"github.com/emmyfong/snow/pkg/api"
)

func (st *state) gitOpenViewer(c *client, p *pane, g *gitPane, path string) {
	distro, _ := st.srv.profileDistro(p.sideFrom)
	folder := gitViewerRoot(p.folder(), distro, g.state.Worktrees)
	if folder == "" {
		st.enqueue(c, &api.Error{Code: api.CodeCommandFailed, Message: "Open in viewer needs a matching Git checkout."})
		return
	}
	st.run(c, st.sessions[c.session], &api.Command{Op: api.OpOpenFile, Target: p.id, Args: map[string]string{
		api.ArgFolder: folder, api.ArgPath: path, api.ArgPreview: "1",
	}})
}

// Git's paths all name files from the checkout root, even when the pane
// starts in a subfolder. Use one root for all of its previews.
func gitViewerRoot(folder, distro string, worktrees []api.GitWorktree) string {
	from := files.OSPath(folder, distro)
	var root, osRoot string
	for _, wt := range worktrees {
		base := files.OSPath(wt.Path, distro)
		rel, err := filepath.Rel(base, from)
		if err == nil && (rel == "." || validTreePath(filepath.ToSlash(rel))) && len(base) > len(osRoot) {
			root, osRoot = wt.Path, base
		}
	}
	return root
}
