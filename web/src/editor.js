/**
 * The prompt: a CodeMirror 6 editor with shell highlighting. Its keys are
 * the "prompt" ones in keymap.js; the rest are CodeMirror's, which follow
 * the platform. (Keys that work everywhere, like Ctrl-C and Ctrl-L, are the
 * console's: see globalKey.)
 *
 */
import {
    EditorState, EditorView, Prec, Compartment, keymap,
    defaultKeymap, history, historyKeymap, insertNewline, deleteGroupBackward,
    StreamLanguage, syntaxHighlighting, classHighlighter, highlightCode, shell,
} from "@vendor/codemirror";
import {bindings} from "./keymap.js";
import {dark, offAppearance, onAppearance} from "./appearance.js";

const language = StreamLanguage.define(shell);

/**
 * @param {object} opts
 * @param {(text: string) => void} opts.onSubmit
 * @returns {{view: EditorView, dispose: () => void}}
 */
export function createPrompt({onSubmit}) {
    /** @param {EditorView} view */
    const submit = (view) => {
        // Blank text too: a running program may be waiting for Enter.
        const text = view.state.doc.toString();
        view.dispatch({changes: {from: 0, to: view.state.doc.length}});
        onSubmit(text);
        return true;
    };
    /** @type {Record<string, (view: EditorView) => boolean>} */
    const actions = {
        run: submit,
        newline: insertNewline,
        deleteWord: deleteGroupBackward,
    };

    const view = new EditorView({
        state: EditorState.create({
            extensions: [
                appearance.of(EditorView.darkTheme.of(dark())),
                Prec.highest(keymap.of(bindings("prompt", actions))),
                history(),
                keymap.of([...defaultKeymap, ...historyKeymap]),
                language,
                syntaxHighlighting(classHighlighter),
                EditorView.lineWrapping,
                // No placeholder: the prompt says what it's for, and while a
                // command runs, the input goes to it.
                // Nor the browser's writing help (Edge's Compose, Chrome's
                // suggestions): it's a command line.
                EditorView.contentAttributes.of({"aria-label": "Command line", writingsuggestions: "false"}),
            ],
        }),
    });
    const setDark = () => view.dispatch({effects: appearance.reconfigure(EditorView.darkTheme.of(dark()))});
    onAppearance(setDark);
    return {
        view,
        dispose() {
            offAppearance(setDark);
            view.destroy();
        },
    };
}

/**
 * The appearance. Colors are CSS variables that follow it (app.css),
 * syntax colors included (classHighlighter's tok-* classes); CodeMirror's own
 * theme (cursor, selection, completion list) is told whether it's dark.
 */
const appearance = new Compartment();

/**
 * @param {EditorView} view
 * @param {number} from
 * @param {number} to
 * @param {string} text
 */
function insert(view, from, to, text) {
    view.dispatch({changes: {from, to, insert: text}, selection: {anchor: from + text.length}});
}

/**
 * A finished command's text, highlighted as the prompt has it. It's only
 * text: an editor, though it can't be typed in, has observers and listeners of
 * its own, too much for each of a thousand commands.
 * @param {string} text
 * @returns {HTMLElement}
 */
export function highlighted(text) {
    const el = document.createElement("div");
    el.className = "input-text";
    highlightCode(text, language.parser.parse(text), classHighlighter, (part, classes) => {
        if (!classes) return el.append(part);
        const span = document.createElement("span");
        span.className = classes;
        span.textContent = part;
        el.append(span);
    }, () => el.append("\n"));
    return el;
}
