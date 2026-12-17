package traccar

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

func (c *Client) FetchLocations(ctx context.Context) LocationUpdate {
	var devices GetDevicesResponse
	var positions GetPositionsResponse
	var devicesErr, positionsErr error

	// run concurrently
	// max(devicesLatency, positionsLatency) + overhead < devicesLatency + positionsLatency
	var requests sync.WaitGroup
	requests.Go(func() {
		devices, devicesErr = c.FetchDevices(ctx, GetDevicesRequest{})
	})
	requests.Go(func() {
		positions, positionsErr = c.FetchPositions(ctx, GetPositionsRequest{})
	})
	requests.Wait()

	err := errors.Join(devicesErr, positionsErr)
	if err != nil {
		return LocationUpdate{Err: err}
	}
	return LocationUpdate{Devices: devices, Positions: positions, ReceivedAt: time.Now()}
}

func (c *Client) FetchDevices(ctx context.Context, req GetDevicesRequest) (GetDevicesResponse, error) {
	values := make(url.Values)
	if req.All != nil {
		values.Set("all", strconv.FormatBool(*req.All))
	}
	if req.UserID != nil {
		values.Set("userId", strconv.FormatInt(*req.UserID, 10))
	}
	if len(req.IDs) > 0 {
		values.Set("id", joinInt64(req.IDs))
	}
	if len(req.UniqueIDs) > 0 {
		values.Set("uniqueId", strings.Join(req.UniqueIDs, ","))
	}
	if req.ExcludeAttributes != nil {
		values.Set("excludeAttributes", strconv.FormatBool(*req.ExcludeAttributes))
	}
	if req.Limit != nil {
		values.Set("limit", strconv.Itoa(*req.Limit))
	}
	if req.Offset != nil {
		values.Set("offset", strconv.Itoa(*req.Offset))
	}
	if req.Keyword != "" {
		values.Set("keyword", req.Keyword)
	}

	var devices GetDevicesResponse
	err := c.get(ctx, "/devices", values, &devices)
	if err != nil {
		return nil, err
	}

	return devices, nil
}

func (c *Client) FetchPositions(ctx context.Context, req GetPositionsRequest) (GetPositionsResponse, error) {
	values := make(url.Values)
	if req.DeviceID != nil {
		values.Set("deviceId", strconv.FormatInt(*req.DeviceID, 10))
	}
	if req.From != nil {
		values.Set("from", req.From.Format(time.RFC3339Nano))
	}
	if req.To != nil {
		values.Set("to", req.To.Format(time.RFC3339Nano))
	}
	if len(req.IDs) > 0 {
		values.Set("id", joinInt64(req.IDs))
	}

	var positions GetPositionsResponse
	err := c.get(ctx, "/positions", values, &positions)
	if err != nil {
		return nil, err
	}

	return positions, nil
}

func (c *Client) FetchEvent(ctx context.Context, id int64) (*Event, error) {
	var event Event
	err := c.get(ctx, "/events/"+strconv.FormatInt(id, 10), nil, &event)
	if err != nil {
		return nil, err
	}

	return &event, nil
}

func (c *Client) get(ctx context.Context, route string, query url.Values, out any) error {
	if c == nil || c.httpClient == nil || c.baseURL == "" {
		return errors.New("uninitialized Traccar client")
	}

	endpoint := c.baseURL + route
	encoded := query.Encode()
	if encoded != "" {
		endpoint += "?" + encoded
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return fmt.Errorf("build Traccar GET %s: %w", route, err)
	}

	request.Header.Set("Accept", "application/json")
	if c.token != "" {
		request.Header.Set("Authorization", c.token)
	}

	response, err := c.httpClient.Do(request)
	if err != nil {
		return fmt.Errorf("send Traccar GET %s: %w", route, err)
	}

	// closes on both success and error paths
	defer response.Body.Close()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		return fmt.Errorf("read Traccar GET %s response: %w", route, err)
	}

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		statusErr := &HTTPError{StatusCode: response.StatusCode, Status: response.Status, Body: string(body)}
		return fmt.Errorf("unexpected status for Traccar GET %s: %w", route, statusErr)
	}

	// get() is called with out as a pointer to 'any'
	// allows Unmarshal to encode to store the output anywhere
	// in this case it's directly into the Get...Response structs
	err = json.Unmarshal(body, out)
	if err != nil {
		return fmt.Errorf("decode Traccar GET %s response: %w", route, err)
	}
	return nil
}

// values=[1,2,3] return="1,2,3"
func joinInt64(values []int64) string {
	parts := make([]string, len(values))

	for i, value := range values {
		parts[i] = strconv.FormatInt(value, 10)
	}

	return strings.Join(parts, ",")
}
