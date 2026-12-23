# The console on a phone

Sessions outlive their connection and can have several clients, so a phone
would be one more. Mostly you'd want to know whether something finished or
needs you, and answer it.

![Four phone screens](images/phone.png)

- **A. Sessions.** The first screen, with those waiting for you on top.
  The list of sessions doesn't say which are waiting yet.
- **B. The console.** One session, with a row of keys that phones lack.
- **C. Answering a program.** Buttons for its answers, without the keyboard.
- **D. Tapping a command.** A menu, in place of the buttons shown when
  pointing at it.

**A and C first.** Typing commands (B) is the most work, and the least
pleasant to use. If there's an agent, its requests for permission could be
in A too.

## Reaching the server

- **Signing in.** Today's token changes each launch, and only localhost is
  accepted. Instead: scan a QR code once, and the phone has a key of its
  own that can be revoked. And you name the one other address the server
  accepts.
- **A private network first,** such as Tailscale Serve, which gives a real
  HTTPS address and says who's connecting. On Linux it needs an exception:
  we refuse connections from other users, and it usually runs as root.
- **A public tunnel** could work with the same pairing, but then our login
  is all there is between the internet and the shell.
- **Not a static app on a site of ours.** It would still need a route to
  the machine, whoever controls the site would control everyone's shells,
  and one client would have to suit every version of the server. The
  server's own page, added to the home screen, is much the same to use.
