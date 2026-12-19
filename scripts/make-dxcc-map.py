#!/usr/bin/env python3
"""Builds the DXCC areas for the DXCC map from Natural Earth and cty.dat.

  pip install shapely
  curl -LO https://raw.githubusercontent.com/nvkelso/natural-earth-vector/master/geojson/ne_50m_admin_0_countries.geojson
  curl -LO https://raw.githubusercontent.com/nvkelso/natural-earth-vector/master/geojson/ne_10m_admin_1_states_provinces.geojson
  python3 scripts/make-dxcc-map.py <admin0.geojson> <admin1.geojson>

Writes frontend/src/dxcc-areas.json: {prefix: [ring, ...]} with flat
[lon, lat, lon, lat, ...] rings rounded to 0.05 degrees. The prefix is the
primary cty.dat prefix of the DXCC entity (WAE-only entities are left out).

How a country polygon becomes a DXCC entity:
- The UK is split into England, Scotland, Wales and Northern Ireland, Russia
  into European and Asiatic Russia (Urals, Siberian and Far Eastern federal
  districts), both from the admin-1 data.
- Each part (island, exclave) of a country goes to the entity whose cty.dat
  position lies in it. If several do, the name decides (an enclave like the
  Sovereign Military Order of Malta in Rome does not take Italy).
- A part without such a position goes to the nearest entity of that
  country: an already assigned part or an entity position close by. So
  Sicily stays Italy, the other Canary Islands become EA8, the Aleutians
  Alaska.
- Entities without a polygon are drawn as dots at their cty.dat position.
"""
import difflib
import json
import os
import sys

from shapely.geometry import Point, shape
from shapely.ops import unary_union
from shapely.prepared import prep

STEP = 0.05
SIMPLIFY = 0.03  # degrees
NEAR = 3.0  # degrees: entity positions this close to a country are candidates
HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(HERE)

# Entities that sit inside another country and are only a few buildings or
# a small area: they never take a country's part (drawn as dots).
ENCLAVES = {"1A", "4U1I", "4U1U", "SV/a", "KG4", "ZC4"}

# Asiatic Russia: these federal districts of the admin-1 data.
ASIATIC_RUSSIA = {"Urals", "Siberian", "Far Eastern"}

# Fixed assignments where the automatic one is wrong or missing
# (Natural Earth name -> cty.dat prefix).
OVERRIDES = {
    "Antarctica": "CE9",
    "W. Sahara": "S0",
    "N. Cyprus": "5B",
    "Somaliland": "T5",
    "Kosovo": "Z6",
    # The cty.dat position of the BVI lies in the U.S. Virgin Islands.
    "U.S. Virgin Is.": "KP2",
    "British Virgin Is.": "VP2V",
}


def parse_cty(path):
    ents = []
    with open(path, encoding="latin-1") as f:
        for line in f:
            if not line or line[0] in " \t":
                continue
            p = [x.strip() for x in line.split(":")]
            if len(p) < 8:
                continue
            name, lat, lon, prefix = p[0], float(p[4]), -float(p[5]), p[7]
            if prefix.startswith("*"):
                continue  # WAE only
            ents.append({"name": name, "prefix": prefix, "lat": lat, "lon": lon})
    return ents


def name_score(a, names):
    a = a.lower()
    return max(difflib.SequenceMatcher(None, a, n.lower()).ratio() for n in names if n)


