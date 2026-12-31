/**
 * The prompt: a CodeMirror 6 editor with shell highlighting. Its keys are
 * the "prompt" ones in keymap.js; the rest are CodeMirror's, which follow
 * the platform. (Keys that work everywhere, like Ctrl-C and Ctrl-L, are the
 * console's: see globalKey.)
 *
 * @typedef {import("./protocol").Completion} Completion
 * @typedef {import("./session.js").Completions} Completions
 * @typedef {import("./protocol").Explained} Explained
 */
import {
    EditorState, EditorView, Prec, Annotation, Compartment, keymap,
    StateField, StateEffect, Decoration, WidgetType, showTooltip,
    defaultKeymap, history, historyKeymap, isolateHistory, insertNewline, deleteGroupBackward, toggleComment, cursorLineUp, cursorLineDown,
    cursorGroupLeft, cursorGroupRight,
    StreamLanguage, syntaxHighlighting, classHighlighter, highlightCode, shell,
    autocompletion, startCompletion, completionStatus, acceptCompletion, moveCompletionSelection, closeCompletion,
    drawSelection, selectNextOccurrence,
} from "@vendor/codemirror";
import {bindings} from "./keymap.js";
import {MAC} from "./keys.js";
import {dark, offAppearance, onAppearance} from "./appearance.js";

const language = StreamLanguage.define(shell);

/**
 * @param {object} opts
 * @param {(text: string) => void} opts.onSubmit
 * @param {() => boolean} opts.onEOF Ctrl-D on an empty prompt.
 * @param {() => boolean} opts.onSuspend Ctrl-Z on an empty prompt: whether
 *     there was a command to suspend.
 * @param {() => string[]} opts.history entries, oldest first
 * @param {(before: string) => Promise<Completions | null>} opts.complete
 *     completions for the text before the cursor, or null for none
 * @param {() => boolean} opts.explains whether completions can be explained
 * @param {(before: string, word: string) => Promise<Explained | null>} opts.explain
 *     what's known of a word that may go on from the text before it
 * @param {(line: string) => Promise<string>} opts.suggest
 *     a longer command line to suggest for one being typed, or ""
 * @param {(back: boolean) => void} opts.move
 *     back or forward through the directories the shell has been in
 * @returns {{view: EditorView, acceptSuggestion: () => boolean, dispose: () => void}}
 *     acceptSuggestion says whether there was one
 */
