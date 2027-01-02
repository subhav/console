import {test} from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {parseLaunch, launchQuery, parsePlace, placeQuery} from "../src/app/launch.js";

// The app's own test (launch_test.go) has the same examples.
test("a page is launched with what the app says", () => {
    const none = parseLaunch("");
    for (const {query, launch} of JSON.parse(readFileSync(new URL("shared/launch.json", import.meta.url), "utf8"))) {
        assert.deepEqual(parseLaunch(query), {...none, ...launch});
        assert.deepEqual(parseLaunch(launchQuery(parseLaunch(query))), parseLaunch(query));
        assert.deepEqual(parsePlace(placeQuery(launch.place ?? {})), launch.place ?? {});
    }
});
