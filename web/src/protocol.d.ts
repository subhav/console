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
  /** ^C the running command. */
  | {type: "interrupt"}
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
  /** The shell exited. Nothing follows. */
  | {type: "closed"; code: number}
  | {type: "error"; id?: number; message: string};

export type Stream = "stdout" | "stderr";

/** One command and everything it printed, as the UI holds it. id 0 is the shell. */
export interface Command {
  id: number;
  input: string;
  /**
   * Output chunks in arrival order. stdout (a pty) and stderr (a pipe) travel
   * separately, so writes to both in quick succession can arrive reordered.
   */
  chunks: {stream: Stream; data: string}[];
  state: "pending" | "done";
  exitCode?: number;
}
