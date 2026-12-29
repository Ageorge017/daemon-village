import type { State } from "./api";

/** What a warning sign can say. */
export type Mark = State | "down" | "full";

// Marks the engine draws itself, so that no asset pack can leave them out.
// They follow the character's size.

export interface Body {
  /** The middle, and the ground line. */
  x: number;
  feet: number;
  /** The top of the frame. */
  top: number;
  width: number;
  height: number;
}

type Ctx = CanvasRenderingContext2D;

/** A big sign over a problem. */
export function sign(ctx: Ctx, b: Body, state: Mark, now: number): void {
  const x = b.x - 11;
  const y = b.top - 25;
  board(ctx, x, y, state, now);
  ctx.fillRect(x + 9, y + 22, 4, 3);
}

/** An hourglass over someone who waits for another. Amber and steady: the trouble is elsewhere. */
export function hourglass(ctx: Ctx, b: Body, now: number): void {
  const x = b.x - 11;
  const y = b.top - 25;
  ctx.fillStyle = "#000";
  ctx.fillRect(x - 1, y - 1, 24, 24);
  ctx.fillRect(x + 8, y + 22, 6, 4);
  ctx.fillStyle = "#ffb020";
  ctx.fillRect(x, y, 22, 22);
  ctx.fillRect(x + 9, y + 22, 4, 3);
  ctx.fillStyle = "#302010";
  ctx.fillRect(x + 4, y + 2, 14, 3);
  ctx.fillRect(x + 4, y + 17, 14, 3);
  for (let i = 0; i < 6; i++) {
    ctx.fillRect(x + 5 + i, y + 5 + i, 12 - 2 * i, 1);
    ctx.fillRect(x + 5 + i, y + 16 - i, 12 - 2 * i, 1);
  }
  // The sand runs from the upper half into the lower.
  const run = Math.floor(now / 1000) % 4;
  ctx.fillStyle = "#fff0c0";
  for (let i = run; i < 4; i++) ctx.fillRect(x + 7 + i, y + 6 + i, 8 - 2 * i, 1);
  for (let i = 0; i <= run; i++) ctx.fillRect(x + 7 + i, y + 15 - i, 8 - 2 * i, 1);
}

/** The sign's face. It blinks between two bright looks and never disappears. Leaves its paper colour set. */
export function board(ctx: Ctx, x: number, y: number, state: Mark, now: number): void {
  const alt = Math.floor(now / 500) % 2 === 0;
  const paper = alt ? "#fff" : "#e02028";
  ctx.fillStyle = "#000";
  ctx.fillRect(x - 1, y - 1, 24, 24);
  ctx.fillStyle = paper;
  ctx.fillRect(x, y, 22, 22);
  ctx.fillStyle = alt ? "#e02028" : "#fff";
  if (state === "sick") { // a medical cross
    ctx.fillRect(x + 8, y + 3, 6, 16);
    ctx.fillRect(x + 3, y + 8, 16, 6);
  } else if (state === "dizzy") { // a turning ring with a gap
    const gap = Math.floor(now / 250) % 4;
    if (gap !== 0) ctx.fillRect(x + 5, y + 3, 12, 4);
    if (gap !== 1) ctx.fillRect(x + 15, y + 5, 4, 12);
    if (gap !== 2) ctx.fillRect(x + 5, y + 15, 12, 4);
    if (gap !== 3) ctx.fillRect(x + 3, y + 5, 4, 12);
  } else if (state === "full") { // stacked to the top
    for (let i = 0; i < 3; i++) ctx.fillRect(x + 4, y + 3 + i * 6, 14, 4);
  } else {
    for (let i = 0; i < 14; i++) {
      ctx.fillRect(x + 3 + i, y + 4 + i, 3, 1);
      ctx.fillRect(x + 16 - i, y + 4 + i, 3, 1);
    }
  }
  ctx.fillStyle = paper;
}

/** A wooden board on two posts with the name of a system. */
export function nameSign(ctx: Ctx, x: number, y: number, name: string): number {
  ctx.font = "8px 'Daemon Village', monospace";
  const w = Math.max(24, Math.ceil(ctx.measureText(name).width) + 9);
  ctx.fillStyle = "#302438";
  ctx.fillRect(x + 4, y + 14, 4, 13);
  ctx.fillRect(x + w - 8, y + 14, 4, 13);
  ctx.fillRect(x, y, w, 16);
  ctx.fillStyle = "#c09060";
  ctx.fillRect(x + 5, y + 16, 2, 10);
  ctx.fillRect(x + w - 7, y + 16, 2, 10);
  ctx.fillStyle = "#986840";
  ctx.fillRect(x + 1, y + 1, w - 2, 14);
  ctx.fillStyle = "#c09060";
  ctx.fillRect(x + 1, y + 1, w - 2, 1);
  ctx.fillStyle = "#fff8e0";
  ctx.fillText(name, x + 5, y + 11);
  return w;
}

