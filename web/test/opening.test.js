import {test} from "node:test";
import assert from "node:assert/strict";
import {clickOpens} from "../src/console/opening.js";

test("what a click opens a file in suits the file and the host, or is as set", () => {
    const desktop = {desktop: true, editor: "Vim", scripts: [".bat"]};
    const bare = {...desktop, editor: ""};
    const remote = {...desktop, desktop: false};
    /** @type {[Parameters<typeof clickOpens>[0], string, Parameters<typeof clickOpens>[2], string][]} */
    const cases = [
        [desktop, "file:///a.pdf", "", "app"], [desktop, "file:///a.go#12", "", "editor"], [desktop, "file:///a.BAT. ", "", "editor"],
        [bare, "file:///a.go#12", "", "app"], [bare, "file:///a.bat", "", "panel"], [remote, "file:///a.go#12", "", "panel"],
        [desktop, "file:///a.pdf", "panel", "panel"],
        [desktop, "file:///a.pdf", "editor", "editor"], [remote, "file:///a.pdf", "editor", "editor"], [bare, "file:///a.pdf", "editor", "app"],
        // Not a script, which would run.
        [desktop, "file:///a.go#12", "app", "app"], [desktop, "file:///a.bat", "app", "editor"], [bare, "file:///a.bat", "app", "panel"], [remote, "file:///a.pdf", "app", "panel"],
    ];
    for (const [host, uri, set, want] of cases) assert.equal(clickOpens(host, uri, set), want, `${uri}, set to ${set || "nothing"}`);
});
