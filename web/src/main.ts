import { getPack, getState, isProblem, waitingFor, type Snapshot, type Village, type Villager } from "./api";
import { Camera } from "./camera";
import { clockMinutes, lightAt } from "./daylight";
import { buildDevControl } from "./dev";
import { drawEdgeMark, edgeMarks, markAt, type EdgeMark } from "./edges";
import { listen } from "./input";
import { Guide, Kiosk } from "./kiosk";
import { isLandmark } from "./landmarks";
import { clock, QuestLog } from "./log";
import { Scene } from "./scene";
import { CharacterSheet, type Subject } from "./sheet";
import { loadArt } from "./sprites";

const FRAME_MS = 100; // 10 fps
const POLL_MS = 10_000;
const LOST_AFTER_MS = 25_000; // two missed polls
const ALARM_AFTER_MS = 60_000; // the same as in internal/village
const RETRY_MS = 15_000;
const KIOSK_SHEET_MS = 60_000;
const SAVED = "daemon-village-view";

/** Each display chooses kiosk mode for itself, with ?kiosk in the address. */
const inKiosk = /[?&]kiosk\b/.test(location.search);

/** Whoever walks past a wall display need not know what people watch. */
const showTitles = !inKiosk || /[?&]titles\b/.test(location.search);

const $ = (id: string): HTMLElement => document.getElementById(id)!;
const stage = $("stage");
const view = $("view") as HTMLCanvasElement;
const tag = $("tag");
const alertBar = $("alert");
const camera = new Camera();
const dpr = (): number => window.devicePixelRatio || 1;

/**
 * Text, windows and buttons have their own scale, which follows the screen and
 * not the zoom. Everything is a whole number of screen pixels, so that it stays
 * crisp at 125% too.
 */
function fit(): void {
  const d = dpr();
  const w = Math.round(window.innerWidth * d);
  const h = Math.round(window.innerHeight * d);
  const n = Math.max(1, Math.floor(Math.min(w / 256, h / 224)));
  const set = (name: string, px: number) => document.documentElement.style.setProperty(name, `${px / d}px`);
  set("--px", n);
  set("--middle", Math.floor(w / 2));
  // The font is 8 dots tall, and a dot is a whole number of screen pixels.
  const least = Math.ceil(1.34 * d - 0.1);
  const dots = (name: string, k: number) => set(name, 8 * Math.max(least, Math.round(k)));
  dots("--text", 0.5 * n);
  dots("--title", 0.5 * n + 1);
  dots("--banner", 0.75 * n);
  camera.resize(w, h, n, d);
}

function setText(e: HTMLElement, text: string): void {
  if (e.textContent !== text) e.textContent = text;
}

