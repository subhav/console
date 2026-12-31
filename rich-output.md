# Output that's more than text

What a program prints is text, with ANSI's colors: one type of output, and the only one
there is. We're a GUI for a shell. What would a program print that wants to show a
table, a picture or a question? Talked over; nothing is built or decided.

## What would narrow it down

In this order, as each leaves less for the next:

1. **What let us down?** 5 to 10 real commands whose output wasn't enough: the window was
   widened, it was piped to `less`, a browser was opened, something was copied by hand.
2. **Could we do it without the program?** `docker ps`, `kubectl get` and `psql` won't
   print a format of ours, but a table of theirs can be recognized (`notes/recognizers.md`).
   A format is for where that fails, or guesses wrong.
3. **Who would print it?** Our own `show`, the user's scripts, or anyone's programs. Only
   the last needs a format that's published, and kept.
4. **Is it better in the output than in a tab?** Files open beside the console already. In
   the output, it stays with its command, and can be compared with the last run's.
5. **Does it mean anything once the program has ended?** If not, it's an app, and not this.

Then a mockup of three of the real ones, each beside its plain output. One whose rich
version wouldn't be missed is dropped.

The commands so far: none yet.

**A guess at what's left:** pictures in the output, by `show`; and recognized tables that
can be sorted. They have nothing in common, so either can be first.

## What a program might want

| | Such as | Where |
| --- | --- | --- |
| A better document | A table, Markdown, a picture, a chart | In the output |
| Something that changes | Progress, the state of ten deployments | In the output, replaced in place |
| A question | Pick one, confirm, a few fields | In the output; then its answer, as a line |
| An app | What a full screen is for now | A tab of its own: not this |

The first three are documents and questions, and not widgets.

## If there's a format

**The rich version goes around the plain one,** as OSC 8 has it for links:

```
[start: type, data]  the usual text  [end]
```

- A terminal that doesn't know the marks should ignore them, and show the text. So a program needn't
  ask what it's printing to.
- Find, copying, `console log` and agents have the text.
- Into a pipe, a program prints only the text, as it does with colors.
- What it costs: the content is sent twice.

**Types say what something is** (a table, Markdown, a picture), and not how it looks, as
HTML does. They get our fonts and colors, and fit a phone. HTML is also a risk: `cat` of a
hostile file could draw a prompt that isn't one.

## Reactivity

- **Between commands, no.** To run a cell again as another changes is fine for a formula,
  and not for `rm` or `git push`.
- **In one output, simply.** The program prints the whole piece again, with the same ID, and it's drawn
  again. The last one stays, as the record.
- **Sorting and filtering** a table are the view's, without the program.
- **An answer to a question** is input to the program. Jupyter's widgets need a program
  that's still there; most of a shell's end in seconds.

## What there is elsewhere

- [Jupyter](https://jupyter-client.readthedocs.io/en/stable/messaging.html) sends an
  output in several types at once, and the front end picks. A result should always have plain
  text among them. One with a `display_id` can be replaced later. HTML from a notebook that isn't
  trusted is [sanitized](https://jupyter-server.readthedocs.io/en/latest/operators/security.html).
- [DomTerm](https://domterm.org/Wire-byte-protocol.html), a terminal, takes HTML in OSC 72,
  and replaces a piece by its key with OSC 721. It has no plain version along with it.
- [iTerm2](https://iterm2.com/documentation-escape-codes.html) has pictures and files (OSC
  1337), and buttons, whose clicks the program gets as input.
- [Extraterm](https://extraterm.org/guide.html) has a `show` command, for files and what's piped to it.
- Windows Terminal was [asked for HTML](https://github.com/microsoft/terminal/issues/7246),
  and closed it as not planned.
- Rex has `rex.ui`, a picker and a text prompt in its command palette, for the user's own
  scripts. That's from [a write-up](https://flaviocopes.com/rex/), and not from its docs.

## To find out first

- **How our output would hold it.** It's kept, sent and drawn by lines, and a picture isn't
  one. Probably the hardest part. It would be the second kind of [cell](cells.md).
- Whether terminals, `tmux` and `ssh` do pass over marks they don't know, with much data
  in them.
- What serves a picture that's in no file, in VS Code too.
- Whether to draw the pictures that programs already print for iTerm2, which would need no `show`.
