#!/bin/bash
# Optional macOS launcher. Windows users open the original EXE directly.
set -euo pipefail
umask 077
die() { printf '%s\n' "$*" >&2; exit 1; }
mod=$(cd -- "$(dirname -- "$0")" && pwd -P)
game=$(cd -- "$mod/.." && pwd -P)
exe="Bleach vs. Naruto.exe"
for item in "$exe" "Adobe AIR/Versions/1.0/Adobe AIR.dll" "assets/plugin/BvnOnline.swf" lang version.json BVN-Online/dvn-net.exe BVN-Online/MenuAddon.swf; do
  [[ -e "$game/$item" ]] || die "找不到 $item。请把 Mod 安装到完整的 3.8.8.6 Windows 游戏目录。"
done
if [[ -z ${CX_DIR:-} ]]; then
  for app in "/Applications" "$HOME/Applications" "$HOME/Downloads"; do
    folder="$app/CrossOver.app/Contents/SharedSupport/CrossOver"
    if [[ -x "$folder/bin/wine" ]]; then CX_DIR=$folder; break; fi
  done
fi
[[ -n ${CX_DIR:-} && -x "$CX_DIR/bin/wine" ]] || die "此入口需要 Mac 版 CrossOver。Windows 玩家请直接启动游戏原来的 EXE。"
export CX_DIR
bottle=${BVN_BOTTLE:-BVN-Online}
if ! "$CX_DIR/bin/cxbottle" --bottle "$bottle" --status >/dev/null 2>&1; then
  [[ "$bottle" = BVN-Online ]] || die "找不到指定的 CrossOver 容器。"
  echo "首次启动将创建 BVN-Online 容器，可能需要数分钟。"
  "$CX_DIR/bin/cxbottle" --bottle "$bottle" --create --template win10_64
fi
id=$(printf '%s' "$game" | shasum -a 256 | cut -c1-16)
run="$HOME/Library/Application Support/BvnOnline/CrossOver/$id"
mkdir -p "$run/META-INF/AIR"
# The original executable and our small AIR descriptor live in this private
# directory. Game assets, the original runtime and the mod are read in place.
for item in "Adobe AIR" assets lang version.json BVN-Online; do
  if [[ ! -L "$run/$item" ]]; then ln -s "$game/$item" "$run/$item"; fi
  [[ $(readlink "$run/$item") = "$game/$item" ]] || die "游戏路径已变更，请检查 $run"
done
for item in readme icon launch.swf; do
  if [[ -e "$game/$item" && ! -e "$run/$item" && ! -L "$run/$item" ]]; then ln -s "$game/$item" "$run/$item"; fi
done
copy_changed() {
  [[ ! -L $2 ]] || die "请检查启动目录中的文件 $2"
  if ! cmp -s "$1" "$2"; then cp "$1" "$2"; fi
}
copy_changed "$game/$exe" "$run/$exe"
copy_changed "$mod/crossover/CrossOverHost.swf" "$run/CrossOverHost.swf"
copy_changed "$mod/crossover/application.xml" "$run/META-INF/AIR/application.xml"
cd "$run"
exec "$CX_DIR/bin/wine" --bottle "$bottle" "$run/$exe"
