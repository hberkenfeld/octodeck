// World map for the PSK Reporter view: land outlines and country borders
// (Natural Earth via world-atlas), cities (Natural Earth populated places),
// day/night shading with the greyline, the sun's position, our station and
// the stations that heard us. Zoom with the mouse wheel or the buttons,
// move by dragging.

export type MapPoint = { lat: number; lon: number; label: string; snr?: number; key: string };

// A filled area (e.g. a DXCC entity): rings as flat [lon, lat, …] lists.
// Areas without rings, or too small to see, are drawn as a dot at lat/lon.
// fill null = not filled (land colour).
// stroke draws the outline (e.g. CQ zones), mark adds a red overlay (fill)
// or a red outline (ring), tag is a text at lat/lon (e.g. the zone number).
export type MapArea = {
  key: string; label: string; rings: number[][]; lat: number; lon: number; fill: string | null;
  stroke?: string; mark?: "fill" | "ring"; tag?: string;
};

const MARK_RED = "rgba(230, 45, 45, 0.72)";
const MARK_RED_LINE = "#ff3b3b";

export type MapOptions = { night?: boolean; sun?: boolean; cities?: boolean };

// A prepared area: its path in degrees and whether it needs a dot.
type PreparedArea = MapArea & { path: Path2D | null; dot: boolean };

// Areas smaller than this (degrees of extent) also get a dot.
const DOT_BELOW = 1.2;

const LAT_TOP = 84;
const LAT_BOTTOM = -62;

// Map data, loaded on first use. Lines are flat [lon, lat, lon, lat, …].
type City = [string, number, number, number, number]; // name, lat, lon, min zoom, capital
type MapData = { land: Path2D; borders: Path2D; cities: City[] };
let data: Promise<MapData> | null = null;

// A Path2D in degrees (x = lon + 180, y = LAT_TOP - lat); a jump across the
// date line starts a new sub-path.
function degPath(lines: number[][], close: boolean): Path2D {
  const p = new Path2D();
  for (const l of lines) {
    for (let i = 0; i < l.length; i += 2) {
      const x = l[i] + 180, y = LAT_TOP - l[i + 1];
      if (i === 0 || Math.abs(l[i] - l[i - 2]) > 180) p.moveTo(x, y);
      else p.lineTo(x, y);
    }
    if (close) p.closePath();
  }
  return p;
}

function loadData(): Promise<MapData> {
  data ??= Promise.all([import("./world-land.json"), import("./world-borders.json"), import("./world-cities.json")]).then(
    ([l, b, c]) => ({
      land: degPath(l.default as number[][], true),
      borders: degPath(b.default as number[][], false),
      cities: c.default as unknown as City[],
    }),
  );
  return data;
}

const MAX_ZOOM = 64;

// Sun position (NOAA approximation): subsolar latitude = declination,
// longitude from the UTC time and the equation of time.
export function subsolar(d: Date): { lat: number; lon: number } {
  const start = Date.UTC(d.getUTCFullYear(), 0, 1);
  const doy = Math.floor((d.getTime() - start) / 86400000) + 1;
  const hour = d.getUTCHours() + d.getUTCMinutes() / 60 + d.getUTCSeconds() / 3600;
  const g = ((2 * Math.PI) / 365) * (doy - 1 + (hour - 12) / 24);
  const eqTime = 229.18 * (0.000075 + 0.001868 * Math.cos(g) - 0.032077 * Math.sin(g) - 0.014615 * Math.cos(2 * g) - 0.040849 * Math.sin(2 * g));
  const decl = 0.006918 - 0.399912 * Math.cos(g) + 0.070257 * Math.sin(g) - 0.006758 * Math.cos(2 * g) + 0.000907 * Math.sin(2 * g) -
    0.002697 * Math.cos(3 * g) + 0.00148 * Math.sin(3 * g);
  let lon = -15 * (hour - 12 + eqTime / 60);
  lon = ((lon + 540) % 360) - 180;
  return { lat: (decl * 180) / Math.PI, lon };
}

