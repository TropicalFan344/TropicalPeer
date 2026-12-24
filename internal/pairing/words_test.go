package pairing

import (
	"errors"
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

func TestParseCode(t *testing.T) {
	for _, in := range []string{
		"7-orchid-tiger", " 7 Orchid  TIGER ", "7_orchid.tiger",
		"7–orchid—tiger", "７－ｏｒｃｈｉｄ－ｔｉｇｅｒ", "7ーorchidーtiger", "7　orchid　tiger",
	} {
		n, code, err := ParseCode(in)
		if err != nil || n != "7" || code != "7-orchid-tiger" {
			t.Errorf("%q: %q %q %v", in, n, code, err)
		}
	}
	var unknown *UnknownWordError
	if _, _, err := ParseCode("7-orchd-tiger"); !errors.As(err, &unknown) || unknown.Word != "orchd" {
		t.Errorf("a typo should be named: %v", err)
	}
	for _, in := range []string{"", "orchid-tiger", "x-orchid-tiger", "7-orchid", "7-orchid-tiger-owl", "7-orchid-t1ger"} {
		if _, _, err := ParseCode(in); err == nil || errors.As(err, &unknown) {
			t.Errorf("%q isn't a code at all: %v", in, err)
		}
	}
}
