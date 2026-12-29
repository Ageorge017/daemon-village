import { isProblem, waitingFor, type KioskSettings, type LogEvent, type Village } from "./api";
import type { Camera } from "./camera";
import type { Trouble } from "./edges";
import { around, grow, type Rect, type World } from "./layout";
import { clock } from "./log";

const DRIFT_MS = 2000; // one screen pixel per step
const MIN_TRAVEL = 8; // village pixels, where the village fills the screen
const PATIENCE_MS = 2 * 60_000; // before sick or dizzy wakes the display
const TAP_MS = 60_000;
const NEWS_MS = 8000;
const MAX_WAITING = 3;

/** Moves back and forth over 0..range, one pixel per step. */
function bounce(step: number, range: number): number {
  if (range <= 0) return 0;
  const at = step % (2 * range);
  return at <= range ? at : 2 * range - at;
}

/**
 * How far to shift the picture along one axis against burn-in, in screen
 * pixels. space is how much room the village leaves on that axis.
 */
export function drift(now: number, space: number, scale: number): number {
  const range = Math.max(Math.floor(space), MIN_TRAVEL * scale);
  return bounce(Math.floor(now / DRIFT_MS), range) - Math.floor(range / 2);
}

const STOP_MS = 20_000; // at each part of a village that does not fit
const VISIT_MS = 10_000; // at each problem, if they do not fit together
const STROLL_MS = 4000;
const JUMP_MS = 800;

/** Moves the camera of a wall display, where nobody can. */
export class Guide {
  private stop = 0;
  private nextMove = 0;
  private before = "";
  private known: string[] = [];
  private pausedUntil = 0;

  /** Leaves the camera to someone at the screen, until new trouble begins. */
  pause(): void {
    this.pausedUntil = Date.now() + TAP_MS;
    this.before = "";
  }

  update(camera: Camera, world: World, troubles: Trouble[]): void {
    const now = Date.now();
    const fresh = troubles.filter((t) => this.known.indexOf(t.id) < 0);
    // The newest comes first, and then they keep their order.
    const old = this.known.map((id) => troubles.find((t) => t.id === id)).filter((t): t is Trouble => !!t);
    troubles = fresh.concat(old);
    this.known = troubles.map((t) => t.id);
    if (fresh.length) this.pausedUntil = 0;
    if (now < this.pausedUntil) return;
    const { bounds } = world;
    const whole = camera.fitting(bounds);
    const least = camera.readable;
    if (whole >= least) {
      this.go(camera, "whole" + JSON.stringify(bounds), [{ r: bounds, scale: whole }], now, JUMP_MS);
    } else if (troubles.length) {
      const ids = "trouble" + troubles.map((t) => t.id).sort().join();
      const all = grow(around(troubles.map((t) => t.box)), 24);
      const fits = camera.fitting(all);
      this.go(camera, ids, fits >= least
        ? [{ r: all, scale: Math.min(fits, Math.max(least, camera.base)) }]
        : troubles.map((t) => ({ r: t.box, scale: least })), now, JUMP_MS, VISIT_MS);
    } else {
      this.go(camera, "tour" + JSON.stringify(bounds) + least, this.stops(camera, world, least), now, STROLL_MS, STOP_MS);
    }
    const free = (size: number, screen: number) => screen - size * camera.scale;
    camera.drift = { x: drift(now, free(bounds.w, camera.width), camera.scale), y: drift(now, free(bounds.h, camera.height), camera.scale) };
  }

  private go(camera: Camera, plan: string, stops: { r: Rect; scale: number }[], now: number, ms: number, stay = Infinity): void {
    const size = `${plan} ${camera.width} ${camera.height}`;
    if (size === this.before && (now < this.nextMove || stops.length < 2)) return;
    this.stop = size === this.before ? (this.stop + 1) % stops.length : 0;
    const first = this.before === "";
    this.before = size;
    this.nextMove = now + stay;
    const next = stops[this.stop]!;
    camera.show(next.r, next.scale, first ? 0 : ms);
  }

  /** Splits each district into parts that fill the screen. */
  private stops(camera: Camera, world: World, scale: number): { r: Rect; scale: number }[] {
    const w = camera.width / scale - 24;
    const h = camera.height / scale - 50;
    const out: { r: Rect; scale: number }[] = [];
    for (const d of world.districts) {
      const across = Math.ceil(d.w / w);
      const down = Math.ceil(d.h / h);
      for (let j = 0; j < down; j++) {
        for (let i = 0; i < across; i++) {
          // Go back the other way on every second row.
          const n = j % 2 ? across - 1 - i : i;
          out.push({ scale, r: { x: d.x + (d.w * n) / across, y: d.y - 14 + (d.h * j) / down, w: d.w / across, h: d.h / down + 14 } });
        }
      }
    }
    return out;
  }
}

/** True between the two times, also when they span midnight. */
export function isDimTime(k: KioskSettings, at: Date): boolean {
  const minutes = (s: string) => Number(s.slice(0, 2)) * 60 + Number(s.slice(3, 5));
  const from = minutes(k.dimFrom);
  const to = minutes(k.dimTo);
  const now = at.getHours() * 60 + at.getMinutes();
  return from < to ? now >= from && now < to : now >= from || now < to;
}

/** Decides brightness and shows news on a wall display. */
export class Kiosk {
  private troubleSince = new Map<string, number>();
  private lastTap = 0;
  private waiting: LogEvent[] = [];
  private newsUntil = 0;
  private who = (e: LogEvent): string => e.name;

  constructor(private shade: HTMLElement, private news: HTMLElement) {}

  tap(): void { this.lastTap = Date.now(); }

  get sinceTap(): number { return Date.now() - this.lastTap; }

  announce(events: LogEvent[], who: (e: LogEvent) => string): void {
    this.who = who;
    this.waiting = this.waiting.concat(events).slice(-MAX_WAITING);
  }

  /** alarm: a machine or its storage is in trouble. */
  update(villages: Village[], alarm: boolean, settings: KioskSettings | null): void {
    const now = Date.now();
    this.showNews(now);

    let wake = alarm;
    const since = new Map<string, number>();
    for (const village of villages) {
      if (village.paused) continue;
      for (const v of village.villagers) {
        if (!isProblem(v.state) && !waitingFor(v, villages).length) continue;
        const key = `${village.hostId}/${v.name}`;
        const began = this.troubleSince.get(key) || now;
        since.set(key, began);
        if (v.state === "fainting" || now - began >= PATIENCE_MS) wake = true;
      }
    }
    this.troubleSince = since;

    const dim = settings !== null && isDimTime(settings, new Date(now)) && !wake && this.sinceTap >= TAP_MS;
    const darkness = dim ? String(1 - settings.dimPercent / 100) : "0";
    if (this.shade.style.opacity !== darkness) this.shade.style.opacity = darkness;
  }

  private showNews(now: number): void {
    if (now < this.newsUntil) return;
    const next = this.waiting.shift();
    this.news.hidden = !next;
    if (!next) return;
    this.newsUntil = now + NEWS_MS;
    this.news.textContent = "";
    const story = document.createElement("p");
    story.textContent = next.text;
    const facts = document.createElement("small");
    facts.textContent = `${clock(next.atMs)} · ${this.who(next)} · ${next.detail}`;
    this.news.appendChild(story);
    this.news.appendChild(facts);
  }
}
