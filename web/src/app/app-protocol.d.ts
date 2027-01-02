import type {ActionName} from "./actions.js";
import type {Activity, Command} from "../console/protocol.js";

// What the app and its pages tell each other, but for the sessions' own messages, which it only
// relays (protocol.d.ts). Each is a struct in Go's package app too, which says the same: keep the two
// in sync. As there, plain TypeScript is fine: this is only read by the type checker.

/**
 * What the app launches a page with, in its address, after the #: as a query, with what isn't so left
 * out (launch.js; launch.go). It's as this computer is, or the app, so all its pages have the same,
 * but for the place, and the text's size.
 */
export interface Launch {
  /** For what the page asks of the app. A window of the app's own needs none, and has it empty. */
  token: string;
  /**
   * Whether to show the app's window, and in what: one of a browser's that the app opened, or to
   * work on it, a browser's tab (console web -app). A window of the app's own is one anyway.
   */
  app: "" | "window" | "tab";
  /** What the app calls its own machine, if it has a name for it: on Windows, the WSL distribution. */
  local: string;
  /**
   * The user's accent color, in the app's windows; "" for the console's own. After it, if the
   * system has them, its shades for controls and text in the light, and in the dark: "red maroon pink".
   */
  accent: string;
  /** What the system draws behind the page where it's transparent, or has its toolbars' buttons made of. */
  material: "" | "mica" | "glass";
  /** Whether it's a Linux desktop whose apps look as GTK 3's, not as libadwaita's (platform/gtk3.css). */
  gtk3: boolean;
  /** Whether the user of another needs more contrast, as the app starts: a browser there doesn't say. */
  contrast: boolean;
  /** Whether this computer has VS Code, to open a file in. */
  vscode: boolean;
  /** The size of the consoles' text, in px, if the user has changed it; or 0. */
  text: number;
  /** The first console's. */
  place: Place;
}

/** Where a console's shell is, or starts. The app has it as a query too. */
export interface Place {
  /** As the app names it (hosts.go): "" for where it runs sessions itself. */
  host?: string;
  /** What to call that, if it has a name: the same always, for one host (sameHost). */
  to?: string;
  /** The folder to start in. */
  dir?: string;
  /** The shell to start, if not the usual: as the host lists it. */
  shell?: string;
  /** A command to run in it first. */
  run?: string;
  /** What to find in a conversation once it's there: a page's alone, for a tab of its own. */
  find?: string;
  /** The session to attach to, instead; or ALL. */
  session?: string;
  /** Instead of a shell, the conversation with an agent to show, by its id; or NEW. It's in session, if that's there still. */
  agent?: string;
}

/** A session, as console sessions -json lists it: the server's, which the app passes on (server/session.go). */
export interface Listed {
  id: string;
  shell: string;
  dir?: string;
  /** What's running. */
  command?: string;
  attached: boolean;
  closing?: boolean;
  started?: number;
  /** When its last client went. */
  since?: number;
  activity?: Omit<Activity, "type">;
  /** The last command, running or not. */
  last?: Command;
  /** The conversation, or NEW, of one that's an agent's. */
  agent?: string;
}

/** Somewhere to run sessions, for a page to offer. */
export interface KnownHost {
  /** As a Place has it. */
  host: string;
  name: string;
  /** What it's reached by, if it isn't only this computer: WSL, or SSH. */
  via?: string;
}

/** A folder a command was run in, for a page to offer. */
export interface UsedFolder {
  /** What the host is called, as a Place has it in to; "" if it has no name. */
  host: string;
  /** With home as ~. */
  dir: string;
}

/** A conversation there is with an agent, as that listed it last, for a page to offer. */
export interface KeptConversation {
  /** As a UsedFolder's are. */
  host: string;
  dir: string;
  id: string;
  /** "" if it has none. */
  title: string;
  /** When it last changed, as the agent says it; or "". */
  updated: string;
}

/** One that a host finds in the files its agent keeps (host/conversations.go). */
export interface FoundConversation {
  id: string;
  dir: string;
  title: string;
  updated: string;
  /** What's said in it about what was looked for, if that's in more than its title. */
  text?: string;
}

/** A port of a host's that's this computer's too: there, and here. */
export interface Port {
  there: number;
  here: number;
  /** By being asked for now. */
  new?: boolean;
}

/** The commit the app was built from, and when that was, if it was built from one. */
export interface Build {
  revision?: string;
  time?: string;
  modified?: boolean;
}

/** One that's paired. */
export interface Phone {
  id: string;
  name: string;
  /** In ms since the epoch. */
  paired: number;
}

/** What the app tells the page of a window of its own, as events (tell, in native.go). */
export interface Told {
  /** Show a session here, asked for in another window. */
  show: string;
  /** A tab of another window's is dragged over the tabs here; null: no more. */
  offer: Offer | null;
  /** The app has that picture of a tab. */
  pictured: number;
  /** The app drags a tab from here, itself, from now on (null), and where it is. */
  dragged: Dragged | null;
  /** A tab another window has let go of here: its place, as a query. */
  take: string;
  /** Chosen in a Mac's menu bar. */
  action: ActionName;
  /** The user has chosen another accent color: as in Launch. */
  accent: string;
  /** What has changed. */
  frame: Frame;
  /** Which item was chosen in one of the system's menus; null as it closes. */
  menu: number | null;
}

/** Where the pointer is in a window, or far outside. */
interface Point {
  x: number;
  y: number;
}

export interface Offer extends Point {
  /** Where in the tab the pointer has it. */
  held: Point;
  label: string;
  /** As a query. */
  place: string;
}

export interface Dragged extends Point {
  /** How it ended, once it has. */
  end: "" | "dropped" | "canceled";
}

/** The state of a window of the app's own, for the page that draws its title bar. */
export interface Frame {
  maximized: boolean;
  fullscreen: boolean;
  /** Whether the user needs more contrast. */
  contrast: boolean;
  /** Whether cursors don't blink. */
  steady: boolean;
  /** Whether Windows' energy saver, or battery saver, is on: it draws gray then in place of Mica. */
  energySaver: boolean;
  /** Whether it's the one in use, if the page can't tell by its focus. */
  active?: boolean;
  /** Which drawing of the user's theme is the latest (platform/gtk3-theme.css). */
  theme?: number;
  /** The family of the user's font for code. */
  mono?: string;
  /** The title bar's buttons, as the user has them (BUTTONS, in title-bar.js). */
  buttons?: string;
}
