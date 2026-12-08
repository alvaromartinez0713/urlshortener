// Package errors defines the transport-neutral error taxonomy of the application.
package errors

import stderrors "errors"

// Kind is the transport-neutral intention of an error.
type Kind int

const (
	// Internal is the kind for unknown provenance or infrastructure failure.
	Internal Kind = iota
	// Validation is the kind for rejected request input.
	Validation
	// NotFound is the kind for a lookup whose subject matched nothing.
	NotFound
	// Gone is the kind for a subject that existed but is no longer available.
	Gone
	// Unauthorized is the kind for requests missing valid credentials.
	Unauthorized
	// RateLimited is the kind for requests exceeding their quota.
	RateLimited
)

// Kinded lets an error declare its transport-neutral intention.
type Kinded interface {
	ErrorKind() Kind
}

// KindOf returns the kind of the first Kinded error in err's chain, or Internal and the original error when none declares one.
func KindOf(err error) (Kind, error) {
	type kindedError interface {
		Kinded
		error
	}

	var k kindedError
	if err == nil || !stderrors.As(err, &k) {
		return Internal, err
	}
	return k.ErrorKind(), k
}

type declared struct {
	kind Kind
	msg  string
}

func (e declared) Error() string   { return e.msg }
func (e declared) ErrorKind() Kind { return e.kind }

// Declare returns a transport-neutral error with its intention attached.
func Declare(k Kind, msg string) error {
	return declared{kind: k, msg: msg}
}
