# The agent (a prototype)

A coding agent beside the shell, for what starts from a command: a failed
build, a confusing log. A finished command has a button that asks about it; the
panel's conversation is the tab's own, and a command the agent suggests goes to
the prompt, to run or not.

It's any program that speaks the [Agent Client Protocol](https://agentclientprotocol.com)
(ACP), version 1: JSON-RPC on its stdin and stdout, a message a line. `-agent`
says which; it's `claude-agent-acp` if nothing does:

```bash
npm install -g @agentclientprotocol/claude-agent-acp
```

## Its parts

- `cmd/console/server/agent.go` runs it, on the shell's host, as one more thing
  a stream of the mux may ask for ("agent"). It's run by the user's login shell,
  for the `$PATH` that npm and the like need, and which ssh doesn't give the mux.
- `cmd/console/app/agent.go` relays it to a WebSocket (`/agent`).
- `web/src/agent.js` is the client, and all that knows ACP: neither the
  server nor the app reads its messages. `agent-panel.js` shows the
  conversation, and `markdown.js` draws what the agent writes, with Marked's
  lexer and our own elements: no HTML is made of its text.
- `Tab` joins it to the console, which knows only that something may be asked
  about a command (`ConsoleElement.askAbout`), and can be offered one (`offer`).

The session protocol has nothing of it.

## What it's told, and may do

- Only what's asked: a command goes with a question if the user chose it, with
  its folder, its exit status, and at most the last 100,000 characters of its
  output, as an embedded resource, or as text for an agent that takes none.
- It has the host's files and programs by itself; the console offers it no
  terminals or files (ACP's client capabilities). It doesn't use the user's shell.
- What it needs allowed, it asks, and the panel shows what that is, with
  its own answers to choose from. Stopping refuses them. When it asks is up to
  its mode, which it names, and starts in as it's set up: Claude's may be one
  that asks nothing.
- The console has no part in signing in. If it isn't, the panel says to use its
  own program.

## What's not done

- **It ends with the page.** Reloading, or losing the connection, ends it, and the
  conversation is gone. ACP can load one again (`session/load`), if the agent can;
  or it could be kept by the mux, or be a session as shells' are.
- Its thoughts, plans and slash commands aren't shown, nor a finished edit's
  diff, nor a choice of model.
- Questions wait their turn: there's no asking while it works.
- VS Code hasn't got it, and has agents of its own.
- It has been tried with a stand-in (`web/e2e/fake-agent.js`). Claude's own
  adapter (0.119.2) has only been taken as far as opening a conversation.
