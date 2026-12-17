// CodeMirror 6 is split into many packages that must share ONE instance of
// @codemirror/state. Bundling them into a single file guarantees that.
// Add exports here as the app needs them, then run `npm run vendor`.
export {EditorState, Prec, Annotation} from "@codemirror/state";
export {EditorView, keymap, placeholder, drawSelection} from "@codemirror/view";
export {defaultKeymap, history, historyKeymap, insertNewline, deleteGroupBackward, cursorLineUp, cursorLineDown} from "@codemirror/commands";
export {StreamLanguage, syntaxHighlighting, defaultHighlightStyle} from "@codemirror/language";
export {shell} from "@codemirror/legacy-modes/mode/shell";
export {autocompletion, startCompletion, completionStatus, acceptCompletion, moveCompletionSelection} from "@codemirror/autocomplete";
