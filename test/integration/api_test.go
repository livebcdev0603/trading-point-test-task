//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/segmentio/kafka-go"

	"github.com/xm-companies/company-service/internal/auth"
	"github.com/xm-companies/company-service/internal/config"
	"github.com/xm-companies/company-service/internal/domain"
	"github.com/xm-companies/company-service/internal/events"
	"github.com/xm-companies/company-service/internal/handler"
	"github.com/xm-companies/company-service/internal/middleware"
	"github.com/xm-companies/company-service/internal/migrate"
	"github.com/xm-companies/company-service/internal/repository/postgres"
	"github.com/xm-companies/company-service/internal/service"
)

func TestCompanyAPI(t *testing.T) {
	server, token, cleanup := setupAPI(t, events.NoopProducer{})
	defer cleanup()

	name := uniqueName("Co")
	body := map[string]any{
		"name":                name,
		"description":         "integration test company",
		"amount_of_employees": 25,
		"registered":          true,
		"type":                "Corporations",
	}

	createResp := doJSON(t, http.MethodPost, server.URL+"/api/v1/companies", body, token)
	if createResp.StatusCode != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", createResp.StatusCode, createResp.Body)
	}

	var created domain.Company
	if err := json.Unmarshal([]byte(createResp.Body), &created); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	if created.ID == uuid.Nil || created.Name != name {
		t.Fatalf("unexpected company: %+v", created)
	}

	getResp := doJSON(t, http.MethodGet, server.URL+"/api/v1/companies/"+created.ID.String(), nil, "")
	if getResp.StatusCode != http.StatusOK {
		t.Fatalf("get status = %d", getResp.StatusCode)
	}

	unauth := doJSON(t, http.MethodPost, server.URL+"/api/v1/companies", body, "")
	if unauth.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", unauth.StatusCode)
	}

	patchBody := map[string]any{"amount_of_employees": 30}
	patchResp := doJSON(t, http.MethodPatch, server.URL+"/api/v1/companies/"+created.ID.String(), patchBody, token)
	if patchResp.StatusCode != http.StatusOK {
		t.Fatalf("patch status = %d, body = %s", patchResp.StatusCode, patchResp.Body)
	}

	delResp := doJSON(t, http.MethodDelete, server.URL+"/api/v1/companies/"+created.ID.String(), nil, token)
	if delResp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete status = %d", delResp.StatusCode)
	}

	missing := doJSON(t, http.MethodGet, server.URL+"/api/v1/companies/"+created.ID.String(), nil, "")
	if missing.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", missing.StatusCode)
	}
}

