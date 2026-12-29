import type { Level, State, Village, Villager } from "./api";

const choices: State[] = ["idle", "busy", "heavy", "asleep", "dizzy", "sick", "fainting"];

const levels: Level[] = ["normal", "warning", "high", "critical", "unknown"];

const events = [
  "download.grabbed", "import.completed", "download.failed", "import.failed", "download.completed",
  "request.created", "request.approved", "request.declined", "request.failed", "search.started",
  "media.available", "playback.started", "playback.stopped", "test",
];

/** The --dev control: pick a state per villager. "live" returns to the script. */
export function buildDevControl(root: HTMLElement, villages: Village[], forced: Map<string, string>, changed: () => void, act: (errand: string) => void): void {
  if (!root.hidden) return;
  root.hidden = false;
  const box = document.createElement("details"); // closed, so that it covers nobody
  const title = document.createElement("summary");
  title.textContent = "DEV: force a state or errand";
  box.appendChild(title);
  root.appendChild(box);
  const label = document.createElement("label");
  label.textContent = "Errand";
  const errands = document.createElement("select");
  errands.id = "try-errand";
  for (const e of ["none", ...events, "import.completed:10"]) {
    const o = document.createElement("option");
    o.value = o.textContent = e;
    errands.appendChild(o);
  }
  errands.addEventListener("change", () => {
    if (errands.value !== "none") act(errands.value);
    errands.value = "none"; // so that the same one can be picked again
  });
  label.appendChild(errands);
  box.appendChild(label);
  const all = villages.reduce((out: Villager[], v) => out.concat(v.villagers), []);
  const add = (key: string, name: string, options: string[]) => {
    const label = document.createElement("label");
    label.textContent = name;
    const select = document.createElement("select");
    select.setAttribute("data-villager", key);
    for (const s of ["live", ...options]) {
      const o = document.createElement("option");
      o.value = o.textContent = s;
      select.appendChild(o);
    }
    select.addEventListener("change", () => {
      if (select.value === "live") forced.delete(key);
      else forced.set(key, select.value);
      changed();
    });
    label.appendChild(select);
    box.appendChild(label);
  };
  for (const v of villages) for (const l of v.landmarks) add(l.id, `${l.name} (${v.name})`, levels);
  for (const v of all) if (!v.missing) add(v.name, v.name, choices); // only containers that exist can be forced
}
