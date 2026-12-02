package server

import (
	"path"
	"strings"

	"github.com/emmyfong/snow/internal/shell"
	"github.com/emmyfong/snow/pkg/api"
)

// environmentList answers an EnvironmentListRequest on the state goroutine,
// where profileList also reads the profile set.
func (s *Server) environmentList(c *client, req *api.EnvironmentListRequest) {
	s.call(func(st *state) {
		list := s.environments(req.Folder)
		list.RequestID = req.RequestID
		st.enqueue(c, list)
	})
}

func (s *Server) environments(folder string) *api.EnvironmentList {
	list := &api.EnvironmentList{Options: []api.Environment{{Label: runtimeEnvironment("")}}}
	if s.launch.profiles == nil {
		return list
	}
	seen := map[string]bool{}
	for _, name := range s.launch.profiles() {
		if s.launch.isAgent != nil && s.launch.isAgent(name) {
			continue
		}
		if s.launch.shell != nil {
			host, ok := s.launch.shell(name)
			if !ok || host.Name != name || !host.IsShell() {
				continue
			}
		}
		distro, ok := s.profileDistro(name)
		if !ok {
			if list.Options[0].Profile == "" {
				list.Options[0].Profile = name
			}
			continue
		}
		key := strings.ToLower(distro)
		if seen[key] {
			continue
		}
		seen[key] = true
		list.Options = append(list.Options, api.Environment{Label: runtimeEnvironment(distro), Profile: name, Distro: distro})
	}
	if distro, _, ok := shell.UNCToWSL(folder); ok {
		for i, e := range list.Options {
			if strings.EqualFold(e.Distro, distro) {
				list.Selected = i
				break
			}
		}
	} else if path.IsAbs(folder) && !strings.HasPrefix(folder, "//") && len(list.Options) == 2 {
		list.Selected = 1
	}
	return list
}

// attachProfile resolves only folders that identify an environment. An
// ambiguous folder keeps the existing configured-profile fallback.
func (s *Server) attachProfile(profile, folder string) string {
	if profile != "" {
		return profile
	}
	list := s.environments(folder)
	if driveFolder(folder) || list.Selected > 0 {
		return list.Options[list.Selected].Profile
	}
	return ""
}

func driveFolder(folder string) bool {
	return len(folder) >= 3 && ((folder[0] >= 'A' && folder[0] <= 'Z') || (folder[0] >= 'a' && folder[0] <= 'z')) && folder[1] == ':' && (folder[2] == '\\' || folder[2] == '/')
}

// folderProblem names why folder cannot start in the environment of distro,
// or returns "" when it can. An empty distro is This machine, which takes
// any folder, including a WSL folder.
func folderProblem(folder, distro string) string {
	if distro == "" {
		return ""
	}
	if other, _, ok := shell.UNCToWSL(folder); ok && !strings.EqualFold(other, distro) {
		return "This folder is in WSL " + other + ". The environment is WSL " + distro + ". Pick WSL " + other + ", or change the folder."
	}
	if driveFolder(folder) {
		return "This folder is on this machine. The environment is WSL " + distro + ". Pick This machine, or change the folder."
	}
	return ""
}
