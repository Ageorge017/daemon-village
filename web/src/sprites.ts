import type { Animation, Character, Moving, Pack, State } from "./api";

export interface Art { pack: Pack; images: Map<string, HTMLImageElement> }

function loadImage(url: string): Promise<HTMLImageElement> {
  return new Promise((resolve, reject) => {
    const img = new Image();
    img.onload = () => resolve(img);
    img.onerror = () => reject(new Error(`could not load ${url}`));
    img.src = url;
  });
}

export async function loadArt(pack: Pack): Promise<Art> {
  const names = Object.keys(pack.characters).map((id) => pack.characters[id]!.sheet);
  const { land } = pack;
  for (const f of [land.ground, land.street, land.lane, land.bridge, land.river && land.river.sheet]) if (f) names.push(f);
  for (const t of land.trees || []) names.push(t.sheet);
  for (const id of Object.keys(pack.homes)) {
    const h = pack.homes[id]!;
    names.push(h.picture);
    if (h.lights) names.push(h.lights);
    for (const s of h.scenery || []) names.push(s.sheet);
  }
  for (const id of Object.keys(pack.landmarks || {})) {
    const l = pack.landmarks![id]!;
    names.push(l.sheet);
    if (l.lights) names.push(l.lights);
    if (l.fill) names.push(l.fill.sheet);
  }
  const images = new Map<string, HTMLImageElement>();
  await Promise.all(Array.from(new Set(names)).map(async (n) => { images.set(n, await loadImage("pack/" + n)); }));
  return { pack, images };
}

// Missing art falls back to the nearest state. The problem marker is drawn by
// the scene, so a pack without "sick" art still shows a sick villager.
/** What to draw: a state, or walking. */
export type Pose = State | "walk";

const fallback: { [pose in Pose]?: State } = { heavy: "busy", dizzy: "fainting" };

function animationFor(c: Character, state: Pose): Animation {
  for (let s: Pose | undefined = state; s; s = fallback[s]) {
    const a = c.animations[s];
    if (a) return a;
  }
  return c.animations.idle!;
}

/** Draws one frame with its top-left corner at x, y. */
export function drawFrame(
  ctx: CanvasRenderingContext2D, art: Art, c: Character,
  state: Pose, elapsedMs: number, x: number, y: number, flip: boolean,
): void {
  const a = animationFor(c, state);
  let i = Math.floor((elapsedMs / 1000) * a.fps);
  i = a.loop === false ? Math.min(i, a.frames.length - 1) : i % a.frames.length;
  const w = c.frame[0]!;
  ctx.save();
  ctx.translate(flip ? x + w : x, y);
  if (flip) ctx.scale(-1, 1);
  cut(ctx, art, c, a.frames[i]!, 0, 0);
  ctx.restore();
}

/** Copies frame n of a sheet to x, y. */
export function cut(ctx: CanvasRenderingContext2D, art: Art, from: { sheet: string; frame: number[] }, n: number, x: number, y: number): void {
  const [w = 0, h = 0] = from.frame;
  const img = art.images.get(from.sheet)!;
  const perRow = img.width / w;
  ctx.drawImage(img, (n % perRow) * w, Math.floor(n / perRow) * h, w, h, x, y, w, h);
}

/** Draws a moving part at x, y. Without a time it rests on its first frame. */
export function drawMoving(ctx: CanvasRenderingContext2D, art: Art, m: Moving, x: number, y: number, now: number | null): void {
  const i = now === null ? 0 : Math.floor((now / 1000) * m.fps) % m.frames.length;
  cut(ctx, art, m, m.frames[i]!, x, y);
}
