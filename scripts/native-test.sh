#!/usr/bin/env bash
# 在虛擬螢幕開啟 Linux 版 App，用真正的對話框建立 Vault，開始一次冥想，再重開確認能接續。
# 用法：scripts/native-test.sh <執行檔> <截圖資料夾>
set -euo pipefail

if [ -z "${LUNARIA_NATIVE_INNER:-}" ]; then
  export LUNARIA_NATIVE_INNER=1 GDK_BACKEND=x11 GTK_A11Y=none LIBGL_ALWAYS_SOFTWARE=1
  export WEBKIT_DISABLE_SANDBOX_THIS_IS_DANGEROUS=1 # 容器內沒有 user namespace
  exec xvfb-run -a -s '-screen 0 1340x900x24' dbus-run-session -- "$0" "$@"
fi

app=$(realpath "$1")
mkdir -p "$2"
shots=$(realpath "$2")
work=$(mktemp -d)
mkdir "$work/target"
export XDG_CONFIG_HOME="$work/config"
unset LUNARIA_VAULT
pid=

stop() { if [ -n "$pid" ]; then kill "$pid" 2>/dev/null || true; wait "$pid" 2>/dev/null || true; pid=; fi; }
trap 'stop; rm -rf -- "${work:?}"' EXIT
shot() { import -window root "$shots/$1.png"; }
fail() { shot failed; echo "失敗：$1" >&2; tail -5 "$shots/app.log" >&2; exit 1; }
launch() { "$app" >>"$shots/app.log" 2>&1 & pid=$!; }

# 等畫面出現，最多約 20 秒
wait_for_page() {
  for _ in $(seq 40); do
    sleep 0.5
    [ "$(import -window root -format %k info:)" -gt 500 ] && { sleep 1; return; }
  done
  fail '畫面沒有出現'
}

launch
wait_for_page
shot welcome
xdotool mousemove 670 470 click 1 # 建立新的 Vault
sleep 3
xdotool type /
sleep 1
xdotool type --delay 40 "${work#/}/target"
sleep 1
shot dialog
xdotool key Return
for _ in $(seq 40); do [ -f "$XDG_CONFIG_HOME/Lunaria/config.json" ] && break; sleep 0.5; done
[ -f "$work/target/Lunaria-Vault/00-從這裡開始.md" ] || fail '沒有建立 Vault'
grep -q "$work/target/Lunaria-Vault" "$XDG_CONFIG_HOME/Lunaria/config.json" || fail '沒有記住 Vault'

stop
launch
wait_for_page
shot home
xdotool mousemove 480 385 click 1 # 冥想放空儀式
sleep 2
shot prepare
xdotool mousemove 393 539 click 1 # 開始儀式
sleep 4
shot session
grep -rqs 'status: in_progress' "$work/target/Lunaria-Vault/日誌" || fail '沒有寫入進行中的日誌'

stop
launch
wait_for_page
shot resume
kill -0 "$pid" || fail 'App 意外結束'
echo "通過，截圖在 $shots"
