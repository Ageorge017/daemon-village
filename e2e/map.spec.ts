import type { Page } from "@playwright/test";
import { edgeMarks } from "../web/src/edges";
import { place } from "../web/src/layout";
import { clickOn, expect, look, pack, pass, spot, test, trouble, visit, world } from "./village";

const saved = (page: Page) => page.evaluate(() => JSON.parse(localStorage.getItem("daemon-village-view")!) as { x: number; y: number; scale: number });

for (const [demo, width, height, scale] of [["15", 1920, 1080, 4], ["15,6", 1280, 800, 2], ["40", 1024, 768, 3]] as const) {
  test(`every one of ${demo} villagers opens a sheet of their own`, async ({ page, serve }) => {
    test.setTimeout(60_000);
    await page.setViewportSize({ width, height });
    const server = await serve(demo);
    await visit(page, server);
    const { villages } = await server.state();
    const w = world(villages);
    let c = await look(page, w, scale, 0, 0);
    for (const v of villages.flatMap((x) => x.villagers)) {
      const at = spot(w, v.id);
      const p = c.toScreen(at.x, at.y);
      if (p.x < 60 || p.y < 110 || p.x > width - 60 || p.y > height - 60) c = await look(page, w, scale, at.x, at.y);
      const name = page.locator("#sheet .head p");
      await expect(async () => {
        for (const dx of [0, -10, 10]) { // it may have wandered off a little
          await page.keyboard.press("Escape");
          await clickOn(page, c, { x: at.x + dx, y: at.y });
          if (await name.isVisible() && (await name.innerText()).split(" ")[0] === v.name) return;
        }
        throw new Error(`${v.name} does not open`);
      }).toPass({ timeout: 3000 });
      await page.keyboard.press("Escape");
    }
  });
}

test("dragging, the wheel and keys move the map", async ({ page, serve }) => {
  const server = await serve("100");
  await visit(page, server);
  const w = world((await server.state()).villages);
  await look(page, w, 3, 250, 200);
  await page.mouse.move(600, 400);
  await page.mouse.down();
  await page.mouse.move(450, 340, { steps: 6 });
  await page.mouse.up();
  await pass(page, 1);
  const dragged = await saved(page);
  expect(dragged.x).toBeCloseTo(300, 0);
  expect(dragged.y).toBeCloseTo(220, 0);
  await expect(page.locator("#sheet")).toBeHidden();
  await page.keyboard.press("ArrowRight");
  await pass(page, 1);
  expect((await saved(page)).x).toBeGreaterThan(dragged.x);
  await page.keyboard.press("+");
  await pass(page, 1);
  expect((await saved(page)).scale).toBe(4);
});

test("signs at the edge lead to trouble off screen, and so does the banner", async ({ page, serve }) => {
  await page.setViewportSize({ width: 1280, height: 800 });
  const server = await serve("100");
  const told = await visit(page, server);
  const { villages } = await server.state();
  const w = world(villages);
  const d = w.districts[0]!;
  const corner = (col: number, row: number) => villages[0]!.villagers.find((v) => { const p = place(v.plot); return p.col === col && p.row === row; })!;
  for (const [v, x, y] of [
    [corner(d.cols - 2, 0), 150, 150], [corner(0, 0), d.w - 150, 150], [corner(0, d.rows - 2), 200, 150], [corner(1, 0), 250, d.h - 100],
  ] as const) {
    told.change = (s) => trouble(s, v.name);
    const c = await look(page, w, 3, x, y);
    const s = spot(w, v.id);
    const [top, bottom] = await page.evaluate(() => {
      const tools = document.getElementById("tools")!;
      return [tools.offsetTop + tools.offsetHeight, document.getElementById("alert")!.offsetHeight];
    });
    const from = c.toMap(0, top!);
    const to = c.toMap(1280, 800 - bottom!);
    const home = pack.homes[v.home]!;
    const box = { x: s.x - 12, y: s.y + 8 - 50 + home.work[1]! - home.wander[1]!, w: 24, h: 52 };
    const m = edgeMarks({ x: from.x, y: from.y, w: to.x - from.x, h: to.y - from.y }, [{ id: "", state: "fainting", box }], 1)[0]!;
    await clickOn(page, c, m);
    await pass(page, 2);
    const seen = await saved(page);
    expect(Math.abs(seen.x - s.x) < 1280 / 6 && Math.abs(seen.y - s.y) < 800 / 6, `${v.name} in view`).toBe(true);
  }
  const pair = [corner(d.cols - 2, 0), corner(0, d.rows - 2)];
  told.change = (s) => pair.forEach((v) => trouble(s, v.name));
  await look(page, w, 3, 150, 150);
  const stops = new Set<number>();
  for (let i = 0; i < 2; i++) {
    await page.click("#alert");
    await pass(page, 2);
    stops.add(Math.round((await saved(page)).x));
  }
  expect(stops.size).toBe(2);
});

for (const [width, height, density, scale] of [[1920, 1080, 1, 3], [1920, 1080, 1, 1], [1024, 768, 2, 5], [1280, 720, 1.5, 3], [390, 800, 3, 4]] as const) {
  test(`pixels stay even at ${width}x${height}, density ${density}, scale ${scale}`, async ({ browser, serve }) => {
    const context = await browser.newContext({ viewport: { width, height }, deviceScaleFactor: density });
    const page = await context.newPage();
    const server = await serve("15,6");
    await visit(page, server);
    const c = await look(page, world((await server.state()).villages), scale, 201.3, 140.7);
    await page.evaluate(() => ["tools", "dev", "tag"].forEach((id) => { document.getElementById(id)!.style.visibility = "hidden"; }));
    const png = (await page.screenshot()).toString("base64");
    const uneven = await page.evaluate(async ([data, left, top, s]) => {
      const img = new Image();
      img.src = "data:image/png;base64," + data;
      await img.decode();
      const k = document.createElement("canvas");
      k.width = img.width;
      k.height = img.height;
      const x = k.getContext("2d", { willReadFrequently: true })!;
      x.drawImage(img, 0, 0);
      const p = new Uint32Array(x.getImageData(0, 0, k.width, k.height).data.buffer);
      const first = (at: number) => ((-at % s) + s) % s;
      let bad = 0;
      for (let y = first(top); y + s <= k.height; y += s) {
        for (let q = first(left); q + s <= k.width; q += s) {
          for (let i = 0; i < s * s; i++) {
            if (p[(y + Math.floor(i / s)) * k.width + q + (i % s)] !== p[y * k.width + q]) { bad++; break; }
          }
        }
      }
      return bad;
    }, [png, c.left, c.top, scale] as const);
    expect(uneven).toBe(0);
    await context.close();
  });
}
