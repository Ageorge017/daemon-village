# Connect an app

Apps can tell Daemon Village what they do. It then knows about real events and never guesses.
An app sends a **webhook**, and a **mapping file** says what it means. No code is needed, and
Daemon Village needs no key to the app.

## Turn webhooks on

1. Make a token for each app with `openssl rand -hex 32`, and put it in `.env`:

       DAEMONVILLAGE_HOOK_RADARR_TOKEN=paste-it-here

2. Start with `--hooks 0.0.0.0:8391`. In `compose.yaml` that belongs in `command`.
3. Let the two meet on a Docker network. If your apps use one called `media`:

       services:
         daemon-village:
           command: ["--adapter", "beszel", "--config", "/config/village.json", "--hooks", "0.0.0.0:8391"]
           networks: [default, media]

       networks:
         media:
           external: true

Do not add port 8391 to `ports`. [Security](security.md#webhooks) explains why.

## Radarr

Settings, Connect, +, Webhook:

| Field | Value |
|---|---|
| Notification triggers | On Grab, On File Import, On File Upgrade, On Manual Interaction Required |
| Webhook URL | `http://daemon-village:8391/hooks/radarr` |
| Method | POST |
| Username | `radarr` (it is not checked) |
| Password | the token |

Press Test. Radarr has no trigger for a failed download; [SABnzbd](#sabnzbd) reports that.

## Sonarr

As with Radarr, with a token in `DAEMONVILLAGE_HOOK_SONARR_TOKEN`:

| Field | Value |
|---|---|
| Notification triggers | On Grab, On Import Complete, On Manual Interaction Required |
| Webhook URL | `http://daemon-village:8391/hooks/sonarr` |
| Method | POST |
| Username | `sonarr` |
| Password | the token |

On Import Complete sends one message for a whole download. Leave On File Import and On File
Upgrade off, or every episode is told twice.

## SABnzbd

SABnzbd reports by Apprise, which it contains. No API key is needed. Give it a token of its own
in `DAEMONVILLAGE_HOOK_SABNZBD_TOKEN`. Then open Config, Notifications, Apprise, and put your
token in place of `TOKEN`:

| Field | Tick | Address |
|---|---|---|
| Use default Apprise URLs | | `json://sabnzbd:TOKEN@daemon-village:8391/hooks/sabnzbd` |
| Job finished | yes | `json://sabnzbd:TOKEN@daemon-village:8391/hooks/sabnzbd?:event=job.finished` |
| Job failed | yes | `json://sabnzbd:TOKEN@daemon-village:8391/hooks/sabnzbd?:event=job.failed` |

Untick all the others; some are on by default. Save, then press the test button. It uses only the
first address, and the puppy says "HI" if SABnzbd is set to English. In other languages the test
succeeds in silence.

SABnzbd sends the name of the job but no number for it. Daemon Village compares that name with
what Radarr and Sonarr ordered in the last 30 days, and then shows the proper title. For any other
job the quest log shows the name of the release.

If SABnzbd uses the network of a VPN container such as Gluetun, that container must share a
network with Daemon Village.

## The queue of SABnzbd

Optional. The sheet of SABnzbd's villager can show the current download with a progress bar, the
time left, the speed, and how many more are waiting. Notifications do not tell this, so Daemon
Village has to ask, and that needs SABnzbd's API key:

    DAEMONVILLAGE_SABNZBD_URL='http://192.168.1.10:8080'
    DAEMONVILLAGE_SABNZBD_API_KEY=''

The key is in SABnzbd under Config, General. Use an IP address: SABnzbd refuses names that are not in
`host_whitelist` (Config, Special). The server log says "sabnzbd: reading the queue" when it works.

**Know what you give away.** This key can also pause and delete downloads and change settings;
SABnzbd has none that can only read the queue. Daemon Village sends one fixed question with it
every 15 seconds and refuses to send anything else. But whoever can read your `.env` has the key.
Everything else in the village works without it.

Unpacking is not part of the queue, so the bar is gone a while before the film is imported.

## Seerr

Settings, Notifications, Webhook, with a token in `DAEMONVILLAGE_HOOK_SEERR_TOKEN`:

| Field | Value |
|---|---|
| Webhook URL | `http://daemon-village:8391/hooks/seerr` |
| Authorization Header | the token |
| JSON Payload | leave it as it is |
| Notification Types | Request Pending Approval, Request Approved, Request Automatically Approved, Request Declined, Request Processing Failed, Request Available |

A wish for a film goes to Radarr and one for a series to Sonarr. Seerr's message also names who
asked; Daemon Village does not read that. Jellyseerr and Overseerr send the same message: add
`"apps": { "jellyseerr": { "mapping": "seerr" } }` to `village.json`.

## Jellyfin

Jellyfin needs its Webhook plugin, from Dashboard, Plugins. Put a token in
`DAEMONVILLAGE_HOOK_JELLYFIN_TOKEN`. In the plugin's settings press Add Generic Destination:

| Field | Value |
|---|---|
| Webhook Url | `http://daemon-village:8391/hooks/jellyfin` |
| Notification Type | Item Added, Playback Start, Playback Stop |
| Item Type | Movies, Episodes |
| Send All Properties | off |
| Add Request Header | Key `X-Daemon-Village-Token`, Value: the token |

And this as the template:

```handlebars
{
  "NotificationType": "{{NotificationType}}", "ItemType": "{{ItemType}}", "ItemId": "{{ItemId}}",
  "Name": "{{{Name}}}", "SeriesName": "{{{SeriesName}}}",
  "SeasonNumber": "{{SeasonNumber}}", "EpisodeNumber": "{{EpisodeNumber}}",
  "Provider_tmdb": "{{Provider_tmdb}}", "Provider_tvdb": "{{Provider_tvdb}}", "Provider_imdb": "{{Provider_imdb}}"
}
```

It leaves out who is watching and on which device. The plugin has no test button; play something
for a moment. New films are reported only once Jellyfin has found their details.

## Write a mapping

Put `myapp.json` in a folder, name the folder as `mappings` in `village.json`, and set
`DAEMONVILLAGE_HOOK_MYAPP_TOKEN`. The app then sends to `/hooks/myapp`. A file with the name of
a built-in mapping replaces it.

    {
      "format": 1,
      "rules": [
        {
          "when": { "eventType": "Grab" },
          "event": "download.grabbed",
          "item": { "title": "movie.title", "kind": "=movie", "bytes": "release.size" },
          "hints": { "downloader": "downloadClient" },
          "ids": { "download": "downloadId", "tmdb": "movie.tmdbId" }
        }
      ]
    }

- The first rule whose `when` fits decides. A list of values means "one of these".
- `movie.title` is a path into the message. `episodes.0.title` is the first of a list, and
  `episodes.#` how many there are. `=movie` is the word itself. In a list of paths, the first
  one with a value counts.
- **Events:** `request.created`, `request.approved`, `request.declined`, `request.failed`,
  `search.started`, `download.grabbed`, `download.completed`, `download.failed`,
  `import.completed`, `import.failed`, `media.available`, `playback.started`,
  `playback.stopped` and `test`.
- `{series.title} S{episodes.0.seasonNumber:2}` puts a text together, here with a number of two
  digits. If a part is missing, the whole text is.
- **item:** `title`, `series` (used for several episodes at once), `kind` (movie or episode), `bytes`, `count`, and `release`: the name of the
  download. It is only compared: an app that knows no IDs gets the title and the orderer from the
  `download.grabbed` with the same release.
- **hints:** who else took part, by role. Name every field that may say so.
- **ids:** `download`, `request`, `tmdb`, `tvdb`, `imdb` and `media`.

Do not map names of people, addresses or file paths.

## With code

An app that sends no webhooks, or needs some logic, gets a small Go package in
`internal/adapter/`. It implements `Source` in `internal/activity/source.go`:

    type Source interface {
        Name() string
        Roles() []roles.Role
        Events() []Type
        Run(ctx context.Context, emit func(Event)) error
    }

It declares the [roles](roles.md) its container plays and the events it may report, and calls
`emit` for each. The demo in `internal/adapter/demo/events.go` is a short example. The rules:

- Only read. Send `GET` requests, and only the few you need.
- Take credentials from environment variables, and keep them out of errors and logs.
- Pass every text through `activity.Clean`.

What villagers do when an event arrives is a matter of [errands](errands.md), and who does it
one of [roles](roles.md). A mapping only says what happened.
