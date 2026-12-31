package cohere

import (
	"context"
	"errors"
	"net/url"
)

// Model describes a model reported by Cohere.
type Model struct {
	Name             string   `json:"name"`
	Endpoints        []string `json:"endpoints"`
	ContextLength    float64  `json:"context_length,omitempty"`
	TokenizerURL     string   `json:"tokenizer_url,omitempty"`
	Finetuned        bool     `json:"finetuned,omitempty"`
	SupportsVision   bool     `json:"supports_vision,omitempty"`
	DefaultEndpoints []string `json:"default_endpoints,omitempty"`
}

// Models lists the models available to the account. It asks for the largest
// page the API serves and follows the continuation token until the list ends.
func (c *Client) Models(ctx context.Context) ([]Model, error) {
	var all []Model
	seen := map[string]bool{}
	path := "/v1/models?page_size=1000"
	for {
		var out struct {
			Models []Model `json:"models"`
			Next   string  `json:"next_page_token"`
		}
		if err := c.getJSON(ctx, path, &out); err != nil {
			return nil, err
		}
		all = append(all, out.Models...)
		if out.Next == "" {
			return all, nil
		}
		// A token that comes back a second time would never let the list end.
		if seen[out.Next] {
			return nil, errors.New("cohere: the model list repeats a page token")
		}
		seen[out.Next] = true
		path = "/v1/models?page_size=1000&page_token=" + url.QueryEscape(out.Next)
	}
}

// GetModel retrieves one model by name.
func (c *Client) GetModel(ctx context.Context, name string) (*Model, error) {
	var m Model
	if err := c.getJSON(ctx, "/v1/models/"+url.PathEscape(name), &m); err != nil {
		return nil, err
	}
	return &m, nil
}
