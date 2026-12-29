# Daemon Village

A lightweight SNES-style pixel-art dashboard that shows a homelab's Docker
containers as villagers. Each character's animation reflects real container state.

## Vision
- One village per host. In the first one, with about 12 containers, SABnzbd is
  a courier puppy at the post office, Jellyfin a projectionist at the cinema,
  Frigate an owl on a watchtower, Recyclarr a robot that sleeps until called.
- The NAS is a warehouse across a river. A second host is a distant lighthouse.
- Clicking a villager opens an RPG character sheet: HP = health, MP = memory,
  SP = CPU, plus network, uptime and an app-specific line.
- A quest log tells events as adventure text ("The Watch Owl lost its glasses
  and fainted").

## State vocabulary (the same for every character)
idle (wanders), busy (does its job), heavy (high memory, overloaded backpack),
sick (unhealthy), dizzy (restarting), fainting (crash loop), asleep (stopped),
blocked (waits for another container that is down).
"!" means an image update is available; it is a separate flag, not a state.

## Hard constraints
- Problems must be readable from across a room. Charm never hides them.
- Read-only: observe containers, never control them. The village's port is GET only.
  Webhooks (POST) have a port of their own, off by default, inside the network only.
- The village fills the window. Whole-number scaling only, crisp pixels.
- Animate at 8-12 fps. Stop rendering when the tab is hidden.
- Poll data every 10-15 s, separately from animation.
- No heavy game engines. Target: runs on a Raspberry Pi, displays on a
  10-year-old tablet.
- Works on monitor (hover and click), tablet (tap) and wall/kiosk (no chrome,
  auto-dim, slow camera drift against OLED burn-in).
- Never store or log secrets. Credentials come from environment variables only.

## Built for others
- Data adapters: demo, Beszel, and Docker through a read-only proxy. Others later.
- Docker labels: daemonvillage.character, daemonvillage.home. Unlabeled containers
  become generic villagers.
- Asset packs are themes: sprite sheets plus a manifest mapping states to
  animations. The default pack must be redistributable (CC0/permissive or original).

## Decisions
- Go standard-library server; TypeScript and Canvas 2D browser; no runtime npm
  dependencies. Ask before adding any dependency.
- village.json overrides labels, so characters can change without re-creating
  containers.
- Beszel (tested with 0.21.2) lists running containers only. Stopped ones, labels,
  limits, exit codes and restart counts come from its container details route.
- The Docker source sends three GET requests only: list, inspect, stats. The gate in
  internal/adapter/docker/gate.go refuses anything else before it is sent, and a test keeps
  the proxy rule in compose.docker.example.yaml equal to it.
- Docker's answers hold secrets. internal/adapter/inspect decodes only what is needed.
- A unix:// Docker address shows the cursed signpost for good. The engine draws it, never
  red on white, and it does not wake a dimmed display.
- App events use the shared words in internal/activity, never the name of an app. A webhook
  is turned into events by a file in mappings/, without code.
- Everything in a webhook is untrusted: clean it with activity.Clean, never log it, and never
  read names of people, addresses or paths. Tokens are refused in the address.
- Errands (internal/errand/errands.json) are data written for roles, never for apps. Every
  event leads at least to a quest log line, and to a bubble if its container exists.
- Casting: hint in the event, then config, then the only one with that role. If two could play
  it, never guess. Similar events within 10 seconds become one errand.
- web/src/layout.ts lists the streets and lanes; they are drawn from that list and walked on by
  roads.ts. Errands end at once if anyone in them gets into trouble. e2e/errands.spec.ts
  rehearses them without a page.
- "bank": "far" puts a landmark across a river, on the neighbor's shore if there is one, so
  the map gets no wider. It still belongs to its own system.
- internal/graph finds the first cause. Only a shared network and "needs" in village.json block.
  depends_on may help casting, and links learned from events lead to idle visits only.
- A cause gets a red sign and the banner even if it was stopped on purpose, but only while
  somebody awake waits for it. The hourglass is amber and never counts as trouble itself.
- From Docker's network mode and Compose labels, inspect keeps only the links.
- SABnzbd's queue needs its full API key, so it is optional. The gate in internal/adapter/sabnzbd
  lets one fixed GET pass. The key is part of that address: never put a url.Error in a message.
- Without an answer the queue is unknown, never the last numbers. ?titles=hide also covers it.
- Titles are personal. Every log entry about an app has a second text without them.
- Radarr has no webhook for a failed download, and SABnzbd's notifications carry no job id. The
  two are matched by activity.KeyOf(release name) in Store.Recognize, which also says who
  ordered it.
- Seerr says film or series, so its mapping names Radarr or Sonarr as a hint. Jellyfin gets a
  template of ours, because "Send All Properties" would send who is watching.
- An errand is used only if the acting container has its role, since two apps may report the same
  event ("available" from Seerr and Jellyfin).
- SABnzbd's titles are translated, so its two events are told apart by ":event" in the Apprise
  address. Its test button uses only the general address.
- tools/record saves scrubbed Beszel answers as test data. A field it keeps needs a rule in
  scrub.go. Never print or save an unscrubbed answer; show new recordings before committing.
- PocketBase answers an expired token with an empty list, not an error. Always
  confirm the sign-in before trusting a list.
- A container that is named in village.json but not reported gets a "?" marker. It
  must neither vanish nor raise a false alarm.
- Every system is a district on one map. The banner covers all of them, on screen or not.
- A name in village.json applies on every system; "system/name" means only one.
- Adapters report facts; only internal/village assigns states, and internal/graph "blocked".
- Unknown values stay unknown (nil, shown as a dash), never 0.
- Landmarks are as large as a plot and stand in a column left or right of the villagers, so
  they never change a villager's place. web/src/landmarks.ts draws their lamps, boards and
  signs, always at full brightness. Critical ones work like a crash everywhere.
- Tests in e2e/ (`make e2e`) use Playwright, which stays out of normal builds. Its installer
  deletes browsers of other projects unless PLAYWRIGHT_SKIP_BROWSER_GC=1 is set.
- Stale or unreachable hosts must look stale, never healthy. After 1 minute without contact
  the alarm turns red. A host paused in Beszel never alarms.
- Every system has a town hall for its host, also without configuration. Storage landmarks
  turn at 80, 90 and 95 percent and end a level 2 points lower, so they do not flicker.
- A storage that may not be mounted is boarded up and shows no numbers. A path must hold the
  expected filesystem type and differ from the server's own disk.
- Storage paths are the one thing read directly: only their size (statfs), never their files.
  A dead share can block that call for ever, so internal/storage never starts it twice.
- Beszel drops an extra disk that looks like the root disk, but only when its agent starts.
- The engine draws problem markers, Zs, backpacks and badges, so asset packs cannot omit them.
- Memory is measured against limit, then configured budget, then host RAM.
- The server writes the quest log by comparing polls, so all screens share it. Every
  entry has a story and plain facts. Busy, idle and forced states are never logged.
- Kiosk mode is chosen per display with ?kiosk. It shows the whole village if a warning sign
  stays at least 5% of the screen height, and otherwise tours it. New trouble brings the
  camera there at once, also just after a tap. Elsewhere the camera never moves by itself.
- Dimming never hides trouble: a crash wakes the display.
- Trouble off screen, or under the banner or buttons, gets a sign at the edge that leads there.
- Every container has its own plot. The server numbers and remembers plots; web/src/layout.ts
  turns a number into a place, and that place never depends on how many plots there are.
- A plot is 80x88 with the feet at 70. A villager with a sign is about 50 px tall, so no sign
  covers the row above.
- On screens with 2x or 3x density the canvas must begin and end on whole CSS pixels, or
  browsers blur it.
- Scenery at a home moves only while its villager is busy, unless the pack says "always".
- Night colours are drawn before signs, badges and fog, which stay at full brightness.
- Every key, label, variable and flag must be in docs/configuration.md; a test checks it, and
  also that examples and links in the guides work. TESTING.md lists what needs a person.
- Red on white is reserved for warning signs; medical props use green crosses.
- Art and font are drawn by tools/art (`make art`); a test compares them with the source.
- Font sizes are multiples of 8 device pixels. Space text in steps of .125em.
- Code is MIT. Default art and the font are CC0.
- The project is public. Names, addresses and domains of real machines stay out of code, tests,
  pictures and commit messages; use my-server or example.com. Pictures come from the demo.
- A tag such as v0.1.0 publishes the image for amd64 and arm64, after all checks. Workflows pin
  actions by commit and get the fewest rights they need. The checks use the oldest promised Go.
- The example compose files use the published image and must start without a village.json.
- Docker has no statistics for a container whose shared network is gone (HTTP 400). Expected.
- README.md is for newcomers and stays short; docs/using.md explains the village itself.
- A click in a browser test needs a villager that stands still: make it busy, not idle.

## Workflow
- Work one approved milestone at a time. Plan first and wait for approval.
- Commit only when asked.
