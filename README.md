# Daemon Village

Your homelab's Docker containers as villagers in a cozy 16-bit village. What each one does
reflects the real state of its container. It only watches: it never starts, stops or changes
anything.

![A radio operator brings an order to a courier puppy, who runs into a mole's tunnel and comes back](docs/errand.gif)

*Sonarr has found something, so its radio operator tells SABnzbd's courier puppy, who fetches it
through Gluetun's tunnel.*

**Status: an early preview.** It runs in the homelab it was made for, and hardly anywhere
else yet. [What has been tried](#what-has-been-tried) is listed below.

## Try the demo

    docker run --rm -p 127.0.0.1:8390:8390 ghcr.io/ageorge017/daemon-village

Open http://127.0.0.1:8390 and click a villager. It needs no setup and no access to your
containers; everything in it is made up.

## See your own containers

**With [Beszel](https://beszel.dev)**, for one or more machines. It needs no access to Docker:

1. In Beszel, create a user with the `readonly` role, and
   [share each system with it](docs/beszel.md#2-share-each-system-with-that-user).
2. In an empty folder:

       curl -o compose.yaml https://raw.githubusercontent.com/Ageorge017/daemon-village/main/compose.example.yaml
       curl -o .env https://raw.githubusercontent.com/Ageorge017/daemon-village/main/.env.example

3. Fill in the address, e-mail and password in `.env`, and run `docker compose up -d`.

[More about this setup](docs/beszel.md).

**Without Beszel**, for one machine, in an empty folder:

    curl -o compose.yaml https://raw.githubusercontent.com/Ageorge017/daemon-village/main/compose.docker.example.yaml
    echo "DOCKER_GID=$(stat -c %g /var/run/docker.sock)" >> .env
    docker compose up -d

A tiny second container guards Docker's socket and lets three read-only questions pass.
[Why, and more about this setup](docs/docker.md).

Then open port 8390 on that machine. **There is no login**, so keep it inside your network.
[More about security](docs/security.md).

## What you get

![At night a red sign stands over the mole, and an hourglass over the puppy who waits for it](docs/trouble.png)

- **Trouble you can see from across the room.** Red signs, and a banner that names the first
  cause, not every victim.
- **A character sheet** for each container, with health, memory, processor, network and uptime.
- **A quest log** of what happened while you were away.
- **Errands.** Radarr, Sonarr, SABnzbd, Seerr and Jellyfin report by webhook, and villagers act
  it out. [Other apps](docs/adapters.md) can be added without code.
- **A town hall** for every machine, and a [warehouse for your NAS](docs/landmarks.md) that fills
  up with crates.
- **Wall displays.** Add `?kiosk` for a view without buttons or titles, with night dimming.
- **Your own art.** Characters and homes come from an [asset pack](docs/asset-packs.md).

## Guides

| Guide | |
|---|---|
| [Using the village](docs/using.md) | What the signs mean, moving around, quest log, wall displays |
| [Read from Beszel](docs/beszel.md) | One or more machines, with a read-only user |
| [Read from Docker](docs/docker.md) | One machine, through a small proxy |
| [Landmarks](docs/landmarks.md) | Town halls, and a warehouse for your NAS |
| [Configuration](docs/configuration.md) | Every setting, label, variable and flag |
| [Security](docs/security.md) | What it can and cannot do |

Four ways to add to it, each on its own:

| Guide | For |
|---|---|
| [Connect an app](docs/adapters.md) | Saying what happened in an app, with a mapping file or a little code |
| [Write an errand](docs/errands.md) | Deciding what villagers do about it |
| [Roles](docs/roles.md) | Saying which container does what |
| [Asset packs](docs/asset-packs.md) | Drawing characters, homes and scenery |

## What has been tried

| | |
|---|---|
| Works | Beszel 0.21.2 with two machines. Docker 29.8 through the proxy, on Docker Desktop. Chromium and Firefox. Webhooks from Radarr and SABnzbd, and test messages from Sonarr and Seerr |
| Not yet | Docker on a plain Linux server without Beszel, a Raspberry Pi, Safari, an old tablet, a real wall display, a real import from start to end, and Jellyfin's webhook |

It uses about 15 MB of memory, and under 1% of a desktop processor in the browser. If you try
something on the second line, please [say how it went](CONTRIBUTING.md).

## Work on it

You need Go 1.24 or newer, Node 22 and `make`. `make demo` builds and starts the demo with a
panel that forces any villager into any state. [How to contribute](CONTRIBUTING.md) has the rest.

This project was built with the help of AI: Claude Code wrote most of the code, art and
guides, directed and tested by a person.

## License

Code is [MIT](LICENSE). The default asset pack and the font are CC0. The image holds the license
of the Go language, which is part of the program, in `/licenses`.
