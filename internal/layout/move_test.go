package layout

import (
	"errors"
	"reflect"
	"testing"
)

func TestMoveBeside(t *testing.T) {
	for _, tt := range []struct {
		name string
		dir  Direction
		want *Node
	}{
		{"left", Left, h(half, leaf(2), h(half, leaf(1), leaf(3)))},
		{"right", Right, h(half, leaf(2), h(half, leaf(3), leaf(1)))},
		{"above", Up, h(half, leaf(2), v(half, leaf(1), leaf(3)))},
		{"below", Down, h(half, leaf(2), v(half, leaf(3), leaf(1)))},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tree := &Tree{Root: h(half, v(half, leaf(1), leaf(2)), leaf(3)), Zoomed: 1}
			if err := tree.Move(1, 3, tt.dir); err != nil {
				t.Fatal(err)
			}
			want := &Tree{Root: tt.want}
			if !reflect.DeepEqual(tree, want) || !reflect.DeepEqual(Rects(tree, 80, 24), Rects(want, 80, 24)) {
				t.Fatalf("unexpected tree or geometry: %+v", tree)
			}
		})
	}
}

func TestMoveSameSpot(t *testing.T) {
	tree := &Tree{Root: h([]float64{0.3, 0.7}, leaf(1), leaf(2)), Zoomed: 2}
	want := tree.clone()
	for _, move := range []func() error{
		func() error { return tree.MoveWithin(1, 2, Left, 80, 24) },
		func() error { return tree.MoveToEdgeWithin(1, Left, 80, 24) },
	} {
		if err := move(); err != nil || !reflect.DeepEqual(tree, want) {
			t.Fatalf("same place changed the tree: %v, %+v", err, tree)
		}
	}
}

func TestMoveRefusesWithoutChangingTree(t *testing.T) {
	tree := &Tree{Root: v(half, leaf(1), leaf(2)), Zoomed: 1}
	want := tree.clone()
	for _, tt := range []struct {
		move func() error
		err  error
	}{
		{func() error { return tree.Move(1, 1, Left) }, ErrSamePane},
		{func() error { return tree.Move(9, 2, Left) }, ErrNotFound},
		{func() error { return tree.Move(1, 9, Left) }, ErrNotFound},
		{func() error { return tree.Move(1, 2, 0) }, ErrInvalidDirection},
		{func() error { return tree.MoveWithin(1, 2, Left, 19, 3) }, ErrTooSmall},
		{func() error { return tree.MoveToEdgeWithin(1, Right, 19, 3) }, ErrTooSmall},
		{func() error { return New(1).MoveToEdgeWithin(1, Left, 80, 24) }, ErrLastPane},
	} {
		if err := tt.move(); !errors.Is(err, tt.err) || !reflect.DeepEqual(tree, want) {
			t.Fatalf("move returned %v, want %v and an unchanged tree", err, tt.err)
		}
	}
}

func TestMoveToEdge(t *testing.T) {
	tree := &Tree{Root: h(half, v(half, leaf(1), leaf(2)), leaf(3)), Zoomed: 2}
	if err := tree.MoveToEdgeWithin(2, Down, 80, 24); err != nil {
		t.Fatal(err)
	}
	want := &Tree{Root: v(half, h(half, leaf(1), leaf(3)), leaf(2))}
	if !reflect.DeepEqual(tree, want) || Rects(tree, 80, 24).Panes[2] != (Rect{Y: 13, W: 80, H: 11}) {
		t.Fatalf("edge move left an unexpected layout: %+v", Rects(tree, 80, 24))
	}
}
