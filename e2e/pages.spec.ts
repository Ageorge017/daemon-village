import type { LogEvent, Snapshot } from "../web/src/api";
import { expect, look, pass, spot, test, trouble, visit, world } from "./village";

const night = "2026-12-24T21:58:00";
const kiosk = { dimFrom: "22:00", dimTo: "07:00", dimPercent: 25 };
const start = Date.parse("2026-12-24T12:00:00");
const event = (id: number, kind: LogEvent["kind"], name: string, more: Partial<LogEvent> = {}): LogEvent =>
  ({ id, kind, name, firstMs: start, atMs: start, count: 1, hostId: "demo", text: `Story of ${name}.`, detail: "plain facts", ...more });

test("a wall display dims at night and wakes for trouble", async ({ page, serve }) => {
  const told = await visit(page, await serve(), "?kiosk", night);
  const shade = page.locator("#shade");
  const dim = () => expect(shade).toHaveCSS("opacity", "0.75");
  const bright = () => expect(shade).toHaveCSS("opacity", "0");
  const say = (change: (s: Snapshot) => void) => { told.change = (s) => { s.kiosk = kiosk; change(s); }; };
  say(() => undefined);
  await pass(page, 11);
  await bright();
  await pass(page, 130);
  await dim();
  say((s) => trouble(s, "sonarr", "dizzy")); // a short restart
  await pass(page, 60);
  await dim();
  say((s) => trouble(s, "sonarr", "sick"));
  await pass(page, 80);
  await bright();
  say(() => undefined);
  await pass(page, 11);
  await dim();
  say((s) => trouble(s, "frigate"));
  await pass(page, 11);
  await bright();
  say(() => undefined);
  await pass(page, 11);
  await page.mouse.click(5, 5);
  await pass(page, 1);
  await bright();
  await pass(page, 61);
  await dim();
});

test("a wall display shows news, no buttons, and reloads once after an update", async ({ page, serve }) => {
  let loads = 0;
  page.on("load", () => loads++);
  const told = await visit(page, await serve(), "?kiosk");
  told.events = [event(10, "asleep", "jellyfin")];
  await page.reload();
  await page.waitForSelector("#stage[data-ready]", { state: "attached" });
  const news = page.locator("#news");
  await pass(page, 12);
  await expect(news).toBeHidden(); // old news is not repeated
  told.events.push(event(20, "fainting", "frigate"));
  await pass(page, 11);
  await expect(news).toContainText("Story of frigate");
  await pass(page, 10);
  await expect(news).toBeHidden();
  for (const id of ["#tools", "#dev", "#open-curse"]) await expect(page.locator(id)).toBeHidden();
  const before = loads;
  told.change = (s) => { s.build = "newer"; };
  await pass(page, 40);
  expect(loads).toBe(before + 1);
});

test("the quest log", async ({ page, serve }) => {
  const told = await visit(page, await serve());
  told.events = [
    event(1, "down", "Town hall"), event(2, "asleep", "jellyfin"), event(3, "boarded", "NAS"),
    event(4, "dizzy", "sonarr", { count: 4 }), event(5, "update", "<img src=x onerror=alert(1)>"),
  ];
  await pass(page, 11);
  const entries = page.locator(".entry");
  await page.click("#open-log");
  await expect(entries).toHaveCount(5);
  await expect(entries.first()).toContainText("<img"); // the newest, and only text
  await expect(page.locator("#log img")).toHaveCount(0);
  await expect(entries.nth(1)).toContainText("×4");
  await page.check(".filter input");
  await expect(entries).toHaveCount(3);
  await page.keyboard.press("Escape");
  await expect(page.locator("#log")).toBeHidden();
  await page.keyboard.press("l");
  await expect(page.locator("#log")).toBeVisible();
});

