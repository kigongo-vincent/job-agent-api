package feature_test

import (
	"strings"
	"testing"

	"go.laravel.com/httpclienttest"

	"app/database/factories"
	"app/support/ai"
	"app/support/cvparse"
)

func chatAnswer(content string) map[string]any {
	return map[string]any{
		"model":   "llama-3.3-70b",
		"choices": []any{map[string]any{"finish_reason": "stop", "message": map[string]any{"content": content}}},
		"usage":   map[string]any{"prompt_tokens": 1_000_000, "completion_tokens": 100_000},
	}
}

func TestAdminsPointAIAtAnyCompatibleLink(t *testing.T) {
	client, _ := adminClient(t)
	fake := httpclienttest.New(client).Respond("api.groq.test/*", httpclienttest.JSON(chatAnswer("OK")))

	client.GetJSON("/api/v1/admin/ai").AssertOK().AssertJSONPath("settings.provider.name", "anthropic").AssertJSONPath("settings.provider.ready", false)
	client.PostJSON("/api/v1/admin/ai/test", nil).AssertStatus(503).AssertJSONPath("error.code", "ai_not_configured")

	res := client.PatchJSON("/api/v1/admin/ai", map[string]any{
		"provider": "openai", "baseUrl": "https://api.groq.test/openai/v1", "model": "llama-3.3-70b",
		"priceInput": 0.59, "priceOutput": 0.79, "apiKey": "gsk_secret_value_1234",
	}).AssertOK().
		AssertJSONPath("settings.provider.name", "openai").
		AssertJSONPath("settings.provider.ready", true).
		AssertJSONPath("settings.provider.keyHint", "…1234").
		AssertJSONPath("settings.provider.keySource", "app").
		AssertJSONPath("settings.provider.priceInput", 0.59)
	if strings.Contains(res.Body, "gsk_secret_value") {
		t.Fatal("the key came back in the response")
	}

	client.PostJSON("/api/v1/admin/ai/test", nil).AssertOK().AssertJSONPath("ok", true).AssertJSONPath("model", "llama-3.3-70b")
	fake.AssertSent(func(req *httpclienttest.Request) bool {
		return req.URL == "https://api.groq.test/openai/v1/chat/completions" && req.Header.Get("Authorization") == "Bearer gsk_secret_value_1234"
	})
	// 1M input at $0.59 plus 100k output at $0.79 per million.
	client.GetJSON("/api/v1/admin/ai").AssertOK().AssertJSONPath("month.spentMicros", float64(590_000+79_000))

	client.PatchJSON("/api/v1/admin/ai", map[string]any{"provider": "other"}).AssertStatus(422)
}

func TestAdminsManageSecretsWithoutSeeingThem(t *testing.T) {
	client, _ := adminClient(t)

	client.GetJSON("/api/v1/admin/secrets").AssertOK().AssertJSONPath("0.name", "ANTHROPIC_API_KEY").AssertJSONPath("0.source", "")
	res := client.PutJSON("/api/v1/admin/secrets/ANTHROPIC_API_KEY", map[string]string{"value": "sk-ant-abcdefgh9876"}).AssertOK().
		AssertJSONPath("0.source", "app").AssertJSONPath("0.hint", "…9876")
	if strings.Contains(res.Body, "sk-ant-abcdefgh") {
		t.Fatal("the secret came back in the response")
	}
	client.PutJSON("/api/v1/admin/secrets/SLACK_WEBHOOK", map[string]string{"value": "https://hooks.example/x"}).AssertOK().
		AssertJSONPath("3.name", "SLACK_WEBHOOK").AssertJSONPath("3.custom", true)
	client.PutJSON("/api/v1/admin/secrets/bad-name", map[string]string{"value": "x"}).AssertStatus(422)
	client.DeleteJSON("/api/v1/admin/secrets/SLACK_WEBHOOK").AssertOK().AssertJSONCount("", 3)

	user, err := factories.User.Create(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&user).GetJSON("/api/v1/admin/secrets").AssertForbidden()
}

func TestCompatibleProvidersReadCVsAsText(t *testing.T) {
	client, _ := onboardedUser(t)
	httpclienttest.New(client).Respond("api.groq.test/*", httpclienttest.JSON(chatAnswer(
		"```json\n{\"fullName\":\"Amina Nakato\",\"headline\":\"Backend Engineer\",\"email\":\"\",\"phone\":\"\",\"city\":\"Kampala\",\"countryCode\":\"UG\",\"summary\":\"\",\"links\":[],\"skills\":[{\"name\":\"Go\",\"years\":4}],\"experience\":[],\"education\":[]}\n```",
	)))
	parser := &cvparse.OpenAI{BaseURL: "https://api.groq.test/openai/v1", Model: "llama-3.3-70b", Price: &ai.Price{Input: 0.59, Output: 0.79}}

	resume, usage, err := parser.Parse(client.Context(), cvparse.Document{Name: "cv.txt", Text: "Amina Nakato, Backend Engineer, Kampala"})
	if err != nil || resume.Headline != "Backend Engineer" || resume.City != "Kampala" || len(resume.Skills) != 1 {
		t.Fatalf("resume=%+v err=%v", resume, err)
	}
	if ai.CostMicros(usage) != 669_000 {
		t.Fatalf("cost=%d", ai.CostMicros(usage))
	}
}
