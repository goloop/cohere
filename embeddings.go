package cohere

import (
	"context"
	"fmt"

	"github.com/goloop/ai"
)

// EmbedRequest is the native v2 embed request.
type EmbedRequest struct {
	Model          string   `json:"model"`
	Texts          []string `json:"texts"`
	InputType      string   `json:"input_type"`
	EmbeddingTypes []string `json:"embedding_types,omitempty"`
}

// Embeddings sends a native v2 embed request and returns the float vectors,
// one for each text. A response with any other number of them is an error;
// that includes a request whose EmbeddingTypes leaves "float" out, because
// float vectors are all this method returns.
func (c *Client) Embeddings(
	ctx context.Context,
	req *EmbedRequest,
) ([][]float64, error) {
	if req == nil {
		return nil, ai.ErrNoRequest
	}
	r := *req
	if len(r.EmbeddingTypes) == 0 {
		r.EmbeddingTypes = []string{"float"}
	}
	var out struct {
		Embeddings struct {
			Float [][]float64 `json:"float"`
		} `json:"embeddings"`
	}
	if err := c.postJSON(ctx, "/v2/embed", &r, &out); err != nil {
		return nil, err
	}
	if got := len(out.Embeddings.Float); got != len(r.Texts) {
		return nil, fmt.Errorf("cohere: expected %d float embeddings, got %d", len(r.Texts), got)
	}
	for i, v := range out.Embeddings.Float {
		if len(v) == 0 {
			return nil, fmt.Errorf("cohere: no float embedding for text %d", i)
		}
	}
	return out.Embeddings.Float, nil
}

// Embed embeds one or more texts as documents and returns their vectors in
// order. For queries, use Embeddings with InputType "search_query".
func (c *Client) Embed(
	ctx context.Context,
	model string,
	texts ...string,
) ([][]float64, error) {
	return c.Embeddings(ctx, &EmbedRequest{
		Model:     model,
		Texts:     texts,
		InputType: "search_document",
	})
}
