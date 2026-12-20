# Development

## Prerequisites

- Go (version as in `go.mod`)
- Node.js 20+ and npm
- A C compiler for cgo (the FT8/FT4 decoder is C code from ft8_lib):
  - **Windows:** `winget install --id BrechtSanders.WinLibs.POSIX.UCRT -e`, then open a new terminal and check `gcc --version`.
    **If your user name contains a space**, the MinGW linker fails (`ld.exe: cannot find C:/Users/First`), because winget installs the compiler below your profile folder. Copy it to a path without spaces and put that first in your PATH:
    ```powershell
    Copy-Item -Recurse "$env:LOCALAPPDATA\Microsoft\WinGet\Packages\BrechtSanders.WinLibs.POSIX.UCRT_Microsoft.Winget.Source_8wekyb3d8bbwe\mingw64" C:\mingw64
    $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
    [Environment]::SetEnvironmentVariable('Path', "C:\mingw64\bin;$userPath", 'User')
    ```
    Open a new terminal; `(Get-Command gcc).Source` must show `C:\mingw64\bin\gcc.exe`.
  - **macOS:** `xcode-select --install`
  - **Debian/Ubuntu/Mint:** `sudo apt install build-essential`
- Wails v3 CLI:
  ```sh
  go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
  wails3 doctor
  ```
  `wails3 doctor` lists missing platform dependencies (WebKitGTK on Linux, Xcode command line tools on macOS, WebView2 on Windows).

## First-time setup

The repository holds the app code but not yet the Wails build assets (`build/`, `Taskfile.yml`) or `go.sum`. Create them once and commit them:

```sh
# 1. Modules
go mod tidy

# 2. Wails build assets (Taskfiles, icons, installer configs per platform).
#    Check the available options first:
wails3 generate build-assets --help
#    Then generate into ./build with the project name "octodeck",
#    product name "OctoDeck" and identifier e.g. "net.berkenfeld.octodeck".

# 3. Frontend dependencies
cd frontend && npm install && cd ..
```

If `Taskfile.yml` is missing in the project root, run `wails3 init -n octodeck -t vanilla` in an empty directory and copy `Taskfile.yml` and `build/` from there.

## Run and build

```sh
wails3 dev      # hot reload; also generates frontend/bindings
wails3 build    # binary in ./bin
wails3 package  # installer/package for the current platform
```

## Tests

The backend packages do not depend on Wails and can be tested on their own:

```sh
go vet ./internal/...
go test ./internal/...
```

## Translations

UI strings live in `frontend/src/i18n.ts`. Every key must exist in German and English; TypeScript enforces this.

## Conventions

- Backend logic goes into `internal/…` packages without Wails imports; `main.go` only wires things up.
- Work on branches, merge to `main` via pull request.

## Project page (GitHub Pages)

The page https://hberkenfeld.github.io/octodeck/ is built by `scripts/build-site.mjs` from `site/content.mjs` (texts EN/DE), `site/style.css`, the manuals `docs/MANUAL.*.md`, the screenshots in `docs/img` and the latest release (download links). The workflow `.github/workflows/pages.yml` publishes it on changes to these files, after each release and by hand. One-time setup: Settings → Pages → Source: "GitHub Actions".

Search engines: every page has a description, canonical link, hreflang alternates (EN/DE), Open Graph/Twitter preview with absolute image URLs and, on the start pages, JSON-LD (`SoftwareApplication`). `sitemap.xml` lists all pages. The public address is `siteURL` in `site/content.mjs`; a Google Search Console verification tag goes into `googleVerification` there. A `robots.txt` below `/octodeck/` would be ignored (crawlers read it only at the host root), so the sitemap is submitted in the Search Console.

Local preview:

```
npm install --no-save marked marked-gfm-heading-id
gh api repos/hberkenfeld/octodeck/releases/latest > /tmp/rel.json
RELEASE_JSON=/tmp/rel.json node scripts/build-site.mjs
python3 -m http.server -d _site
```
