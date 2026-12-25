# OctoDeck – Bedienungsanleitung

*Deutsch · [English](MANUAL.en.md)*

OctoDeck ist ein FT8/FT4-Programm für FlexRadio-Transceiver (FLEX-6000, FLEX-8000 und Aurora). Es spricht direkt mit dem Radio über das Netzwerk. DAX-Treiber, virtuelle Audiokabel oder CAT-Brücken braucht es nicht.

- **Bis zu acht Slices gleichzeitig dekodieren** – ohne weitere Zusatzprogramme. Wie viele Slices es sind, hängt vom Radio ab (FLEX-6700: acht). Jede Slice hat ihren eigenen Mode: FT8 und FT4 lassen sich mischen, ebenso normales FT8 auf einer Slice und Fox/Hound für eine DXpedition auf einer anderen.
- **Mit oder ohne SmartSDR:** Läuft kein SmartSDR oder Maestro, steuert OctoDeck das Radio selbst. Es öffnet Slices und stellt Antennen, AGC, Vorverstärker, Leistung, Tune und ATU ein. Leistung, SWR und ALC zeigt es als LED-Balken an, siehe [Kapitel 2](#2-erster-start-und-einrichtungsassistent) und [Kapitel 3](#3-das-hauptfenster).
- **Power Genius XL:** Meldet das Radio eine PGXL, zeigt OctoDeck sie mit Operate/Standby und eigenen Messwerten an.
- **Contest-Betrieb** für WW Digi, ARRL Digi und RSGB FT4: Contest-CQ, Austausch, Dupes, Multiplikatoren, Punktestand, Jagd nach Contest-Wert und Cabrillo-Export, siehe [Kapitel 4](#4-betrieb-anrufen-cq-automatische-abwicklung).
- **Loggen** primär direkt in **Wavelog**. Daneben schreibt OctoDeck immer ein eigenes ADIF-Log und kann jedes QSO per **UDP** an andere Logger senden (N1MM+, DXLog, WSJT-X-Format, ADIF), siehe [Kapitel 10](#10-logbuch-wavelog-und-adif).

![Hauptfenster](img/de-main.png)

## Inhalt

1. [Installation](#1-installation)
2. [Erster Start und Einrichtungsassistent](#2-erster-start-und-einrichtungsassistent)
3. [Das Hauptfenster](#3-das-hauptfenster)
4. [Betrieb: Anrufen, CQ, automatische Abwicklung](#4-betrieb-anrufen-cq-automatische-abwicklung)
5. [Sendefrequenz, Hold und Fake-Split](#5-sendefrequenz-hold-und-fake-split)
6. [Needed-Liste und Jagdmodus](#6-needed-liste-und-jagdmodus)
7. [DXpeditionen und Fox/Hound](#7-dxpeditionen-und-foxhound)
8. [Mehrfach-Antwort](#8-mehrfach-antwort)
9. [Alarme, Sperrliste, LoTW](#9-alarme-sperrliste-lotw)
10. [Logbuch, Wavelog und ADIF](#10-logbuch-wavelog-und-adif)
11. [PSK Reporter und Weltkarte](#11-psk-reporter-und-weltkarte)
12. [Zeit und DT-Korrektur](#12-zeit-und-dt-korrektur)
13. [Einstellungen im Überblick](#13-einstellungen-im-überblick)
14. [Sicherheit beim Senden](#14-sicherheit-beim-senden)
15. [Fehlersuche](#15-fehlersuche)
16. [Dateien und Kontakt](#16-dateien-und-kontakt)

---

## 1. Installation

Die Pakete gibt es auf der [Release-Seite](https://github.com/hberkenfeld/octodeck/releases).

| System | Datei | Hinweis |
|---|---|---|
| Windows 10/11 | `OctoDeck-X.Y.Z-windows-amd64-setup.exe` | Installiert nach `C:\Program Files\hamcloud.net\OctoDeck`. Das Paket ist nicht signiert. Warnt SmartScreen, wähle „Weitere Informationen“ und dann „Trotzdem ausführen“. |
| Windows 10/11, ohne Installation | `OctoDeck-X.Y.Z-windows-amd64-portable.zip` | Entpacken und `octodeck.exe` starten. |
| macOS 11+ | `OctoDeck-X.Y.Z-macos-universal.dmg` | OctoDeck in „Programme“ ziehen. Den ersten Start mit Rechtsklick → „Öffnen“ ausführen. Die macOS-Version gibt es nur bei Hauptversionen (z. B. 1.0.0); bei Zwischenversionen die letzte Hauptversion nutzen. |
| Linux | `OctoDeck-X.Y.Z-linux-x86_64.AppImage` | Vorher `chmod +x` ausführen. Benötigt GTK 4 / WebKitGTK 6.0 (Ubuntu 24.04+, Mint 22+, Debian 13+) und `libfuse2t64`. |

**Virenscanner-Warnung:** Weil die Dateien noch nicht signiert sind, melden manche Scanner (z. B. Windows Defender, Norton „Win32:Malware-gen“) sie aus reiner Vorsicht – ein Fehlalarm. Jedes Release baut GitHub direkt aus dem öffentlichen Quellcode. Prüfen kannst du eine Datei über ihre SHA-256 (PowerShell: `Get-FileHash <Datei>`) im Vergleich mit `SHA256SUMS.txt` auf der Release-Seite oder mit `gh attestation verify <Datei> --repo hberkenfeld/octodeck`.

Ein Update installierst du einfach über die alte Version. Die Einstellungen bleiben erhalten. Gibt es eine neue Version, erscheint unten rechts in der Statusleiste **⬆ Update x.y.z**. Ein Klick darauf öffnet die Release-Seite.

## 2. Erster Start und Einrichtungsassistent

Beim Start erscheint kurz das Startbild mit Version und Kontakt. Beim allerersten Start folgt der **Einrichtungsassistent**:

![Einrichtungsassistent](img/de-wizard.png)

1. **Sprache und Darstellung:** Deutsch oder Englisch, dunkles oder helles Layout.
2. **Station:** Rufzeichen und Locator (4 oder 6 Stellen).
3. **Radio:** **Radio suchen** horcht 3 Sekunden auf die Ankündigungen der FlexRadios im lokalen Netz. Ein gefundenes Radio wird übernommen. Ist das Radio nur über VPN, ZeroTier oder Routing erreichbar, trägst du die IP-Adresse von Hand ein.
4. **Wavelog (optional):** URL, API-Key und Station-ID, mit Test-Button. Ohne Wavelog lässt du die Felder leer.
5. **Fertig:** Schalter für den Datenschutz: PSK-Reporter-Upload, Livefeed und Update-Prüfung. Daneben steht ein Link zur [Datenschutzerklärung](../PRIVACY.md). Dann speichern und auf Wunsch gleich verbinden.

Den Assistenten startest du jederzeit wieder über **Einstellungen ▾ → Einrichtungsassistent**.

**Mit oder ohne SmartSDR:** Beim Verbinden prüft OctoDeck, ob SmartSDR, Maestro oder ein anderes Bedienprogramm mit dem Radio verbunden ist.
- **Läuft eins**, arbeitet OctoDeck mit dessen Slices.
- **Läuft keins**, meldet sich OctoDeck selbst als Bedienprogramm am Radio an. Die Statusleiste zeigt dann „Verbunden · … · eigenständig“. OctoDeck öffnet die Slices, die es zuletzt dekodiert hat, und dekodiert sie sofort. Beim ersten Mal ist das eine Slice auf 20 m FT8. Dafür braucht das Radio SmartSDR v3 oder neuer.
- **Wird SmartSDR oder Maestro geschlossen**, verbindet sich OctoDeck nach 3 Sekunden neu und arbeitet eigenständig weiter.
- **Wird SmartSDR später gestartet**, laufen beide nebeneinander, sofern das Radio zwei Bedienprogramme zulässt (Multi-Flex).

**Vor dem ersten Senden:**
- Die Slices auf **DIGU** stellen. OctoDeck macht das beim Bandwechsel selbst.
- Die Sendeleistung festlegen, in SmartSDR oder in OctoDeck unter **Leistung**.
- Andere Programme mit DAX TX schließen, also SmartSDR DAX, WSJT-X oder JTDX (siehe [Fehlersuche](#15-fehlersuche)).

### Über das Internet: SmartLink

> **Derzeit nur in Testversionen** (`…-dev.…`): SmartLink wird in den Release-Versionen freigeschaltet, sobald FlexRadio OctoDeck eine eigene Client-ID zugeteilt hat. In Release-Versionen fehlen die SmartLink-Einstellungen.

Statt über das lokale Netz oder ein VPN kann OctoDeck das Radio über **FlexRadio SmartLink** erreichen. Einstellungen → Radio:

1. **Verbindung:** „SmartLink (über das Internet)“ wählen.
2. **Anmelden:** E-Mail und Passwort deines SmartLink-Kontos eingeben, **Anmelden** klicken. OctoDeck speichert danach nur ein Anmelde-Token (unter Windows verschlüsselt), nie das Passwort. Mehrere Konten sind möglich; jedes Profil merkt sich sein Konto.
3. **Radios laden** und das Radio wählen, dann **Speichern** und **Verbinden**.

![SmartLink-Einstellungen](img/de-smartlink.png)

- Das Radio braucht in SmartSDR unter SmartLink eine **Portfreigabe** oder **UPnP**. Radios ohne beides sind in der Liste markiert; eine Verbindung ohne sie (Hole-Punching) kann OctoDeck noch nicht.
- Beim ersten Verbinden merkt sich OctoDeck das Zertifikat des Radios. Ändert es sich später (z. B. nach einem Firmware-Update), verweigert OctoDeck die Verbindung. **Neues Radio-Zertifikat annehmen** vergisst das gespeicherte; beim nächsten Verbinden wird das neue übernommen.
- Die Statusleiste zeigt „Verbunden · SmartLink · Radioname“. Alles andere (Slices, Senden, Betrieb ohne SmartSDR) funktioniert wie im lokalen Netz.
- Die Anmeldedaten gelten für alle Profile; **Abmelden** entfernt das gespeicherte Token.

### Verbindungsabbruch und automatisches Neuverbinden

Reißt die Verbindung zum Radio ab, ohne dass du trennst – etwa durch die nächtliche DSL-Zwangstrennung, einen VPN- oder SmartLink-Abbruch oder einen Neustart des Radios –, verbindet sich OctoDeck selbst neu:
- Erster Versuch nach 5 Sekunden, danach alle 15 Sekunden, insgesamt 5 Minuten lang (einstellbar unter Einstellungen → Radio & Zeit). Die Statusleiste zeigt „Verbindung verloren – Versuch n, bis hh:mm“; **Abbrechen** beendet die Versuche.
- Danach nimmt OctoDeck auf, was vorher lief: Dekodieren auf denselben Slices, TX auf derselben Slice, ein laufender **CQ** auf derselben Frequenz und Periode und die **Jagd** mit denselben Filtern.
- Ein QSO, das gerade lief, wird nicht fortgesetzt.
- Trennst du selbst, verbindet OctoDeck nicht neu. Ausschalten lässt sich das Ganze mit **Nach Verbindungsverlust automatisch neu verbinden**.

## 3. Das Hauptfenster

**Menüleiste oben:**

| Eintrag | Inhalt |
|---|---|
| **Betrieb** | Hauptansicht mit TX-Leiste, Needed-Liste und Slices |
| **Logbuch ▾** | *Logbuch* (alle mit OctoDeck geloggten QSOs) und *Im-/Export* (ADIF) |
| **PSK Reporter** | Wo du gehört wirst, mit Weltkarte |
| **Einstellungen ▾** | Station, Radio & Zeit, Logger, Senden & Automatik, Watchdog & Sicherheit, Alarme, Sperrliste, Anzeige, Einrichtungsassistent, Über OctoDeck |
| **Radio-Status** | Meldungen von Radio und OctoDeck. Eine Zahl am Reiter zeigt neue Meldungen an. |

![Menü Einstellungen](img/de-menu-settings.png)

Rechts in der Kopfzeile stehen die **UTC-Uhr**, der **☀/☾**-Knopf (hell/dunkel) und der **Verbindungsstatus** mit Verbinden/Trennen.

Die **Statusleiste** am unteren Fensterrand zeigt:
- die **Zeitabweichung** (NTP),
- gegebenenfalls die **DT-Korrektur**,
- den **Log-Stand** (QSOs aus Wavelog und eigenem Log),
- ganz rechts den **Update-Hinweis**, wenn es eine neue Version gibt.

Alle Anzeigen haben feste Plätze. Erscheint eine Meldung oder ändert sich ein Text, verschiebt sich der Fensterinhalt nicht.

Fast alle Bedienelemente zeigen beim Verweilen mit der Maus einen **Hilfetext**.

### TX-Leiste

| Element | Funktion |
|---|---|
| **TX-Freq** | Audiofrequenz zum Senden (500–2900 Hz). Enter übernimmt sie, auch für einen laufenden CQ oder ein laufendes QSO. |
| **Frei** | Sucht im belegten Spektrum der TX-Slice eine freie Frequenz. |
| **Hold** | Hält die TX-Frequenz fest (siehe [Abschnitt 5](#5-sendefrequenz-hold-und-fake-split)). |
| **Durchgang** | 1. (gerade) oder 2. (ungerade) Periode. Beim Antworten wählt OctoDeck automatisch die Gegenperiode. |
| **Pegel** | Pegel des Sendeaudios (Standard 100 %), wirkt sofort, auch während des Sendens. Die Leistung folgt dem Pegel quadratisch: 100 % ergibt die unter **Leistung** eingestellte Leistung, 90 % etwa 81 %, 70 % etwa 49 %. Den Pegel daher auf 100 % lassen und die Leistung mit **Leistung** einstellen. Eine Übersteuerung wie bei einem Soundkarteneingang gibt es über die API nicht. |
| **TX-Slice** | Slice, auf dem das Radio sendet, auch für Tune und ATU. So stimmst du vor dem ersten Durchgang auf dem richtigen Band ab. Läuft gerade OctoDeck-Sendebetrieb auf einem anderen Slice, wechselt er mit, wenn der neue Slice dekodiert. Sonst schaltet OctoDeck seinen Sendebetrieb ab. Im Slice-Kopf steht beim TX-Slice „TX“. Schneller geht es mit einem **Klick auf den Slice-Buchstaben** (A, B, …). |
| **Leistung** | Sendeleistung des Radios in % für das aktuelle Band. Das ist dieselbe Einstellung wie in SmartSDR. |
| **Tune** (Zahl) | Leistung für Tune in %. |
| **Tune** (Knopf) | Schaltet einen Träger zum Abstimmen ein und aus. Eine laufende Aussendung wird vorher gestoppt. Nach der eingestellten Zeit, standardmäßig 20 s, geht Tune von selbst aus. |
| **ATU** | Klick: Der eingebaute ATU stimmt ab. Rechtsklick: ATU überbrücken. Daneben steht der Zustand, zum Beispiel „ATU ok“. |
| **PWR · SWR · ALC · PA** | LED-Balken für Ausgangsleistung (0–100 W), SWR (1,0–3,0; gelb ab 1,5, rot ab 2,0) und ALC (−20 bis 0 dB; rot kurz vor 0), dazu die PA-Temperatur. Alle Werte misst das Radio. Ein heller Strich hält den Spitzenwert 1,5 s lang. Liegt das SWR beim Senden länger als 1 s über der SWR-Grenze (Standard 3,0), stoppt OctoDeck die Aussendung und meldet es im Radio-Log. Bei Tune greift diese Abschaltung nicht, damit der ATU abstimmen kann. |
| **TX bereit / gesperrt** | Zustand der Sendesperre des Radios. „TX gesperrt“ nennt den Grund, zum Beispiel eine Frequenz außerhalb des Bandes. |
| **PGXL** (eigene Zeile) | Erscheint nur, wenn das Radio eine Power Genius XL meldet. **Operate** und **Standby** schalten die Endstufe um, daneben steht ihr Zustand (STANDBY, IDLE, TRANSMIT_A, FAULT …). LED-Balken für Ausgangsleistung (0–1500 W) und SWR am Ausgang der Endstufe, dazu Ansteuerleistung, Temperatur und Strom. Die SWR-Grenze gilt auch für den Ausgang der Endstufe. OctoDeck steuert die Endstufe über das Radio, eine eigene Verbindung zur PGXL ist nicht nötig. |
| **TGXL** (eigene Zeile) | Erscheint nur, wenn das Radio einen Tuner Genius XL meldet. **Operate** und **Standby** schalten ihn um, **Bypass** überbrückt ihn. **Autotune** stimmt automatisch ab, ein zweiter Klick bricht ab. Der Tuner tastet das Radio dabei selbst, eine laufende OctoDeck-Aussendung wird vorher gestoppt. Daneben stehen der Zustand, LED-Balken für Leistung und SWR und die Relaisstellungen C1, L und C2. Auch den Tuner steuert OctoDeck über das Radio. |
| Nachrichtenfeld + **Senden** | Freie Nachricht, ohne automatische Abwicklung. Wird in jedem eigenen Durchgang gesendet, bis du HALT drückst. |
| **HALT** (oder **Esc**) | Bricht jede Sendung sofort ab und stoppt die Automatik. |
| **Antworten an** | Wer aus der Warteschlange als Nächster dran ist: erster Anrufer, größte Entfernung oder stärkstes Signal. |
| **Mehrfach (2)** | Mehrfach-Antwort ([Abschnitt 8](#8-mehrfach-antwort)). |
| **Warteschlange** | Wartende Anrufer. Klick entfernt einen, Doppelklick zieht ihn vor. |

### Slices

Jede Slice des Radios hat ein eigenes Feld:

**Slice öffnen:** Die Schaltfläche **+ Slice** neben der Überschrift öffnet ein Menü. Dort wählst du oben FT8 oder FT4 und darunter das Band. OctoDeck öffnet dann im Radio eine neue Slice in DIGU auf der üblichen Frequenz und startet die Dekodierung sofort. Läuft SmartSDR oder Maestro, gehört die neue Slice zu diesem Programm. Läuft keins, gehört sie OctoDeck selbst. Jede neue Slice bekommt einen eigenen Panadapter. Die RX-Antenne gehört im Radio zum Panadapter, nicht zur Slice. Mit eigenem Panadapter kann also jede Slice eine andere RX-Antenne haben. Slices, die sich einen Panadapter teilen, etwa zwei in SmartSDR geöffnete, wechseln die Antenne gemeinsam. Hat das Radio keinen Panadapter mehr frei, kommt die Slice auf einen vorhandenen. Die Antenne übernimmt OctoDeck von einer vorhandenen Slice. Beim Schließen entfernt OctoDeck den Panadapter mit, wenn keine andere Slice darauf liegt. Sind alle Empfänger des Radios belegt, meldet OctoDeck das im Radio-Log.

![Slice mit Bandleiste und Kontextmenü](img/de-slice.png)

- **Kopf:**
  - Frequenz, Modulation und Antenne. Mit dem **Mausrad über der Frequenz** stimmst du in 100-Hz-Schritten ab. **Ein Klick auf Modulation und Antenne** öffnet ein Menü für RX-Antenne, TX-Antenne, AGC und Vorverstärker beziehungsweise Dämpfung.
  - Filter **CQ/73** zeigt nur CQ- und 73-Meldungen, Filter **LoTW** nur LoTW-Nutzer.
  - **Band** stellt die Slice auf die FT8/FT4-Frequenz oder eine DXpeditions-Frequenz. Bei jedem Bandwechsel, auch über SmartSDR, leert OctoDeck die Dekodierliste und die Bandleiste der Slice.
  - **FT8/FT4** wechselt die Betriebsart.
  - **Dekodieren/Stopp** schaltet die Dekodierung.
  - **CQ** ruft CQ auf dieser Slice.
  - **✕** schließt die Slice im Radio. Der erste Klick färbt die Schaltfläche rot, erst ein zweiter Klick innerhalb von 3 s schließt sie. Eine laufende Aussendung auf der Slice wird vorher gestoppt.
- **Bandleiste:**
  - Balken zeigen die Belegung im gewählten Durchgang, je höher, desto stärker das Signal. Lücken sind frei.
  - Die rote Markierung ist deine TX-Frequenz.
  - Die Skala hat alle 250 Hz einen Strich und alle 500 Hz eine Beschriftung.
  - **Ein Klick in die Leiste setzt die TX-Frequenz.**
- **Dekodierungen:**
  - Die Spalten sind Zeit, SNR, DT, Audiofrequenz, Nachricht und Land mit Abzeichen.
  - **Abzeichen:** `DXCC`, `Zone`, `Jahr`, `Band` und `Mode` stehen für „neu“. `DXped` steht für eine aktive DXpedition, `F/H` für einen Fox/Hound-Fox, `L` für einen LoTW-Nutzer.
  - **Zeilenfarben:**
    - Orange: Jemand ruft dich.
    - Rot hinterlegt: deine eigenen Aussendungen.
    - Grau durchgestrichen: schon gearbeitet.
    - Grau kursiv: ein gerichteter CQ, der nicht für dich gilt.
  - **AP-Dekodierung:** OctoDeck kennt dein Rufzeichen und, während ein QSO läuft, das Rufzeichen der Gegenstation. Findet der normale Dekoder ein Signal nicht, versucht er es noch einmal mit diesen Rufzeichen als Vorwissen. So kommen schwache Antworten an dich durch, die sonst fehlen würden. Solche Zeilen tragen hinter der Nachricht die Marke `a2` (an dich) oder `a3` (an dich, von der Gegenstation). Eine Prüfung verwirft Treffer mit zu vielen Bitfehlern. Ausschalten kannst du die AP-Dekodierung unter Einstellungen → Anzeige.
- **Bedienung:** Doppelklick antwortet. Rechtsklick öffnet ein Menü mit *Antworten* und *Sperren/Entsperren*.

## 4. Betrieb: Anrufen, CQ, automatische Abwicklung

- **Station anrufen:** Doppelklick auf eine Dekodierung, also einen CQ oder ein 73/RR73. TX wechselt dabei automatisch auf diese Slice. Danach läuft das QSO automatisch ab:
  - Locator → Rapport → R-Rapport → RR73/73.
  - Das fertige QSO wird geloggt: Wavelog, eigenes ADIF und eventuell UDP.
  - **Sofort senden:** Fällt der Klick in deinen Sendedurchgang, sendet OctoDeck noch im selben Durchgang. Bis 2 s nach Durchgangsbeginn geht die ganze Nachricht etwas später raus. Bei FT8 bis 3,5 s sendet OctoDeck zeitrichtig und lässt den schon fälligen Anfang weg. Ein normal starkes Signal ist so noch dekodierbar. Erst bei späterem Klick wartet OctoDeck auf den nächsten Durchgang. Bei FT4 liegt die Grenze bei 1 s.
- **CQ rufen:** **CQ** im Slice-Kopf klicken. Erneut klicken stoppt den CQ.
  - Der CQ läuft weiter, bis du ihn stoppst (CQ-Knopf, HALT/Esc) oder der **TX-Watchdog** greift (keine Antwort für die eingestellte Zeit, Standard 6 min). Nach jedem QSO und jedem Fehlschlag ruft OctoDeck wieder CQ oder nimmt den nächsten aus der Warteschlange.
  - Rufst du während des CQ selbst eine Station an (Doppelklick, auf derselben Slice), ruft OctoDeck nach diesem QSO wieder CQ.
  - **Richtung wählen:** Rechtsklick auf **CQ** öffnet ein Menü mit *CQ (an alle)*, *CQ DX*, *CQ EU*, *CQ NA*, *CQ SA*, *CQ AF*, *CQ AS* und *CQ OC*. Die Auswahl gilt für alle folgenden CQ-Rufe, bis du sie änderst; der Knopf zeigt sie an (z. B. „CQ DX“). Läuft der CQ schon, wechselt er sofort, sonst startet er auf dieser Slice.
  - Bei gerichtetem CQ kommen nur passende Anrufer in die Warteschlange: bei *CQ DX* nur Stationen von anderen Kontinenten, bei *CQ NA* nur Nordamerika usw. Stationen, deren Kontinent unbekannt ist, werden genommen. Den eigenen Kontinent bestimmt OctoDeck aus dem Rufzeichen oder aus Einstellungen → Station.
  - Nach einem Neustart ruft OctoDeck wieder an alle.
  - Anrufer werden automatisch beantwortet. Nach jedem QSO geht es zurück zum CQ.
  - Rufen mehrere Stationen, kommen bis zu drei in die **Warteschlange**. Sie werden nacheinander ohne neuen CQ gearbeitet.
  - Ein Anrufer verfällt nach 3 Minuten ohne Signal (einstellbar) oder wenn er mit jemand anderem arbeitet.
- **Wiederholungen:** Antwortet die Gegenstation nicht, wiederholt OctoDeck den letzten Durchgang einige Male und gibt dann auf. Meldet sich die Station innerhalb von 3 Minuten doch noch, geht das QSO automatisch weiter, sofern kein anderes läuft.
- **Gerichtete CQs:** `CQ DX` aus dem eigenen Kontinent und `CQ NA/SA/AS/OC/AF` für andere Kontinente erscheinen grau. OctoDeck beantwortet sie nie.

### Contest-Betrieb

Im Reiter **Contest** wählst du einen Contest. Solange einer gewählt ist, arbeitet OctoDeck im Contest-Modus; „Aus“ schaltet zurück auf normalen Betrieb.

![Contest-Reiter](img/de-contest.png)

| Contest | CQ | Austausch | Punkte | Multiplikatoren |
|---|---|---|---|---|
| WW Digi DX Contest | `CQ WW` | 4-stelliger Locator | 1 + 1 je volle 3000 km | Großfelder (2 Zeichen) je Band |
| ARRL International Digital Contest | `CQ TEST` | 4-stelliger Locator | 1 + 1 je angefangene 500 km (mind. 1) | keine |
| RSGB FT4 Series | normaler CQ | Rapport | 1 je QSO | DXCC-Gebiete je Band |
| World Wide Award (WWA) | normaler CQ | Rapport | Hunter: 2 je Team-Station; Aktivierer: 1 je QSO | keine |

- **Ablauf mit Locator** (WW Digi, ARRL Digi): `CQ TEST DA2E JO31` → `DA2E K1ABC FN42` → `K1ABC DA2E R JO31` → `DA2E K1ABC RR73` → `K1ABC DA2E 73`. Beim Anrufen einer Station: Locator → R + Locator → RR73. OctoDeck schickt dabei keinen Rapport. Die Entfernung zählt zwischen den Mittelpunkten der 4-stelligen Locator.
- **RSGB FT4:** normaler FT4-Ablauf mit Rapporten und normalem CQ. Ob ein DXCC-Gebiet je Band oder nur einmal zählt, lassen die Regeln offen; OctoDeck zählt es je Band.
- **Dupes:** Jede Station zählt einmal je Band, egal ob FT8 oder FT4. Ein `/P` oder `/QRP` hinten macht keine neue Station.
- **Markierungen in den Dekodierlisten:** **M** = neuer Multiplikator, Zahl = Punkte für dieses QSO, **DUPE** = auf diesem Band schon gearbeitet (Zeile abgeblendet). `CQ TEST` bzw. `CQ WW` gilt im Contest als Ruf an alle; außerhalb des Contest-Modus bleibt es grau.
- **Run (CQ rufen):** Der CQ-Knopf ruft mit dem Contest-CQ. Anrufer werden wie gewohnt automatisch abgearbeitet, auch über die Warteschlange. Dupes beantwortet OctoDeck nicht, außer du schaltest **Dupes beim CQ-Rufen beantworten** ein. Gerichtete CQs (CQ DX usw.) und Spezialnachrichten sind im Locator-Contest aus.
- **Search & Pounce (Jagen):** Der Knopf **Jagen** ruft im Contest Stationen nach Contest-Wert: neue Multiplikatoren zuerst, dann die meisten Punkte, bei Gleichstand das stärkste Signal. Dupes und Bänder außerhalb des Contests werden übersprungen. Die Needed-Filter spielen dabei keine Rolle.
- **Punktestand:** Der Reiter zeigt QSOs, Punkte, Multiplikatoren und Ergebnis gesamt und je Band, dazu die letzten 50 Contest-QSOs. In der Statusleiste steht der Punktestand ständig; ein Klick öffnet den Reiter. Mit ✕ entfernst du ein QSO aus dem Contest-Log; das Stationslog bleibt unverändert.
- **Loggen:** Jedes Contest-QSO geht wie gewohnt nach Wavelog, ins eigene ADIF-Log und per UDP. Zusätzlich setzt OctoDeck `CONTEST_ID` (z. B. `WW-DIGI`) und bei Locator-Contests `STX_STRING`/`SRX_STRING` mit den Locatoren.
- **Cabrillo:** Kopfdaten (Betreiber, Assisted, Band, Leistung, Location, Operatoren usw.) rechts eintragen und speichern, dann **Cabrillo exportieren**. Die Datei (`.log`) lädst du beim Veranstalter hoch. Bei WW Digi gehört in **Location** die ARRL/RAC-Section (USA und Kanada), sonst `DX`.
- **Neues Contest-Log:** beginnt ein leeres Log (zweimal klicken). Das alte bleibt als `contest-<id>-<Datum>.json` im Einstellungsordner.

**World Wide Award (WWA, Januar und Juliwoche):** Es wird kein Log eingereicht; OctoDeck zeigt nur den eigenen Stand, Cabrillo entfällt. Die Rolle ergibt sich aus deinem Stationsrufzeichen:
- **Hunter:** Zählen nur QSOs mit Team-Stationen, jede einmal pro Tag (UTC) und Band. FT8 und FT4 zählen zusammen (DIGI, 2 Punkte). Die Dekodierlisten zeigen Punkte bzw. DUPE, die Jagd ruft nur Team-Stationen, die heute auf dem Band fehlen.
- **Aktivierer** (dein Stationsrufzeichen steht in der Teamliste, z. B. DA0WWA): Jedes QSO zählt, Dupes gelten pro Tag und Band. Gerufen wird mit normalem CQ.
- **Teamliste neu laden** im Reiter liest die Liste sofort neu.

Regeln und Termine stehen beim Veranstalter (Link **Regeln** im Reiter). Zeiten, Kategorien und Sonderregeln (z. B. 24 Stunden Betriebszeit für Single-Op im ARRL Digi) prüft OctoDeck nicht.

## 5. Sendefrequenz, Hold und Fake-Split

Die TX-Frequenz ändert sich nur in diesen Fällen:
1. Du klickst **CQ**. Mit „Bei CQ automatisch eine freie Frequenz wählen“ sucht OctoDeck dann einmal eine Lücke. Danach bleibt die Frequenz für den ganzen CQ-Lauf gleich.
2. Du startest ein neues QSO als Antwort. Mit „Beim Anrufen … automatisch eine freie Frequenz wählen“ sucht OctoDeck dann einmal eine Lücke. OctoDeck sendet nie auf der Frequenz der gerufenen Station.
3. Bei Fox/Hound wechselt OctoDeck auf die Frequenz des Fox.
4. Du klickst **Frei**, klickst in die Bandleiste oder änderst das TX-Feld.

**Hold** schaltet die beiden Automatiken aus 1. und 2. ab. Die Frequenz bleibt dann fest.

**Fake-Split** (Einstellungen → Senden & Automatik):
- Das Sendeaudio liegt immer zwischen 1500 und 2000 Hz.
- Den Rest gleicht OctoDeck über das XIT der Slice aus.
- Das hält Oberwellen aus dem Audiozweig aus dem Signal.

**Schmaler TX-Filter:** Beim Senden legt OctoDeck das TX-Filter des Radios eng um das Signal. Endet OctoDeck, ohne es zurückzustellen (Absturz, Verbindungsabbruch), holt es das beim nächsten Verbinden nach. Bis dahin tastet das Radio in anderen Programmen, gibt aber keine Leistung ab.

## 6. Needed-Liste und Jagdmodus

Der **Needed**-Bereich sammelt über alle Bänder die Stationen, die für dich neu sind. Jeder angehakte Filter bekommt eine eigene Tabelle, nebeneinander:
- **DXCC/Zone:** Gebiete und CQ-Zonen, die du noch nie gearbeitet hast.
- **Jahr** gehört zur selben Tabelle: Mit Haken zeigt sie alles, was dir in diesem Jahr noch fehlt (ganz neue eingeschlossen), z. B. für den DX-Marathon. Ohne Haken nur ganz neue Gebiete und Zonen.
- **DXped:** aktive DXpeditionen.
- **Band/Mode:** auf diesem Band oder in diesem Mode neu.
- **Neue Calls:** noch nie gearbeitete Rufzeichen.
- **WWA** (nur während des WWA wählbar: Januar ab 1.1. 00:00 UTC und die Juliwoche 28.6.–4.7., jeweils UTC): Team-Stationen des World Wide Award, die du heute (UTC) auf diesem Band noch nicht gearbeitet hast. FT8 und FT4 zählen als ein Mode (DIGI). Eine Team-Station erscheint jeden Tag wieder, auch wenn du sie auf dem Band schon einmal gearbeitet hast. Die Teamliste liest OctoDeck bei jedem Start (und alle 6 Stunden) von [hamaward.cloud/wwa/teams](https://hamaward.cloud/wwa/teams) und hält eine Kopie für Starts ohne Internet. „Heute gearbeitet“ kennt OctoDeck aus dem eigenen Log, importierten Logs und dem Netzwerk, nicht aus anderen Loggern.

Die Tabellen passen sich der Fensterbreite an. Reicht der Platz nicht für alle, teilen sich die übrigen Filter die letzte Tabelle (z. B. „Band/Mode + Neue Calls“). Eine Station kann in mehreren Tabellen stehen, wenn sie in mehrere Filter fällt. Die Zahl in der Überschrift nennt die Einträge.

Ein Doppelklick ruft die Station auf ihrer Slice.

**DXpeditionen aus PSK Reporter:** Auch DXpeditionen, die du selbst (noch) nicht dekodierst, erscheinen in der Liste – sobald Stationen in **deinem DXCC** sie bei PSK Reporter melden. So siehst du zum Beispiel, dass A33AA auf 15m in DL ankommt, obwohl gerade keine Slice auf 15m ist.
- Solche Zeilen sind *kursiv* und zeigen statt der Slice „PSK 3×“, also die Zahl der Empfänger in deinem DXCC in den letzten 20 Minuten. dB ist das beste SNR dieser Empfänger. Der Tooltip nennt ihre Rufzeichen.
- Berücksichtigt werden nur DXpeditionen, die laut DXpeditions-Liste heute aktiv sind, und nur, wenn sie nach den gewählten Filtern benötigt werden.
- **Rechtsklick oder Doppelklick** auf eine PSK-Zeile öffnet ein Menü mit deinen Slices, z. B. „Slice B (20m) → 15m“. Die gewählte Slice geht auf die gespottete Frequenz der Station und dekodiert dort: Liegt sie im üblichen FT8/FT4-Bereich, auf die Standardfrequenz; funkt die Station woanders, auf eine runde Frequenz darunter, wie DXpeditionen sie angeben. Bevorzugt wird ein volles 5-kHz-Raster 200–1500 Hz unter dem Signal, z. B. 14.0913 MHz → 14.090. Sonst nimmt OctoDeck den vollen kHz darunter, z. B. 21.0936 → 21.093. Steht die DXpedition mit Frequenz in der DXpeditions-Liste, gilt immer deren Frequenz. Bei PSK-Zeilen zeigt die Spalte Freq deshalb die gespottete Frequenz in MHz. Angerufen wird noch nicht: Sobald OctoDeck die Station selbst dekodiert, ersetzt die normale Zeile die PSK-Zeile, und ein Doppelklick ruft sie.
- Die Daten kommen live aus dem MQTT-Feed von PSK Reporter (mqtt.pskreporter.info, TLS-Port 1884). Abschalten kannst du das unter Einstellungen → Logger.

„Schon gearbeitet“ stammt aus Wavelog und dem eigenen Log. Ohne Wavelog kannst du stattdessen ein ADIF importieren. Enthält es das Feld `DXCC`, zählt ein QSO für dieses DXCC-Gebiet, auch wenn das Rufzeichen selbst es nicht verrät, etwa bei Sonderrufzeichen. Optional zählen nur bestätigte QSOs (LoTW/QSL), einstellbar unter Logger.

Der **Jagdmodus** ruft benötigte Stationen automatisch an, wenn gerade kein QSO läuft:
- Ein- und ausschalten geht nur von Hand. Er läuft dauerhaft weiter – auch nach QSOs, Fehlschlägen und wenn er für das nächste Ziel auf eine andere Slice wechselt.
- Ein angerufenes Ziel wird danach 5 Minuten lang nicht erneut gerufen (einstellbar).
- Beendet wird er nur durch **HALT** (Esc), das Ausschalten von TX oder den Jagdmodus-Knopf.
- **Ohne Wavelog und ohne importiertes Log** kennt OctoDeck nur seine eigenen QSOs, bei einer Neuinstallation also keine. Dann gilt fast jede Station als neu. Die Log-Anzeige in der Statusleiste wird gelb, und beim Einschalten des Jagdmodus erscheint ein Hinweis im Radio-Log. Die Jagd-Anzeige zeigt dann „nur eigenes Log“. Abhilfe: unter Logbuch ▾ → Im-/Export ein ADIF importieren oder Wavelog einrichten.
- **Alle CQ an mich** (Häkchen neben dem Knopf): Der Jagdmodus ruft zusätzlich jede Station, die CQ ruft und noch nicht auf diesem Band und in dieser Betriebsart gearbeitet ist. Benötigte Stationen haben dabei weiter Vorrang.
- Gerufen werden nur CQs, die dich einschließen: einfaches CQ, CQ mit deinem Kontinent (z. B. CQ EU) und CQ DX von einem anderen Kontinent. Gerichtete CQs an andere, etwa CQ NA aus Europa, CQ WI, CQ POTA oder CQ TEST, ruft der Jagdmodus nie.

**So wählt der Jagdmodus aus:** Er entscheidet einmal pro Durchgang, 300 ms nachdem der erste Slice seine Dekodierungen geliefert hat. So konkurrieren die Stationen aller Slices miteinander. Gerufen wird nur, wenn gerade kein QSO läuft.

In Frage kommt eine Station, wenn alle diese Bedingungen erfüllt sind:
- Sie ruft CQ und schließt dich dabei ein. Für die Needed-Gründe reicht es auch, dass sie gerade ein QSO mit 73 oder RR73 beendet hat. Für „Alle CQ an mich“ zählen nur CQ-Rufe.
- Sie ist auf diesem Band und in dieser Betriebsart noch nicht gearbeitet.
- Sie steht nicht auf der Sperrliste.
- Sie wurde nicht innerhalb der Sperrzeit schon gerufen.
- Es ist nicht dein eigenes laufendes QSO.

Unter diesen Stationen gilt diese Reihenfolge:
1. **Nach dem Grund:** neues DXCC, neue CQ-Zone, DXCC neu im Jahr, Zone neu im Jahr, DXCC neu auf dem Band, DXCC neu in der Betriebsart, zuletzt „Alle CQ an mich“.
2. **Bei gleichem Grund** nach der Einstellung unter Einstellungen → Senden & Automatik → „Jagdmodus: bei gleichem Grund zuerst“:
   - **stärkstes Signal** (Standard): der höchste Rapport (SNR).
   - **größte Entfernung:** die Station, die am weitesten weg ist. OctoDeck berechnet die Entfernung aus dem Locator im CQ, ohne Locator aus der Mitte des Landes. Ist keine Entfernung bekannt, kommt die Station zuletzt, dann entscheidet das Signal.

Gerufen wird die erste Station dieser Reihenfolge. Der TX wechselt dafür bei Bedarf auf ihren Slice.

## 7. DXpeditionen und Fox/Hound

**Datenquellen:** OctoDeck kennt aktive DXpeditionen aus dem NG3K-Kalender und aus der Datei `data/dxpeditions.json`. Die Datei enthält Frequenzen und die Betriebsart (F/H, SuperFox).

**Anzeige:**
- Die Rufzeichen bekommen das Abzeichen **DXped**.
- Im Band-Menü der Slice stehen die DXpeditions-Frequenzen.

**Fox/Hound als Hound:** OctoDeck erkennt den Fox automatisch an seinen zusammengesetzten Nachrichten. Das Rufzeichen bekommt dann das Abzeichen **F/H**. Der Ablauf:
1. OctoDeck ruft oberhalb von 1000 Hz.
2. Nach dem Rapport des Fox sendet es den R-Rapport auf dessen Frequenz.
3. Mit dem RR73 des Fox ist das QSO fertig und wird geloggt. Ein 73 folgt nicht mehr.

**Mehrfach-Nachrichten:** Zusammengesetzte Nachrichten wie `K1ABC RR73; DA2E <A33AA> -08` werden auch im normalen Betrieb verarbeitet.

SuperFox-Dekodierung ist noch nicht eingebaut.

## 8. Mehrfach-Antwort

Mit **Mehrfach (2)** arbeitet OctoDeck während deines CQ den nächsten Anrufer aus der Warteschlange **gleichzeitig** ab:
- Das zweite QSO läuft auf einem eigenen Signal, 60 Hz über dem ersten, bei FT4 100 Hz.
- Beide Signale teilen sich die Leistung und senden je 6 dB schwächer.
- Auf den Standard-Frequenzen (z. B. 14.074) ist Mehrfach-Antwort gesperrt.
- Standardmäßig ist sie aus.

**Spezial-Nachrichten (FT8):** Unabhängig davon beendet OctoDeck beim CQ ein QSO und startet den nächsten Anrufer in **einer** Aussendung, wie MSHV:

```
K1ABC RR73; W9XYZ <DA2E> -14
```

- K1ABC bekommt sein RR73, das QSO wird geloggt. W9XYZ, der nächste aus der Warteschlange, bekommt im selben Durchgang seinen Rapport. Das spart einen Durchgang pro QSO, bei voller Leistung.
- Das greift nur, wenn beim R-Rapport schon jemand wartet und beide Rufzeichen Standard-Rufzeichen sind (kein `/P`, kein `DL/…`). Sonst läuft alles wie gewohnt: erst RR73, dann der Nächste.
- Der Rapport geht in 2-dB-Schritten (−30 bis +30), dein Rufzeichen nur als Kurzform `<…>` – der Anrufer kennt es, weil er dich gerufen hat.
- Antwortet der neue Anrufer nicht, folgt der Rapport als normale Nachricht. Schickt K1ABC seinen R-Rapport noch einmal, wiederholt OctoDeck die Spezial-Nachricht.
- Nur FT8. Ein- und ausschalten unter **Einstellungen → Senden & Automatik** (Standard: an).

## 9. Alarme, Sperrliste, LoTW

**Alarme** (Einstellungen → Alarme):
- Jedes Ereignis hat eine eigene Tonfolge: „Station ruft mich“, DXpedition, neues DXCC, neue Zone, neu im Jahr, neu auf Band/Mode und neues Rufzeichen.
- Einstellbar sind die Lautstärke und eine Wiederholzeit pro Station.
- Mit **Töne testen** hörst du alle aktivierten Töne zur Probe.

**Sperrliste** (Einstellungen → Sperrliste, oder Rechtsklick auf eine Dekodierung → *sperren*):
- Gesperrte Stationen werden nie beantwortet, nie in die Warteschlange aufgenommen und nie gejagt.
- Einträge sind Rufzeichen oder Muster mit `*`, z. B. `JA1*` oder `*/QRP`.

**LoTW:**
- Nutzer, die in den letzten 365 Tagen zu LoTW hochgeladen haben, bekommen ein **L**. Die Zahl der Tage stellst du unter Anzeige ein.
- Die Nutzerliste der ARRL lädt OctoDeck wöchentlich.
- Der Filter **LoTW** im Slice-Kopf zeigt nur diese Stationen.

## 10. Logbuch, Wavelog und ADIF

Jedes fertige QSO wird gespeichert:
1. in **Wavelog** (API), wenn eingerichtet,
2. immer in OctoDeck's eigenem ADIF-Log `octodeck.adi`,
3. optional per **UDP** an andere Logger (Einstellungen → Logger). Eine Zeile pro Ziel nach dem Muster `Host:Port Format`:
   - `n1mm` für N1MM+, DXLog oder hamConnect (Port 12060),
   - `wsjtx` für die WSJT-X-Nachricht „Logged ADIF“ (12, Port 2237),
   - `wsjtx5` für die WSJT-X-Nachricht „QSO Logged“ (5, Port 2237),
   - `adif` für reines ADIF.

**Andere Logger anbinden:** Welches Format und welcher Port passen (Stand Dezember 2026, laut Doku der Logger, nicht alle selbst getestet):

| Logger | System | In OctoDeck eintragen | Im Logger einstellen |
|---|---|---|---|
| Log4OM 2 | Windows | `127.0.0.1:2236 adif` | Settings → Software Integration → Connections → UDP inbound, Typ **ADIF_MESSAGE**, Port 2236 |
| HRD Logbook | Windows | `127.0.0.1:2333 adif` oder `127.0.0.1:12060 n1mm` | Tools → Configure → QSO Forwarding → **UDP Receive**, gleicher Port |
| DXKeeper (DXLab) | Windows | `127.0.0.1:12060 n1mm` | „N1MM to DXKeeper Gateway“ von dxlabsuite.com |
| Logger32 | Windows | `127.0.0.1:2237 wsjtx5` (sonst `wsjtx`) | UDP BandMap → „Allow automatic QSO logging“ |
| Swisslog | Windows | `127.0.0.1:2237 wsjtx5` (sonst `wsjtx`) | Options → Digital Modes-Interface → WSJT-X / JTDX, UDP-Port |
| N1MM Logger+ | Windows | – | kein Eingang für fremde QSOs; ADIF aus OctoDeck importieren |
| MacLoggerDX | macOS | `<Mac-IP>:2237 wsjtx5` | WSJT-X-Anbindung in den Station-Prefs einschalten (für `wsjtx` zusätzlich „WSJT-X Log ADIF“ ankreuzen) |
| RUMlogNG | macOS | `<Mac-IP>:12060 n1mm` | N1MM-UDP-Empfang einschalten |
| CQRLOG | Linux | `127.0.0.1:2237 wsjtx` oder `adif` | Neues QSO → Datei → „Remote mode for ADIF“ (Strg+K) |
| KLog | Linux/Win/Mac | `127.0.0.1:2237 wsjtx5` (sonst `wsjtx`) | Einstellungen → UDP, Port 2237 |
| QLog | Linux/Win/Mac | `127.0.0.1:2237 wsjtx` (sonst `wsjtx5`) | Settings → Network → WSJT-X-Port |

Läuft der Logger auf einem anderen Rechner, trägst du dessen IP-Adresse statt `127.0.0.1` ein. Mehrere Ziele gehen gleichzeitig (eine Zeile pro Ziel). Nutzt du zusätzlich Wavelog, und der Logger lädt selbst nach Wavelog, LoTW usw. hoch, entstehen dort Doppel – dann eines von beiden abschalten.

**QSOs aus diesen Loggern lesen:** Diese Schnittstellen gehen nur in eine Richtung – der Logger nimmt QSOs an, gibt aber keine heraus. Für „schon gearbeitet“ exportierst du dort ein ADIF und importierst es unter Logbuch ▾ → Im-/Export (doppelte QSOs werden übersprungen), oder du nutzt Wavelog.

**Sonder- und Clubrufzeichen – Operator:** Funkst du unter einem Sonderrufzeichen (z. B. für den World Wide Award) oder einem Clubrufzeichen, trägst du unter **Einstellungen → Station**
- bei **Rufzeichen** das gesendete Rufzeichen ein (z. B. `DL26WWA`) und
- bei **Operator-Rufzeichen** dein eigenes (z. B. `DF1QR`).

Jedes QSO bekommt dann im ADIF `STATION_CALLSIGN` = gesendetes Rufzeichen und `OPERATOR` = dein Rufzeichen – in Wavelog, im eigenen Log und per UDP (bei N1MM+ als Operator). So lässt sich später jeder Operator zuordnen. Oben rechts in der Menüzeile steht dann „DL26WWA OP DF1QR“, darunter das Profil.
- Für das Sonderrufzeichen in Wavelog am besten einen **eigenen Stationsstandort** anlegen und dessen ID unter Einstellungen → Logger eintragen.
- Funkst du unter deinem eigenen Rufzeichen, bleibt das Operator-Feld leer.

**Logbuch ▾ → Logbuch** zeigt alle mit OctoDeck geloggten QSOs. Mit dem Filterfeld suchst du nach Rufzeichen, Band, Mode, Land oder Datum.

![Logbuch](img/de-logbook.png)

**Logbuch ▾ → Im-/Export:**
- **ADIF importieren:** QSOs aus einem anderen Logger zählen dann für „schon gearbeitet“. Doppelte QSOs werden übersprungen.
- **ADIF exportieren:** wahlweise
  - *neue QSOs seit dem letzten Export*,
  - einen *Zeitraum* (UTC-Datum),
  - oder *alle* QSOs, optional mit den importierten.

![Im-/Export](img/de-impexp.png)

### Netzwerk (mehrere Fenster oder Rechner)

Laufen an einer Station mehrere OctoDeck-Fenster (z. B. zwei Radios an einem Rechner) oder mehrere Rechner, verbindet das **Netzwerk** sie (Einstellungen → Netzwerk):

- **QSOs sofort überall:** Jedes geloggte QSO ist in allen anderen Fenstern sofort als gearbeitet bekannt. Gehst du auf ein anderes Band, ist die Station dort schon durchgestrichen, und die Needed-Liste und der Jagdmodus lassen sie aus. Es zählt nur unter demselben Stationsrufzeichen.
- **Contest:** Läuft in den Fenstern derselbe Contest, landet das QSO auch im Contest-Log der anderen. Dupes, Multiplikatoren und Punktestand stimmen überall.
- **Kein doppeltes Loggen:** Nach Wavelog, ins eigene ADIF und per UDP loggt nur das Fenster, das das QSO gefahren hat.
- **Pro Band nur eine Station:** Ein Fenster belegt das Band seines TX-Slice, sobald dort TX eingeschaltet ist. Belegt ein anderes Fenster das Band schon länger, sendet dieses nicht: Die TX-Anzeige zeigt dann „20m belegt: DA2E (Rechner / Profil) – hier kein TX“. Ein laufender CQ endet vor der nächsten Aussendung. Sobald das andere Fenster das Band verlässt oder TX ausschaltet, ist es frei.
- **Kein Doppelanruf:** Der Jagdmodus ruft keine Station an, mit der ein anderes Fenster gerade ein QSO führt, und keine auf einem Band, das ein anderes Fenster belegt.
- **Nachholen:** War ein Fenster aus oder ging eine Meldung verloren, holt es die fehlenden QSOs beim nächsten Kontakt nach (bis 90 Tage zurück). Ältere QSOs kommen wie bisher aus Wavelog.

![Einstellungen Netzwerk](img/de-peers.png)

**Einrichten:** In jedem Fenster **Netzwerk einschalten** und denselben **Netzwerknamen** (z. B. das Rufzeichen) und **Schlüssel** eintragen. Im LAN finden sich alle Teilnehmer selbst, auch mehrere Fenster auf einem Rechner. Rechner hinter einem VPN oder in einem anderen Netz trägst du unter **Partner per Adresse** ein, auf beiden Seiten. OctoDeck nutzt UDP-Port 52088; die Firewall muss ihn im privaten Netz erlauben (Windows fragt beim ersten Start). Die Statusleiste zeigt „Netzwerk: n“ mit der Zahl der anderen Teilnehmer; ein Klick öffnet die Einstellungen mit der Liste.

## 11. PSK Reporter und Weltkarte

**Melden:** OctoDeck meldet alle gehörten Stationen alle 5 Minuten an [PSK Reporter](https://pskreporter.info). Abschalten kannst du das unter Einstellungen → Logger. Dort lässt sich auch eine Antenne angeben.

Der Menüpunkt **PSK Reporter** zeigt, **wo du gehört wirst**:
- **Zeitraum** von 2 Minuten bis 24 Stunden. Bis 15 Minuten kommen die Berichte **live** aus dem MQTT-Feed von PSK Reporter: Neue Empfänger erscheinen nach wenigen Sekunden, ohne Abfrage. Für längere Zeiträume fragt OctoDeck PSK Reporter (höchstens alle 5 Minuten) und ergänzt die Live-Berichte. Der Live-Feed kennt nur, was seit dem Start von OctoDeck gemeldet wurde. Abschaltbar unter Einstellungen → Logger.
- **Band:** Standard ist „Alle Bänder“. Wählst du ein Band, zeigen Karte und Tabelle nur dessen Empfangsberichte. Ein Klick auf die Band-Übersicht darunter wählt das Band ebenfalls, ein zweiter Klick wieder alle Bänder. Dafür ist keine neue Abfrage nötig.
- **Pro Band:** Anzahl der Empfänger, der weiteste und das beste SNR.
- **Weltkarte:**
  - Empfänger als Punkte, nach SNR gefärbt (grün stark, rot schwach).
  - Deine Station als rotes Dreieck.
  - Großkreis-Pfade zu den Empfängern.
  - Der aktuelle **Sonnenstand**, Tag und Nacht sowie die **Greyline** als goldener Saum.
  - Landesgrenzen (gestrichelt) und, ab Zoomstufe 2, Städte. Je weiter du hineinzoomst, desto mehr Städte erscheinen; Hauptstädte sind als Quadrat markiert.
- **Bedienung:**
  - Ein Klick auf einen Punkt oder eine Tabellenzeile hebt den Pfad hervor.
  - **Zoomen** mit dem Mausrad (um die Mausposition), per Doppelklick oder mit **+**/**−** oben rechts in der Karte. **⤢** zeigt wieder die ganze Welt.
  - **Verschieben** durch Ziehen mit der Maus.
  - Die Karte funktioniert ohne Internetverbindung; alle Kartendaten sind im Programm enthalten.

PSK Reporter bittet, höchstens alle 5 Minuten abzufragen. Dazwischen zeigt OctoDeck die letzte Antwort.

![PSK Reporter](img/de-psk.png)

### DXCC-Karte

Der Menüpunkt **DXCC** zeigt eine Weltkarte mit allen DXCC-Gebieten oder, umschaltbar unter **Karte**, mit den 40 **CQ-Zonen** (z. B. für den DX Marathon, bei dem DXCC und Zonen je Kalenderjahr zählen: Jahr wählen, Band „Alle“):
- **Ursprungsfarbe:** noch nicht gearbeitet.
- **Hellgrün:** gearbeitet, aber nicht bestätigt.
- **Kräftig grün:** bestätigt (LoTW oder Papier-QSL).
- **Filter:** Band (oder alle Bänder), Mode (alle, Digi, FT8, FT4, CW, Phone; Digi umfasst FT8, FT4 und andere Datenmodes) und Jahr (oder gesamt). Daneben stehen die Zahl der gearbeiteten und bestätigten Gebiete.
- **Tooltip:** Rufzeichenpräfix, Name und die Bänder, auf denen das Gebiet gearbeitet und bestätigt ist (für den gewählten Mode und das Jahr).
- **Grundlage:** dein OctoDeck-Log, importierte Logs und Wavelog. Jedes neue QSO und jede Wavelog-Synchronisation ändert die Karte sofort.
- **Gebiete, die keine eigenen Länder sind** (Alaska, Hawaii, Kanaren, Korsika, Sardinien, die Landesteile des Vereinigten Königreichs, europäisches und asiatisches Russland usw.), haben eigene Flächen. Kleine Inseln und Gebiete sind als Punkt an ihrer Position eingezeichnet.
- **CQ-Zonen:** halbtransparent über Land und Meer, mit Grenzen und Zonennummer. Die Zone eines QSOs kommt aus dem Log (CQZ) oder aus der Länderdatei.
- **Greyline:** blendet Tag und Nacht, die Greyline und den Sonnenstand live ein (jede Minute neu).
- **DXpeditionen:** Heute aktive DXpeditionen (aus der DXpeditionsliste) werden rot markiert, wenn ihr Gebiet bzw. ihre Zone für die gewählten Filter fehlt: rote Fläche = noch nicht gearbeitet, roter Rand = gearbeitet, aber nicht bestätigt. Der Tooltip nennt Rufzeichen und Enddatum.
- Die Auswahl von Karte, Greyline und DXpeditionen bleibt erhalten.
- Zoomen und Verschieben wie bei der PSK-Reporter-Karte. Die Karte funktioniert ohne Internet.

![DXCC-Karte](img/de-dxcc.png)

![CQ-Zonen mit Greyline](img/de-dxcc-zones.png)

## 12. Zeit und DT-Korrektur

FT8 braucht eine genaue Uhr, etwa ±1 Sekunde. Die PC-Zeit prüfst du unter Einstellungen → Radio & Zeit → *Uhr prüfen* gegen einen NTP-Server. Die Abweichung steht dann unten in der Statusleiste.

Die **automatische DT-Korrektur** ist standardmäßig an:
- Sie bildet pro Durchgang den mittleren DT der Dekodierungen.
- Liegt er über ±0,15 s, führt OctoDeck die Zeit für Empfang und Senden schrittweise nach, höchstens um ±3 s.
- Der Chip **DT-Korr.** in der Statusleiste zeigt die aktuelle Korrektur.
- Zurücksetzen kannst du sie unter Radio & Zeit.

## 13. Einstellungen im Überblick

![Einstellungen](img/de-settings.png)

| Bereich | Inhalt |
|---|---|
| Station | Sprache, Rufzeichen (wird gesendet), Operator-Rufzeichen (optional), Locator, Kontinent (automatisch aus dem Rufzeichen) |
| Radio & Zeit | Adresse des FlexRadio, automatisch neu verbinden (Minuten), NTP-Server, Uhr prüfen, DT-Korrektur |
| Logger | Wavelog (URL, API-Key, Station-ID, Test), UDP-Ziele, Wavelog-Stationen und Jahr für „schon gearbeitet“, nur bestätigte QSOs, PSK Reporter |
| Senden & Automatik | Schmaler TX-Filter, freie Frequenz bei CQ und beim Anrufen, Fake-Split, Verfallszeit der Warteschlange, Sperrzeit im Jagdmodus, Jagdmodus-Auswahl bei gleichem Grund (Signal oder Entfernung) |
| Watchdog & Sicherheit | TX-Watchdog (Minuten ohne Änderung der Nachricht), SWR-Grenze (Standard 3,0; 0 = aus), Tune-Abschaltung (Standard 20 s; 0 = nie) |
| Alarme | siehe [Abschnitt 9](#9-alarme-sperrliste-lotw) |
| Sperrliste | ein Eintrag je Zeile |
| Netzwerk | Netzwerkname, Schlüssel, UDP-Port, Multicast, Partner per Adresse, Liste der Teilnehmer (siehe [Kapitel 10](#10-logbuch-wavelog-und-adif)) |
| Anzeige | Alter der Dekodierungen, Dekodier-Logdateien, AP-Dekodierung, WAV-Aufzeichnung, LoTW-Zeitraum, Update-Prüfung, Darstellung |

## 14. Sicherheit beim Senden

- **HALT** oder **Esc** stoppt jede Sendung sofort.
- **Kein Empfangsaudio, kein Senden:** Kommt von der TX-Slice kein Empfangsaudio an, z. B. bei gestörtem Netzwerk durch HF im LAN, tastet OctoDeck nicht.
- **TX-Watchdog:** Ändert sich die gesendete Nachricht eine einstellbare Zeit lang nicht, standardmäßig 6 Minuten, hört OctoDeck auf zu senden.
- **SWR-Grenze:** Liegt das SWR beim Senden länger als 1 s über der Grenze, standardmäßig 3,0, stoppt OctoDeck die Aussendung. Bei Tune greift das nicht.
- **Tune-Abschaltung:** Tune geht nach der eingestellten Zeit von selbst aus, standardmäßig nach 20 s.
- **Fremder DAX-TX-Stream:** Sendet das Radio den DAX-TX-Stream eines anderen Programms, bricht OctoDeck mit einer klaren Meldung ab. Es sendet dann nicht leer weiter.

## 15. Fehlersuche

| Problem | Lösung |
|---|---|
| Radio wird nicht gefunden | Liegen PC und Radio im selben Netz? Über VPN/ZeroTier die IP-Adresse von Hand eintragen. |
| PTT geht, aber keine Leistung | Ein anderes Programm (SmartSDR DAX, WSJT-X, JTDX) nutzt DAX TX: beenden. Ist die TX-Antenne der Slice richtig gewählt (Anzeige „Slice A · ANT1“ in der TX-Leiste)? Ist der Pegel hoch genug? Den **Radio-Status** prüfen. |
| Kaum Dekodierungen, DT weit von 0 | Uhr prüfen (NTP). Die DT-Korrektur muss eingeschaltet sein. |
| Station wird nicht beantwortet | Ist es ein gerichteter CQ (grau)? Steht das Rufzeichen auf der Sperrliste? Ist TX auf einer anderen Slice aktiv? |
| Keine Alarmtöne (Linux) | Der Ton läuft über GStreamer. Installieren: `sudo apt install gstreamer1.0-plugins-base gstreamer1.0-plugins-good gstreamer1.0-pulseaudio`, dann OctoDeck neu starten und **Einstellungen → Alarme → Test** drücken. |
| Keine Spots bei PSK Reporter | Einstellungen → Logger → PSK Reporter muss an sein. Im Radio-Status nach Fehlern sehen. Die erste Meldung geht etwa 1 Minute nach dem Start raus, danach alle 5 Minuten. |

## 16. Dateien und Kontakt

**Einstellungen, Logs und Zwischenspeicher** liegen hier:
- Windows: `%AppData%\octodeck`
- macOS: `~/Library/Application Support/octodeck`
- Linux: `~/.config/octodeck`

Wichtige Dateien:
- `config.json` (Einstellungen)
- `octodeck.adi` (eigenes Log)
- `imported.adi` (ADIF-Import)
- Dekodier-Logs pro Monat
- `wav\` mit den Slot-Aufnahmen, wenn **Slots als WAV speichern** eingeschaltet ist (Einstellungen → Anzeige). Jede Datei enthält einen Slot einer Slice (12 kHz, 16 Bit, mono), z. B. `wav\2026-12-15\B-20m-FT8-183015.wav`. Die Aufnahmen dienen dazu, den Dekoder mit anderen Programmen auf demselben Audio zu vergleichen. Pro Slice und Stunde fallen etwa 85 MB an; ist die eingestellte Höchstgröße erreicht, löscht OctoDeck die ältesten Dateien.
- Länderdatei, LoTW-Liste und DXpeditions-Daten

**Profile: mehrere Rufzeichen, mehrere Radios**

Ein **Profil** hat eigene Einstellungen (Rufzeichen, Locator, Radio, Wavelog-Station), ein eigenes Log, eigene Dekodier-Logs und eigene WAV-Aufnahmen. So trennst du zum Beispiel dein eigenes Rufzeichen von einem Club- oder Contest-Rufzeichen. Ein Fenster arbeitet mit genau einem FLEX. Für zwei Radios an einem Rechner öffnest du zwei Profile in eigenen Fenstern.

Die Profile verwaltest du über **Einstellungen ▾ → Profile** oder mit einem Klick auf das Rufzeichen oben rechts in der Menüzeile. Dort stehen immer das gesendete Rufzeichen, der Operator (wenn gesetzt und abweichend) und das aktive Profil:

![Rufzeichen und Profil in der Menüzeile](img/de-station-id.png)


![Profile](img/de-profiles.png)

- **Neues Profil:** Namen eingeben und **Neues Profil** klicken. Das neue Profil übernimmt die aktuellen Einstellungen, das Log startet leer. Danach meist nur noch Rufzeichen, Locator und Wavelog-Station ändern.
- **Wechseln:** OctoDeck startet mit dem gewählten Profil neu, dieses Fenster schließt.
- **Neues Fenster:** öffnet das Profil zusätzlich in einem eigenen Fenster, z. B. für das zweite Radio.
- **Umbenennen** und **Löschen** (zweimal klicken; das Log wird mitgelöscht) gehen nur bei Profilen, die gerade nicht offen sind. Das Standardprofil lässt sich auch im eigenen Fenster umbenennen (nur der angezeigte Name, sein Ordner bleibt), aber nicht löschen.
- Ein Profil läuft immer nur in einem Fenster. Startest du es ein zweites Mal, kann dieses Fenster nichts ändern und sich nicht mit dem Radio verbinden. Es bietet nur den Wechsel zu einem anderen Profil an.
- Der Profilname darf Buchstaben, Ziffern, `-` und `_` enthalten (bis 32 Zeichen). Das Fenster heißt dann „OctoDeck – name“. Der Tooltip des Rufzeichens oben rechts nennt den Ordner.
- Ein Profil lässt sich auch direkt starten, etwa über eine eigene Verknüpfung: `octodeck --profile name` (Windows: im Feld **Ziel** der Verknüpfung hinter den Programmpfad ` --profile name` anhängen).
- Ordner der Profile: `%AppData%\octodeck\profiles\<name>` (macOS: `~/Library/Application Support/octodeck/profiles/<name>`, Linux: `~/.config/octodeck/profiles/<name>`). Das Standardprofil liegt direkt in `%AppData%\octodeck`.

**Idee und Entwicklung:** Holger Berkenfeld, DF1QR – support@hamcloud.net

**Fehler und Wünsche:** [GitHub Issues](https://github.com/hberkenfeld/octodeck/issues)

OctoDeck ist freie Software unter der GPL-3.0-or-later.
