//go:build !windows && !js && cgo

package desktop

/*
#cgo linux LDFLAGS: -ldl
#include <dlfcn.h>
#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>
#include <stdlib.h>

// Load only at first GUI use. The CLI and local server need no Tcl headers
// or display. Tcl 9 widened string lengths and object counts to Tcl_Size.
typedef struct Tcl_Interp Tcl_Interp;
typedef struct Tcl_Obj Tcl_Obj;
// Only the startup OS thread switches the active interpreter.
static Tcl_Interp *interp;
static const char *failure;
static int wide;
static const int global_eval = 0x020000;
static Tcl_Interp *(*create_interp)(void);
static void (*delete_interp)(Tcl_Interp *);
static int (*do_event)(int);
static int (*initialize)(Tcl_Interp *);
static Tcl_Obj *(*get_result)(Tcl_Interp *);
static const char *(*get_string)(Tcl_Obj *);
static void (*retain)(Tcl_Obj *, const char *, int);
static void (*release)(Tcl_Obj *, const char *, int);

#define DECLARE_TCL(version, size) \
    static Tcl_Obj *(*new_string##version)(const char *, size); \
    static int (*script##version)(Tcl_Interp *, const char *, size, int); \
    static int (*words##version)(Tcl_Interp *, size, Tcl_Obj *const *, int)
DECLARE_TCL(8, int);
DECLARE_TCL(9, ptrdiff_t);

// Public Tk_PhotoImageBlock ABI, unchanged between Tk 8.6 and 9.0.
// Only the active interpreter owns the photo. Never keep a photo handle
// across a widget rebuild, modal transition or interpreter change.
enum { photo_channels = 4, photo_origin = 0, photo_replace = 1, tcl_ok = 0 };

typedef struct {
    unsigned char *pixels;
    int width, height, pitch, pixel_size, offset[photo_channels];
} PhotoBlock;

static void *(*find_photo)(Tcl_Interp *, const char *);
static void (*photo_size)(void *, int *, int *);
static int (*resize_photo)(Tcl_Interp *, void *, int, int);
static int (*put_block)(Tcl_Interp *, void *, PhotoBlock *, int, int, int, int, int);

// Resolve only the already loaded Tk library. No search or second
// installation is needed when this optional fast path is unavailable.
static bool bind_photo(const char *path) {
#ifdef RTLD_NOLOAD
    void *lib = dlopen(path, RTLD_NOW | RTLD_NOLOAD);
    if (lib) {
        find_photo = dlsym(lib, "Tk_FindPhoto");
        photo_size = dlsym(lib, "Tk_PhotoGetSize");
        resize_photo = dlsym(lib, "Tk_PhotoSetSize");
        put_block = dlsym(lib, "Tk_PhotoPutBlock");
        dlclose(lib);
        return find_photo && photo_size && resize_photo && put_block;
    }
#endif
    return false;
}

// Tk copies this straight RGBA block before returning to the Go caller.
static bool put_picture(unsigned char *pixels, int width, int height, int pitch) {
    void *photo = find_photo(interp, "picture");
    int old_width, old_height;
    if (!photo) {
        return false;
    }
    photo_size(photo, &old_width, &old_height);
    if ((old_width != width || old_height != height) &&
            resize_photo(interp, photo, width, height) != tcl_ok) {
        return false;
    }
    enum { red_byte = 0, green_byte = 1, blue_byte = 2, alpha_byte = 3 };
    PhotoBlock block = {pixels, width, height, pitch, photo_channels,
                        {red_byte, green_byte, blue_byte, alpha_byte}};
    return put_block(interp, photo, &block, photo_origin, photo_origin,
                     width, height, photo_replace) == tcl_ok;
}

static int start_tcl(const char *exe, const char *library) {
#ifdef __APPLE__
    const char *names[] = {"libtcl9.0.dylib", "/opt/homebrew/opt/tcl-tk/lib/libtcl9.0.dylib",
        "/usr/local/opt/tcl-tk/lib/libtcl9.0.dylib", "libtcl8.6.dylib"};
#else
    const char *names[] = {"libtcl9.0.so", "libtcl8.6.so"};
#endif
    void *lib = NULL;
    if (*library) {
        lib = dlopen(library, RTLD_NOW | RTLD_GLOBAL);
        if (!lib) {
            failure = dlerror();
            return 1;
        }
    } else {
        for (size_t i = 0; !lib && i < sizeof(names)/sizeof(names[0]); i++) {
            lib = dlopen(names[i], RTLD_NOW | RTLD_GLOBAL);
        }
    }
    if (!lib) {
        failure = "install Tcl/Tk 9.0 or 8.6 to run desktop applications";
        return 1;
    }
#define BIND(target, symbol) do { \
    target = dlsym(lib, #symbol); \
    if (!target) { failure = "missing Tcl symbol " #symbol; return 1; } \
} while (0)
    BIND(create_interp, Tcl_CreateInterp);
    BIND(delete_interp, Tcl_DeleteInterp);
    BIND(do_event, Tcl_DoOneEvent);
    BIND(initialize, Tcl_Init);
    BIND(get_result, Tcl_GetObjResult);
    BIND(get_string, Tcl_GetString);
    BIND(retain, Tcl_DbIncrRefCount);
    BIND(release, Tcl_DbDecrRefCount);
    void (*version)(int *, int *, int *, int *);
    int major, minor, patch, type;
    BIND(version, Tcl_GetVersion);
    version(&major, &minor, &patch, &type);
    wide = major >= 9;
    if (wide) {
        const char *(*find)(const char *);
        BIND(find, Tcl_FindExecutable);
        BIND(new_string9, Tcl_NewStringObj);
        BIND(script9, Tcl_EvalEx);
        BIND(words9, Tcl_EvalObjv);
        find(exe);
    } else {
        void (*find)(const char *);
        BIND(find, Tcl_FindExecutable);
        BIND(new_string8, Tcl_NewStringObj);
        BIND(script8, Tcl_EvalEx);
        BIND(words8, Tcl_EvalObjv);
        find(exe);
    }
    failure = NULL;
    interp = create_interp();
    if (!interp) {
        failure = "cannot create Tcl interpreter";
        return 1;
    }
    return 0;
}

// Session tokens refer only to interpreters allocated by Tcl.
static uintptr_t current_tcl(void) { return (uintptr_t)interp; }
static uintptr_t create_tcl(void) { return (uintptr_t)create_interp(); }
static void select_tcl(uintptr_t handle) { interp = (Tcl_Interp *)handle; }
static void delete_tcl(uintptr_t handle) { delete_interp((Tcl_Interp *)handle); }
static void wait_event(void) { do_event(0); }

static int initialize_tcl(void) {
    return initialize(interp);
}

static const char *result_text(void) {
    return failure ? failure : get_string(get_result(interp));
}

static int eval_script(const char *text, int size) {
    return wide ? script9(interp, text, size, global_eval)
                : script8(interp, text, size, global_eval);
}

// Each argument becomes a separate Tcl object with an explicit byte length.
// Tcl copies the bytes. No Go memory or guest text survives as script source.
static int eval_words(int count, const int *sizes, const char *text) {
    Tcl_Obj **words = calloc(count, sizeof(*words));
    if (!words) {
        failure = "cannot allocate command arguments";
        return 1;
    }
    failure = NULL;
    for (int i = 0; i < count; i++) {
        words[i] = wide ? new_string9(text, sizes[i]) : new_string8(text, sizes[i]);
        retain(words[i], __FILE__, __LINE__);
        text += sizes[i];
    }
    int rc = wide ? words9(interp, count, words, global_eval)
                  : words8(interp, count, words, global_eval);
    for (int i = 0; i < count; i++) {
        release(words[i], __FILE__, __LINE__);
    }
    free(words);
    return rc;
}
*/
import "C"

