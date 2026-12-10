package server

import (
	"errors"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/emmyfong/snow/internal/files"
	"github.com/emmyfong/snow/internal/pathmatch"
	"github.com/emmyfong/snow/pkg/api"
)

const folderCompleteTimeout = 2 * time.Second

type folderDirectoryReader func(string) ([]os.DirEntry, error)

// folderComplete reads directory names away from both the client reader and
// server state goroutines. A slow WSL share cannot delay other requests.
func (s *Server) folderComplete(c *client, req *api.FolderCompleteRequest) {
	if err := req.Validate(); err != nil {
		s.refuse(c, api.CodeBadCommand, err)
		return
	}
	distro, _ := s.profileDistro(req.Profile)
	readDirectory := s.folderReader
	if readDirectory == nil {
		readDirectory = os.ReadDir
	}
	go func() {
		read := make(chan *api.FolderCompletion, 1)
		go func() { read <- completeFolder(req, distro, readDirectory) }()
		timer := time.NewTimer(folderCompleteTimeout)
		defer timer.Stop()
		select {
		case reply := <-read:
			s.reply(c, reply)
		case <-timer.C:
			s.reply(c, &api.FolderCompletion{RequestID: req.RequestID, Text: req.Text, Matches: []string{}, Err: "folder lookup timed out"})
		}
	}()
}

func completeFolder(req *api.FolderCompleteRequest, distro string, readDirectory folderDirectoryReader) *api.FolderCompletion {
	reply := &api.FolderCompletion{RequestID: req.RequestID, Text: req.Text, Matches: []string{}}
	parent, partial, err := folderCompletionParent(req.Text, distro)
	if err != nil {
		reply.Err = err.Error()
		return reply
	}
	entries, err := readDirectory(parent)
	if err != nil {
		reply.Err = err.Error()
		return reply
	}
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() || strings.HasPrefix(name, ".") && !strings.HasPrefix(partial, ".") ||
			!pathmatch.HasPrefix(name, partial, distro) {
			continue
		}
		reply.Matches = append(reply.Matches, name)
	}
	slices.Sort(reply.Matches)
	if len(reply.Matches) > api.MaxFolderMatches {
		reply.Matches = reply.Matches[:api.MaxFolderMatches]
	}
	return reply
}

func folderCompletionParent(text, distro string) (parent, partial string, err error) {
	if distro == "" {
		parent, partial = filepath.Split(text)
		if parent == "" {
			parent = "."
		}
		return parent, partial, nil
	}
	if problem := folderProblem(text, distro); problem != "" {
		return "", "", errors.New(problem)
	}
	if linux, ok := distroFolder(distro, text); ok {
		text = linux
	}
	parent, partial = path.Split(text)
	if parent == "" {
		parent = "."
	}
	return files.OSPath(parent, distro), partial, nil
}
