# Web client (no build step)

The browser runs `src/*.js` exactly as written. There is no bundler or
transpiler in the loop for our own code.

- **Imports**: bare specifiers (`lit`, `@vendor/codemirror`) are mapped to files
  by the import map in `index.html`.
- **Types**: JS with JSDoc, checked by `tsc` (`npm run check`). Shared types,
  such as the WebSocket protocol, live in `.d.ts` files, which are plain
  TypeScript and are never served.
- **Third-party code**: pre-bundled into one ESM file per library under
  `vendor/` by `npm run vendor`, and committed. This keeps a single copy of
  `@codemirror/state` and means `go build` alone produces a working binary.
  To use another CodeMirror export, add it to `vendor-src/codemirror.js` and
  re-run `npm run vendor`.

## Layout

What words mean here is in `notes/glossary.md`. A console needs only the
first two of these, which know nothing of the app; VS Code's extension starts from `client.js`.

**What any app's window is made of**

- `ui/` has the buttons, menus, dialogs, lists, notes and tabs, the matching of keys (`keys.js`), and
  what differs by platform that a style sheet can't say (`platform.js`, with `static/platform/`). It
  knows nothing of the rest here, and imports none of it. See `notes/window.md`.

**A console**

- `client.js` joins the next two with a connection to the server.
- `session.js`: the shell session as the client knows it (commands, mode,
  history, pagers, when a command waits for input). No DOM, so it's tested
  with `node --test` and mock timers (`test/session.test.js`).
- `console.js`: `<rag-console>`, which draws the session. What's only the
  view's lives in Lit reactive controllers: `scroller.js` (following output,
  reading on through paged output), `selection.js` (the selected command and
  its keys) and `find-bar.js` (Ctrl-F).
- `output.js` draws one command's output, updating its own DOM as it
  arrives: lines of styled spans (`style.js`, `line.js`), which the server
  renders (`internal/lines`), with what's found in them (`recognize.js`).
  `screen.js` is a program's full screen (xterm.js).
- `editor.js` is the prompt (CodeMirror).
- `keymap.js` is every key of a console's, in one table, as `app-keymap.js` is of the app's;
  `npm run keymap` writes both into `notes/keyboard.md`. `termkeys.js` is what a program gets for a
  key.

**The app's pages**

- `main.js` starts one, of two kinds of `page.js`: `app-window.js`, and
  `browser-tab.js`, which has less. Each console in one is a `tab.js`.
- `launch.js` is what the app told the page as it opened it; `app.js`, what the page asks
  of the app (both by `app-protocol.d.ts`); `connection.js`, a session's
  connection; `window.js`, what it can do with the window it's in.
- `actions.js` is what the user can have the UI do, which its menus and its palette
  (both in `ui/`) are made of.
- `tabbar.js`, with the tabs themselves (`ui/tab-strip.js`), and `navbar.js` are the
  window's bars, `status.js` a browser's tab's, and `places.js` what they say of the host. `panel.js` is at the side of
  a console, with a file (`file-panel.js`) or the shell's variables
  (`variables.js`); a browser's tab shows a file in another (`file-tab.js`).
- `themes.js` has a page be in a theme, a file of VS Code's (`theme-file.js`), of those in
  `static/themes/` or the user's: see `notes/settings.md`.

**The phone's page**

- `phone/main.js` starts it, from `phone.html`: the sessions (`sessions.js`), one
  of them (`session.js`) with a console as anywhere, or how to pair it (`pair.js`).
  See `notes/phone.md`. `phones.js`, on the computer, is what pairs them.

The elements all render into light DOM, so the page's style sheets apply to them
directly.

## Develop

From the repository root:

```bash
go run ./cmd/console web -web_dir=web
```

Open the printed URL (it carries a per-launch token), edit files, refresh.

```bash
cd web && npm install && npm run check && npm test
```

End-to-end tests build the server and drive it in headless Chromium. They
need Go and Playwright, which isn't a dependency (install it with
`npm i --no-save playwright && npx playwright install chromium`), and are
skipped without it:

```bash
cd web && npm run e2e
```

## Release

```bash
go build ./cmd/console
```

The client is embedded with `go:embed`; see `embed.go`.
