// Builds the project page (GitHub Pages) into _site/.
//
//   npm install --no-save marked marked-gfm-heading-id
//   GITHUB_TOKEN=... node scripts/build-site.mjs
//
// Pages:
//   /            English start page, /de/ German start page
//   /manual/en.html, /manual/de.html   the manuals from docs/MANUAL.*.md
// The download section shows the latest release (GitHub API; without
// network or token it links to the release page only). Screenshots and the
// logo come from docs/img and build/appicon.svg.
import fs from "node:fs";
import path from "node:path";
import { marked } from "marked";
import { gfmHeadingId } from "marked-gfm-heading-id";
import { content, siteURL, googleVerification } from "../site/content.mjs";

const root = path.join(path.dirname(new URL(import.meta.url).pathname), "..");
const out = path.join(root, "_site");
const repo = process.env.GITHUB_REPOSITORY || "hberkenfeld/octodeck";
const repoURL = `https://github.com/${repo}`;

const esc = (s) => String(s).replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" })[c]);

async function latestRelease() {
  try {
    if (process.env.RELEASE_JSON) {
      // Local preview: the API answer saved in a file (gh api repos/…/releases/latest).
      const j = JSON.parse(fs.readFileSync(process.env.RELEASE_JSON, "utf8"));
      return { tag: j.tag_name, date: (j.published_at || "").slice(0, 10), url: j.html_url, assets: j.assets.map((a) => ({ name: a.name, url: a.browser_download_url })) };
    }
    const headers = { Accept: "application/vnd.github+json" };
    if (process.env.GITHUB_TOKEN) headers.Authorization = `Bearer ${process.env.GITHUB_TOKEN}`;
    const r = await fetch(`https://api.github.com/repos/${repo}/releases/latest`, { headers });
    if (!r.ok) throw new Error(`HTTP ${r.status}`);
    const j = await r.json();
    return { tag: j.tag_name, date: (j.published_at || "").slice(0, 10), url: j.html_url, assets: j.assets.map((a) => ({ name: a.name, url: a.browser_download_url })) };
  } catch (err) {
    console.warn(`latest release: ${err.message}`);
    return null;
  }
}

// Asset kind by file name.
function kindOf(name) {
  if (/setup\.exe$/i.test(name)) return "setup";
  if (/portable\.zip$/i.test(name)) return "portable";
  if (/\.AppImage$/i.test(name)) return "appimage";
  if (/\.dmg$/i.test(name)) return "dmg";
  return "";
}

// Paths of the pages per language (relative to siteURL).
const paths = { start: { en: "", de: "de/" }, manual: { en: "manual/en.html", de: "manual/de.html" } };

function page({ c, title, description, body, base, kind, jsonld }) {
  const self = siteURL + paths[kind][c.lang];
  const alt = (l) => siteURL + paths[kind][l];
  const image = `${siteURL}img/${c.lang}-main.png`;
  return `<!DOCTYPE html>
<html lang="${c.lang}">
<head>
<meta charset="utf-8"/>
<meta name="viewport" content="width=device-width, initial-scale=1"/>
<title>${esc(title)}</title>
<meta name="description" content="${esc(description)}"/>
<meta name="keywords" content="${esc(c.keywords)}"/>
<meta name="author" content="Holger Berkenfeld, DF1QR"/>
<link rel="canonical" href="${self}"/>
<link rel="alternate" hreflang="en" href="${alt("en")}"/>
<link rel="alternate" hreflang="de" href="${alt("de")}"/>
<link rel="alternate" hreflang="x-default" href="${alt("en")}"/>
<meta property="og:type" content="website"/>
<meta property="og:site_name" content="OctoDeck"/>
<meta property="og:locale" content="${c.locale}"/>
<meta property="og:url" content="${self}"/>
<meta property="og:title" content="${esc(title)}"/>
<meta property="og:description" content="${esc(description)}"/>
<meta property="og:image" content="${image}"/>
<meta property="og:image:alt" content="${esc(c.heroAlt)}"/>
<meta name="twitter:card" content="summary_large_image"/>
<meta name="twitter:title" content="${esc(title)}"/>
<meta name="twitter:description" content="${esc(description)}"/>
<meta name="twitter:image" content="${image}"/>
${googleVerification ? `<meta name="google-site-verification" content="${esc(googleVerification)}"/>\n` : ""}<link rel="icon" href="${base}appicon.svg" type="image/svg+xml"/>
<link rel="stylesheet" href="${base}style.css"/>
${jsonld ? `<script type="application/ld+json">${JSON.stringify(jsonld)}</script>\n` : ""}</head>
<body>
<header class="top"><div class="wrap">
  <a class="brand" href="${base}${c.lang === "de" ? "de/" : ""}"><img src="${base}appicon.svg" alt=""/>OctoDeck</a>
  <nav>
    <a href="${base}${c.lang === "de" ? "de/" : ""}#download">${esc(c.download)}</a>
    <a href="${base}${c.lang === "de" ? "de/" : ""}#features">${esc(c.featuresTitle)}</a>
    <a href="${base}manual/${c.lang}.html">${esc(c.manual)}</a>
    <a href="${repoURL}">GitHub</a>
    <a href="${base}${c.lang === "de" ? "" : "de/"}" lang="${c.other.lang}">${esc(c.other.label)}</a>
  </nav>
</div></header>
${body}
<footer><div class="wrap">
  <div>${esc(c.footer)}</div>
  <div class="links">
    <span>${esc(c.license)}</span>
    <a href="${repoURL}">${esc(c.source)}</a>
    <a href="${repoURL}/issues">Issues</a>
    <a href="${repoURL}/blob/main/PRIVACY.md">${esc(c.privacy)}</a>
  </div>
</div></footer>
</body>
</html>
`;
}

