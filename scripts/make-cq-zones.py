#!/usr/bin/env python3
"""Builds the CQ zone areas for the DXCC map.

  pip install shapely
  curl -LO https://raw.githubusercontent.com/HB9HIL/hamradio-zones-geojson/main/cqzones.geojson
  python3 scripts/make-cq-zones.py cqzones.geojson

Writes frontend/src/cq-zones.json: {zone: {"n": name, "lat": .., "lon": ..,
"r": [ring, ...]}} with flat [lon, lat, ...] rings rounded to 0.05 degrees.
The source polygons run past +-180 degrees; they are cut at the date line
and the parts moved into -180..180. lat/lon is the label position of the
source.
"""
import json
import os
import sys

from shapely.affinity import translate
from shapely.geometry import box, shape

STEP = 0.05
SIMPLIFY = 0.05
ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
WORLD = box(-180, -90, 180, 90)


def flat(ring):
    out, px, py = [], None, None
    for x, y in ring.coords:
        a, b = round(round(x / STEP) * STEP, 2), round(round(y / STEP) * STEP, 2)
        if a == px and b == py:
            continue
        out += [a, b]
        px, py = a, b
    return out


def main():
    out = {}
    for f in json.load(open(sys.argv[1]))["features"]:
        p = f["properties"]
        g = shape(f["geometry"]).buffer(0)
        rings = []
        for dx in (-360, 0, 360):
            part = translate(g, xoff=dx).intersection(WORLD)
            if part.is_empty:
                continue
            part = part.simplify(SIMPLIFY, preserve_topology=True)
            for poly in getattr(part, "geoms", [part]):
                if poly.geom_type != "Polygon":
                    continue
                r = flat(poly.exterior)
                if len(r) >= 8:
                    rings.append(r)
        lat, lon = p["cq_zone_name_loc"]
        lon = ((lon + 180) % 360) - 180
        out[str(p["cq_zone_number"])] = {"n": p["cq_zone_name"], "lat": lat, "lon": lon, "r": rings}
    path = os.path.join(ROOT, "frontend", "src", "cq-zones.json")
    with open(path, "w") as fh:
        json.dump(out, fh, separators=(",", ":"))
    print(f"{len(out)} zones, {os.path.getsize(path)} bytes")


if __name__ == "__main__":
    main()
