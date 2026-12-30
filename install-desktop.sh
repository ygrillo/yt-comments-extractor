#!/bin/sh
set -eu
project_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd -P)
app_id=io.github.ygrillo.YTCommentsExtractor
data_dir=${XDG_DATA_HOME:-"$HOME/.local/share"}
case "$project_dir" in *'
'*) printf 'O caminho do projeto não pode conter quebras de linha.\n' >&2; exit 1;; esac
cd "$project_dir"
go build -o yt-comments-extractor .
for size in 16 24 32 48 64 128 256 512; do
  dest="$data_dir/icons/hicolor/${size}x${size}/apps"
  mkdir -p "$dest"
  install -m 644 "assets/icons/${size}x${size}/apps/$app_id.png" "$dest/$app_id.png"
done
dest="$data_dir/icons/hicolor/scalable/apps"
mkdir -p "$dest" "$data_dir/applications"
install -m 644 "assets/icons/$app_id.svg" "$dest/$app_id.svg"
# Desktop Entry Exec arguments use double quotes and escape backslashes, quotes,
# backticks and dollar signs. Percent signs are escaped as field codes.
escaped=$(printf '%s' "$project_dir/yt-comments-extractor" | sed 's/[\\"`$]/\\&/g; s/%/%%/g')
cat > "$data_dir/applications/$app_id.desktop" <<DESKTOP
[Desktop Entry]
Type=Application
Name=YouTube Comments Extractor
Comment=Extract public YouTube video comments
Exec="$escaped"
Icon=$app_id
StartupWMClass=$app_id
Terminal=false
Categories=Utility;
DESKTOP
if command -v update-desktop-database >/dev/null 2>&1; then update-desktop-database "$data_dir/applications"; fi
if command -v gtk-update-icon-cache >/dev/null 2>&1; then gtk-update-icon-cache -f -t "$data_dir/icons/hicolor"; fi
printf 'Instalado para o usuário atual. Procure YouTube Comments Extractor no menu de aplicativos.\n'
