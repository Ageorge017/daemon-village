# Configuration reference

Nothing here is required: without any of it you get the demo.

## village.json

Pass it with `--config village.json`. `village.example.json` is a start. Unknown keys and
wrong values stop the program with a message, so typing mistakes show up.

| Key | Default | Meaning |
|---|---|---|
| `staleAfterSeconds` | `180` | A system without fresh data for this long is covered in fog. A minute later it is an alarm |
| `thresholds` | | When a container counts as busy, heavy or crashing: |
| `busyCPUPercent` | `5` | Busy from this processor use |
| `busyNetKBps` | `500` | Busy from this network use, in KB per second |
| `heavyMemoryPercent` | `85` | Heavy from this share of its memory |
| `crashLoopRestarts` | `3` | Fainting from this many restarts within 10 minutes |
| `villagers` | | Settings for each container, by name; see below |
| `landmarks` | | A list of buildings for hosts and storage; see below |
| `kiosk` | never dims | Night on a wall display; see below |
| `daylight` | 07:00 to 19:00 | Hours of day in the village; see below |
| `cast` | | Who plays a role in errands, where that is not clear: [the guide](roles.md) |
| `errands` | | Your own errands: [the guide](errands.md) |
| `apps` | | Apps that send webhooks; see below |
| `mappings` | none | Folder with your own webhook mappings, next to `village.json` or beginning with `/` |
| `hideTitles` | `false` | `true` keeps the titles of films and series out of the village, and out of the files it writes |

### villagers

    "villagers": {
      "jellyfin": { "character": "projectionist", "home": "cinema" },
      "my-server/beszel-agent": { "character": "assistant" }
    }

A name applies on every system. `"system/name"` means only the one on that system, and wins.
A container that is named here but not reported gets a grey "?".

| Key | Meaning |
|---|---|
| `character` | Who it is: `puppy`, `projectionist`, `owl`, `robot`, `butler`, `radio-operator`, `librarian`, `scout`, `cat`, `fortune-teller`, `mosquito`, `mole`, `gate-guard`, `painter`, `doctor`, `assistant`, `farmer`, `weaver`, `elder` |
| `home` | Where it lives: `post-office`, `library`, `cinema`, `watchtower`, `scrap-heap`, `doorstep`, `radio-desk`, `camp`, `crates`, `fortune-table`, `pond`, `mole-hills`, `gate`, `signpost`, `clinic`, `medicine-cart`, `cottage`, `cottage-blue`, `cottage-green`. Left out, each character has its own |
| `memoryBudgetMB` | What its memory is measured against if it has no limit. Otherwise the host's memory is used |
| `roles` | What it does in errands, such as `["downloader"]`. Replaces what the program knows about its image |
| `needs` | Containers it cannot work without, such as `["my-vpn"]`, or `["system/name"]` on another system. While one is down it waits, and the banner names the cause. Sharing the network of another container counts by itself |
| `ignoreExitCodes` | Exit codes that count as a normal stop, such as `[137]` |

### landmarks

[The guide](landmarks.md) explains them with examples.

| Key | Meaning |
|---|---|
| `type` | `host` or `storage`. Required |
| `name` | The name people see. Required |
| `neighborhood` | The name of the system it belongs to. Required |
| `art` | `town-hall`, `lighthouse` or `warehouse`, or another from your asset pack |
| `source` | For `storage` only, with at least one of the first two: |
| `beszel` | The name of an extra disk in Beszel. Tried first |
| `path` | A folder to measure, beginning with `/` |
| `filesystem` | What the path must hold: `network` (default), `disk`, or a type such as `nfs` |
| `position` | Optional, with: |
| `side` | `left` (default) or `right` |
| `slot` | 1 to 10, from the top |
| `bank` | `near` (default), or `far`: across a river. If a neighborhood lies on that side, it stands on the shore over there |

### apps

