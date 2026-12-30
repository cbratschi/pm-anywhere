#!/bin/sh
# Launch examples from a checkout or an extracted Linux or macOS package.
set -eu

root=$(CDPATH='' cd -P "$(dirname "$0")/.." && pwd)
bin=$root
apps=$root/apps
pascal=$root/web/demos/pascal
local_examples=

if [ -f "$root/go.mod" ] && [ -d "$root/release" ]; then
    bin=$root/release

    # Private test programs and their offline pages stay outside release packages.
    if [ -f "$bin/run.sh" ]; then
        local_examples=$bin/run.sh
    fi
fi

# Check local inputs for guests without an on-demand launcher.
require_file() {
    if [ ! -f "$1" ]; then
        printf 'Missing local file: %s\n' "$1" >&2
        exit 1
    fi
}

# Forward remaining arguments as separate words, including paths with spaces.
launch() {
    tool=$1
    shift

    # Keep the native and browser examples on the same local build.
    if [ -n "$local_examples" ]; then
        case "$tool" in
            pm|pmweb) exec sh "$local_examples" "--$tool" "$@" ;;
        esac
    fi

    if [ ! -x "$bin/$tool" ]; then
        printf 'Missing executable: %s/%s\n' "$bin" "$tool" >&2
        exit 1
    fi

    exec "$bin/$tool" "$@"
}

example=${1:---help}

if [ -n "$local_examples" ]; then
    case "$example" in
        pmcalc|pmtree|qplay|wave|gllogo|mesh|mdiedit|fbthumb|fbcenter|controls|pmcheck|pmtrace|pmentry|pmpane|pmps|pmorder|pmkeys|pmstack|pmclip|pmlist|pmbook|pmstrip|pmpage|pmband|pmdesk|pmbound|pmdlg|pmlimit|pmsbmp|pmsize|pmerase|pmrgn|pmpipe|pmtext|pmthread|help|hlp|--web)
            exec sh "$local_examples" "$@"
            ;;
    esac
fi

if [ "$#" -gt 0 ]; then
    shift
fi

case "$example" in
    launcher)
        launch pm -launcher "$@"
        ;;

    bitmap)
        require_file "$apps/bitmap.zip"
        launch pm "$@"
        ;;

    files)
        require_file "$apps/fbrowser.zip"
        launch pm -file-browser "$@"
        ;;

    mdiedit)
        require_file "$apps/mdiedit.zip"
        launch pm "$@" "$apps/mdiedit.zip"
        ;;

    fbcenter)
        require_file "$apps/fbrowser.zip"
        launch pm "$@" -member FBCENTER.EXE "$apps/fbrowser.zip"
        ;;

    fbthumb)
        require_file "$apps/fbrowser.zip"
        require_file "$apps/JULIA.BMP"
        require_file "$apps/SPIRAL.BMP"

        launch pm "$@" -member FBTHUMB.EXE -import-dir PHOTOS -args 'C:\PHOTOS' \
            "$apps/fbrowser.zip" "$apps/JULIA.BMP" "$apps/SPIRAL.BMP"
        ;;

    controls|pmcheck|pmtrace|pmentry|pmpane|pmps|pmorder|pmkeys|pmstack|pmclip|pmlist|pmbook|pmstrip|pmpage|pmband|pmdesk|pmbound|pmdlg|pmlimit|pmsbmp|pmsize|pmerase|pmrgn|pmpipe|pmtext|pmthread)
        # The package contains the gallery. Additional PMApp sources live in a checkout.
        if [ "$example" = controls ]; then
            source_file=$pascal/CONTROLS.PAS
        else
            name=$(printf '%s' "$example" | LC_ALL=C tr 'a-z' 'A-Z')
            source_file=$root/examples/pascal/$name.PAS
        fi

        require_file "$source_file"
        require_file "$bin/vpc"
        require_file "$bin/pm"

        # Keep the compiled LX private to this invocation, including on errors.
        work=$(mktemp -d "${TMPDIR:-/tmp}/pm-controls.XXXXXXXX")
        output=$work/${source_file##*/}
        output=${output%.PAS}.EXE
        trap 'rm -f "$output"; rmdir "$work"' EXIT
        "$bin/vpc" -o "$output" "$source_file"
        "$bin/pm" "$@" "$output"
        ;;

    editor)
        require_file "$apps/edp101b2.zip"
        launch pm "$@" "$apps/edp101b2.zip" "$root/examples/NOTES.TXT"
        ;;

    mixomat|sound)
        require_file "$apps/mixom200.zip"
        if [ "$example" = sound ]; then
            set -- "$@" -args /CHECK
        fi

        launch pm "$@" -member MIXOMAT.EXE "$apps/mixom200.zip"
        ;;

    doom)
        launch pm -example doom "$@"
        ;;

    sysbench)
        launch pm -example sysbench "$@"
        ;;

    pmview)
        if [ "$#" -eq 0 ]; then
            set -- "$apps/SPIRAL.BMP" "$apps/JULIA.BMP"
        fi

        launch pm -example pmview -- "$@"
        ;;

    afterglow)
        program=$pascal/COAST.EXE
        require_file "$program"
        launch pm "$@" "$program"
        ;;

    vp|vp-afterglow)
        source_file=$pascal/HELLO.PAS
        if [ "$example" = vp-afterglow ]; then
            source_file=$pascal/COAST.PAS
        fi

        require_file "$source_file"
        launch vpc "$@" -ide "$source_file"
        ;;

    playground)
        launch pmweb "$@" -playground
        ;;

    web)
        launch pmweb "$@"
        ;;

    *)
        printf '%s\n' 'Usage: sh examples/run.sh NAME [arguments]' \
            'Workplace: launcher' \
            'Programs: bitmap  files  fbthumb  fbcenter  editor  mdiedit  mixomat  pmview  doom  sysbench' \
            'Pascal: afterglow  vp  vp-afterglow' \
            'Browser: playground  web' \
            'Tests: controls  sound'

        if [ -f "$root/examples/pascal/PMCHECK.PAS" ] || [ -n "$local_examples" ]; then
            printf '%s\n' 'Input and focus: pmcheck  pmtrace  pmkeys  pmlist  pmentry  pmlimit' \
                'Dialogs and layout: pmbound  pmdlg  pmbook  pmpage  pmband  pmstrip  pmsize' \
                'Stacking and clipping: pmorder  pmstack  pmclip  pmpane  pmdesk' \
                'Graphics and services: pmps  pmsbmp  pmerase  pmrgn  pmpipe  pmtext  pmthread'
        fi

        if [ -n "$local_examples" ]; then
            printf '%s\n' 'Local programs: pmcalc  pmtree  qplay [audio]  help [book]' \
                'Local OpenGL programs: wave  gllogo  mesh' \
                'Add --web before a local test, controls, files or sysbench for the offline page.'
        fi

        case "$example" in
            help|-h|--help) exit 0 ;;
            *) exit 2 ;;
        esac
        ;;
esac
