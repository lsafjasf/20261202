package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func newTestMux(t *testing.T) *http.ServeMux {
	t.Helper()
	mux := http.NewServeMux()
	NewAPI(newTestService(t)).Register(mux)
	return mux
}

func TestHTTPGenerateFilterAndFavoriteFlow(t *testing.T) {
	mux := newTestMux(t)

	stateRequest := httptest.NewRequest(http.MethodGet, "/api/state", nil)
	stateResponse := httptest.NewRecorder()
	mux.ServeHTTP(stateResponse, stateRequest)
	if stateResponse.Code != http.StatusOK {
		t.Fatalf("GET state status = %d", stateResponse.Code)
	}

	body := bytes.NewBufferString(`{"experience":"主导跨部门项目，使用数据实验推动上线。","competencyIds":["comp_collaboration","comp_data"]}`)
	generateRequest := httptest.NewRequest(http.MethodPost, "/api/generate", body)
	generateRequest.Header.Set("Content-Type", "application/json")
	generateResponse := httptest.NewRecorder()
	mux.ServeHTTP(generateResponse, generateRequest)
	if generateResponse.Code != http.StatusCreated {
		t.Fatalf("POST generate status = %d, body = %s", generateResponse.Code, generateResponse.Body.String())
	}
	var generated GenerateResult
	if err := json.NewDecoder(generateResponse.Body).Decode(&generated); err != nil {
		t.Fatalf("decode generate: %v", err)
	}
	if len(generated.Added) != 2 {
		t.Fatalf("added = %d, want 2", len(generated.Added))
	}

	id := generated.Added[0].ID
	favoriteRequest := httptest.NewRequest(http.MethodPut, "/api/questions/"+id+"/favorite", bytes.NewBufferString(`{"favorite":true}`))
	favoriteResponse := httptest.NewRecorder()
	mux.ServeHTTP(favoriteResponse, favoriteRequest)
	if favoriteResponse.Code != http.StatusOK {
		t.Fatalf("favorite status = %d, body = %s", favoriteResponse.Code, favoriteResponse.Body.String())
	}
	var afterFavorite State
	if err := json.NewDecoder(favoriteResponse.Body).Decode(&afterFavorite); err != nil {
		t.Fatalf("decode favorite state: %v", err)
	}
	if afterFavorite.Stats.Favorite != 1 {
		t.Fatalf("favorite count = %d, want 1", afterFavorite.Stats.Favorite)
	}

	badRequest := httptest.NewRequest(http.MethodPost, "/api/generate", bytes.NewBufferString(`{"experience":""}`))
	badResponse := httptest.NewRecorder()
	mux.ServeHTTP(badResponse, badRequest)
	if badResponse.Code != http.StatusBadRequest {
		t.Fatalf("empty experience status = %d, want 400", badResponse.Code)
	}
}

func TestHTTPRejectsUnknownFieldsAndWrongMethod(t *testing.T) {
	mux := newTestMux(t)

	request := httptest.NewRequest(http.MethodPut, "/api/job", bytes.NewBufferString(`{"title":"测试","unexpected":true}`))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("unknown field status = %d, want 400", response.Code)
	}

	wrongMethod := httptest.NewRequest(http.MethodPost, "/api/state", nil)
	wrongResponse := httptest.NewRecorder()
	mux.ServeHTTP(wrongResponse, wrongMethod)
	if wrongResponse.Code != http.StatusMethodNotAllowed {
		t.Fatalf("wrong method status = %d, want 405", wrongResponse.Code)
	}
}
