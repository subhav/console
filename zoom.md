# A pinch that magnifies

For later. A pinch sizes the consoles' text now, on a trackpad or a touchscreen, which is
better than zooming the whole window, but isn't what a pinch usually means: a closer look, for
a moment. The text rewraps as the fingers rest, so what was being read moves; programs are told of
fewer columns, and draw themselves again; and the size is kept for the next window.

Instead, it would magnify the console, like a photo, a map or a PDF:

- **Around the fingers**, with nothing rewrapped and no program told. The tabs and bars stay.
- **It stays so** as they let go, with the text drawn sharp at that size. One finger, or two on a
  trackpad, then moves around in every direction.
- **Back** by pinching in, or with Ctrl-0. It stops at the usual size, and goes no smaller.
- **Typing** brings the prompt into view. New output scrolls as ever, but not sideways.
- **It's the tab's**, and isn't kept.
- **The text's size** is still by Ctrl-plus and Ctrl-minus, and Ctrl and the wheel: a wheel's
  notch can mostly be told from a trackpad's pinch.

It would suit a phone too, where wide output is the hardest to read.

A browser magnifies only a whole page, even from within a frame, so it's ours to do. The console is
already scaled as it's drawn while it's pinched (`text-size.js`, `Scroller.magnify`). What's hard is
scrolling sideways, and long output, of which only the lines in view are drawn, at places worked out
for the usual size. A rough version first, to feel on a real touchscreen.
