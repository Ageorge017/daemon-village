import { isProblem, waitingFor, type Character, type Errand, type Home, type Landmark, type Moving, type State, type Village, type Villager } from "./api";
import { Shade, type Light } from "./daylight";
import type { Trouble } from "./edges";
import { boards, building, lightsOf, markOf, signals, withoutNews } from "./landmarks";
import { errandMark, Errands, item, type Performer } from "./errands";
import { chance, grow, laneColumns, lay, meets, place, type District, type Rect, type Site, type World } from "./layout";
import { backpack, badge, CURSE, cursedSign, hourglass, nameSign, sign, snore, type Body } from "./markers";
import { Roads } from "./roads";
import { drawFrame, drawMoving, type Art } from "./sprites";

const WALK = 12; // village pixels per second
const HURRY = 40;
const OVERHANG = 60; // how far a villager's sign or home reaches beyond its place

interface Actor extends Performer {
  villager: Villager;
  character: Character;
  district: District;
  /** The top left corner of its plot. */
  left: number;
  top: number;
  home: Home;
  /** Others cannot work because of it. */
  needed: boolean;
  tx: number;
  ty: number;
  waitUntil: number;
  /** When the current animation began. */
  since: number;
}

type Ctx = CanvasRenderingContext2D;

/** Draws the part of the map that is on the screen. */
export class Scene {
  /** True when no data at all arrives any more. */
  lost = true;
  /** It has been lost for so long that something must be wrong. */
  alarm = false;
  light: Light = { night: 0, warm: 0 };
  /** Shows the cursed signpost beside the first name sign. */
  cursed = false;
  /** Where the signpost stands, once drawn. */
  curse: Rect | null = null;
  world: World = { districts: [], sites: [], streets: [], lanes: [], rivers: [], bounds: { x: 0, y: 0, w: 1, h: 1 } };
  private actors: Actor[] = [];
  private sites: Site[] = [];
  private shade = new Shade();
  /** Ground, streets and homes, redrawn only when the camera or map changes. */
  private still = document.createElement("canvas");
  private stillKey = "";
  private plan = "";
  private map = 0;

  private errands: Errands;
  private nextVisit = 0;

  constructor(private ctx: Ctx, private art: Art) {
    this.errands = new Errands((id) => this.actors.find((a) => a.villager.id === id) || null, (id) => {
      const s = this.sites.find((t) => t.landmark.id === id);
      return s ? { x: s.left + 34, y: s.top + 72 } : null;
    });
  }

  /** Takes in the errands of an answer. */
  hear(errands: Errand[], now: number): void { this.errands.hear(errands, now); }

  private available(a: Actor): boolean {
    const state = a.villager.state;
    return !isProblem(state) && state !== "asleep" && state !== "blocked" && !a.villager.missing && !this.foggy(a.district);
  }

  update(villages: Village[], now: number): void {
    const { pack } = this.art;
    const [pw = 1, ph = 1] = pack.plot;
    this.world = lay(villages, pack);
    this.errands.roads = new Roads(this.world);
    const before = new Map(this.actors.map((a) => [a.villager.id, a] as [string, Actor]));
    this.actors = [];
    this.sites = this.world.sites;
    for (const district of this.world.districts) {
      for (const v of district.village.villagers) {
        const character = pack.characters[v.character]!;
        const home = pack.homes[v.home]!;
        const { col, row } = place(v.plot);
        const left = district.lots + col * pw;
        const top = district.y + row * ph;
        const old = before.get(v.id);
        if (old && old.villager.character === v.character && old.villager.home === v.home) {
          // The whole district may have moved over.
          old.x += left - old.left;
          old.tx += left - old.left;
          old.y += top - old.top;
          old.ty += top - old.top;
          old.left = left;
          old.top = top;
          old.district = district;
          const before = old.villager.state;
          old.villager = v;
          if (before !== v.state) {
            old.since = now;
            // Whoever is out comes home first, unless something is wrong.
            if (!old.out || isProblem(v.state) || v.state === "blocked") {
              old.waitUntil = now;
              this.aim(old, v.state);
            }
          }
          this.actors.push(old);
          continue;
        }
        const a: Actor = {
          ...this.errands.newcomer(), villager: v, character, district, left, top, home, needed: false, x: 0, y: 0, tx: 0, ty: 0,
          waitUntil: now, since: now,
        };
        this.aim(a, "idle");
        this.aim(a, v.state, true);
        a.x = a.tx;
        a.y = a.ty;
        this.actors.push(a);
      }
    }
    for (const a of this.actors) {
      a.ready = this.available(a);
      a.needed = waitingFor(a.villager, villages).length > 0;
    }
    // The land has changed, so the roads that people are on may be gone.
    const plan = JSON.stringify(this.world.streets.concat(this.world.lanes as never[]));
    if (plan !== this.plan) this.errands.stop();
    this.plan = plan;
    this.map++;
  }

