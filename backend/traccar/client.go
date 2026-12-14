package traccar

import (
	"encoding/base64"
	"errors"
	"net/http"

	"github.com/divadnebnahtan/siya/backend/config"
)

type Client struct {
	baseURL    string
	token      string
	httpClient *http.Client
	timing     config.Timing
}

const authType = "Basic"

func NewClientFromEnvironment(env config.Environment) (*Client, error) {
	token := authType + " " + base64.StdEncoding.EncodeToString([]byte(env.TraccarEmail+":"+env.TraccarPassword))
	return NewClient(env.TraccarBaseURL, token, env.Timing)
}

func NewClient(baseURL, token string, timing config.Timing) (*Client, error) {
	baseURL, err := config.NormalizeTraccarBaseURL(baseURL)
	if err != nil {
		return nil, err
	}

	for i := range len(token) {
		if token[i] < ' ' && token[i] != '\t' || token[i] == 0x7f {
			return nil, errors.New("invalid Traccar authorization header")
		}
	}

	return &Client{
		baseURL:    baseURL,
		token:      token,
		httpClient: &http.Client{Timeout: timing.HTTPTimeout},
		timing:     timing,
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
