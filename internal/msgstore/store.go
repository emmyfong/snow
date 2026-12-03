// Package msgstore keeps the durable log of messages between agents. One
// goroutine owns a Store; it never runs on the server's state goroutine.
// The file is a JSON snapshot replaced atomically, so a reader never sees a
// half-written record.
package msgstore

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/emmyfong/snow/pkg/api"
)

// Version is the store file format this package writes. A file of another
// version is refused rather than guessed at.
const Version = 1

// Snapshot is what the store file holds.
type Snapshot struct {
	Version  int                `json:"version"`
	Messages []api.AgentMessage `json:"messages"`
	Chains   []api.AgentChain   `json:"chains"`
}

// ErrVersion is the cause of Open on a file of another format version.
var ErrVersion = errors.New("msgstore: unsupported file version")

// Store is one durable message log. Its methods are not safe for concurrent
// use: one goroutine owns it.
type Store struct {
	path     string // "" keeps the log in memory
	messages []api.AgentMessage
	chains   []api.AgentChain
}

// DefaultPath returns ~/.snow/messages.json.
func DefaultPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find home folder: %w", err)
	}
	return filepath.Join(home, ".snow", "messages.json"), nil
}

// Open reads the log at path. A missing file gives an empty store. An empty
// path keeps the log in memory and makes Save a no-op.
func Open(path string) (*Store, error) {
	s := &Store{path: path}
	if path == "" {
		return s, nil
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open messages: %w", err)
	}
	var snap Snapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return nil, fmt.Errorf("decode messages: %w", err)
	}
	if snap.Version != Version {
		return nil, fmt.Errorf("%w: got %d, want %d", ErrVersion, snap.Version, Version)
	}
	s.messages, s.chains = snap.Messages, snap.Chains
	return s, nil
}

// Put adds m, or replaces the message with its ID. The log is saved on
// return. A message without a session or a state is refused.
func (s *Store) Put(m api.AgentMessage) error {
	if m.ID == "" || m.Session == "" || m.State == "" {
		return errors.New("msgstore: message needs an ID, a session, and a state")
	}
	if i := s.messageIndex(m.ID); i >= 0 {
		s.messages[i] = m
	} else {
		s.messages = append(s.messages, m)
	}
	s.prune()
	return s.Save()
}

// Update changes one message's state and reason. It keeps the newest state:
// an acknowledged message is not moved back to delivered, and a rejected
// message is final. It reports false when the message is unknown.
func (s *Store) Update(id, state, reason string, at time.Time) (api.AgentMessage, bool, error) {
	i := s.messageIndex(id)
	if i < 0 {
		return api.AgentMessage{}, false, nil
	}
	m := &s.messages[i]
	if m.Rejected() && state != api.MessageRejected {
		return *m, true, nil
	}
	if rank(state) < rank(m.State) && state != api.MessageRejected && state != api.MessageUnknown {
		return *m, true, nil
	}
	m.State, m.Reason, m.UpdatedAt = state, reason, at
	if err := s.Save(); err != nil {
		return *m, true, err
	}
	return *m, true, nil
}

// rank orders the states Snow advances through.
func rank(state string) int {
	switch state {
	case api.MessageQueued:
		return 0
	case api.MessageDelivered:
		return 1
	case api.MessageAcknowledged:
		return 2
	}
	return 3
}

// PutChain adds c, or replaces the chain with its ID, and saves the log.
func (s *Store) PutChain(c api.AgentChain) error {
	if c.ID == "" || c.Session == "" || c.State == "" {
		return errors.New("msgstore: chain needs an ID, a session, and a state")
	}
	if i := s.chainIndex(c.ID); i >= 0 {
		s.chains[i] = c
	} else {
		s.chains = append(s.chains, c)
	}
	s.prune()
	return s.Save()
}

// Chain returns the chain with id.
func (s *Store) Chain(id string) (api.AgentChain, bool) {
	if i := s.chainIndex(id); i >= 0 {
		return s.chains[i], true
	}
	return api.AgentChain{}, false
}