  private aim(a: Actor, state: State, arriving = false): void {
    if (isProblem(state) || state === "blocked") {
      if (arriving) return;
      // Problems happen on the spot, with no walk that could delay them.
      a.tx = a.x;
      a.ty = a.y;
      return;
    }
    const [wx = 0, wy = 0, ww = 1, wh = 1] = a.home.wander;
    const spot = state === "busy" || state === "heavy" ? a.home.work
      : state === "asleep" ? a.home.sleep
      : [wx + Math.random() * (ww - 1), wy + Math.random() * (wh - 1)];
    a.tx = a.left + spot[0]!;
    a.ty = a.top + spot[1]!;
  }

  private move(a: Actor, now: number, dt: number): void {
    if (a.out) {
      if (!this.errands.move(a, now, dt)) return;
      // Back home.
      a.since = a.waitUntil = now;
      this.aim(a, a.villager.state);
    }
    const state = a.villager.state;
    const dx = a.tx - a.x;
    const dy = a.ty - a.y;
    const left = Math.sqrt(dx * dx + dy * dy);
    if (left > 0 && now >= a.waitUntil) {
      const step = (state === "idle" ? WALK : HURRY) * dt;
      a.walking = true;
      if (Math.abs(dx) > 0.5) a.flip = dx < 0;
      if (step < left) {
        a.x += (dx / left) * step;
        a.y += (dy / left) * step;
        return;
      }
      a.x = a.tx;
      a.y = a.ty;
      a.waitUntil = now + 1500 + Math.random() * 3000;
      a.since = now;
      if (state !== "idle") a.flip = false;
    } else if (state === "idle" && now >= a.waitUntil) {
      this.aim(a, "idle");
    }
    a.walking = false;
  }

  /** Now and then someone idle calls on a friend. They carry nothing, so nobody takes it for news. */
  private stroll(now: number): void {
    const due = this.nextVisit;
    if (now < due) return;
    this.nextVisit = now + 45_000 + Math.random() * 60_000;
    if (!due) return; // not as soon as the page opens
    const free = this.actors.filter((a) => a.ready && !a.out && a.villager.state === "idle");
    const pairs: [string, string][] = [];
    for (const a of free) for (const id of a.villager.links) if (free.some((b) => b.villager.id === id)) pairs.push([a.villager.id, id]);
    const pair = pairs[Math.floor(Math.random() * pairs.length)];
    if (pair) this.errands.visit(pair[0], pair[1]);
  }

  /** The landmarks as they are to be shown. */
  get landmarks(): Landmark[] { return this.sites.map((s) => this.shown(s)); }

  private shown(s: Site): Landmark { return this.lost ? withoutNews(s.landmark, this.alarm) : s.landmark; }

  private foggy(d: District): boolean { return this.lost || d.village.stale; }

