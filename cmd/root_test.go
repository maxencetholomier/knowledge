package cmd

import (
	"slices"
	"testing"
)

func TestKeepLines(t *testing.T) {
	items := []int{1, 2, 3}
	lines := []string{"a - one", "b - two", "c - three"}

	gotItems, gotLines := keepLines(items, lines, []string{"c - three  ", "a - one", "edited line"})

	if !slices.Equal(gotItems, []int{1, 3}) || !slices.Equal(gotLines, []string{"a - one", "c - three"}) {
		t.Errorf("keepLines() = %v, %v", gotItems, gotLines)
	}
}
