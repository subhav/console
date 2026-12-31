/**
 * Every key the console answers, in one table: the code binds from it,
 * and notes/keyboard.md shows it (npm run keymap writes the doc's
 * tables; a test checks they're current). See that doc for the rules a new
 * key must follow.
 *
 * An entry with an action is bound here, by bindings(). One without
 * describes what's done elsewhere (the browser, CodeMirror, or another
 * context's action), so the table tells the whole story.
 *
 * @typedef {"everywhere" | "page" | "window" | "prompt" | "raw" | "list" | "find" | "selection" | "settings" | "browser"} Context
 * @typedef {{
 *     keys: string[],
 *     mac?: string[],
 *     action?: string,
 *     does: string,
 * }} Entry
 *     keys, in keys.js's notation, for Windows and Linux, and for the Mac
 *     too unless mac says otherwise.
 */
import {MAC, menuKey} from "./keys.js";

/** @type {Record<Context, string>} */
export const CONTEXTS = {
    everywhere: "Everywhere",
    page: "Everywhere but in VS Code",
    window: "Everywhere in the app's window, which has tabs",
    prompt: "At the prompt, and in a running command's input",
    raw: "In a running program that reads keys (a REPL, a menu, fzf)",
    list: "In a completion or history list",
    find: "In the find bar",
    selection: "In selection mode (a command is selected: clicked, or moved to)",
    settings: "In the settings' window",
    browser: "Left to the browser (its other shortcuts are off: see keepFromBrowser)",
};

