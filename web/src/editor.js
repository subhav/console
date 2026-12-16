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
 * @param {(command: string) => void} opts.onSubmit
 * @returns {EditorView}
 */
export function createPrompt({onSubmit}) {
    const submitKeys = Prec.highest(keymap.of([
        {
            key: "Enter",
            run(view) {
                const text = view.state.doc.toString();
                if (text.trim() === "") return true;
                view.dispatch({changes: {from: 0, to: view.state.doc.length}});
                onSubmit(text);
                return true;
            },
        },
        {key: "Shift-Enter", run: insertNewline},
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
