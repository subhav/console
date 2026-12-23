# Ideas

Threads and mockups kept for later. Nothing here is decided, and the
mockups are only pictures. This branch has none of the console's code and
isn't meant to be merged; when an idea is built, its design goes in
`notes` with the code.

| Idea | Where it stands |
| --- | --- |
| [An agent beside the shell](agent.md) | Mocked up. The panel looks best. |
| [The console on a phone](phone.md) | Mocked up. Sessions and answering programs come first. |
| [Letting agents read the console](agent.md#reading-the-console) | Talked through: `console log`. |
| [Shortcuts instead of profiles](shortcuts.md) | Mocked up. |
| [A bar you can change](bar.md) | Later. The bar itself is built. |

## Making more mockups

`mock.mjs` opens the real app and draws pretend parts into it. From a
checkout of the console:

```bash
git show origin/ideas:mock.mjs > web/mock.mjs
```

```bash
cd web && node --test mock.mjs
```

`mock-shortcuts.mjs` works the same way. The pictures go in `web/mockups`. Set `SEGOE_ICONS` to a copy of Segoe
Fluent Icons to have Windows' icons in them. It relies on the page as it
was at `3dee2d3`, so it may need changes later.