test("one silent system among two", async ({ page, serve }) => {
  const told = await visit(page, await serve("15,6"));
  const alert = page.locator("#alert");
  told.change = (s) => { s.villages[1]!.stale = true; };
  await pass(page, 11);
  await expect(alert).toContainText("No news from Demo Harbor since");
  await expect(alert).toHaveClass("stale");
  told.change = (s) => { s.villages[1]!.stale = true; trouble(s, "sonarr"); };
  await pass(page, 11);
  await expect(alert).toContainText("sonarr (Demo Village): It crashed · no news from Demo Harbor");
  told.change = (s) => { trouble(s, "sonarr"); trouble(s, "sys2-app-1", "sick"); };
  await pass(page, 11);
  await expect(alert).toContainText("2 in trouble");
});

test("the cursed signpost", async ({ page, serve }) => {
  const server = await serve();
  const told = await visit(page, server);
  const button = page.locator("#open-curse");
  await expect(button).toBeHidden();
  told.change = (s) => { s.rawSocket = true; };
  await pass(page, 11);
  for (let i = 0; i < 3; i++) await page.keyboard.press("+");
  for (let i = 0; i < 6; i++) await page.keyboard.press("ArrowDown");
  await pass(page, 1);
  await button.click(); // stands in while the signpost is off screen
  await expect(page.locator("#curse")).toContainText("Docker socket directly");
  await page.keyboard.press("Escape");
  await expect(page.locator("#curse")).toBeHidden();
  await expect(button).toBeVisible();
});

test("the page recovers when the server was not ready", async ({ page, serve }) => {
  const server = await serve();
  await page.clock.install();
  let broken = true;
  await page.route("**/pack/pack.json", (r) => (broken ? r.abort() : r.continue()));
  await page.goto(server.url);
  await expect(page.locator("#alert")).toContainText("Trying again");
  broken = false;
  await pass(page, 16);
  await expect(page.locator("#stage")).toHaveAttribute("data-ready", "");
});

test("the gallery shows every character, home and landmark", async ({ page, serve }) => {
  await page.goto((await serve()).url + "gallery.html");
  await expect(page.locator("figure", { hasText: "warehouse: not mounted" })).toBeVisible();
  await expect(page.locator("table tr")).toHaveCount(20);
});

test("the download on the puppy's sheet", async ({ page, serve }) => {
  const server = await serve();
  const w = world((await server.state()).villages);
  const told = await visit(page, server);
  const queue = (more: object) => (s: Snapshot) => {
    for (const x of s.villages[0]!.villagers) if (x.name === "sabnzbd") {
      x.state = "busy"; // at its door, where the click goes
      x.sheet.downloads = { known: true, status: "downloading", title: "<b>Nosferatu</b>", percent: 42.7, secondsLeft: 725, bytesPerSec: 38e6, waiting: 2, ...more };
    }
  };
  told.change = queue({});
  const c = await look(page, w, 3, 100, 60);
  const at = spot(w, "demo/demo-sabnzbd");
  const p = c.toScreen(at.x, at.y);
  await page.mouse.click(p.x, p.y);
  const box = page.locator(".downloads");
  await expect(box).toContainText("<b>Nosferatu</b>"); // only text
  await expect(box).toContainText("42% · 12 min left");
  await expect(box).toContainText("Speed 38.0 MB/s · 2 waiting");
  for (const [more, text] of [
    [{ status: "paused", secondsLeft: null }, "42% · paused"],
    [{ title: "" }, "A parcel"],
    [{ status: "idle", title: "", percent: null }, "No downloads"],
    [{ known: false }, "no answer"],
  ] as const) {
    told.change = queue(more);
    await pass(page, 11);
    await expect(box).toContainText(text);
  }
});

test("a wall display never asks for titles", async ({ page, serve }) => {
  const server = await serve();
  const asked: string[] = [];
  page.on("request", (r) => { if (r.url().includes("/api/v1/")) asked.push(r.url()); });
  await page.goto(server.url + "?kiosk");
  await expect.poll(() => asked.length).toBeGreaterThan(1);
  expect(asked.filter((u) => !u.includes("titles=hide"))).toEqual([]);
});