func TestCompanyValidationAndAuthEdges(t *testing.T) {
	server, token, cleanup := setupAPI(t, events.NoopProducer{})
	defer cleanup()

	cases := []struct {
		name   string
		method string
		path   string
		body   any
		token  string
		want   int
	}{
		{
			name: "create without auth", method: http.MethodPost, path: "/api/v1/companies",
			body: map[string]any{"name": "X", "amount_of_employees": 1, "registered": true, "type": "Corporations"},
			want: http.StatusUnauthorized,
		},
		{
			name: "bad jwt", method: http.MethodPost, path: "/api/v1/companies",
			body:  map[string]any{"name": "X", "amount_of_employees": 1, "registered": true, "type": "Corporations"},
			token: "not.a.jwt", want: http.StatusUnauthorized,
		},
		{
			name: "empty name", method: http.MethodPost, path: "/api/v1/companies", token: token,
			body: map[string]any{"name": "", "amount_of_employees": 1, "registered": true, "type": "Corporations"},
			want: http.StatusBadRequest,
		},
		{
			name: "name too long", method: http.MethodPost, path: "/api/v1/companies", token: token,
			body: map[string]any{"name": "1234567890123456", "amount_of_employees": 1, "registered": true, "type": "Corporations"},
			want: http.StatusBadRequest,
		},
		{
			name: "missing employees", method: http.MethodPost, path: "/api/v1/companies", token: token,
			body: map[string]any{"name": "NoEmp", "registered": true, "type": "Corporations"},
			want: http.StatusBadRequest,
		},
		{
			name: "negative employees", method: http.MethodPost, path: "/api/v1/companies", token: token,
			body: map[string]any{"name": "Neg", "amount_of_employees": -1, "registered": true, "type": "Corporations"},
			want: http.StatusBadRequest,
		},
		{
			name: "missing registered", method: http.MethodPost, path: "/api/v1/companies", token: token,
			body: map[string]any{"name": "NoReg", "amount_of_employees": 1, "type": "Corporations"},
			want: http.StatusBadRequest,
		},
		{
			name: "invalid type", method: http.MethodPost, path: "/api/v1/companies", token: token,
			body: map[string]any{"name": "BadT", "amount_of_employees": 1, "registered": true, "type": "LLC"},
			want: http.StatusBadRequest,
		},
		{
			name: "description too long", method: http.MethodPost, path: "/api/v1/companies", token: token,
			body: map[string]any{"name": "LongD", "description": strings.Repeat("d", 3001), "amount_of_employees": 1, "registered": true, "type": "Corporations"},
			want: http.StatusBadRequest,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := doJSON(t, tc.method, server.URL+tc.path, tc.body, tc.token)
			if resp.StatusCode != tc.want {
				t.Fatalf("status = %d, want %d, body = %s", resp.StatusCode, tc.want, resp.Body)
			}
		})
	}

	base := uniqueName("U")
	first := doJSON(t, http.MethodPost, server.URL+"/api/v1/companies", map[string]any{
		"name": base, "amount_of_employees": 0, "registered": false, "type": "Sole Proprietorship",
	}, token)
	if first.StatusCode != http.StatusCreated {
		t.Fatalf("create first: %d %s", first.StatusCode, first.Body)
	}

	dup := doJSON(t, http.MethodPost, server.URL+"/api/v1/companies", map[string]any{
		"name": strings.ToLower(base), "amount_of_employees": 1, "registered": true, "type": "Corporations",
	}, token)
	if dup.StatusCode != http.StatusConflict {
		t.Fatalf("expected conflict, got %d %s", dup.StatusCode, dup.Body)
	}

	for _, companyType := range []string{"Corporations", "NonProfit", "Cooperative", "Sole Proprietorship"} {
		resp := doJSON(t, http.MethodPost, server.URL+"/api/v1/companies", map[string]any{
			"name": uniqueName("T"), "amount_of_employees": 1, "registered": true, "type": companyType,
		}, token)
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("type %s: %d %s", companyType, resp.StatusCode, resp.Body)
		}
	}

	boundaryName := uniqueName("B")
	for len(boundaryName) < 15 {
		boundaryName += "x"
	}
	boundaryName = boundaryName[:15]
	boundary := doJSON(t, http.MethodPost, server.URL+"/api/v1/companies", map[string]any{
		"name": boundaryName, "description": strings.Repeat("x", 3000),
		"amount_of_employees": 1, "registered": true, "type": "Corporations",
	}, token)
	if boundary.StatusCode != http.StatusCreated {
		t.Fatalf("boundary create: %d %s", boundary.StatusCode, boundary.Body)
	}
}

