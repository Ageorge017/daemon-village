# Read from Docker directly

Use this if you do not run Beszel. It shows the containers of one machine.

## Why a proxy?

Docker listens on a socket, `/var/run/docker.sock`. Whoever can talk to it can start a
container that reads and changes every file on the machine. It is as good as the root
password.

Mounting the socket read-only (`:ro`) does not help. That protects the socket *file*, not
what is said through it.

So a second, tiny container holds the socket and passes on three questions only: which
containers exist, how one is set up, and what it uses. Everything else is refused. If
someone ever broke into Daemon Village, they could look at your containers but not touch
them.

One thing a proxy cannot do: Docker's answer about a container includes its environment
variables, and those often hold passwords. Daemon Village throws them away while reading
and never stores, logs or shows them. Someone who took over Daemon Village could still ask
for them, so keep it off the internet.

## Set it up

    curl -o compose.yaml https://raw.githubusercontent.com/Ageorge017/daemon-village/main/compose.docker.example.yaml
    echo "DOCKER_GID=$(stat -c %g /var/run/docker.sock)" >> .env
    docker compose up -d

On Windows with Docker Desktop, do this in a WSL 2 distribution that has Docker turned on in
Docker Desktop's settings.

Open port 8390 on that machine. Three things keep the proxy safe; leave them as they are:

- it has no `ports`, so nothing outside can reach it;
- it sits on its own `internal` network, shared only with Daemon Village;
- its `-allowGET` rule names the three reads, and nothing else is allowed.

`docker compose run --rm daemon-village --adapter docker --check` does not work here,
because the proxy knows Daemon Village by its container name. Use
`docker compose logs daemon-village` to see what went wrong.

| Setting | Meaning |
|---|---|
| `DAEMONVILLAGE_DOCKER_HOST` | Address of the proxy, such as `tcp://docker-proxy:2375` |
| `DAEMONVILLAGE_DOCKER_NAME` | The name on the village sign. Default: `Docker` |

## The cursed signpost

A crooked purple signpost beside the village name means that Daemon Village talks to the
socket itself, because the address begins with `unix://`. Everything works, but nothing
stands between this program and full control of your machine. The signpost goes away once
the address is that of a proxy.

It cannot recognise every risk: a Docker port opened to the network (`tcp://...:2375`)
looks the same as a proxy. Never open such a port.

## What it cannot show

- Image updates, the blue "!". Docker does not know about them.
- Network use of containers that share another one's network, such as apps behind a VPN
  container or with `network_mode: host`.
- CPU and network use in the first 15 seconds, because both need two readings.

## The town hall

It shows the machine's processor, memory, disk and uptime, read from `/proc` without extra
rights. If Daemon Village runs on another machine than Docker, those stay unknown and show a
dash. A warehouse for a NAS needs a `path`: see [Landmarks](landmarks.md).
