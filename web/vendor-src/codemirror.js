// CodeMirror 6 is split into many packages that must share ONE instance of
// @codemirror/state. Bundling them into a single file guarantees that.
// Add exports here as the app needs them, then run `npm run vendor`.
export {EditorState, Prec, Annotation, Compartment, StateField, StateEffect} from "@codemirror/state";
export {EditorView, keymap, placeholder, drawSelection, lineNumbers, highlightActiveLine, highlightActiveLineGutter, Decoration, WidgetType, showTooltip} from "@codemirror/view";
export {defaultKeymap, history, historyKeymap, insertNewline, deleteGroupBackward, cursorLineUp, cursorLineDown, toggleComment, isolateHistory, cursorGroupLeft, cursorGroupRight} from "@codemirror/commands";
export {StreamLanguage, syntaxHighlighting} from "@codemirror/language";
export {classHighlighter, highlightCode} from "@lezer/highlight";
export {shell} from "@codemirror/legacy-modes/mode/shell";
export {autocompletion, startCompletion, completionStatus, acceptCompletion, moveCompletionSelection, closeCompletion} from "@codemirror/autocomplete";
export {selectNextOccurrence} from "@codemirror/search";
