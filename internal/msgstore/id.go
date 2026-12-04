package msgstore

import (
	"crypto/rand"
	"encoding/hex"
)

// NewID returns a random identity for a message or a chain, with prefix.
func NewID(prefix string) string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		// crypto/rand never fails on supported platforms; a panic here is
		// better than an identity that can collide.
		panic("msgstore: random identity: " + err.Error())
	}
	return prefix + hex.EncodeToString(b[:])
}

// MessageID returns a new identity for a message.
func MessageID() string { return NewID("msg_") }

// ChainID returns a new identity for a message chain.
func ChainID() string { return NewID("chn_") }
