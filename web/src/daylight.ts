import type { DaylightSettings } from "./api";

/** How dark it is and how golden, each from 0 to 1. */
export interface Light { night: number; warm: number }

const TURN = 45; // minutes on each side of sunrise and sunset
const NIGHT = [130, 140, 216]; // multiplied with the village: about 55% as bright
const GOLD = [255, 206, 158];

const minutes = (s: string) => Number(s.slice(0, 2)) * 60 + Number(s.slice(3, 5));

export function lightAt(d: DaylightSettings | null | undefined, now: number): Light {
  if (!d) return { night: 0, warm: 0 };
  // Minutes from an event, by the shortest way around the clock.
  const since = (at: number) => ((now - at + 2160) % 1440) - 720;
  const rise = since(minutes(d.sunrise));
  const set = since(minutes(d.sunset));
  const day = (minutes(d.sunset) - minutes(d.sunrise) + 1440) % 1440;
  if (Math.abs(rise) < TURN) {
    const t = (rise + TURN) / (2 * TURN);
    return { night: 1 - t, warm: 1 - Math.abs(2 * t - 1) };
  }
  if (Math.abs(set) < TURN) {
    const t = (set + TURN) / (2 * TURN);
    return { night: t, warm: 1 - Math.abs(2 * t - 1) };
  }
  const intoDay = (now - minutes(d.sunrise) + 1440) % 1440;
  return { night: intoDay < day ? 0 : 1, warm: 0 };
}

/** Minutes since midnight: the clock, or ?time=21:30 in the address to preview. */
export function clockMinutes(): number {
  const m = /[?&]time=(\d\d):(\d\d)\b/.exec(location.search);
  const d = new Date();
  return m ? Number(m[1]) * 60 + Number(m[2]) : d.getHours() * 60 + d.getMinutes();
}

/** Colours a scene for the time of day. Problem marks are drawn after it. */
export class Shade {
  private layer = document.createElement("canvas");
  private made = "";

  /**
   * Darkens everything drawn so far, except where a lamp shines. The layer is
   * kept until the light, the size or place changes; place names what is in view.
   */
  fall(ctx: CanvasRenderingContext2D, light: Light, place = "", lamps?: (c: CanvasRenderingContext2D) => void): void {
    if (!light.night && !light.warm) return;
    const { width, height } = ctx.canvas;
    const color = NIGHT.map((n, i) =>
      Math.round((255 - (255 - n) * light.night) * (1 - (1 - GOLD[i]! / 255) * light.warm)));
    const key = `${width} ${height} ${light.night} ${color} ${place}`;
    if (key !== this.made) {
      this.made = key;
      this.layer.width = width;
      this.layer.height = height;
      const c = this.layer.getContext("2d")!;
      c.fillStyle = `rgb(${color})`;
      c.fillRect(0, 0, width, height);
      if (lamps) {
        c.globalCompositeOperation = "destination-out";
        lamps(c);
      }
    }
    ctx.save();
    ctx.globalCompositeOperation = "multiply";
    // A browser without this mode would paint the village over instead.
    if (ctx.globalCompositeOperation === "multiply") ctx.drawImage(this.layer, 0, 0);
    ctx.restore();
  }
}
