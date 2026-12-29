import { test as base, expect, type Page } from "@playwright/test";
import { spawn } from "node:child_process";
import { readFileSync } from "node:fs";
import { createServer } from "node:net";
import type { LogEvent, Pack, Snapshot, Village } from "../web/src/api";
import { Camera } from "../web/src/camera";
import { lay, place, type World } from "../web/src/layout";

export { expect };

const root = new URL("..", import.meta.url).pathname;
export const pack: Pack = JSON.parse(readFileSync(root + "packs/default/pack.json", "utf8"));

/** Runs the real server with demo data. */
export interface Server { url: string; state(): Promise<Snapshot> }

const freePort = () => new Promise<number>((resolve) => {
  const s = createServer().listen(0, "127.0.0.1", () => {
    const { port } = s.address() as { port: number };
    s.close(() => resolve(port));
  });
});

export const test = base.extend<{ serve: (demo?: string) => Promise<Server>; quiet: void }>({
  serve: async ({}, use) => {
    const running: ReturnType<typeof spawn>[] = [];
    await use(async (demo = "15") => {
      const listen = `127.0.0.1:${await freePort()}`;
      running.push(spawn(root + "bin/daemonvillage", ["--dev", "--demo", demo, "--listen", listen], { stdio: "ignore" }));
      const url = `http://${listen}/`;
      const state = async () => (await fetch(url + "api/v1/state")).json() as Promise<Snapshot>;
      await expect.poll(() => state().then((s) => s.villages.length, () => 0)).toBeGreaterThan(0);
      return { url, state };
    });
    running.forEach((p) => p.kill());
  },
  // No page may report an error, whatever it is being tested for.
  quiet: [async ({ page }, use) => {
    const errors: string[] = [];
    page.on("pageerror", (e) => errors.push(String(e)));
    await use();
    expect(errors).toEqual([]);
  }, { auto: true }],
});

/** What the page is told, and whether it can reach the server at all. */
export interface Told { down: boolean; change: (s: Snapshot) => void; events: LogEvent[] }

/** Opens the page with a clock and answers that the test controls. */
export async function visit(page: Page, server: Server, address = "?time=12:00", at = "2026-12-24T12:00:00"): Promise<Told> {
  const told: Told = { down: false, change: () => undefined, events: [] };
  const calm = await server.state();
  for (const v of calm.villages) for (const x of v.villagers) Object.assign(x, { state: "idle", reason: "Fine", conditions: [] });
  await page.clock.install({ time: new Date(at) });
  await page.route("**/api/v1/state*", async (route) => {
    if (told.down) return route.abort();
    const s = structuredClone(calm);
    s.latestEventId = told.events.length ? told.events[told.events.length - 1]!.id : 0;
    told.change(s);
    await route.fulfill({ json: s });
  });
  await page.route("**/api/v1/events*", (route) => {
    const after = Number(new URL(route.request().url()).searchParams.get("after"));
    return route.fulfill({ json: { events: told.events.filter((e) => e.id > after) } });
  });
  await page.goto(server.url + address);
  await page.waitForSelector("#stage[data-ready]", { state: "attached" });
  await pass(page, 1);
  return told;
}

/** Lets time pass on the page. Answers arrive in real time, so it pauses at each poll. */
export async function pass(page: Page, seconds: number): Promise<void> {
  for (let left = seconds * 1000; left > 0; left -= 5000) {
    await page.clock.runFor(Math.min(left, 5000));
    await page.waitForTimeout(40);
  }
}

export const trouble = (s: Snapshot, name: string, state = "fainting"): void => {
  for (const v of s.villages) for (const x of v.villagers) if (x.name === name) Object.assign(x, { state, reason: "It crashed" });
};

export const landmark = (s: Snapshot, name: string) => s.villages.flatMap((v) => v.landmarks).find((l) => l.name === name)!;

export const world = (villages: Village[]): World => lay(villages, pack);

/** A camera like the page's own, for a view that the page is told to remember. */
export async function look(page: Page, w: World, scale: number, x: number, y: number): Promise<Camera> {
  await page.evaluate((v) => localStorage.setItem("daemon-village-view", JSON.stringify(v)), { x, y, scale });
  await page.reload();
  await page.waitForSelector("#stage[data-ready]", { state: "attached" });
  await pass(page, 1);
  const size = page.viewportSize()!;
  const d = await page.evaluate(() => devicePixelRatio);
  const c = new Camera();
  c.resize(size.width * d, size.height * d, Math.max(1, Math.floor(Math.min((size.width * d) / 256, (size.height * d) / 224))), d);
  c.setBounds(w.bounds);
  c.scale = scale;
  c.glide(x, y, 0);
  return c;
}

export function spot(w: World, id: string): { x: number; y: number } {
  for (const d of w.districts) {
    for (const v of d.village.villagers) {
      if (v.id !== id) continue;
      const { col, row } = place(v.plot);
      const home = pack.homes[v.home]!;
      return { x: d.lots + col * 80 + home.wander[0]! + home.wander[2]! / 2, y: d.y + row * 88 + home.wander[1]! - 8 };
    }
  }
  const s = w.sites.find((t) => t.landmark.id === id);
  if (s) return { x: s.left + 34, y: s.top + 50 };
  throw new Error(`${id} is nowhere`);
}

export async function clickOn(page: Page, c: Camera, at: { x: number; y: number }): Promise<void> {
  const d = await page.evaluate(() => devicePixelRatio);
  const p = c.toScreen(at.x, at.y);
  await page.mouse.click(p.x / d, p.y / d);
}

/** The share of pixels that are warning red, in a part of the screen. */
export const red = (page: Page, clip?: Clip): Promise<number> => share(page, [0xe0, 0x20, 0x28], clip);

interface Clip { x: number; y: number; width: number; height: number }

/** The share of pixels that have exactly this colour. */
export async function share(page: Page, color: number[], clip?: Clip): Promise<number> {
  const png = (await page.screenshot({ clip })).toString("base64");
  return page.evaluate(async ({ data, color: [r, g, b] }) => {
    const img = new Image();
    img.src = "data:image/png;base64," + data;
    await img.decode();
    const c = document.createElement("canvas");
    c.width = img.width;
    c.height = img.height;
    const x = c.getContext("2d")!;
    x.drawImage(img, 0, 0);
    const p = x.getImageData(0, 0, c.width, c.height).data;
    let n = 0;
    for (let i = 0; i < p.length; i += 4) if (p[i] === r && p[i + 1] === g && p[i + 2] === b) n++;
    return (n * 4) / p.length;
  }, { data: png, color });
}
