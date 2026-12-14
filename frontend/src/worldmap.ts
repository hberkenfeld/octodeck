// World map for the PSK Reporter view: land outlines (Natural Earth via
// world-atlas), day/night shading with the greyline, the sun's position,
// our station and the stations that heard us.

export type MapPoint = { lat: number; lon: number; label: string; snr?: number; key: string };

const LAT_TOP = 84;
const LAT_BOTTOM = -62;

let land: number[][] | null = null;
async function loadLand(): Promise<number[][]> {
  if (!land) land = (await import("./world-land.json")).default as number[][];
  return land;
}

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
  onPick?: (key: string) => void;

  constructor(canvas: HTMLCanvasElement) {
    this.canvas = canvas;
    this.tip = document.createElement("div");
    this.tip.className = "map-tip";
    this.tip.hidden = true;
    canvas.parentElement!.appendChild(this.tip);
    canvas.addEventListener("mousemove", (e) => this.hover(e));
    canvas.addEventListener("mouseleave", () => (this.tip.hidden = true));
    canvas.addEventListener("click", (e) => {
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

  setHighlight(key: string) {
    this.highlight = key;
    this.draw();
  }

  private xy(lat: number, lon: number, w: number, h: number): [number, number] {
    return [((lon + 180) / 360) * w, ((LAT_TOP - lat) / (LAT_TOP - LAT_BOTTOM)) * h];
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
    const rings = await loadLand();
    const g = c.getContext("2d")!;
    g.setTransform(dpr, 0, 0, dpr, 0, 0);
    const css = getComputedStyle(document.documentElement);
    const cv = (n: string) => css.getPropertyValue(n).trim();
    const light = document.documentElement.dataset.theme === "light";

    // The land outlines as one path (filled before, stroked after the
    // night shading, so coasts stay visible at night).
    const landPath = new Path2D();
    for (const r of rings) {
      let prevX = NaN;
      for (let i = 0; i < r.length; i += 2) {
        const [x, y] = this.xy(r[i + 1], r[i], w, h);
        // A jump across the date line starts a new sub-path.
        if (i === 0 || Math.abs(x - prevX) > w / 2) landPath.moveTo(x, y);
        else landPath.lineTo(x, y);
        prevX = x;
      }
      landPath.closePath();
    }

    // Ocean, land.
    g.fillStyle = cv("--map-ocean");
    g.fillRect(0, 0, w, h);
    g.fillStyle = cv("--map-land");
    g.fill(landPath, "evenodd");

    // Grid every 30°.
    g.strokeStyle = cv("--map-grid");
    g.lineWidth = 1;
    for (let lon = -150; lon < 180; lon += 30) {
      const [x] = this.xy(0, lon, w, h);
      g.beginPath(); g.moveTo(x + 0.5, 0); g.lineTo(x + 0.5, h); g.stroke();
    }
    for (let lat = -60; lat <= 60; lat += 30) {
      const [, y] = this.xy(lat, 0, w, h);
      g.beginPath(); g.moveTo(0, y + 0.5); g.lineTo(w, y + 0.5); g.stroke();
    }

    // Night and twilight from the sun's elevation, computed on a coarse grid
    // and scaled up smoothly; the greyline (sunrise/sunset, 0…-6°) gets a
    // warm tint.
    const sun = subsolar(new Date());
    const gw = 720, gh = 292;
    const off = document.createElement("canvas");
    off.width = gw;
    off.height = gh;
    const og = off.getContext("2d")!;
    const img = og.createImageData(gw, gh);
    for (let j = 0; j < gh; j++) {
      const lat = LAT_TOP - ((j + 0.5) / gh) * (LAT_TOP - LAT_BOTTOM);
      for (let i = 0; i < gw; i++) {
        const lon = -180 + ((i + 0.5) / gw) * 360;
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

    // Coastlines on top of the shading.
    g.strokeStyle = cv("--map-coast");
    g.lineWidth = 0.7;
    g.stroke(landPath);

    // Sun.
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

    // Paths and stations.
    if (this.me) {
      g.lineWidth = 1;
      for (const p of this.points) {
        const hl = p.key === this.highlight;
        g.strokeStyle = hl ? (light ? "rgba(0,0,0,.85)" : "rgba(255,255,255,.9)") : cv("--map-path");
        g.lineWidth = hl ? 1.6 : 1;
        g.beginPath();
        let prevX = NaN;
        for (const [la, lo] of greatCircle(this.me, p)) {
          const [x, y] = this.xy(la, lo, w, h);
          if (isNaN(prevX) || Math.abs(x - prevX) > w / 2) g.moveTo(x, y);
          else g.lineTo(x, y);
          prevX = x;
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

  private hover(e: MouseEvent) {
    const p = this.nearest(e);
    if (!p) {
      this.tip.hidden = true;
      this.canvas.style.cursor = "default";
      return;
    }
    this.canvas.style.cursor = "pointer";
    const r = this.canvas.getBoundingClientRect();
    this.tip.textContent = p.label;
    this.tip.style.left = `${e.clientX - r.left + 12}px`;
    this.tip.style.top = `${e.clientY - r.top + 12}px`;
    this.tip.hidden = false;
  }
}
