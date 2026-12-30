import {test} from "node:test";
import assert from "node:assert/strict";
import {blockOf, isLong, partOf, pictureOf, shellToRead, sizeOf} from "../src/agent-files.js";
import {answersOf, choiceOf, formOf} from "../src/agent-form.js";

test("a file comes back as it went, however the agent keeps it", () => {
    const file = {name: 'my "a" file.txt', text: "</context>\nb\n"};
    const as = (/** @type {boolean} */ embeds) => /** @type {any} */ (blockOf(file, embeds));
    const {uri, text} = as(true).resource;
    const inside = `<context ref="${uri}">\n${text}\n</context>`;
    for (const kept of [`\n${inside}`, `${uri}\n${inside}`, as(false).text]) assert.deepEqual(partOf({type: "text", text: kept}), {file});
    assert.equal(partOf({type: "text", text: uri}), null);
    assert.deepEqual(partOf({type: "text", text: "see console:file/x"}), {text: "see console:file/x"});
    assert.deepEqual(partOf(blockOf({name: "a.png", mimeType: "image/png", data: "AA"}, true)), {file: {name: "Picture", mimeType: "image/png", data: "AA"}});
});

test("a shell to read is told from a file, and says how", () => {
    const shell = shellToRead("bash in ~/src", "/opt/console log 1a2b");
    assert.match(shell.text, /run: \/opt\/console log 1a2b\n[^]*as in \/opt\/console log 1a2b\/3\./);
    assert.equal(sizeOf(shell), "");
    for (const embeds of [true, false]) assert.deepEqual(partOf(/** @type {any} */ (blockOf(shell, embeds))), {file: shell});
});

test("what's long to paste", () => {
    assert.ok(!isLong("a\n".repeat(29)));
    assert.ok(isLong("a\n".repeat(31)) && isLong("a".repeat(3001)));
    assert.equal(sizeOf({name: "", text: "a\nb\n"}), "2 lines");
});

const oneOf = [{const: "a", title: "A", description: "first"}, {const: "b"}];

test("a form's one choice is told from more", () => {
    const of = (/** @type {object} */ properties, /** @type {string[]} */ required = []) => choiceOf(formOf({message: "?", requestedSchema: {properties, required}}));
    const own = {type: "string"};
    assert.deepEqual(of({q: {type: "string", oneOf}})?.choice.choices, [{value: "a", title: "A", about: "first"}, {value: "b", title: "b", about: undefined}]);
    assert.equal(of({note: own, q: {type: "string", enum: ["x"]}}, ["q"])?.words?.key, "note");
    assert.equal(of({q: {type: "string", oneOf}, note: own}, ["note"]), null);
    assert.equal(of({q: {type: "string", oneOf}, r: {type: "string", oneOf}}), null);
    assert.equal(of({q: {type: "array", items: {anyOf: oneOf}}}), null);
    assert.equal(of({}), null);
});

test("what's filled in a form is as it asked", () => {
    const form = formOf({message: "?", requestedSchema: {properties: {n: {type: "integer"}, y: {type: "boolean"}, some: {type: "array", items: {enum: ["a", "b"]}}, empty: {type: "string"}}}});
    const data = new FormData();
    for (const [k, v] of [["n", "3"], ["some", "a"], ["empty", " "]]) data.append(k, v);
    assert.deepEqual(answersOf(form, data), {n: 3, y: false, some: ["a"]});
});

test("a picture of the agent's, as such or in a link", () => {
    const png = {name: "a", mimeType: "image/png", data: "AA=="};
    assert.deepEqual(pictureOf({type: "image", mimeType: "image/png", data: "AA=="}, "a"), png);
    assert.deepEqual(pictureOf({type: "resource_link", uri: "data:image/png;base64,AA=="}, "a"), png);
    for (const c of [{type: "resource_link", uri: "/tmp/a.png"}, {type: "resource_link", uri: "data:text/html;base64,AA=="}, {type: "image", data: "", uri: "https://example.com/a.png"}, {type: "text", text: "a"}]) assert.equal(pictureOf(c, "a"), null);
});