export function createPrompt({onSubmit, onEOF, onSuspend, history: entries, complete, explains, explain, suggest, move}) {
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
    const lists = completions(complete, explain, entries);
    const about = wordExplained(explain);
    const past = shellHistory(entries);
    const ahead = suggestions(suggest);
    /** @type {Record<string, (view: EditorView) => boolean>} */
    const actions = {
        run: submit,
        newline: insertNewline,
        complete: lists.tab,
        explain: (view) => explains() && (lists.explain(view) || about.toggle(view)),
        hideExplained: about.hide,
        // Up and Down: in a list, between lines, or through history.
        up: (view) => (inList(view, false) || past.back(view) || cursorLineUp(view), true),
        down: (view) => (inList(view, true) || past.forward(view) || cursorLineDown(view), true),
        searchHistory: lists.searchHistory,
        // With text, Ctrl-D is VS Code's; on a Mac, that's Cmd-D, and
        // Ctrl-D deletes forward, as in any text field there.
        eof: (view) => (view.state.doc.length ? !MAC && selectNextOccurrence(view) : onEOF()),
        suspend: (view) => !view.state.doc.length && onSuspend(),
        selectNext: selectNextOccurrence,
        comment: toggleComment,
        deleteWord: deleteGroupBackward,
        acceptSuggestion: ahead.accept,
        acceptSuggestionWord: ahead.acceptWord,
        // As in fish: on an empty line, through directories; otherwise by
        // word (which, on a Mac, Alt-Left and Alt-Right are anyway).
        previousDir: (view) => (view.state.doc.length ? cursorGroupLeft(view) : move(true), true),
        nextDir: (view) => (view.state.doc.length ? ahead.acceptWord(view) || cursorGroupRight(view) : move(false), true),
    };

    const view = new EditorView({
        state: EditorState.create({
            extensions: [
                appearance.of(EditorView.darkTheme.of(dark())),
                // Before the prompt's keys, so the list's win while it's open.
                lists.extension,
                Prec.highest(keymap.of(bindings("prompt", actions))),
                about.extension,
                past.extension,
                ahead.extension,
                history(),
                // The browser's own selection and caret, which look like the
                // rest of the platform's, until there's more than one cursor:
                // those CodeMirror draws.
                EditorState.allowMultipleSelections.of(true),
                drawn.of([]),
                EditorState.transactionExtender.of((tr) => {
                    const many = tr.newSelection.ranges.length > 1;
                    if (many === tr.startState.selection.ranges.length > 1) return null;
                    return {effects: drawn.reconfigure(many ? drawSelection() : [])};
                }),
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
        acceptSuggestion: () => ahead.accept(view),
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

/** drawSelection, while there's more than one cursor. */
const drawn = new Compartment();

/** Marks clearLine's transaction, which drops what goes with the line. */
const cleared = Annotation.define();

/**
 * Ctrl-C at an idle prompt, as in a shell: clears the line, and with it its
 * suggestion, the completion list or the one Tab is waiting for, and the
 * place in history. Unlike in a shell, it's undone like any other change.
 * @param {EditorView} view
 */
export function clearLine(view) {
    closeCompletion(view);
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
 * The completion lists: Tab completes the word before the cursor, as in
 * bash: one candidate is inserted; several insert their common prefix and
 * open a list. Ctrl-R searches history for the line, fuzzily.
 * @param {(before: string) => Promise<Completions | null>} complete
 * @param {(before: string, word: string) => Promise<Explained | null>} explain
 * @param {() => string[]} entries history, oldest first
 */
function completions(complete, explain, entries) {
    /** @type {import("@codemirror/autocomplete").CompletionResult | null} */
    let pending = null;
    let explaining = false; // the list open has a box, with what's known of the one selected
    let clears = 0; // clearLine drops a Tab's answer still to come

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
                apply: (/** @type {EditorView} */ v) => insert(v, 0, v.state.doc.length, entry),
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
        const n = clears;
        const result = await complete(before);
        // Drop the answer if the text changed while waiting.
        if (!result?.items.length || n !== clears || view.state.sliceDoc(0, view.state.selection.main.head) !== before) return;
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
        const start = view.state.sliceDoc(0, from);
        explaining = false;
        pending = {
            from,
            options: items.map((c) => ({
                label: c.insert, displayLabel: c.label, detail: c.detail, apply: text(c),
                info: () => (explaining ? explain(start, c.insert).then(explanation) : null),
            })),
            validFor: /^\S*$/,
        };
        startCompletion(view);
    }

    /**
     * F1: shows what's known of the one selected, and then of each as it's
     * selected; or no longer. CodeMirror asks as the selection moves, so it
     * moves on, and back.
     * @param {EditorView} view
     */
    function toggleExplaining(view) {
        if (completionStatus(view.state) !== "active") return false;
        const on = !explaining;
        explaining = false;
        if (moveCompletionSelection(true)(view)) {
            explaining = on;
            moveCompletionSelection(false)(view);
        }
        return true;
    }

    return {
        searchHistory,
        explain: toggleExplaining,
        /** @param {EditorView} view */
        tab(view) {
            if (completionStatus(view.state) === "active") return acceptCompletion(view);
            if (!view.state.selection.main.empty) return false;
            completeWord(view);
            return true; // even when nothing comes back: Tab never leaves the prompt
        },
        extension: [
            autocompletion({
                override: [(context) => (context.explicit ? pending : null)],
                activateOnTyping: false,
                icons: false,
                positionInfo: (view, list, option, box, space) => ({
                    style: explanationPlace(list, option, box, space, view.dom.querySelector(".cm-tooltip-above") !== null),
                }),
            }),
            EditorView.updateListener.of((u) => {
                if (wasCleared(u)) clears++;
            }),
        ],
    };
}

/**
 * F1 with no list open: a box with what's known of the word at the cursor, or
 * before it, till the line changes or the cursor moves.
 * @param {(before: string, word: string) => Promise<Explained | null>} explain
 */
function wordExplained(explain) {
    /** @typedef {import("@codemirror/view").Tooltip | null} Box */
    /** @type {import("@codemirror/state").StateEffectType<Box>} */
    const set = StateEffect.define();
    /** @type {StateField<Box>} */
    const field = StateField.define({
        create: () => /** @type {Box} */ (null),
        update(box, tr) {
            for (const e of tr.effects) if (e.is(set)) return e.value;
            // A list that opens has a box of its own.
            return tr.docChanged || tr.selection || completionStatus(tr.state) ? null : box;
        },
        provide: (f) => showTooltip.from(f),
    });
    /** @param {EditorView} view */
    const hide = (view) => {
        if (!view.state.field(field)) return false;
        view.dispatch({effects: set.of(null)});
        return true;
    };
    /** @param {EditorView} view */
    const show = async (view) => {
        const {state} = view;
        const {head} = state.selection.main;
        const line = state.doc.toString();
        const word = wordAt(line, head);
        if (!word) return;
        const dom = explanation(await explain(line.slice(0, word.from), word.text));
        if (view.state.doc !== state.doc || !view.state.selection.eq(state.selection) || completionStatus(view.state)) return;
        const box = document.createElement("div");
        box.className = "cm-completionInfo";
        box.append(dom);
        view.dispatch({effects: set.of({pos: word.from, create: () => ({dom: box})})});
    };
    return {
        hide,
        /** @param {EditorView} view */
        toggle(view) {
            if (!hide(view)) show(view);
            return true;
        },
        extension: field,
    };
}

/**
 * The word of a command line that the cursor is in, or else after.
 * @param {string} line
 * @param {number} cursor
 */
function wordAt(line, cursor) {
    const words = [...line.matchAll(/[^\s;&|()`]+/g)].map((m) => ({from: m.index, text: m[0]}));
    return words.findLast((w) => w.from <= cursor);
}

/**
 * What's in the box beside the list.
 * @param {Explained | null} e
 */
function explanation(e) {
    const el = document.createElement("div");
    el.className = "explained";
    /** @param {string} name @param {string} [text] */
    const add = (name, text = "") => {
        const part = document.createElement("div");
        part.className = name;
        part.textContent = text;
        el.append(part);
    };
    if (e) {
        add("of", e.of);
        add("text", e.text);
    }
    add("page", e ? e.page : "Nothing in the man pages");
    // The prompt keeps the focus, without which the list closes.
    el.addEventListener("mousedown", (down) => down.preventDefault());
    return el;
}

/**
 * Where it goes: beside the list, at the one selected, or if there's no room
 * there, past the list's end that's away from the prompt. CodeMirror's own
 * place then covers others in the list.
 * @typedef {{left: number, top: number, right: number, bottom: number}} Rect
 * @param {Rect} list
 * @param {Rect} option
 * @param {Rect} box
 * @param {Rect} space
 * @param {boolean} above whether the list is above the prompt
 */
function explanationPlace(list, option, box, space, above) {
    const width = box.right - box.left;
    const beside = space.right - list.right >= width ? "left: 100%" : list.left - space.left >= width ? "right: 100%" : "";
    if (beside) {
        const top = Math.max(space.top, Math.min(option.top, space.bottom - (box.bottom - box.top)));
        return `${beside}; top: ${top - list.top}px`;
    }
    const left = Math.min(0, space.right - width - list.left);
    return above
        ? `left: ${left}px; bottom: 100%; max-height: ${list.top - space.top}px`
        : `left: ${left}px; top: 100%; max-height: ${space.bottom - list.bottom}px`;
}

/**
 * Suggestions, as fish's autosuggestions: as a command line is typed, the
 * shell suggests a longer one, shown after the cursor at the end of the line
 * in the muted color, to accept with the keys that would move the cursor on.
 * Typing on along it keeps it until the shell answers again.
 * @param {(line: string) => Promise<string>} suggest
 */
function suggestions(suggest) {
    /** @type {import("@codemirror/state").StateEffectType<string>} */
    const set = StateEffect.define();
    /** The suggested command line, or "". */
    const field = StateField.define({
        create: () => "",
        update(value, tr) {
            for (const e of tr.effects) if (e.is(set)) return e.value;
            if (!tr.docChanged) return value;
            const doc = tr.newDoc.toString();
            return doc && value.startsWith(doc) ? value : "";
        },
    });
    /**
     * The rest of the suggestion, when the cursor is at the end of the line
     * it goes on from.
     * @param {EditorState} state
     */
    const rest = (state) => {
        const value = state.field(field);
        const {main} = state.selection;
        const end = state.doc.length;
        if (!value || !main.empty || main.head !== end || value.length <= end) return "";
        const doc = state.doc.toString();
        return value.startsWith(doc) ? value.slice(end) : "";
    };
    /**
     * Accepts the suggestion, or the first part of it that match finds.
     * @param {RegExp | null} match
     */
    const accept = (match) => (/** @type {EditorView} */ view) => {
        let text = rest(view.state);
        if (match) text = match.exec(text)?.[0] ?? "";
        if (!text) return false; // the key does what it otherwise would
        const end = view.state.doc.length;
        view.dispatch({changes: {from: end, insert: text}, selection: {anchor: end + text.length}, scrollIntoView: true});
        return true;
    };
    return {
        accept: accept(null),
        // Up to the end of the next word, or run of punctuation, as
        // CodeMirror moves by word.
        acceptWord: accept(/^\s*(\w+|[^\w\s]+)/),
        extension: [
            field,
            EditorView.decorations.compute([field, "doc", "selection"], (state) => {
                const text = rest(state);
                if (!text) return Decoration.none;
                const widget = Decoration.widget({widget: new Suggestion(text), side: 1});
                return Decoration.set([widget.range(state.doc.length)]);
            }),
            EditorView.updateListener.of((u) => {
                if (!u.docChanged) return;
                const line = u.state.doc.toString();
                suggest(line).then((value) => {
                    if (u.view.state.doc.toString() !== line) return; // typed on since
                    if (value.startsWith(line) || !value) u.view.dispatch({effects: set.of(value)});
                });
            }),
        ],
    };
}

/** The rest of a suggestion, after the cursor. */
class Suggestion extends WidgetType {
    /** @param {string} text */
    constructor(text) {
        super();
        this.text = text;
    }

    /** @param {Suggestion} other */
    eq(other) {
        return other.text === this.text;
    }

    toDOM() {
        const span = document.createElement("span");
        span.className = "cm-suggestion";
        span.textContent = this.text;
        return span;
    }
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
