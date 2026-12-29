import { getPack, isProblem, type Landmark, type Level, type State } from "./api";
import { Shade } from "./daylight";
import { el } from "./dom";
import { boards, building, isLit, lightsOf, signals } from "./landmarks";
import { backpack, hourglass, sign, snore, type Body } from "./markers";
import { drawFrame, drawMoving, loadArt, type Pose } from "./sprites";

// Shows every character in every state, for people who draw asset packs.

const poses: Pose[] = ["idle", "walk", "busy", "heavy", "asleep", "sick", "dizzy", "fainting", "blocked"];
const W = 46;
const HEADROOM = 28;
const night = document.getElementById("night") as HTMLInputElement;
const REPLAY_MS = 4000; // so animations that stop can be seen again

async function start(): Promise<void> {
  const pack = await getPack();
  const art = await loadArt(pack);
  const table = el("table");
  const head = el("tr");
  head.appendChild(el("th", "", `${pack.name} (${pack.license})`));
  for (const p of poses) head.appendChild(el("th", "", p));
  table.appendChild(head);

  const shade = new Shade();
  const cells: ((now: number) => void)[] = [];
  for (const id of Object.keys(pack.characters)) {
    const c = pack.characters[id]!;
    const [w = 0, h = 0] = c.frame;
    const row = el("tr");
    const name = el("th", "", c.title);
    name.appendChild(el("small", "", `${id}, ${w}×${h}`));
    row.appendChild(name);
    for (const pose of poses) {
      const canvas = el("canvas");
      canvas.width = Math.max(W, w * 2);
      canvas.height = h + HEADROOM + 2;
      canvas.style.width = `${canvas.width * 2}px`;
      const ctx = canvas.getContext("2d")!;
      const x = Math.floor(canvas.width / 2);
      const body: Body = { x, top: HEADROOM, feet: HEADROOM + c.anchor[1]!, width: w, height: h };
      cells.push((now) => {
        ctx.imageSmoothingEnabled = false;
        ctx.fillStyle = "#68a848";
        ctx.fillRect(0, 0, canvas.width, canvas.height);
        if (pose === "heavy") backpack(ctx, body, false);
        drawFrame(ctx, art, c, pose, now % REPLAY_MS, x - c.anchor[0]!, HEADROOM, false);
        if (night.checked) shade.fall(ctx, { night: 1, warm: 0 });
        if (pose === "asleep") snore(ctx, body, now);
        if (pose === "blocked") hourglass(ctx, body, now);
        if (pose !== "walk" && isProblem(pose as State)) sign(ctx, body, pose as State, now);
      });
      const cell = el("td");
      cell.appendChild(canvas);
      row.appendChild(cell);
    }
    table.appendChild(row);
  }
  document.body.appendChild(table);

  const [pw = 1, ph = 1] = pack.plot;
  const homes = el("div", "homes");
  for (const id of Object.keys(pack.homes)) {
    const h = pack.homes[id]!;
    const canvas = el("canvas");
    canvas.width = pw;
    canvas.height = ph;
    canvas.style.width = `${pw * 2}px`;
    const ctx = canvas.getContext("2d")!;
    const place = new Shade();
    cells.push((now) => {
      ctx.fillStyle = "#68a848";
      ctx.fillRect(0, 0, pw, ph);
      ctx.drawImage(art.images.get(h.picture)!, 0, 0);
      const lamps = (c: CanvasRenderingContext2D) => { if (h.lights) c.drawImage(art.images.get(h.lights)!, 0, 0); };
      if (night.checked) lamps(ctx);
      for (const s of h.scenery || []) drawMoving(ctx, art, s, s.at[0]!, s.at[1]!, now);
      if (night.checked) place.fall(ctx, { night: 1, warm: 0 }, id, lamps);
    });
    const figure = el("figure");
    figure.appendChild(canvas);
    figure.appendChild(el("figcaption", "", id));
    homes.appendChild(figure);
  }
  for (const kind of Object.keys(pack.landmarks || {})) {
    const type = pack.landmarks![kind]!.fill ? "storage" : "host";
    const show: [string, Landmark["condition"], Level, number][] = type === "host"
      ? [["up", "up", "normal", 0], ["down", "down", "critical", 0], ["paused", "paused", "unknown", 0]]
      : [["10%", "in use", "normal", 10], ["62%", "in use", "normal", 62], ["84%", "in use", "warning", 84], ["92%", "in use", "high", 92], ["97%", "in use", "critical", 97], ["not mounted", "boarded", "unknown", 0]];
    for (const [title, condition, level, percent] of show) {
      const l: Landmark = {
        id: kind, type, name: kind, art: kind, side: "left", bank: "near", slot: 1, condition, level, percent, reason: "", hint: "", source: "",
        usedBytes: null, totalBytes: null, trend: null, cpuPercent: null, memoryPercent: null, uptimeSeconds: null,
      };
      const canvas = el("canvas");
      canvas.width = pw;
      canvas.height = ph;
      canvas.style.width = `${pw * 2}px`;
      const ctx = canvas.getContext("2d")!;
      const place = new Shade();
      cells.push((now) => {
        ctx.fillStyle = "#68a848";
        ctx.fillRect(0, 0, pw, ph);
        building(ctx, art, l, 0, 0, now);
        boards(ctx, l, 0, 0);
        const lights = isLit(l) && lightsOf(art, l);
        if (night.checked) {
          if (lights) ctx.drawImage(lights, 0, 0);
          place.fall(ctx, { night: 1, warm: 0 }, kind, (c) => { if (lights) c.drawImage(lights, 0, 0); });
        }
        signals(ctx, l, 0, 0, now);
      });
      const figure = el("figure");
      figure.appendChild(canvas);
      figure.appendChild(el("figcaption", "", `${kind}: ${title}`));
      homes.appendChild(figure);
    }
  }
  document.body.appendChild(homes);
  setInterval(() => { if (!document.hidden) cells.forEach((draw) => draw(performance.now())); }, 100);
}

const far = document.getElementById("far") as HTMLInputElement;
far.addEventListener("change", () => { document.body.className = far.checked ? "far" : ""; });
start().catch((e) => { document.body.appendChild(el("p", "", `Could not load the pack: ${e}`)); });
