/**
 * The prompt: a CodeMirror 6 editor with shell highlighting. Its keys are
 * the "prompt" ones in keymap.js; the rest are CodeMirror's, which follow
 * the platform. (Keys that work everywhere, like Ctrl-C and Ctrl-L, are the
 * console's: see globalKey.)
 *
 * @typedef {import("./protocol").Completion} Completion
 * @typedef {{word: string, items: Completion[]}} Completions
 */
import {
    EditorState, EditorView, Prec, Annotation, Compartment, keymap, drawSelection,
    defaultKeymap, history, historyKeymap, insertNewline, deleteGroupBackward, cursorLineUp, cursorLineDown,
    StreamLanguage, syntaxHighlighting, classHighlighter, shell,
    autocompletion, startCompletion, completionStatus, acceptCompletion, moveCompletionSelection,
} from "@vendor/codemirror";
import {bindings} from "./keymap.js";

/**
 * @param {object} opts
 * @param {(text: string) => void} opts.onSubmit
 * @param {() => boolean} opts.onEOF Ctrl-D on an empty prompt.
 * @param {() => string[]} opts.history entries, oldest first
 * @param {(before: string) => Promise<Completions | null>} opts.complete
 *     completions for the text before the cursor, or null for none
 * @returns {EditorView}
 */
export function createPrompt({onSubmit, onEOF, history: entries, complete}) {
    /** @param {EditorView} view */
    const submit = (view) => {
        if (completionStatus(view.state) === "active") return acceptCompletion(view);
        // Blank text too: a running program may be waiting for Enter.
        const text = view.state.doc.toString();
        view.dispatch({changes: {from: 0, to: view.state.doc.length}});
        onSubmit(text);
        return true;
    };
    /**
     * Moves through the open completion list, if there is one.
     * @param {EditorView} view
     * @param {boolean} forward
     */
    const inList = (view, forward) => completionStatus(view.state) === "active" && moveCompletionSelection(forward)(view);
    const lists = completions(complete, entries);
    const past = shellHistory(entries);
    /** @type {Record<string, (view: EditorView) => boolean>} */
    const actions = {
        run: submit,
        newline: insertNewline,
        complete: lists.tab,
        // Ctrl-K and Ctrl-J too, so they also move in a list and between
        // lines, which CodeMirror does for the arrows. Handled even with
        // nowhere to go, or the browser would take Ctrl-J (Downloads).
        up: (view) => (inList(view, false) || past.back(view) || cursorLineUp(view), true),
        down: (view) => (inList(view, true) || past.forward(view) || cursorLineDown(view), true),
        searchHistory: lists.searchHistory,
        eof: (view) => view.state.doc.length === 0 && onEOF(),
        deleteWord: deleteGroupBackward,
    };

    const view = new EditorView({
        state: EditorState.create({
            extensions: [
                appearance.of(EditorView.darkTheme.of(dark.matches)),
                // Before the prompt's keys, so the list's win while it's open.
                lists.extension,
                Prec.highest(keymap.of(bindings("prompt", actions))),
                past.extension,
                history(),
                drawSelection(),
                keymap.of([...defaultKeymap, ...historyKeymap]),
                StreamLanguage.define(shell),
                syntaxHighlighting(classHighlighter),
                EditorView.lineWrapping,
                // No placeholder: the prompt says what it's for, and while a
                // command runs, the input goes to it.
                EditorView.contentAttributes.of({"aria-label": "Command line"}),
            ],
        }),
    });
    dark.addEventListener("change", () => {
        view.dispatch({effects: appearance.reconfigure(EditorView.darkTheme.of(dark.matches))});
    });
    return view;
}

/**
 * The system's appearance. Colors are CSS variables that follow it (app.css),
 * syntax colors included (classHighlighter's tok-* classes); CodeMirror's own
 * theme (cursor, selection, completion list) is told whether it's dark.
 */
const dark = matchMedia("(prefers-color-scheme: dark)");
const appearance = new Compartment();

/** Marks the changes history navigation makes, so typing can be told apart. */
const fromHistory = Annotation.define();

/**
 * Up on the first line and Down on the last go back and forth through
 * history, like readline. With text typed, only entries starting with it
 * match, like zsh's up-line-or-search; that text is restored at the end.
 * @param {() => string[]} entries
 */
function shellHistory(entries) {
    let index = -1; // entries back from the newest; -1 is the typed text
    let draft = "";

    /** @param {-1 | 1} dir -1 for older */
    const move = (dir) => (/** @type {EditorView} */ view) => {
        const {state} = view;
        const line = state.doc.lineAt(state.selection.main.head);
        if (dir < 0 ? line.number !== 1 : line.number !== state.doc.lines) return false;
        const list = entries();
        if (index === -1) draft = state.doc.toString();
        const current = state.doc.toString();
        let i = index;
        let text = null;
        for (i -= dir; i >= 0 && i < list.length; i -= dir) {
            const entry = list[list.length - 1 - i];
            if (entry.startsWith(draft) && entry !== current) {
                text = entry;
                break;
            }
        }
        if (text === null) {
            if (dir < 0) return list.length > 0; // nothing older: stay
            if (index === -1) return false;
            i = -1;
            text = draft;
        }
        index = i;
        view.dispatch({
            changes: {from: 0, to: state.doc.length, insert: text},
            selection: {anchor: text.length},
            annotations: fromHistory.of(true),
            scrollIntoView: true,
        });
        return true;
    };

    return {
        back: move(-1),
        forward: move(1),
        extension: EditorView.updateListener.of((u) => {
            if (u.docChanged && !u.transactions.some((tr) => tr.annotation(fromHistory))) index = -1;
        }),
    };
}

