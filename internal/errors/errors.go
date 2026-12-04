// Package errors owns the TRANSPORT-NEUTRAL error taxonomy of the whole
// application (standard v11 S9): classification by INTENTION, never by
// transport or technology. Domain and use cases create plain sentinel
// errors (each slice owns its values); any error may carry its intention
// by implementing the tiny Kinded interface. Presentation layers — HTTP
// today, a CLI or gRPC tomorrow — consult Kind(err) and map intentions to
// their own codes; the application core never learns the transport.
//
// Why not HTTP-only names: an intent (NotFound, Validation, Conflict)
// maps to a 404 problem, an exit code, or a gRPC code alike, so the
// taxonomy outlives every single delivery mechanism.
package errors

import stderrors "errors"

// Kind is the intention of an error: what the CLIENT (human or program)
// class of failure means, transport-neutral.
type Kind int

const (
	// Internal marks unknown provenance or infrastructure failure: a
	// broken dependency or a bug. Safe detail is fixed and generic —
	// nothing internal may be echoed by ANY transport.
	Internal Kind = iota
	// Validation marks rejected request input: malformed shape or
	// failed business rules. The sentinel's text is the user-safe
	// detail (fixed at review time; raw input never embedded).
	Validation
	// NotFound marks a lookup whose subject matched nothing.
	NotFound
	// Conflict marks a rejected request whose subject exists or cannot
	// be advanced in its current state (optimistic-lock class).
	Conflict
)

// Kinded lets an error declare its transport-neutral intention. Slice
// error VALUES implement it with a fixed Kind — the classification is
// downstream of the declaring site, so the taxonomy stays in sync with
// the slice's semantics through a one-line review.
type Kinded interface {
	ErrorKind() Kind
}

// KindOf walks err's whole chain (errors.As semantics, including Join
// trees) and returns the intention of the FIRST Kinded error together
// with that error, or Internal with the original err when none declares
// one: unknown provenance is always the safe internal treatment, in
// every transport.
func KindOf(err error) (Kind, error) {
	// kindedError is what errors.As can target: an error that also declares
	// its Kind.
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

// declared is a standalone error with an attached Kind: what handlers
// and transport-side failures (a malformed JSON body, a cache that Failed)
// need — there is no domain sentinel to wrap, but the intention is known.
type declared struct {
	kind Kind
	msg  string
}

func (e declared) Error() string     { return e.msg }
func (e declared) ErrorKind() Kind   { return e.kind }

// Declare returns a transport-neutral error with its intention attached.
// Use it for classification known OUTSIDE the domain (transport-shaped
// input failures, orchestration exhaustion); domain attribute rules
// declare their Kind on their own sentinels (see KindOf).
func Declare(k Kind, msg string) error {
	return declared{kind: k, msg: msg}
}
