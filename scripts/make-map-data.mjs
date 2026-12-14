// Builds the map data for the PSK Reporter world map from Natural Earth.
//
//   npm pack world-atlas@2.0.2 topojson-client@3   (and unpack them)
//   curl -LO https://raw.githubusercontent.com/nvkelso/natural-earth-vector/master/geojson/ne_10m_populated_places_simple.geojson
//   NODE_PATH=<dir with topojson-client> node scripts/make-map-data.mjs <world-atlas dir> <populated places geojson>
//
// Writes frontend/src/world-land.json (land rings), world-borders.json
// (country borders) and world-cities.json (populated places).
import fs from "node:fs";
import path from "node:path";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const topojson = require("topojson-client");
const [atlasDir, placesFile] = process.argv.slice(2);
const out = path.join(path.dirname(new URL(import.meta.url).pathname), "..", "frontend", "src");
const STEP = 0.05; // coordinate rounding in degrees
const q = (v) => Math.round(v / STEP) * STEP;
const r = (v) => Number(q(v).toFixed(2));

// Flattens a line, drops repeated points after rounding.
function flat(line) {
  const o = [];
  let px = NaN, py = NaN;
  for (const [x, y] of line) {
    const a = r(x), b = r(y);
    if (a === px && b === py) continue;
    o.push(a, b);
    px = a; py = b;
  }
  return o;
}

// Land rings.
const land = JSON.parse(fs.readFileSync(path.join(atlasDir, "land-50m.json")));
const landGeo = topojson.feature(land, land.objects.land);
const rings = [];
for (const f of landGeo.features ?? [landGeo]) {
  const g = f.geometry;
  const polys = g.type === "Polygon" ? [g.coordinates] : g.coordinates;
  for (const p of polys) for (const ring of p) {
    const fl = flat(ring);
    if (fl.length >= 8) rings.push(fl);
  }
}
fs.writeFileSync(path.join(out, "world-land.json"), JSON.stringify(rings));

// Country borders: arcs shared by two countries (no coastlines).
const countries = JSON.parse(fs.readFileSync(path.join(atlasDir, "countries-50m.json")));
const mesh = topojson.mesh(countries, countries.objects.countries, (a, b) => a !== b);
const borders = mesh.coordinates.map(flat).filter((l) => l.length >= 4);
fs.writeFileSync(path.join(out, "world-borders.json"), JSON.stringify(borders));

// Cities: [name, lat, lon, min zoom (web map zoom level), capital 0/1].
const places = JSON.parse(fs.readFileSync(placesFile));
const cities = places.features
  .map((f) => f.properties)
  .filter((p) => p.nameascii || p.name)
  .map((p) => [p.name || p.nameascii, Number(p.latitude.toFixed(3)), Number(p.longitude.toFixed(3)), p.min_zoom, p.adm0cap ? 1 : 0])
  .sort((a, b) => a[3] - b[3]);
fs.writeFileSync(path.join(out, "world-cities.json"), JSON.stringify(cities));

console.log(`land rings ${rings.length}, borders ${borders.length}, cities ${cities.length}`);
