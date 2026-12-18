package auth

import "testing"

func TestCredentialOptionFromEnv(t *testing.T) {
	t.Setenv("GOOGLE_APPLICATION_CREDENTIALS", "/nonexistent/sa.json")
	opt, err := credentialOption()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if opt == nil {
		t.Fatal("expected a client option when GOOGLE_APPLICATION_CREDENTIALS is set")
	}
}

func TestCredentialOptionFallsBackToADC(t *testing.T) {
	t.Setenv("GOOGLE_APPLICATION_CREDENTIALS", "")
	opt, err := credentialOption()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if opt != nil {
		t.Fatal("expected no option so Application Default Credentials are used")
	}
}
