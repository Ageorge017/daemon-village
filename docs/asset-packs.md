# Make an asset pack

A pack is a folder with a `pack.json` and some PNG files. It decides what the village
and its people look like. It cannot run code, and it cannot hide a problem: the program
draws warning signs, lamps, boards, backpacks, Zs and badges itself.

## Your first pack in ten minutes

1. Copy the template: `cp -r packs/template my-pack`
2. Open `my-pack/blob.png` in a pixel editor. It holds four 16×16 pictures side by
   side: standing, squashed, asleep and knocked out. Draw over them and save as PNG.
   `house.png` is its home and `grass.png` the ground.
3. Give your villager a name: change `"title": "Blob"` in `my-pack/pack.json`.
4. Check it: `./bin/daemonvillage --check-pack my-pack`. It lists every problem at once.
5. Look at it: `./bin/daemonvillage --dev --pack my-pack`, then open
   http://127.0.0.1:8390/gallery.html to see every character in every state and every home,
   by day, at night and blurred as if from across the room.

After changing a file, restart the program and reload the page.

## pack.json

| Field | Meaning |
|---|---|
| `format` | Always `2` |
| `name`, `license` | Required. Use a licence identifier such as `CC0-1.0` |
| `plot` | Width and height of the land each home stands on, 48 to 256 |
| `homes` | Places to live, by id; see below |
| `land` | The ground between and around the homes; see below |
| `landmarks` | Optional. Buildings for machines and storage, by id; see below |
| `characters` | Your characters, by id. Ids are used in labels and `village.json` |
| `genericCharacters` | Ids given to containers that nobody assigned a character |

Unknown fields are errors, so typing mistakes show up. Image paths are relative to the
pack folder and may not leave it.

### Characters

    "owl": {
      "title": "Watch Owl",
      "sheet": "characters/owl.png",
      "frame": [24, 24],
      "anchor": [12, 23],
      "defaultHome": "watchtower",
      "animations": {
        "idle": { "frames": [0, 1], "fps": 2 },
        "fainting": { "frames": [2, 3], "fps": 4, "loop": false }
      },
      "phrases": { "fainting": ["{title} lost its glasses and fainted."] }
    }

| Field | Meaning |
|---|---|
| `title` | The name people see |
| `sheet` | A PNG cut into equal frames, counted from 0, left to right, then down |
| `frame` | Width and height of one frame, up to 128 each. 24×24 suits the default size |
| `anchor` | The point between the feet, inside the frame |
| `defaultHome` | The id of a home |
| `animations` | Frames and speed (1 to 12 a second). `"loop": false` stops on the last frame |
| `phrases` | Optional lines for the quest log. `{title}` becomes "the Watch Owl" |

Draw characters facing right; they are mirrored to walk left.

**Animations.** Only `idle` is required. Anything missing uses another animation.

| Name | When |
|---|---|
| `idle` | running quietly |
| `walk` | moving about |
| `busy` | using CPU or network |
| `heavy` | using a lot of memory; a backpack is added behind |
| `asleep` | stopped normally; Zs are added |
| `sick` | failing its health check; a sign is added |
| `dizzy` | restarting; a sign is added |
| `fainting` | crashing; a sign is added |
| `blocked` | waiting for another container; an hourglass is added |

**Phrases** can be given for `fainting`, `dizzy`, `sick`, `recovered`, `heavy`, `eased`,
`asleep`, `woke`, `missing`, `blocked`, `update`, `updated`, `arrived` and `left`. Each is up to 160
bytes. The plain facts are always shown below.

### Homes

Every villager gets a plot of its own, so two owls have two towers. The program places the
plots in rows; a home knows only its own land. Positions count from the plot's top left
corner.

    "pond": {
      "picture": "homes/pond.png",
      "lights": "homes/pond-lights.png",
      "work": [36, 70], "sleep": [36, 70], "wander": [34, 69, 5, 3],
      "scenery": [
        { "sheet": "scenery/ripples.png", "frame": [34, 9], "at": [25, 60], "frames": [0, 1, 2, 3, 4], "fps": 5 }
      ],
      "trees": [[9, 44], [72, 48]]
    }

