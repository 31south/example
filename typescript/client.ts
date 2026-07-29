import WebSocket from "ws";

const socket = new WebSocket("wss://stream.aisstream.io/v0/stream");

socket.onopen = function () {
    const apiKey = process.env.AISSTREAM_API_KEY || "YOUR API KEY";
    const subscriptionMessage = {
        APIKey: apiKey,
        BoundingBoxes: [[[-180, -90], [180, 90]]],
    };
    socket.send(JSON.stringify(subscriptionMessage));
};

socket.onmessage = function (event) {
    console.log(event.data);
};
