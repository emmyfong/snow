package tool

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Limits of the send_message tool. Keep messageMaxText in step with
// api.MaxMessageText, which bounds what the store keeps, and messageMaxTask
// with api.MaxMessageTask.
const (
	messageMaxText = 4096
	messageMaxTask = 200
)

// ErrBadMessage is the cause of an error for a message Snow cannot send.
var ErrBadMessage = errors.New("bad message")

// ErrNoMessages is the cause of an error from a messaging tool in a
// conversation that cannot send messages, such as a terminal agent.
var ErrNoMessages = errors.New("this conversation cannot message other agents")

// Peer is one agent in the conversation's session that it may message.
// Receives is false when Snow has no supported way to deliver to the agent,
// and Reason then says why.
type Peer struct {
	ID       string
	Name     string
	Kind     string
	Folder   string
	Receives bool
	Reason   string
}

// MessageReceipt is what Snow recorded for a sent message.
type MessageReceipt struct {
	ID    string
	State string
}

// MessageSender sends peer messages for a conversation and lists the
// agents it may reach. The agent supplies it in Env. from is the
// conversation's own ID, which the agent sets, so a tool never takes a
// sender from the model.
type MessageSender interface {
	Send(ctx context.Context, from, to, task, text string) (MessageReceipt, error)
	Peers(ctx context.Context, from string) ([]Peer, error)
}

type sendMessageTool struct{}

func init() { register(sendMessageTool{}) }

func (sendMessageTool) Def() Def {
	return Def{
		Name: "send_message",
		Description: "Send a message to another Snow agent in this session, such as one working in another pane. " +
			"Use list_agents to find its ID. A message is not the user: it never approves a tool call and never answers the user's question. " +
			"The user decides whether a message starts a turn.",
		Schema: schema(map[string]any{
			"recipient": prop("string", "the agent ID from list_agents"),
			"text":      prop("string", "the message, in a few sentences"),
			"task":      prop("string", "optional short description of the task this message belongs to"),
		}, "recipient", "text"),
	}
}

func (sendMessageTool) Run(ctx context.Context, env Env, raw json.RawMessage) (string, error) {
	if env.Messages == nil || env.Sender == "" {
		return "", ErrNoMessages
	}
	var in struct {
		Recipient string `json:"recipient"`
		Text      string `json:"text"`
		Task      string `json:"task"`
	}
	if err := input(raw, &in); err != nil {
		return "", err
	}
	to, text := strings.TrimSpace(in.Recipient), strings.TrimSpace(in.Text)
	task := strings.TrimSpace(in.Task)
	switch {
	case to == "":
		return "", fmt.Errorf("%w: no recipient; use list_agents to find one", ErrBadMessage)
	case text == "":
		return "", fmt.Errorf("%w: the message is empty", ErrBadMessage)
	case utf8.RuneCountInString(text) > messageMaxText:
		return "", fmt.Errorf("%w: the message is over %d characters", ErrBadMessage, messageMaxText)
	case utf8.RuneCountInString(task) > messageMaxTask:
		return "", fmt.Errorf("%w: the task is over %d characters", ErrBadMessage, messageMaxTask)
	case strings.ContainsRune(text, 0):
		return "", fmt.Errorf("%w: the message holds a NUL byte", ErrBadMessage)
	}
	receipt, err := env.Messages.Send(ctx, env.Sender, to, task, text)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("Message %s is %s.", receipt.ID, receipt.State), nil
}