  /** Draws the map from view.x, view.y. The canvas must be as large as the view. */
  draw(now: number, dt: number, view: Rect): void {
    const { ctx } = this;
    ctx.imageSmoothingEnabled = false;
    this.drawStill(view);
    ctx.drawImage(this.still, 0, 0);
    ctx.save();
    ctx.translate(-view.x, -view.y);

    for (const a of this.actors) a.ready = this.available(a);
    this.stroll(now);
    this.errands.tick(now);
    for (const a of this.actors) if (!this.foggy(a.district)) this.move(a, now, dt);
    this.drawRivers(ctx, view, now);

    // Everything that moves is drawn from back to front.
    const near = grow(view, OVERHANG);
    const inside = (x: number, y: number) => x > near.x && x < near.x + near.w && y > near.y && y < near.y + near.h;
    const here = this.actors.filter((a) => !a.hidden && inside(a.x, a.y));
    const things: { base: number; draw: () => void }[] = [];
    for (const a of this.actors) {
      if (!inside(a.left + 40, a.top + 60)) continue;
      const working = a.villager.state === "busy" && !a.walking && !a.out;
      for (const s of a.home.scenery || []) {
        const y = a.top + s.at[1]!;
        const moving = !this.foggy(a.district) && (!!s.always || working);
        things.push({ base: y + s.frame[1]!, draw: () => this.drawPart(s, a.left + s.at[0]!, y, moving ? now : null) });
      }
      const seed = a.villager.plot + a.district.x * 31;
      (a.home.trees || []).forEach((t, i) => {
        const x = a.left + t[0]! - a.district.lots;
        if (laneColumns(a.district).some((l) => Math.abs(l * this.art.pack.plot[0]! - x) < 18)) return;
        if (chance(seed, i) < 0.62) things.push(this.treeAt(a.left + t[0]!, a.top + t[1]!, seed * 7 + i, now));
      });
    }
    for (const a of here) things.push({ base: a.y, draw: () => this.drawActor(a, now) });
    for (const f of this.errands.fallen) things.push({ base: f.y, draw: () => item(ctx, f.x, f.y - 9, f.item, 1) });
    const [pw = 1, ph = 1] = this.art.pack.plot;
    const sites = this.sites.filter((s) => meets({ x: s.left, y: s.top, w: pw, h: ph }, view));
    for (const s of sites) things.push({ base: s.top + 68, draw: () => this.drawLandmark(s, now) });
    things.sort((p, q) => p.base - q.base).forEach((t) => t.draw());
    ctx.restore();

    this.shade.fall(ctx, this.light, this.stillKey, (c) => {
      c.translate(-view.x, -view.y);
      this.drawLamps(c, view);
    });

    ctx.save();
    ctx.translate(-view.x, -view.y);
    this.curse = null;
    for (const d of this.world.districts) {
      const w = nameSign(ctx, d.x + 4, d.y - 31, d.village.name);
      if (!this.cursed || this.curse) continue;
      this.curse = { x: d.x + 4 + w + 5, y: d.y - 34, ...CURSE };
      cursedSign(ctx, this.curse.x, this.curse.y, now);
    }
    // Fog and marks come after the night, so that both stay plain to see.
    if (this.lost) this.fog(view, now);
    else for (const d of this.world.districts) {
      if (d.village.stale) this.fog({ x: d.x - 14, y: d.y - 14, w: d.w + 28, h: d.h + 24 }, now);
    }
    // One that stands on the land of another system shares the fog of its own.
    if (!this.lost) for (const s of sites) {
      const under = this.world.districts.find((d) => d !== s.district && s.left >= d.x && s.left < d.x + d.w);
      const foggy = this.foggy(s.district);
      if (s.landmark.bank !== "far" || foggy === (!!under && this.foggy(under))) continue;
      if (foggy) this.fog({ x: s.left, y: s.top, w: pw, h: ph }, now);
      else this.drawLandmark(s, now);
    }
    for (const s of sites) {
      const l = this.shown(s);
      if (l.type === "host" || !this.foggy(s.district)) signals(ctx, l, s.left, s.top, now);
    }
    const clear = here.filter((a) => !this.foggy(a.district));
    for (const a of clear) if (a.bubble && !isProblem(a.villager.state)) errandMark(ctx, this.body(a), a.bubble);
    for (const a of clear) {
      if (a.villager.missing) badge(ctx, this.body(a), "?");
      else if (a.villager.updateAvailable) badge(ctx, this.body(a), "!");
    }
    for (const a of clear) {
      const state = a.villager.state;
      if (isProblem(state)) sign(ctx, this.body(a), state, now);
      else if (a.needed) sign(ctx, this.body(a), "down", now);
      else if (state === "blocked") hourglass(ctx, this.body(a), now);
      else if (state === "asleep" && !a.walking) snore(ctx, this.body(a), now);
    }
    ctx.restore();
  }

