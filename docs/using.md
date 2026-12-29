# Using the village

## What the villagers show

| State | Meaning |
|---|---|
| idle | running quietly |
| busy | using CPU or network |
| heavy | memory at 85% or more of its limit, budget or host |
| asleep | stopped normally |
| dizzy | restarting |
| sick | failing its health check |
| fainting | crash loop, or crashed and stayed down |
| blocked | waiting for a container that it needs, such as a VPN |

A blue "!" means an image update is available. A grey "?" means the container is
named in `village.json` but nothing reports it. If a system stops
reporting, fog covers its part of the map so that old news never looks healthy. After a
minute without contact the alarm turns red.

## Moving around

| | Mouse and keyboard | Touch |
|---|---|---|
| Move | drag, wheel, arrow keys | swipe |
| Zoom | Ctrl + wheel, `+` and `-` | pinch |
| Zoom out as far as possible | `0` or the Fit button | Fit button |

Each browser remembers its position and zoom. Trouble beyond the screen puts a blinking
sign at the edge, pointing the way; click it to go there. A click on the red banner visits
each problem in turn.

Nobody moves house: a new container takes the first free plot, and the plot of a removed
one stays reserved for 7 days. With `--data` this also survives a restart.

## Quest log

The Log button, or the L key, shows what happened while you were away: crashes,
recoveries, restarts, stops, heavy memory use and image updates. Each entry has a
story and the plain facts. Busy and idle are left out, and repeats within half an
hour become one entry with a count.

`--data <folder>` keeps the log across restarts: at most 500 entries from the last 30
days. Without it the log lives in memory, and so does the list of who lives where.

## Wall display

Add `?kiosk` to the address on that display, such as `http://server:8390/?kiosk`. It
hides everything but the village, shows new events for a few seconds, and moves the
picture slowly to protect OLED screens.

If the whole village fits at a readable size, it stays in view. That is up to 18 plots on
a 1080p screen and 32 on a 4K screen. A larger village is shown part by part, and trouble
brings the camera there at once. After a tap the camera waits for a minute, unless new
trouble begins.

To dim at night, add this to `village.json`. Times use the display's own clock.

    "kiosk": { "dimFrom": "22:00", "dimTo": "07:00", "dimPercent": 25 }

A crash brings back full brightness at once. An unhealthy or restarting container does
so after 2 minutes. A machine that is down or a storage that is 95% full wakes it at once,
and lost contact after 1 minute. A tap brightens it for a minute.

The page can darken its picture but not a backlight, and it cannot keep the screen
awake; set both on the device.

## Day and night

The village follows the clock of the device that shows it, with sunrise at 07:00 and
sunset at 19:00. Warning signs stay at full brightness at night. To change the hours, or
keep it always day, add one of these to `village.json`:

    "daylight": { "sunrise": "06:30", "sunset": "21:00" }
    "daylight": { "off": true }

Add `?time=21:30` to the address to preview an hour.

## Who needs whom

If SABnzbd uses the network of Gluetun and Gluetun stops, both are in trouble but only one is the
cause. The banner then says "Tunnel Warden down: Courier Puppy can't reach the outside", the cause
gets the red sign, and everyone who waits an amber hourglass. This also happens if you stopped the
cause yourself.

Shared networks are found by themselves. For anything else, such as a database, add `"needs"` to
[a villager](configuration.md#villagers). The starting order in Compose (`depends_on`)
is not taken as a need, since most containers can do without each other later on.

Idle villagers sometimes visit those they work with. They carry nothing, so you can tell a
visit from an errand.
