package traccar

import "time"

type LocationUpdate struct {
	Devices    []Device   `json:"devices"`
	Positions  []Position `json:"positions"`
	Events     []Event    `json:"events"`
	ReceivedAt time.Time  `json:"-"` // whatever time.Now() records (can be anything if consistent)
	Err        error      `json:"-"`
}

type GetDevicesRequest struct {
	All               *bool
	UserID            *int64
	IDs               []int64
	UniqueIDs         []string
	ExcludeAttributes *bool
	Limit             *int
	Offset            *int
	Keyword           string
}

type GetDevicesResponse []Device

type GetPositionsRequest struct {
	DeviceID *int64
	From     *time.Time
	To       *time.Time
	IDs      []int64
}

type GetPositionsResponse []Position

type Device struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	UniqueID string `json:"uniqueId"`
	Status   string `json:"status"`
	Disabled bool   `json:"disabled"`

	LastUpdate *time.Time `json:"lastUpdate"`
	PositionID *int64     `json:"positionId"`
	GroupID    *int64     `json:"groupId"`

	Phone    *string `json:"phone"`
	Model    *string `json:"model"`
	Contact  *string `json:"contact"`
	Category *string `json:"category"`

	Attributes map[string]any `json:"attributes"`
}

type Position struct {
	ID       int64  `json:"id"`
	DeviceID int64  `json:"deviceId"`
	Protocol string `json:"protocol"`

	// RFC 3339 w/ UTC designator or offset
	DeviceTime time.Time `json:"deviceTime"`
	FixTime    time.Time `json:"fixTime"`
	ServerTime time.Time `json:"serverTime"`

	Valid     bool    `json:"valid"`
	Latitude  float64 `json:"latitude"`  // decimal deg
	Longitude float64 `json:"longitude"` // decimal deg
	Altitude  float64 `json:"altitude"`  // m above sea level
	Speed     float64 `json:"speed"`     // knots
	Course    float64 `json:"course"`    // deg clockwise from TN
	Address   *string `json:"address"`
	Accuracy  float64 `json:"accuracy"` // m

	Network    map[string]any `json:"network"`
	Attributes map[string]any `json:"attributes"` // distance, totalDistance: m; batteryLevel: % (0–100)
}

type Event struct {
	ID            int64          `json:"id"`
	Type          string         `json:"type"`
	EventTime     time.Time      `json:"eventTime"`
	DeviceID      int64          `json:"deviceId"`
	PositionID    int64          `json:"positionId"`
	GeofenceID    int64          `json:"geofenceId"`
	MaintenanceID int64          `json:"maintenanceId"`
	Attributes    map[string]any `json:"attributes"`
}
