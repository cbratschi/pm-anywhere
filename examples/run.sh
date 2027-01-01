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
elif [ "${root##*/}" = Resources ] && [ -x "$root/../MacOS/pm" ]; then
    # A macOS app keeps its executables next to the signed resources.
    bin=$root/../MacOS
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
        if [ "$tool" = pmweb ]; then
            printf '%s\n' 'Visit https://cbratschi.github.io/pm-anywhere/ or build pmweb in a checkout.' >&2
        else
            printf 'Missing executable: %s/%s\n' "$bin" "$tool" >&2
        fi

        exit 1
    fi

    exec "$bin/$tool" "$@"
}

example=${1:---help}

if [ -n "$local_examples" ]; then
    # A prepared private page accepts the same two argument orders as the other examples.
    if [ "$#" -eq 2 ] && [ "$2" = --web ]; then
        case "$example" in
            ''|*[!a-z0-9-]*) ;;
            *)
                if [ -f "$bin/guest/$example/browser/index.html" ]; then
                    exec sh "$local_examples" --web "$example"
                fi
                ;;
        esac
    fi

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

    vxcalc)
        # Keep the original calculator and its interpreter on the private guest drive.
        vx=$bin/guest/vxcalc

        for file in CALC.EXE VROBJ.DLL REGINA.DLL LIBCN0.DLL GCC1.DLL; do
            require_file "$vx/$file"
        done

        launch pm "$@" "$vx/CALC.EXE" "$vx/VROBJ.DLL" "$vx/REGINA.DLL" \
            "$vx/LIBCN0.DLL" "$vx/GCC1.DLL"
        ;;

    bitmap)
        require_file "$apps/bitmap.zip"
        launch pm -bitmap "$@"
        ;;

    billardgl)
        archive=$bin/guest/billardgl/bgl-ibm.zip
        require_file "$archive"
        launch pm -zip-folder -member bgl_os2.exe "$@" "$archive"
        ;;

    billardgl-dive)
        archive=$bin/guest/billardgl/bgl_120131.zip
        require_file "$archive"
        launch pm -zip-folder -member bglm_os2.exe "$@" "$archive"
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

    controls|pmcheck|pmtrace|pmentry|pmpane|pmps|pmorder|pmkeys|pmstack|pmclip|pmlist|pmbook|pmstrip|pmpage|pmband|pmdesk|pmbound|pmdlg|pmlimit|pmsbmp|pmsize|pmerase|pmrgn|pmpipe|pmtext|pmthread|pmini|pmhttp|netcheck|utf8)
        # The package contains the gallery. Additional PMApp sources live in a checkout.
        if [ "$example" = controls ]; then
            source_file=$pascal/CONTROLS.PAS
        elif [ "$example" = utf8 ]; then
            source_file=$pascal/UTF8.PAS
        else
            name=$(printf '%s' "$example" | LC_ALL=C tr 'a-z' 'A-Z')
            source_file=$root/examples/pascal/$name.PAS
        fi

        require_file "$source_file"
        require_file "$bin/pm"

        # Keep the compiled LX private to this invocation, including on errors.
        work=$(mktemp -d "${TMPDIR:-/tmp}/pm-controls.XXXXXXXX")
        output=$work/${source_file##*/}
        output=${output%.PAS}.EXE
        trap 'rm -f "$output"; rmdir "$work"' EXIT
        "$bin/pm" -vpc -o "$output" "$source_file"
        "$bin/pm" "$@" "$output"
        ;;

    4os2)
        archive=$bin/guest/4os2/4os2.zip
        settings=$root/examples/text/4OS2.INI
        require_file "$bin/pm"
        require_file "$archive"
        require_file "$settings"
        exec "$bin/pm" -vio -zip-folder -member 4OS2.EXE -args '@4OS2.INI' "$archive" "$settings" "$@"
        ;;

    cmd)
        # Build the bundled OS/2 interpreter in memory on a private drive.
        require_file "$root/examples/pascal/PMCMD.PAS"
        require_file "$bin/pm"

        gcc=$bin/guest/gcc
        if [ -d "$gcc" ]; then
            "$bin/pm" -cmd -mount "D=$gcc/drive" \
                -env 'EMXPATH=C:/' -env 'GCC_EXEC_PREFIX=C:/' \
                -env 'C_INCLUDE_PATH=D:/include' -env 'LIBRARY_PATH=D:/lib' \
                -tool GCC.EXE=CPP.EXE -tool GCC.EXE=CC1.EXE \
                -tool GCC.EXE=AS.EXE -tool GCC.EXE=LD.EXE -tool LD.EXE=EMXBIND.EXE \
                -- "$bin/guest/lib/EMX.DLL" "$gcc/bin/gcc.exe" "$gcc/bin/cpp.exe" \
                "$gcc/bin/cc1.exe" "$gcc/bin/as.exe" "$gcc/bin/ld.exe" \
                "$gcc/bin/emxbind.exe" "$gcc/bin/emxl.exe" \
                "$root/examples/text/HELLO.C" "$root/examples/text/BUILD.CMD" "$@"
        else
            "$bin/pm" -cmd -- "$@"
        fi
        ;;

    lynx|links)
        require_file "$root/examples/text/browser.sh"
        exec sh "$root/examples/text/browser.sh" "$example" "$@"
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
        launch pm -vpc "$@" -ide "$source_file"
        ;;

    playground)
        launch pmweb "$@" -playground
        ;;

    web)
        launch pmweb "$@"
        ;;

    *)
        printf '%s\n' 'Usage: sh examples/run.sh NAME [arguments]' '' \
            'Workplace and programs' \
            '  launcher' \
            '  bitmap  files  fbthumb  fbcenter  editor  mdiedit' \
            '  mixomat  pmview  doom  sysbench'

        if [ -n "$local_examples" ]; then
            printf '%s\n' '  pmcalc  pmtree  qplay [audio]  help [book]' \
                '  wave  gllogo  mesh  (OpenGL)'
        fi

        if [ -f "$bin/guest/vxcalc/CALC.EXE" ]; then
            printf '%s\n' '  vxcalc  (VX-REXX Calculator)'
        fi

        if [ -f "$bin/guest/billardgl/bgl-ibm.zip" ]; then
            printf '%s\n' '  billardgl       IBM OpenGL'
        fi

        if [ -f "$bin/guest/billardgl/bgl_120131.zip" ]; then
            printf '%s\n' '  billardgl-dive  WarpMesa and DIVE'
        fi

        if [ -f "$root/examples/pascal/PMCMD.PAS" ] || [ -f "$bin/guest/4os2/4os2.zip" ]; then
            printf '%s\n' '' 'OS/2 command prompts'

            if [ -f "$root/examples/pascal/PMCMD.PAS" ]; then
                printf '%s\n' '  cmd [files]     PM Cmd'
            fi

            if [ -f "$bin/guest/4os2/4os2.zip" ]; then
                printf '%s\n' '  4os2            Original 4OS2 shell'
            fi
        fi

        if [ -f "$root/examples/pascal/PMHTTP.PAS" ] || [ -f "$root/examples/text/browser.sh" ]; then
            printf '%s\n' '' 'TCP/IP and text browsers'

            if [ -f "$root/examples/pascal/PMHTTP.PAS" ]; then
                printf '%s\n' '  netcheck  pmhttp [-internet]' \
                    '    Use -internet with pmhttp for public HTTP pages.'
            fi

            if [ -f "$root/examples/text/browser.sh" ]; then
                printf '%s\n' '  lynx | links  [-offline] [-dump] [URL]' \
                    '    Public Internet by default. Requires local guest files.'
            fi
        fi

        printf '%s\n' '' 'Virtual Pascal' '  afterglow  vp  vp-afterglow  utf8'

        if [ -x "$bin/pmweb" ] || [ -n "$local_examples" ]; then
            printf '%s\n' '' 'Local browser server' '  playground  web'
        fi

        if [ -n "$local_examples" ]; then
            printf '%s\n' '  --web NAME      Offline page for local tests, controls, files or sysbench'
        fi

        printf '%s\n' '' 'Tests' '  controls  sound'

        if [ -f "$root/examples/pascal/PMCHECK.PAS" ] || [ -n "$local_examples" ]; then
            printf '%s\n' '' 'Input and focus' \
                '  pmcheck  pmtrace  pmkeys  pmlist  pmentry  pmlimit  pmini' \
                '' 'Dialogs and layout' \
                '  pmbound  pmdlg  pmbook  pmpage  pmband  pmstrip  pmsize' \
                '' 'Stacking and clipping' \
                '  pmorder  pmstack  pmclip  pmpane  pmdesk' \
                '' 'Graphics and services' \
                '  pmps  pmsbmp  pmerase  pmrgn  pmpipe  pmtext  pmthread'
        fi

        case "$example" in
            help|-h|--help) exit 0 ;;
            *) exit 2 ;;
        esac
        ;;
esac
