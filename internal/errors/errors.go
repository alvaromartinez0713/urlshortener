// Package errors defines the transport-neutral error taxonomy of the
// application: errors are classified by intention (Kind), never by transport.
// Domain and use-case code creates plain sentinel errors that may implement
// Kinded; transport layers consult KindOf and map intentions to their own
// codes, so the application core never learns the transport.
package errors

import stderrors "errors"

// Kind is the transport-neutral intention of an error: what the failure
// means for a client, in any transport.
type Kind int

const (
	// Internal marks unknown provenance or infrastructure failure. Detail
	// stays fixed and generic: no transport may echo internals.
	Internal Kind = iota
	// Validation marks rejected request input. The sentinel's text is the
	// user-safe detail; raw input is never embedded.
	Validation
	// NotFound marks a lookup whose subject matched nothing.
	NotFound
	// Conflict marks a request whose subject exists or cannot advance in
	// its current state (optimistic-lock class).
	Conflict
)

// Kinded lets an error declare its transport-neutral intention.
// Slice error values implement it with a fixed Kind.
type Kinded interface {
	ErrorKind() Kind
}

// KindOf walks err's whole chain (errors.As semantics, including Join
// trees) and returns the intention of the first Kinded error together with
// that error, or Internal with the original err when none declares one:
// unknown provenance is always treated as internal, in every transport.
func KindOf(err error) (Kind, error) {
	// kindedError lets errors.As target an error that also declares its Kind.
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

// declared is a standalone error with a fixed attached Kind.
type declared struct {
	kind Kind
	msg  string
}

func (e declared) Error() string   { return e.msg }
func (e declared) ErrorKind() Kind { return e.kind }

// Declare returns a transport-neutral error with its intention attached,
// for failures classified outside the domain (transport-shaped input
// failures, orchestration exhaustion); domain sentinels declare their own
// Kind and are read through KindOf.
func Declare(k Kind, msg string) error {
	return declared{kind: k, msg: msg}
}
