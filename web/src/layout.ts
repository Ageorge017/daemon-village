import type { Landmark, Pack, Village } from "./api";

// Turns plot numbers into places on one map. All sizes are in village pixels.

export interface Rect { x: number; y: number; w: number; h: number }

/** The land of one system. Landmarks have a column of their own beside the villagers. */
export interface District extends Rect {
  village: Village;
  /** Where the villagers' plots begin. */
  lots: number;
  cols: number;
  rows: number;
}

/** A landmark and the top left corner of its place. */
export interface Site {
  landmark: Landmark;
  /** The district it belongs to. It may stand on the land of another one. */
  district: District;
  left: number;
  top: number;
}

/** The lower edge of a street, which is where homes begin below it. */
export interface Street { x: number; w: number; bottom: number }

/** Joins two streets that lie below each other. */
export interface Lane { x: number; from: number; to: number }

export interface World {
  districts: District[];
  sites: Site[];
  /** The first street runs through everything, over the bridges. */
  streets: Street[];
  lanes: Lane[];
  /** Everything worth looking at, with a margin for signs and the banner. */
  bounds: Rect;
  rivers: Rect[];
}

const HEADER = 36; // room for the name sign, and for signs over the first row
const MARGIN = 20;
const FOOT = 14; // the banner
const SHORE = 20;
const WIDEST = 2.2; // columns for each row

/**
 * A district grows by a whole column or row at a time, to the right and down.
 * A plot's place depends only on its number, so nobody moves when it grows.
 */
export function shape(plots: number): { cols: number; rows: number } {
  let cols = 1;
  let rows = 1;
  while (cols * rows < plots) {
    if ((cols + 1) / rows <= WIDEST) cols++;
    else rows++;
  }
  return { cols, rows };
}

export function place(plot: number): { col: number; row: number } {
  let cols = 1;
  let rows = 1;
  while (cols * rows <= plot) {
    const before = cols * rows;
    if ((cols + 1) / rows <= WIDEST) {
      if (plot < before + rows) return { col: cols, row: plot - before };
      cols++;
    } else {
      if (plot < before + cols) return { col: plot - before, row: rows };
      rows++;
    }
  }
  return { col: 0, row: 0 };
}

/** The columns with a lane along their left side. */
export function laneColumns(d: District): number[] {
  const all: number[] = [];
  for (let col = d.cols > 2 ? 2 : 1; col < d.cols; col += 3) all.push(col);
  return all;
}

