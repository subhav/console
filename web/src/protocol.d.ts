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
  | {type: "resize"; cols: number; rows: number};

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
  /** The shell exited. Nothing follows. */
  | {type: "closed"; code: number}
  | {type: "error"; id?: number; message: string};

export type Stream = "stdout" | "stderr";
