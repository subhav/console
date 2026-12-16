/**
 * The prompt: a CodeMirror 6 editor with shell highlighting.
 * Enter submits; Shift-Enter inserts a newline.
 */
import {
    EditorState, EditorView, Prec, keymap, drawSelection, placeholder,
    defaultKeymap, history, historyKeymap, insertNewline,
    StreamLanguage, syntaxHighlighting, defaultHighlightStyle, shell,
} from "@vendor/codemirror";

/**
 * @param {object} opts
 * @param {(text: string) => void} opts.onSubmit
 * @param {() => boolean} opts.onInterrupt Ctrl-C with nothing selected. Return
 *     false to let the key through (e.g. to copy).
 * @param {() => boolean} opts.onEOF Ctrl-D on an empty prompt.
 * @param {() => boolean} opts.onStop Ctrl-\ (in a terminal, SIGQUIT).
 * @returns {EditorView}
 */
export function createPrompt({onSubmit, onInterrupt, onEOF, onStop}) {
    const submitKeys = Prec.highest(keymap.of([
        {
            key: "Enter",
            run(view) {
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
        {
            key: "Ctrl-d",
            run: (view) => view.state.doc.length === 0 && onEOF(),
        },
    ]));

    return new EditorView({
        state: EditorState.create({
            extensions: [
                submitKeys,
                history(),
                drawSelection(),
                keymap.of([...defaultKeymap, ...historyKeymap]),
                StreamLanguage.define(shell),
                syntaxHighlighting(defaultHighlightStyle),
                EditorView.lineWrapping,
                placeholder("command"),
            ],
        }),
    });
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
