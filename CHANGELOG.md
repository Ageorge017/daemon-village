# Changelog

## 0.1.0

The first public version, an early preview. The milestones below led to it.

- A ready-made image for amd64 and arm64, and `--version`.
- `compose.example.yaml` no longer needs a `village.json`.
- Reading Docker directly was tried with a real engine. Not yet seen: a real import from start to
  end, and Jellyfin's webhook.

## Milestone 8: errands

- Villagers act out what the apps report: grabs, imports and failures from Radarr and
  Sonarr, downloads from SABnzbd, requests from Seerr, and playback from Jellyfin.
- Webhooks on a port of their own, with a token for each app. Mapping files connect other apps
  without code.
- Errands are written for roles, so they work with any app that can play the part.
- With SABnzbd's API key, the puppy's sheet shows the current download, its progress, the speed
  and how many are waiting.
- The banner names the first cause, and those who only wait for it get an hourglass.
- Idle villagers visit those they work with.
- A landmark can stand across a river.
- A librarian with a library. Titles are hidden on wall displays.

## Milestone 7: ready for others

- Guides for Beszel, Docker, landmarks, security and every setting.
- Browser tests in Chromium and Firefox, and a checklist for what needs real hardware.
- The Beszel source is tested with recorded answers. `tools/record` makes them, with every
  name, address and ID replaced.

## Milestone 4: Docker and landmarks

- Reads Docker without Beszel, through a proxy that lets three reads pass.
- A cursed signpost warns when there is no proxy.
- A town hall or lighthouse for every machine, with uptime and days since the last restart.
- A warehouse for a NAS, with warnings at 80, 90 and 95 percent. It is boarded up when the
  share is not mounted.
- **Changed:** lost contact turns red after 1 minute. Before, it stayed grey.
- `--check` lists the extra disks of each machine.

## Milestone 6: room to live

- Every container has its own plot, on a map that scrolls and zooms.
- Each system is a district, with rivers and bridges between them.
- Signs at the edge of the screen lead to trouble beyond it.
- Wall displays tour a village that does not fit.
- **Changed:** asset packs use format 2, with plots and homes.

## Milestone 5: finished art

- Eighteen characters with homes of their own, and a pixel font.
- Day and night by the clock.
- A guide, a template and a checker for asset packs.

## Milestone 3: quest log and wall display

- The quest log tells what happened, in stories and plain facts.
- `?kiosk` hides the buttons, dims at night, wakes for trouble and moves slowly against
  burn-in.

## Milestone 2: real data

- Reads containers from Beszel, with a read-only user.
- All seven states, `village.json` and Docker labels.

## Milestone 1: the demo

- A village of demo containers, with character sheets.
