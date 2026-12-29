import type { World } from "./layout";

export interface Point { x: number; y: number }

const FEET = 5; // how far above a street's lower edge people walk

interface Way { x1: number; x2: number; y: number }

/** Finds the way along streets, lanes and bridges. */
export class Roads {
  private streets: Way[];
  private lanes: { x: number; y1: number; y2: number }[];

  constructor(world: World) {
    this.streets = world.streets.map((s) => ({ x1: s.x, x2: s.x + s.w, y: s.bottom - FEET }));
    this.lanes = world.lanes.map((l) => ({ x: l.x, y1: l.from - FEET, y2: l.to - FEET }));
  }

  /** The nearest end of the first street, which is as far as anyone can go. */
  out(from: Point): Point {
    const s = this.streets[0]!;
    return { x: from.x - s.x1 < s.x2 - from.x ? s.x1 + 4 : s.x2 - 4, y: s.y };
  }

  /** The corners between two places, and the second place itself. */
  way(from: Point, to: Point): Point[] {
    const a = this.enter(from);
    const b = this.enter(to);
    // Points on the roads: both ends of each lane, then the two ends of the way.
    const spots: Point[] = [];
    for (const l of this.lanes) spots.push({ x: l.x, y: l.y1 }, { x: l.x, y: l.y2 });
    spots.push(a, b);
    const start = spots.length - 2;
    const end = start + 1;
    const far = spots.map(() => Infinity);
    const via = spots.map(() => -1);
    const done = spots.map(() => false);
    far[start] = 0;
    for (;;) {
      let at = -1;
      for (let i = 0; i < spots.length; i++) if (!done[i] && far[i]! < Infinity && (at < 0 || far[i]! < far[at]!)) at = i;
      if (at < 0 || at === end) break;
      done[at] = true;
      for (let i = 0; i < spots.length; i++) {
        if (done[i] || !this.joined(spots[at]!, spots[i]!)) continue;
        const d = far[at]! + Math.abs(spots[at]!.x - spots[i]!.x) + Math.abs(spots[at]!.y - spots[i]!.y);
        if (d < far[i]!) {
          far[i] = d;
          via[i] = at;
        }
      }
    }
    const out: Point[] = [to];
    if (far[end] === Infinity) return out; // no road leads there
    for (let i = end; i >= 0; i = via[i]!) out.unshift(spots[i]!);
    return out;
  }

  /** Where someone gets onto the road: where they are, or straight down. */
  private enter(p: Point): Point {
    if (this.lanes.some((l) => Math.abs(l.x - p.x) < 1 && p.y >= l.y1 && p.y <= l.y2)) return p;
    let best = this.streets[0]!;
    let bestD = Infinity;
    for (const s of this.streets) {
      if (p.x < s.x1 || p.x > s.x2) continue;
      const d = Math.abs(s.y - p.y);
      if (d < bestD) {
        best = s;
        bestD = d;
      }
    }
    return { x: Math.max(best.x1, Math.min(best.x2, p.x)), y: best.y };
  }

  private joined(a: Point, b: Point): boolean {
    if (a.y === b.y) return this.streets.some((s) => s.y === a.y && Math.min(a.x, b.x) >= s.x1 && Math.max(a.x, b.x) <= s.x2);
    return Math.abs(a.x - b.x) < 1 && this.lanes.some((l) => Math.abs(l.x - a.x) < 1 && Math.min(a.y, b.y) >= l.y1 && Math.max(a.y, b.y) <= l.y2);
  }
}

/** How far it is along a way. */
export function length(from: Point, way: Point[]): number {
  let sum = 0;
  for (const p of way) {
    sum += Math.sqrt((p.x - from.x) * (p.x - from.x) + (p.y - from.y) * (p.y - from.y));
    from = p;
  }
  return sum;
}
