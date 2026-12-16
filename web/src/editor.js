/**
 * The prompt: a CodeMirror 6 editor with shell highlighting.
 * Enter submits; Shift-Enter inserts a newline. Up and Down go through the
 * shell's history, and Tab completes, both supplied by the caller.
 *
 * @typedef {import("./protocol").Completion} Completion
 * @typedef {{word: string, items: Completion[]}} Completions
 */
import {
    EditorState, EditorView, Prec, Annotation, keymap, drawSelection,
    defaultKeymap, history, historyKeymap, insertNewline,
    StreamLanguage, syntaxHighlighting, defaultHighlightStyle, shell,
    autocompletion, startCompletion, completionStatus, acceptCompletion,
} from "@vendor/codemirror";

/**
 * @param {object} opts
 * @param {(text: string) => void} opts.onSubmit
 * @param {() => boolean} opts.onInterrupt Ctrl-C with nothing selected. Return
 *     false to let the key through (e.g. to copy).
 * @param {() => boolean} opts.onEOF Ctrl-D on an empty prompt.
 * @param {() => boolean} opts.onStop Ctrl-\ (in a terminal, SIGQUIT).
 * @param {() => void} opts.onClear Ctrl-L.
 * @param {(by: number) => void} opts.onNavigate Ctrl-Up (-1) and Ctrl-Down (1).
 * @param {() => string[]} opts.history entries, oldest first
 * @param {(before: string) => Promise<Completions | null>} opts.complete
 *     completions for the text before the cursor, or null for none
 * @returns {EditorView}
 */
export function createPrompt({onSubmit, onInterrupt, onEOF, onStop, onClear, onNavigate, history: entries, complete}) {
    const submitKeys = Prec.highest(keymap.of([
        {
            key: "Enter",
            run(view) {
                if (completionStatus(view.state) === "active") return acceptCompletion(view);
                // Blank text too: a running program may be waiting for Enter.
                const text = view.state.doc.toString();
                view.dispatch({changes: {from: 0, to: view.state.doc.length}});
                onSubmit(text);
                return true;
            },
        },
        {key: "Shift-Enter", run: insertNewline},
        {
            key: "Ctrl-c",
            run: (view) => view.state.selection.main.empty && onInterrupt(),
        },
        {key: "Ctrl-\\", run: () => onStop()},
        {key: "Ctrl-l", run: () => (onClear(), true)},
        {key: "Ctrl-ArrowUp", run: () => (onNavigate(-1), true)},
        {key: "Ctrl-ArrowDown", run: () => (onNavigate(1), true)},
        {
            key: "Ctrl-d",
            run: (view) => view.state.doc.length === 0 && onEOF(),
        },
    ]));

    return new EditorView({
        state: EditorState.create({
            extensions: [
                // Before submitKeys, so its keys win while the list is open.
                tabCompletion(complete),
                submitKeys,
                shellHistory(entries),
                history(),
                drawSelection(),
                keymap.of([...defaultKeymap, ...historyKeymap]),
                StreamLanguage.define(shell),
                syntaxHighlighting(defaultHighlightStyle),
                EditorView.lineWrapping,
                // No placeholder: the prompt says what it's for, and while a
                // command runs, the input goes to it.
                EditorView.contentAttributes.of({"aria-label": "Command line"}),
            ],
        }),
    });
}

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

    return [
        keymap.of([{key: "ArrowUp", run: move(-1)}, {key: "ArrowDown", run: move(1)}]),
        EditorView.updateListener.of((u) => {
            if (u.docChanged && !u.transactions.some((tr) => tr.annotation(fromHistory))) index = -1;
        }),
    ];
}

/**
 * Tab completes the word before the cursor, as in bash: one candidate is
 * inserted; several insert their common prefix and open a list.
 * @param {(before: string) => Promise<Completions | null>} complete
 */
function tabCompletion(complete) {
    /** @type {import("@codemirror/autocomplete").CompletionResult | null} */
    let pending = null;

    /** @param {EditorView} view */
    async function tab(view) {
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

    return [
        autocompletion({
            override: [(context) => (context.explicit ? pending : null)],
            activateOnTyping: false,
            icons: false,
        }),
        keymap.of([{
            key: "Tab",
            run(view) {
                if (completionStatus(view.state) === "active") return acceptCompletion(view);
                if (!view.state.selection.main.empty) return false;
                tab(view);
                return true; // even when nothing comes back: Tab never leaves the prompt
            },
        }]),
    ];
}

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
                syntaxHighlighting(defaultHighlightStyle),
                EditorView.lineWrapping,
            ],
        }),
    });
    return view.dom;
}
