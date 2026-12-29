import { isProblem, type Downloads, type Gauge, type Landmark, type Villager } from "./api";
import { el } from "./dom";
import { boards, building, isLandmark, signals } from "./landmarks";
import { drawFrame, type Art } from "./sprites";

function uptime(s: number | null): string {
  if (s === null) return "—";
  const d = Math.floor(s / 86400);
  const h = Math.floor(s / 3600) % 24;
  const m = Math.floor(s / 60) % 60;
  return d ? `${d}d ${h}h` : h ? `${h}h ${m}m` : m ? `${m}m` : `${s}s`;
}

function network(b: number | null): string {
  if (b === null) return "—";
  return b >= 1e6 ? `${(b / 1e6).toFixed(1)} MB/s` : `${(b / 1e3).toFixed(1)} KB/s`;
}

/** How long something still takes, never more exact than the poll behind it. */
function remaining(s: number): string {
  if (s < 60) return "under 1 min";
  const m = Math.round(s / 60);
  if (m < 60) return `${m} min`;
  const h = Math.floor(m / 60);
  return h < 24 ? `${h} h ${m % 60} min` : `${Math.round(h / 24)} days`;
}

function size(b: number): string {
  const units = ["B", "KB", "MB", "GB", "TB", "PB"];
  let i = 0;
  while (b >= 1000 && i < units.length - 1) {
    b /= 1024;
    i++;
  }
  return `${b.toFixed(b < 10 && i ? 1 : 0)} ${units[i]}`;
}

/** Someone or something with a sheet. */
export type Subject = Villager | Landmark;

export class CharacterSheet {
  /** Names a container, with its system if there are several. */
  who = (s: Subject): string => s.name;
  private openId: string | null = null;
  private subject: Subject | null = null;
  private body = el("div");
  private portrait = el("canvas");
  private opener: Element | null = null;

  constructor(private root: HTMLElement, private art: Art) {
    const close = el("button", "close", "✕");
    close.setAttribute("aria-label", "Close");
    close.addEventListener("click", () => this.close());
    root.appendChild(this.body);
    root.appendChild(close);
  }

  get isOpen(): boolean { return this.openId !== null; }

  open(v: Subject): void {
    this.opener = document.activeElement;
    this.openId = v.id;
    this.render(v);
    this.root.hidden = false;
    (this.root.querySelector(".close") as HTMLElement).focus();
  }

  close(): void {
    if (!this.isOpen) return;
    this.openId = this.subject = null;
    this.root.hidden = true;
    if (this.opener instanceof HTMLElement) this.opener.focus();
  }

  /** Refreshes the open sheet, or closes it if the container is gone. */
  update(all: Subject[]): void {
    if (!this.isOpen) return;
    const v = all.find((x) => x.id === this.openId);
    if (v) this.render(v);
    else this.close();
  }

  drawPortrait(now: number): void {
    const s = this.subject;
    if (!s) return;
    const ctx = this.portrait.getContext("2d")!;
    ctx.clearRect(0, 0, this.portrait.width, this.portrait.height);
    if (isLandmark(s)) {
      building(ctx, this.art, s, 0, 0, now);
      boards(ctx, s, 0, 0);
      signals(ctx, s, 0, 0, now);
      return;
    }
    const c = this.art.pack.characters[s.character]!;
    drawFrame(ctx, this.art, c, s.state, now, 0, 0, false);
  }

  private render(s: Subject): void {
    this.subject = s;
    this.body.textContent = "";
    if (isLandmark(s)) this.landmark(s);
    else this.villager(s);
    this.drawPortrait(performance.now());
  }

  private head(name: string, below: string, className: string, [w = 0, h = 0]: number[]): void {
    this.portrait.width = w;
    this.portrait.height = h;
    this.portrait.className = className;
    const head = el("div", "head");
    const names = el("div");
    const title = el("h1", "", name);
    title.id = "sheet-title";
    names.appendChild(title);
    names.appendChild(el("p", "", below));
    head.appendChild(this.portrait);
    head.appendChild(names);
    this.body.appendChild(head);
  }

  private facts(rows: [string, string][]): void {
    const facts = el("dl");
    for (const [k, val] of rows) {
      facts.appendChild(el("dt", "", k));
      facts.appendChild(el("dd", "", val));
    }
    this.body.appendChild(facts);
  }

