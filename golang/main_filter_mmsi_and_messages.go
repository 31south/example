//go:build ignore

package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"

	aisstream "github.com/aisstream/ais-message-models/golang/aisStream"
	"github.com/gorilla/websocket"
)

func main() {
	apiKey := os.Getenv("AISSTREAM_API_KEY")
	if apiKey == "" {
		log.Fatal("AISSTREAM_API_KEY environment variable is not set. Export it and try again.")
	}

	url := "wss://stream.aisstream.io/v0/stream"
	ws, http, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		log.Fatalf("dial failed: %v", err)
	}
	_ = http
	defer ws.Close()

	subMsg := aisstream.SubscriptionMessage{
		APIKey:        apiKey,
		BoundingBoxes: [][][]float64{{{-90.0, -180.0}, {90.0, 180.0}}}, // bounding box for the entire world
	}

	subMsgBytes, err := json.Marshal(subMsg)
	if err != nil {
		log.Fatalf("marshal subscription message failed: %v", err)
	}
	if err := ws.WriteMessage(websocket.TextMessage, subMsgBytes); err != nil {
		log.Fatalf("send subscription message failed: %v", err)
	}

	for {
		_, p, err := ws.ReadMessage()
		if err != nil {
			log.Printf("connection closed: %v", err)
			return
		}
		var packet aisstream.AisStreamMessage

		err = json.Unmarshal(p, &packet)
		if err != nil {
			log.Printf("unmarshal message failed: %v", err)
			continue
		}

		var shipName string
		// field may or may not be populated
		if packetShipName, ok := packet.MetaData["ShipName"]; ok {
			shipName = packetShipName.(string)
		}

		switch packet.MessageType {
		case aisstream.POSITION_REPORT:
			var positionReport aisstream.PositionReport
			positionReport = *packet.Message.PositionReport
			fmt.Printf("MMSI: %d Ship Name: %s Latitude: %f Longitude: %f\n",
				positionReport.UserID, shipName, positionReport.Latitude, positionReport.Longitude)
		}
	}
}