/** @type {Record<Context, Entry[]>} */
export const KEYMAP = {
    everywhere: [
        {keys: ["Ctrl-n", "Ctrl-Shift-n"], mac: ["Mod-n"], action: "newWindow", does: "New window: a new shell on this machine, in the same folder if the window is on it too. (In a browser's tab, the browser keeps these)"},
        {keys: ["Ctrl-Shift-p"], mac: ["Mod-Shift-p"], action: "palette", does: "Command palette: what the window can do, and the sessions and hosts to go to"},
        {keys: ["Ctrl-f", "Ctrl-Shift-f"], mac: ["Mod-f"], action: "find", does: "Find; on a selected command, in that command only. At the end of the prompt's line with a suggestion after it, accepts that instead (as fish)"},
        {keys: ["Ctrl-g", "F3"], mac: ["Mod-g", "F3"], action: "findNext", does: "Next match"},
        {keys: ["Ctrl-Shift-g", "Shift-F3"], mac: ["Mod-Shift-g", "Shift-F3"], action: "findPrevious", does: "Previous match"},
        {keys: ["Ctrl-c"], action: "interrupt", does: "Interrupt the running command (^C). Off a Mac, with text selected, copies it instead. With nothing running, copies the selected command, or else clears the prompt (Ctrl-Z brings it back)"},
        {keys: ["Ctrl-Shift-c"], mac: ["Mod-c"], action: "copy", does: "Copy the selected text, or else the focused command and its output"},
        {keys: ["Ctrl-v", "Ctrl-Shift-v"], mac: ["Mod-v"], does: "Paste"},
        {keys: ["Ctrl-\\"], action: "stop", does: "Stop the running command: SIGINT, then SIGTERM, then SIGKILL"},
        {keys: ["Ctrl-ArrowUp", "Ctrl-Shift-ArrowUp", "Ctrl-k"], mac: ["Mod-ArrowUp", "Ctrl-k"], action: "previousCommand", does: "Select the previous command"},
        {keys: ["Ctrl-ArrowDown", "Ctrl-Shift-ArrowDown", "Ctrl-j"], mac: ["Mod-ArrowDown", "Ctrl-j"], action: "nextCommand", does: "Select the next command; past the last, back to the prompt"},
        {keys: ["Ctrl-l"], action: "backToPrompt", does: "Back to the prompt; again, to the end, the prompt in its usual place; again, the prompt to the top of the view, as clear does"},
    ],
    page: [
        {keys: ["Ctrl-,"], mac: ["Mod-,"], action: "settings", does: "Settings"},
        {keys: ["Ctrl-Shift-?"], mac: ["Mod-Shift-?"], action: "keys", does: "Keyboard shortcuts: the most useful of these; again, close them"},
    ],
    window: [
        {keys: ["Ctrl-t", "Ctrl-Shift-t"], mac: ["Mod-t"], action: "newTab", does: "New tab: a new shell on the same machine, in the same folder"},
        {keys: ["Ctrl-w", "Ctrl-Shift-w", "Ctrl-F4"], mac: ["Mod-w"], action: "closeTab", does: "Close the tab; the last one, with its window"},
        {keys: ["Ctrl-Tab", "Ctrl-PageDown", "Ctrl-Shift-PageDown"], mac: ["Ctrl-Tab", "Mod-Shift-}"], action: "nextTab", does: "Next tab"},
        {keys: ["Ctrl-Shift-Tab", "Ctrl-PageUp", "Ctrl-Shift-PageUp"], mac: ["Ctrl-Shift-Tab", "Mod-Shift-{"], action: "previousTab", does: "Previous tab"},
        {
            keys: ["1", "2", "3", "4", "5", "6", "7", "8"].map((n) => `Ctrl-${n}`),
            mac: ["1", "2", "3", "4", "5", "6", "7", "8"].map((n) => `Mod-${n}`),
            action: "goToTab",
            does: "The tab at that place",
        },
        {keys: ["Ctrl-9"], mac: ["Mod-9"], action: "lastTab", does: "The last tab"},
        {keys: ["Ctrl-=", "Ctrl-+", "Ctrl-Shift-+"], mac: ["Mod-=", "Mod-+", "Mod-Shift-+"], action: "largerText", does: "Larger text, in the consoles"},
        {keys: ["Ctrl--"], mac: ["Mod--"], action: "smallerText", does: "Smaller text"},
        {keys: ["Ctrl-0"], mac: ["Mod-0"], action: "usualText", does: "The usual size of text"},
        {keys: ["Alt-d"], mac: ["Mod-l"], action: "address", does: "Edit the address: the folder to go to, or a host"},
    ],
    prompt: [
        {keys: ["Enter"], action: "run", does: "Run the command, or send the line to the running one"},
        {keys: ["Shift-Enter"], action: "newline", does: "New line"},
        {keys: ["Tab"], action: "complete", does: "Complete the word, as bash does"},
        {keys: ["F1"], action: "explain", does: "Show what the man pages say of the word at the cursor, or the one selected in a completion list; again, hide it (an experiment)"},
        {keys: ["Escape"], action: "hideExplained", does: "Hide that"},
        {keys: ["ArrowUp"], action: "up", does: "Up a line; from the first, the previous command in history (starting with what's typed)"},
        {keys: ["ArrowDown"], action: "down", does: "Down a line; from the last, the next command in history"},
        {keys: ["Ctrl-r"], action: "searchHistory", does: "Search history, fuzzily"},
        {keys: ["Ctrl-d"], action: "eof", does: "On an empty line: end of input (EOF): to the running command, or else the shell, which exits, closing its tab or window. Otherwise, on Windows and Linux, as Cmd-D on a Mac"},
        {keys: ["Ctrl-z"], action: "suspend", does: "On an empty line, with a command running: suspend it (^Z), for fg or bg. Otherwise, off a Mac, undo"},
        {keys: [], mac: ["Mod-d"], action: "selectNext", does: "Select the word at the cursor, then its next match, with another cursor (as VS Code)"},
        {keys: ["Ctrl-/"], mac: ["Mod-/"], action: "comment", does: "Comment the line out, or back in"},
        {keys: ["Alt-Backspace"], action: "deleteWord", does: "Delete the word before the cursor"},
        {
            keys: ["ArrowRight", "End", "Ctrl-e"],
            mac: ["ArrowRight", "Mod-ArrowRight", "Ctrl-e", "Ctrl-f"],
            action: "acceptSuggestion",
            does: "At the end of the line, accept the suggestion after it (fish); elsewhere, move as usual",
        },
        {
            keys: ["Ctrl-ArrowRight"],
            mac: [],
            action: "acceptSuggestionWord",
            does: "At the end of the line, accept the suggestion's next word; elsewhere, move a word",
        },
        {keys: ["Alt-ArrowLeft"], action: "previousDir", does: "On an empty line, back to the last folder (fish's prevd); otherwise, a word left"},
        {keys: ["Alt-ArrowRight"], action: "nextDir", does: "On an empty line, forward a folder again (nextd); otherwise, a word right, accepting the suggestion's next word at the end"},
        {
            keys: ["Ctrl-a", "Home", "Ctrl-ArrowLeft", "Ctrl-Backspace", "Ctrl-Delete", "Ctrl-y"],
            mac: ["Mod-a", "Ctrl-a", "Ctrl-b", "Ctrl-t", "Mod-Backspace", "Mod-z", "Mod-Shift-z"],
            does: "The platform's own editing keys",
        },
    ],
    raw: [
        {keys: ["Ctrl-Shift-c"], mac: ["Mod-c"], does: "Copy the selected text"},
        {keys: ["Ctrl-Shift-v"], mac: ["Mod-v"], does: "Paste, as if typed"},
        {keys: ["Ctrl-Shift-f"], mac: ["Mod-f"], does: "Find"},
        {keys: ["Ctrl-Shift-n"], mac: ["Mod-n"], does: "New window"},
        {keys: ["Ctrl-Shift-t", "Ctrl-Shift-w"], mac: ["Mod-t", "Mod-w"], does: "New tab, or close the tab, in the app's window"},
        {keys: ["Ctrl-Tab", "Ctrl-Shift-Tab"], does: "Next tab, or the previous one, in the app's window"},
        {keys: ["Ctrl-=", "Ctrl--", "Ctrl-0"], mac: ["Mod-=", "Mod--", "Mod-0"], does: "Larger or smaller text, or the usual, in the app's window"},
        {keys: ["Ctrl-Shift-p"], mac: ["Mod-Shift-p"], does: "Command palette"},
        {keys: ["Ctrl-Shift-?"], mac: ["Mod-Shift-?"], does: "Keyboard shortcuts"},
        {keys: ["Ctrl-Shift-ArrowUp", "Ctrl-Shift-ArrowDown"], mac: ["Mod-ArrowUp", "Mod-ArrowDown"], does: "Select the previous or next command"},
        {keys: ["Ctrl-\\"], does: "Stop it: SIGINT, then SIGTERM, then SIGKILL, even if it has the terminal's signals off"},
        {keys: ["Ctrl-c", "Ctrl-v", "Ctrl-l", "Ctrl-ArrowUp", "F3"], does: "Go to the program, as every other key without Shift does, as a terminal sends it: ^C interrupts, as in a terminal"},
    ],
    list: [
        {keys: ["ArrowUp", "ArrowDown", "PageUp", "PageDown"], does: "Move through the list"},
        {keys: ["Ctrl-r"], does: "Next match, in a history search"},
        {keys: ["Enter", "Tab"], does: "Choose"},
        {keys: ["Escape"], does: "Close the list"},
    ],
    find: [
        {keys: ["Enter", "ArrowDown"], action: "next", does: "Next match"},
        {keys: ["Shift-Enter", "ArrowUp"], action: "previous", does: "Previous match"},
        {keys: ["Backspace"], action: "widen", does: "In an empty box, finding in one command: find in all output"},
        {keys: ["Escape"], action: "close", does: "Close the find bar"},
    ],
    selection: [
        {keys: ["ArrowDown", "j"], action: "lineDown", does: "Scroll the output down a few lines"},
        {keys: ["ArrowUp", "k"], action: "lineUp", does: "Scroll the output up a few lines"},
        {keys: ["Space", "PageDown"], action: "pageDown", does: "Scroll the output down a page; paged output reads on"},
        {keys: ["Shift-Space", "PageUp"], action: "pageUp", does: "Scroll the output up a page"},
        {keys: ["g"], action: "top", does: "Top of the output"},
        {keys: ["G"], action: "bottom", does: "Bottom of the output"},
        {keys: ["Home"], action: "first", does: "Select the first command"},
        {keys: ["End"], action: "last", does: "Select the last command"},
        {keys: ["ArrowLeft", "h"], action: "fold", does: "Fold the output"},
        {keys: ["ArrowRight", "l"], action: "unfold", does: "Unfold the output"},
        {keys: ["Shift-ArrowLeft"], action: "foldAll", does: "Fold every command's output"},
        {keys: ["Shift-ArrowRight"], action: "unfoldAll", does: "Unfold every command's output"},
        {keys: ["/"], action: "find", does: "Find in this command"},
        {keys: ["Escape"], action: "unselect", does: "Back to the prompt"},
    ],
    settings: [
        {keys: ["Ctrl-w", "Escape"], mac: ["Mod-w", "Escape"], action: "close", does: "Close it"},
    ],
    browser: [
        {keys: ["Ctrl-=", "Ctrl-+", "Ctrl-Shift-+", "Ctrl--", "Ctrl-0"], mac: ["Mod-=", "Mod-+", "Mod-Shift-+", "Mod--", "Mod-0"], does: "In a browser's tab, zoom"},
        {keys: ["F11"], mac: ["Ctrl-Mod-f"], action: "fullScreen", does: "Full screen"},
        {keys: ["Ctrl-Shift-r", "Ctrl-F5"], mac: ["Mod-Shift-r"], action: "reload", does: "Reload, which attaches to the same session"},
        {keys: ["F12", "Ctrl-Shift-i", "Ctrl-Shift-j"], mac: ["Mod-Alt-i", "Mod-Alt-j"], does: "Developer tools"},
        {keys: ["Ctrl-w", "Ctrl-t", "Ctrl-Tab"], mac: ["Mod-w", "Mod-t", "Mod-q"], does: "In a browser's tab, the browser's own tab keys, which a page can't turn off"},
        {keys: ["Alt-F4", "Alt-Space"], mac: [], does: "Close the window, and its menu: Windows', even for a program reading keys (console.exe's window would let the page keep them)"},
    ],
};