function startPage(c, rel) {
  const base = c.lang === "de" ? "../" : "./";
  let dl;
  if (rel) {
    const order = ["setup", "portable", "appimage", "dmg"];
    const items = rel.assets
      .map((a) => ({ ...a, kind: kindOf(a.name) }))
      .filter((a) => a.kind)
      .sort((a, b) => order.indexOf(a.kind) - order.indexOf(b.kind))
      .map((a) => `<a class="dl" href="${esc(a.url)}"><div class="os">${esc(c.files[a.kind][0])}</div><div class="kind">${esc(c.files[a.kind][1])}</div><span class="file">${esc(a.name)}</span></a>`)
      .join("\n");
    dl = `<p class="meta">${esc(c.latest)}: <strong>${esc(rel.tag)}</strong> · ${esc(c.released)} ${esc(rel.date)} · <a href="${esc(rel.url)}">${esc(c.allReleases)}</a></p>
<div class="downloads">${items}</div>`;
  } else {
    dl = `<p class="meta"><a href="${repoURL}/releases/latest">${esc(c.allReleases)}</a></p>`;
  }
  const features = c.features.map(([h, p]) => `<div class="feature"><h3>${esc(h)}</h3><p>${esc(p)}</p></div>`).join("\n");
  const shots = c.shots
    .filter(([k]) => fs.existsSync(path.join(root, "docs", "img", `${c.lang}-${k}.png`)))
    .map(([k, cap]) => `<figure><a href="${base}img/${c.lang}-${k}.png"><img src="${base}img/${c.lang}-${k}.png" alt="${esc(cap)}" loading="lazy"/></a><figcaption>${esc(cap)}</figcaption></figure>`)
    .join("\n");
  const body = `<main>
<div class="hero"><div class="wrap">
  <img class="logo" src="${base}appicon.svg" alt="OctoDeck"/>
  <h1>OctoDeck</h1>
  <p class="tagline">${esc(c.tagline)}</p>
  <p class="lead">${esc(c.lead)}</p>
  <div class="badge">${esc(c.beta)} <a href="${repoURL}/issues">${esc(c.issues)}</a>.</div>
  <div class="cta">
    <a class="btn primary" href="#download">${esc(c.download)}${rel ? ` ${esc(rel.tag)}` : ""}</a>
    <a class="btn" href="${base}manual/${c.lang}.html">${esc(c.manual)}</a>
    <a class="btn" href="${repoURL}">GitHub</a>
  </div>
  <img class="shot" src="${base}img/${c.lang}-main.png" alt="${esc(c.heroAlt)}" width="1400" height="800"/>
</div></div>
<section id="download"><div class="wrap">
  <h2>${esc(c.download)}</h2>
  ${dl}
  <p class="note">${esc(c.unsigned)}<br/>${esc(c.macNote)}</p>
  <p class="note">${esc(c.manual)}: <a href="${base}manual/de.html">${esc(c.manualDe)}</a> · <a href="${base}manual/en.html">${esc(c.manualEn)}</a></p>
</div></section>
<section id="features"><div class="wrap">
  <h2>${esc(c.featuresTitle)}</h2>
  <div class="features">${features}</div>
</div></section>
<section id="screenshots"><div class="wrap">
  <h2>${esc(c.shotsTitle)}</h2>
  <div class="shots">${shots}</div>
</div></section>
<section id="requirements"><div class="wrap">
  <h2>${esc(c.reqTitle)}</h2>
  <ul class="req">${c.req.map((r) => `<li>${esc(r)}</li>`).join("")}</ul>
</div></section>
<section id="feedback"><div class="wrap">
  <h2>${esc(c.contactTitle)}</h2>
  <p>${esc(c.contact)} <a href="${repoURL}/issues">${repoURL.replace("https://", "")}/issues</a></p>
</div></section>
</main>`;
  const jsonld = {
    "@context": "https://schema.org",
    "@type": "SoftwareApplication",
    name: "OctoDeck",
    description: c.description,
    url: siteURL + paths.start[c.lang],
    image: `${siteURL}img/${c.lang}-main.png`,
    screenshot: `${siteURL}img/${c.lang}-main.png`,
    applicationCategory: "CommunicationApplication",
    operatingSystem: "Windows, Linux, macOS",
    inLanguage: ["en", "de"],
    isAccessibleForFree: true,
    license: "https://www.gnu.org/licenses/gpl-3.0.html",
    offers: { "@type": "Offer", price: "0", priceCurrency: "EUR" },
    author: { "@type": "Person", name: "Holger Berkenfeld", alternateName: "DF1QR" },
    sameAs: [repoURL],
    ...(rel ? { softwareVersion: rel.tag.replace(/^v/, ""), datePublished: rel.date, downloadUrl: rel.url } : {}),
  };
  return page({ c, title: c.title, description: c.description, body, base, kind: "start", jsonld });
}

