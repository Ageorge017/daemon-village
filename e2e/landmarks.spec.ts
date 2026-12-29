import { clickOn, expect, landmark, look, pass, red, spot, test, visit, world } from "./village";

const night = "2026-12-24T23:30:00";
const dark = { dimFrom: "22:00", dimTo: "07:00", dimPercent: 25 };

test("the sheets of a town hall and the NAS", async ({ page, serve }) => {
  const server = await serve();
  await visit(page, server);
  const { villages } = await server.state();
  const w = world(villages);
  const [hall, nas] = villages[0]!.landmarks;
  const c = await look(page, w, 3, 100, 100);
  await clickOn(page, c, spot(w, hall!.id));
  const sheet = page.locator("#sheet");
  await expect(sheet).toContainText("Town hall");
  await expect(sheet).toContainText("23 days since last restart");
  await expect(sheet).toContainText("143 GB of 468 GB");
  await page.keyboard.press("Escape");
  const over = await look(page, w, 3, w.bounds.w - 100, 100);
  await clickOn(page, over, spot(w, nas!.id));
  await expect(sheet).toContainText("NAS");
  await expect(sheet).toContainText("9.7 TB of 16 TB");
  await expect(sheet).toContainText("+640 GB in 30 days");
  await expect(sheet).toContainText('Beszel disk "NAS"');
});

test("a storage that is not mounted shows no numbers and no alarm", async ({ page, serve }) => {
  const server = await serve();
  const told = await visit(page, server);
  told.change = (s) => Object.assign(landmark(s, "NAS"), {
    condition: "boarded", level: "unknown", reason: "Not mounted?", hint: "Mount the share", percent: null, usedBytes: null, totalBytes: null, trend: null,
  });
  await pass(page, 11);
  await expect(page.locator("#alert")).toBeHidden();
  const { villages } = await server.state();
  const w = world(villages);
  const c = await look(page, w, 3, w.bounds.w - 100, 100);
  await clickOn(page, c, spot(w, villages[0]!.landmarks[1]!.id));
  await expect(page.locator("#sheet")).toContainText("Mount the share");
  await expect(page.locator("#sheet")).not.toContainText("%");
});

for (const [name, level, reason, banner] of [
  ["NAS", "critical", "97% full", "NAS: 97% full"],
  ["Town hall", "critical", "The host is down", "Demo Village: The host is down"],
] as const) {
  test(`${name} in trouble raises the alarm and wakes a dimmed display`, async ({ page, serve }) => {
    const told = await visit(page, await serve(), "?kiosk&time=23:30", night);
    told.change = (s) => { s.kiosk = dark; };
    await pass(page, 11);
    const shade = page.locator("#shade");
    await expect(shade).toHaveCSS("opacity", "0.75");
    expect(await red(page)).toBe(0);
    told.change = (s) => {
      s.kiosk = dark;
      Object.assign(landmark(s, name), { level, reason, condition: name === "NAS" ? "in use" : "down" });
      if (name !== "NAS") s.villages[0]!.stale = true;
    };
    await pass(page, 11);
    await expect(page.locator("#alert")).toHaveText(banner);
    await expect(page.locator("#stage")).toHaveClass("problem");
    await expect(shade).toHaveCSS("opacity", "0");
    expect(await red(page)).toBeGreaterThan(0.0002); // the sign in either phase, by night and above any fog
  });
}

test("a warning level only lights a lamp", async ({ page, serve }) => {
  const told = await visit(page, await serve());
  told.change = (s) => Object.assign(landmark(s, "NAS"), { level: "high", reason: "92% full", percent: 92 });
  await pass(page, 11);
  await expect(page.locator("#alert")).toBeHidden();
  expect(await red(page)).toBe(0);
});

