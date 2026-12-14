package traccar

import (
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/divadnebnahtan/siya/backend/config"
)

type Client struct {
	baseURL    string
	token      string
	httpClient *http.Client
}

const authType = "Basic"

func NewClientFromEnvironment(env config.Environment) (*Client, error) {
	token := authType + " " + base64.StdEncoding.EncodeToString([]byte(env.TraccarEmail+":"+env.TraccarPassword))
	return NewClient(env.TraccarBaseURL, token)
}

func NewClient(baseURL, token string) (*Client, error) {
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return nil, errors.New("invalid Traccar base URL")
	}

	if (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" || parsed.User != nil || parsed.Opaque != "" || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" {
		return nil, errors.New("base URL for Traccar must be an absolute HTTP(S) URL without credentials, query, or fragment")
	}

	for i := range len(token) {
		if token[i] < ' ' && token[i] != '\t' || token[i] == 0x7f {
			return nil, errors.New("invalid Traccar authorization header")
		}
	}

	return &Client{
		baseURL:    baseURL,
		token:      token,
		httpClient: &http.Client{Timeout: 10 * time.Second},
	}, nil
}

// exact response from Traccar API when there's an error
type HTTPError struct {
	StatusCode int
	Status     string
	Body       string
}

func (e *HTTPError) Error() string {
	return e.Status
}
