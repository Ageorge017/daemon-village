# What needs a person

`make check` and `make e2e` test everything a computer can test alone. This list is for real
machines and real screens. Tick what passed, and note the date and version.

`<server>` is the address of the machine that runs Daemon Village.

## 1. Real Docker, through the proxy

On a Linux machine with Docker, and without Beszel. It passed on 2026-12-28 with Docker Desktop
29.8 on Windows, from WSL 2; a plain Linux server is still open.

1. Follow [the guide](docs/docker.md#set-it-up).
2. Open `http://<server>:8390`.
3. Stop a container you can spare: `docker stop <name>`. Wait 30 seconds, then start it.
4. `docker compose port docker-proxy 2375`
5. Put `DAEMONVILLAGE_DOCKER_HOST: unix:///var/run/docker.sock` in a copy of the compose file,
   mount the socket there, and add the socket's group with `group_add`. Start it on another port.

- [ ] Every container is a villager, and nobody has a sign without a reason.
- [ ] The stopped one falls asleep, then wakes. The quest log tells both.
- [ ] The town hall shows processor, memory, disk and uptime that match `uptime` and `free`.
- [ ] Step 4 prints no address, or `invalid IP:0`: the proxy has no port.
- [ ] No cursed signpost in step 2, but one in step 5, with a warning in the log.

## 2. Two real Beszel systems

1. Share both systems with the read-only user and run `make beszel-check`.
2. Run `make beszel` and open the page.
3. On the machine you can spare, stop the Beszel agent for 3 minutes, then start it.
4. Pause that system in Beszel, wait 2 minutes, and resume it.
5. Stop the Beszel hub for 2 minutes, then start it.
6. Restart that machine.

- [ ] Both neighborhoods appear, with a river between them, and every container is on the right side.
- [ ] Step 3: the town hall gets a red sign once Beszel says "down". Banner and quest log name the system.
- [ ] Step 4: fog, but no alarm.
- [ ] Step 5: grey first, then red about a minute later. All clear within a minute of the hub's return.
- [ ] Step 6: the quest log tells of the restart, and the town hall says 0 days.

## 3. Pull the NAS mount

Pick a time when nothing writes to the share. Containers that use it may fail.

1. Add [a warehouse](docs/landmarks.md#a-warehouse-for-your-nas) and compare it with `df -h`.
2. Unmount the share: `sudo umount /mnt/nas`. If it is busy, stop what uses it first.
3. Restart the Beszel agent, or Daemon Village if you use a `path`. Wait 2 minutes.
4. Mount it again and restart the same container.
5. If you use a `path`: with the share mounted, disconnect the NAS from the network for 2 minutes.

- [ ] Step 1: used, total and percent agree within 1 point.
- [ ] Step 3: boards and a "?", no numbers, and an entry in the quest log. Never the size of the server's own disk.
- [ ] Step 4: the boards come off, and the numbers are right again.
- [ ] Step 5: boarded up, while the rest of the village goes on as usual.

## 4. Raspberry Pi (64-bit)

1. On the Pi: `docker compose up -d --build`, with either source.
2. After an hour: `docker stats --no-stream`.

- [ ] It builds and runs.
- [ ] Daemon Village uses less than 40 MB of memory and less than 2% of the processor.
- [ ] A page on another device stays smooth.

## 5. An old tablet

Use the oldest one you have. Note its browser version.

1. Open the page, swipe, pinch, and tap ten villagers and a town hall.
2. Leave it open for an hour.

- [ ] The village appears with sharp pixels and letters you can read.
- [ ] Every tap opens the right sheet at the first try.
- [ ] Swiping and pinching follow the finger.
- [ ] After the hour it still moves, and the tablet is not hot.

## 6. Wall display

1. Open `http://<server>:8390/?kiosk` and leave it for a day and a night, with `kiosk` hours set.
2. Stand across the room. Let somebody else crash a container you can spare, such as
   `docker run -d --restart=always --name crashtest alpine false`. Remove it afterwards with
   `docker rm -f crashtest`.
3. Do it once more while the display is dimmed.
4. Restart Daemon Village.

- [ ] No buttons, and no mouse pointer.
- [ ] You notice the crash from across the room, and can tell who it is.
- [ ] The dimmed display wakes by itself.
- [ ] The picture moves slowly. After a week, an OLED screen shows no ghost of it.
- [ ] After step 4 the display recovers without anybody touching it.

## 7. Other browsers

In Safari on a Mac or iPhone, and in Edge: open the page and `/?kiosk&time=22:00`, open a
sheet and the quest log, then zoom in and out. With administrator rights on Linux, Safari's
engine can also be tested by itself:

    cd e2e && sudo npx playwright install-deps webkit && PLAYWRIGHT_SKIP_BROWSER_GC=1 npx playwright install webkit
    cd .. && make e2e BROWSERS=webkit

- [ ] Pixels are sharp at every zoom step.
- [ ] Night tints the village, while lamps and signs stay bright.
- [ ] Sheets and the log open, scroll and close.

## 8. Radarr's webhook

1. Set it up as in [the guide](docs/adapters.md#radarr) and press Test.
2. Grab a film you want, and wait until it is imported.
3. Look at the log of Daemon Village: `docker compose logs daemon-village`

- [ ] Test turns green, and a bubble and a line in the quest log appear within half a minute.
- [ ] The librarian brings an order to the puppy. After the import, the parcel reaches the NAS.
- [ ] The quest log shows the right title. With `?kiosk` there is none.
- [ ] The log of step 3 contains neither the title nor the token.

## 9. SABnzbd's notifications

1. Set it up as in [the guide](docs/adapters.md#sabnzbd) and press the test button.
2. Let Radarr grab a film, and wait until it is imported.
3. When a download fails by itself, look at the quest log.

- [ ] The test succeeds, and nothing else in SABnzbd makes the puppy wave.
- [ ] "Download finished" shows the title of the film, not the name of the release.
- [ ] After a failure the puppy goes to the librarian with nothing in its mouth.

## 10. Sonarr, Seerr and Jellyfin

1. Set them up as in [the guide](docs/adapters.md#sonarr). Press Test in Sonarr and Seerr.
2. Ask for a series in Seerr and approve it. Wait until it is in Jellyfin.
3. Play an episode for a minute.

- [ ] Both tests succeed, and each app has its line in the quest log.
- [ ] Seerr's wish goes to Sonarr, not to Radarr.
- [ ] A download of several episodes becomes one errand with a stack and the name of the series.
- [ ] Jellyfin fetches a reel from the NAS, and later dims the lights.
- [ ] No name of a person appears anywhere.

## 11. The village graph

1. When nothing is downloading, stop the VPN container for two minutes: `docker stop gluetun`
2. Start it again: `docker start gluetun`. Then restart SABnzbd, which needs that to find its network again.

- [ ] Within a minute the banner says "Tunnel Warden down: Courier Puppy can't reach the outside".
- [ ] The puppy has an amber hourglass and no red sign. The mole has the red sign.
- [ ] Afterwards the alarm ends, and the quest log tells of both.

## 12. The queue of SABnzbd

1. Set it up as in [the guide](docs/adapters.md#the-queue-of-sabnzbd), and download something large.
2. Open the puppy's sheet beside SABnzbd's own page.

- [ ] Title, percent, time left and speed agree, apart from the seconds between two polls.
- [ ] Pausing SABnzbd shows "paused".
- [ ] With `?kiosk` the sheet says "A parcel".
- [ ] `docker compose logs daemon-village` contains neither the key nor a title.
