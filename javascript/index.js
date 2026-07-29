import WebSocket from "ws";
import { buildSubscriptionMessage } from "./aisstream-client.js";

const socket = new WebSocket("wss://stream.aisstream.io/v0/stream");
const API_KEY = process.env.AISSTREAM_API_KEY;

socket.addEventListener("open", () => {
  if (!API_KEY) {
    console.error("AISSTREAM_API_KEY is not set. Export it before running this example.");
    socket.close();
    return;
  }

  const subscriptionMessage = buildSubscriptionMessage(API_KEY);
  console.log(JSON.stringify(subscriptionMessage));
  socket.send(JSON.stringify(subscriptionMessage));
});

socket.addEventListener("error", (event) => {
  console.log(event);
});

socket.addEventListener("message", (event) => {
  let aisMessage = JSON.parse(event.data);
  if (aisMessage["MessageType"] === "PositionReport") {
    let positionReport = aisMessage["Message"]["PositionReport"];
    console.log(
      `ShipId: ${positionReport["UserID"]} Latitude: ${positionReport["Latitude"]} Longitude: ${positionReport["Longitude"]}`
    );
  }
});
