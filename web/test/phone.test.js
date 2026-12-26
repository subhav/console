import test from "node:test";
import assert from "node:assert/strict";
import {answersTo} from "../src/phone/answers.js";
import {retyped} from "../src/phone/composing.js";

test("answers a prompt says it has", () => {
    const says = (/** @type {string} */ prompt) => answersTo(prompt).map(({send, usual}) => usual ? `*${send}` : send).join(" ");
    for (const [prompt, want] of [
        ["Overwrite? [y/N] ", "y *n"],
        ["Do you want to continue? [Y/n] ", "*y n"],
        ["Is this OK? (yes/no)", "yes no"],
        ["Are you sure you want to continue connecting (yes/no/[fingerprint])? ", "yes no"],
        ["(1/3) Stage this hunk [y,n,q,a,d,j,J,g,/,e,?]? ", "y n q a d j J g / e ?"],
        ["Remove it? ([y]/n) ", "*y n"],
        ["Proceed (Y/N)? ", "Y N"],
        ["Press Enter to continue", "*"],
        ["Hit return when ready:", "*"],
        // Nothing to choose from, or not what to type.
        ["Name: ", ""],
        ["Password: ", ""],
        ["Name [my/project]: ", ""],
        ["Folder [/usr/local/bin]: ", ""],
        ["License (MIT): ", ""],
        ["[y/n] is what I asked. Why? ", ""],
        ["rm: remove regular file 'a (y/n).txt'? ", ""],
        ["", ""],
    ]) assert.equal(says(prompt), want, prompt);
});

test("a word being composed", () => {
    assert.equal(retyped("", "l"), "l");
    assert.equal(retyped("l", "ls"), "s");
    assert.equal(retyped("teh", "the"), "\x7f\x7fhe");
    assert.equal(retyped("ab", ""), "\x7f\x7f");
    assert.equal(retyped("😀", "😁"), "\x7f😁");
});
