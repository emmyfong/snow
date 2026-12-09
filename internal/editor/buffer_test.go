package editor

import "testing"

func TestEditingCommands(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		keys         []string
		want         string
	}{
		{"insert", "abc", []string{"a", "界", "esc"}, "a界bc"},
		{"backspace across lines", "ab\ncd", []string{"j", "i", "backspace", "esc"}, "abcd"},
		{"counted operator", "one two three four five six seven", []string{"2", "d", "3", "w"}, "seven"},
		{"change word", "one two", []string{"c", "w", "x", "esc"}, "x two"},
		{"visual delete", "αβγ", []string{"v", "l", "d"}, "γ"},
		{"line put", "a\nb\nc", []string{"y", "y", "p"}, "a\na\nb\nc"},
		{"line visual", "a\nb\nc", []string{"V", "j", "d"}, "c"},
		{"insert undo", "abc", []string{"A", "d", "e", "esc", "u"}, "abc"},
		{"redo", "abc", []string{"x", "u", "ctrl+r"}, "bc"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := New(tc.source)
			for _, k := range tc.keys {
				b.Key(k)
			}
			if got := b.Text(); got != tc.want {
				t.Fatalf("text %q want %q", got, tc.want)
			}
			if b.Dirty() != (tc.want != tc.source) {
				t.Fatal("incorrect dirty state")
			}
		})
	}
}

func TestSearchWrap(t *testing.T) {
	b := New("界 two 界")
	for i, want := range []bool{false, true} {
		found, wrapped := b.Search("界", false)
		if !found || wrapped != want {
			t.Fatalf("search %d: %t %t", i, found, wrapped)
		}
	}
}

func TestNormalMotions(t *testing.T) {
	for _, tc := range []struct {
		keys     []string
		row, col int
	}{
		{[]string{"2", "j"}, 2, 0}, {[]string{"3", "G"}, 2, 0}, {[]string{"w"}, 0, 3}, {[]string{"e"}, 0, 1}, {[]string{"$", "b"}, 0, 3}, {[]string{"G", "g", "g"}, 0, 0},
	} {
		b := New("αβ abc\n\nxyz")
		for _, k := range tc.keys {
			b.Key(k)
		}
		r, c := b.Position()
		if r != tc.row || c != tc.col {
			t.Errorf("%v: %d,%d want %d,%d", tc.keys, r, c, tc.row, tc.col)
		}
	}
}

func TestUndoRedo(t *testing.T) {
	b := New("source")
	for range 1001 {
		b.Key("A")
		b.Paste("x")
		b.Key("esc")
	}
	for range 1001 {
		b.Key("u")
	}
	if b.Text() != "sourcex" {
		t.Fatal("undo exceeded the 1000-step cap")
	}
	b.Key("ctrl+r")
	if b.Text() != "sourcexx" {
		t.Fatal("redo did not restore change")
	}
	b.Key("i")
	b.Paste("new")
	b.Key("esc")
	want := b.Text()
	b.Key("ctrl+r")
	if b.Text() != want {
		t.Fatal("redo survived a new edit")
	}
	b.MarkSaved(want)
	if b.Dirty() {
		t.Fatal("save did not clear dirty flag")
	}
	b.Key("x")
	b.Key("u")
	if b.Dirty() {
		t.Fatal("undo to saved text stayed dirty")
	}
}