import (
    "errors"
    "fmt"
    "image"
    "os"
    "path/filepath"
    "runtime"
    "unsafe"

    "pmanywhere/internal/hostlib"
)

// toolkitDir and toolkitExt identify the loaded Tk installation. All
// additional windows use this same toolkit, never a guest-selected path.
var toolkitDir, toolkitExt string

// activeInterpreter returns the selected interpreter on the UI thread.
func activeInterpreter() uintptr {
    return uintptr(C.current_tcl())
}

// selectInterpreter switches the widget namespace for one session event.
func selectInterpreter(interp uintptr) {
    C.select_tcl(C.uintptr_t(interp))
}

// deleteInterpreter releases the closed session and its Tk widgets.
func deleteInterpreter(interp uintptr) {
    C.delete_tcl(C.uintptr_t(interp))
}

// waitTkEvent blocks until Tcl processes a native event for any session.
func waitTkEvent() {
    C.wait_event()
}

// newWindowInterpreter creates and initializes a separate Tcl and Tk
// widget hierarchy. The caller's active interpreter stays selected.
func newWindowInterpreter() (uintptr, error) {
    id := uintptr(C.create_tcl())

    if id == 0 {
        return 0, errors.New("cannot create window interpreter")
    }

    defer selectInterpreter(activeInterpreter())

    selectInterpreter(id)

    if err := loadToolkit(toolkitDir, toolkitExt); err != nil {
        deleteInterpreter(id)

        return 0, err
    }

    if err := loadWindowScripts(); err != nil {
        deleteInterpreter(id)

        return 0, err
    }

    return id, nil
}