export function lay(villages: Village[], pack: Pack): World {
  const [pw = 1, ph = 1] = pack.plot;
  const water = pack.land.river ? pack.land.river.frame[0]! : 0;
  const districts: District[] = [];
  const rivers: Rect[] = [];
  const sites: Site[] = [];
  let x = 0;
  let deepest = 0;

  // Who stands in the column on each side, by district. Landmarks from across
  // the river take the places that are left.
  interface Guest { landmark: Landmark; owner: number; slot: number }
  const columns = villages.map((v, owner) => {
    const own = (side: string): Guest[] => v.landmarks.filter((l) => l.side === side && l.bank !== "far")
      .map((l) => ({ landmark: l, owner, slot: l.slot }));
    return { left: own("left"), right: own("right"), farLeft: [] as Guest[], farRight: [] as Guest[] };
  });
  villages.forEach((v, owner) => {
    for (const landmark of v.landmarks) {
      if (landmark.bank !== "far") continue;
      const left = landmark.side === "left";
      const over = columns[left ? owner - 1 : owner + 1];
      const shore = over ? (left ? over.right : over.left) : left ? columns[owner]!.farLeft : columns[owner]!.farRight;
      let slot = landmark.slot;
      while (shore.some((g) => g.slot === slot)) slot++;
      shore.push({ landmark, owner, slot });
    }
  });
  const river = (): void => {
    rivers.push({ x: x + SHORE, y: 0, w: water, h: 0 });
    x += SHORE * 2 + water;
  };
  const stand = (guests: Guest[], left: number): void => {
    for (const g of guests) {
      sites.push({ landmark: g.landmark, district: { village: villages[g.owner]! } as District, left, top: (g.slot - 1) * ph });
      deepest = Math.max(deepest, g.slot * ph);
    }
  };

  const far: { x: number; guests: Guest[] }[] = [];
  const beyond = (guests: Guest[]): void => {
    stand(guests, x);
    far.push({ x, guests });
    x += pw;
  };
  villages.forEach((village, i) => {
    const c = columns[i]!;
    if (districts.length) river();
    if (c.farLeft.length) {
      beyond(c.farLeft);
      river();
    }
    const { cols, rows } = shape(Math.max(1, ...village.villagers.map((v) => v.plot + 1)));
    const lots = x + (c.left.length ? pw : 0);
    const w = lots - x + cols * pw + (c.right.length ? pw : 0);
    const h = Math.max(rows, ...c.left.concat(c.right).map((g) => g.slot)) * ph;
    stand(c.left, x);
    stand(c.right, x + w - pw);
    districts.push({ village, cols, rows, x, y: 0, w, h, lots });
    x += w;
    deepest = Math.max(deepest, h);
    if (c.farRight.length) {
      river();
      beyond(c.farRight);
    }
  });
  for (const s of sites) s.district = districts.find((d) => d.village === s.district.village)!;

  const streets: Street[] = [{ x: 0, w: x, bottom: ph }];
  const lanes: Lane[] = [];
  /** Landmarks can stand further down than any street, so they get a piece of their own. */
  const reach = (left: number, lane: number, from: number, slots: number[]): void => {
    for (const slot of slots.filter((s) => s > from).sort((a, b) => a - b)) {
      streets.push({ x: left, w: pw, bottom: slot * ph });
      lanes.push({ x: lane, from: from * ph, to: slot * ph });
      from = slot;
    }
  };
  for (const d of districts) {
    for (let r = 1; r < d.rows; r++) {
      streets.push({ x: d.x, w: d.w, bottom: (r + 1) * ph });
      for (const col of laneColumns(d)) lanes.push({ x: d.lots + col * pw, from: r * ph, to: (r + 1) * ph });
    }
    const slots = (left: number) => sites.filter((s) => s.left === left).map((s) => s.top / ph + 1);
    if (d.lots > d.x) reach(d.x, d.lots, d.rows, slots(d.x));
    const end = d.lots + d.cols * pw;
    if (end < d.x + d.w) reach(end, end, d.rows, slots(end));
  }
  for (const f of far) reach(f.x, f.x + pw - 6, 1, f.guests.map((g) => g.slot));

  return {
    districts, sites, streets, lanes, rivers,
    bounds: { x: -MARGIN, y: -HEADER, w: x + 2 * MARGIN, h: HEADER + deepest + FOOT },
  };
}

export const meets = (a: Rect, b: Rect): boolean =>
  a.x < b.x + b.w && b.x < a.x + a.w && a.y < b.y + b.h && b.y < a.y + a.h;

export const grow = (r: Rect, by: number): Rect => ({ x: r.x - by, y: r.y - by, w: r.w + 2 * by, h: r.h + 2 * by });

/** The smallest rectangle around them all. */
export function around(rects: Rect[]): Rect {
  const x = Math.min(...rects.map((r) => r.x));
  const y = Math.min(...rects.map((r) => r.y));
  return { x, y, w: Math.max(...rects.map((r) => r.x + r.w)) - x, h: Math.max(...rects.map((r) => r.y + r.h)) - y };
}

/** The same "random" number from 0 to 1 every time, on every screen. */
export function chance(a: number, b: number): number {
  let h = Math.imul(a | 0, 374761393) ^ Math.imul(b | 0, 668265263);
  h = Math.imul(h ^ (h >>> 13), 1274126177);
  return ((h ^ (h >>> 16)) >>> 0) / 4294967296;
}