// Sun elevation in degrees at a place.
function elevation(lat: number, lon: number, sun: { lat: number; lon: number }): number {
  const r = Math.PI / 180;
  const s = Math.sin(lat * r) * Math.sin(sun.lat * r) + Math.cos(lat * r) * Math.cos(sun.lat * r) * Math.cos((lon - sun.lon) * r);
  return Math.asin(Math.max(-1, Math.min(1, s))) / r;
}

// Points of the great circle between two places (for the path lines).
function greatCircle(a: { lat: number; lon: number }, b: { lat: number; lon: number }, n = 48): [number, number][] {
  const r = Math.PI / 180;
  const [la1, lo1, la2, lo2] = [a.lat * r, a.lon * r, b.lat * r, b.lon * r];
  const d = 2 * Math.asin(Math.sqrt(Math.sin((la2 - la1) / 2) ** 2 + Math.cos(la1) * Math.cos(la2) * Math.sin((lo2 - lo1) / 2) ** 2));
  if (d === 0) return [[a.lat, a.lon]];
  const out: [number, number][] = [];
  for (let i = 0; i <= n; i++) {
    const f = i / n;
    const A = Math.sin((1 - f) * d) / Math.sin(d), B = Math.sin(f * d) / Math.sin(d);
    const x = A * Math.cos(la1) * Math.cos(lo1) + B * Math.cos(la2) * Math.cos(lo2);
    const y = A * Math.cos(la1) * Math.sin(lo1) + B * Math.cos(la2) * Math.sin(lo2);
    const z = A * Math.sin(la1) + B * Math.sin(la2);
    out.push([Math.atan2(z, Math.sqrt(x * x + y * y)) / r, Math.atan2(y, x) / r]);
  }
  return out;
}

// Colour for an SNR: strong green, weak red, unknown grey.
export function snrColor(snr?: number): string {
  if (snr === undefined) return "#9aa7b8";
  const v = Math.max(0, Math.min(1, (snr + 24) / 24)); // -24 dB … 0 dB
  const h = Math.round(v * 120);
  return `hsl(${h}, 85%, 55%)`;
}

export class WorldMap {
  private canvas: HTMLCanvasElement;
  private points: MapPoint[] = [];
  private me: { lat: number; lon: number } | null = null;
  private highlight = "";
  private tip: HTMLDivElement;
  // View: zoom factor and the map point (0…1) at the canvas centre.
  private zoom = 1;
  private cx = 0.5;
  private cy = 0.5;
  private drag: { x: number; y: number; cx: number; cy: number; moved: boolean } | null = null;
  private frame = 0;
  private opts: Required<MapOptions>;
  private areas: PreparedArea[] = [];
  private hitCtx: CanvasRenderingContext2D | null = null;
  onPick?: (key: string) => void;

