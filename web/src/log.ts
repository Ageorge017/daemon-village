import { getEvents, isProblem, type EventKind, type LogEvent, type State } from "./api";
import { el } from "./dom";

const KEEP = 500; // the server's own limit

const alsoTrouble: EventKind[] = ["fog", "down", "high", "full", "boarded", "setback"];
const isTrouble = (k: EventKind): boolean => isProblem(k as State) || alsoTrouble.indexOf(k) >= 0;

function day(ms: number, now: Date): string {
  const d = new Date(ms);
  const midnight = (x: Date) => new Date(x.getFullYear(), x.getMonth(), x.getDate()).getTime();
  const ago = Math.round((midnight(now) - midnight(d)) / 86400000);
  if (ago === 0) return "Today";
  if (ago === 1) return "Yesterday";
  return d.toLocaleDateString([], { weekday: "short", day: "numeric", month: "short" });
}

export function clock(ms: number): string {
  const d = new Date(ms);
  return `${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}`;
}

/** Keeps a copy of the server's quest log and shows it in a window. */
export class QuestLog {
  private events: LogEvent[] = []; // oldest first
  private loaded = false;
  private busy = false;
  private onlyTrouble = false;
  /** Names a container, with its system if there are several. */
  who = (e: LogEvent): string => e.name;
  private list = el("div", "entries");

  constructor(private root: HTMLElement, private titles: boolean, private onNews: (news: LogEvent[]) => void) {
    const title = el("h1", "", "Quest log");
    title.id = "log-title";
    root.appendChild(title);

    const label = el("label", "filter");
    const box = el("input");
    box.type = "checkbox";
    box.addEventListener("change", () => {
      this.onlyTrouble = box.checked;
      this.render();
    });
    label.appendChild(box);
    label.appendChild(document.createTextNode(" Only trouble"));
    root.appendChild(label);
    root.appendChild(this.list);

    const close = el("button", "close", "✕");
    close.setAttribute("aria-label", "Close");
    close.addEventListener("click", () => this.close());
    root.appendChild(close);
  }

  get isOpen(): boolean { return !this.root.hidden; }

  open(): void {
    this.root.hidden = false;
    this.render();
    this.list.scrollTop = 0;
    (this.root.querySelector(".close") as HTMLElement).focus();
  }

  close(): void { this.root.hidden = true; }

  /** Fetches what is new, if the server says there is anything. */
  async sync(latest: number): Promise<void> {
    const have = this.events.length ? this.events[this.events.length - 1]!.id : 0;
    if (this.busy || (this.loaded && latest <= have)) return;
    this.busy = true;
    try {
      const news = (await getEvents(have, this.titles)).events;
      // An entry that repeats comes back under a new id and replaces the old one.
      const key = (e: LogEvent) => [e.hostId, e.name, e.kind, e.firstMs].join("\n");
      const replaced = new Set(news.map(key));
      this.events = this.events.filter((e) => !replaced.has(key(e))).concat(news).slice(-KEEP);
      const first = !this.loaded;
      this.loaded = true;
      if (news.length && this.isOpen) this.render();
      if (news.length && !first) this.onNews(news);
    } finally {
      this.busy = false;
    }
  }

  private render(): void {
    const scroll = this.list.scrollTop;
    this.list.textContent = "";
    const now = new Date();
    let heading = "";
    const shown = this.events.filter((e) => !this.onlyTrouble || isTrouble(e.kind)).reverse();
    for (const e of shown) {
      const d = day(e.atMs, now);
      if (d !== heading) {
        this.list.appendChild(el("h2", "", d));
        heading = d;
      }
      const entry = el("div", isTrouble(e.kind) ? "entry trouble" : "entry");
      entry.appendChild(el("p", "", e.text + (e.count > 1 ? ` ×${e.count}` : "")));
      const when = e.count > 1 ? `${clock(e.firstMs)}–${clock(e.atMs)}` : clock(e.atMs);
      entry.appendChild(el("small", "", `${when} · ${this.who(e)} · ${e.detail}`));
      this.list.appendChild(entry);
    }
    if (!shown.length) {
      this.list.appendChild(el("p", "", this.onlyTrouble ? "No trouble on record." : "All quiet. Nothing has happened yet."));
    }
    this.list.scrollTop = scroll;
  }
}
