#!/bin/sh
# Start an original OS/2 text browser using only explicitly supplied guest files.
set -eu

# Keep invalid command lines distinct from missing local inputs.
usage_error=2
missing_file=1

here=$(CDPATH='' cd -P "$(dirname "$0")" && pwd)
release=$(CDPATH='' cd -P "$here/../.." && pwd)/release
guest=$release/guest
name=$1
shift

# These two demos opt in to public connections. Keep the general PM default offline.
mode=
dump=
address=

for arg do
    case "$arg" in
        -internet|-offline)
            if [ -n "$mode" ] && [ "$mode" != "$arg" ]; then
                printf '%s\n' 'Choose either -internet or -offline.' >&2
                exit "$usage_error"
            fi

            mode=$arg
            ;;
        -dump) dump=-dump ;;
        http://*|https://*|file://*)
            case "$arg" in
                *[[:space:]]*|*'"'*)
                    printf '%s\n' 'Use a single URL with percent-encoded spaces and quotes.' >&2
                    exit "$usage_error"
                    ;;
            esac

            if [ -n "$address" ]; then
                printf '%s\n' 'Choose one URL.' >&2
                exit "$usage_error"
            fi

            address=$arg
            ;;
        *)
            printf 'Usage: sh examples/run.sh %s [-offline] [-dump] [URL]\n' "$name" >&2
            exit "$usage_error"
            ;;
    esac
done

if [ -z "$address" ]; then
    if [ "$mode" != -offline ]; then
        address=http://info.cern.ch/
    else
        address=file:///C:/START.HTM
    fi
fi

case "$address" in
    http://*|https://*)
        if [ "$mode" = -offline ]; then
            printf '%s\n' 'Use a file URL with -offline or omit -offline to visit a public page.' >&2
            exit "$usage_error"
        fi
        ;;
esac

# Diagnose a partial private runtime before mapping the executable.
require_guest_files() {
    for file do
        if [ ! -f "$file" ]; then
            printf 'Missing local file: %s\nSee docs/text-browsers.md for the private guest layout.\n' "$file" >&2
            exit "$missing_file"
        fi
    done
}

require_guest_files "$release/pm" "$guest/lib/EMX.DLL" "$guest/lib/EMXLIBCM.DLL" "$guest/lib/TERMCAP.DAT"

# Text mode uses the same VIO keyboard and display as the Pascal IDE.
if [ -n "$dump" ]; then
    set -- -headless
    address="-dump $address"
else
    set -- -vio
fi

if [ "$mode" != -offline ]; then
    set -- "$@" -internet
fi

set -- "$@" -libpath "$guest/lib" -import "$here/START.HTM" -import "$here/KEYS.HTM"

case "$name" in
    lynx)
        app=$guest/lynx
        program=$app/LYNX.EXE
        require_guest_files "$program" "$app/LYNX.LSS" "$app/EMCRPT10.DLL" "$app/EMSSL10.DLL" "$app/data/terminfo/a/ansi"
        set -- "$@" -env TERMINFO=T:/terminfo -mount "T=$app/data" \
            -import "$here/PM.CFG" -import "$app/LYNX.LSS" -import "$app/EMCRPT10.DLL" \
            -import "$app/EMSSL10.DLL" -args "-cfg=C:\\PM.CFG -lss=C:\\LYNX.LSS $address"
        ;;
    links)
        program=$guest/links/LINKS.EXE
        require_guest_files "$program"
        # Links documents mode 2 as rejecting invalid certificates.
        reject_invalid=2
        set -- "$@" -args "-no-g -no-connect -ssl.certificates $reject_invalid $address"
        ;;
    *) exit "$usage_error" ;;
esac

exec "$release/pm" "$@" "$program" "$guest/lib/TERMCAP.DAT"
