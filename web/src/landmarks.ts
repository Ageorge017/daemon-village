import type { Landmark, LandmarkArt } from "./api";
import { board, type Mark } from "./markers";
import { cut, type Art } from "./sprites";

// The pack draws the buildings. Lamps, boards and signs are drawn here, so
// that no pack can hide a problem.

type Ctx = CanvasRenderingContext2D;

const MIDDLE = 34; // of a building
const LAMP = 66;
const FEET = 70;
const BLINK_MS = 500;

export const isLandmark = (x: { id: string }): x is Landmark => "art" in x;

/** What a sign over it says, or null if no sign is needed. */
export function markOf(l: Landmark): Mark | null {
  return l.level !== "critical" ? null : l.type === "host" ? "down" : "full";
}

/** A landmark as it looks when this page has lost the server. */
export function withoutNews(l: Landmark, alarm: boolean): Landmark {
  return {
    ...l, condition: "lost", level: alarm && l.type === "host" ? "critical" : "unknown",
    reason: "This page cannot reach Daemon Village", hint: "", cpuPercent: null, memoryPercent: null, uptimeSeconds: null,
  };
}

export const isLit = (l: Landmark): boolean => l.condition === "up" || l.condition === "in use";

const artOf = (art: Art, l: Landmark): LandmarkArt | undefined => (art.pack.landmarks || {})[l.art];

export const lightsOf = (art: Art, l: Landmark): HTMLImageElement | undefined => {
  const a = isLit(l) ? artOf(art, l) : undefined;
  return a && a.lights ? art.images.get(a.lights) : undefined;
};

/** The building with its top left corner at x, y. */
export function building(ctx: Ctx, art: Art, l: Landmark, x: number, y: number, now: number): void {
  const a = artOf(art, l);
  const box = (color: string, bx: number, by: number, w: number, h: number) => {
    ctx.fillStyle = color;
    ctx.fillRect(x + bx, y + by, w, h);
  };
  if (a) {
    // A down host is "critical", and one without news stays dark.
    const wanted = !isLit(l) && l.level !== "critical" ? "unknown" : l.level === "high" ? "warning" : l.level;
    const s = a.states[wanted] || a.states.normal!;
    cut(ctx, art, { sheet: a.sheet, frame: art.pack.plot }, s.frames[Math.floor((now / 1000) * s.fps) % s.frames.length]!, x, y);
  } else { // a plain building, for packs without landmarks
    box("#302438", 6, 24, 56, 46);
    box("#c8bca0", 7, 34, 54, 35);
    box("#607890", 7, 25, 54, 9);
    box("#302438", 27, 50, 14, 20);
    for (const w of [12, 46]) box(isLit(l) ? "#f8d850" : "#282840", w, 42, 10, 12);
  }
  if (l.condition !== "in use" || l.percent === null) return;
  const full = Math.max(0, Math.min(1, l.percent / 100));
  if (a && a.fill) {
    const img = art.images.get(a.fill.sheet)!;
    const steps = (img.width / a.fill.frame[0]!) * (img.height / a.fill.frame[1]!);
    cut(ctx, art, a.fill, Math.round(full * (steps - 1)), x + a.fill.at[0]!, y + a.fill.at[1]!);
  } else {
    box("#302438", 10, 60, 48, 8);
    box("#c09060", 11, 61, Math.round(46 * full), 6);
  }
}

/** Boards over a storage that is not there. They belong to the building, so night falls on them. */
export function boards(ctx: Ctx, l: Landmark, x: number, y: number): void {
  if (l.condition !== "boarded") return;
  for (const [top, lean] of [[38, 1], [48, -1], [58, 1]] as const) {
    for (const [color, grow] of [["#302438", 1], ["#c09060", 0]] as const) {
      ctx.fillStyle = color;
      for (let i = 0; i < 7; i++) ctx.fillRect(x + 6 + i * 8 - grow, y + top + (lean * (i - 3)) - grow, 8 + 2 * grow, 6 + 2 * grow);
    }
  }
}

/** The lamp and the sign: always at full brightness, and above fog. */
export function signals(ctx: Ctx, l: Landmark, x: number, y: number, now: number): void {
  const box = (color: string, bx: number, by: number, w: number, h: number) => {
    ctx.fillStyle = color;
    ctx.fillRect(x + bx, y + by, w, h);
  };
  const on = Math.floor(now / BLINK_MS) % 2 === 0;
  const color = l.level === "critical" ? (on ? "#ff3038" : "#601018")
    : l.level === "high" ? "#ff3038"
    : l.level === "warning" ? "#ffb020"
    : isLit(l) ? (l.type === "host" ? "#fff0a0" : "#70e080")
    : "#383448";
  box("#302438", LAMP + 4, FEET - 20, 4, 21);
  box("#302438", LAMP, FEET - 34, 12, 15);
  box(color, LAMP + 1, FEET - 32, 10, 11);
  if (l.level !== "unknown") box("#fff", LAMP + 2, FEET - 31, 3, 3);
  const mark = markOf(l);
  if (mark) board(ctx, x + MIDDLE - 11, y + 8, mark, now);
  else if (l.condition === "boarded" || (l.condition === "lost" && l.type === "storage")) unknownSign(ctx, x + MIDDLE - 11, y + 8);
}

/** As large as a warning sign, but calm and grey. */
function unknownSign(ctx: Ctx, x: number, y: number): void {
  ctx.fillStyle = "#181028";
  ctx.fillRect(x - 1, y - 1, 24, 24);
  ctx.fillStyle = "#d0d4e0";
  ctx.fillRect(x, y, 22, 22);
  ctx.fillStyle = "#181028";
  [".####.", "##..##", "....##", "...##.", "..##..", "......", "..##.."].forEach((row, j) => {
    for (let i = 0; i < row.length; i++) if (row[i] === "#") ctx.fillRect(x + 4 + i * 2 + 1, y + 4 + j * 2, 2, 2);
  });
}
