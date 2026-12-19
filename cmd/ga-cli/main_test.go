package main

import (
	"errors"
	"fmt"
	"testing"

	"github.com/nicolasacchi/ga-cli/internal/auth"
	"google.golang.org/api/googleapi"
)

func TestExitCode(t *testing.T) {
	cases := map[int]int{401: 2, 403: 2, 400: 3, 409: 3, 422: 3, 404: 4, 429: 5, 500: 1, 200: 1}
	for code, want := range cases {
		if got := exitCode(&googleapi.Error{Code: code}); got != want {
			t.Errorf("exitCode(googleapi %d) = %d, want %d", code, got, want)
		}
	}
	if got := exitCode(errors.New("plain")); got != 1 {
		t.Errorf("non-googleapi error should exit 1, got %d", got)
	}
}

func TestExitCodeCredentialsValidation(t *testing.T) {
	err := fmt.Errorf("credentials: %w", &auth.ValidationError{Msg: "x"})
	if got := exitCode(err); got != 3 {
		t.Errorf("credentials validation error should exit 3, got %d", got)
	}
}
