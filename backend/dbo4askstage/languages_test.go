package dbo4askstage

import (
	"errors"
	"reflect"
	"testing"
)

// fixedMessages are the only refusals: none holds a value given.
var fixedMessages = map[string]bool{
	"askstage: invalid show languages: a show has 1 to 3 languages":               true,
	"askstage: invalid show languages: a language is a lower-case ISO 639-1 code": true,
	"askstage: invalid show languages: a language is given once":                  true,
}

// Each languages rule, through ShowDbo.Validate (the record) and
// ValidateShowLanguages. Neither echoes the value it refuses.
func TestShowDbo_ValidateLanguages(t *testing.T) {
	for name, tc := range map[string]struct {
		langs []string
		ok    bool
	}{
		"one":          {[]string{"en"}, true},
		"three":        {[]string{"en", "de", "pt"}, true},
		"four":         {[]string{"en", "de", "fr", "pt"}, false},
		"none (nil)":   {nil, false},
		"empty":        {[]string{}, false},
		"too many":     {[]string{"en", "de", "fr", "es", "pt", "it"}, false},
		"unknown code": {[]string{"en", "xq"}, false},
		"upper case":   {[]string{"EN"}, false},
		"region":       {[]string{"pt-BR"}, false},
		"three letter": {[]string{"eng"}, false},
		"blank":        {[]string{""}, false},
		"duplicate":    {[]string{"de", "en", "de"}, false},
	} {
		err := (&ShowDbo{Languages: tc.langs}).Validate()
		if tc.ok != (err == nil) || (err != nil && !errors.Is(err, ErrInvalidLanguages)) {
			t.Fatalf("%s: Validate = %v", name, err)
		}
		if err != nil && !fixedMessages[err.Error()] {
			t.Fatalf("%s: %q is not one of the fixed messages (no value is echoed)", name, err)
		}
	}
	if len(ShowLanguageCodes) != 183 || !ShowLanguageCodes["pt"] || ShowLanguageCodes["sh"] {
		t.Fatalf("the allow-list has %d codes, want ISO 639-1's 183 current ones", len(ShowLanguageCodes))
	}
	if ValidateShowLanguage(DefaultShowLanguage) != nil || MaxShowLanguages != 3 || MinShowLanguages != 1 {
		t.Fatal("the default language or the limits changed")
	}
}

func TestNormalizeShowLanguages(t *testing.T) {
	if NormalizeShowLanguages(nil) != nil {
		t.Fatal("nil is not kept")
	}
	got := NormalizeShowLanguages([]string{"PT", "en", "pt", "De", "EN"})
	if !reflect.DeepEqual(got, []string{"pt", "en", "de"}) {
		t.Fatalf("normalised = %v", got)
	}
	if got := NormalizeShowLanguages([]string{}); got == nil || len(got) != 0 {
		t.Fatalf("empty = %#v", got)
	}
}

func TestShowDbo_LanguagesReads(t *testing.T) {
	old := &ShowDbo{}
	if got := old.LanguagesOrNone(); got == nil || len(got) != 0 {
		t.Fatalf("old record = %#v", got)
	}
	s := &ShowDbo{Languages: []string{"de", "en"}}
	got := s.LanguagesOrNone()
	got[0] = "fr" // a copy: the answer cannot change the record
	if s.Languages[0] != "de" {
		t.Fatalf("record = %v", s.Languages)
	}
}

func TestDefaultShowLanguageFor(t *testing.T) {
	for in, want := range map[string]string{"": "en", "de": "de", "PT-br": "pt", " fr ": "fr", "xx": "en", "zz-ZZ": "en", "en-US": "en"} {
		if got := DefaultShowLanguageFor(in); got != want {
			t.Fatalf("DefaultShowLanguageFor(%q) = %q, want %q", in, got, want)
		}
	}
}
