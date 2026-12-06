package server

import (
	"os"
	"path"
	"path/filepath"

	"github.com/emmyfong/snow/internal/files"
	"github.com/emmyfong/snow/pkg/api"
)

func (st *state) gitOpenViewer(c *client, p *pane, g *gitPane, path string) {
	folder := g.checkout
	if folder == "" {
		st.enqueue(c, &api.Error{Code: api.CodeCommandFailed, Message: "Open in viewer needs a matching Git checkout."})
		return
	}
	st.run(c, st.sessions[c.session], &api.Command{Op: api.OpOpenFile, Target: p.id, Args: map[string]string{
		api.ArgFolder: folder, api.ArgPath: path, api.ArgPreview: "1",
	}})
}

// gitViewerRoot finds the checkout for the Git worker. Compare file identities
// when Git and the pane reached the same directory by different paths.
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
	if root != "" {
		return root
	}
	var checkouts []gitViewerCheckout
	for _, wt := range worktrees {
		if info, err := os.Stat(files.OSPath(wt.Path, distro)); err == nil {
			checkouts = append(checkouts, gitViewerCheckout{path: wt.Path, info: info})
		}
	}
	if len(checkouts) == 0 {
		return ""
	}
	if _, depth, ok := findGitViewerCheckout(from, checkouts); ok {
		// Keep the pane's spelling of the checkout so its relative paths
		// still match the viewer and files panes.
		parent := filepath.Dir
		if distro != "" {
			parent = path.Dir
		}
		for range depth {
			folder = parent(folder)
		}
		return folder
	}
	// A link directly to a subfolder has no checkout among its parents.
	// Look through the link and use Git's own checkout path in that case.
	resolved, err := filepath.EvalSymlinks(from)
	if err == nil && resolved != from {
		root, _, _ := findGitViewerCheckout(resolved, checkouts)
		return root
	}
	return ""
}

type gitViewerCheckout struct {
	path string
	info os.FileInfo
}

func findGitViewerCheckout(folder string, checkouts []gitViewerCheckout) (string, int, bool) {
	folder = filepath.Clean(folder)
	for depth := 0; ; depth++ {
		if info, err := os.Stat(folder); err == nil {
			for _, checkout := range checkouts {
				if os.SameFile(info, checkout.info) {
					return checkout.path, depth, true
				}
			}
		}
		parent := filepath.Dir(folder)
		if parent == folder {
			return "", 0, false
		}
		folder = parent
	}
}