/**
 * What the cheat sheet (cheat-sheet.js) has: its groups, and in each, actions,
 * by what they're called there, in a few words.
 * @type {{title: string, keys: Record<string, string>, tabs?: boolean}[]}
 *     tabs: whether it's only for a window with tabs, which a browser's has of its own
 */
export const CHEAT_SHEET = [
    {title: "Prompt", keys: {
        newline: "New line",
        complete: "Complete",
        comment: "Comment line",
        acceptSuggestion: "Accept suggestion",
        acceptSuggestionWord: "Accept a word of it",
        searchHistory: "Search history",
        previousDir: "Previous folder",
        nextDir: "Next folder",
    }},
    {title: "Running command", keys: {
        interrupt: "Interrupt",
        stop: "Stop",
        suspend: "Suspend",
        eof: "End of input",
    }},
    {title: "Output", keys: {
        previousCommand: "Previous command",
        nextCommand: "Next command",
        backToPrompt: "Back to prompt",
        copy: "Copy",
        find: "Find",
        findNext: "Next match",
        findPrevious: "Previous match",
    }},
    {title: "Selected command", keys: {
        fold: "Fold",
        unfold: "Unfold",
        foldAll: "Fold all",
        unfoldAll: "Unfold all",
        top: "Top of output",
        bottom: "Bottom of output",
    }},
    {title: "Tabs", tabs: true, keys: {
        newTab: "New tab",
        closeTab: "Close tab",
        nextTab: "Next tab",
        previousTab: "Previous tab",
        goToTab: "First tab, and so on",
        lastTab: "Last tab",
    }},
    {title: "Window", tabs: true, keys: {
        newWindow: "New window",
        address: "Go to folder",
        palette: "Command palette",
        largerText: "Larger text",
        smallerText: "Smaller text",
        usualText: "Reset text size",
        settings: "Settings",
        keys: "Keyboard shortcuts",
    }},
];

