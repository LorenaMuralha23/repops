package github

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/LorenaMuralha23/repops/internal/core/ports"
)

// GetUser implements ports.GitHubGateway (plan P-5 "GET /user"): 200 with a
// login and an X-OAuth-Scopes header is a user; 401 is a rejection; a rate
// limit is a *ports.RateLimitError (BR-18); everything else, including a 403
// that is not a rate limit, is unexpected.
func (c *Client) GetUser(ctx context.Context, access ports.Secret) (ports.User, error) {
	const step = ports.StepValidation
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.apiBase+pathUser, nil)
	if err != nil {
		return ports.User{}, unexpected(step, 0, "could not build the request")
	}
	req.Header.Set("Authorization", "Bearer "+access.Reveal())
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", apiVersion)
	req.Header.Set("User-Agent", userAgent)
	r, err := c.send(ctx, step, req)
	if err != nil {
		return ports.User{}, err
	}
	secrets := withBodySecrets([]string{access.Reveal()}, r.body)
	if err := classifyCommon(step, r, secrets); err != nil {
		return ports.User{}, err
	}
	switch r.status {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return ports.User{}, ports.ErrRejected
	default:
		return ports.User{}, quoted(step, r, "", secrets)
	}
	var w struct {
		Login string `json:"login"`
	}
	if json.Unmarshal(r.body, &w) != nil {
		return ports.User{}, unexpected(step, r.status, "malformed response body")
	}
	if w.Login == "" {
		return ports.User{}, unexpected(step, r.status, "response has no login")
	}
	scopes, ok := r.header[http.CanonicalHeaderKey("X-OAuth-Scopes")]
	if !ok {
		return ports.User{}, unexpected(step, r.status, "missing X-OAuth-Scopes header")
	}
	return ports.User{Login: w.Login, Scopes: parseScopes(strings.Join(scopes, ","))}, nil
}
