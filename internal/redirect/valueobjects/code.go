// Package valueobjects holds the redirect slice's value objects.
package valueobjects

const codeAlphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

// IsPossible reports whether code could exist in the system.
func IsPossible(code string) bool {
	if code == "" {
		return false
	}
	for i := 0; i < len(code); i++ {
		if !containsRune(codeAlphabet, rune(code[i])) {
			return false
		}
	}
	return true
}

func containsRune(alphabet string, r rune) bool {
	for _, a := range alphabet {
		if a == r {
			return true
		}
	}
	return false
}
