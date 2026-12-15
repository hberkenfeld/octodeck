# Code signing policy

Free code signing provided by [SignPath.io](https://about.signpath.io), certificate by [SignPath Foundation](https://signpath.org).

*Status: application submitted to the SignPath Foundation open-source program. Until it is approved, release files are not code-signed.*

## What is signed

The Windows release files published on the [Releases page](https://github.com/hberkenfeld/octodeck/releases):

- `OctoDeck-X.Y.Z-windows-amd64-setup.exe` (installer) and the program `octodeck.exe` in it
- `octodeck.exe` in `OctoDeck-X.Y.Z-windows-amd64-portable.zip`

They are built only by GitHub Actions (`.github/workflows/release.yml`) from this public repository. Every release file also has a build provenance attestation (`gh attestation verify <file> --repo hberkenfeld/octodeck`) and a SHA-256 checksum in `SHA256SUMS.txt`. Product name and version in the file metadata are set by the build (`OctoDeck`, `X.Y.Z`).

Third-party code is built from source as part of OctoDeck (e.g. ft8_lib, MIT); no third-party binaries are signed with OctoDeck's certificate.

## Team roles

| Role | Member |
|---|---|
| Author (committer) | Holger Berkenfeld, DF1QR ([@hberkenfeld](https://github.com/hberkenfeld)) |
| Reviewer | Holger Berkenfeld, DF1QR |
| Approver (approves every signing request) | Holger Berkenfeld, DF1QR |

Changes from others come in as pull requests and are reviewed before they are merged. All team members use multi-factor authentication for GitHub and SignPath.

## Privacy

See the [privacy policy](PRIVACY.md). OctoDeck sends data to other networked systems only for the functions listed there; each can be switched off or is used only when the user sets it up.
