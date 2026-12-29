import { meets, type Rect } from "./layout";
import { board, type Mark } from "./markers";

/** Someone in trouble, and the space that must be visible to see it. */
export interface Trouble { id: string; state: Mark; box: Rect }

/** A sign at the edge of the screen for trouble beyond it. */
export interface EdgeMark { x: number; y: number; dx: number; dy: number; count: number; state: Mark; nearest: Trouble }

const HALF = 11; // half a sign
const REACH = 22; // a sign with its arrow
const severity: Mark[] = ["sick", "dizzy", "full", "fainting", "down"];
const middle = (r: Rect) => ({ x: r.x + r.w / 2, y: r.y + r.h / 2 });
const inside = (r: Rect, v: Rect) => r.x >= v.x && r.y >= v.y && r.x + r.w <= v.x + v.w && r.y + r.h <= v.y + v.h;

/** clear is the part of the map not covered by the banner or buttons; k enlarges the signs. */
export function edgeMarks(clear: Rect, troubles: Trouble[], k: number): EdgeMark[] {
  const c = middle(clear);
  const hw = Math.max(1, clear.w / 2 - REACH * k);
  const hh = Math.max(1, clear.h / 2 - REACH * k);
  const far = troubles.filter((t) => !inside(t.box, clear)).map((t) => {
    const m = middle(t.box);
    return { t, dx: m.x - c.x, dy: m.y - c.y };
  });
  far.sort((a, b) => a.dx * a.dx + a.dy * a.dy - b.dx * b.dx - b.dy * b.dy);
  const marks: EdgeMark[] = [];
  for (const { t, dx, dy } of far) {
    const reach = Math.max(Math.abs(dx) / hw, Math.abs(dy) / hh, 0.001);
    const x = Math.round(c.x + dx / reach);
    const y = Math.round(c.y + dy / reach);
    const near = marks.find((m) => Math.abs(m.x - x) < 34 * k && Math.abs(m.y - y) < 34 * k);
    if (near) {
      near.count++;
      if (severity.indexOf(t.state) > severity.indexOf(near.state)) near.state = t.state;
      continue;
    }
    const length = Math.sqrt(dx * dx + dy * dy) || 1;
    marks.push({ x, y, dx: dx / length, dy: dy / length, count: 1, state: t.state, nearest: t });
  }
  return marks;
}

export function drawEdgeMark(ctx: CanvasRenderingContext2D, m: EdgeMark, k: number, now: number): void {
  ctx.save();
  ctx.translate(m.x, m.y);
  ctx.scale(k, k);
  const bright = Math.floor(now / 500) % 2 === 0;
  // An arrow of shrinking squares, first its outline.
  for (const line of [1, 0]) {
    ctx.fillStyle = line ? "#000" : bright ? "#fff" : "#e02028";
    for (let i = 0; i < 8; i++) {
      const half = 8 - i + line; // each reaches one pixel further than the last
      const reach = (HALF - 7 + 2 * i) / Math.max(Math.abs(m.dx), Math.abs(m.dy));
      ctx.fillRect(Math.round(m.dx * reach) - half, Math.round(m.dy * reach) - half, 2 * half, 2 * half);
    }
  }
  board(ctx, -HALF, -HALF, m.state, now);
  if (m.count > 1) {
    const text = String(m.count);
    ctx.font = "bold 8px 'Daemon Village', monospace";
    const w = Math.ceil(ctx.measureText(text).width) + 3;
    ctx.fillStyle = "#000";
    ctx.fillRect(HALF - 4, -HALF - 5, w + 2, 12);
    ctx.fillStyle = "#f8d030";
    ctx.fillRect(HALF - 3, -HALF - 4, w, 10);
    ctx.fillStyle = "#000";
    ctx.fillText(text, HALF - 1, -HALF + 4);
  }
  ctx.restore();
}

export function markAt(marks: EdgeMark[], x: number, y: number, k: number): EdgeMark | null {
  const spot = { x, y, w: 0.01, h: 0.01 };
  return marks.find((m) => meets(spot, { x: m.x - 18 * k, y: m.y - 18 * k, w: 36 * k, h: 36 * k })) || null;
}
