package convrow

import (
	"github.com/emmyfong/snow/pkg/api"
)

// EmptySession is the note shown above the folder list after an empty
// session reply.
const EmptySession = "No chats in this session yet."

// NextScope returns the next scope in the conversation list toggle.
func NextScope(scope string) string {
	switch scope {
	case api.ConversationScopeSession:
		return api.ConversationScopeFolder
	case api.ConversationScopeFolder:
		return api.ConversationScopeAll
	default:
		return api.ConversationScopeSession
	}
}

// ScopeName is the label of a conversation list scope.
func ScopeName(scope string) string {
	switch scope {
	case api.ConversationScopeSession:
		return "This session"
	case api.ConversationScopeAll:
		return "All folders"
	default:
		return "This folder"
	}
}

// Request asks for scope and sets the legacy All bit for older servers.
func Request(pane int, scope string) *api.ConversationListRequest {
	return &api.ConversationListRequest{Pane: pane, All: scope == api.ConversationScopeAll, Scope: scope}
}

// Matches reports whether list answers scope. An older server answers a
// session request with its folder list.
func Matches(list *api.ConversationList, scope string) bool {
	actual := list.EffectiveScope()
	return actual == scope || list.Scope == "" && scope == api.ConversationScopeSession && actual == api.ConversationScopeFolder
}