/**
 * The completion lists: Tab completes the word before the cursor, as in
 * bash: one candidate is inserted; several insert their common prefix and
 * open a list. Ctrl-R searches history for the line, fuzzily.
 * @param {(before: string) => Promise<Completions | null>} complete
 * @param {() => string[]} entries history, oldest first
 */
function completions(complete, entries) {
    /** @type {import("@codemirror/autocomplete").CompletionResult | null} */
    let pending = null;

    /**
     * Ctrl-R: a list of past commands, newest first, narrowed fuzzily by the
     * line as typed. Recency orders matches that are equally good. Again,
     * Ctrl-R goes to the next.
     * @param {EditorView} view
     */
    function searchHistory(view) {
        if (completionStatus(view.state) === "active") return moveCompletionSelection(true)(view);
        const seen = new Set();
        /** @type {string[]} */
        const recent = [];
        const list = entries();
        for (let i = list.length - 1; i >= 0 && recent.length < MAX_HISTORY; i--) {
            const entry = list[i];
            if (entry.trim() && !seen.has(entry)) {
                seen.add(entry);
                recent.push(entry);
            }
        }
        if (!recent.length) return true;
        // Boosts run from 99 to -99: spread them by log of the age, so
        // recent commands are told apart more finely than old ones.
        const scale = 198 / Math.log(recent.length + 1);
        pending = {
            from: 0,
            options: recent.map((entry, age) => ({
                label: entry,
                // As long as the label, so the matched letters line up.
                displayLabel: entry.replaceAll("\n", "↵"),
                boost: Math.round(99 - scale * Math.log(age + 1)),
                apply: (/** @type {EditorView} */ v) => v.dispatch({
                    changes: {from: 0, to: v.state.doc.length, insert: entry},
                    selection: {anchor: entry.length},
                }),
            })),
            validFor: () => true,
            // The display labels line up with the labels, so the letters
            // matched in one are the ones to mark in the other.
            getMatch: (_, matched) => matched ?? [],
        };
        startCompletion(view);
        return true;
    }

    /** @param {EditorView} view */
    async function completeWord(view) {
        const pos = view.state.selection.main.head;
        const before = view.state.sliceDoc(0, pos);
        const result = await complete(before);
        // Drop the answer if the text changed while waiting.
        if (!result?.items.length || view.state.sliceDoc(0, view.state.selection.main.head) !== before) return;
        const from = pos - result.word.length;
        const {items} = result;
        /** @param {Completion} c */
        const text = (c) => c.insert + (c.nospace ? "" : " ");
        if (items.length === 1) {
            insert(view, from, pos, text(items[0]));
            return;
        }
        const prefix = commonPrefix(items.map((c) => c.insert));
        if (prefix.length > result.word.length) insert(view, from, pos, prefix);
        pending = {
            from,
            options: items.map((c) => ({label: c.insert, displayLabel: c.label, apply: text(c)})),
            validFor: /^\S*$/,
        };
        startCompletion(view);
    }

    return {
        searchHistory,
        /** @param {EditorView} view */
        tab(view) {
            if (completionStatus(view.state) === "active") return acceptCompletion(view);
            if (!view.state.selection.main.empty) return false;
            completeWord(view);
            return true; // even when nothing comes back: Tab never leaves the prompt
        },
        extension: autocompletion({
            override: [(context) => (context.explicit ? pending : null)],
            activateOnTyping: false,
            icons: false,
        }),
    };
}

/** How many distinct past commands Ctrl-R searches, newest first. */
const MAX_HISTORY = 10_000;

/**
 * @param {EditorView} view
 * @param {number} from
 * @param {number} to
 * @param {string} text
 */
function insert(view, from, to, text) {
    view.dispatch({changes: {from, to, insert: text}, selection: {anchor: from + text.length}});
}

/** @param {string[]} strings */
function commonPrefix(strings) {
    let prefix = strings[0] ?? "";
    for (const s of strings) {
        while (!s.startsWith(prefix)) prefix = prefix.slice(0, -1);
    }
    return prefix;
}

/**
 * Highlights a finished command for display in an input cell, using the same
 * language as the prompt.
 * @param {string} text
 * @returns {HTMLElement}
 */
export function highlighted(text) {
    const view = new EditorView({
        state: EditorState.create({
            doc: text,
            extensions: [
                EditorState.readOnly.of(true),
                EditorView.editable.of(false),
                StreamLanguage.define(shell),
                syntaxHighlighting(classHighlighter),
                EditorView.lineWrapping,
            ],
        }),
    });
    return view.dom;
}