  constructor(canvas: HTMLCanvasElement, opts: MapOptions = {}) {
    this.canvas = canvas;
    this.opts = { night: true, sun: true, cities: true, ...opts };
    const wrap = canvas.parentElement!;
    this.tip = document.createElement("div");
    this.tip.className = "map-tip";
    this.tip.hidden = true;
    wrap.appendChild(this.tip);

    // Zoom buttons, laid over the map (they take no layout space).
    const ctl = document.createElement("div");
    ctl.className = "map-zoom";
    for (const [label, fn, title] of [
      ["+", () => this.zoomAt(2), "map.zoomIn"],
      ["−", () => this.zoomAt(0.5), "map.zoomOut"],
      ["⤢", () => this.reset(), "map.reset"],
    ] as [string, () => void, string][]) {
      const b = document.createElement("button");
      b.type = "button";
      b.textContent = label;
      b.dataset.i18nTitle = title;
      b.addEventListener("click", fn);
      ctl.appendChild(b);
    }
    wrap.appendChild(ctl);

    canvas.addEventListener("wheel", (e) => {
      e.preventDefault();
      const r = canvas.getBoundingClientRect();
      this.zoomAt(e.deltaY < 0 ? 1.25 : 0.8, e.clientX - r.left, e.clientY - r.top);
    }, { passive: false });
    canvas.addEventListener("dblclick", (e) => {
      const r = canvas.getBoundingClientRect();
      this.zoomAt(2, e.clientX - r.left, e.clientY - r.top);
    });
    canvas.addEventListener("mousedown", (e) => {
      if (e.button !== 0) return;
      this.drag = { x: e.clientX, y: e.clientY, cx: this.cx, cy: this.cy, moved: false };
    });
    window.addEventListener("mousemove", (e) => {
      const d = this.drag;
      if (!d) return;
      const dx = e.clientX - d.x, dy = e.clientY - d.y;
      if (!d.moved && dx * dx + dy * dy < 16) return;
      d.moved = true;
      this.tip.hidden = true;
      canvas.style.cursor = "grabbing";
      const r = canvas.getBoundingClientRect();
      this.cx = d.cx - dx / (r.width * this.zoom);
      this.cy = d.cy - dy / (r.height * this.zoom);
      this.clamp();
      this.schedule();
    });
    window.addEventListener("mouseup", () => {
      if (this.drag?.moved) canvas.style.cursor = "grab";
      setTimeout(() => (this.drag = null), 0);
    });
    canvas.addEventListener("mousemove", (e) => this.hover(e));
    canvas.addEventListener("mouseleave", () => (this.tip.hidden = true));
    canvas.addEventListener("click", (e) => {
      if (this.drag?.moved) return;
      const p = this.nearest(e);
      if (p && this.onPick) this.onPick(p.key);
    });
    new ResizeObserver(() => this.draw()).observe(canvas);
  }

  set(points: MapPoint[], me: { lat: number; lon: number } | null) {
    this.points = points;
    this.me = me;
    this.draw();
  }

  // Sets the filled areas. Paths are built once per area key; later calls
  // with the same keys only change the fills.
  setAreas(areas: MapArea[]) {
    const old = new Map(this.areas.map((a) => [a.key, a]));
    this.areas = areas.map((a) => {
      const o = old.get(a.key);
      if (o && o.rings === a.rings) return { ...o, fill: a.fill, label: a.label, stroke: a.stroke, mark: a.mark, tag: a.tag };
      let minX = 999, maxX = -999, minY = 999, maxY = -999;
      for (const r of a.rings) {
        for (let i = 0; i < r.length; i += 2) {
          minX = Math.min(minX, r[i]); maxX = Math.max(maxX, r[i]);
          minY = Math.min(minY, r[i + 1]); maxY = Math.max(maxY, r[i + 1]);
        }
      }
      const small = !a.rings.length || (maxX - minX < DOT_BELOW && maxY - minY < DOT_BELOW);
      return { ...a, path: a.rings.length ? degPath(a.rings, true) : null, dot: small };
    });
    this.schedule();
  }

  // Changes options (e.g. day/night shading) and redraws.
  setOptions(o: MapOptions) {
    this.opts = { ...this.opts, ...o };
    this.schedule();
  }

  setHighlight(key: string) {
    this.highlight = key;
    this.draw();
  }

  // Zooms by factor f around the canvas point (px, py), default the centre.
  private zoomAt(f: number, px?: number, py?: number) {
    const w = this.canvas.clientWidth, h = this.canvas.clientHeight;
    if (!w || !h) return;
    px ??= w / 2;
    py ??= h / 2;
    const z = Math.max(1, Math.min(MAX_ZOOM, this.zoom * f));
    // Keep the map point under the cursor in place.
    const mx = this.cx + (px - w / 2) / (w * this.zoom);
    const my = this.cy + (py - h / 2) / (h * this.zoom);
    this.zoom = z;
    this.cx = mx - (px - w / 2) / (w * z);
    this.cy = my - (py - h / 2) / (h * z);
    this.clamp();
    this.schedule();
  }