| Field | Meaning |
|---|---|
| `picture` | A PNG as large as the plot, see-through where the ground shows |
| `work`, `sleep` | Where the villager's feet go |
| `wander` | Where its feet may roam while idle: x, y, width, height |
| `lights` | Optional. A PNG as large as the plot, laid over it at night |
| `scenery` | Optional. Moving parts, with their top left corner `at` |
| `trees` | Optional. Spots where a tree may stand, at the foot of the trunk |

Scenery rests on its first frame and moves only while the villager is busy, so movement
means something. `"always": true` keeps it moving, for things like smoke. Scenery, trees
and villagers are drawn from back to front by their lowest edge.

**Lights.** At night the village is tinted blue. The more opaque a pixel of the lights
picture, the more brightly that spot stays lit. Draw windows solid and glows see-through.

### Landmarks

A landmark is the building of a machine or of its storage. Without this section the
program draws plain buildings, so nothing is lost.

    "warehouse": {
      "sheet": "landmarks/warehouse.png",
      "lights": "landmarks/warehouse-lights.png",
      "states": {
        "normal": { "frames": [0], "fps": 1 },
        "unknown": { "frames": [1], "fps": 1 }
      },
      "fill": { "sheet": "landmarks/crates.png", "frame": [48, 31], "at": [10, 37] }
    }

| Field | Meaning |
|---|---|
| `sheet` | Frames as large as the plot, see-through where the ground shows |
| `states` | Frames and speed for each state. Only `normal` is required, and stands in for the others |
| `lights` | Optional. As for homes, but shown only while the building is lit |
| `fill` | Optional, for storage. A sheet that goes from empty to full in as many frames as you like, laid over the building `at` a point |

| State | A machine | A storage |
|---|---|---|
| `normal` | is up | is under 80% full |
| `warning` | not used | is 80% full or more |
| `critical` | is down | is 95% full or more |
| `unknown` | is paused, or gives no news | is not mounted, or gives no news |

**Leave room for what the program draws.** On a plot of 80×88 it puts a signal lamp at the
right, from x 66, and a sign over the building's middle, from 23 to 45 across and 8 to 30
down. Boards cover a storage that is not mounted. A pack cannot turn these off.

The default pack has `town-hall`, `lighthouse` and `warehouse`. Use the first and last of
these ids too, because they are chosen when `village.json` names no art. Quest log lines for
landmarks cannot be changed by a pack yet.

### The land

| Field | Meaning |
|---|---|
| `ground` | Required. A PNG that repeats in every direction |
| `street` | Repeats sideways along the bottom of every row of plots |
| `lane` | Repeats downwards and joins the streets |
| `river` | Moving, with `sheet`, `frame`, `frames` and `fps`. Repeats downwards between two systems |
| `bridge` | A PNG laid over the river where the first street meets it |
| `trees` | A list of moving trees, for the woods and the homes |

### Errands

A pack can bring its own errands under `errands`, written as in [this guide](errands.md). The
program draws parcels and speech bubbles itself.

## Readable from across the room

- Give each character its own outline: a hat, ears, a tool. Fill the shape with one
  colour; you should still know who it is.
- Use a dark outline and few colours.
- Keep bright red on white for the warning signs.
- A villager with a sign is about 50 pixels tall at 24×24. Place its feet at least that
  far down the plot, so that a sign never covers the villager in the row above.
- Leave a few pixels of street below the feet.

## Sharing a pack

Only include art you made or may redistribute, and add a `LICENSE` file. Many "free"
sprites forbid sharing, and sprites from commercial games are never free to share.

The default pack is drawn by the program in `tools/art`. `make art` redraws it.