  private drawStill(view: Rect): void {
    const key = [view.x, view.y, view.w, view.h, this.map, this.light.night, this.lost].join();
    if (key === this.stillKey) return;
    this.stillKey = key;
    this.still.width = view.w; // also clears it
    this.still.height = view.h;
    const c = this.still.getContext("2d")!;
    c.imageSmoothingEnabled = false;
    c.translate(-view.x, -view.y);
    const { land, plot, homes } = this.art.pack;
    const [pw = 1, ph = 1] = plot;
    this.tile(c, land.ground, view);
    const street = land.street ? this.art.images.get(land.street)! : null;
    const lane = land.lane ? this.art.images.get(land.lane)! : null;
    if (lane) {
      for (const l of this.world.lanes) this.tile(c, land.lane!, { x: l.x - lane.width / 2, y: l.from - 1, w: lane.width, h: l.to - l.from - (street ? street.height : 0) + 2 });
    }
    // Streets end their lanes, and rivers and bridges come on top.
    if (street) for (const s of this.world.streets) this.tile(c, land.street!, { x: s.x, y: s.bottom - street.height, w: s.w, h: street.height });
    for (const d of this.world.districts) this.meadows(c, d);
    this.woods(c, view);
    for (const a of this.actors) {
      if (meets({ x: a.left, y: a.top, w: pw, h: ph }, view)) c.drawImage(this.art.images.get(homes[a.villager.home]!.picture)!, a.left, a.top);
    }
    if (this.light.night) {
      c.globalAlpha = this.light.night;
      this.drawLamps(c, view);
      c.globalAlpha = 1;
    }
  }

  private drawLandmark(s: Site, now: number): void {
    const { ctx, art } = this;
    const l = this.shown(s);
    building(ctx, art, l, s.left, s.top, now);
    boards(ctx, l, s.left, s.top);
    const lights = this.light.night && lightsOf(art, l);
    if (!lights) return;
    ctx.globalAlpha = this.light.night;
    ctx.drawImage(lights, s.left, s.top);
    ctx.globalAlpha = 1;
  }

  private drawLamps(c: Ctx, view: Rect): void {
    const [w = 1, h = 1] = this.art.pack.plot;
    for (const s of this.sites) {
      const lights = lightsOf(this.art, this.shown(s));
      if (lights && meets({ x: s.left, y: s.top, w, h }, view)) c.drawImage(lights, s.left, s.top);
    }
    for (const a of this.actors) {
      if (a.home.lights && meets({ x: a.left, y: a.top, w, h }, view)) c.drawImage(this.art.images.get(a.home.lights)!, a.left, a.top);
    }
  }

  /** Repeats a picture over r, always lined up with the map. */
  private tile(c: Ctx, file: string, r: Rect): void {
    const img = this.art.images.get(file)!;
    c.save();
    c.beginPath();
    c.rect(r.x, r.y, r.w, r.h);
    c.clip();
    const y0 = file === this.art.pack.land.ground ? Math.floor(r.y / img.height) * img.height : r.y;
    for (let y = y0; y < r.y + r.h; y += img.height) {
      for (let x = Math.floor(r.x / img.width) * img.width; x < r.x + r.w; x += img.width) {
        c.drawImage(img, file === this.art.pack.land.lane ? r.x : x, y);
        if (file === this.art.pack.land.lane) break;
      }
    }
    c.restore();
  }

