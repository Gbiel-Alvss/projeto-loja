package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealth_LiveEReady(t *testing.T) {
	env := setupTestEnv(t)

	// 1. GET /health/live -> 200 LIVE
	reqLive := httptest.NewRequest(http.MethodGet, "/health/live", nil)
	wLive := httptest.NewRecorder()
	env.router.ServeHTTP(wLive, reqLive)
	if wLive.Code != http.StatusOK {
		t.Fatalf("esperava 200 em /health/live, obteve %d: %s", wLive.Code, wLive.Body.String())
	}
	var bodyLive map[string]string
	if err := json.Unmarshal(wLive.Body.Bytes(), &bodyLive); err != nil || bodyLive["status"] != "LIVE" {
		t.Fatalf("resposta inesperada em /health/live: %s", wLive.Body.String())
	}

	// 2. GET /health/ready com banco conectado -> 200 READY
	reqReady := httptest.NewRequest(http.MethodGet, "/health/ready", nil)
	wReady := httptest.NewRecorder()
	env.router.ServeHTTP(wReady, reqReady)
	if wReady.Code != http.StatusOK {
		t.Fatalf("esperava 200 em /health/ready, obteve %d: %s", wReady.Code, wReady.Body.String())
	}
	var bodyReady map[string]string
	if err := json.Unmarshal(wReady.Body.Bytes(), &bodyReady); err != nil || bodyReady["status"] != "READY" {
		t.Fatalf("resposta inesperada em /health/ready: %s", wReady.Body.String())
	}

	// 3. Fecha o banco e confirma GET /health/ready -> 503 UNAVAILABLE
	sqlDB, err := env.db.DB()
	if err != nil {
		t.Fatalf("erro ao obter sql.DB: %v", err)
	}
	_ = sqlDB.Close()

	reqDown := httptest.NewRequest(http.MethodGet, "/health/ready", nil)
	wDown := httptest.NewRecorder()
	env.router.ServeHTTP(wDown, reqDown)
	if wDown.Code != http.StatusServiceUnavailable {
		t.Fatalf("esperava 503 em /health/ready com banco fechado, obteve %d: %s", wDown.Code, wDown.Body.String())
	}
	var bodyDown map[string]string
	if err := json.Unmarshal(wDown.Body.Bytes(), &bodyDown); err != nil || bodyDown["status"] != "UNAVAILABLE" {
		t.Fatalf("resposta inesperada em /health/ready com banco fechado: %s", wDown.Body.String())
	}
}
