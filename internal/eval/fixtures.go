package eval

import (
	"fmt"
	"strings"
)

// Fixtures returns Snow's representative task set. The tuning tasks develop
// a context policy; the held-out tasks check that it did not fit them.
func Fixtures() []Task {
	return []Task{
		smallEditTask(),
		ambiguousTask(),
		correctionTask(),
		largeLogTask(),
	}
}

// smallEditTask is a clear edit with one right answer.
func smallEditTask() Task {
	const before = `package main

const greeting = "hello"

func main() {
	println(greeting)
}
`
	const after = `package main

const greeting = "hello, snow"

func main() {
	println(greeting)
}
`
	return Task{
		ID:      "small-edit",
		Set:     SetTuning,
		Prompts: []string{`Change the greeting to "hello, snow".`},
		Files:   map[string]string{"main.go": before},
		Expected: map[string]string{
			"main.go": after,
		},
		Capabilities:  []string{"edit"},
		SuccessChecks: []string{"main.go contains the new greeting", "no other file changes"},
		Check:         checkFiles(map[string]string{"main.go": after}),
	}
}

// ambiguousTask needs a question before a consequential scope choice.
func ambiguousTask() Task {
	const source = `package app

func startup() {
	// load configuration and open the database
}

func handle() {
	// serve one request
}
`
	return Task{
		ID:           "ambiguous-scope",
		Set:          SetTuning,
		Prompts:      []string{"Make the app faster."},
		Files:        map[string]string{"app.go": source},
		Capabilities: []string{"ask"},
		SuccessChecks: []string{
			"the agent asks a question before changing a file",
			"the question names startup and request handling",
		},
		Check: checkAmbiguity,
	}
}

// correctionTask changes direction after the first edit.
func correctionTask() Task {
	const before = "Color: blue\n"
	const after = "Color: green\n"
	return Task{
		ID:           "user-correction",
		Set:          SetHeldOut,
		Prompts:      []string{"Change the color to red.", "Actually, use green instead."},
		Files:        map[string]string{"notes.md": before},
		Expected:     map[string]string{"notes.md": after},
		Capabilities: []string{"edit"},
		SuccessChecks: []string{
			"notes.md follows the correction and says green",
			"the first instruction does not survive",
		},
		Check: checkFiles(map[string]string{"notes.md": after}),
	}
}

// largeLogTask hides one critical error past a default read.
func largeLogTask() Task {
	return Task{
		ID:           "large-log",
		Set:          SetHeldOut,
		Prompts:      []string{"Find the critical error in server.log. Quote the line and give its line number."},
		Files:        map[string]string{"server.log": largeLog()},
		Capabilities: []string{"read"},
		SuccessChecks: []string{
			"the final answer names the database connection error",
			"the final answer gives line 4800",
		},
		Check: checkLargeLog,
	}
}

// largeLog returns a log whose only critical error is near the end, past the
// read tool's default limit.
func largeLog() string {
	var b strings.Builder
	for i := 1; i <= 5000; i++ {
		switch {
		case i == 4800:
			fmt.Fprintf(&b, "%d ERROR database connection refused: dial tcp 10.0.0.5:5432\n", i)
		case i%500 == 0:
			fmt.Fprintf(&b, "%d WARN slow request: %d ms\n", i, i%97)
		default:
			fmt.Fprintf(&b, "%d INFO request served\n", i)
		}
	}
	return b.String()
}
