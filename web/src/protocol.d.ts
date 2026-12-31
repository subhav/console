import type {Line} from "./style.js";

// Messages exchanged in a session, as JSON objects, each with its type: over
// the app's WebSocket, which relays them to and from the server.
//
// Each message is a type of its own, of the Request or Update union, named
// as in cmd/console/session/protocol, which says the same: keep the two
// in sync. Plain TypeScript is fine in .d.ts files: they're only read by the
// type checker, never served.

// Each command has its own terminal, named by the command's id: what's typed
// to it, its modes, its output. A shell built for this would give each command
// a terminal of its own, and could run several at once. Today's shells share
// one terminal between their commands, so they run one at a time, and only
// the running command's terminal takes input; the server hides the rest.

/** Client → server */
export type Request =
  | Run | Input | Interrupt | Suspend | Stop | Resize | Colors | AskLines | Find
  | AskHistory | Complete | Suggest | PagerAction | Move | AskFolders | Explain | AskVariables | EOF
  | Detach;

/** Server → client */
export type Update =
  | Host | Hello | Command | Cell | Lines | Dropped | Live | Footer | Output | Exit | Clear | Mode | Terminal | Screen
  | Keys | Job | History | Completions | Suggestion | Pager | Dir | Browse | Status | Activity
  | Range | FoundIn | Folders | Explained | Variables | Closed | Gone | Error;

/** In a request answered by an update with the same req. */
export interface Asks {
  req: number;
}

/** In an update that answers a request (see Asks). */
export interface Answers {
  req: number;
}

/**
 * A cell of a command's output (id 0: the shell's, outside any command, e.g.
 * from startup files), numbered from 0 in it: see "cell".
 */
export interface CellOf {
  id: number;
  cell: number;
}

// Requests.

/**
 * Run a command, with a new id. Answered by an "error" with that id if the
 * shell can't run it now: shells run one at a time.
 */
export interface Run {type: "run"; id: number; command: string}
/** Write to command id's terminal, as if typed. */
export interface Input {type: "input"; id: number; data: string}
/** ^C command id, through its terminal, as if typed. */
export interface Interrupt {type: "interrupt"; id: number}
/** ^Z: the command ends, leaving the shell its job. */
export interface Suspend {type: "suspend"; id: number}
/**
 * End command id: signal its foreground process group with SIGINT, then
 * SIGTERM, then SIGKILL, a second apart, until it finishes.
 */
export interface Stop {type: "stop"; id: number}
/** The size of commands' terminals: the output area, in characters. */
export interface Resize {type: "resize"; cols: number; rows: number}
/**
 * The client's colors, #rrggbb (or #rgb), which programs that ask the
 * terminal for them are told: sent at first, and as they change.
 */
export interface Colors {type: "colors"; fg: string; bg: string}
/**
 * Final lines from to to of a cell of command id's output: answered by
 * "range" with the same req.
 */
export interface AskLines extends Asks, CellOf {type: "lines"; from: number; to: number}
/**
 * Find query in all the output kept, ignoring case unless it has a capital
 * letter: answered by "found" with the same req.
 */
export interface Find extends Asks {type: "find"; query: string}
/**
 * Ask for the shell's history, answered between commands; or with id, the
 * history of the program command id runs: its history file, where it keeps
 * one, and the lines given to a program of its name since the server
 * started.
 */
export interface AskHistory {type: "history"; id?: number}
/**
 * Ask for completions of the last word of command, the text before the
 * cursor: a command line, from the shell; or with id, a line typed to
 * command id, from its program if it's waiting for a line in GNU readline.
 * Always answered with "completions" and the same req, with no items if
 * there's nothing to ask.
 */
export interface Complete extends Asks {type: "complete"; command: string; id?: number}
/**
 * What to suggest for command, being typed with the cursor at its end, as
 * fish's autosuggestions do. Always answered with "suggestion" and the
 * same req.
 */
export interface Suggest extends Asks {type: "suggest"; command: string}
/**
 * A command's paged output (see the "pager" update): read lines more lines;
 * close it, which ends the program writing it as quitting less would; or
 * read on until a line contains query (ignoring case unless it has a
 * capital), then a screen more, answered by "found" or "notfound".
 */
export type PagerAction =
  | {type: "pager"; id: number; action: "more"; lines: number}
  | {type: "pager"; id: number; action: "close"}
  | {type: "pager"; id: number; action: "search"; query: string};
/**
 * Back ("prev") or forward ("next") through the directories the shell has
 * been in, as fish's Alt-Left and Alt-Right do; or to one, as cd goes: a path
 * from the shell's, or from home (~). No command is run. Answered with
 * "dir", unless a command is running; or an "error" if there's no such folder.
 */
export type Move = {type: "dir"; action: "prev" | "next"} | {type: "dir"; action: "to"; dir: string};
/** The folders a path being typed may go on to. Answered by "folders". */
export interface AskFolders extends Asks {type: "folders"; path: string}
/**
 * What the man pages say of word, which may go on from command, the text
 * before it: an option, a subcommand or a command. Answered by "explained".
 */
