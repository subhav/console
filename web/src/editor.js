/**
 * The prompt: a CodeMirror 6 editor with shell highlighting. Its keys are
 * the "prompt" ones in keymap.js; the rest are CodeMirror's, which follow
 * the platform. (Keys that work everywhere, like Ctrl-C and Ctrl-L, are the
 * console's: see globalKey.)
 *
 */
import {
    EditorState, EditorView, Prec, Annotation, Compartment, keymap,
    defaultKeymap, history, historyKeymap, isolateHistory, insertNewline, deleteGroupBackward, cursorLineUp, cursorLineDown,
    StreamLanguage, syntaxHighlighting, classHighlighter, highlightCode, shell,
} from "@vendor/codemirror";
import {bindings} from "./keymap.js";
import {dark, offAppearance, onAppearance} from "./appearance.js";

const language = StreamLanguage.define(shell);

/**
 * @param {object} opts
 * @param {(text: string) => void} opts.onSubmit
 * @param {() => boolean} opts.onEOF Ctrl-D on an empty prompt.
 * @param {() => boolean} opts.onSuspend Ctrl-Z on an empty prompt: whether
 *     there was a command to suspend.
 * @param {() => string[]} opts.history entries, oldest first
 * @returns {{view: EditorView, dispose: () => void}}
 */
export function createPrompt({onSubmit, onEOF, onSuspend, history: entries}) {
    /** @param {EditorView} view */
    const submit = (view) => {
        // Blank text too: a running program may be waiting for Enter.
        const text = view.state.doc.toString();
        view.dispatch({changes: {from: 0, to: view.state.doc.length}});
        onSubmit(text);
        return true;
    };
    const past = shellHistory(entries);
    /** @type {Record<string, (view: EditorView) => boolean>} */
    const actions = {
        run: submit,
        newline: insertNewline,
        // Up and Down: between lines, or through history.
        up: (view) => (past.back(view) || cursorLineUp(view), true),
        down: (view) => (past.forward(view) || cursorLineDown(view), true),
        eof: (view) => !view.state.doc.length && onEOF(),
        suspend: (view) => !view.state.doc.length && onSuspend(),
        deleteWord: deleteGroupBackward,
    };

    const view = new EditorView({
        state: EditorState.create({
            extensions: [
                appearance.of(EditorView.darkTheme.of(dark())),
                Prec.highest(keymap.of(bindings("prompt", actions))),
                past.extension,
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

/** Marks clearLine's transaction, which drops what goes with the line. */
const cleared = Annotation.define();

/**
 * Ctrl-C at an idle prompt, as in a shell: clears the line, and with it its
 * suggestion, the completion list or the one Tab is waiting for, and the
 * place in history. Unlike in a shell, it's undone like any other change.
 * @param {EditorView} view
 */
export function clearLine(view) {
    view.dispatch({
        changes: {from: 0, to: view.state.doc.length},
        // Its own step to undo, not merged with the typing before.
        annotations: [cleared.of(true), isolateHistory.of("full")],
        userEvent: "delete.cut",
    });
}

/** @param {import("@codemirror/view").ViewUpdate} u */
const wasCleared = (u) => u.transactions.some((tr) => tr.annotation(cleared));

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
        const current = state.doc.toString();
        if (index === -1) draft = current;
        let text = null;
        let i = index - dir;
        for (; i >= 0 && i < list.length; i -= dir) {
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
            if (wasCleared(u) || u.docChanged && !u.transactions.some((tr) => tr.annotation(fromHistory))) index = -1;
        }),
    };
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
