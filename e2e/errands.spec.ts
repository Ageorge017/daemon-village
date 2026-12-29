import { Errands, type Performer } from "../web/src/errands";
import { Roads, type Point } from "../web/src/roads";
import type { World } from "../web/src/layout";
import type { Errand, Village } from "../web/src/api";
import { expect, pass, red, share, spot, test, visit, world } from "./village";

/** True if the straight line between two points stays on a street or lane. */
function onRoad(w: World, a: Point, b: Point): boolean {
  const flat = a.y === b.y && w.streets.some((s) => s.bottom - 5 === a.y && Math.min(a.x, b.x) >= s.x && Math.max(a.x, b.x) <= s.x + s.w);
  const steep = a.x === b.x && w.lanes.some((l) => Math.abs(l.x - a.x) < 1 && Math.min(a.y, b.y) >= l.from - 5 && Math.max(a.y, b.y) <= l.to - 5);
  return flat || steep;
}

test("there is a road between any two places", async ({ serve }) => {
  for (const demo of ["1", "2", "15", "15,6", "40", "3,40"]) {
    const { villages } = await (await serve(demo)).state();
    for (const [side, bank, slot] of [["left", "near", 2], ["right", "near", 7], ["left", "far", 1], ["right", "far", 3]] as const) {
      Object.assign(villages[0]!.landmarks[1]!, { side, bank, slot });
      const w = world(villages);
      const roads = new Roads(w);
      const doors = w.sites.map((s) => ({ x: s.left + 34, y: s.top + 72 }))
        .concat(w.districts.flatMap((d) => d.village.villagers.map((v) => ({ x: spot(w, v.id).x, y: spot(w, v.id).y + 8 }))));
      for (const a of doors.slice(0, 12)) for (const b of doors) {
        const way = roads.way(a, b);
        const where = `${demo} ${side} ${bank} ${slot}: ${JSON.stringify([a, ...way])}`;
        expect(way.length, where).toBeGreaterThan(2);
        expect(way[0]!.x, where).toBe(a.x); // straight down to the street
        for (let i = 1; i < way.length - 1; i++) expect(way[i - 1]!.x === way[i]!.x && way[i - 1]!.y === way[i]!.y || onRoad(w, way[i - 1]!, way[i]!), where).toBe(true);
        expect(way[way.length - 2]!.x, where).toBe(b.x);
      }
    }
  }
});

/** A village without a page: the errands, their people and a clock. */
class Rehearsal {
  now = 1000;
  people: { [id: string]: Performer } = {};
  errands: Errands;
  world: World;
  seen = new Set<string>();

  constructor(villages: Village[]) {
    this.world = world(villages);
    this.errands = new Errands((id) => this.people[id] || null, (id) => {
      const s = this.world.sites.find((t) => t.landmark.id === id);
      return s ? { x: s.left + 34, y: s.top + 72 } : null;
    });
    this.errands.roads = new Roads(this.world);
    for (const d of this.world.districts) for (const v of d.village.villagers) {
      const at = spot(this.world, v.id);
      const left = d.lots + Math.floor((at.x - d.lots) / 80) * 80;
      const top = Math.floor(at.y / 88) * 88;
      this.people[v.name] = Object.assign(this.errands.newcomer(), { x: left + 40, y: top + 70, left, top });
      this.people[v.id] = this.people[v.name]!;
    }
    this.errands.hear([], this.now);
    this.errands.tick(this.now);
  }

  pass(seconds: number, each: () => void = () => undefined): void {
    for (let i = 0; i < seconds * 10; i++) {
      this.now += 100;
      this.errands.tick(this.now);
      for (const name in this.people) {
        const p = this.people[name]!;
        if (name.indexOf("/") < 0 && p.out) this.errands.move(p, this.now, 0.1);
        if (p.item) this.seen.add(`${name} has ${p.item}`);
        if (p.bubble) this.seen.add(`${name} thinks of ${p.bubble}`);
        if (p.hidden) this.seen.add(`${name} is hidden`);
      }
      each();
    }
  }

  get out(): string[] { return Object.keys(this.people).filter((n) => n.indexOf("/") < 0 && this.people[n]!.out); }
}

const steps = (list: string[]): Errand["steps"] => list.map((s) => {
  const [does = "", who = "", to = "", item = ""] = s.split(" ");
  return { do: does, who: `demo/demo-${who}`, to: to === "away" || to === "home" || to === "-" ? to.replace("-", "") : to === "NAS" ? "demo/landmark/NAS" : `demo/demo-${to}`, item, seconds: 0 };
});
let id = 100;
const errand = (list: string[], count = 1): Errand => ({ id: ++id, atMs: 0, ageMs: 0, count, trouble: false, steps: steps(list) });
const grab = () => errand(["take radarr - order", "walk radarr sabnzbd", "give radarr sabnzbd", "run sabnzbd gluetun", "hide sabnzbd", "wait sabnzbd", "show sabnzbd"]);
const delivery = (count = 1) => errand(["run sabnzbd gluetun", "take sabnzbd - parcel", "run sabnzbd radarr", "give sabnzbd radarr", "take radarr - parcel", "walk radarr NAS", "give radarr NAS"], count);

