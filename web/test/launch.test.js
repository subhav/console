import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {launchOf, launchQuery, placeOf, placeQuery} from "../src/launch.js";

// The app's own test (launch_test.go) has the same examples.
test("a page is launched with what the app says", () => {
    const none = launchOf("");
    for (const {query, launch} of JSON.parse(readFileSync(new URL("shared/launch.json", import.meta.url), "utf8"))) {
        assert.deepEqual(launchOf(query), {...none, ...launch});
        assert.deepEqual(launchOf(launchQuery(launchOf(query))), launchOf(query));
        assert.deepEqual(placeOf(placeQuery(launch.place ?? {})), launch.place ?? {});
    }
});
