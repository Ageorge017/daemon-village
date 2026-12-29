import type { Camera } from "./camera";

const SLOP = 6; // CSS pixels a finger may move and still be tapping
const WHEEL_STEP = 60;

/** Lets people drag, scroll, pinch and zoom. Uses mouse and touch events, which old tablets have too. */
export function listen(view: HTMLElement, camera: Camera, moved: () => void): { wasDrag: () => boolean } {
  const dpr = () => window.devicePixelRatio || 1;
  let last: { x: number; y: number } | null = null;
  let travelled = 0;
  let pinch = 0;
  let wheel = 0;

  const begin = (x: number, y: number) => {
    last = { x, y };
    travelled = 0;
    pinch = 0;
  };
  const drag = (x: number, y: number) => {
    if (!last) return;
    const dx = last.x - x;
    const dy = last.y - y;
    if (travelled < SLOP && Math.abs(dx) + Math.abs(dy) < SLOP) return; // measured from where it began
    travelled = SLOP;
    last = { x, y };
    camera.pan(dx * dpr(), dy * dpr());
    moved();
  };

  view.addEventListener("mousedown", (e) => { if (e.button === 0) begin(e.clientX, e.clientY); });
  window.addEventListener("mousemove", (e) => {
    if (last && !(e.buttons & 1)) last = null; // let go outside the window
    drag(e.clientX, e.clientY);
  });
  window.addEventListener("mouseup", () => { last = null; });

  const apart = (t: TouchList) => Math.sqrt((t[0]!.clientX - t[1]!.clientX) ** 2 + (t[0]!.clientY - t[1]!.clientY) ** 2);
  view.addEventListener("touchstart", (e) => {
    if (e.touches.length === 1) begin(e.touches[0]!.clientX, e.touches[0]!.clientY);
    else if (e.touches.length === 2) {
      last = null;
      travelled = SLOP;
      pinch = apart(e.touches);
    }
  }, { passive: true });
  view.addEventListener("touchmove", (e) => {
    e.preventDefault(); // the page itself never scrolls
    if (e.touches.length === 1) drag(e.touches[0]!.clientX, e.touches[0]!.clientY);
    else if (e.touches.length === 2 && pinch) {
      const now = apart(e.touches);
      const step = now > pinch * 1.25 ? 1 : now < pinch * 0.8 ? -1 : 0;
      if (!step) return;
      pinch = now;
      const [a, b] = [e.touches[0]!, e.touches[1]!];
      camera.zoom(step, ((a.clientX + b.clientX) / 2) * dpr(), ((a.clientY + b.clientY) / 2) * dpr());
      moved();
    }
  }, { passive: false });
  view.addEventListener("touchend", (e) => {
    if (e.touches.length === 1) {
      last = { x: e.touches[0]!.clientX, y: e.touches[0]!.clientY };
      pinch = 0;
    } else if (!e.touches.length) last = null;
  });

  view.addEventListener("wheel", (e) => {
    e.preventDefault(); // or Ctrl + wheel would zoom the page
    const unit = e.deltaMode === 1 ? 20 : e.deltaMode === 2 ? 400 : 1;
    if (e.ctrlKey || e.metaKey) {
      // Trackpads send a pinch as many small steps.
      wheel += e.deltaY * unit * (Math.abs(e.deltaY) < 20 ? 5 : 1);
      if (Math.abs(wheel) < WHEEL_STEP) return;
      camera.zoom(wheel < 0 ? 1 : -1, e.clientX * dpr(), e.clientY * dpr());
      wheel = 0;
    } else {
      const sideways = e.shiftKey && !e.deltaX;
      camera.pan((sideways ? e.deltaY : e.deltaX) * unit * dpr(), (sideways ? 0 : e.deltaY) * unit * dpr());
    }
    moved();
  }, { passive: false });

  return { wasDrag: () => travelled >= SLOP };
}
