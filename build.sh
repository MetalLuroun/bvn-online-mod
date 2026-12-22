#!/bin/sh
set -eu
cd "$(dirname "$0")"
: "${FLEX_HOME:?Set FLEX_HOME to a Flex SDK with AIR support}"
mkdir -p out
compiler() {
    tool=$1
    shift
    if [ "$tool" = mxmlc ] && [ -n "${BVN_RELEASE_DATE:-}" ]; then
        set -- "-metadata.date=$BVN_RELEASE_DATE" "$@"
    fi
    java -Xmx750m -Djava.awt.headless=true -Dapplication.home="$FLEX_HOME" -jar "$FLEX_HOME/lib/$tool.jar" +configname=air -swf-version=50 -debug=false -optimize=true "$@"
}
compiler compc -source-path=menu/external -include-classes net.play5d.game.bvn.win.GameInterfaceManager net.play5d.game.bvn.win.input.GameSocketInput -output=out/menu-api.swc
compiler mxmlc -external-library-path+=out/menu-api.swc -output=out/MenuAddon.swf menu/src/MenuAddon.as
compiler mxmlc -output=out/Arena.swf air/Arena.as
compiler mxmlc -output=out/BvnOnline.swf air/BvnOnline.as
compiler mxmlc -output=out/CrossOverHost.swf crossover/CrossOverHost.as
set --
case "${GOOS:-$(go env GOOS)}" in
    windows)
        name=dvn-net.exe
        if [ "${WINE_COMPAT:-1}" = 1 ]; then
            python3 tools/win_overlay.py
            set -- "-overlay=../out/wine.json"
        fi
        ;;
    *) name=dvn-net ;;
esac
(cd bridge && go build -trimpath -buildvcs=false -ldflags="-s -w" "$@" -o "../out/$name" .)
