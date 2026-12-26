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

export type Request =
  | Run | Input | Interrupt | Suspend | Stop | Resize | EOF | Detach;

export type Update =
  | Hello | Command | Cell | Lines | Dropped | Live | Footer | Output | Exit | Clear | Mode
  | Dir | Closed | Gone | Error;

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
 * End the shell's input, as Ctrl-D does at a prompt: it exits, with the
 * last command's status ("closed" follows). Not while a command runs.
 */
export interface EOF {type: "eof"}
/** Go, leaving the session running, however long: it answers gone. */
export interface Detach {type: "detach"}
// Updates.

/**
 * The shell is ready. version is the protocol's, which changes when a
 * client and server of different versions wouldn't understand each other.
 * home is the user's home folder; host, this machine's name, if the user
 * is at another (over ssh). desktop: a file opened by the server opens
 * where the user sees it; it doesn't on a server over ssh, without a
 * display. editor is the name of the user's editor there, if they have one
 * that opens a file at a line; scripts, the extensions (".py") of text files
 * that could run if opened, as Windows does those. session is the session's
 * id, for the app to attach to it again (after a reload, or a lost
 * connection). attached: the client did, and is sent the session as it is: its
 * commands remembered, as "command" updates, each followed by its output and
 * state.
 */
export interface Hello {
  type: "hello";
  version: number;
  session?: string;
  attached?: boolean;
  shell: string;
  dir: string;
  home?: string;
  host?: string;
  desktop?: boolean;
  editor?: string;
  scripts?: string[];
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
/** The shell is in dir, having answered a "dir" request. */
export interface Dir {type: "dir"; dir: string}
/** The shell exited. Nothing follows. */
export interface Closed {type: "closed"; code: number}
/** The session can't be attached to, or no longer is: it has ended, say. Nothing follows. */
export interface Gone {type: "gone"; message: string}
/** Something went wrong: with command id, if it's about one. */
export interface Error {type: "error"; id?: number; message: string}

// What messages hold.

/**
 * stdin is what was typed to the command, where the server received it among
 * the output, when the command's terminal has echo on: the terminal itself
 * never echoes. A program that turns echo off and echoes as it likes (one
 * reading keys) has that as its output.
 */
export type Stream = "stdout" | "stderr" | "pager" | "stdin";