// Manual: links to the other manual, images and repo files are rewritten.
function manualPage(c) {
  const md = fs.readFileSync(path.join(root, "docs", `MANUAL.${c.lang}.md`), "utf8");
  marked.use(gfmHeadingId());
  let html = marked.parse(md);
  html = html
    .replace(/href="MANUAL\.(de|en)\.md(#[^"]*)?"/g, (_, l, h) => `href="${l}.html${h ?? ""}"`)
    .replace(/(src|href)="img\//g, '$1="../img/')
    .replace(/href="\.\.\/([^"#]+)"/g, (_, p) => `href="${repoURL}/blob/main/${p}"`)
    .replace(/href="(?!https?:|#|mailto:|\.\.\/img\/|(?:de|en)\.html)([^"]+)"/g, (_, p) => `href="${repoURL}/blob/main/docs/${p}"`);
  return page({ c, title: c.manualTitle, description: c.manualDescription, body: `<main class="manual"><div class="wrap">${html}</div></main>`, base: "../", kind: "manual" });
}

const rel = await latestRelease();
fs.rmSync(out, { recursive: true, force: true });
fs.mkdirSync(path.join(out, "de"), { recursive: true });
fs.mkdirSync(path.join(out, "manual"), { recursive: true });
fs.cpSync(path.join(root, "docs", "img"), path.join(out, "img"), { recursive: true });
fs.copyFileSync(path.join(root, "build", "appicon.svg"), path.join(out, "appicon.svg"));
fs.copyFileSync(path.join(root, "site", "style.css"), path.join(out, "style.css"));
fs.writeFileSync(path.join(out, "index.html"), startPage(content.en, rel));
fs.writeFileSync(path.join(out, "de", "index.html"), startPage(content.de, rel));
for (const c of [content.en, content.de]) fs.writeFileSync(path.join(out, "manual", `${c.lang}.html`), manualPage(c));
fs.writeFileSync(path.join(out, ".nojekyll"), "");

// Sitemap with the language alternates.
const today = new Date().toISOString().slice(0, 10);
const urls = Object.values(paths).flatMap((p) =>
  ["en", "de"].map((l) => `  <url>
    <loc>${siteURL}${p[l]}</loc>
    <lastmod>${today}</lastmod>
    <xhtml:link rel="alternate" hreflang="en" href="${siteURL}${p.en}"/>
    <xhtml:link rel="alternate" hreflang="de" href="${siteURL}${p.de}"/>
  </url>`),
);
fs.writeFileSync(
  path.join(out, "sitemap.xml"),
  `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:xhtml="http://www.w3.org/1999/xhtml">
${urls.join("\n")}
</urlset>
`,
);
// No robots.txt: crawlers read it only at the host root
// (hberkenfeld.github.io/robots.txt), not below /octodeck/. Submit the
// sitemap in the Google Search Console instead.
console.log(`site built in ${out}${rel ? ` (release ${rel.tag})` : ""}`);