test("an order and a delivery, from start to finish", async ({ serve }) => {
  for (const demo of ["15", "15,6", "40"]) {
    const { villages } = await (await serve(demo)).state();
    const r = new Rehearsal(villages);
    r.errands.hear([grab()], r.now);
    r.pass(90);
    expect(r.out, demo).toEqual([]);
    expect([...r.seen].filter((s) => !/undefined/.test(s))).toEqual(expect.arrayContaining(["radarr has order", "sabnzbd has order", "sabnzbd is hidden"]));

    const home = r.people["radarr"]!;
    let furthest = 0;
    r.errands.hear([delivery(10)], r.now);
    r.pass(100, () => { furthest = Math.max(furthest, home.item === "parcel" ? home.x : 0); expect(home.item ? home.count : 10).toBe(10); });
    const nas = r.world.sites.find((s) => s.landmark.name === "NAS")!;
    expect(furthest, demo).toBeGreaterThan(nas.left); // over the bridge
    expect(r.out, demo).toEqual([]);
    expect([home.x, home.y]).toEqual([home.left + 40, home.top + 70]);
  }
});

test("trouble ends an errand on the spot", async ({ serve }) => {
  const { villages } = await (await serve()).state();
  const r = new Rehearsal(villages);
  r.errands.hear([delivery()], r.now);
  const { radarr, sabnzbd } = r.people as { [n: string]: Performer };
  while (!sabnzbd!.item) r.pass(0.1);
  r.pass(1);
  sabnzbd!.ready = false;
  const at = [sabnzbd!.x, sabnzbd!.y];
  r.pass(60);
  expect([sabnzbd!.x, sabnzbd!.y]).toEqual(at);
  expect([sabnzbd!.item, sabnzbd!.bubble, sabnzbd!.hidden, sabnzbd!.walking]).toEqual(["", "", false, false]);
  expect(radarr!.out).toBe(false);
  sabnzbd!.ready = true;
  r.pass(60);
  expect(r.out).toEqual([]);
  expect(sabnzbd!.x).toBe(sabnzbd!.left + 40);
});

test("nobody is in two errands, and at most three run", async ({ serve }) => {
  const { villages } = await (await serve()).state();
  const r = new Rehearsal(villages);
  const wave = (who: string) => errand([`emote ${who} - hello`]);
  r.errands.hear([grab(), delivery(), wave("jellyfin"), wave("seerr"), wave("frigate"), wave("beszel")], r.now);
  let most = 0;
  r.pass(200, () => { most = Math.max(most, Object.keys(r.people).filter((n) => n.indexOf("/") < 0 && r.people[n]!.bubble).length); });
  expect(most).toBe(2); // beside the grab, while the delivery waits
  expect([...r.seen]).toEqual(expect.arrayContaining(["radarr has order", "radarr has parcel", "seerr thinks of hello", "beszel thinks of hello"]));
  expect(r.out).toEqual([]);
});

test("the past is not replayed", async ({ serve }) => {
  const { villages } = await (await serve()).state();
  const r = new Rehearsal(villages);
  const old = grab();
  const fresh = new Errands((n) => r.people[n] || null, () => null);
  fresh.roads = r.errands.roads;
  fresh.hear([old], r.now); // the first answer after opening the page
  fresh.tick(r.now);
  expect(r.out).toEqual([]);
  fresh.hear([old, { ...grab(), ageMs: 60_000 }], r.now); // seen, and missed while the tab was hidden
  fresh.tick(r.now);
  expect(r.out).toEqual([]);
  r.errands.hear([grab()], r.now);
  r.pass(3);
  expect(r.out.sort()).toEqual(["gluetun", "radarr", "sabnzbd"]);
  r.now += 60_000; // a hidden tab wakes up
  r.errands.tick(r.now);
  expect(r.people["radarr"]!.item).toBe("");
});

const paper = [0xff, 0xfd, 0xf0]; // only speech bubbles have it

test("the dev control stages an errand on this page only", async ({ page, serve }) => {
  const server = await serve();
  await page.goto(server.url + "?time=12:00");
  await page.locator("#dev summary").click();
  await page.locator("#try-errand").selectOption("request.created");
  await expect.poll(() => share(page, paper), { timeout: 4000, intervals: [200] }).toBeGreaterThan(0);
  expect((await server.state()).errands.some((e) => e.steps[0]!.item === "wish")).toBe(false);
});

test("bubbles give way to trouble", async ({ page, serve }) => {
  const server = await serve();
  const told = await visit(page, server);
  const wave = { ...errand(["emote radarr - hello"]), id: Date.now() * 2 };
  wave.steps[0]!.seconds = 20;
  told.change = (s) => { s.errands = [wave]; };
  await pass(page, 11);
  expect(await share(page, paper)).toBeGreaterThan(0);
  told.change = (s) => {
    s.errands = [wave];
    for (const v of s.villages) for (const x of v.villagers) if (x.name === "radarr") Object.assign(x, { state: "sick", reason: "Failing" });
  };
  await pass(page, 11);
  expect(await share(page, paper)).toBe(0);
});

