package main

import (
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	aisstream "github.com/aisstream/ais-message-models/golang/aisStream"
	"github.com/gorilla/websocket"
	_ "github.com/mattn/go-sqlite3"
)

type shipFeature struct {
	Type       string         `json:"type"`
	Geometry   map[string]any `json:"geometry"`
	Properties map[string]any `json:"properties"`
}

type featureCollection struct {
	Type     string        `json:"type"`
	Features []shipFeature `json:"features"`
}

type exportConfig struct {
	format      string
	outputPath  string
	stream      bool
	maxMessages int
}

func parseArgs(args []string) exportConfig {
	fs := flag.NewFlagSet("gis-exporter", flag.ContinueOnError)
	format := fs.String("format", "", "Output format: geojson, csv, or gpkg")
	outputPath := fs.String("output", "ships.geojson", "Destination file path")
	stream := fs.Bool("stream", false, "Continuously append new features until interrupted")
	maxMessages := fs.Int("max-messages", 100, "Maximum number of features to collect in one-shot mode")
	_ = fs.Parse(args)

	cfg := exportConfig{
		format:      strings.ToLower(*format),
		outputPath:  *outputPath,
		stream:      *stream,
		maxMessages: *maxMessages,
	}
	if cfg.format == "" {
		switch strings.ToLower(filepath.Ext(cfg.outputPath)) {
		case ".csv":
			cfg.format = "csv"
		case ".gpkg", ".sqlite", ".db":
			cfg.format = "gpkg"
		default:
			cfg.format = "geojson"
		}
	}
	if cfg.maxMessages < 1 {
		cfg.maxMessages = 1
	}
	return cfg
}

func toGeoJSONFeature(packet aisstream.AisStreamMessage) (shipFeature, bool) {
	if packet.MessageType != aisstream.POSITION_REPORT {
		return shipFeature{}, false
	}
	positionReport := packet.Message.PositionReport
	if positionReport == nil {
		return shipFeature{}, false
	}
	if positionReport.Latitude == 0 && positionReport.Longitude == 0 {
		return shipFeature{}, false
	}

	shipName := ""
	if packetMeta, ok := packet.MetaData["ShipName"]; ok {
		if name, ok := packetMeta.(string); ok {
			shipName = name
		}
	}
	if shipName == "" {
		shipName = fmt.Sprintf("MMSI-%d", positionReport.UserID)
	}

	timestamp := fmt.Sprintf("%d", positionReport.Timestamp)
	if timestamp == "0" {
		timestamp = "unknown"
	}

	return shipFeature{
		Type: "Feature",
		Geometry: map[string]any{
			"type":        "Point",
			"coordinates": []float64{positionReport.Longitude, positionReport.Latitude},
		},
		Properties: map[string]any{
			"mmsi":               positionReport.UserID,
			"shipName":           shipName,
			"timestamp":          timestamp,
			"sog":                positionReport.Sog,
			"cog":                positionReport.Cog,
			"heading":            positionReport.TrueHeading,
			"navigationalStatus": positionReport.NavigationalStatus,
			"source":             "aisstream",
		},
	}, true
}

func toCSVRow(feature shipFeature) map[string]string {
	row := map[string]string{
		"mmsi":               fmt.Sprintf("%v", feature.Properties["mmsi"]),
		"shipName":           fmt.Sprintf("%v", feature.Properties["shipName"]),
		"timestamp":          fmt.Sprintf("%v", feature.Properties["timestamp"]),
		"longitude":          fmt.Sprintf("%v", feature.Geometry["coordinates"].([]float64)[0]),
		"latitude":           fmt.Sprintf("%v", feature.Geometry["coordinates"].([]float64)[1]),
		"sog":                fmt.Sprintf("%v", feature.Properties["sog"]),
		"cog":                fmt.Sprintf("%v", feature.Properties["cog"]),
		"heading":            fmt.Sprintf("%v", feature.Properties["heading"]),
		"navigationalStatus": fmt.Sprintf("%v", feature.Properties["navigationalStatus"]),
		"source":             fmt.Sprintf("%v", feature.Properties["source"]),
	}
	return row
}

