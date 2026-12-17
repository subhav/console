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

## Develop

From the repository root:

```bash
go run ./cmd/console -web_dir=web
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
