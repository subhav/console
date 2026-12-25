import type {Request, Update} from "../web/src/protocol.d.ts";

// What a console's page (webview/) and the extension say to each other, by
// postMessage.

/** Page → extension */
export type FromPage =
  /** Run a server: attach to session, or start a shell in dir, if they say. */
  | {type: "connect"; session?: string; dir?: string}
  /** For the server. */
  | {type: "request"; request: Request}
  /** The shell exited, or the session was left: close its place. */
  | {type: "close"}
  | {type: "title"; title: string}
  | {type: "status"; status: Status}
  | {type: "note"; text: string}
  | {type: "openURL"; url: string}
  | {type: "openFile"; uri: string}
  /** The page has the focus, or lost it. */
  | {type: "focus"; on: boolean}
  /** The user has typed or clicked in it, since it got the focus. */
  | {type: "used"};

/** Extension → page */
export type ToPage =
  /** The server's running. */
  | {type: "open"}
  | {type: "update"; update: Update}
  /** The server ended. */
  | {type: "closed"}
  /** The user asked for it, by a command. */
  | {type: "find" | "detach"};

/** What the status bar says of a console. */
export interface Status {
  /** Where the shell is, as short as it goes. */
  where: string;
  /** Its state worth showing: the branch, the venv. */
  shown: {name: string; text: string; icon?: "vcs"}[];
  /** What changes what keys do. */
  modes: string[];
  shell: string;
  problem: string;
}

/** What a page keeps for when it's loaded again. */
export interface Saved {
  session?: string;
  dir?: string;
}
