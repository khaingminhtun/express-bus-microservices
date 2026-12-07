package events

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

const (
	StreamName               = "LOGISTICS"
	StreamWildcard           = "logistics.>"
	AuthGateApproved         = "logistics.auth.gate_approved"
	AuthStaffRevoked         = "logistics.auth.staff_revoked"
	FleetBusSwapped          = "logistics.fleet.bus_swapped"
	FleetDriverUnfit         = "logistics.fleet.driver_unfit"
	FleetBusNeedsRepair      = "logistics.fleet.bus_needs_repair"
	BookingTicketConfirmed   = "logistics.booking.ticket_confirmed"
	BookingParcelArrived     = "logistics.booking.parcel_arrived"
	TrackingRoadAlertCreated = "logistics.tracking.road_alert_created"
	TrackingTripArrived      = "logistics.tracking.trip_arrived"
)

type Envelope struct {
	EventID    uuid.UUID       `json:"event_id"`
	Topic      string          `json:"topic"`
	OccurredAt time.Time       `json:"occurred_at"`
	Payload    json.RawMessage `json:"payload"`
}

func NewEnvelope(topic string, payload any) (Envelope, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return Envelope{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Envelope{}, err
	}
	return Envelope{EventID: id, Topic: topic, OccurredAt: time.Now().UTC(), Payload: data}, nil
}