  /** Trees on the plots nobody lives on yet. */
  private meadows(c: Ctx, d: District): void {
    const [pw = 1, ph = 1] = this.art.pack.plot;
    const taken = new Set(d.village.villagers.map((v) => v.plot));
    for (let plot = 0; plot < d.cols * d.rows; plot++) {
      if (taken.has(plot)) continue;
      const { col, row } = place(plot);
      for (let i = 0; i < 3; i++) {
        const x = d.lots + (col + 0.2 + 0.3 * i) * pw;
        if (chance(plot + 91, i) < 0.6) this.treeAt(Math.round(x), Math.round(d.y + (row + 0.45 + 0.3 * chance(plot, i)) * ph), plot * 5 + i, null, c).draw();
      }
    }
  }

  /** Woods around the districts, as far as anyone looks. */
  private woods(c: Ctx, view: Rect): void {
    const keepOut = this.world.districts.map((d) => ({ x: d.x - 12, y: d.y - 40, w: d.w + 24, h: d.h + 74 }))
      .concat(this.world.rivers.map((r) => ({ x: r.x - 26, y: -1e6, w: r.w + 52, h: 2e6 })))
      .concat(this.sites.map((s) => ({ x: s.left - 12, y: s.top - 40, w: this.art.pack.plot[0]! + 24, h: this.art.pack.plot[1]! + 74 })));
    const W = 34;
    const H = 30;
    for (let j = Math.floor(view.y / H) - 1; j * H < view.y + view.h + 40; j++) {
      for (let i = Math.floor(view.x / W) - 1; i * W < view.x + view.w + W; i++) {
        if (chance(i, j) > 0.55) continue;
        const x = i * W + Math.floor(chance(j, i) * 14);
        const y = j * H + Math.floor(chance(i + 7, j) * 12);
        const trunk = { x: x - 12, y: y - 4, w: 24, h: 5 };
        if (!keepOut.some((k) => meets(k, trunk))) this.treeAt(x, y, i * 13 + j, null, c).draw();
      }
    }
  }

  private treeAt(x: number, y: number, seed: number, now: number | null, c = this.ctx): { base: number; draw: () => void } {
    const kinds = this.art.pack.land.trees || [];
    const t = kinds[Math.floor(chance(seed, 3) * kinds.length)];
    const later = now === null ? null : now + Math.floor(chance(seed, 5) * 5000);
    return { base: y, draw: () => { if (t) drawMoving(c, this.art, t, Math.round(x - t.frame[0]! / 2), y - t.frame[1]! + 1, later); } };
  }

  private drawPart(m: Moving, x: number, y: number, now: number | null): void {
    drawMoving(this.ctx, this.art, m, x, y, now);
  }

  private drawRivers(ctx: Ctx, view: Rect, now: number): void {
    const { river, bridge, street } = this.art.pack.land;
    if (!river) return;
    const h = river.frame[1]!;
    for (const r of this.world.rivers) {
      if (!meets({ ...r, x: r.x - 12, w: r.w + 24, y: view.y, h: 1 }, view)) continue;
      for (let y = Math.floor(view.y / h) * h; y < view.y + view.h; y += h) drawMoving(ctx, this.art, river, r.x, y, this.lost ? null : now);
      if (!bridge) continue;
      const img = this.art.images.get(bridge)!;
      const road = street ? this.art.images.get(street)!.height : 0;
      ctx.drawImage(img, Math.round(r.x + (r.w - img.width) / 2), Math.round(this.art.pack.plot[1]! - road / 2 - img.height / 2));
    }
  }