def parts(geom):
    return list(geom.geoms) if geom.geom_type == "MultiPolygon" else [geom]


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
    admin0, admin1 = sys.argv[1:3]
    ents = parse_cty(os.path.join(ROOT, "internal", "cty", "cty.dat"))
    by_prefix = {e["prefix"]: e for e in ents}
    for e in ents:
        e["pt"] = Point(e["lon"], e["lat"])

    # Country groups: (names for matching, geometry).
    groups = []
    for f in json.load(open(admin0))["features"]:
        p = f["properties"]
        if p["ADM0_A3"] in ("GBR", "RUS"):
            continue
        groups.append(([p["NAME"], p["ADMIN"], p.get("NAME_LONG", ""), p.get("FORMAL_EN") or ""], shape(f["geometry"])))
    split = {}
    for f in json.load(open(admin1))["features"]:
        p = f["properties"]
        if p["adm0_a3"] == "GBR":
            key = ("GBR", p["geonunit"])
        elif p["adm0_a3"] == "RUS":
            key = ("RUS", "Asiatic Russia" if p["region"] in ASIATIC_RUSSIA else "European Russia")
        else:
            continue
        split.setdefault(key, []).append(shape(f["geometry"]).buffer(0))
    for (_, name), geoms in sorted(split.items()):
        groups.append(([name], unary_union(geoms)))

    # Which country holds each entity position: an entity inside another
    # country never takes parts of this one by distance.
    preps = [prep(g.buffer(0)) for _, g in groups]
    home = {}
    for e in ents:
        for gi, pg in enumerate(preps):
            if pg.contains(e["pt"]):
                home[e["prefix"]] = gi
                break

    areas = {}
    report = []
    for gi, (names, geom) in enumerate(groups):
        geom = geom.buffer(0).simplify(SIMPLIFY, preserve_topology=True)
        if geom.is_empty:
            continue
        fixed = next((OVERRIDES[n] for n in names if n in OVERRIDES), None)
        ps = [g for g in parts(geom) if not g.is_empty]
        if fixed:
            areas.setdefault(fixed, []).extend(ps)
            continue
        pg = prep(geom)
        cands = [e for e in ents if e["prefix"] not in ENCLAVES and (pg.contains(e["pt"]) or geom.distance(e["pt"]) < NEAR)]
        assign = [None] * len(ps)
        for i, part in enumerate(ps):
            pp = prep(part)
            inside = [e for e in cands if pp.contains(e["pt"])]
            if len(inside) == 1:
                assign[i] = inside[0]["prefix"]
            elif inside:
                assign[i] = max(inside, key=lambda e: name_score(e["name"], names))["prefix"]
        if all(a is None for a in assign):
            # No entity position in the country: the nearest close one, or
            # by name.
            if cands:
                best = min(cands, key=lambda e: geom.distance(e["pt"]) - 0.5 * name_score(e["name"], names))
            else:
                best = max(ents, key=lambda e: name_score(e["name"], names))
                if name_score(best["name"], names) < 0.75:
                    report.append(f"unassigned: {names[0]}")
                    continue
            assign = [best["prefix"]] * len(ps)
        else:
            seeds = [(ps[i], a) for i, a in enumerate(assign) if a]
            seeded = {a for a in assign if a}
            free = [e for e in cands if e["prefix"] not in seeded and home.get(e["prefix"], gi) == gi]
            for i, part in enumerate(ps):
                if assign[i]:
                    continue
                opts = [(part.distance(g), a) for g, a in seeds]
                opts += [(part.distance(e["pt"]), e["prefix"]) for e in free]
                assign[i] = min(opts)[1]
        for part, a in zip(ps, assign):
            areas.setdefault(a, []).append(part)
        used = sorted(set(assign))
        if len(used) > 1:
            report.append(f"{names[0]}: {', '.join(used)}")

    out = {}
    for prefix, ps in sorted(areas.items()):
        rings = []
        for part in ps:
            r = flat(part.exterior)
            if len(r) >= 8:
                rings.append(r)
        if rings:
            out[prefix] = rings
    path = os.path.join(ROOT, "frontend", "src", "dxcc-areas.json")
    with open(path, "w") as f:
        json.dump(out, f, separators=(",", ":"))
    dots = [e["prefix"] for e in ents if e["prefix"] not in out]
    print("\n".join(report))
    print(f"{len(out)} entities with areas, {len(dots)} as dots, {os.path.getsize(path)} bytes")
    print("dots:", " ".join(dots))


if __name__ == "__main__":
    main()
