#!/usr/bin/env bash
# Sets the app version in the Wails build assets (installer, Info.plist,
# Windows resources, Linux packages). Used by the release workflow:
#   scripts/set-version.sh 0.2.0
set -euo pipefail
v="${1:?usage: set-version.sh X.Y.Z}"
v="${v#v}"
[[ "$v" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "version must be X.Y.Z, got $v" >&2; exit 1; }
cd "$(dirname "$0")/.."
old=$(sed -n 's/^  version: "\(.*\)".*/\1/p' build/config.yml)
for f in build/config.yml build/darwin/Info.plist build/linux/nfpm/nfpm.yaml \
         build/windows/info.json build/windows/wails.exe.manifest build/windows/nsis/wails_tools.nsh \
         internal/app/version.go; do
  perl -pi -e "s/\\b\Q$old\E\\b/$v/g" "$f"
done
for f in build/windows/msix/app_manifest.xml build/windows/msix/template.xml; do
  if [ -f "$f" ]; then perl -pi -e "s/\Q$old\E\.0/$v.0/g" "$f"; fi
done
echo "version $old -> $v"