test("a wall display asks for news without titles", async ({ page, serve }) => {
  const server = await serve();
  const asked: string[] = [];
  page.on("request", (r) => { if (r.url().includes("/events")) asked.push(new URL(r.url()).searchParams.get("titles") || "shown"); });
  for (const [address, want] of [["?kiosk", "hide"], ["?kiosk&titles", "shown"], ["", "shown"]] as const) {
    asked.length = 0;
    await page.goto(server.url + address);
    await expect.poll(() => asked.length).toBeGreaterThan(0);
    expect(asked[0], address).toBe(want);
  }
});

test("a title is only ever text", async ({ page, serve }) => {
  const told = await visit(page, await serve());
  const text = 'The Librarian lost "<img src=x onerror=alert(1)><b>Film</b>".';
  told.events = [{ id: 5, firstMs: 1, atMs: 1, count: 1, hostId: "demo", name: "radarr", kind: "setback", text, detail: text }];
  await pass(page, 11);
  await page.locator("#open-log").click();
  await expect(page.locator("#log .trouble p")).toHaveText(text);
  expect(await page.locator("#log img, #log b").count()).toBe(0);
});

const waits = (s: { villages: Village[] }, who: string, cause: string, state = "asleep") => {
  for (const v of s.villages) for (const x of v.villagers) {
    if (x.name === cause) Object.assign(x, { state, reason: "Stopped normally" });
    if (x.name === who) Object.assign(x, { state: "blocked", blockedBy: `demo/demo-${cause}`, reason: `Waiting for ${cause}: Stopped normally` });
  }
};
const amber = [0xff, 0xb0, 0x20];

test("the banner names the first cause, not the victims", async ({ page, serve }) => {
  const server = await serve();
  const told = await visit(page, server);
  const alert = page.locator("#alert");
  told.change = (s) => waits(s, "sabnzbd", "gluetun"); // stopped on purpose, but somebody needs it
  await pass(page, 11);
  await expect(alert).toHaveText("Tunnel Warden down: Courier Puppy can't reach the outside");
  await expect(alert).not.toHaveClass("stale");
  expect(await share(page, amber)).toBeGreaterThan(0);
  expect(await red(page)).toBeGreaterThan(0); // the sign over the cause
  told.change = (s) => { waits(s, "sabnzbd", "gluetun", "fainting"); waits(s, "seerr", "radarr", "sick"); };
  await pass(page, 11);
  await expect(alert).toHaveText("2 in trouble: radarr, gluetun");
  told.change = (s) => waits(s, "nobody", "gluetun"); // nobody needs it
  await pass(page, 11);
  await expect(alert).toBeHidden();
  expect(await share(page, amber)).toBe(0);
});

test("the server finds the cause by itself", async ({ page, serve }) => {
  const server = await serve();
  await page.goto(server.url + "?time=12:00");
  await page.locator("#dev summary").click();
  await page.locator('[data-villager="sabnzbd"]').selectOption("idle");
  await page.locator('[data-villager="gluetun"]').selectOption("asleep");
  await expect(page.locator("#alert")).toContainText(/Tunnel Warden down|in trouble: .*gluetun/);
});

test("a stopped cause wakes a dimmed wall display", async ({ page, serve }) => {
  const told = await visit(page, await serve(), "?kiosk", "2026-12-24T23:30:00");
  told.change = (s) => { s.kiosk = { dimFrom: "22:00", dimTo: "07:00", dimPercent: 25 }; waits(s, "nobody", "gluetun"); };
  await pass(page, 75);
  await expect(page.locator("#shade")).toHaveCSS("opacity", "0.75");
  told.change = (s) => { s.kiosk = { dimFrom: "22:00", dimTo: "07:00", dimPercent: 25 }; waits(s, "sabnzbd", "gluetun"); };
  await pass(page, 140);
  await expect(page.locator("#shade")).toHaveCSS("opacity", "0");
});

test("a visit carries nothing and gives way to an errand", async ({ serve }) => {
  const { villages } = await (await serve()).state();
  const r = new Rehearsal(villages);
  r.errands.visit("demo/demo-sabnzbd", "demo/demo-gluetun");
  r.pass(3);
  expect(r.out.sort()).toEqual(["gluetun", "sabnzbd"]);
  r.pass(60);
  expect(r.out).toEqual([]);
  expect([...r.seen]).toEqual([]);
  r.errands.visit("demo/demo-sabnzbd", "demo/demo-gluetun");
  r.pass(6);
  r.errands.hear([grab()], r.now);
  r.pass(15);
  expect([...r.seen]).toContain("radarr has order");
  r.errands.visit("demo/demo-jellyfin", "demo/demo-seerr"); // not while something real goes on
  r.pass(0.5);
  expect(r.people["jellyfin"]!.out).toBe(false);
});
