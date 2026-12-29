import type { Rect } from "./layout";

const GLIDE_MS = 600;

/**
 * Decides which part of the map is on the screen. The scale is always a whole
 * number of screen pixels per village pixel, and so is every position.
 */
export class Camera {
  scale = 3;
  /** The point in the middle of the screen, in village pixels. */
  x = 0;
  y = 0;
  /** A slow shift against burn-in, in screen pixels. */
  drift = { x: 0, y: 0 };
  /** The size of the screen and of its shorter side, in screen pixels. */
  width = 1;
  height = 1;
  bounds: Rect = { x: 0, y: 0, w: 1, h: 1 };
  /**
   * Screen pixels per CSS pixel where that is a whole number, else 1. Browsers
   * blur a canvas that begins or ends within a CSS pixel.
   */
  private grain = 1;
  /** The scale at which the interface is drawn, and the largest useful zoom. */
  base = 1;
  private from: { x: number; y: number; to: { x: number; y: number }; at: number; ms: number } | null = null;

  resize(width: number, height: number, base: number, density = 1): void {
    this.grain = density % 1 ? 1 : density;
    this.width = width;
    this.height = height;
    this.base = base;
    this.settle();
  }

  get gliding(): boolean { return this.from !== null; }

  /** Where it is, or will be once it stops gliding. */
  get goal(): { x: number; y: number } { return this.from ? this.from.to : { x: this.x, y: this.y }; }

  /** The largest scale at which all of r is visible. */
  fitting(r: Rect): number {
    return Math.max(1, Math.floor(Math.min(this.width / r.w, this.height / r.h)));
  }

  /** The smallest scale at which a warning sign is 5% of the screen's height. */
  get readable(): number { return Math.max(1, Math.ceil((Math.min(this.width, this.height) * 0.05) / 22)); }

  get smallest(): number { return Math.min(this.base, this.fitting(this.bounds)); }

  get largest(): number { return Math.max(this.base, this.readable) * 2; }

  /** Moves by screen pixels. */
  pan(dx: number, dy: number): void {
    this.from = null;
    this.x += dx / this.scale;
    this.y += dy / this.scale;
    this.settle();
  }

  /** Zooms one step, keeping the village under a screen point in its place. */
  zoom(step: number, px = this.width / 2, py = this.height / 2): void {
    this.from = null;
    const next = Math.max(this.smallest, Math.min(this.largest, this.scale + step));
    const ox = px - this.width / 2;
    const oy = py - this.height / 2;
    this.x += ox / this.scale - ox / next;
    this.y += oy / this.scale - oy / next;
    this.scale = next;
    this.settle();
  }

  /** Centres on r, at a scale that shows all of it if possible. */
  show(r: Rect, scale: number, ms = 0): void {
    this.scale = scale;
    this.glide(r.x + r.w / 2, r.y + r.h / 2, ms);
  }

  glide(x: number, y: number, ms = GLIDE_MS): void {
    const start = { x: this.x, y: this.y };
    this.x = x;
    this.y = y;
    this.settle();
    if (!ms) {
      this.from = null;
      return;
    }
    this.from = { ...start, to: { x: this.x, y: this.y }, at: performance.now(), ms };
    this.x = start.x;
    this.y = start.y;
  }

  tick(now: number): void {
    const g = this.from;
    if (!g) return;
    const t = Math.min(1, Math.max(0, (now - g.at) / g.ms));
    const ease = t * t * (3 - 2 * t);
    this.x = g.x + (g.to.x - g.x) * ease;
    this.y = g.y + (g.to.y - g.y) * ease;
    if (t === 1) this.from = null;
  }

  /** Keeps the village on the screen. */
  private settle(): void {
    const b = this.bounds;
    const keep = (at: number, from: number, size: number, screen: number) => {
      const half = screen / this.scale / 2;
      return size <= half * 2 ? from + size / 2 : Math.max(from + half, Math.min(from + size - half, at));
    };
    this.x = keep(this.x, b.x, b.w, this.width);
    this.y = keep(this.y, b.y, b.h, this.height);
  }

  setBounds(b: Rect): void {
    this.bounds = b;
    if (!this.from) this.settle();
  }

  /** The top left corner of the screen on the map, in screen pixels. */
  get left(): number { return this.whole(this.x * this.scale - this.width / 2) + this.whole(this.drift.x); }
  get top(): number { return this.whole(this.y * this.scale - this.height / 2) + this.whole(this.drift.y); }

  private whole(px: number): number { return Math.round(px / this.grain) * this.grain; }

  /** What is on the screen, in village pixels, with edges on whole CSS pixels. */
  view(): Rect {
    let step = 1;
    while ((step * this.scale) % this.grain) step++;
    const from = (px: number) => Math.floor(px / this.scale / step) * step;
    const to = (px: number) => Math.ceil(px / this.scale / step) * step;
    const x = from(this.left);
    const y = from(this.top);
    // One step more than needed, so that the size stays the same while moving.
    return { x, y, w: to(this.width) + step, h: to(this.height) + step };
  }

  toScreen(x: number, y: number): { x: number; y: number } {
    return { x: x * this.scale - this.left, y: y * this.scale - this.top };
  }

  toMap(px: number, py: number): { x: number; y: number } {
    return { x: (px + this.left) / this.scale, y: (py + this.top) / this.scale };
  }
}