  private reset() {
    this.zoom = 1;
    this.cx = this.cy = 0.5;
    this.schedule();
  }

  private clamp() {
    const m = 0.5 / this.zoom;
    this.cx = Math.max(m, Math.min(1 - m, this.cx));
    this.cy = Math.max(m, Math.min(1 - m, this.cy));
    this.canvas.style.cursor = this.zoom > 1 ? "grab" : "default";
  }

  private schedule() {
    if (this.frame) return;
    this.frame = requestAnimationFrame(() => {
      this.frame = 0;
      void this.draw();
    });
  }

  // Scale (px per degree) and offset of the current view.
  private view(w: number, h: number) {
    const W = w * this.zoom, H = h * this.zoom;
    return { sx: W / 360, sy: H / (LAT_TOP - LAT_BOTTOM), ox: w / 2 - this.cx * W, oy: h / 2 - this.cy * H, W, H };
  }

  private xy(lat: number, lon: number, w: number, h: number): [number, number] {
    const v = this.view(w, h);
    return [(lon + 180) * v.sx + v.ox, (LAT_TOP - lat) * v.sy + v.oy];
  }

  async draw() {
    const c = this.canvas;
    const w = c.clientWidth, h = c.clientHeight;
    if (!w || !h) return;
    const dpr = window.devicePixelRatio || 1;
    if (c.width !== Math.round(w * dpr) || c.height !== Math.round(h * dpr)) {
      c.width = Math.round(w * dpr);
      c.height = Math.round(h * dpr);
    }
    const md = await loadData();
    const g = c.getContext("2d")!;
    g.setTransform(dpr, 0, 0, dpr, 0, 0);
    const css = getComputedStyle(document.documentElement);
    const cv = (n: string) => css.getPropertyValue(n).trim();
    const light = document.documentElement.dataset.theme === "light";
    const v = this.view(w, h);
    const m = new DOMMatrix([v.sx, 0, 0, v.sy, v.ox, v.oy]);
    const landPath = new Path2D();
    landPath.addPath(md.land, m);
    const borderPath = new Path2D();
    borderPath.addPath(md.borders, m);

    // Ocean, land.
    g.fillStyle = cv("--map-ocean");
    g.fillRect(0, 0, w, h);
    g.fillStyle = cv("--map-land");
    g.fill(landPath, "evenodd");

    // Filled areas, red marks and outlines.
    const areaPaths = new Map<string, Path2D>();
    const areaPath = (a: PreparedArea) => {
      let p = areaPaths.get(a.key);
      if (!p) {
        p = new Path2D();
        p.addPath(a.path!, m);
        areaPaths.set(a.key, p);
      }
      return p;
    };
    for (const a of this.areas) {
      if (!a.path || !a.fill) continue;
      g.fillStyle = a.fill;
      g.fill(areaPath(a), "evenodd");
    }

    // Grid, finer when zoomed in.
    const step = this.zoom >= 8 ? 5 : this.zoom >= 3 ? 10 : 30;
    g.strokeStyle = cv("--map-grid");
    g.lineWidth = 1;
    for (let lon = -180 + step; lon < 180; lon += step) {
      const [x] = this.xy(0, lon, w, h);
      if (x < 0 || x > w) continue;
      g.beginPath(); g.moveTo(Math.round(x) + 0.5, 0); g.lineTo(Math.round(x) + 0.5, h); g.stroke();
    }
    for (let lat = -90 + step; lat < 90; lat += step) {
      const [, y] = this.xy(lat, 0, w, h);
      if (y < 0 || y > h) continue;
      g.beginPath(); g.moveTo(0, Math.round(y) + 0.5); g.lineTo(w, Math.round(y) + 0.5); g.stroke();
    }

    if (this.opts.night) this.drawNight(g, w, h, v, light);

    // Borders and coastlines on top of the shading.
    g.strokeStyle = cv("--map-border");
    g.lineWidth = this.zoom >= 4 ? 0.9 : 0.6;
    g.setLineDash([3, 2]);
    g.stroke(borderPath);
    g.setLineDash([]);
    g.strokeStyle = cv("--map-coast");
    g.lineWidth = this.zoom >= 4 ? 1 : 0.7;
    g.stroke(landPath);

    // Red marks above the night shading.
    for (const a of this.areas) {
      if (!a.path || a.mark !== "fill") continue;
      g.fillStyle = MARK_RED;
      g.fill(areaPath(a), "evenodd");
    }
    for (const a of this.areas) {
      if (!a.path || (!a.stroke && a.mark !== "ring")) continue;
      if (a.stroke) {
        g.strokeStyle = a.stroke;
        g.lineWidth = 1;
        g.stroke(areaPath(a));
      }
      if (a.mark === "ring") {
        g.strokeStyle = MARK_RED_LINE;
        g.lineWidth = 2;
        g.stroke(areaPath(a));
      }
    }

    // Dots for small areas and areas without outline.
    for (const a of this.areas) {
      if (!a.dot) continue;
      const [x, y] = this.xy(a.lat, a.lon, w, h);
      if (x < -8 || y < -8 || x > w + 8 || y > h + 8) continue;
      const r = (this.zoom >= 4 ? 5 : 3.5) + (a.mark ? 1.5 : 0);
      g.fillStyle = a.mark === "fill" ? MARK_RED_LINE : a.fill ?? cv("--map-land");
      g.strokeStyle = a.mark ? MARK_RED_LINE : cv("--map-coast");
      g.lineWidth = a.mark === "ring" ? 2 : 1;
      g.beginPath(); g.arc(x, y, r, 0, 2 * Math.PI); g.fill(); g.stroke();
    }

    // Tags (e.g. zone numbers).
    g.font = `${this.zoom >= 3 ? 14 : 12}px system-ui, sans-serif`;
    g.textAlign = "center";
    g.textBaseline = "middle";
    for (const a of this.areas) {
      if (!a.tag) continue;
      const [x, y] = this.xy(a.lat, a.lon, w, h);
      if (x < -20 || y < -20 || x > w + 20 || y > h + 20) continue;
      g.lineWidth = 3;
      g.strokeStyle = cv("--map-ocean");
      g.strokeText(a.tag, x, y);
      g.fillStyle = light ? "#10202f" : "#ffffff";
      g.fillText(a.tag, x, y);
    }
    g.textAlign = "start";

    if (this.opts.cities) this.drawCities(g, w, h, v, md, cv);
    if (this.opts.sun) this.drawSun(g, w, h);
    this.drawPoints(g, w, h, light, cv);
  }

