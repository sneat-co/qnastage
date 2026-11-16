package dbo4askstage

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// The show's languages (the owner, 2026-11-16: "Show must have language
// settings and be filterable by language"): 1 to 3 lower-case ISO 639-1
// codes, the base of a BCP 47 tag ("en", "de", "pt"), without repeats, the
// first being the show's primary language. A show stored before this field
// existed has none and reads as "not set"; it is not migrated.
const (
	MinShowLanguages = 1
	MaxShowLanguages = 3
	// DefaultShowLanguage is a new show's language when its request names
	// none and the creator's interface language is unknown or not on the
	// allow-list.
	DefaultShowLanguage = "en"
)

// ShowLanguageCodes is the fixed allow-list: the 183 current ISO 639-1
// codes. No other value is a show language.
var ShowLanguageCodes = func() map[string]bool {
	codes := map[string]bool{}
	for _, c := range strings.Fields(`aa ab ae af ak am an ar as av ay az ba be bg bi bm bn bo br bs ca ce
		ch co cr cs cu cv cy da de dv dz ee el en eo es et eu fa ff fi fj fo fr fy ga gd gl gn gu gv ha he
		hi ho hr ht hu hy hz ia id ie ig ii ik io is it iu ja jv ka kg ki kj kk kl km kn ko kr ks ku kv kw
		ky la lb lg li ln lo lt lu lv mg mh mi mk ml mn mr ms mt my na nb nd ne ng nl nn no nr nv ny oc oj
		om or os pa pi pl ps pt qu rm rn ro ru rw sa sc sd se sg si sk sl sm sn so sq sr ss st su sv sw ta
		te tg th ti tk tl tn to tr ts tt tw ty ug uk ur uz ve vi vo wa wo xh yi yo za zh zu`) {
		codes[c] = true
	}
	return codes
}()

// ErrInvalidLanguages is every refusal of a languages value. Its messages
// never hold the value given.
var ErrInvalidLanguages = errors.New("askstage: invalid show languages")

// ValidateShowLanguage refuses a code that is not on the allow-list (which
// holds lower-case codes only).
func ValidateShowLanguage(code string) error {
	if !ShowLanguageCodes[code] {
		return fmt.Errorf("%w: a language is a lower-case ISO 639-1 code", ErrInvalidLanguages)
	}
	return nil
}

// ValidateShowLanguages enforces every rule of a show's languages: 1 to 3
// codes, each on the allow-list (so lower case), none repeated.
func ValidateShowLanguages(languages []string) error {
	if n := len(languages); n < MinShowLanguages || n > MaxShowLanguages {
		return fmt.Errorf("%w: a show has %d to %d languages", ErrInvalidLanguages, MinShowLanguages, MaxShowLanguages)
	}
	for i, code := range languages {
		if err := ValidateShowLanguage(code); err != nil {
			return err
		}
		if slices.Contains(languages[:i], code) {
			return fmt.Errorf("%w: a language is given once", ErrInvalidLanguages)
		}
	}
	return nil
}

// NormalizeShowLanguages lower-cases each code and drops repeats, keeping
// the first occurrence and the order. It checks nothing: the result is then
// validated. nil stays nil.
func NormalizeShowLanguages(languages []string) []string {
	if languages == nil {
		return nil
	}
	out := make([]string, 0, len(languages))
	for _, code := range languages {
		code = strings.ToLower(code)
		if !slices.Contains(out, code) {
			out = append(out, code)
		}
	}
	return out
}

// DefaultShowLanguageFor is the language a new show takes when its request
// names none: the creator's interface language when it is on the allow-list
// (any case, a region subtag is cut), else DefaultShowLanguage.
func DefaultShowLanguageFor(interfaceLanguage string) string {
	code, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(interfaceLanguage)), "-")
	if ShowLanguageCodes[code] {
		return code
	}
	return DefaultShowLanguage
}

// Validate checks the show record before it is written. It enforces the
// languages rules (the owner, 2026-11-16); the other fields are checked by
// the steps that set them. Neither dalgo2firestore nor dalgo2memory calls it
// on writes: create (facade insertShow) and edit (facade writeShow) call it
// themselves. A record stored before languages existed is never written
// whole again by any step.
func (s *ShowDbo) Validate() error {
	return ValidateShowLanguages(s.Languages)
}

// LanguagesOrNone is the show's languages as answered: never nil, empty for
// a show stored before languages existed ("not set").
func (s *ShowDbo) LanguagesOrNone() []string {
	return append([]string{}, s.Languages...)
}