func writeGeoJSON(path string, features []shipFeature) error {
	collection := featureCollection{Type: "FeatureCollection", Features: features}
	data, err := json.MarshalIndent(collection, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func upsertFeature(features []shipFeature, feature shipFeature) []shipFeature {
	mmsi := fmt.Sprintf("%v", feature.Properties["mmsi"])
	for i := range features {
		if fmt.Sprintf("%v", features[i].Properties["mmsi"]) == mmsi {
			features[i] = feature
			return features
		}
	}
	return append(features, feature)
}

func appendGeoJSON(path string, feature shipFeature) error {
	var collection featureCollection
	if _, err := os.Stat(path); err == nil {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if len(data) > 0 {
			if err := json.Unmarshal(data, &collection); err != nil {
				return err
			}
		}
	}
	collection.Type = "FeatureCollection"
	collection.Features = upsertFeature(collection.Features, feature)
	return writeGeoJSON(path, collection.Features)
}

func appendCSV(path string, feature shipFeature) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer file.Close()

	writer := csv.NewWriter(file)
	if info, err := file.Stat(); err == nil && info.Size() == 0 {
		if err := writer.Write([]string{"mmsi", "shipName", "timestamp", "longitude", "latitude", "sog", "cog", "heading", "navigationalStatus", "source"}); err != nil {
			return err
		}
	}
	row := toCSVRow(feature)
	values := []string{row["mmsi"], row["shipName"], row["timestamp"], row["longitude"], row["latitude"], row["sog"], row["cog"], row["heading"], row["navigationalStatus"], row["source"]}
	if err := writer.Write(values); err != nil {
		return err
	}
	writer.Flush()
	return writer.Error()
}

func writeGeoPackage(path string, features []shipFeature) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		return err
	}
	defer db.Close()

	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS gpkg_contents (
			table_name TEXT PRIMARY KEY,
			data_type TEXT,
			identifier TEXT,
			description TEXT,
			last_change DATETIME,
			min_x DOUBLE,
			max_x DOUBLE,
			min_y DOUBLE,
			max_y DOUBLE,
			srs_id INTEGER
		);
	`); err != nil {
		return err
	}
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS gpkg_geometry_columns (
			table_name TEXT PRIMARY KEY,
			column_name TEXT,
			geometry_type_name TEXT,
			srs_id INTEGER,
			z TINYINT,
			m TINYINT
		);
	`); err != nil {
		return err
	}
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS ship_positions (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			mmsi TEXT,
			ship_name TEXT,
			timestamp TEXT,
			longitude REAL,
			latitude REAL,
			sog REAL,
			cog REAL,
			heading INTEGER,
			navigational_status INTEGER,
			source TEXT
		);
	`); err != nil {
		return err
	}

	if _, err := db.Exec(`INSERT OR IGNORE INTO gpkg_contents(table_name, data_type, identifier, description, last_change, min_x, max_x, min_y, max_y, srs_id) VALUES ('ship_positions', 'features', 'ship_positions', 'AIS ship positions', datetime('now'), -180, 180, -90, 90, 4326)`); err != nil {
		return err
	}
	if _, err := db.Exec(`INSERT OR IGNORE INTO gpkg_geometry_columns(table_name, column_name, geometry_type_name, srs_id, z, m) VALUES ('ship_positions', 'geom', 'POINT', 4326, 0, 0)`); err != nil {
		return err
	}

	for _, feature := range features {
		mmsi := fmt.Sprintf("%v", feature.Properties["mmsi"])
		shipName := fmt.Sprintf("%v", feature.Properties["shipName"])
		timestamp := fmt.Sprintf("%v", feature.Properties["timestamp"])
		coords := feature.Geometry["coordinates"].([]float64)
		longitude := coords[0]
		latitude := coords[1]
		sog := fmt.Sprintf("%v", feature.Properties["sog"])
		cog := fmt.Sprintf("%v", feature.Properties["cog"])
		heading := fmt.Sprintf("%v", feature.Properties["heading"])
		navigationalStatus := fmt.Sprintf("%v", feature.Properties["navigationalStatus"])
		source := fmt.Sprintf("%v", feature.Properties["source"])

		if _, err := db.Exec(`INSERT INTO ship_positions(mmsi, ship_name, timestamp, longitude, latitude, sog, cog, heading, navigational_status, source) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, mmsi, shipName, timestamp, longitude, latitude, sog, cog, heading, navigationalStatus, source); err != nil {
			return err
		}
	}
	return nil
}

func emitFeature(cfg exportConfig, feature shipFeature) error {
	switch cfg.format {
	case "csv":
		return appendCSV(cfg.outputPath, feature)
	case "gpkg":
		var features []shipFeature
		if _, err := os.Stat(cfg.outputPath); err == nil {
			data, err := os.ReadFile(cfg.outputPath)
			if err != nil {
				return err
			}
			if len(data) > 0 {
				var existing featureCollection
				if err := json.Unmarshal(data, &existing); err == nil {
					features = append(features, existing.Features...)
				}
			}
		}
		features = append(features, feature)
		return writeGeoPackage(cfg.outputPath, features)
	case "geojson":
		fallthrough
	default:
		return appendGeoJSON(cfg.outputPath, feature)
	}
}

func runExporter(cfg exportConfig, apiKey string) error {
	url := "wss://stream.aisstream.io/v0/stream"
	ws, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		return fmt.Errorf("dial failed: %w", err)
	}
	defer ws.Close()

	subMsg := aisstream.SubscriptionMessage{
		APIKey:        apiKey,
		BoundingBoxes: [][][]float64{{{-90.0, -180.0}, {90.0, 180.0}}},
	}
	payload, err := json.Marshal(subMsg)
	if err != nil {
		return fmt.Errorf("marshal subscription message failed: %w", err)
	}
	if err := ws.WriteMessage(websocket.TextMessage, payload); err != nil {
		return fmt.Errorf("send subscription message failed: %w", err)
	}

	count := 0
	for {
		if !cfg.stream && count >= cfg.maxMessages {
			break
		}
		_, p, err := ws.ReadMessage()
		if err != nil {
			return fmt.Errorf("read message failed: %w", err)
		}
		var packet aisstream.AisStreamMessage
		if err := json.Unmarshal(p, &packet); err != nil {
			continue
		}
		feature, ok := toGeoJSONFeature(packet)
		if !ok {
			continue
		}
		if err := emitFeature(cfg, feature); err != nil {
			return err
		}
		count++
	}
	return nil
}

func main() {
	cfg := parseArgs(os.Args[1:])
	apiKey := os.Getenv("AISSTREAM_API_KEY")
	if apiKey == "" {
		log.Fatal("AISSTREAM_API_KEY environment variable is not set. Export it and try again.")
	}

	if err := runExporter(cfg, apiKey); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Exported data to %s using %s\n", cfg.outputPath, cfg.format)
}
