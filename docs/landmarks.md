# Landmarks

Landmarks are buildings for the machine itself and for its storage. They stand in a column
beside the villagers.

## The town hall

Every neighborhood has one without any setup. Click it for processor, memory, disk, uptime
and the days since the last restart.

| What happened | What you see |
|---|---|
| The host is up | The lights are on |
| Beszel says it is down, or Docker does not answer twice in a row | A red sign, red banner and frame, and a quest log entry |
| Beszel does not answer, so nobody knows | Dark and grey, then red after 1 minute |
| This page cannot reach Daemon Village | The same: grey, then red after 1 minute |
| You paused it in Beszel | Dark, without an alarm |

To change its name or looks, add an entry. This one puts a lighthouse by the water:

    "landmarks": [
      { "type": "host", "name": "Lighthouse", "neighborhood": "my-pi", "art": "lighthouse",
        "position": { "side": "right" } }
    ]

`neighborhood` is the name on the sign. A river runs between two neighborhoods, so the
first one has its shore on the right and the last one on the left.

## A warehouse for your NAS

    "landmarks": [
      { "type": "storage", "name": "NAS", "neighborhood": "my-server",
        "source": { "beszel": "NAS" }, "art": "warehouse" }
    ]

The number of crates shows how full it is.

| Used | What you see |
|---|---|
| under 80% | A green lamp |
| 80% | An amber lamp and a quest log entry |
| 90% | A red lamp and a quest log entry |
| 95% | A red sign, with the same banner and frame as a crash |

A level ends 2 points lower than it began, so it does not flicker.

### Where the numbers come from

**`beszel`** is the name of an extra disk in Beszel. [How to add one](beszel.md#4-watch-a-disk-or-nas).
Only this source has a trend. It starts about a day after Beszel first saw the disk, and
then covers up to 30 days.

**`path`** is a folder that Daemon Village measures itself. In Docker, mount the share into
its container first:

    volumes:
      - /mnt/nas:/nas:ro

    "source": { "path": "/nas" }

It only asks for the size and never opens a file. You can give both sources: the path is
used when Beszel does not list the disk.

### When the share is not mounted

A share that is not mounted leaves an empty folder, and a naive program would then report
the server's own disk. Daemon Village boards the building up instead, with a "?" and a quest
log entry, and shows no numbers. It does so when:

- a `path` holds the wrong kind of filesystem, or is the server's own disk;
- Beszel does not list the disk, reports no size, or reports the host's own disk;
- the share does not answer within 3 seconds.

`filesystem` says what a `path` must hold: `network` (the default: NFS, SMB and the like),
`disk` for a separate local disk, or one type such as `nfs`, `smb`, `cifs`, `ext4`, `xfs`,
`btrfs` or `zfs`.

**After mounting the share again,** a running container may keep seeing the old empty folder.
Restart the Beszel agent, or Daemon Village if you use a `path`.

## Position

Leave `position` out and the town hall comes first, on the left, with the others below it.
`side` is `left` or `right`, and `slot` counts from 1 at the top. Landmarks never take a
villager's plot.

### Across the river

`"position": { "side": "left", "bank": "far" }` puts a landmark on the other side of a river. If a
neighborhood lies there, it stands on that shore, and the map gets no wider. Otherwise it gets a
river and a bridge of its own. It still belongs to its own system.
