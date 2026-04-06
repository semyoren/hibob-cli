package client

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/semyonkotliarenko/hibob-cli/internal/config"
)

type Client struct {
	httpClient *http.Client
	baseURL    string
}

type basicAuthTransport struct {
	base     http.RoundTripper
	username string
	password string
}

func (t *basicAuthTransport) RoundTrip(
	req *http.Request,
) (*http.Response, error) {
	creds := t.username + ":" + t.password
	encoded := base64.StdEncoding.EncodeToString([]byte(creds))
	req.Header.Set("Authorization", "Basic "+encoded)
	return t.base.RoundTrip(req)
}

func New() (*Client, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}

	if cfg.ServiceUserID == "" || cfg.Token == "" {
		return nil, fmt.Errorf(
			"credentials not configured, run: hibob auth login",
		)
	}

	httpClient := &http.Client{
		Transport: &basicAuthTransport{
			base:     http.DefaultTransport,
			username: cfg.ServiceUserID,
			password: cfg.Token,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	baseURL := strings.TrimRight(cfg.BaseURL, "/")

	return &Client{httpClient: httpClient, baseURL: baseURL}, nil
}

func (c *Client) Do(
	method, path string, body io.Reader,
) ([]byte, int, error) {
	url := c.baseURL + path

	// POST/PUT/PATCH must always send a body
	if body == nil && (method == "POST" || method == "PUT" ||
		method == "PATCH") {
		body = strings.NewReader("{}")
	}

	req, err := http.NewRequest(method, url, body)
	if err != nil {
		return nil, 0, fmt.Errorf("creating request: %w", err)
	}

	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("executing request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode,
			fmt.Errorf("reading response: %w", err)
	}

	// Handle redirects (e.g. login page)
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		loc := resp.Header.Get("Location")
		return nil, resp.StatusCode, &apiError{
			statusCode: resp.StatusCode,
			message: fmt.Sprintf(
				"redirected to %s (check credentials)", loc,
			),
		}
	}

	// Check for non-JSON responses (HTML error pages, login pages)
	ct := resp.Header.Get("Content-Type")
	if resp.StatusCode >= 400 || !strings.Contains(ct, "json") {
		if strings.Contains(ct, "html") {
			msg := http.StatusText(resp.StatusCode)
			if resp.StatusCode == 200 {
				msg = "received HTML instead of JSON " +
					"(check credentials or endpoint)"
			}
			return nil, resp.StatusCode, &apiError{
				statusCode: resp.StatusCode,
				message:    msg,
			}
		}
	}

	if resp.StatusCode >= 400 {
		return respBody, resp.StatusCode,
			formatAPIError(resp.StatusCode, respBody)
	}

	return respBody, resp.StatusCode, nil
}

type apiError struct {
	statusCode int
	message    string
}

func (e *apiError) Error() string {
	return fmt.Sprintf("HTTP %d: %s", e.statusCode, e.message)
}

func formatAPIError(status int, body []byte) error {
	// Try to parse JSON error response
	var parsed map[string]interface{}
	if err := json.Unmarshal(body, &parsed); err == nil {
		// HiBob returns {"errors": [...]} or {"message": "..."}
		if errors, ok := parsed["errors"]; ok {
			if errList, ok := errors.([]interface{}); ok {
				msgs := make([]string, 0, len(errList))
				for _, e := range errList {
					if m, ok := e.(map[string]interface{}); ok {
						if msg, ok := m["message"]; ok {
							msgs = append(msgs,
								fmt.Sprintf("%v", msg))
						} else {
							msgs = append(msgs,
								fmt.Sprintf("%v", e))
						}
					} else {
						msgs = append(msgs,
							fmt.Sprintf("%v", e))
					}
				}
				return &apiError{
					statusCode: status,
					message:    strings.Join(msgs, "; "),
				}
			}
		}
		if msg, ok := parsed["message"]; ok {
			return &apiError{
				statusCode: status,
				message:    fmt.Sprintf("%v", msg),
			}
		}
	}

	// Fallback to status text
	return &apiError{
		statusCode: status,
		message:    http.StatusText(status),
	}
}
