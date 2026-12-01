//go:build !windows

package main

// stopHint is the command that stops a running Snow server: one too old to
// restart itself, or one that holds the socket lock but cannot be reached.
const stopHint = "pkill -f 'snow server'"
