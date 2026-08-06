package config

import (
	"testing"
	"time"
)

func TestLoadDurations(t *testing.T) {
	cfg, err := Load("../../configs/config.yaml")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Auth.TokenTTL != 24*time.Hour {
		t.Fatalf("token_ttl = %v", cfg.Auth.TokenTTL)
	}
	if cfg.Server.ReadTimeout != 10*time.Second {
		t.Fatalf("read_timeout = %v", cfg.Server.ReadTimeout)
	}
	if cfg.Database.ConnMaxLifetime != 30*time.Minute {
		t.Fatalf("conn_max_lifetime = %v", cfg.Database.ConnMaxLifetime)
	}
}
