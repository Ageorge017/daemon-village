// Mirrors internal/model and internal/pack. fixture.gen.ts, written by a Go
// test, makes "tsc" fail if the two sides drift apart.

export type State = "idle" | "busy" | "heavy" | "sick" | "dizzy" | "fainting" | "asleep" | "blocked";

export interface Gauge { left: number | null; text: string }

export interface Sheet {
  hp: Gauge;
  mp: Gauge;
  sp: Gauge;
  netBytesPerSec: number | null;
  uptimeSeconds: number | null;
  image: string;
  /** Null if nobody reads the queue of this app. */
  downloads: Downloads | null;
}

/** The queue of a downloader. */
export interface Downloads {
  /** False while the app does not answer. */
  known: boolean;
  /** "downloading", "paused", "waiting" or "idle". */
  status: string;
  /** Empty if titles are hidden. */
  title: string;
  percent: number | null;
  secondsLeft: number | null;
  bytesPerSec: number | null;
  /** Besides the current one. */
  waiting: number | null;
}

export interface Villager {
  id: string;
  name: string;
  character: string;
  home: string;
  /** Counts from 0; layout.ts turns it into a place. */
  plot: number;
  state: State;
  /** The state is a guess: nothing reports this container. */
  missing: boolean;
  reason: string;
  conditions: State[];
  updateAvailable: boolean | null;
  /** The parts it can play in errands. */
  roles: string[];
  /** The ID of the first cause, if the state is blocked. */
  blockedBy: string;
  /** The IDs of those it works with. */
  links: string[];
  sheet: Sheet;
}

export type Level = "normal" | "warning" | "high" | "critical" | "unknown";
export type Condition = "up" | "down" | "paused" | "lost" | "in use" | "boarded";

/** A building for a machine or its storage. */
export interface Landmark {
  id: string;
  type: "host" | "storage";
  name: string;
  art: string;
  side: "left" | "right";
  /** Counts from 1, at the top. */
  slot: number;
  /** Far is across a river. */
  bank: "near" | "far";
  condition: Condition;
  level: Level;
  reason: string;
  hint: string;
  source: string;
  percent: number | null;
  usedBytes: number | null;
  totalBytes: number | null;
  trend: { changeBytes: number; days: number } | null;
  cpuPercent: number | null;
  memoryPercent: number | null;
  uptimeSeconds: number | null;
}

export interface Village {
  hostId: string;
  name: string;
  stale: boolean;
  /** Stale on purpose. */
  paused: boolean;
  observedAtMs: number;
  villagers: Villager[];
  landmarks: Landmark[];
}

/** Null means it is always day. */
export interface DaylightSettings { sunrise: string; sunset: string }

/** The wall display's settings, on the display's own clock. */
export interface KioskSettings { dimFrom: string; dimTo: string; dimPercent: number }

export interface Snapshot {
  source: string;
  dev: boolean;
  /** Changes when the server's files do. */
  build: string;
  /** The Docker socket has no proxy in front of it. */
  rawSocket: boolean;
  latestEventId: number;
  kiosk: KioskSettings | null;
  daylight: DaylightSettings | null;
  villages: Village[];
  errands: Errand[];
}

/** Something villagers act out because of a real event. */
export interface Errand {
  id: number;
  atMs: number;
  /** When the answer was sent. */
  ageMs: number;
  /** More than one makes a stack. */
  count: number;
  trouble: boolean;
  steps: ErrandStep[];
}

export interface ErrandStep {
  do: string;
  /** The ID of a villager. */
  who: string;
  /** The ID of a villager or landmark, "home", "away" or empty. */
  to: string;
  item: string;
  /** 0 leaves it to the display. */
  seconds: number;
}

export type EventKind = "fainting" | "dizzy" | "sick" | "recovered" | "heavy" | "eased" | "asleep" | "woke"
  | "missing" | "blocked" | "update" | "updated" | "arrived" | "left" | "fog" | "clear"
  | "down" | "up" | "rebooted" | "filling" | "high" | "full" | "room" | "boarded" | "reopened"
  | "errand" | "setback";

export interface LogEvent {
  id: number;
  firstMs: number;
  atMs: number;
  count: number;
  hostId: string;
  name: string;
  kind: EventKind;
  text: string;
  detail: string;
}

export interface Events { events: LogEvent[] }

export interface Animation { frames: number[]; fps: number; loop?: boolean }

export interface Character {
  title: string;
  sheet: string;
  frame: number[];
  anchor: number[];
  defaultHome: string;
  animations: { [state in State | "walk"]?: Animation };
  phrases?: { [kind in EventKind]?: string[] };
}

export interface Moving { sheet: string; frame: number[]; frames: number[]; fps: number }

/** Moves while the villager is busy, or always. */
export interface Scenery extends Moving { at: number[]; always?: boolean }

export interface Home {
  picture: string;
  lights?: string;
  work: number[];
  sleep: number[];
  wander: number[];
  scenery?: Scenery[];
  trees?: number[][];
}

export interface LandmarkArt {
  sheet: string;
  states: { [state in "normal" | "warning" | "critical" | "unknown"]?: Animation };
  lights?: string;
  fill?: { sheet: string; frame: number[]; at: number[] };
}

export interface LandArt {
  ground: string;
  street?: string;
  lane?: string;
  river?: Moving;
  bridge?: string;
  trees?: Moving[];
}

export interface Pack {
  format: number;
  name: string;
  license: string;
  authors: string[];
  characters: { [id: string]: Character };
  genericCharacters: string[];
  plot: number[];
  homes: { [id: string]: Home };
  landmarks?: { [id: string]: LandmarkArt };
  land: LandArt;
}

/** Everyone who waits for v. They make even a normal stop a problem. */
export const waitingFor = (v: Villager, villages: Village[]): Villager[] =>
  villages.reduce((out: Villager[], x) => out.concat(x.villagers.filter((w) => w.blockedBy === v.id)), []);

export const isProblem = (s: State): boolean => s === "fainting" || s === "dizzy" || s === "sick";

async function getJSON<T>(url: string): Promise<T> {
  const res = await fetch(url);
  if (!res.ok) throw new Error(`${url}: ${res.status}`);
  return res.json();
}

export const getPack = (): Promise<Pack> => getJSON("pack/pack.json");

/** Without titles, the server leaves out the names of films and series. */
export const getEvents = (after: number, titles: boolean): Promise<Events> =>
  getJSON(`api/v1/events?after=${after}${titles ? "" : "&titles=hide"}`);

/** errand is one to try out, such as "import.completed:10".
 * forced maps a container name or landmark ID to a state or level; only a --dev server accepts it. */
export function getState(forced: Map<string, string>, errand: string, titles: boolean): Promise<Snapshot> {
  const query = Array.from(forced, ([name, state]) => `force=${encodeURIComponent(`${name}:${state}`)}`);
  if (!titles) query.push("titles=hide");
  if (errand) query.push(`errand=${encodeURIComponent(errand)}`);
  return getJSON("api/v1/state" + (query.length ? "?" + query.join("&") : ""));
}
