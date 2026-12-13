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
  "slices.none": "Keine Slices – mit dem FLEX verbinden und in SmartSDR einen Slice öffnen.",
  "slice.decode": "Dekodieren",
  "slice.stop": "Stopp",
  "decode.time": "UTC",
  "decode.snr": "dB",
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
  "settings.txNarrow": "TX-Filter beim Senden schmal um die TX-Frequenz legen (−100/+150 Hz)",
  "settings.autoFreeCQ": "Bei CQ automatisch eine freie Frequenz wählen",
  "settings.txWatchdog": "TX-Watchdog: Wiederholung stoppen nach (Minuten, 0 = nie)",
  "settings.save": "Speichern",
  "settings.saved": "Gespeichert",
  "settings.testWavelog": "Wavelog testen",
  "wavelog.ok": "Wavelog erreichbar, Version",
  "log.title": "Radio-Status",
  "tx.slice": "Slice",
  "tx.enable": "TX freigeben",
  "tx.disable": "TX sperren",
  "tx.freq": "TX-Freq (Hz)",
  "tx.level": "Pegel",
  "tx.free": "Frei",
  "occ.title": "Belegung im gewählten Durchgang, letzte Durchgänge",
  "occ.none": "Noch keine Belegungsdaten für diesen Durchgang",
  "tx.period": "Durchgang (CQ)",
  "tx.even": "1. (gerade)",
  "tx.odd": "2. (ungerade)",
  "tx.send": "Senden",
  "tx.halt": "HALT",
  "tx.off": "TX aus",
  "tx.ready": "TX bereit",
  "tx.pending": "Wartet auf",
  "tx.sending": "SENDET",
  "tx.watchdog": "TX-Watchdog hat gestoppt",
  "tx.rxLost": "TX gestoppt: kein Empfangsaudio vom FLEX (Netzwerk gestört?)",
  "tx.noCall": "Erst eigenes Rufzeichen in den Einstellungen eintragen",
  "tx.noSlice": "Noch kein TX-Slice: erst Doppelklick auf eine Dekodierung oder CQ in einem Slice",
  "qso.cq": "CQ-Ruf",
  "qso.sent_grid": "Anruf an",
  "qso.sent_report": "Rapport an",
  "qso.sent_r_rpt": "R-Rapport an",
  "qso.sent_rr73": "RR73 an",
  "qso.sent_73": "73 an",
  "qso.idle": "",
  "qso.logged": "In Wavelog geloggt",
  "qso.notLogged": "Nicht geloggt",
  "tx.hint": "Doppelklick auf eine Dekodierung startet ein QSO, „CQ“ im Slice ruft CQ (nochmal klicken = Stopp) – beide mit Auto-Sequenz, TX wechselt automatisch auf den Slice; fertige QSOs gehen nach Wavelog. CQ wählt automatisch die größte freie Lücke des gewählten Durchgangs; „Frei“ verschiebt einen laufenden Ruf erneut dorthin (Balken über der Liste: grün frei, orange/rot belegt). „Senden“ schickt den Text frei (ohne Automatik) in jedem eigenen Durchgang bis HALT. Schon gearbeitete Stationen (Band + Betriebsart) sind grau durchgestrichen und beim CQ/73-Filter ausgeblendet. Anrufe an dich sind orange, eigene Aussendungen rot hinterlegt, beide auch bei aktivem CQ/73-Filter. ESC = HALT. Leistung in SmartSDR einstellen; der Pegel (90–100 %) muss hoch genug sein, damit sie erreicht wird.",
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
  "slices.none": "No slices – connect to the FLEX and open a slice in SmartSDR.",
  "slice.decode": "Decode",
  "slice.stop": "Stop",
  "decode.time": "UTC",
  "decode.snr": "dB",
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
  "settings.txNarrow": "Narrow the TX filter around the TX frequency while transmitting (−100/+150 Hz)",
  "settings.autoFreeCQ": "Pick a free frequency automatically when calling CQ",
  "settings.txWatchdog": "TX watchdog: stop repeating after (minutes, 0 = never)",
  "settings.save": "Save",
  "settings.saved": "Saved",
  "settings.testWavelog": "Test Wavelog",
  "wavelog.ok": "Wavelog reachable, version",
  "log.title": "Radio status",
  "tx.slice": "Slice",
  "tx.enable": "Enable TX",
  "tx.disable": "Disable TX",
  "tx.freq": "TX freq (Hz)",
  "tx.level": "Level",
  "tx.free": "Free",
  "occ.title": "Occupancy in the selected period, last periods",
  "occ.none": "No occupancy data for this period yet",
  "tx.period": "Period (CQ)",
  "tx.even": "1st (even)",
  "tx.odd": "2nd (odd)",
  "tx.send": "Send",
  "tx.halt": "HALT",
  "tx.off": "TX off",
  "tx.ready": "TX ready",
  "tx.pending": "Waiting for",
  "tx.sending": "TRANSMITTING",
  "tx.watchdog": "TX watchdog stopped",
  "tx.rxLost": "TX stopped: no receive audio from the FLEX (network disturbed?)",
  "tx.noCall": "Enter your callsign in the settings first",
  "tx.noSlice": "No TX slice yet: double-click a decode or press CQ in a slice first",
  "qso.cq": "calling CQ",
  "qso.sent_grid": "calling",
  "qso.sent_report": "report to",
  "qso.sent_r_rpt": "R-report to",
  "qso.sent_rr73": "RR73 to",
  "qso.sent_73": "73 to",
  "qso.idle": "",
  "qso.logged": "Logged to Wavelog",
  "qso.notLogged": "Not logged",
  "tx.hint": "Double-click a decode to start a QSO, \"CQ\" in a slice calls CQ (click again to stop) – both with auto-sequence, TX moves to that slice automatically; completed QSOs go to Wavelog. CQ picks the widest free gap of the selected period automatically; \"Free\" moves a running call there again (strip above the list: green free, orange/red busy). \"Send\" transmits free text (no automation) in every own period until HALT. Stations already worked (band + mode) are grey and struck through, and hidden with the CQ/73 filter. Calls to you are orange, own transmissions red, both also with the CQ/73 filter on. ESC = HALT. Set TX power in SmartSDR; the level (90–100 %) must be high enough to reach it.",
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