// Messages returns a copy of the retained messages, oldest first.
func (s *Store) Messages() []api.AgentMessage {
	return append([]api.AgentMessage(nil), s.messages...)
}

// Chains returns a copy of the retained chains.
func (s *Store) Chains() []api.AgentChain {
	return append([]api.AgentChain(nil), s.chains...)
}

// PauseActive pauses every active chain, for example after a restart, so a
// saved log never starts a turn by itself. It saves the log when it changes
// a chain.
func (s *Store) PauseActive(reason string, at time.Time) error {
	changed := false
	for i := range s.chains {
		if s.chains[i].State != api.ChainActive {
			continue
		}
		s.chains[i].State, s.chains[i].Reason, s.chains[i].UpdatedAt = api.ChainPaused, reason, at
		changed = true
	}
	if !changed {
		return nil
	}
	return s.Save()
}

// Save writes the log atomically: a temporary file in the same folder is
// flushed and then renamed over the old one.
func (s *Store) Save() error {
	if s.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return fmt.Errorf("save messages: %w", err)
	}
	data, err := json.Marshal(Snapshot{Version: Version, Messages: s.messages, Chains: s.chains})
	if err != nil {
		return fmt.Errorf("encode messages: %w", err)
	}
	tmp := s.path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("save messages: %w", err)
	}
	if _, err := f.Write(data); err != nil {
		return errors.Join(fmt.Errorf("save messages: %w", err), f.Close())
	}
	if err := f.Sync(); err != nil {
		return errors.Join(fmt.Errorf("save messages: %w", err), f.Close())
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("save messages: %w", err)
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return fmt.Errorf("save messages: %w", err)
	}
	return nil
}

func (s *Store) messageIndex(id string) int {
	for i := range s.messages {
		if s.messages[i].ID == id {
			return i
		}
	}
	return -1
}

func (s *Store) chainIndex(id string) int {
	for i := range s.chains {
		if s.chains[i].ID == id {
			return i
		}
	}
	return -1
}

// prune keeps the newest records of each session. It keeps a chain that a
// retained message names, so no visible message points at a missing chain.
func (s *Store) prune() {
	perSession := map[string][]api.AgentMessage{}
	var order []string
	for _, m := range s.messages {
		if _, ok := perSession[m.Session]; !ok {
			order = append(order, m.Session)
		}
		perSession[m.Session] = append(perSession[m.Session], m)
	}
	s.messages = s.messages[:0]
	for _, sess := range order {
		msgs := perSession[sess]
		if len(msgs) > api.MaxRetainedMessages {
			msgs = msgs[len(msgs)-api.MaxRetainedMessages:]
		}
		s.messages = append(s.messages, msgs...)
	}
	sort.SliceStable(s.messages, func(i, j int) bool {
		return s.messages[i].CreatedAt.Before(s.messages[j].CreatedAt)
	})

	used := map[string]bool{}
	for _, m := range s.messages {
		if m.Chain != "" {
			used[m.Chain] = true
		}
	}
	chains := map[string][]api.AgentChain{}
	order = order[:0]
	for _, c := range s.chains {
		if _, ok := chains[c.Session]; !ok {
			order = append(order, c.Session)
		}
		chains[c.Session] = append(chains[c.Session], c)
	}
	s.chains = s.chains[:0]
	for _, sess := range order {
		cs := chains[sess]
		sort.SliceStable(cs, func(i, j int) bool {
			return cs[i].UpdatedAt.After(cs[j].UpdatedAt)
		})
		kept := 0
		for _, c := range cs {
			if kept >= api.MaxRetainedChains && !used[c.ID] {
				continue
			}
			s.chains = append(s.chains, c)
			kept++
		}
	}
	sort.SliceStable(s.chains, func(i, j int) bool {
		return s.chains[i].CreatedAt.Before(s.chains[j].CreatedAt)
	})
}
