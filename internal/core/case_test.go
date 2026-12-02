package core

import "testing"

func TestPinnedUnicodeNormalization(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"Ä", "a\u0308"},
		{"É", "e\u0301"},
		{"Straße", "straße"},
		{"A\u0301\u0327", "a\u0327\u0301"},
		{"각", "\u1100\u1161\u11a8"},
		{"\U00010400", "\U00010400"},
		{"\xffA", "\xffa"},
	} {
		if got := CaseUnicodeInsensitive.Fold(tc.input); got != tc.want {
			t.Errorf("fold %q = %q, want %q", tc.input, got, tc.want)
		}
		if got := CaseUnicodeInsensitive.Fold(tc.want); got != tc.want {
			t.Errorf("fold is not idempotent: %q => %q", tc.want, got)
		}
	}
	if CaseInsensitive.Fold("Ä") == CaseInsensitive.Fold("ä") {
		t.Fatal("Latin-1 byte mode decoded UTF-8")
	}
	if CaseInsensitive.Fold("\xc0.TXT") != "\xe0.txt" {
		t.Fatal("Latin-1 upper/lower bytes did not fold")
	}
}

func TestPinnedFilenameComposition(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"e\u0301.txt", "é.txt"},
		{"\u1100\u1161\u11a8", "각"},
		{"\u0301e\u0301", "\u0301e\u0301"},
		{"\xffe\u0301", "\xffe\u0301"},
	} {
		if got := composeFilename(tc.input); got != tc.want {
			t.Errorf("compose %q = %q, want %q", tc.input, got, tc.want)
		}
	}
	for _, s := range []string{"\xff", "\xed\xa0\x80", "\xef\xbf\xbe", "a\uffff", "\x00", "\xc0\x80", "\xe0\x9f\xbf", "\xf4\x90\x80\x80", "\xf8\x90\x80\x80", "\xe2\x82"} {
		if validUnicodeFilename(s) {
			t.Errorf("invalid filename accepted: %q", s)
		}
	}
	for _, s := range []string{"", "\x7f", "\u0080", "\ud7ff", "\ue000", "\ufffd", "\U00010000", "\U0010ffff"} {
		if !validUnicodeFilename(s) {
			t.Errorf("valid filename rejected: %q", s)
		}
	}
}
