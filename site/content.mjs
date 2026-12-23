// Texts of the project page, English and German. Edited by hand; the build
// (scripts/build-site.mjs) fills in the release, the screenshots and the
// manual.

// Public address of the page (with trailing slash): canonical links,
// hreflang, sitemap and preview images are built from it.
export const siteURL = "https://hberkenfeld.github.io/octodeck/";

// Google Search Console: the content of the verification meta tag
// (google-site-verification), empty = none.
export const googleVerification = "";

export const content = {
  en: {
    lang: "en",
    other: { lang: "de", label: "Deutsch", href: "../de/" },
    title: "OctoDeck – FT8/FT4 for FlexRadio",
    locale: "en_US",
    heroAlt: "OctoDeck main window with several slices, decodes and the needed list",
    manualTitle: "OctoDeck user manual – FT8/FT4 for FlexRadio",
    manualDescription:
      "User manual of OctoDeck: installation, connecting the FlexRadio, slices, transmitting, hunting mode, Wavelog and ADIF logging, PSK Reporter and DXCC map, profiles and settings.",
    keywords: "FT8, FT4, FlexRadio, FLEX-6000, FLEX-8000, Aurora, SmartSDR, Wavelog, ham radio, amateur radio, digital modes, DXCC",
    description:
      "FT8 and FT4 for FlexRadio FLEX-6000, FLEX-8000 and Aurora: multi-slice decoding, radio control, direct Wavelog logging, no DAX and no virtual audio cables.",
    tagline: "FT8 and FT4 for FlexRadio – straight from the radio to the log.",
    lead:
      "OctoDeck talks to your FLEX over the network, decodes up to eight slices at once and logs directly to Wavelog. No DAX driver, no virtual audio cables, no CAT bridge – with or without SmartSDR.",
    beta: "Beta – in use on air. Please report bugs and ideas only as",
    issues: "GitHub issues",
    download: "Download",
    latest: "Latest version",
    released: "released",
    allReleases: "All releases and checksums",
    unsigned:
      "The packages are not code-signed yet; some virus scanners may report them (false positive). Check them with the SHA-256 sums on the release page.",
    files: {
      setup: ["Windows", "Installer"],
      portable: ["Windows", "Portable ZIP"],
      appimage: ["Linux", "AppImage"],
      dmg: ["macOS", "Universal DMG"],
    },
    macNote: "macOS: not in every release; first start via right-click → Open.",
    manual: "Manual",
    manualDe: "Deutsch",
    manualEn: "English",
    featuresTitle: "What it does",
    features: [
      ["Up to eight slices", "Decodes every slice of the radio at the same time, FT8 and FT4 mixed, Fox/Hound on one slice and normal FT8 on another."],
      ["Network audio", "Receive and transmit audio go over the radio's network streams. No DAX driver, no virtual audio cables."],
      ["With or without SmartSDR", "Without SmartSDR or Maestro OctoDeck controls the radio itself: slices, antennas, AGC, preamp, power, Tune and ATU, LED meters."],
      ["Power Genius XL and Tuner Genius XL", "Operate/Standby, Bypass, Autotune and their own meters – shown only when the device is present."],
      ["Wavelog and ADIF", "Logs directly to Wavelog, always keeps its own ADIF log and can send each QSO via UDP to N1MM+, DXLog and others."],
      ["Strong decoder", "ft8_lib with several passes, subtraction and a-priori (AP) decoding that finds weak replies to your own call."],
      ["Network", "Several windows or computers of one station: every QSO is known everywhere at once, and only one station transmits per band."],
      ["Contest mode", "WW Digi, ARRL Digi, RSGB FT4 and World Wide Award: contest CQ and exchange, dupes, live score and multipliers, hunting by contest value and Cabrillo export."],
      ["Needed list and hunting mode", "New DXCC, zones, bands and DXpeditions at a glance; the hunting mode calls them automatically."],
      ["DXCC and CQ zone map", "Worked and confirmed entities and zones per band, mode and year, with live greyline and missing DXpeditions in red."],
      ["PSK Reporter map", "Where am I heard: reception reports on a world map with greyline, live via MQTT."],
      ["Profiles", "Several callsigns or radios, each with its own settings and log, side by side in their own windows."],
    ],
    shotsTitle: "Screenshots",
    shots: [
      ["main", "Main window with several slices"],
      ["slice", "Slice with decodes and band strip"],
      ["dxcc", "DXCC map"],
      ["psk", "PSK Reporter: where am I heard"],
      ["logbook", "Logbook"],
      ["profiles", "Profiles"],
    ],
    reqTitle: "Requirements",
    req: [
      "FlexRadio FLEX-6000, FLEX-8000 or Aurora (AU-510/520) with SmartSDR v3 or newer on the radio",
      "Windows 10/11 (64 bit), Linux (AppImage, GTK4/WebKitGTK 6.0, e.g. Ubuntu 24.04+, Mint 22+) or macOS",
      "Network connection to the radio (local network or VPN)",
      "Optional: Wavelog for logging and worked-before data",
    ],
    contactTitle: "Feedback",
    contact: "Bugs and ideas only as GitHub issues, please – that way nothing gets lost and others can see what is already known.",
    footer: "Idea and development: Holger Berkenfeld, DF1QR · Contact: support@hamcloud.net",
    license: "Free software under the GPL-3.0-or-later.",
    source: "Source code",
    privacy: "Privacy",
    built: "Page built",
  },
  de: {
    lang: "de",
    other: { lang: "en", label: "English", href: "../" },
    title: "OctoDeck – FT8/FT4 für FlexRadio",
    locale: "de_DE",
    heroAlt: "OctoDeck-Hauptfenster mit mehreren Slices, Dekodierungen und Needed-Liste",
    manualTitle: "OctoDeck Bedienungsanleitung – FT8/FT4 für FlexRadio",
    manualDescription:
      "Bedienungsanleitung von OctoDeck: Installation, Verbindung zum FlexRadio, Slices, Senden, Jagdmodus, Loggen in Wavelog und ADIF, PSK-Reporter- und DXCC-Karte, Profile und Einstellungen.",
    keywords: "FT8, FT4, FlexRadio, FLEX-6000, FLEX-8000, Aurora, SmartSDR, Wavelog, Amateurfunk, Digimodes, DXCC",
    description:
      "FT8 und FT4 für FlexRadio FLEX-6000, FLEX-8000 und Aurora: mehrere Slices gleichzeitig dekodieren, Radiosteuerung, direkt in Wavelog loggen, ohne DAX und ohne virtuelle Audiokabel.",
    tagline: "FT8 und FT4 für FlexRadio – direkt vom Radio ins Log.",
    lead:
      "OctoDeck spricht über das Netzwerk mit deinem FLEX, dekodiert bis zu acht Slices gleichzeitig und loggt direkt in Wavelog. Ohne DAX-Treiber, ohne virtuelle Audiokabel, ohne CAT-Brücke – mit oder ohne SmartSDR.",
    beta: "Beta – im Funkbetrieb im Einsatz. Fehler und Ideen bitte ausschließlich als",
    issues: "GitHub-Issue",
    download: "Download",
    latest: "Aktuelle Version",
    released: "veröffentlicht am",
    allReleases: "Alle Versionen und Prüfsummen",
    unsigned:
      "Die Pakete sind noch nicht code-signiert; manche Virenscanner melden sie deshalb (Fehlalarm). Prüfen lassen sie sich mit den SHA-256-Summen auf der Release-Seite.",
    files: {
      setup: ["Windows", "Installer"],
      portable: ["Windows", "Portable ZIP"],
      appimage: ["Linux", "AppImage"],
      dmg: ["macOS", "Universal-DMG"],
    },
    macNote: "macOS: nicht bei jeder Version; erster Start per Rechtsklick → Öffnen.",
    manual: "Anleitung",
    manualDe: "Deutsch",
    manualEn: "English",
    featuresTitle: "Was es kann",
    features: [
      ["Bis zu acht Slices", "Dekodiert alle Slices des Radios gleichzeitig, FT8 und FT4 gemischt, Fox/Hound auf einer Slice und normales FT8 auf einer anderen."],
      ["Audio übers Netzwerk", "Empfangs- und Sendeaudio laufen über die Netzwerk-Streams des Radios. Kein DAX-Treiber, keine virtuellen Audiokabel."],
      ["Mit oder ohne SmartSDR", "Ohne SmartSDR oder Maestro steuert OctoDeck das Radio selbst: Slices, Antennen, AGC, Vorverstärker, Leistung, Tune und ATU, LED-Anzeigen."],
      ["Power Genius XL und Tuner Genius XL", "Operate/Standby, Bypass, Autotune und eigene Messwerte – nur eingeblendet, wenn das Gerät vorhanden ist."],
      ["Wavelog und ADIF", "Loggt direkt in Wavelog, führt immer ein eigenes ADIF-Log und sendet jedes QSO auf Wunsch per UDP an N1MM+, DXLog und andere."],
      ["Starker Dekoder", "ft8_lib mit mehreren Durchgängen, Subtraktion und AP-Dekodierung, die schwache Antworten an das eigene Rufzeichen findet."],
      ["Netzwerk", "Mehrere Fenster oder Rechner einer Station: Jedes QSO ist sofort überall bekannt, und pro Band sendet nur eine Station."],
      ["Contest-Modus", "WW Digi, ARRL Digi, RSGB FT4 und World Wide Award: Contest-CQ und Austausch, Dupes, Punktestand und Multis live, Jagd nach Contest-Wert und Cabrillo-Export."],
      ["Needed-Liste und Jagdmodus", "Neue DXCC, Zonen, Bänder und DXpeditionen auf einen Blick; der Jagdmodus ruft sie automatisch an."],
      ["DXCC- und CQ-Zonen-Karte", "Gearbeitete und bestätigte Gebiete und Zonen je Band, Mode und Jahr, mit Live-Greyline und fehlenden DXpeditionen in Rot."],
      ["PSK-Reporter-Karte", "Wo werde ich gehört: Empfangsberichte auf einer Weltkarte mit Greyline, live per MQTT."],
      ["Profile", "Mehrere Rufzeichen oder Radios, jedes mit eigenen Einstellungen und eigenem Log, nebeneinander in eigenen Fenstern."],
    ],
    shotsTitle: "Bilder",
    shots: [
      ["main", "Hauptfenster mit mehreren Slices"],
      ["slice", "Slice mit Dekodierungen und Bandstreifen"],
      ["dxcc", "DXCC-Karte"],
      ["psk", "PSK Reporter: wo werde ich gehört"],
      ["logbook", "Logbuch"],
      ["profiles", "Profile"],
    ],
    reqTitle: "Voraussetzungen",
    req: [
      "FlexRadio FLEX-6000, FLEX-8000 oder Aurora (AU-510/520) mit SmartSDR ab Version 3 im Radio",
      "Windows 10/11 (64 Bit), Linux (AppImage, GTK4/WebKitGTK 6.0, z. B. Ubuntu 24.04+, Mint 22+) oder macOS",
      "Netzwerkverbindung zum Radio (lokales Netz oder VPN)",
      "Optional: Wavelog fürs Loggen und die Worked-Before-Daten",
    ],
    contactTitle: "Rückmeldungen",
    contact: "Fehler und Ideen bitte ausschließlich als GitHub-Issue – so geht nichts verloren, und andere sehen, was schon bekannt ist.",
    footer: "Idee und Entwicklung: Holger Berkenfeld, DF1QR · Kontakt: support@hamcloud.net",
    license: "Freie Software unter der GPL-3.0-or-later.",
    source: "Quellcode",
    privacy: "Datenschutz",
    built: "Seite erstellt",
  },
};
