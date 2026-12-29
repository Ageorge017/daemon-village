import type { Errand, ErrandStep } from "./api";
import type { Body } from "./markers";
import { length, type Point, type Roads } from "./roads";

const WALK = 34; // village pixels per second
const RUN = 62;
const LONGEST = 45; // seconds on the road, or everyone hurries
const AT_ONCE = 3;
const WAITING = 20;
const NEWS_MS = 30_000; // older ones were missed, not new
const TOO_LATE_MS = 5 * 60_000;
const VISIT = 0; // not the ID of any errand
const ASIDE = 17; // how far they stand from each other

/** Someone who can take part. The scene draws them and moves them at home. */
export interface Performer {
  x: number;
  y: number;
  /** The top left corner of their plot. */
  left: number;
  top: number;
  flip: boolean;
  walking: boolean;
  /** Well, awake and in sight. */
  ready: boolean;
  /** On an errand, or on the way home from one. */
  out: boolean;
  hidden: boolean;
  /** In their hands. */
  item: string;
  count: number;
  /** What their speech bubble shows. */
  bubble: string;
  way: Point[];
  speed: number;
}

interface Run {
  errand: Errand;
  cast: { [id: string]: Performer };
  step: number;
  begun: boolean;
  until: number;
  haste: number;
}

/** Lets villagers act out what the server reports. */
export class Errands {
  roads: Roads | null = null;
  /** Things that were dropped. */
  fallen: { x: number; y: number; item: string; until: number }[] = [];
  private known: number | null = null;
  private queue: { errand: Errand; at: number }[] = [];
  private runs: Run[] = [];
  private last = 0;

  constructor(private find: (id: string) => Performer | null, private door: (id: string) => Point | null) {}

  newcomer(): Performer {
    return { x: 0, y: 0, left: 0, top: 0, flip: false, walking: false, ready: true, out: false, hidden: false, item: "", count: 1, bubble: "", way: [], speed: WALK };
  }

  /** Queues what is new. A page that has just opened does not replay the past. */
  hear(errands: Errand[], now: number): void {
    const newest = Math.max(0, ...errands.map((e) => e.id));
    if (this.known !== null) {
      for (const e of errands) if (e.id > this.known && e.ageMs < NEWS_MS) this.queue.push({ errand: e, at: now - e.ageMs });
      this.queue = this.queue.slice(-WAITING);
    }
    this.known = Math.max(this.known || 0, newest);
  }

  /** A friendly call without any news in it. It gives way to every real errand. */
  visit(who: string, to: string): void {
    if (this.runs.length || this.queue.length) return;
    const step = (what: string, seconds: number): ErrandStep => ({ do: what, who, to, item: "", seconds });
    this.begin({ id: VISIT, atMs: 0, ageMs: 0, count: 1, trouble: false, steps: [step("walk", 0), step("wait", 4)] });
  }

  /** Sends everyone home at once. */
  stop(): void {
    for (const run of this.runs) for (const id in run.cast) this.release(run.cast[id]!);
    this.runs = [];
    this.queue = [];
    this.fallen = [];
  }

  tick(now: number): void {
    // After a pause, such as in a hidden tab, nobody goes on where they were.
    if (now - this.last > 5000 && this.last) this.stop();
    this.last = now;
    this.fallen = this.fallen.filter((f) => now < f.until);
    this.queue = this.queue.filter((q) => now - q.at < TOO_LATE_MS);
    if (this.queue.length) {
      this.runs = this.runs.filter((r) => {
        if (r.errand.id === VISIT) for (const id in r.cast) this.release(r.cast[id]!);
        return r.errand.id !== VISIT;
      });
    }
    this.queue = this.queue.filter((q) => this.runs.length >= AT_ONCE || !this.begin(q.errand));
    this.runs = this.runs.filter((r) => this.go(r, now));
  }

  /** Moves someone who is out. Returns true once they are home. */
  move(p: Performer, now: number, dt: number): boolean {
    const on = this.runs.some((r) => Object.keys(r.cast).some((id) => r.cast[id] === p));
    if (!on && !p.ready) {
      // Trouble happens on the spot. They go home when it is over.
      p.walking = false;
      return false;
    }
    let step = p.speed * dt;
    while (step > 0 && p.way.length) {
      const to = p.way[0]!;
      const dx = to.x - p.x;
      const dy = to.y - p.y;
      const left = Math.sqrt(dx * dx + dy * dy);
      if (Math.abs(dx) > 0.5) p.flip = dx < 0;
      if (step < left) {
        p.x += (dx / left) * step;
        p.y += (dy / left) * step;
        step = 0;
      } else {
        p.x = to.x;
        p.y = to.y;
        p.way.shift();
        step -= left;
      }
    }
    p.walking = p.way.length > 0;
    if (on || p.walking) return false;
    p.out = false;
    return true;
  }

