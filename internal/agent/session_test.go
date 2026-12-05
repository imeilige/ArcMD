package agent

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOpenCodeSessionOnlyForOpenCode(t *testing.T) {
	for _, tc := range []struct {
		base string
		want bool
	}{
		{"https://opencode.ai/inference/go/openai/v1", true},
		{"https://opencode.ai/zen/go/v1", true},
		{"https://api.OpenCode.ai/v1", true},
		{"https://api.openai.com/v1", false},
		{"https://notopencode.ai/v1", false},
		{"https://opencode.ai.example.com/v1", false},
		{"http://localhost:11434/v1", false},
	} {
		for _, protocol := range []string{ProtocolChat, ProtocolResponses} {
			s := Settings{BaseURL: tc.base, Model: "m", APIKey: "k", Protocol: protocol, Session: "ses_given"}
			var got string
			switch p := s.Provider().(type) {
			case *ChatCompletions:
				got = p.Session
			case *Responses:
				got = p.Session
			}
			if (got == "ses_given") != tc.want || (!tc.want && got != "") {
				t.Errorf("%s %s: session %q", tc.base, protocol, got)
			}
		}
	}
	// Without a conversation's ID, each provider gets its own.
	s := Settings{BaseURL: "https://opencode.ai/inference/go/openai/v1", Model: "m", APIKey: "k"}
	a, b := s.Provider().(*ChatCompletions).Session, s.Provider().(*ChatCompletions).Session
	if !strings.HasPrefix(a, "ses_") || len(a) != len("ses_")+32 || a == b {
		t.Fatalf("generated sessions %q %q", a, b)
	}
}

func TestRequestsSendSessionAndUserAgent(t *testing.T) {
	type seen struct{ session, agent string }
	var got []seen
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, seen{r.Header.Get("x-opencode-session"), r.Header.Get("User-Agent")})
		switch r.URL.Path {
		case "/v1/models":
			w.Write([]byte(`{"data":[]}`))
		case "/v1/responses":
			sse(w, `{"type":"response.completed","response":{"status":"completed","output":[]}}`)
		default:
			sse(w, `{"choices":[{"delta":{"content":"ok"},"finish_reason":"stop"}]}`)
		}
	}))
	defer srv.Close()
	chat := ChatCompletions{BaseURL: srv.URL + "/v1", Model: "m", Session: "ses_one"}
	req := Request{Messages: []Message{{Role: User, Text: "q"}}}
	if _, err := chat.Complete(context.Background(), req, func(Delta) {}); err != nil {
		t.Fatal(err)
	}
	if _, err := (&Responses{chat}).Complete(context.Background(), req, func(Delta) {}); err != nil {
		t.Fatal(err)
	}
	if _, err := chat.Models(context.Background()); err != nil {
		t.Fatal(err)
	}
	plain := ChatCompletions{BaseURL: srv.URL + "/v1", Model: "m"}
	if _, err := plain.Complete(context.Background(), req, func(Delta) {}); err != nil {
		t.Fatal(err)
	}
	want := []seen{{"ses_one", UserAgent}, {"ses_one", UserAgent}, {"", UserAgent}, {"", UserAgent}}
	if len(got) != len(want) {
		t.Fatalf("requests %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("request %d: %+v, want %+v", i, got[i], want[i])
		}
	}
}
