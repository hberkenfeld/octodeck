# Privacy policy

*Deutsch weiter unten.*

OctoDeck runs on your computer. It has no telemetry and sends no usage data to the author. It talks to other systems only for the functions listed here. Each one can be switched off, or is only used when you set it up.

| Connection | What is sent | When | How to switch off |
|---|---|---|---|
| Your FlexRadio (local network) | Radio control commands, audio | Always (that is the program's job) | – |
| **PSK Reporter** (report.pskreporter.info, UDP) | Your callsign, locator, antenna text (if set), program name/version, and the callsigns, locators, frequencies and SNR of stations you decoded | Default on, at most every 5 minutes | Settings → Logger → PSK Reporter |
| PSK Reporter query (retrieve.pskreporter.info) | Your callsign (question: who heard me) | When you open the PSK view | Do not open the PSK view |
| PSK Reporter live feed (mqtt.pskreporter.info) | Your callsign and the calls of active DXpeditions as subscription topics | Default on | Settings → Logger → live reports / DXpedition spots |
| **SmartLink** (frtest.auth0.com, smartlink.flexradio.com) | Login: e-mail and password of your SmartLink account to Auth0 (FlexRadio's login service); then a login token to the SmartLink server, which lists your radios and sets up the connection. Only a refresh token is stored (encrypted on Windows), never the password | Only when you choose SmartLink and log in | Settings → Radio → Log out; connection "Local network" |
| Wavelog (your own server) | Your QSOs, API key | Only when you enter a Wavelog URL | Leave the Wavelog URL empty |
| UDP log targets (e.g. N1MM+, DXLog) | Your QSOs | Only when you enter targets | Leave the targets empty |
| GitHub (api.github.com) | Nothing beyond a normal web request | Update check at start, default on | Settings → Display → update check |
| Data files: country-files.com (cty.dat), lotw.arrl.org (LoTW user list), ng3k.com and github.com (DXpedition lists) | Nothing beyond a normal web request (download) | Now and then, to keep the lists current | – (download only) |

Web requests reveal your IP address to the server, as any web request does. The servers named above are operated by third parties under their own privacy policies.

OctoDeck stores its settings, logs, caches and optional WAV recordings only on your computer (`%AppData%\octodeck`, `~/.config/octodeck` or `~/Library/Application Support/octodeck`). Uninstalling (Windows: Settings → Apps) removes the program; delete that folder to remove your data as well.

Contact: Holger Berkenfeld, DF1QR – support@hamcloud.net

---

## Datenschutzerklärung

OctoDeck läuft auf deinem Rechner. Es gibt keine Telemetrie, und es werden keine Nutzungsdaten an den Autor gesendet. Verbindungen zu anderen Systemen gibt es nur für die oben in der Tabelle genannten Funktionen; jede lässt sich abschalten oder wird nur genutzt, wenn du sie einrichtest:

- **Radio** im lokalen Netz – Steuerung und Audio.
- **PSK Reporter** (Standard an): Rufzeichen, Locator, ggf. Antennentext, Programmname/-version sowie Rufzeichen, Locatoren, Frequenzen und SNR der dekodierten Stationen, höchstens alle 5 Minuten. Abschalten: Einstellungen → Logger.
- **PSK-Reporter-Abfrage und Livefeed:** dein Rufzeichen bzw. die Rufzeichen aktiver DXpeditionen als Abfrage. Abschalten: Einstellungen → Logger.
- **SmartLink** (nur wenn gewählt und angemeldet): E-Mail und Passwort deines SmartLink-Kontos an Auth0 (Anmeldedienst von FlexRadio), danach ein Anmelde-Token an smartlink.flexradio.com für Radioliste und Verbindungsaufbau. Gespeichert wird nur ein Erneuerungs-Token (unter Windows verschlüsselt), nie das Passwort. Abmelden: Einstellungen → Radio.
- **Wavelog** und **UDP-Logziele:** deine QSOs – nur, wenn du sie einträgst.
- **Update-Prüfung** bei GitHub (Standard an): abschaltbar unter Einstellungen → Anzeige.
- **Datendateien** (Länderliste, LoTW-Liste, DXpeditionen): reine Downloads.

Jede Webanfrage übermittelt deine IP-Adresse an den jeweiligen Server; die genannten Dienste werden von Dritten mit eigenen Datenschutzregeln betrieben. Einstellungen, Logs und Zwischenspeicher liegen nur auf deinem Rechner. Bei der Deinstallation wird das Programm entfernt; den Datenordner (`%AppData%\octodeck`) kannst du zusätzlich löschen.

Kontakt: Holger Berkenfeld, DF1QR – support@hamcloud.net
