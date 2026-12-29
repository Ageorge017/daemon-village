# Write an errand

An errand says what villagers do when something happens. It is a piece of `village.json` or of
an asset pack, not code. It names [roles](roles.md), never apps.

    "errands": {
      "film-night": {
        "on": "playback.started",
        "actor": "player",
        "needs": ["storage"],
        "optional": ["requester"],
        "steps": [
          { "do": "walk", "who": "player", "to": "storage" },
          { "do": "take", "who": "player", "item": "reel" },
          { "do": "run", "who": "player", "to": "home" },
          { "do": "emote", "who": "requester", "item": "reel", "seconds": 4 }
        ],
        "phrases": ["{player} fetched {item} from {storage}."]
      }
    }

| Key | Meaning |
|---|---|
| `on` | The [event](adapters.md#write-a-mapping) that starts it |
| `actor` | The role of the container that the event is about |
| `needs` | Roles that must be there too. Without them, the errand is not used |
| `optional` | Roles that may be missing. Their steps are then left out |
| `steps` | What they do, one after the other, 30 at most |
| `phrases` | Lines for the quest log. One is picked each time |

An errand of yours is used before the built-in one for the same event, and `village.json`
before the asset pack.

## Steps

| Key | Meaning |
|---|---|
| `do` | See below |
| `who` | The role that does it |
| `to` | For walk, run and give: a role, `home`, or `away` for out of the village |
| `else` | For walk and run: `home` or `away`, if nobody plays the role in `to` |
| `item` | For take and emote: `order`, `parcel`, `reel`, `wish`, `nothing`, `question` or `hello` |
| `seconds` | For wait and emote, 20 at most |

- **walk** and **run** go along the roads.
- **take** puts an item in their hands, **give** hands it over, and **drop** lets it fall.
- **emote** shows an item in a speech bubble.
- **hide** and **show** make them vanish, as in a tunnel, and come back. **wait** is a pause.

Whoever has no more steps goes home by themselves.

## Phrases

`{item}` is the title, or "a reel" where titles are hidden. The actor's role and the needed
roles can be named as well, such as `{player}`.

## Try it out

Start with `--dev`, as `make demo` does. The panel in the corner stages any event on your page
only, without a trace in the quest log.

## Good to know

- Events that follow each other quickly become one errand with a stack.
- Trouble always comes first: whoever gets into trouble stops at once, and the errand ends.
- Mistakes stop the program at startup, with a message that names the step.
