package osmand

import (
	"errors"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

func parseOsmAnd(body string) (OsmAnd, error) {
	form, err := url.ParseQuery(body)
	if err != nil {
		return OsmAnd{}, fmt.Errorf("decode OsmAnd form: %w", err)
	}

	for key, values := range form {
		if key == "" || !utf8.ValidString(key) || len(values) != 1 || !utf8.ValidString(values[0]) {
			return OsmAnd{}, errors.New("form contains an empty key, repeated key, or invalid UTF-8")
		}
	}

	report := OsmAnd{DeviceID: form.Get("id")}
	if strings.TrimSpace(report.DeviceID) == "" || strings.ContainsFunc(report.DeviceID, unicode.IsControl) {
		return OsmAnd{}, errors.New("id must contain a nonblank device identifier without control characters")
	}

	if form.Has("notificationToken") {
		token := form.Get("notificationToken")
		if strings.TrimSpace(token) == "" || strings.ContainsFunc(token, unicode.IsControl) {
			return OsmAnd{}, errors.New("notificationToken must contain a nonblank token without control characters")
		}
		report.NotificationToken = &token
	}

	if form.Has("timestamp") {
		seconds, err := strconv.ParseInt(form.Get("timestamp"), 10, 64)
		if err != nil {
			return OsmAnd{}, fmt.Errorf("parse timestamp as Unix seconds: %w", err)
		}
		report.UnixSeconds = seconds
	} else if report.NotificationToken == nil || form.Has("lat") || form.Has("lon") {
		return OsmAnd{}, errors.New("timestamp is required for position and heartbeat reports")
	}

	numbers := []struct {
		name     string
		target   **float64
		min, max float64
	}{
		{"lat", &report.Latitude, -90, 90},
		{"lon", &report.Longitude, -180, 180},
		// iOS can return negative accuracy for some reason
		{"accuracy", &report.AccuracyMeters, -math.MaxFloat64, math.MaxFloat64},
		{"altitude", &report.AltitudeMeters, -math.MaxFloat64, math.MaxFloat64},
		{"speed", &report.SpeedKnots, 0, math.MaxFloat64},
		{"bearing", &report.BearingDegrees, 0, 360},
		{"batt", &report.BatteryPercent, 0, 100},
	}
	for _, field := range numbers {
		if !form.Has(field.name) {
			continue
		}

		raw := form.Get(field.name)
		if strings.ContainsAny(raw, "xX_") {
			return OsmAnd{}, fmt.Errorf("%s must be a decimal number", field.name)
		}

		value, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return OsmAnd{}, fmt.Errorf("parse %s: %w", field.name, err)
		}

		if math.IsNaN(value) || value < field.min || value > field.max {
			return OsmAnd{}, fmt.Errorf("%s is outside the accepted range", field.name)
		}

		*field.target = &value
	}

	if (report.Latitude == nil) != (report.Longitude == nil) {
		return OsmAnd{}, errors.New("lat and lon must be provided together")
	}

	for name, target := range map[string]**bool{
		"charge": &report.Charging,
		"mock":   &report.Mock,
	} {
		if !form.Has(name) {
			continue
		}

		raw := form.Get(name)
		if raw != "true" && raw != "false" {
			return OsmAnd{}, fmt.Errorf("%s must be true or false", name)
		}

		*target = new(raw == "true")
	}

	if form.Has("alarm") {
		report.Alarm = new(form.Get("alarm"))
	}

	return report, nil
}