  /** Starts an errand if everybody is free. False means it has to wait. */
  private begin(errand: Errand): boolean {
    const cast: Run["cast"] = {};
    for (const s of errand.steps) {
      for (const id of [s.who, s.to]) {
        const p = id && !cast[id] ? this.find(id) : null;
        if (!p) continue;
        if (p.out) return false;
        cast[id] = p;
      }
    }
    const first = errand.steps.length ? cast[errand.steps[0]!.who] : null;
    if (!first) return true;
    for (const id in cast) {
      const p = cast[id]!;
      if (!p.ready) return true; // the quest log has it, and trouble matters more
    }
    const run: Run = { errand, cast, step: 0, begun: false, until: 0, haste: 1 };
    for (const id in cast) {
      const p = cast[id]!;
      Object.assign(p, { out: true, way: [], walking: false, item: "", bubble: "", hidden: false });
    }
    run.haste = Math.max(1, this.effort(run) / LONGEST);
    this.runs.push(run);
    return true;
  }

  /** How many seconds everyone will be on the road. */
  private effort(run: Run): number {
    const at: { [id: string]: Point } = {};
    let sum = 0;
    for (const s of run.errand.steps) {
      if (s.do !== "walk" && s.do !== "run") continue;
      const p = run.cast[s.who];
      if (!p) continue;
      const from = at[s.who] || p;
      const to = this.goal(run, s, p, from, at[s.to]);
      if (!to || !this.roads) continue;
      sum += length(from, this.roads.way(from, to)) / (s.do === "run" ? RUN : WALK);
      at[s.who] = to;
    }
    return sum;
  }

  private goal(run: Run, s: ErrandStep, p: Performer, from: Point, seen?: Point): Point | null {
    if (s.to === "home") return { x: p.left + 40, y: p.top + 70 };
    if (s.to === "away") return this.roads && this.roads.out(from);
    const other = run.cast[s.to];
    if (!other) return this.door(s.to);
    const at = seen || other;
    // On the side they come from, but never off the plot.
    const side = from.x < at.x ? -ASIDE : ASIDE;
    const x = at.x + side;
    return { x: x < other.left + 8 || x > other.left + 72 ? at.x - side : x, y: at.y };
  }

  /** Goes on with an errand. Returns false when it is over. */
  private go(run: Run, now: number): boolean {
    const { steps, count } = run.errand;
    for (const id in run.cast) {
      if (run.cast[id]!.ready) continue;
      for (const other in run.cast) this.release(run.cast[other]!);
      return false;
    }
    for (;;) {
      const s = steps[run.step];
      if (!s) {
        for (const id in run.cast) this.release(run.cast[id]!);
        return false;
      }
      const p = run.cast[s.who];
      if (p && !run.begun) {
        run.begun = true;
        run.until = now + this.start(run, s, p, count, now);
      }
      if (p && (p.way.length || now < run.until)) return true;
      if (p && s.do === "emote") p.bubble = "";
      run.step++;
      run.begun = false;
      // Whoever is no longer needed goes home.
      for (const id in run.cast) {
        if (steps.slice(run.step).some((x) => x.who === id || x.to === id)) continue;
        this.release(run.cast[id]!);
        delete run.cast[id];
      }
    }
  }

  /** Begins a step and returns how long it takes, besides any walking. */
  private start(run: Run, s: ErrandStep, p: Performer, count: number, now: number): number {
    const given = s.seconds * 1000;
    switch (s.do) {
      case "walk":
      case "run": {
        const to = this.goal(run, s, p, p);
        p.speed = (s.do === "run" ? RUN : WALK) * run.haste;
        p.way = to && this.roads ? this.roads.way(p, to) : [];
        return 0;
      }
      case "take":
        p.item = s.item;
        p.count = count;
        return 500;
      case "give": {
        const other = run.cast[s.to];
        if (other) {
          p.flip = other.x < p.x;
          other.flip = !p.flip;
          other.item = p.item;
          other.count = p.count;
        }
        p.item = "";
        return 900;
      }
      case "drop":
        if (p.item) this.fallen.push({ x: Math.round(p.x) + (p.flip ? -12 : 12), y: Math.round(p.y) + 1, item: p.item, until: now + 8000 });
        p.item = "";
        return 700;
      case "emote":
        p.bubble = s.item;
        return given || 3000;
      case "wait": {
        const other = run.cast[s.to];
        if (other) {
          p.flip = other.x < p.x;
          other.flip = !p.flip;
        }
        break;
      }
      case "hide":
        p.hidden = true;
        return 0;
      case "show":
        p.hidden = false;
        return 0;
    }
    return given || 1000;
  }

