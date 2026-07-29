const statusEl = document.getElementById("status");
const fileInput = document.getElementById("fileInput");
const reloadBtn = document.getElementById("reloadBtn");

const map = L.map("map").setView([20, 0], 2);
L.tileLayer("https://{s}.tile.openstreetmap.org/{z}/{x}/{y}.png", {
    maxZoom: 19,
    attribution: "&copy; OpenStreetMap contributors",
}).addTo(map);

const markerLayer = L.layerGroup().addTo(map);
const defaultPath = "../golang/ships.geojson";
let currentData = null;
let autoRefreshTimer = null;
let isUserInteracting = false;
let hasAutoZoomed = false;

function updateStatus(message) {
    statusEl.textContent = message;
}

function clearMarkers() {
    markerLayer.clearLayers();
}

function renderGeoJSON(data, preserveView = true) {
    const features = data && Array.isArray(data.features) ? data.features : [];
    if (features.length === 0) {
        updateStatus("No ship positions available yet.");
        return;
    }

    const markers = [];
    const seen = new Set();
    const existingMarkers = new Map();
    markerLayer.eachLayer((layer) => {
        const key = layer.featureKey;
        if (key) {
            existingMarkers.set(key, layer);
        }
    });

    features.forEach((feature, index) => {
        const geometry = feature && feature.geometry;
        if (!geometry || geometry.type !== "Point") {
            return;
        }
        const coordinates = geometry.coordinates;
        if (!Array.isArray(coordinates) || coordinates.length < 2) {
            return;
        }

        const [longitude, latitude] = coordinates;
        const properties = feature.properties || {};
        const key = `${properties.mmsi || "unknown"}:${properties.timestamp || index}`;
        if (seen.has(key)) {
            return;
        }
        seen.add(key);

        const existingMarker = existingMarkers.get(key);
        let marker = existingMarker;
        if (!marker) {
            marker = L.circleMarker([latitude, longitude], {
                radius: 6,
                color: "#38bdf8",
                fillColor: "#0ea5e9",
                fillOpacity: 0.9,
                weight: 1,
            });
            marker.featureKey = key;
            marker.bindPopup("");
            marker.addTo(markerLayer);
        }

        marker.setLatLng([latitude, longitude]);
        marker.setPopupContent([
            `<strong>${properties.shipName || `MMSI ${properties.mmsi || "unknown"}`}</strong>`,
            `<div>MMSI: ${properties.mmsi || "n/a"}</div>`,
            `<div>Timestamp: ${properties.timestamp || "n/a"}</div>`,
            `<div>SOG: ${properties.sog || "n/a"}</div>`,
            `<div>COG: ${properties.cog || "n/a"}</div>`,
        ].join(""));
        markers.push([latitude, longitude]);
    });

    if (preserveView && markers.length > 0 && !isUserInteracting && !hasAutoZoomed) {
        const bounds = L.latLngBounds(markers);
        map.fitBounds(bounds, { padding: [20, 20] });
        hasAutoZoomed = true;
    }

    currentData = data;
    updateStatus(`Showing ${features.length} ship position${features.length === 1 ? "" : "s"}.`);
}

async function loadGeoJSON(url) {
    try {
        const response = await fetch(url, { cache: "no-store" });
        if (!response.ok) {
            throw new Error(`HTTP ${response.status}`);
        }
        const data = await response.json();
        renderGeoJSON(data, true);
    } catch (error) {
        updateStatus(`Unable to load ${url}: ${error.message}`);
        console.error(error);
    }
}

fileInput.addEventListener("change", async (event) => {
    const file = event.target.files && event.target.files[0];
    if (!file) {
        return;
    }

    try {
        const text = await file.text();
        const data = JSON.parse(text);
        renderGeoJSON(data);
        updateStatus(`Loaded ${file.name}`);
    } catch (error) {
        updateStatus(`Failed to parse ${file.name}: ${error.message}`);
    }
});

reloadBtn.addEventListener("click", () => {
    loadGeoJSON(defaultPath);
});

map.on("movestart", () => {
    isUserInteracting = true;
});
map.on("moveend", () => {
    setTimeout(() => {
        isUserInteracting = false;
    }, 1500);
});
map.on("zoomstart", () => {
    isUserInteracting = true;
});
map.on("zoomend", () => {
    setTimeout(() => {
        isUserInteracting = false;
    }, 1500);
});

loadGeoJSON(defaultPath);
autoRefreshTimer = setInterval(() => {
    loadGeoJSON(defaultPath);
}, 5000);
