package osmand

type OsmAnd struct {
	DeviceID          string   `json:"id"`                 // alphanumeric
	UnixSeconds       int64    `json:"timestamp"`          // UTC
	Latitude          *float64 `json:"lat,omitempty"`      // WGS84; Pos N
	Longitude         *float64 `json:"lon,omitempty"`      // WGS84; Pos E
	AccuracyMeters    *float64 `json:"accuracy,omitempty"` // (horizontal)
	AltitudeMeters    *float64 `json:"altitude,omitempty"`
	SpeedKnots        *float64 `json:"speed,omitempty"`   // over ground; rounded 2dp
	BearingDegrees    *float64 `json:"bearing,omitempty"` // CW from N
	BatteryPercent    *float64 `json:"batt,omitempty"`
	Charging          *bool    `json:"charge,omitempty"`
	Mock              *bool    `json:"mock,omitempty"`
	Alarm             *string  `json:"alarm,omitempty"`
	NotificationToken *string  `json:"notificationToken,omitempty"`
}
