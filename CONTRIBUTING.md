# Contributing

Thank you for looking. The most useful things right now:

- **Say how it went** on hardware or a setup nobody has tried. [The checklist](TESTING.md) has steps.
- **A mapping** for an app that sends webhooks. It is one JSON file: [the guide](docs/adapters.md#write-a-mapping).
- **An asset pack.** [The guide](docs/asset-packs.md) starts with a template to draw over.

Please open an issue before a larger change, so that nobody works in vain.

## Build and check

You need Go 1.24 or newer, Node 22 and `make`.

    make demo       # http://127.0.0.1:8390, with a panel that forces states and errands
    make check      # vet, tests, TypeScript types
    make e2e        # the page in Chromium and Firefox; the first run downloads them
    make generate   # after changing the API or pack.json
    make art        # redraw the packs and the font from tools/art

`make demo DEMO=15,6` shows two systems, and `LISTEN=127.0.0.1:8391` uses another port. With `.env`
filled in, `make beszel-check` lists what your Beszel user sees, and `make beszel` runs with it.

## Rules that will not change

- It only watches. No request that could change a container, an app or a machine.
- Trouble must be readable from across the room. Charm never hides it.
- No secrets in logs, files, errors or the browser. Webhooks are untrusted.
- No new dependency without talking about it first. The program itself has none.
- Tests come with the change.

[CLAUDE.md](CLAUDE.md) holds the vision and every design decision with its reason, for people and
for AI assistants alike. AI-assisted changes are welcome if you have read and tried them yourself.

Never paste a real token, password or `.env` into an issue or a test.

Code you contribute is under the MIT license, and art for the default pack under CC0.