  private drawActor(a: Actor, now: number): void {
    const { ctx, art } = this;
    const { x, y } = this.corner(a);
    const wide = Math.round(a.character.frame[0]! * 0.75);
    ctx.fillStyle = "rgba(20,30,20,.35)";
    ctx.fillRect(Math.round(a.x) - Math.floor(wide / 2), Math.round(a.y) - 1, wide, 2);
    const state = a.villager.state;
    if (state === "heavy") backpack(ctx, this.body(a), a.flip);
    // Nobody works at someone else's door.
    drawFrame(ctx, art, a.character, a.walking ? "walk" : a.out && state === "busy" ? "idle" : state, now - a.since, x, y, a.flip);
    if (a.item) item(ctx, Math.round(a.x) + (a.flip ? -12 : 12), Math.round(a.y) - 13, a.item, a.count);
  }

  private body(a: Actor): Body {
    return { x: Math.round(a.x), feet: Math.round(a.y), top: this.corner(a).y, width: a.character.frame[0]!, height: a.character.frame[1]! };
  }

  private corner(a: Actor): { x: number; y: number } {
    return { x: Math.round(a.x) - a.character.anchor[0]!, y: Math.round(a.y) - a.character.anchor[1]! };
  }

  private fog(r: Rect, now: number): void {
    const { ctx } = this;
    ctx.save();
    ctx.beginPath();
    ctx.rect(r.x, r.y, r.w, r.h);
    ctx.clip();
    ctx.fillStyle = "rgba(150,156,172,.72)";
    ctx.fillRect(r.x, r.y, r.w, r.h);
    ctx.fillStyle = "rgba(225,228,236,.35)";
    for (let i = 0; i * 30 < r.h; i++) {
      for (let n = 0; n * 376 < r.w + 376; n++) {
        const x = Math.round(r.x - 120 + n * 376 + ((now / 250 + i * 67) % 376) - 256);
        ctx.fillRect(x, r.y + 14 + i * 30, 120, 9);
        ctx.fillRect(x + 14, r.y + 9 + i * 30, 80, 19);
      }
    }
    ctx.restore();
  }

  /** Everyone and everything in trouble, on the screen or not. */
  troubles(): Trouble[] {
    const buildings: Trouble[] = [];
    for (const s of this.sites) {
      const mark = markOf(this.shown(s));
      if (mark && (mark === "down" || !this.foggy(s.district))) buildings.push({ id: s.landmark.id, state: mark, box: { x: s.left + 18, y: s.top + 4, w: 62, h: 68 } });
    }
    return buildings.concat(this.actors.filter((a) => (isProblem(a.villager.state) || a.needed) && !this.foggy(a.district)).map((a): Trouble => {
      const b = this.body(a);
      return { id: a.villager.id, state: isProblem(a.villager.state) ? a.villager.state : "down", box: { x: b.x - 12, y: b.top - 26, w: 24, h: b.feet - b.top + 28 } };
    }));
  }

  /** The villager nearest to a point on the map, with a finger-sized margin. */
  hit(px: number, py: number, reach: number): Villager | null {
    let best: Villager | null = null;
    let bestD = Infinity;
    for (const a of this.actors) {
      const { x, y } = this.corner(a);
      const dx = px - (x + a.character.frame[0]! / 2);
      const dy = py - (y + a.character.frame[1]! / 2);
      const d = Math.sqrt(dx * dx + dy * dy);
      if (d < bestD && d < Math.max(reach, a.character.frame[0]! * 0.7)) {
        best = a.villager;
        bestD = d;
      }
    }
    return best;
  }

  /** The landmark at a point on the map. */
  landmarkAt(x: number, y: number): Landmark | null {
    const s = this.sites.find((t) => meets({ x, y, w: 0.01, h: 0.01 }, { x: t.left, y: t.top + 4, w: 80, h: 70 }));
    return s ? this.shown(s) : null;
  }

  /** Where someone's feet are on the map. */
  feet(id: string): { x: number; y: number } | null {
    const s = this.sites.find((t) => t.landmark.id === id);
    if (s) return { x: s.left + 34, y: s.top + 72 };
    const a = this.actors.find((b) => b.villager.id === id);
    return a ? { x: Math.round(a.x), y: Math.round(a.y) } : null;
  }
}
