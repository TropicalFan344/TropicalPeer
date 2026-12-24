package pairing

import (
	"os"
	"slices"
	"strings"
	"testing"
)

// The link page refuses words that aren't in its copy of the list.
func TestPageWords(t *testing.T) {
	src, err := os.ReadFile("../../web/src/words.ts")
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(string(src), "`")
	if len(parts) != 3 {
		t.Fatal("can't find the list in web/src/words.ts")
	}
	if !slices.Equal(strings.Fields(parts[1]), words) {
		t.Fatal("web/src/words.ts and the words in code.go differ")
	}
}
