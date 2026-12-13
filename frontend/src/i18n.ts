// UI strings. Add a key to BOTH languages.
export type Lang = "de" | "en";

const de = {
  "app.subtitle": "FT8 · FT4 · MSK144 für FlexRadio",
  "radio.connect": "Verbinden",
  "radio.disconnect": "Trennen",
  "radio.connected": "Verbunden",
  "radio.disconnected": "Nicht verbunden",
  "clock.check": "Uhr prüfen",
  "clock.offset": "Zeitabweichung",
  "clock.warn": "Uhr weicht zu stark ab – NTP prüfen!",
  "clock.unknown": "Zeit unbekannt",
  "slices.title": "Slices",
  "slices.empty": "Noch keine Dekodierungen.",
  "slice.decode": "Dekodieren",
  "slice.stop": "Stopp",
  "decode.time": "UTC",
  "decode.snr": "Score",
  "decode.dt": "DT",
  "decode.freq": "Freq",
  "decode.msg": "Nachricht",
  "settings.title": "Einstellungen",
  "settings.language": "Sprache",
  "settings.callsign": "Rufzeichen",
  "settings.grid": "Locator",
  "settings.radioHost": "FLEX (IP/Hostname)",
  "settings.wavelogUrl": "Wavelog-URL",
  "settings.wavelogKey": "Wavelog-API-Key",
  "settings.wavelogStation": "Station-Profil-ID",
  "settings.ntp": "NTP-Server",
  "settings.decodeMaxAge": "Dekodierungen ausblenden nach (Minuten, 0 = nie)",
  "settings.logDecodes": "Alle Dekodierungen in Datei protokollieren",
  "settings.save": "Speichern",
  "settings.saved": "Gespeichert",
  "settings.testWavelog": "Wavelog testen",
  "wavelog.ok": "Wavelog erreichbar, Version",
  "log.title": "Radio-Status",
  "error": "Fehler",
};

const en: Record<keyof typeof de, string> = {
  "app.subtitle": "FT8 · FT4 · MSK144 for FlexRadio",
  "radio.connect": "Connect",
  "radio.disconnect": "Disconnect",
  "radio.connected": "Connected",
  "radio.disconnected": "Not connected",
  "clock.check": "Check clock",
  "clock.offset": "Clock offset",
  "clock.warn": "Clock offset too large – check NTP!",
  "clock.unknown": "Time unknown",
  "slices.title": "Slices",
  "slices.empty": "No decodes yet.",
  "slice.decode": "Decode",
  "slice.stop": "Stop",
  "decode.time": "UTC",
  "decode.snr": "Score",
  "decode.dt": "DT",
  "decode.freq": "Freq",
  "decode.msg": "Message",
  "settings.title": "Settings",
  "settings.language": "Language",
  "settings.callsign": "Callsign",
  "settings.grid": "Grid",
  "settings.radioHost": "FLEX (IP/hostname)",
  "settings.wavelogUrl": "Wavelog URL",
  "settings.wavelogKey": "Wavelog API key",
  "settings.wavelogStation": "Station profile ID",
  "settings.ntp": "NTP server",
  "settings.decodeMaxAge": "Hide decodes after (minutes, 0 = never)",
  "settings.logDecodes": "Write all decodes to a log file",
  "settings.save": "Save",
  "settings.saved": "Saved",
  "settings.testWavelog": "Test Wavelog",
  "wavelog.ok": "Wavelog reachable, version",
  "log.title": "Radio status",
  "error": "Error",
};

export type Key = keyof typeof de;

const dict: Record<Lang, Record<Key, string>> = { de, en };
let current: Lang = "de";

export function setLang(lang: Lang) {
  current = lang;
  document.documentElement.lang = lang;
  applyTranslations();
}

export function getLang(): Lang {
  return current;
}

export function t(key: Key): string {
  return dict[current][key] ?? key;
}

// Fills every element that has a data-i18n="key" attribute.
export function applyTranslations(root: ParentNode = document) {
  root.querySelectorAll<HTMLElement>("[data-i18n]").forEach((el) => {
    el.textContent = t(el.dataset.i18n as Key);
  });
}