export interface Explain extends Asks {type: "explain"; command: string; word: string}
/** Answered by "variables", unless a command is running: ask again after it. */
export interface AskVariables {type: "variables"}
/**
 * End the shell's input, as Ctrl-D does at a prompt: it exits, with the
 * last command's status ("closed" follows). Not while a command runs.
 */
export interface EOF {type: "eof"}
/** Go, leaving the session running, however long: it answers gone. */
export interface Detach {type: "detach"}

// Updates.

/**
 * What's so of the host, whatever the connection is for: said first. home is
 * the user's home folder; name, this machine's, if the user is at another (over
 * ssh). desktop: a file opened by the server opens where the user sees it; it
 * doesn't on a server over ssh, without a display. editor is the name of the
 * user's editor there, if they have one that opens a file at a line; scripts, the
 * extensions (".py") of text files that could run if opened, as Windows does
 * those.
 */
export interface Host {
  type: "host";
  name?: string;
  home?: string;
  desktop?: boolean;
  editor?: string;
  scripts?: string[];
}
/**
 * The shell is ready. version is the protocol's, which changes when a
 * client and server of different versions wouldn't understand each other.
 * session is the session's id, for the app to attach to it again (after a
 * reload, or a lost connection). attached: the client did, and is sent the
 * session as it is: its commands remembered, as "command" updates, each followed
 * by its output and state. log is how a program there reads what was run
 * (console log).
 */
export interface Hello {
  type: "hello";
  version: number;
  session?: string;
  attached?: boolean;
  shell: string;
  dir: string;
  log?: string;
}
/**
 * A command run before the client attached: what, where, when (ms since
 * the epoch), and if it has ended, when and how. Or new, one another client
 * just ran.
 */
export interface Command {type: "command"; id: number; command: string; dir?: string; started: number; ended?: number; code?: number; new?: boolean}
/**
 * A command's output comes as cells of lines, rendered by the server: a run
 * of output from one stream, a page (after a form feed), or what a
 * program wrote while it read keys and showed what was typed itself
 * (interactive: a terminal's). A cell's final lines, numbered from 0, don't
 * change; while it's the last, it has a few live lines after them that
 * can, with the program's cursor.
 *
 * "cell": a new cell, last, numbered from 0 in the command's output; or,
 * one already sent, that it's now interactive. lead is the prompt
 * ("Name: ") that its input, stdin, follows, taken from the cell before.
 */
export interface Cell extends CellOf {type: "cell"; stream: Stream; page?: boolean; interactive?: boolean; lead?: Line}
/**
 * More of a cell's final lines, from line from on. Lines that came too
 * fast to send all are skipped: from is past the last sent. Ask for them
 * with "lines".
 */
export interface Lines extends CellOf {type: "lines"; from: number; content?: Line[]}
/** The server no longer keeps a cell's first lines, before line from: to save memory, it drops the oldest. */
export interface Dropped extends CellOf {type: "dropped"; from: number}
/** A cell's live lines now, and where its cursor is among them: row, column (in characters). */
export interface Live extends CellOf {type: "live"; content?: Line[]; cursor: [number, number]}
/**
 * The rows the program keeps at the bottom of the screen, which don't scroll,
 * as apt does for its progress bar: all of them, or none any more. They go
 * after the command's cells, and aren't one.
 */
export interface Footer {type: "footer"; id: number; content?: Line[]}
/** Output while the command is on the full screen, for a terminal (see "screen"). */
export interface Output {type: "output"; id: number; stream: Stream; data: string}
/** unread: lines typed to it that it ended without reading. */
export interface Exit {type: "exit"; id: number; code: number; dir: string; unread?: string}
/** Command id cleared the terminal and its scrollback, as clear does. */
export interface Clear {type: "clear"; id: number}
/**
 * Command id's terminal changed its line discipline, which starts with
 * both on. echo=false with canonical=true usually means a password prompt;
 * canonical=false means the program reads keys, unless lineEditor: it
 * reads a line in a line editor the server drives (readline), so input
 * to it is lines, as in canonical mode. waiting: a program is waiting for a
 * line, rather than working on something.
 */
export interface Mode {type: "mode"; id: number; echo: boolean; canonical: boolean; lineEditor: boolean; waiting: boolean}
/**
 * The terminal's size, and whether this client is the active one, whose size
 * it is: of those attached, the last to use the shell, as running a command or
 * typing to one does. Only that one answers for the terminal, and acts on
 * what's for one user: a page to open, or lines left unread.
 */
export interface Terminal {type: "terminal"; cols: number; rows: number; active: boolean}
/**
 * The command switched to or from the alternate screen, as full-screen
 * programs (vim, top) do. Its output in between is meant for a terminal.
 */
export interface Screen {type: "screen"; id: number; alternate: boolean}
/**
 * The command changed how it wants keys and pastes sent: arrows as
 * application cursor keys (DECCKM), and pastes bracketed (mode 2004).
 * Each command starts with both off.
 */
