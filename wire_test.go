package cohere

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/goloop/ai"
)

// Embeddings returns one float vector for each text or an error.
func TestEmbeddingsCheckTheCount(t *testing.T) {
	reply := `{"embeddings":{"float":[[0.1,0.2]]}}`
	c, done := newTestClient(t, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, reply) })
	defer done()

	if _, err := c.Embed(context.Background(), "m", "one", "two"); err == nil || !strings.Contains(err.Error(), "expected 2 float embeddings, got 1") {
		t.Fatalf("error %v", err)
	}
	vecs, err := c.Embed(context.Background(), "m", "one")
	if err != nil || len(vecs) != 1 {
		t.Fatalf("vectors %v, %v", vecs, err)
	}
	reply = `{"embeddings":{"int8":[[1,2]]}}`
	if _, err := c.Embeddings(context.Background(), &EmbedRequest{Model: "m", Texts: []string{"one"}, EmbeddingTypes: []string{"int8"}}); err == nil {
		t.Fatal("a response without float vectors was returned as empty")
	}
}

// Models asks for the whole list, not the default page of it.
func TestModelsAsksForTheWholeList(t *testing.T) {
	var query string
	c, done := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.RawQuery
		io.WriteString(w, `{"models":[{"name":"a"},{"name":"b"}]}`)
	})
	defer done()

	models, err := c.Models(context.Background())
	if err != nil || len(models) != 2 || query != "page_size=1000" {
		t.Fatalf("%d models, query %q, %v", len(models), query, err)
	}
}

func TestModelsFollowsPages(t *testing.T) {
	var asked []string
	fail := false
	c, done := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.RawQuery)
		switch r.URL.Query().Get("page_token") {
		case "":
			io.WriteString(w, `{"models":[{"name":"a"}],"next_page_token":"n/1 +"}`)
		case "n/1 +":
			if fail {
				http.Error(w, `{"message":"down"}`, http.StatusInternalServerError)
				return
			}
			io.WriteString(w, `{"models":[{"name":"b"}],"next_page_token":"last"}`)
		case "last":
			io.WriteString(w, `{"models":[{"name":"c"}]}`)
		case "loop":
			io.WriteString(w, `{"models":[{"name":"x"}],"next_page_token":"loop"}`)
		}
	})
	defer done()

	models, err := c.Models(context.Background())
	if err != nil || len(models) != 3 || models[0].Name != "a" || models[2].Name != "c" {
		t.Fatalf("models %+v, %v", models, err)
	}
	if len(asked) != 3 || asked[1] != "page_size=1000&page_token=n%2F1+%2B" {
		t.Fatalf("asked %q", asked)
	}
	// An error on a later page fails the whole listing.
	fail = true
	if models, err = c.Models(context.Background()); err == nil || models != nil {
		t.Fatalf("models %+v, %v", models, err)
	}
}

func TestModelsStopsOnRepeatedToken(t *testing.T) {
	calls := 0
	c, done := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		io.WriteString(w, `{"models":[{"name":"x"}],"next_page_token":"loop"}`)
	})
	defer done()
	if _, err := c.Models(context.Background()); err == nil || calls != 2 {
		t.Fatalf("%d calls, %v", calls, err)
	}
}

// A vector that is null or empty is a missing vector.
func TestEmbeddingsNeedsEveryVector(t *testing.T) {
	for _, body := range []string{
		`{"embeddings":{"float":[null]}}`,
		`{"embeddings":{"float":[[]]}}`,
	} {
		c, done := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			io.WriteString(w, body)
		})
		out, err := c.Embed(context.Background(), "m", "text")
		done()
		if err == nil {
			t.Errorf("%s: no error, got %v", body, out)
		}
	}
	c, done := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"embeddings":{"float":[[0,0]]}}`)
	})
	defer done()
	if out, err := c.Embed(context.Background(), "m", "text"); err != nil || len(out) != 1 || len(out[0]) != 2 {
		t.Errorf("zero vector: %v, %v", out, err)
	}
}

// Arguments that arrive with the start of a tool call are part of the call.
func TestStreamKeepsArgumentsFromTheStart(t *testing.T) {
	events := []string{
		`data: {"type":"tool-call-start","index":0,"delta":{"message":{"tool_calls":{"id":"c1","type":"function","function":{"name":"weather","arguments":"{\"city\":"}}}}}`, "",
		`data: {"type":"tool-call-delta","index":0,"delta":{"message":{"tool_calls":{"function":{"arguments":"\"Kyiv\"}"}}}}}`, "",
		`data: {"type":"tool-call-end","index":0}`, "",
		`data: {"type":"message-end","delta":{"finish_reason":"TOOL_CALL","usage":{"tokens":{"input_tokens":3,"output_tokens":4}}}}`, "",
	}
	c, done := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, strings.Join(events, "\n"))
	})
	defer done()

	var calls []*ai.ToolUse
	for chunk, err := range c.Stream(context.Background(), &ai.Request{Model: "m", Messages: []ai.Message{ai.UserText("hi")}}) {
		if err != nil {
			t.Fatal(err)
		}
		if chunk.ToolCall != nil {
			calls = append(calls, chunk.ToolCall)
		}
	}
	if len(calls) != 1 || string(calls[0].Input) != `{"city":"Kyiv"}` || calls[0].ID != "c1" {
		t.Fatalf("calls %+v", calls)
	}
}
