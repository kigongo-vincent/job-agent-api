package feature_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"go.laravel.com/httpclienttest"
)

func TestAdminListsModelsFromAnOpenAICompatibleLink(t *testing.T) {
	client, _ := adminClient(t)
	httpclienttest.New(client).Respond("api.groq.example/v1/models", httpclienttest.JSON(map[string]any{
		"data": []map[string]any{{"id": "qwen-3-32b"}, {"id": "llama-3.3-70b"}},
	}))

	client.PostJSON("/api/v1/admin/ai/models", map[string]any{"provider": "openai", "baseUrl": "https://api.groq.example/v1", "apiKey": "gsk-test"}).
		AssertOK().
		AssertJSONPath("models.0.id", "llama-3.3-70b").
		AssertJSONPath("models.1.id", "qwen-3-32b")

	client.PostJSON("/api/v1/admin/ai/models", map[string]any{"provider": "openai", "baseUrl": ""}).
		AssertOK().
		AssertJSONPath("error", "add the link first")
}

func TestAdminListsAnthropicModels(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != "sk-ant-test" && r.Header.Get("Authorization") != "Bearer sk-ant-test" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"claude-opus-5-5","display_name":"Claude Opus 5.5","type":"model"}],"has_more":false}`))
	}))
	defer server.Close()
	client, _ := adminClient(t)

	client.PostJSON("/api/v1/admin/ai/models", map[string]any{"provider": "anthropic", "baseUrl": server.URL, "apiKey": "sk-ant-test"}).
		AssertOK().
		AssertJSONPath("models.0.id", "claude-opus-5-5").
		AssertJSONPath("models.0.name", "Claude Opus 5.5")
}
