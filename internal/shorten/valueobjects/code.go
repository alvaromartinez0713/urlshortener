package valueobjects

import (
	"fmt"
	"strings"

	kinds "urlshortener/internal/errors"
)

// Code is the short identifier of a ShortURL, over the Base62 alphabet
// defined by the same rule that generates codes: a value object
// carrying shape knowledge only — no sequence source and no storage.
//
// The alphabet constant lives here because the encoding rule and the
// shape rule must never drift; both are attribute rules of this slice.
const (
	base62Alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

	// Base62Base is the radix of the alphabet.
	Base62Base = uint64(len(base62Alphabet))

	// errInvalidCodeShape is user-safe fixed text; raw input never reaches
	// the message (S25). Wrapping embeds it for logs only.
	errInvalidCodeShape = shapeError("the provided value is not a valid short code")
)

// shapeError is the Kinded failure of a code-shape rule: fixed text;
// raw offending input travels only in wrapped chains (logs).
type shapeError string

func (e shapeError) Error() string         { return string(e) }
func (e shapeError) ErrorKind() kinds.Kind { return kinds.Validation }

// DecodeOrShape (inline encoding helper comment) — Base62Encode renders a
// sequence value as a Base62 string over base62Alphabet.
//
// Encoding choice, documented: Base62Encode(0) returns "0" — a non-empty
// single-character code. An empty string would force callers to special
// case zero and would make an empty code a valid (and confusing) URL
// suffix.
//
// This is a pure function of its input: no randomness, no clock, no I/O.
// The same sequence value always yields the same code, which is what
// makes the uniqueness story (sequence + unique index) sound.
func Base62Encode(value uint64) string {
	if value == 0 {
		return string(base62Alphabet[0])
	}

	digits := make([]byte, 0, 11) // max uint64 needs 11 base62 digits
	for value > 0 {
		digits = append(digits, base62Alphabet[value%Base62Base])
		value /= Base62Base
	}

	// Digits were produced least-significant first; reverse in place.
	for i, j := 0, len(digits)-1; i < j; i, j = i+1, j-1 {
		digits[i], digits[j] = digits[j], digits[i]
	}
	return string(digits)
}

// IsPossibleCode reports whether code could have been produced by
// Base62Encode: non-empty and entirely over base62Alphabet. It is THE
// shape predicate of the slice: consumers call it instead of duplicating
// the alphabet (drift is prevented by definition — same constant).
func IsPossibleCode(code string) bool {
	if code == "" {
		return false
	}
	for i := 0; i < len(code); i++ {
		if !strings.ContainsRune(base62Alphabet, rune(code[i])) {
			return false
		}
	}
	return true
}

// ValidateShape returns a nil error when code could have been produced by
// Base62Encode, and a Kinded shapeError otherwise. It is the error side
// of the shape predicate for callers that need to attach a failure (the
// predicate alone is cheaper for boolean fast paths).
func ValidateShape(code string) error {
	if IsPossibleCode(code) {
		return nil
	}
	return fmt.Errorf("%w (code %q)", errInvalidCodeShape, code)
}

// Code is the sealed value object form of a valid code string.
type Code struct {
	value string
}

// NewCode validates the shape rule and returns the value object.
func NewCode(raw string) (Code, error) {
	if err := ValidateShape(raw); err != nil {
		return Code{}, err
	}
	return Code{value: raw}, nil
}

// String returns the validated code text. Immutable.
func (c Code) String() string { return c.value }

// NewCodeFromSequenceOutput builds a Code from a string that IS the output
// of Base62Encode: trusted by construction — the alphabet rule cannot
// fail on the encoder's own output.
func NewCodeFromSequenceOutput(encoded string) Code { return Code{value: encoded} }

// NewCodeStored builds a Code from a stored value (trusted rehydration);
// shape is assumed from the write-time rules.
func NewCodeStored(storedValue string) Code { return Code{value: storedValue} }
