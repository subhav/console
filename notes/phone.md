The phone's page
================

Off, unless it's turned on in [Settings](settings.md), under Experiments.

Status: a prototype. It has been tried only in Chromium that emulates phones, not
on one, nor with Tailscale.

A phone that's paired can see the sessions, those that wait for the user first, and
use one. It's one more client of the session, as a second window is, with a
page of its own made for touch. An agent's conversation is one too.

How it's reached
----------------

```
phone ──https──▶ tailscale serve ──http──▶ 127.0.0.1:14502 ─▶ app ─▶ session
```

The app listens on a second port for phones (`phone.go`), and only on localhost
unless `-phone_addr` says otherwise. It does once the settings have it, and looks at them
for each request: turned off, phones get nothing, and what they have open ends as soon as a
window has said so. If two consoles run on a computer, one has the port, and phones are paired there. Something else has https, and brings the
phone there: a private network that does both is best, as then no one else can
knock. The app doesn't do https itself: a phone trusts no certificate that we
could make.

A listener of its own, and not more that the first one accepts, so that what's
there for the app's windows is what it was: its token, its hosts and origins, and
on Linux only the user's own programs. What phones have is less:

- One address, `phoneAddress` in the settings: a request with another `Host`, or from a page of another
  origin, is refused. It has to be https, or this computer's own, to try it.
- The page's files, which say nothing, `POST /pair`, and with a phone's key, the
  sessions' list, their WebSockets, and files to read. Not the app's token, nor what opens
  files, windows or ports on the computer.
- Root's programs can connect too, on Linux, as `tailscaled` is one. Root can do as
  it likes with the user's anyway.

Pairing
-------

**Phones** in the palette shows a QR code (`qr`, our own, tested against another's
reader) of `https://…/#pair=CODE`. After the `#`, so it's in no server's log; and the
page takes it out of the address. The code is good once, for 5 minutes, and for 10 wrong tries
(`phones.go`); a new one voids the last. It's 50 bits, short enough to type.

The phone gets a key of its own for it, in a cookie that scripts can't read, that
goes over https only, and that no other site's requests have. We keep its
SHA-256, in `phones.json` beside the window's place, which only the user can
read. Not a slow hash, as for a password: the key is 128 random bits.

**Remove** ends what the phone has open, and its key is no good from then on. The file is
read for each request, so removing a phone in one app stops it in another; but what it
has open in the other stays till it connects again.

Whoever holds the phone, unlocked, is the user. There's no second question before
a command, as a shell is all commands.

What it does to a session
-------------------------

Nothing, till it's used. The terminal has the active client's size and colors, and a
phone's would have a program on the computer draw itself again, 45 columns wide. An
attached client's are kept for when its turn comes, which can be by itself, as another
goes. So `PhoneConnection` doesn't say them until the first request that
uses the shell: a command, an answer, a key.

A phone's page goes at any time, so that isn't a goodbye: to the relay it's always a lost
connection (`phonePage`, `phone.go`), and going back to the list says nothing either. The exception is a
session started there that nothing was done in.

A phone that sleeps may leave a connection that's dead, without its browser
knowing for minutes. As the page is seen again, it asks the session something,
and connects again if there's no answer in 3 seconds.

The page
--------

In `web/src/phone`, around the same `Client` and `<rag-console>` as elsewhere. What
that has for it is `touch`: the focus brings the keyboard up, so it isn't
taken unless the user was typing.

- **The list** is asked for every 3 seconds. What waits for the user, and with what, is by
  its [activity](activity.md), as in the sidebar.
- **An agent's conversation** (`conversation.js`) is the same `<rag-agent>` as in a tab, and
  what a tab would show beside it is over it. It isn't sent the phone's going, and one that has ended isn't
  started for being looked for. As the page is seen again, it connects again, and is told only of what's new.
- **Answers** are read off the question's end, as programs write them: `[y/N]`,
  `(yes/no)`, `[y,n,q,?]`, "Press Enter" (`answers.js`). There's always the field too,
  as this is a guess. After one, they're off for half a second, so that a second tap
  doesn't answer the next question.
- **The keys** press what a keyboard would, where the user types, so completion,
  history and `vim` need nothing new. Ctrl turns the row into letters: a phone's
  keyboard writes words, and doesn't say which key.
- **Android's keyboard** composes each word, which a program that reads keys
  would only get once it's done. `composing.js` sends each change, with Backspaces
  for what's taken back.
- **A tap on a command** is its menu, in place of what hovering shows.
- An iPhone's keyboard covers the page without changing its size, so the page
  follows `visualViewport`.

Not done
--------

- Starting an agent: only those there are.
- A notification when a session waits. That takes Web Push, which goes by
  Apple's or Google's servers: it's for the user to decide.
- Other hosts: only the one the app was started for. Links to its localhost don't
  open either.
- Touch in a full-screen program: it scrolls by the arrow keys, not by a swipe.
- An iPhone's home screen has cookies of its own, so the page there has to be paired
  too, by typing the code.
- Phones aren't told apart but by "iPhone" and the date.
- Tailscale can say who a request is from (`Tailscale-User-Login`), and that it came by
  Funnel, from the internet. We look at neither.
- In a window's app, phones go as the last window does: `console web` stays.
