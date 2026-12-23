package auth

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeCreds(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "creds.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCredentialOptionSupportedTypes(t *testing.T) {
	for _, typ := range []string{"service_account", "authorized_user", "impersonated_service_account", "external_account"} {
		t.Run(typ, func(t *testing.T) {
			t.Setenv("GOOGLE_APPLICATION_CREDENTIALS", writeCreds(t, `{"type":"`+typ+`"}`))
			opt, err := credentialOption()
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if opt == nil {
				t.Fatal("expected a client option")
			}
		})
	}
}

func TestCredentialOptionInvalid(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "absent.json")
	cases := map[string]string{
		"unknown type": writeCreds(t, `{"type":"mystery","private_key":"SECRET-VALUE"}`),
		"missing type": writeCreds(t, `{"private_key":"SECRET-VALUE"}`),
		"not json":     writeCreds(t, `SECRET-VALUE`),
		"no file":      missing,
	}
	for name, path := range cases {
		t.Run(name, func(t *testing.T) {
			t.Setenv("GOOGLE_APPLICATION_CREDENTIALS", path)
			opt, err := credentialOption()
			if opt != nil || err == nil {
				t.Fatalf("expected an error and no option, got %v, %v", opt, err)
			}
			var ve *ValidationError
			if !errors.As(err, &ve) || ve.ExitCode() != 3 {
				t.Fatalf("expected ValidationError with exit 3, got %v", err)
			}
			if strings.Contains(err.Error(), "SECRET-VALUE") {
				t.Fatal("error leaks file content")
			}
			if name != "no file" && !strings.Contains(err.Error(), "service_account") {
				t.Fatalf("error should name supported types: %v", err)
			}
		})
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
