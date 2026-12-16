// Messages exchanged over the session WebSocket, as JSON.
//
// Plain TypeScript is fine in .d.ts files: they're only read by the type
// checker, never served. Keep this in sync with server/protocol.go.

/** Client → server */
export type Request =
  | {type: "run"; id: number; command: string}
  | {type: "cancel"; id: number};

/** Server → client */
export type Update =
  | {type: "hello"; shell: string; dir: string}
  | {type: "started"; id: number}
  | {type: "output"; id: number; stream: "stdout" | "stderr"; data: string}
  | {type: "exit"; id: number; code: number; dir: string}
  | {type: "error"; id?: number; message: string};

export type Stream = "stdout" | "stderr";

/** One command and everything it printed, as the UI holds it. */
export interface Command {
  id: number;
  input: string;
  /** Output chunks in arrival order, so stdout/stderr interleaving is kept. */
  chunks: {stream: Stream; data: string}[];
  state: "pending" | "running" | "done";
  exitCode?: number;
}