[The guide](adapters.md) explains webhooks. An app whose container and mapping are both named
like the source needs no entry here, only its token.

    "apps": {
      "radarr-4k": { "container": "films-4k", "mapping": "radarr" }
    }

| Key | Meaning |
|---|---|
| `container` | The container that acts, as a name or `"system/name"`. Default: the source's name |
| `cast` | Like `cast` above, but only for the events of this app |
| `mapping` | Which mapping reads its messages. Default: the source's name. Built in: `radarr` |

### kiosk

For displays with `?kiosk` in the address, on their own clock. All three are needed.

| Key | Meaning |
|---|---|
| `dimFrom`, `dimTo` | When to dim, such as `"22:00"` and `"07:00"` |
| `dimPercent` | The brightness that is left, 5 to 100 |

### daylight

| Key | Default | Meaning |
|---|---|---|
| `sunrise`, `sunset` | `"07:00"`, `"19:00"` | On the clock of the device that shows the village |
| `off` | `false` | `true` keeps it always day |

## Docker labels

A container can choose for itself. `village.json` wins if both are set.

| Label | Meaning |
|---|---|
| `daemonvillage.character` | The same as `character` |
| `daemonvillage.home` | The same as `home` |
| `daemonvillage.roles` | The same as `roles`, separated by commas |

## Environment variables

Credentials are read from here only, never from `village.json` or the command line.

| Variable | Meaning |
|---|---|
| `DAEMONVILLAGE_BESZEL_URL` | Address of the Beszel hub |
| `DAEMONVILLAGE_BESZEL_EMAIL` | The user to sign in as |
| `DAEMONVILLAGE_BESZEL_PASSWORD` | Its password |
| `DAEMONVILLAGE_BESZEL_PASSWORD_FILE` | A file with the password instead, for Docker secrets |
| `DAEMONVILLAGE_DOCKER_HOST` | Address of the Docker proxy, such as `tcp://docker-proxy:2375` |
| `DAEMONVILLAGE_DOCKER_NAME` | The name on the village sign. Default: `Docker` |
| `DAEMONVILLAGE_HOOK_RADARR_TOKEN` | The token of the webhook source `radarr`. Others work alike: `radarr-4k` needs `DAEMONVILLAGE_HOOK_RADARR_4K_TOKEN` |
| `DAEMONVILLAGE_HOOK_RADARR_TOKEN_FILE` | A file with the token instead |
| `DAEMONVILLAGE_SABNZBD_URL` | Address of SABnzbd, to show its queue: [the guide](adapters.md#the-queue-of-sabnzbd) |
| `DAEMONVILLAGE_SABNZBD_API_KEY` | Its API key |
| `DAEMONVILLAGE_SABNZBD_API_KEY_FILE` | A file with the key instead |

`DOCKER_GID` in `.env` is only for `compose.docker.example.yaml`.

## Command line

| Flag | Default | Meaning |
|---|---|---|
| `--adapter` | `demo` | Where data comes from: `demo`, `beszel` or `docker` |
| `--check` | off | Print what Beszel, or Docker with `--adapter docker`, lets it see, then exit |
| `--check-pack` | none | List every problem in an asset pack folder, then exit |
| `--config` | none | Path to `village.json` |
| `--data` | none | Folder that keeps the quest log, who lives where, and what the apps reported. Without it, they are lost on restart |
| `--demo` | `15` | Containers in each demo system, such as `15,6` |
| `--dev` | off | Show the panel that forces states, and `/gallery.html` |
| `--hooks` | off | Address that receives webhooks, such as `0.0.0.0:8391`. Keep it inside your network |
| `--listen` | `127.0.0.1:8390` | Address to serve on. There is no login |
| `--pack` | built in | Folder of another asset pack |
| `--version` | off | Print the version, then exit |

## In the address

| Part | Meaning |
|---|---|
| `?kiosk` | Wall display: no buttons, slow movement, dimming |
| `&titles` | Together with `?kiosk`: show the titles of films and series |
| `?time=21:30` | Preview an hour of the day |
