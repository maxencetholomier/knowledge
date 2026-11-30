package anki

import (
	"strings"
	"testing"
)

func TestHighlightCodeBlockInvalidSyntaxHasNoErrorStyle(t *testing.T) {
	got := HighlightCodeBlock("GET /users/123\n{\"id\": 123}\n", "json")

	if strings.Contains(got, "#82071e") {
		t.Errorf("HighlightCodeBlock() styles invalid tokens as errors:\n%s", got)
	}
}