async function start(): Promise<void> {
  const art = await loadArt(await getPack());
  // The name signs need the font before they are drawn.
  if (document.fonts) await Promise.all(["8px", "bold 8px"].map((f) => document.fonts.load(`${f} "Daemon Village"`))).catch(() => undefined);
  const ctx = view.getContext("2d")!;
  const scene = new Scene(ctx, art);
  const sheet = new CharacterSheet($("sheet"), art);
  const forced = new Map<string, string>();

  const kiosk = new Kiosk($("shade"), $("news"));
  const guide = new Guide();
  const log = new QuestLog($("log"), showTitles, (news) => { if (inKiosk) kiosk.announce(news, log.who); });
  $("tools").hidden = inKiosk;

  let snapshot: Snapshot | null = null;
  let trying = ""; // an errand, for --dev
  let villages: Village[] = [];
  let lastNews = Date.now(); // wall clock of the last good answer, or of the start
  let request = 0;
  let hoverId: string | null = null;
  let frameTimer = 0;
  let pollTimer = 0;
  let lastFrame = 0;
  let redraw = 0;
  let marks: EdgeMark[] = [];
  let visited = "";
  let placed = false;

  const systemOf = (hostId: string): string => {
    const v = villages.find((x) => x.hostId === hostId);
    return villages.length > 1 && v ? ` (${v.name})` : "";
  };
  log.who = (e) => e.name + systemOf(e.hostId);
  const home = (s: Subject): Village | undefined =>
    villages.find((x) => (isLandmark(s) ? x.landmarks : x.villagers as Subject[]).some((y) => y.id === s.id));
  const nameOf = (s: Subject): string => {
    const at = home(s);
    return s.name + (at ? systemOf(at.hostId) : "");
  };
  sheet.who = (s) => {
    const at = isLandmark(s) && home(s);
    return at ? at.name : nameOf(s);
  };
  const everyone = (): Villager[] => villages.reduce((out: Villager[], v) => out.concat(v.villagers), []);

  const subjects = (): Subject[] => (scene.landmarks as Subject[]).concat(everyone());

  /** Keeps the banner to one line, so it cannot cover the villagers. */
  const names = (vs: { who: string }[]): string => {
    const shown = vs.slice(0, 2).map((v) => v.who).join(", ");
    return vs.length > 2 ? `${shown} +${vs.length - 2} more` : shown;
  };

  async function poll(): Promise<void> {
    const mine = ++request;
    try {
      const errand = trying;
      trying = "";
      const snap = await getState(forced, errand, showTitles);
      if (mine !== request) return; // a newer request replaced this one
      if (snap.villages.length) lastNews = Date.now(); // a server that knows nothing is no news
      if (inKiosk && snapshot && snapshot.build !== snap.build) location.reload();
      snapshot = snap;
      villages = snap.villages;
      scene.update(villages, performance.now());
      scene.hear(snapshot.errands, performance.now());
      camera.setBounds(scene.world.bounds);
      if (!placed && villages.length) openingView();
      sheet.update(subjects());
      if (snap.dev && !inKiosk && villages.length) buildDevControl($("dev"), villages, forced, poll, (e) => { trying = e; poll(); });
      await log.sync(snap.latestEventId);
    } catch (e) {
      console.warn("No news from the village:", e);
    }
  }

  /** The view this browser had last time, or everything, or else the first homes. */
  function openingView(): void {
    placed = true;
    if (inKiosk) return;
    try {
      const old = JSON.parse(localStorage.getItem(SAVED) || "null");
      if (old && [old.x, old.y, old.scale].every((n) => typeof n === "number" && isFinite(n))) {
        camera.scale = Math.max(camera.smallest, Math.min(camera.largest, Math.round(old.scale)));
        camera.glide(old.x, old.y, 0);
        return;
      }
    } catch { /* storage is off or damaged */ }
    const { bounds } = scene.world;
    const scale = Math.max(camera.fitting(bounds), camera.readable);
    camera.scale = scale;
    camera.glide(bounds.x, bounds.y, 0);
  }

  let saving = 0;
  /** After any change of view: draws at once, since 10 fps feels slow under a finger. */
  function moved(byHand = true): void {
    if (!redraw) redraw = requestAnimationFrame(() => { redraw = 0; frame(); });
    if (!byHand) return;
    kiosk.tap();
    guide.pause();
    if (inKiosk) return;
    clearTimeout(saving);
    saving = window.setTimeout(() => {
      try {
        localStorage.setItem(SAVED, JSON.stringify({ ...camera.goal, scale: camera.scale }));
      } catch { /* it just will not be remembered */ }
    }, 500);
  }

  function goTo(id: string): void {
    const t = scene.troubles().find((x) => x.id === id);
    if (!t) return;
    visited = id;
    camera.scale = Math.max(camera.scale, camera.readable);
    camera.glide(t.box.x + t.box.w / 2, t.box.y + t.box.h / 2);
    moved();
  }

  function visitNext(): void {
    const ids = scene.troubles().map((t) => t.id);
    if (ids.length) goTo(ids[(ids.indexOf(visited) + 1) % ids.length]!);
  }

  function showAlert(): void {
    interface Problem { who: string; reason: string; all?: string }
    const bad = scene.landmarks.filter((l) => l.level === "critical");
    const down = scene.lost ? [] : villages.filter((v) => bad.some((l) => l.condition === "down" && home(l) === v));
    const stale = scene.lost ? villages : villages.filter((v) => v.stale && !v.paused && down.indexOf(v) < 0);
    const clear = scene.lost ? [] : villages.filter((v) => !v.stale);
    const inTrouble = (vs: Village[]) => vs.reduce((out: Problem[], v) =>
      out.concat(v.villagers.map((x): Problem | null => {
        const waiting = waitingFor(x, clear);
        if (!waiting.length) return isProblem(x.state) ? { who: nameOf(x), reason: x.reason } : null;
        const title = (y: Villager) => art.pack.characters[y.character]!.title;
        const lack = x.roles.indexOf("tunnel") >= 0 ? "reach the outside" : "work";
        return { who: nameOf(x), reason: x.reason, all: `${title(x)} down: ${names(waiting.map((y) => ({ who: title(y) })))} can't ${lack}` };
      }).filter((p): p is Problem => !!p)), []);
    const problems = bad.filter((l) => l.condition === "down").map((l): Problem => ({ who: home(l)!.name, reason: l.reason }))
      .concat(bad.filter((l) => l.type === "storage" && clear.indexOf(home(l)!) >= 0).map((l) => ({ who: nameOf(l), reason: l.reason })), inTrouble(clear));
    const quiet = stale.length > 0 || !villages.length;
    const red = problems.length > 0 || bad.length > 0 || scene.alarm;
    stage.className = red ? "problem" : "";
    alertBar.className = red ? "" : "stale";
    alertBar.hidden = !problems.length && !quiet;
    const systems = stale.map((v) => v.name).join(", ");
    if (problems.length) {
      setText(alertBar, (problems.length === 1
        ? problems[0]!.all || `${problems[0]!.who}: ${problems[0]!.reason}`
        : `${problems.length} in trouble: ${names(problems)}`) + (stale.length ? ` · no news from ${systems}` : ""));
    } else if (quiet) {
      const before = inTrouble(stale);
      const last = before.length ? ` · last seen in trouble: ${names(before)}` : "";
      setText(alertBar, stale.length
        ? `No news${villages.length > 1 ? ` from ${systems}` : ""} since ${clock(Math.min(...stale.map((v) => v.observedAtMs)))}${last}`
        : "No news from the village yet");
    }
  }

  function showTag(): void {
    const v = hoverId !== null && subjects().find((x) => x.id === hoverId);
    const at = v && scene.feet(v.id);
    tag.hidden = !at || inKiosk || sheet.isOpen || log.isOpen || !$("curse").hidden;
    if (!v || !at) return;
    setText(tag, isLandmark(v) ? nameOf(v) : `${art.pack.characters[v.character]!.title} (${nameOf(v)})`);
    const p = camera.toScreen(at.x, at.y + 3);
    tag.style.left = `${Math.round(p.x) / dpr()}px`;
    tag.style.top = `${Math.round(p.y) / dpr()}px`;
  }

  /** Signs at the edge are as large as at the interface's own scale. */
  const markSize = (): number => Math.max(1, Math.round(Math.max(camera.base, camera.readable) / camera.scale));

  function frame(): void {
    const now = performance.now();
    const dt = Math.min(0.25, (now - lastFrame) / 1000);
    lastFrame = now;
    const silence = Date.now() - lastNews;
    const before = scene.lost;
    const calm = !scene.alarm;
    scene.lost = !villages.length || silence > LOST_AFTER_MS;
    scene.alarm = silence >= ALARM_AFTER_MS;
    if (scene.lost !== before || scene.alarm === calm) sheet.update(subjects());
    scene.cursed = !!snapshot && snapshot.rawSocket;
    scene.light = lightAt(snapshot && snapshot.daylight, clockMinutes());
    showAlert();
    if (inKiosk) {
      kiosk.update(villages, scene.alarm || scene.landmarks.some((l) => l.level === "critical"), snapshot && snapshot.kiosk);
      if (kiosk.sinceTap > KIOSK_SHEET_MS) {
        sheet.close();
        $("curse").hidden = true;
      }
      if (villages.length) guide.update(camera, scene.world, scene.troubles());
    }
    camera.tick(now);

    const seen = camera.view();
    if (view.width !== seen.w || view.height !== seen.h) {
      view.width = seen.w;
      view.height = seen.h;
    }
    const d = dpr();
    view.style.width = `${(seen.w * camera.scale) / d}px`;
    view.style.height = `${(seen.h * camera.scale) / d}px`;
    view.style.left = `${(seen.x * camera.scale - camera.left) / d}px`;
    view.style.top = `${(seen.y * camera.scale - camera.top) / d}px`;
    scene.draw(now, dt, seen);

    // Trouble beyond the screen, or under the banner and buttons, gets a sign at the edge.
    const top = inKiosk ? 0 : $("tools").offsetHeight + $("tools").offsetTop;
    const bottom = alertBar.hidden ? 0 : alertBar.offsetHeight;
    const from = camera.toMap(0, top * d);
    const to = camera.toMap(camera.width, camera.height - bottom * d);
    const k = markSize();
    marks = edgeMarks({ x: from.x, y: from.y, w: to.x - from.x, h: to.y - from.y }, scene.troubles(), k);
    ctx.save();
    ctx.translate(-seen.x, -seen.y);
    for (const m of marks) drawEdgeMark(ctx, m, k, now);
    ctx.restore();

    // The warning about the socket stays in sight wherever the camera is.
    const reminder = $("open-curse");
    const post = scene.curse;
    reminder.hidden = !post || (post.x >= from.x && post.y >= from.y && post.x + post.w <= to.x && post.y + post.h <= to.y);
    if (inKiosk) reminder.style.marginTop = `${(Math.abs(camera.drift.x) % 24) / d}px`; // against burn-in

    sheet.drawPortrait(now);
    showTag();
    if (camera.gliding) moved(false);
  }

  function setRunning(): void {
    clearInterval(frameTimer);
    clearInterval(pollTimer);
    if (document.hidden) return;
    poll();
    pollTimer = window.setInterval(poll, POLL_MS);
    frameTimer = window.setInterval(frame, FRAME_MS);
  }

  const onMap = (e: MouseEvent) => camera.toMap(e.clientX * dpr(), e.clientY * dpr());
  function subjectAt(e: MouseEvent): Subject | null {
    const p = onMap(e);
    // At least a finger's width, however far away.
    return scene.hit(p.x, p.y, Math.min(36, (20 * dpr()) / camera.scale)) || scene.landmarkAt(p.x, p.y);
  }

  const input = listen(view, camera, () => {
    hoverId = null;
    moved();
  });
  view.addEventListener("mousemove", (e) => {
    const v = e.buttons ? null : subjectAt(e);
    const p = onMap(e);
    hoverId = v && v.id;
    view.className = v || markAt(marks, p.x, p.y, markSize()) ? "hot" : "";
  });
  view.addEventListener("mouseleave", () => { hoverId = null; });

  const zoom = (step: number) => { camera.zoom(step); moved(); };
  const showAll = () => { camera.show(scene.world.bounds, camera.smallest); moved(); };
  const curse = $("curse");
  const anyOpen = () => sheet.isOpen || log.isOpen || !curse.hidden;
  const closeAll = () => {
    sheet.close();
    log.close();
    curse.hidden = true;
  };
  const openLog = () => { closeAll(); log.open(); };
  const openCurse = () => {
    closeAll();
    curse.hidden = false;
  };
  $("zoom-in").addEventListener("click", () => zoom(1));
  $("zoom-out").addEventListener("click", () => zoom(-1));
  $("zoom-fit").addEventListener("click", showAll);
  alertBar.addEventListener("click", visitNext);

  document.addEventListener("click", (e) => {
    const target = e.target as Node;
    kiosk.tap();
    guide.pause();
    if ($("curse").querySelector(".close") === target) return closeAll();
    if (target === $("open-curse")) return openCurse();
    if ($("sheet").contains(target) || $("log").contains(target) || $("curse").contains(target) || $("dev").contains(target)) return;
    if (target === $("open-log") && !log.isOpen) return openLog();
    if (target !== view && target !== $("open-log")) return;
    if (target === view && input.wasDrag()) return;
    if (anyOpen()) return closeAll();
    const mouse = e as MouseEvent;
    const p = onMap(mouse);
    const mark = markAt(marks, p.x, p.y, markSize());
    const v = mark ? null : subjectAt(mouse);
    const { curse } = scene;
    if (mark) goTo(mark.nearest.id);
    else if (curse && p.x >= curse.x && p.y >= curse.y && p.x < curse.x + curse.w && p.y < curse.y + curse.h) openCurse();
    else if (v) sheet.open(v);
  });
  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape") closeAll();
    if (inKiosk || e.ctrlKey || e.metaKey || e.altKey || e.target instanceof HTMLSelectElement) return;
    if (e.key === "l" || e.key === "L") {
      if (log.isOpen) log.close();
      else openLog();
    }
    if (anyOpen()) return; // the arrows scroll the window
    const step = Math.round(Math.min(camera.width, camera.height) / 5);
    const way = ({ ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] } as { [key: string]: number[] })[e.key];
    if (way) {
      e.preventDefault();
      camera.pan(way[0]! * step, way[1]! * step);
      moved();
    } else if (e.key === "+" || e.key === "=") zoom(1);
    else if (e.key === "-") zoom(-1);
    else if (e.key === "0") showAll();
  });
  window.addEventListener("resize", () => moved(false));
  document.addEventListener("visibilitychange", setRunning);
  setRunning();
}

/** Keeps trying, so a wall display recovers if it wakes before the server. */
function boot(): void {
  start().then(() => { stage.setAttribute("data-ready", ""); }, (e) => {
    console.error(e);
    alertBar.hidden = false;
    alertBar.textContent = "The village could not load. Trying again soon.";
    setTimeout(boot, RETRY_MS);
  });
}

if (inKiosk) document.body.className = "kiosk";
fit();
window.addEventListener("resize", fit);
boot();