for (const [mode, address] of [["page", "?time=12:00"], ["wall display", "?kiosk&time=23:30"]] as const) {
  test(`lost contact turns red after a minute on a ${mode}`, async ({ page, serve }) => {
    const told = await visit(page, await serve(), address, night);
    told.change = (s) => { s.kiosk = dark; };
    await pass(page, 10);
    told.down = true; // the last answer came no more than a second ago
    const alert = page.locator("#alert");
    await pass(page, 48);
    await expect(alert).toContainText("No news since");
    await expect(alert).toHaveClass("stale");
    if (address.includes("kiosk")) await expect(page.locator("#shade")).toHaveCSS("opacity", "0.75");
    await pass(page, 13);
    await expect(alert).toContainText("No news since");
    await expect(alert).not.toHaveClass("stale");
    await expect(page.locator("#stage")).toHaveClass("problem");
    await expect(page.locator("#shade")).toHaveCSS("opacity", "0");
    told.down = false;
    await pass(page, 11);
    await expect(alert).toBeHidden();
  });
}

test("a server that never hears from its source turns red too", async ({ page, serve }) => {
  const server = await serve();
  const told = await visit(page, server);
  told.change = (s) => { s.villages = []; };
  await page.reload();
  await page.waitForSelector("#stage[data-ready]", { state: "attached" });
  await pass(page, 50);
  await expect(page.locator("#alert")).toHaveText("No news from the village yet");
  await expect(page.locator("#alert")).toHaveClass("stale");
  await pass(page, 13);
  await expect(page.locator("#stage")).toHaveClass("problem");
});

test("a paused system alarms nobody", async ({ page, serve }) => {
  const told = await visit(page, await serve("15,6"), "?kiosk&time=23:30", night);
  told.change = (s) => {
    s.kiosk = dark;
    const v = s.villages[1]!;
    v.stale = v.paused = true;
    v.villagers[0]!.state = "fainting"; // as it was when somebody paused it
    Object.assign(landmark(s, "Lighthouse"), { condition: "paused", level: "unknown" });
  };
  await pass(page, 300);
  await expect(page.locator("#alert")).toBeHidden();
  await expect(page.locator("#shade")).toHaveCSS("opacity", "0.75");
});

test("landmarks have room of their own", async ({ serve }) => {
  for (const demo of ["1", "15", "15,6", "40"]) {
    const { villages } = await (await serve(demo)).state();
    const nas = villages[0]!.landmarks[1]!;
    const plain = world([{ ...villages[0]!, landmarks: [] }]).districts[0]!;
    for (const [side, bank, slot] of [["left", "near", 2], ["right", "near", 1], ["left", "far", 1], ["right", "far", 1], ["right", "far", 4]] as const) {
      Object.assign(nas, { side, bank, slot });
      const w = world(villages);
      const taken = new Set<string>();
      for (const id of w.districts.flatMap((d) => [...d.village.landmarks, ...d.village.villagers]).map((x) => x.id)) {
        const s = spot(w, id);
        const plot = `${Math.floor(s.x / 80 * 10)},${Math.floor(s.y / 88)}`;
        expect(taken.has(plot), `${demo} ${side} ${bank}: ${id}`).toBe(false);
        taken.add(plot);
        expect(s.x > 0 && s.x < w.bounds.w - 40 && s.y > 0).toBe(true);
        expect(w.rivers.some((r) => s.x > r.x - 20 && s.x < r.x + r.w + 20)).toBe(false);
      }
      expect(w.sites.length).toBe(villages.flatMap((v) => v.landmarks).length);
      // Nobody moves because of a landmark.
      expect([w.districts[0]!.cols, w.districts[0]!.rows]).toEqual([plain.cols, plain.rows]);
    }
  }
});

test("a landmark across the river shares the shore of the neighbor", async ({ serve }) => {
  const { villages } = await (await serve("15,6")).state();
  const [, nas] = villages[0]!.landmarks;
  const alone = world(villages.map((v) => ({ ...v, landmarks: v.landmarks.filter((l) => l !== nas) })));
  const w = world(villages);
  expect(w.bounds.w).toBe(alone.bounds.w);
  expect(w.rivers.length).toBe(1);
  const site = w.sites.find((s) => s.landmark === nas)!;
  expect(site.left).toBe(w.districts[1]!.x);
  expect(site.top).toBe(88); // below the lighthouse
  expect(site.district.village).toBe(villages[0]);
});
