# Roles

Errands are written for roles, not for apps. That way the same errand works with SABnzbd and
qBittorrent, with Jellyfin and Plex.

| Role | What it does | Known apps |
|---|---|---|
| `requester` | People ask it for something | Seerr, Overseerr, Jellyseerr, Ombi |
| `media-manager` | Looks for things and files them | Radarr, Sonarr, Lidarr, Readarr, Whisparr, Bazarr |
| `indexer` | Knows where things are | Prowlarr, Jackett, NZBHydra2 |
| `downloader` | Fetches them | SABnzbd, NZBGet, qBittorrent, Transmission, Deluge, ruTorrent |
| `tunnel` | The way to the outside | Gluetun |
| `storage` | Where things end up | Every storage landmark |
| `player` | Shows them | Jellyfin, Emby, Plex |

Daemon Village recognises these apps by the name of their image. One container can have several
roles, or none.

## Give a container a role

    "villagers": {
      "my-fetcher": { "roles": ["downloader", "tunnel"] }
    }

Or with a label: `daemonvillage.roles=downloader,tunnel`. Either one replaces what the program
knows by itself, and `[]` takes all roles away.

## Who plays a role

If two containers could play a role, Daemon Village does not guess. It asks, in this order:

1. The event. Radarr says which download client it used, for example.
2. Your settings:

       "cast": { "storage": "NAS", "downloader": "my-server/sabnzbd" }

   For the events of one app only:

       "apps": { "radarr-4k": { "mapping": "radarr", "cast": { "storage": "Big NAS" } } }

3. The only one that belongs to somebody already chosen: it shares their network, is one of their
   `needs`, or is in their `depends_on`.
4. The only one with that role on the same system, and then the only one anywhere.

If nobody is found for a role that an errand needs, the villager shows a speech bubble instead,
and the quest log still says what happened.