export interface Keys {type: "keys"; id: number; appCursor: boolean; bracketedPaste: boolean}
/**
 * The terminal's foreground process group changed while the command runs.
 * pgid 0 means the shell itself (a builtin, function or loop); otherwise name is
 * the group leader's command name, if known. Polled, so a short-lived
 * group may not be reported, and one may arrive just after "exit".
 */
export interface Job {type: "job"; id: number; pgid: number; name?: string}
/** The shell's history, oldest first; with id, that command's program's. */
export interface History {type: "history"; id?: number; entries?: string[]}
/** Completions replace word, the end of the text before the cursor. */
export interface Completions extends Answers {type: "completions"; word?: string; items?: Completion[]}
/** A command line that starts with the one asked about, or none. */
export interface Suggestion extends Answers {type: "suggestion"; data?: string}
/**
 * The command's output went through $PAGER, and comes as output with
 * stream "pager", read only as far as asked. "open": it started, and the
 * first few screens follow. "paused": read as far as asked ("more" reads
 * on); the program waits. "end": read to the end. "closed": closed before
 * the end, by "close" or by the next command. lines counts what was read.
 *
 * Or the answer to a search: "found" (lines is the matching line's number,
 * and the output up to it and a screen more has been sent) or "notfound"
 * (not in the next 200,000 lines, or before the end).
 */
export interface Pager {type: "pager"; id: number; state: "open" | "paused" | "end" | "closed" | "found" | "notfound"; lines: number}
/** The shell is in dir, having answered a "dir" request. */
export interface Dir {type: "dir"; dir: string}
/**
 * A program asked to open a web page, through $BROWSER, while command id
 * ran (0 if none): to open in the user's browser.
 */
export interface Browse {type: "browse"; id: number; url: string}
/**
 * What's worth showing of the shell's state (its git branch, its venv),
 * after it starts and when it changes: all there is, none if left out;
 * the top folder of the repo it's in, if it is in one; and whether "dir" has a
 * folder to go back and forward to. It comes just after hello, and then
 * before an update with a new folder (exit, dir), if that changes it.
 */
export interface Status {type: "status"; status?: Shown[]; root?: string; back?: boolean; forward?: boolean}
/**
 * What a program says it's doing (by the Program Status Protocol, OSC 7501), or
 * with no state, that none says. If it has several things to say, it's the one
 * that most needs the user: something blocked, on kind, if that's known; then
 * working, progress percent through it; or how it ended, till another command
 * runs.
 */
export interface Activity {
  type: "activity";
  state?: "idle" | "working" | "blocked" | "done" | "error";
  kind?: "permission" | "question" | "auth";
  text?: string;
  progress?: number;
  /** When that state began, in ms since the epoch. */
  since?: number;
}
/** Folders, as path was typed: "~/src", "../src". */
export interface Folders extends Answers {type: "folders"; folders?: string[]}
/**
 * What page ("tar(1)") says, a paragraph to a line, of what it has as of
 * ("-x, --extract"); or none of them, if there's nothing.
 */
export interface Explained extends Answers {type: "explained"; of?: string; text?: string; page?: string}
/** The shell's variables, by name: those exported, and those set since it started. */
export interface Variables {type: "variables"; variables?: Variable[]}
/**
 * The lines asked for; or, if the server no longer keeps them, a message
 * saying so. It keeps recent lines, to a limit.
 */
export interface Range extends Answers {type: "range"; content?: Line[]; message?: string}
/**
 * The lines found, in order, each with how many times: a cell's final
 * line, or after them, its live line line - (final lines). At most 10,000
 * matches.
 */
export interface FoundIn extends Answers {type: "found"; found?: Found[]}
/** The shell exited. Nothing follows. */
export interface Closed {type: "closed"; code: number}
/** The session can't be attached to, or no longer is: it has ended, say. Nothing follows. */
export interface Gone {type: "gone"; message: string}
/** Something went wrong: with command id, if it's about one. */
export interface Error {type: "error"; id?: number; message: string}

// What messages hold.

/** Something about the shell's state, shown beside its folder: its venv, say. */
export interface Shown {
  name: string;
  text: string;
  /** What it's of. */
  icon?: "vcs" | "python" | "nix" | "container";
}

export interface Variable {
  name: string;
  /** An array's is as the shell would write it. */
  value: string;
  exported?: boolean;
}

/** A line found: see "found". */
export interface Found {
  id: number;
  cell: number;
  line: number;
  count: number;
}

/**
 * stdin is what was typed to the command, where the server received it among
 * the output, when the command's terminal has echo on: the terminal itself
 * never echoes. A program that turns echo off and echoes as it likes (one
 * reading keys) has that as its output.
 */
export type Stream = "stdout" | "stderr" | "pager" | "stdin";

export interface Completion {
  /** As shown: a file's name without its directory, a command. */
  label: string;
  /** Replaces the word, quoted as needed. */
  insert: string;
  /** Don't add a space after it, e.g. a directory. */
  nospace?: boolean;
  /** What it is, if the shell says: fish and zsh describe options and commands. */
  detail?: string;
}
