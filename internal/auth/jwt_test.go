package auth

import (
	"testing"
	"time"

	"github.com/xm-companies/company-service/internal/config"
	"github.com/xm-companies/company-service/internal/domain"
)

func TestLoginAndValidate(t *testing.T) {
	svc := NewTokenService(config.AuthConfig{
		JWTSecret: "test-secret",
		TokenTTL:  time.Hour,
		Users:     []config.User{{Username: "admin", Password: "secret"}},
	})

	token, err := svc.Login("admin", "secret")
	if err != nil {
		t.Fatalf("login: %v", err)
	}

	claims, err := svc.Validate(token)
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	if claims.Username != "admin" {
		t.Fatalf("username = %q", claims.Username)
	}
}

func TestLoginInvalidCredentials(t *testing.T) {
	svc := NewTokenService(config.AuthConfig{
		JWTSecret: "test-secret",
		TokenTTL:  time.Hour,
		Users:     []config.User{{Username: "admin", Password: "secret"}},
	})

	_, err := svc.Login("admin", "wrong")
	if err != domain.ErrInvalidCredentials {
		t.Fatalf("expected invalid credentials, got %v", err)
	}
}

func TestExtractBearer(t *testing.T) {
	token, err := ExtractBearer("Bearer abc.def.ghi")
	if err != nil {
		t.Fatalf("extract: %v", err)
	}
	if token != "abc.def.ghi" {
		t.Fatalf("token = %q", token)
	}

	if _, err := ExtractBearer("Basic x"); err == nil {
		t.Fatal("expected error")
	}
}