  private drawNight(g: CanvasRenderingContext2D, w: number, h: number, v: ReturnType<WorldMap["view"]>, light: boolean) {
    // Night and twilight from the sun's elevation, computed on a coarse grid
    // over the visible part and scaled up smoothly; the greyline (sunrise/
    // sunset, 0…-6°) gets a warm tint.
    const sun = subsolar(new Date());
    const gw = 480, gh = Math.max(1, Math.round((gw * h) / w));
    const off = document.createElement("canvas");
    off.width = gw;
    off.height = gh;
    const og = off.getContext("2d")!;
    const img = og.createImageData(gw, gh);
    for (let j = 0; j < gh; j++) {
      const lat = LAT_TOP - (((j + 0.5) / gh) * h - v.oy) / v.sy;
      for (let i = 0; i < gw; i++) {
        const lon = (((i + 0.5) / gw) * w - v.ox) / v.sx - 180;
        const el = elevation(lat, lon, sun);
        const k = (j * gw + i) * 4;
        // Day clear; greyline (sun 0…-6° below the horizon) warm;
        // twilight to -18° getting darker; night clearly darker but with
        // the land still recognisable.
        const night = light ? 0.42 : 0.4;
        let a = 0, rr = light ? 20 : 0, gg = light ? 30 : 4, bb = light ? 70 : 14;
        if (el < -6) {
          a = night * (0.75 + Math.min(1, (-el - 6) / 12) * 0.25);
        } else if (el < 0) {
          const f = -el / 6;
          rr = Math.round(230 * (1 - f) + rr * f); gg = Math.round(150 * (1 - f) + gg * f); bb = Math.round(30 * (1 - f) + bb * f);
          a = 0.35 * (1 - f) + night * 0.75 * f;
        } else if (el < 1.5) {
          rr = 230; gg = 160; bb = 40; a = 0.3 * (1 - el / 1.5);
        }
        img.data[k] = rr; img.data[k + 1] = gg; img.data[k + 2] = bb; img.data[k + 3] = Math.round(a * 255);
      }
    }
    og.putImageData(img, 0, 0);
    g.imageSmoothingEnabled = true;
    g.drawImage(off, 0, 0, w, h);
  }

