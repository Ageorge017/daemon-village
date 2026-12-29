# Security

## It only looks

Daemon Village watches containers and cannot change them.

- The village's web server answers `GET` requests only.
- Webhooks have a server and a port of their own, which is off unless you turn it on. It only
  takes in news; nothing it receives can reach a container.
- To Docker it sends three `GET` requests: list, inspect and stats. The code refuses to send
  anything else, and a test keeps that true.
- To Beszel it sends one `POST`, to sign in. Everything else is `GET`, with a read-only user.
- To SABnzbd, if you give it the API key, it sends one `GET` that reads the queue. The key could do
  more, so the code refuses everything else, and a test keeps that true.
- Of a storage folder it asks only the size. It opens no files and writes nothing there.

It writes only to its own `--data` folder: the quest log, who lives where, and what the apps
reported.

## Secrets

- Credentials come from environment variables, or from a file that one of them names.
  `village.json` has no place for them.
- They are never logged, stored or sent to the browser. Error messages carry a status code,
  never an answer or an address with a sign-in.
- Docker's description of a container includes its environment variables, which often hold
  passwords. They are dropped while reading.
- If your Beszel address begins with `http://`, the password crosses your network
  unencrypted. The log says so at startup.

## Webhooks

They let apps report what they do, so that Daemon Village needs no keys to them. Only the
[queue of SABnzbd](adapters.md#the-queue-of-sabnzbd) needs one, and it is optional.

- **Keep the port inside your network.** Do not publish it on the internet or send it through a
  reverse proxy. The village itself is on another port, so a proxy for that one never exposes
  the webhooks. Best is not to publish it at all, and to share a Docker network with the apps.
- Every source has its own token of at least 32 characters. It travels as a password or header.
  In the address it is refused, because addresses end up in logs.
- Ten wrong tokens in a minute make an address wait, a source may send 60 messages a minute,
  and a message may have 512 KB.
- Whatever an app sends is treated as untrusted. Titles lose invisible characters and are cut at
  120, and pages show them as plain text. Names of people, addresses, and file paths are not read.
- The log names the source and the kind of event, never the content.

Titles of films and series say something about you. A display with `?kiosk` gets none, and
`"hideTitles": true` keeps them away from every display and out of the files. Without it, whoever
opens the normal page can read them in the quest log.

## Docker's socket

Whoever can talk to Docker's socket controls the whole machine. So the example puts a proxy
in between that lets only the three reads through, on a private network without ports.
[How that works](docker.md).

If you connect to the socket directly, a **cursed signpost** stands at the village gate and
the log explains the risk. It cannot recognise a Docker port that is open to the network.

With Beszel, Daemon Village needs no access to Docker at all.

## There is no login

Anyone who can open the page sees the names, images and state of your containers, and the
names and health of your machines. By default it listens on this computer only. The compose
examples open port 8390 to your network. Do not put it on the internet; if you must, place
a proxy with a sign-in before it.
