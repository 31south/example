export function buildSubscriptionMessage(apiKey, boundingBoxes = [[[-180, -90], [180, 90]]]) {
    return {
        APIKey: apiKey,
        BoundingBoxes: boundingBoxes,
    };
}