  private drawCities(g: CanvasRenderingContext2D, w: number, h: number, v: ReturnType<WorldMap["view"]>, md: MapData, cv: (n: string) => string) {
    // Cities by Natural Earth's min_zoom (web map zoom level); none on the
    // whole-world view. Labels that would overlap are left out.
    const webZoom = Math.log2(v.W / 256);
    if (this.zoom >= 2) {
      const boxes: [number, number, number, number][] = [];
      g.font = "11px system-ui, sans-serif";
      g.textBaseline = "middle";
      const dot = cv("--map-city");
      const halo = cv("--map-ocean");
      for (const [name, lat, lon, minZoom, cap] of md.cities) {
        if (minZoom > webZoom) break; // sorted by min zoom
        const [x, y] = this.xy(lat, lon, w, h);
        if (x < -2 || y < -2 || x > w + 2 || y > h + 2) continue;
        const tw = g.measureText(name).width;
        const box: [number, number, number, number] = [x - 3, y - 7, x + 6 + tw, y + 7];
        if (boxes.some((b) => b[0] < box[2] && box[0] < b[2] && b[1] < box[3] && box[1] < b[3])) continue;
        boxes.push(box);
        g.fillStyle = dot;
        g.beginPath();
        if (cap) g.rect(x - 2.5, y - 2.5, 5, 5);
        else g.arc(x, y, 2, 0, 2 * Math.PI);
        g.fill();
        g.lineWidth = 3;
        g.strokeStyle = halo;
        g.globalAlpha = 0.7;
        g.strokeText(name, x + 5, y);
        g.globalAlpha = 1;
        g.fillText(name, x + 5, y);
      }
    }

  }

  private drawSun(g: CanvasRenderingContext2D, w: number, h: number) {
    const sun = subsolar(new Date());
    const [sx, sy] = this.xy(sun.lat, sun.lon, w, h);
    g.fillStyle = "#ffd43b";
    g.strokeStyle = "rgba(255,212,59,.6)";
    g.lineWidth = 2;
    g.beginPath(); g.arc(sx, sy, 7, 0, 2 * Math.PI); g.fill();
    for (let i = 0; i < 8; i++) {
      const a = (i * Math.PI) / 4;
      g.beginPath();
      g.moveTo(sx + Math.cos(a) * 10, sy + Math.sin(a) * 10);
      g.lineTo(sx + Math.cos(a) * 14, sy + Math.sin(a) * 14);
      g.stroke();
    }

  }