  private landmark(l: Landmark): void {
    this.head(l.name, this.who(l), "building", [80, 74]);
    const state = el("p", "state " + l.level);
    state.appendChild(el("b", "", l.condition));
    state.appendChild(document.createTextNode(" · " + l.reason));
    this.body.appendChild(state);
    if (l.hint) this.body.appendChild(el("p", "also", l.hint));

    const percent = (p: number | null): Gauge => ({ left: p, text: p === null ? "—" : `${Math.round(p)}% used` });
    const disk = percent(l.percent);
    if (l.usedBytes !== null && l.totalBytes !== null) disk.text = `${size(l.usedBytes)} of ${size(l.totalBytes)}`;
    const high = l.percent !== null && l.percent >= 90;
    if (l.type === "storage") {
      const t = l.trend;
      this.used("Used", disk, high);
      this.facts([
        ["Full", l.percent === null ? "—" : `${l.percent.toFixed(1)}%`],
        ["Trend", t ? `${t.changeBytes < 0 ? "-" : "+"}${size(Math.abs(t.changeBytes))} in ${t.days} ${t.days === 1 ? "day" : "days"}` : "—"],
        ["Source", l.source],
      ]);
      return;
    }
    this.used("CPU ", percent(l.cpuPercent), false); // as wide as "Disk"
    this.used("RAM ", percent(l.memoryPercent), l.memoryPercent !== null && l.memoryPercent >= 90);
    this.used("Disk", disk, high);
    if (l.uptimeSeconds !== null) {
      const days = Math.floor(l.uptimeSeconds / 86400);
      const sign = el("p", "days");
      sign.appendChild(el("b", "", String(days)));
      sign.appendChild(document.createTextNode(` ${days === 1 ? "day" : "days"} since last restart`));
      this.body.appendChild(sign);
    }
    this.facts([["Uptime", uptime(l.uptimeSeconds)], ["Source", l.source]]);
  }

  /** A gauge that fills up, unlike the villagers' which run out. */
  private used(label: string, g: Gauge, bad: boolean): void {
    this.gauge(label, "used", g, bad, 0);
  }

  private villager(v: Villager): void {
    const c = this.art.pack.characters[v.character]!;
    this.head(c.title, this.who(v), "", c.frame);
    const state = el("p", "state " + v.state);
    state.appendChild(el("b", "", v.state));
    state.appendChild(document.createTextNode(" · " + v.reason));
    this.body.appendChild(state);

    const others = v.conditions.filter((s) => s !== v.state);
    if (others.length) this.body.appendChild(el("p", "also", "Also: " + others.join(", ")));
    if (v.updateAvailable) this.body.appendChild(el("p", "also", "! Image update available"));

    this.gauge("HP", "hp", v.sheet.hp, isProblem(v.state));
    this.gauge("MP", "mp", v.sheet.mp, false);
    this.gauge("SP", "sp", v.sheet.sp, false);

    if (v.sheet.downloads) this.downloads(v.sheet.downloads);

    this.facts([["Network", network(v.sheet.netBytesPerSec)], ["Uptime", uptime(v.sheet.uptimeSeconds)], ["Image", v.sheet.image]]);
  }

  private downloads(d: Downloads): void {
    const box = el("div", "downloads");
    const line = (text: string) => box.appendChild(el("p", "", text));
    this.body.appendChild(box);
    if (!d.known) {
      line("Downloads: no answer from the app");
      return;
    }
    if (d.status === "idle" || (d.percent === null && !d.title && d.status === "paused")) {
      line(d.status === "idle" ? "No downloads" : "Downloads are paused");
      return;
    }
    line(d.title || "A parcel");
    const parts = [d.percent === null ? "—" : `${Math.floor(d.percent)}%`];
    if (d.status !== "downloading") parts.push(d.status);
    else if (d.secondsLeft !== null) parts.push(remaining(d.secondsLeft) + " left");
    box.appendChild(this.gauge("DL", "load", { left: d.percent, text: parts.join(" · ") }, false, 0));
    line(`Speed ${network(d.bytesPerSec)} · ${d.waiting === null ? "—" : d.waiting} waiting`);
  }

  private gauge(label: string, kind: string, g: Gauge, bad: boolean, low = 15): HTMLElement {
    const row = el("div", "gauge");
    const bar = el("div", `bar ${kind}`);
    if (g.left === null) {
      bar.className += " unknown";
    } else {
      if (bad || g.left <= low && low > 0) bar.className += " low";
      const fill = el("i");
      fill.style.width = `${g.left}%`;
      bar.appendChild(fill);
    }
    row.appendChild(el("b", label.length > 3 ? "wide" : "", label));
    row.appendChild(bar);
    row.appendChild(el("span", "", g.text));
    this.body.appendChild(row);
    return row;
  }
}
