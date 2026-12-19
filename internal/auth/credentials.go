package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"

	analyticsadmin "google.golang.org/api/analyticsadmin/v1beta"
	analyticsdata "google.golang.org/api/analyticsdata/v1beta"
	"google.golang.org/api/option"
)

// ValidationError reports unusable credentials configuration. It exits with
// the fleet validation code (3).
type ValidationError struct{ Msg string }

func (e *ValidationError) Error() string { return e.Msg }

// ExitCode is the fleet exit code for validation errors.
func (e *ValidationError) ExitCode() int { return 3 }

// supportedTypes maps the "type" field of a Google credentials file to the
// option constant. Only the types exported by google.golang.org/api/option.
var supportedTypes = map[string]option.CredentialsType{
	"service_account":              option.ServiceAccount,
	"authorized_user":              option.AuthorizedUser,
	"impersonated_service_account": option.ImpersonatedServiceAccount,
	"external_account":             option.ExternalAccount,
}

const supportedTypesList = "service_account, authorized_user, impersonated_service_account, external_account"

// credentialsType reads the "type" field of the JSON credentials file at path.
// The file content is never included in errors.
func credentialsType(path string) (option.CredentialsType, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", &ValidationError{Msg: "cannot read GOOGLE_APPLICATION_CREDENTIALS file: " + pathError(err)}
	}
	var f struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(data, &f); err != nil {
		return "", &ValidationError{Msg: "GOOGLE_APPLICATION_CREDENTIALS file is not valid JSON; supported credential types: " + supportedTypesList}
	}
	t, ok := supportedTypes[f.Type]
	if !ok {
		if f.Type == "" {
			return "", &ValidationError{Msg: `credentials file has no "type" field; supported credential types: ` + supportedTypesList}
		}
		return "", &ValidationError{Msg: fmt.Sprintf("unsupported credentials type %q; supported credential types: %s", f.Type, supportedTypesList)}
	}
	return t, nil
}

func pathError(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	return "read failed"
}

func credentialOption() (option.ClientOption, error) {
	path := os.Getenv("GOOGLE_APPLICATION_CREDENTIALS")
	if path == "" {
		// Fall back to Application Default Credentials
		return nil, nil
	}
	t, err := credentialsType(path)
	if err != nil {
		return nil, err
	}
	return option.WithAuthCredentialsFile(t, path), nil
}

func NewAnalyticsDataService(ctx context.Context) (*analyticsdata.Service, error) {
	opt, err := credentialOption()
	if err != nil {
		return nil, fmt.Errorf("credentials: %w", err)
	}
	var opts []option.ClientOption
	if opt != nil {
		opts = append(opts, opt)
	}
	svc, err := analyticsdata.NewService(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("analytics data service: %w", err)
	}
	return svc, nil
}

func NewAnalyticsAdminService(ctx context.Context) (*analyticsadmin.Service, error) {
	opt, err := credentialOption()
	if err != nil {
		return nil, fmt.Errorf("credentials: %w", err)
	}
	var opts []option.ClientOption
	if opt != nil {
		opts = append(opts, opt)
	}
	svc, err := analyticsadmin.NewService(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("analytics admin service: %w", err)
	}
	return svc, nil
}