/**
 * One context's keys on this platform, bound to their actions.
 * @template {(arg: any) => boolean | void} F a handler: keys.js's, or a CodeMirror command
 * @param {Context} context
 * @param {Record<string, F>} actions
 *     one for each action the context's entries name, and no others
 * @param {boolean} [mac]
 * @returns {{key: string, run: F}[]}
 */
export function bindings(context, actions, mac = MAC) {
    const named = new Set(KEYMAP[context].flatMap((e) => (e.action ? [e.action] : [])));
    for (const a of new Set([...named, ...Object.keys(actions)])) {
        if (!named.has(a) || !actions[a]) throw new Error(`keymap: ${context} action ${a} is ${named.has(a) ? "not implemented" : "not in the table"}`);
    }
    return KEYMAP[context].flatMap((e) => {
        const run = e.action && actions[e.action];
        return run ? keysFor(e, mac).map((key) => ({key, run})) : [];
    });
}

/**
 * An action's key on this platform, the first if it has several (or several
 * contexts have it); "" if it has none.
 * @param {string} action
 * @param {boolean} [mac]
 */
export function firstKey(action, mac = MAC) {
    const entry = Object.values(KEYMAP).flat().find((e) => e.action === action);
    return (entry && keysFor(entry, mac)[0]) ?? "";
}

/**
 * The same, as the platform's menus have it.
 * @param {string} action
 */
export function keyFor(action) {
    return menuKey(firstKey(action));
}

/**
 * An entry's keys, on a Mac or not.
 * @param {Entry} e
 * @param {boolean} mac
 */
export function keysFor(e, mac) {
    return (mac && e.mac) || e.keys;
}
