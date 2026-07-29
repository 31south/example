package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

func TestToCSVRowPreservesFields(t *testing.T) {
	feature := shipFeature{
		Geometry: map[string]any{"type": "Point", "coordinates": []float64{-0.1, 51.5}},
		Properties: map[string]any{
			"mmsi":       int32(123456789),
			"shipName":   "Example Ship",
			"timestamp":  "2026-07-26T01:00:00Z",
			"sog":        12.5,
			"cog":        90.0,
			"heading":    90,
			"source":     "aisstream",
		},
	}

	row := toCSVRow(feature)
	if row["shipName"] != "Example Ship" {
		t.Fatalf("expected ship name to be preserved, got %q", row["shipName"])
	}
	if row["mmsi"] != "123456789" {
		t.Fatalf("expected mmsi to be serialized, got %q", row["mmsi"])
	}
}

func TestWriteGeoPackageCreatesDatabase(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "ships.gpkg")
	features := []shipFeature{{
		Geometry: map[string]any{"type": "Point", "coordinates": []float64{-0.1, 51.5}},
		Properties: map[string]any{"mmsi": int32(123456789), "shipName": "Example Ship"},
	}}

	if err := writeGeoPackage(path, features); err != nil {
		t.Fatalf("writeGeoPackage returned error: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected output file to exist: %v", err)
	}

	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatalf("sql.Open failed: %v", err)
	}
	defer db.Close()

	var tableName string
	if err := db.QueryRow("SELECT name FROM sqlite_master WHERE type='table' AND name='gpkg_contents'").Scan(&tableName); err != nil {
		t.Fatalf("expected gpkg_contents table to exist: %v", err)
	}
	if tableName != "gpkg_contents" {
		t.Fatalf("unexpected table name %q", tableName)
	}
}