  private drawPoints(g: CanvasRenderingContext2D, w: number, h: number, light: boolean, cv: (n: string) => string) {
    // Paths and stations.
    if (this.me) {
      g.lineWidth = 1;
      for (const p of this.points) {
        const hl = p.key === this.highlight;
        g.strokeStyle = hl ? (light ? "rgba(0,0,0,.85)" : "rgba(255,255,255,.9)") : cv("--map-path");
        g.lineWidth = hl ? 1.6 : 1;
        g.beginPath();
        let prevLon = NaN;
        for (const [la, lo] of greatCircle(this.me, p)) {
          const [x, y] = this.xy(la, lo, w, h);
          if (isNaN(prevLon) || Math.abs(lo - prevLon) > 180) g.moveTo(x, y);
          else g.lineTo(x, y);
          prevLon = lo;
        }
        g.stroke();
      }
    }
    for (const p of this.points) {
      const [x, y] = this.xy(p.lat, p.lon, w, h);
      const hl = p.key === this.highlight;
      g.fillStyle = snrColor(p.snr);
      g.strokeStyle = hl ? (light ? "#000" : "#fff") : "rgba(0,0,0,.6)";
      g.lineWidth = hl ? 2 : 1;
      g.beginPath(); g.arc(x, y, hl ? 6 : 4, 0, 2 * Math.PI); g.fill(); g.stroke();
    }
    if (this.me) {
      const [x, y] = this.xy(this.me.lat, this.me.lon, w, h);
      g.fillStyle = "#ff4d4d";
      g.strokeStyle = "#fff";
      g.lineWidth = 1.5;
      g.beginPath();
      g.moveTo(x, y - 7); g.lineTo(x + 6, y + 5); g.lineTo(x - 6, y + 5); g.closePath();
      g.fill(); g.stroke();
    }
  }

  private nearest(e: MouseEvent): MapPoint | null {
    const r = this.canvas.getBoundingClientRect();
    const mx = e.clientX - r.left, my = e.clientY - r.top;
    let best: MapPoint | null = null, bd = 64;
    for (const p of this.points) {
      const [x, y] = this.xy(p.lat, p.lon, r.width, r.height);
      const d = (x - mx) ** 2 + (y - my) ** 2;
      if (d < bd) { bd = d; best = p; }
    }
    return best;
  }

  // The area under the mouse: a dot within reach first, then an outline.
  private areaAt(e: MouseEvent): PreparedArea | null {
    if (!this.areas.length) return null;
    const r = this.canvas.getBoundingClientRect();
    const mx = e.clientX - r.left, my = e.clientY - r.top;
    let best: PreparedArea | null = null, bd = 64;
    for (const a of this.areas) {
      if (!a.dot) continue;
      const [x, y] = this.xy(a.lat, a.lon, r.width, r.height);
      const d = (x - mx) ** 2 + (y - my) ** 2;
      if (d < bd) { bd = d; best = a; }
    }
    if (best) return best;
    const v = this.view(r.width, r.height);
    const dx = (mx - v.ox) / v.sx, dy = (my - v.oy) / v.sy; // degree path coordinates
    this.hitCtx ??= document.createElement("canvas").getContext("2d");
    const hc = this.hitCtx;
    if (!hc) return null;
    for (const a of this.areas) {
      if (a.path && hc.isPointInPath(a.path, dx, dy, "evenodd")) return a;
    }
    return null;
  }

  private hover(e: MouseEvent) {
    if (this.drag?.moved) return;
    const p = this.nearest(e);
    const area = p ? null : this.areaAt(e);
    if (!p && !area) {
      this.tip.hidden = true;
      this.canvas.style.cursor = this.zoom > 1 ? "grab" : "default";
      return;
    }
    this.canvas.style.cursor = p ? "pointer" : this.zoom > 1 ? "grab" : "default";
    const r = this.canvas.getBoundingClientRect();
    this.tip.textContent = p ? p.label : area!.label;
    this.tip.style.left = `${e.clientX - r.left + 12}px`;
    this.tip.style.top = `${e.clientY - r.top + 12}px`;
    this.tip.hidden = false;
  }
}
