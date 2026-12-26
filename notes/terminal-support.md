Terminal support
================

The console isn't a terminal: a command's output is parsed (`internal/vt`) and
drawn as lines (`internal/lines`), which have no size and only grow. So most of
what a terminal does with its screen has no meaning here. A command that needs
one gets a real one, xterm.js, once it goes to the alternate screen.

To know what's supported, `internal/conformance` runs other terminals' tests,
and this page lists the cases that come out different, by why. The tests fail
when it's out of date, so a change to either package that changes a case
changes this page too.

Rendering: xterm.js
-----

Each input's text, as xterm shows it at 80 columns by 25 rows. 20 of 76 are the
same: those are text, `\r`, `\n`, the next line (`\eE`), moving within the lines there are, and what bash,
`ls` and zsh print.

| Cases | Why they're different |
| --- | --- |
| `t0005-CR` `t0006-IND` `t0008-BS` `t0012-VT` `t0020-CUF` `t0021-CUB` `t0050-ICH` `t0053-DCH` `t0054-ECH` `t0055-EL` `t0080-HT` `t0500-bash_long_line` | On purpose: a line has no right edge for the cursor to stop at. The page wraps it, as wide as it is, and again when that changes. |
| `t0024-CUD` `t0025-CUP` `t0026-CNL` `t0035-HVP` `t0103-reverse_wrap` | On purpose: there's no screen for the cursor to have a place on, or to stop at the bottom of. Going to a place is going to a new line, unless it's the row last gone to. |
| `t0016-SU` `t0017-SD` `t0051-IL` `t0052-DL` `t0070-DECSTBM_LF` `t0071-DECSTBM_IND` `t0072-DECSTBM_NEL` `t0073-DECSTBM_RI` `t0074-DECSTBM_SU_SD` `t0075-DECSTBM_CUU_CUD` `t0076-DECSTBM_IL_DL` `t0077-DECSTBM_quirks` `t0078-DECSTBM_CPL_CNL` `t0079-DECSTBM_VPR` `t0300-vttest1` `t600-DECSTBM_SR` `t601-DECSTBM_SL` `t602-DECSTBM_DECIC` `t603-DECSTBM_DECDC` | On purpose: nor is there one to scroll, or to scroll part of. |
| `t0090-alt_screen` `t0091-alt_screen_ED3` `t0092-alt_screen_DECSC` `t0504-vim` | Not the renderer's: the session gives what's on the alternate screen to xterm.js. |
| `t0056-ED` | Only what's after the cursor is erased. The session sees to clearing the whole screen. |
| `t0013-FF` | Not the renderer's: the session starts another cell at a form feed (`\f`). |
| `t0010-RI` `t0011-RI_scroll` | Not done: going up a line by anything but the cursor's movements. |
| `t0101-NLM` | Not done: the mode in which a vertical tab (`\v`) and the like go to the start of the next line, not down in the same column. |
| `t0030-HPR` `t0034-VPR` `t0040-REP` | Not done: other names for the cursor's movements, and repeating a character. |
| `t0060-DECSC` `t0061-CSI_s` | Not done: going back to a saved place. |
| `t0081-TBC` `t0082-HTS` `t0083-CHT` `t0084-CBT` `t0100-IRM` `t0102-DECAWM` | Not done: tab stops other than every 8 columns, going between them, and the modes to insert and not to wrap. |

Parsing: libvterm
-----

What the parser finds. 41 of 57 are the same.

| Cases | Why they're different |
| --- | --- |
| `C1 8bit` `OSC ST (8bit)` `DCS ST (8bit)` `APC ST (8bit)` `PM ST (8bit)` `SOS ST (8bit)` | On purpose: output is UTF-8, where bytes from 0x80 are text. |
| `CAN cancels Escape, returns to normal mode` `CAN cancels CSI, returns to normal mode` `CAN cancels OSC, returns to normal mode` `CAN cancels DCS, returns to normal mode` `NUL ignored` `NUL ignored within CSI` `DEL ignored` `DEL inside text"` | The parser tells of these controls, and the renderer ignores them. |
| `C0 in OSC interrupts and continues` `C0 in OSC interrupts and continues (2)` | Controls inside a string are left out of it, and do nothing. |

Text: libvterm
-----

What UTF-8 is decoded as. 4 of 9 are the same.

| Cases | Why they're different |
| --- | --- |
| `4 byte` `Early termination` `Early restart` `Overlong` `UTF-16 Surrogates` | All are invalid, and none is taken for a character. Go has a � for each byte that isn't valid, and libvterm one for several. |

Style: libvterm
-----

What `\e[…m` does. 6 of 12 are the same. libvterm's underline has kinds, all of
which are one here.

| Cases | Why they're different |
| --- | --- |
| `Reset` `Blink` `Font Selection` `Super/Subscript` | Not done: blinking, other fonts, and small text. (`Reset` resets the rest.) |
| `Bold+ANSI colour == highbright` | On purpose: bold is bold, and its color stays as it was. |
| `DECSTR resets pen attributes` | Not done: a soft reset, `\e[!p`. |

Fuzzing
-----

`FuzzScanner` and `FuzzRenderer` start from Ghostty's inputs for fuzzing its
parsers. `go test` runs just those; to look for more, one at a time:

    go test ./internal/conformance -run '^$' -fuzz FuzzRenderer -fuzztime 1m

Neither may crash, or find something else when the same output is split into
other writes, and a few bytes can't be more than a few thousand cells. An input that
fails is saved in `testdata/fuzz`, to commit with the fix.

Where the tests are from
-----

As they were, in `internal/conformance/testdata`, each with its license (MIT):

- [Ghostty](https://github.com/ghostty-org/ghostty/tree/3b9972e41e7644502d808d324c3ba61697d490cd/test/fuzz-libghostty/corpus):
  the `-initial` inputs
- [libvterm](https://www.leonerd.org.uk/code/libvterm/) 0.3.3: `02parser`,
  `03encoding_utf8` and `30state_pen`. The rest are of a screen.
- [xterm.js](https://github.com/xtermjs/xterm.js/tree/196f7bca6f8c60137c8ee7dbfdbb7859c5b2fe7b/test/fixtures/escape_sequence_files)
