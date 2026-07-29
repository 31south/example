import test from "node:test";
import assert from "node:assert/strict";
import { buildSubscriptionMessage } from "../aisstream-client.js";

test("buildSubscriptionMessage uses the APIKey field name", () => {
    const message = buildSubscriptionMessage("demo-key", [[[-180, -90], [180, 90]]]);

    assert.equal(message.APIKey, "demo-key");
    assert.equal(message.APIkey, undefined);
    assert.deepEqual(message.BoundingBoxes, [[[-180, -90], [180, 90]]]);
});
