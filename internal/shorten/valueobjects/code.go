package valueobjects

import (
	"fmt"
	"strings"

	kinds "urlshortener/internal/errors"
)

const (
	base62Alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

	// Base62Base is the radix of the Base62 alphabet.
	Base62Base = uint64(len(base62Alphabet))

	errInvalidCodeShape = shapeError("the provided value is not a valid short code")
)

type shapeError string

func (e shapeError) Error() string         { return string(e) }
func (e shapeError) ErrorKind() kinds.Kind { return kinds.Validation }

// Base62Encode renders a sequence value as its Base62 string, returning "0" for zero.
func Base62Encode(value uint64) string {
	if value == 0 {
		return string(base62Alphabet[0])
	}

	digits := make([]byte, 0, 11)
	for value > 0 {
		digits = append(digits, base62Alphabet[value%Base62Base])
		value /= Base62Base
	}

	for i, j := 0, len(digits)-1; i < j; i, j = i+1, j-1 {
		digits[i], digits[j] = digits[j], digits[i]
	}
	return string(digits)
}

// Base62Alphabet returns the alphabet the encoder shares with the random code
// generator, so both read from a single source instead of keeping copies.
func Base62Alphabet() string { return base62Alphabet }

// IsPossibleCode reports whether code could have been produced by Base62Encode.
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

// ValidateShape returns nil when code could have been produced by Base62Encode, and a Kinded error otherwise.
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

// String returns the validated code text.
func (c Code) String() string { return c.value }

// NewCodeFromSequenceOutput builds a Code from the output of Base62Encode without re-validating.
func NewCodeFromSequenceOutput(encoded string) Code { return Code{value: encoded} }

// NewCodeStored builds a Code from a stored value without re-validating.
func NewCodeStored(storedValue string) Code { return Code{value: storedValue} }
