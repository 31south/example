package main

import (
	"testing"

	aisstream "github.com/aisstream/ais-message-models/golang/aisStream"
)

func TestToGeoJSONFeature(t *testing.T) {
	packet := aisstream.AisStreamMessage{
		MetaData:    map[string]interface{}{"ShipName": "Example Ship"},
		MessageType: aisstream.POSITION_REPORT,
		Message: aisstream.AisStreamMessageMessage{PositionReport: &aisstream.PositionReport{
			UserID:      123456789,
			Latitude:    51.5,
			Longitude:   -0.1,
			Sog:         12.5,
			Cog:         90.0,
			TrueHeading: 90,
		}},
	}

	feature, ok := toGeoJSONFeature(packet)
	if !ok {
		t.Fatalf("expected feature to be created")
	}
	if feature.Geometry["type"] != "Point" {
		t.Fatalf("expected point geometry, got %#v", feature.Geometry["type"])
	}
	coords, ok := feature.Geometry["coordinates"].([]float64)
	if !ok || len(coords) != 2 {
		t.Fatalf("expected coordinate pair, got %#v", feature.Geometry["coordinates"])
	}
	if feature.Properties["shipName"] != "Example Ship" {
		t.Fatalf("expected ship name to be preserved")
	}
}
