package server

import (
	"path"
	"strings"

	"github.com/emmyfong/snow/internal/convstore"
	"github.com/emmyfong/snow/internal/files"
	"github.com/emmyfong/snow/internal/instructions"
	"github.com/emmyfong/snow/internal/usage"
	"github.com/emmyfong/snow/pkg/api"
)

func readContextState(ctx sideContext, loaded *convstore.Conversation) api.ContextState {
	st := usage.Context(loaded)
	st.Folder = ctx.Folder
	if loaded.Meta.Runtime == nil || loaded.Meta.Runtime.Kind != "claude-code" {
		return st
	}
	opts := instructions.Options{Folder: loaded.Meta.Folder}
	if opts.Folder == "" {
		opts.Folder = ctx.Folder
	}
	distro := ctx.Distro
	var notes []string
	profile, err := paneClaudeProfile(ctx.ConnectionRoot, loaded.Meta.Runtime.Connection)
	switch {
	case err != nil:
		notes = append(notes, "Connection instructions are unavailable.")
	case profile.Distro != "":
		distro = profile.Distro
		notes = append(notes, "Connection instructions in WSL are unavailable from this host.")
	default:
		opts.ConfigDir = profile.ConfigDir
	}
	if distro != "" {
		opts.Join = path.Join
		opts.Resolve = func(p string) string { return files.OSPath(p, distro) }
	}
	sources, err := instructions.Sources(opts)
	if err != nil {
		notes = append(notes, "Project instruction sources are unavailable.")
	}
	for _, source := range sources[:min(len(sources), api.MaxContextSources)] {
		st.Instructions = append(st.Instructions, api.ContextInstruction{
			Path: cutRunes(source.Path, api.MaxContextName), Scope: string(source.Scope), State: string(source.State),
		})
	}
	if len(sources) > api.MaxContextSources {
		notes = append(notes, "Some instruction sources are omitted.")
	}
	notes = append(notes, "Discovered files are not loaded by Snow's isolated Claude Code settings.")
	st.InstructionNotice = strings.Join(notes, " ")
	return st
}