  /** Lets someone go home by the road. Whoever never left is there at once. */
  private release(p: Performer): void {
    p.item = p.bubble = "";
    p.hidden = false;
    const home = { x: p.left + 40, y: p.top + 70 };
    const near = p.x > p.left && p.x < p.left + 80 && p.y > p.top && p.y < p.top + 74;
    p.speed = WALK * 1.3;
    p.way = near || !this.roads ? [] : this.roads.way(p, home);
  }
}

type Ctx = CanvasRenderingContext2D;

const pictures: { [item: string]: { colors: { [key: string]: string }; rows: string[] } } = {
  order: {
    colors: { k: "#241c30", w: "#f8f4e8", a: "#506090", y: "#f0c040" },
    rows: [".kkkkkkkk.", ".kwwwwwwk.", ".kwaaaawk.", ".kwwwwwwk.", ".kwaaaawk.", ".kwwwwwwk.", ".kwaawyyk.", ".kwwwwyyk.", ".kkkkkkkk."],
  },
  parcel: {
    colors: { k: "#241c30", b: "#c88048", B: "#985830", y: "#f8dca8" },
    rows: ["kkkkkkkkkk", "kbbbyybbBk", "kbbbyybbBk", "kyyyyyyyyk", "kbbbyybbBk", "kbbbyybbBk", "kbbbyybbBk", "kBBByyBBBk", "kkkkkkkkkk"],
  },
  reel: {
    colors: { k: "#241c30", g: "#a8b4c8" },
    rows: ["..kkkkkk..", ".kggggggk.", "kggkggkggk", "kggkggkggk", "kgggkkgggk", "kggkggkggk", "kggkggkggk", ".kggggggk.", "..kkkkkk.."],
  },
  wish: {
    colors: { y: "#e0a020", Y: "#b07010" },
    rows: ["....yy....", "....yy....", "...yyyy...", "yyyyyyyyyy", ".yyyyyyyY.", "..yyyyyY..", "..yyyyyY..", ".yyyYYyyY.", ".yy....yY."],
  },
  nothing: {
    colors: { k: "#506090" },
    rows: ["..........", "...kkkk...", "..k....k..", ".k....k.k.", ".k...k..k.", ".k..k...k.", ".k.k....k.", "..k....k..", "...kkkk..."],
  },
  question: {
    colors: { k: "#304c98" },
    rows: ["...kkkk...", "..kk..kk..", "......kk..", ".....kk...", "....kk....", "....kk....", "..........", "....kk....", "....kk...."],
  },
  hello: {
    colors: { g: "#388048" },
    rows: ["..........", ".g..g.ggg.", ".g..g..g..", ".g..g..g..", ".gggg..g..", ".g..g..g..", ".g..g..g..", ".g..g.ggg.", ".........."],
  },
};

/** Draws a thing around the middle of its lower edge. More than one makes a stack. */
export function item(ctx: Ctx, x: number, y: number, name: string, count: number): void {
  const p = pictures[name];
  if (!p) return;
  for (let n = 0; n < Math.min(count, 3); n++) {
    const left = x - 5 + (n % 2);
    p.rows.forEach((row, j) => {
      for (let i = 0; i < row.length; i++) {
        const color = p.colors[row[i]!];
        if (!color) continue;
        ctx.fillStyle = color;
        ctx.fillRect(left + i, y - n * 7 + j, 1, 1);
      }
    });
  }
}

/** A speech bubble over someone's head. Never red, which means trouble. */
export function errandMark(ctx: Ctx, b: Body, name: string): void {
  const x = b.x - 9;
  const y = b.top - 21;
  ctx.fillStyle = "#241c30";
  ctx.fillRect(x + 1, y, 16, 17);
  ctx.fillRect(x, y + 1, 18, 15);
  ctx.fillRect(x + 7, y + 17, 5, 2);
  ctx.fillStyle = "#fffdf0";
  ctx.fillRect(x + 1, y + 1, 16, 15);
  ctx.fillRect(x + 8, y + 16, 3, 2);
  item(ctx, b.x, y + 4, name, 1);
}