// initTk loads matching Tcl and Tk libraries and scripts from the installed
// package on the startup thread. An unpackaged build uses Tcl's package search.
func initTk() error {
    path, err := os.Executable()

    if err != nil {
        return err
    }

    dir, err := hostlib.Directory(path)

    if err != nil {
        return err
    }

    ext := ".so"
    library := ""

    if runtime.GOOS == "darwin" {
        ext = ".dylib"
    }

    if dir != "" {
        library = filepath.Join(dir, "libtcl9.0" + ext)
    }

    exe := C.CString(path)
    lib := C.CString(library)

    defer C.free(unsafe.Pointer(exe))
    defer C.free(unsafe.Pointer(lib))

    if _, err := tkResult(C.start_tcl(exe, lib)); err != nil {
        return fmt.Errorf("load Tcl: %w", err)
    }

    toolkitDir, toolkitExt = dir, ext

    return loadToolkit(dir, ext)
}

// loadToolkit initializes script paths and loads Tk into the current
// interpreter. An empty directory uses the installed Tcl package search.
func loadToolkit(dir, ext string) error {
    var err error

    scripts := hostlib.ScriptDirectory(dir)

    if dir != "" {
        if _, err := evalWords("set", "tcl_library", filepath.Join(scripts, "tcl9.0")); err != nil {
            return fmt.Errorf("locate Tcl scripts: %w", err)
        }
    }

    if _, err := tkResult(C.initialize_tcl()); err != nil {
        return fmt.Errorf("initialize Tcl: %w", err)
    }

    //without a terminal, Aqua otherwise opens a console and moves the
    //first owned dialog when its startup window events arrive
    if runtime.GOOS == "darwin" {
        if _, err := evalWords("set", "tcl_interactive", "false"); err != nil {
            return fmt.Errorf("configure embedded Tcl: %w", err)
        }
    }

    if dir == "" {
        _, err = evalScript("package require Tk 8.6 9")
    } else {
        if _, err := evalWords("set", "tk_library", filepath.Join(scripts, "tk9.0")); err != nil {
            return fmt.Errorf("locate Tk scripts: %w", err)
        }

        //Tk can create a child interpreter during package discovery. It does
        //not inherit the primary interpreter's tcl_library variable.
        const loadBundledTk = `library {
    set saved [array get ::env TCL_LIBRARY]
    try {
        set ::env(TCL_LIBRARY) $::tcl_library
        load $library Tk
    } finally {
        unset -nocomplain ::env(TCL_LIBRARY)
        array set ::env $saved
    }
}`

        _, err = evalWords("apply", loadBundledTk, filepath.Join(dir, "libtcl9tk9.0" + ext))
    }

    if err != nil {
        return fmt.Errorf("initialize Tk: %w", err)
    }

    bindPhoto()

    return nil
}

// bindPhoto resolves Tk's public photo operations on the same library
// that created this interpreter. Static builds can keep the PNG path.
func bindPhoto() {
    if putOpaquePicture != nil {
        return
    }

    const loadedTk = `apply {{} {
    foreach pair [info loaded] {
        if {[lindex $pair 1] eq "Tk"} {return [lindex $pair 0]}
    }
    return ""
}}`

    path, err := evalScript(loadedTk)

    if err != nil || !filepath.IsAbs(path) {
        return
    }

    name := C.CString(path)

    defer C.free(unsafe.Pointer(name))

    if C.bind_photo(name) {
        putOpaquePicture = putPhoto
    }
}

// putPhoto copies a nonempty, opaque RGBA frame into the current Tk canvas.
// It returns false if the photo was replaced or Tk could not resize it.
func putPhoto(im *image.RGBA) bool {
    bounds := im.Bounds()

    if bounds.Empty() {
        return false
    }

    return bool(C.put_picture(
        (*C.uchar)(unsafe.Pointer(&im.Pix[0])),
        C.int(bounds.Dx()),
        C.int(bounds.Dy()),
        C.int(im.Stride),
    ))
}

// tkResult copies the interpreter-owned string before the next evaluation.
func tkResult(rc C.int) (string, error) {
    text := C.GoString(C.result_text())

    if rc != 0 {
        return "", errors.New(text)
    }

    return text, nil
}

// evalScript is reserved for trusted host code.
func evalScript(script string) (string, error) {
    data := C.CString(script)

    defer C.free(unsafe.Pointer(data))

    return tkResult(C.eval_script(data, C.int(len(script))))
}

// evalWords makes one foreign call per command, including large PNG payloads.
// Never interpolate an application string into a Tcl program.
func evalWords(words ...string) (string, error) {
    if len(words) == 0 {
        return "", errors.New("empty Tk command")
    }

    sizes := make([]C.int, len(words))
    n := 0

    for i, word := range words {
        sizes[i] = C.int(len(word))
        n += len(word)
    }

    data := make([]byte, 0, n + 1)

    for _, word := range words {
        data = append(data, word...)
    }

    data = append(data, 0)

    return tkResult(C.eval_words(C.int(len(words)), &sizes[0], (*C.char)(unsafe.Pointer(&data[0]))))
}
