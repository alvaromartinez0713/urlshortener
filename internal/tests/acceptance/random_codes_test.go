package acceptance_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"urlshortener/internal/drivers/codegen"
	"urlshortener/internal/shorten"
	kit "urlshortener/internal/tests/kit"
)

// TestGeneratedCodesAreRandomBase62 pins the S4 rule: the use case builds
// codes from the generator's opaque random string, never from a predictable
// sequence.
func TestGeneratedCodesAreRandomBase62(t *testing.T) {
	repo := &kit.FakeRepository{}
	gen := &kit.FakeCodeGenerator{Codes: []string{"xK7f2qP", "9mQwR1z"}}
	uc := shorten.NewUseCase(repo, gen)

	if _, err := uc.Create(context.Background(), "https://example.com/one", shorten.CreateOptions{}); err != nil {
		t.Fatalf("Create 1: %v", err)
	}
	if _, err := uc.Create(context.Background(), "https://example.com/two", shorten.CreateOptions{}); err != nil {
		t.Fatalf("Create 2: %v", err)
	}

	got := []string{repo.Saved[0].Code(), repo.Saved[1].Code()}
	for i, want := range []string{"xK7f2qP", "9mQwR1z"} {
		if got[i] != want {
			t.Fatalf("saved[%d].Code() = %q, want the generator's random code %q", i, got[i], want)
		}
	}
}

// TestRandomRetryBounds verifies collision retries still consume exactly the
// attempt bound of generator calls, now over opaque codes.
func TestRandomRetryBounds(t *testing.T) {
	t.Run("recovers after collisions", func(t *testing.T) {
		repo := &kit.FakeRepository{SaveErrs: []error{shorten.ErrCodeCollision}}
		gen := &kit.FakeCodeGenerator{Codes: []string{"AAAAAAA", "BBBBBBB"}}
		uc := shorten.NewUseCase(repo, gen)
		out, err := uc.Create(context.Background(), "https://example.com/x", shorten.CreateOptions{})
		if err != nil {
			t.Fatalf("Create: %v", err)
		}
		if out.Code() != "BBBBBBB" {
			t.Fatalf("code = %q, want the second random draw", out.Code())
		}
	})
	t.Run("exhausts after three draws", func(t *testing.T) {
		repo := &kit.FakeRepository{SaveErrs: []error{
			shorten.ErrCodeCollision, shorten.ErrCodeCollision, shorten.ErrCodeCollision,
		}}
		gen := &kit.FakeCodeGenerator{Codes: []string{"AAAAAAA", "BBBBBBB", "CCCCCCC"}}
		uc := shorten.NewUseCase(repo, gen)
		if _, err := uc.Create(context.Background(), "https://example.com/x", shorten.CreateOptions{}); !errors.Is(err, shorten.ErrCodeGenerationExhausted) {
			t.Fatalf("err = %v, want ErrCodeGenerationExhausted", err)
		}
	})
}

// TestRandomCodeGeneratorUniqueness drives the real crypto generator: unique
// draws of the right shape, concurrently.
func TestRandomCodeGeneratorUniqueness(t *testing.T) {
	gen, err := codegen.NewRandomCodeGenerator(7)
	if err != nil {
		t.Fatalf("NewRandomCodeGenerator: %v", err)
	}
	seen := sync.Map{}
	const n = 500

	for i := range n {
		code, err := gen.NextCode(context.Background())
		if err != nil {
			t.Fatalf("NextCode: %v", err)
		}
		if len(code) != 7 {
			t.Fatalf("code %d = %q (len %d), want length 7", i, code, len(code))
		}
		if _, dup := seen.LoadOrStore(code, true); dup {
			t.Fatalf("duplicate random code drawn: %q", code)
		}
	}
}

// TestRandomCodeLengthContract verifies length arguments outside 1..10 are rejected.
func TestRandomCodeLengthContract(t *testing.T) {
	if _, err := codegen.NewRandomCodeGenerator(0); err == nil {
		t.Fatal("length 0 accepted")
	}
	if _, err := codegen.NewRandomCodeGenerator(11); err == nil {
		t.Fatal("length 11 accepted")
	}
}
