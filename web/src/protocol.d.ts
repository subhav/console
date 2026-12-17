// Messages exchanged over the session WebSocket, as JSON.
//
// Plain TypeScript is fine in .d.ts files: they're only read by the type
// checker, never served. Keep this in sync with cmd/console/protocol.go.

/** Client → server */
export type Request =
  /** Run a command. Only one runs at a time. */
  | {type: "run"; id: number; command: string}
  /** Write to the running command's terminal, as if typed. */
  | {type: "input"; data: string}
  /** ^C the running command, through its terminal, as if typed. */
  | {type: "interrupt"}
  /**
   * End the running command: signal its foreground process group with
   * SIGINT, then SIGTERM, then SIGKILL, a second apart, until it finishes.
   */
  | {type: "stop"}
  /** The width (and height) of the output area, in characters. */
  | {type: "resize"; cols: number; rows: number}
  /** Ask for the shell's history. Answered between commands. */
  | {type: "history"}
  /**
   * Ask for completions of the last word of command, the text before the
   * cursor: from the shell, or while a command runs, from its program if it's
   * waiting for a line in GNU readline. Always answered with "completions"
   * and the same id, with no items if there's nothing to ask.
   */
  | {type: "complete"; id: number; command: string}
  /**
   * What to suggest for command, being typed with the cursor at its end, as
   * fish's autosuggestions do. Always answered with "suggestion" and the
   * same id.
   */
  | {type: "suggest"; id: number; command: string}
  /**
   * A command's paged output (see the "pager" update): read lines more
   * lines, or close it, which ends the program writing it as quitting less
   * would.
   */
  | {type: "pager"; id: number; action: "more"; lines: number}
  | {type: "pager"; id: number; action: "close"}
  /**
   * Read on until a line contains query (ignoring case unless it has a
   * capital), then a screen more: answered by "found" or "notfound".
   */
  | {type: "pager"; id: number; action: "search"; query: string}
  /**
   * Open a file:// link from output with the desktop's default application.
   * Answered only by an "error" if it can't be.
   */
  | {type: "open"; uri: string}
  /**
   * An app window (-app) moved or resized: where it is, in CSS pixels, so
   * the next one opens there. Ignored outside app mode.
   */
  | {type: "window"; window: {x: number; y: number; width: number; height: number}};

/** Server → client */
export type Update =
  | {type: "hello"; shell: string; dir: string}
  /** id 0 is output from the shell outside any command, e.g. startup files. */
  | {type: "output"; id: number; stream: Stream; data: string}
  | {type: "exit"; id: number; code: number; dir: string}
  /**
   * The terminal's line discipline. echo=false with canonical=true usually
   * means a password prompt; canonical=false means the program reads keys.
   */
  | {type: "mode"; echo: boolean; canonical: boolean}
  /**
   * The command switched to or from the alternate screen, as full-screen
   * programs (vim, top) do. Its output in between is meant for a terminal.
   */
  | {type: "screen"; id: number; alternate: boolean}
  /**
   * The terminal's foreground process group changed while the command runs.
   * pgid 0 means bash itself (a builtin, function or loop); otherwise name is
   * the group leader's command name, if known. Polled, so a short-lived
   * group may not be reported, and one may arrive just after "exit".
   */
  | {type: "job"; id: number; pgid: number; name?: string}
  /** The shell's history, oldest first. */
  | {type: "history"; entries?: string[]}
  /** Completions replace word, the end of the text before the cursor. */
  | {type: "completions"; id: number; word?: string; items?: Completion[]}
  /** A command line that starts with the one asked about, or none. */
  | {type: "suggestion"; id: number; data?: string}
  /**
   * The command's output went through $PAGER, and comes as output with
   * stream "pager", read only as far as asked. "open": it started, and the
   * first few screens follow. "paused": read as far as asked ("more" reads
   * on); the program waits. "end": read to the end. "closed": closed before
   * the end, by "close" or by the next command. lines counts what was read.
   */
  | {type: "pager"; id: number; state: "open" | "paused" | "end" | "closed"; lines: number}
  /**
   * The answer to a search: "found" (lines is the matching line's number,
   * and the output up to it and a screen more has been sent) or "notfound"
   * (not in the next 200,000 lines, or before the end).
   */
  | {type: "pager"; id: number; state: "found"; lines: number}
  | {type: "pager"; id: number; state: "notfound"; lines?: number}
  /** The shell exited. Nothing follows. */
  | {type: "closed"; code: number}
  | {type: "error"; id?: number; message: string};

export type Stream = "stdout" | "stderr" | "pager";

export interface Completion {
  /** As shown: a file's name without its directory, a command. */
  label: string;
  /** Replaces the word, quoted as needed. */
  insert: string;
  /** Don't add a space after it, e.g. a directory. */
  nospace?: boolean;
  /** What it is, if the shell says: fish describes options and commands. */
  detail?: string;
}