func TestMutatingOperationsPublishKafkaEvents(t *testing.T) {
	brokers := os.Getenv("TEST_KAFKA_BROKERS")
	if brokers == "" {
		brokers = "127.0.0.1:9092"
	}
	topic := os.Getenv("TEST_KAFKA_TOPIC")
	if topic == "" {
		topic = "company.events"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, err := kafka.DialContext(ctx, "tcp", strings.Split(brokers, ",")[0])
	if err != nil {
		t.Skipf("kafka unavailable: %v", err)
	}
	_ = conn.Close()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	producer := events.NewKafkaProducer(strings.Split(brokers, ","), topic, logger)
	defer producer.Close()

	server, token, cleanup := setupAPI(t, producer)
	defer cleanup()

	groupID := fmt.Sprintf("it-%d", time.Now().UnixNano())
	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers: strings.Split(brokers, ","),
		Topic:   topic,
		GroupID: groupID,
		MaxWait: 500 * time.Millisecond,
	})
	defer reader.Close()

	name := uniqueName("K")
	createResp := doJSON(t, http.MethodPost, server.URL+"/api/v1/companies", map[string]any{
		"name": name, "amount_of_employees": 3, "registered": true, "type": "Corporations",
	}, token)
	if createResp.StatusCode != http.StatusCreated {
		t.Fatalf("create: %d %s", createResp.StatusCode, createResp.Body)
	}
	var created domain.Company
	if err := json.Unmarshal([]byte(createResp.Body), &created); err != nil {
		t.Fatal(err)
	}

	patchResp := doJSON(t, http.MethodPatch, server.URL+"/api/v1/companies/"+created.ID.String(), map[string]any{
		"amount_of_employees": 4,
	}, token)
	if patchResp.StatusCode != http.StatusOK {
		t.Fatalf("patch: %d %s", patchResp.StatusCode, patchResp.Body)
	}

	delResp := doJSON(t, http.MethodDelete, server.URL+"/api/v1/companies/"+created.ID.String(), nil, token)
	if delResp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: %d %s", delResp.StatusCode, delResp.Body)
	}

	found := map[string]bool{}
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) && len(found) < 3 {
		msgCtx, msgCancel := context.WithTimeout(context.Background(), 2*time.Second)
		msg, err := reader.ReadMessage(msgCtx)
		msgCancel()
		if err != nil {
			continue
		}
		var ev events.Event
		if err := json.Unmarshal(msg.Value, &ev); err != nil {
			continue
		}
		var payload domain.Company
		if err := json.Unmarshal(ev.Payload, &payload); err != nil {
			continue
		}
		if payload.ID == created.ID {
			found[ev.Type] = true
		}
	}

	for _, eventType := range []string{events.EventCreated, events.EventUpdated, events.EventDeleted} {
		if !found[eventType] {
			t.Fatalf("missing kafka event %s for company %s", eventType, created.ID)
		}
	}
}

func setupAPI(t *testing.T, producer events.Producer) (*httptest.Server, string, func()) {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://company:company@127.0.0.1:5432/companies?sslmode=disable"
	}

	root := findRoot(t)
	migrationsPath := filepath.Join(root, "migrations")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := migrate.Up(dsn, migrationsPath); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	pool, err := postgres.NewPool(ctx, dsn, 5, 2, time.Minute)
	if err != nil {
		t.Fatalf("db: %v (start dependencies with: make deps-up)", err)
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	repo := postgres.NewCompanyRepository(pool)
	svc := service.NewCompanyService(repo, producer, logger)
	tokens := auth.NewTokenService(config.AuthConfig{
		JWTSecret: "integration-secret",
		TokenTTL:  time.Hour,
		Users:     []config.User{{Username: "admin", Password: "admin123"}},
	})

	router := handler.NewRouter(handler.Deps{
		Companies: handler.NewCompanyHandler(svc),
		Auth:      handler.NewAuthHandler(tokens),
		Health:    handler.NewHealthHandler(pool),
		Tokens:    tokens,
		LoggerMW:  middleware.Logging(logger),
		RecoverMW: middleware.Recover(logger),
	})
	server := httptest.NewServer(router)
	token := login(t, server.URL, "admin", "admin123")

	cleanup := func() {
		server.Close()
		pool.Close()
	}
	return server, token, cleanup
}

type httpResult struct {
	StatusCode int
	Body       string
}

func login(t *testing.T, base, user, pass string) string {
	t.Helper()
	resp := doJSON(t, http.MethodPost, base+"/api/v1/auth/login", map[string]string{
		"username": user,
		"password": pass,
	}, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login status = %d body = %s", resp.StatusCode, resp.Body)
	}
	var out struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal([]byte(resp.Body), &out); err != nil {
		t.Fatalf("decode login: %v", err)
	}
	return out.AccessToken
}

func doJSON(t *testing.T, method, url string, body any, token string) httpResult {
	t.Helper()
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return httpResult{StatusCode: resp.StatusCode, Body: string(data)}
}

func findRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dir := wd
	for i := 0; i < 6; i++ {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		dir = filepath.Dir(dir)
	}
	t.Fatal("go.mod not found")
	return ""
}

func uniqueName(prefix string) string {
	id := strings.ReplaceAll(uuid.NewString(), "-", "")
	name := prefix + id
	if len(name) > 15 {
		return name[:15]
	}
	return name
}