export const CURSE = { w: 26, h: 30 };

/** A crooked purple signpost: the program has unguarded power over Docker. Never red on white, which means trouble. */
export function cursedSign(ctx: Ctx, x: number, y: number, now: number): void {
  const box = (color: string, bx: number, by: number, w: number, h: number) => {
    ctx.fillStyle = color;
    ctx.fillRect(x + bx, y + by, w, h);
  };
  // A leaning post, then a tilted board made of three steps.
  for (let i = 0; i < 5; i++) box("#1c1028", 11 + (i >> 1), 14 + i * 3, 5, 4);
  for (let i = 0; i < 5; i++) box("#584070", 12 + (i >> 1), 14 + i * 3, 3, 3);
  for (let i = 0; i < 3; i++) box("#1c1028", i * 8, 2 - i + 1, 10, 17);
  for (let i = 0; i < 3; i++) {
    box("#7038a0", i * 8 + 1, 4 - i, 8, 15);
    box("#a868d8", i * 8 + 1, 4 - i, 8, 1);
  }
  // A skull whose eyes glow in turn.
  box("#f0e8d0", 8, 5, 10, 7);
  box("#f0e8d0", 10, 12, 6, 3);
  box("#1c1028", 12, 13, 1, 2);
  box("#1c1028", 14, 13, 1, 2);
  const glow = Math.floor(now / 1000) % 2 === 0;
  box(glow ? "#50e070" : "#1c1028", 9, 7, 3, 3);
  box(glow ? "#50e070" : "#1c1028", 14, 7, 3, 3);
}

/** A tag beside the head: "!" for an update, "?" for no information. */
export function badge(ctx: Ctx, b: Body, mark: "!" | "?"): void {
  const x = b.x + Math.floor(b.width / 2);
  const y = b.top;
  ctx.fillStyle = "#181028";
  ctx.fillRect(x, y, 9, 11);
  ctx.fillStyle = mark === "!" ? "#2060f0" : "#d0d4e0";
  ctx.fillRect(x + 1, y + 1, 7, 9);
  ctx.fillStyle = mark === "!" ? "#fff" : "#181028";
  const rows = mark === "!"
    ? ["..##.", "..##.", "..##.", "..##.", ".....", "..##.", "..##."]
    : [".###.", "#...#", "...#.", "..#..", "..#..", ".....", "..#.."];
  rows.forEach((row, j) => {
    for (let i = 0; i < row.length; i++) if (row[i] === "#") ctx.fillRect(x + 2 + i, y + 2 + j, 1, 1);
  });
}

/** An overloaded backpack, taller than its owner. */
export function backpack(ctx: Ctx, b: Body, flip: boolean): void {
  const w = Math.round(b.width * 0.72);
  const h = Math.round(b.height * 0.85);
  const roll = Math.round(h * 0.3);
  const left = flip ? b.x + 1 : b.x - 1 - w;
  const top = b.feet - 2 - h;
  const box = (color: string, x: number, y: number, bw: number, bh: number) => {
    ctx.fillStyle = color;
    ctx.fillRect(left + x, top + y, bw, bh);
  };
  // Bedroll on top, wider than the pack.
  box("#241c30", -1, -roll - 1, w + 2, roll + 2);
  box("#58a0d8", 0, -roll, w, roll);
  box("#88c8f0", 0, -roll, w, 1);
  box("#d8f0f8", 2, -roll, 1, roll);
  box("#d8f0f8", w - 3, -roll, 1, roll);
  // Rounded pack with a flap and pocket.
  box("#241c30", 1, 0, w - 2, h + 2);
  box("#241c30", 0, 2, w, h - 2);
  box("#e07828", 1, 2, w - 2, h - 2);
  box("#e07828", 2, 1, w - 4, h);
  const flap = Math.round(h * 0.3);
  box("#f8a850", 2, 1, w - 4, flap);
  box("#a04818", 1, flap + 1, w - 2, 1);
  const pocket = Math.round(w * 0.5);
  box("#a04818", Math.round(w * 0.25), Math.round(h * 0.55), pocket, Math.round(h * 0.33));
  box("#f8a850", Math.round(w * 0.25) + 1, Math.round(h * 0.55) + 1, pocket - 2, 2);
}

/** Two Zs drifting up from a sleeper. */
export function snore(ctx: Ctx, b: Body, now: number): void {
  for (let i = 0; i < 2; i++) {
    const rise = (now / 200 + i * 7) % 14;
    const x = b.x - 4 + Math.floor(rise / 3);
    const y = Math.round(b.top - 8 - rise);
    ctx.fillStyle = "#241c30";
    ctx.fillRect(x - 1, y - 1, 8, 8);
    ctx.fillStyle = "#fff";
    ctx.fillRect(x, y, 6, 1);
    ctx.fillRect(x, y + 5, 6, 1);
    for (let d = 1; d < 5; d++) ctx.fillRect(x + 5 - d, y + d, 1, 1);
  }
}
