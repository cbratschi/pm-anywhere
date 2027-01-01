package pm

import (
    "strings"
    "testing"
)

// TestReginaSystemUtilities uses the original guest interpreter to check
// registration, binary results longer than RXAUTOBUFLEN, stem assignment
// and resolution of the two profiles also served by PM's Prf functions.
func TestReginaSystemUtilities(t *testing.T) {
    const script = `/* REXX */
call RxFuncAdd 'SysIni', 'REXXUTIL', 'SysIni'
call RxFuncAdd 'SysSearchPath', 'REXXUTIL', 'SysSearchPath'
if SysSearchPath('PATH','OS2.INI','N') \== 'C:\OS2\OS2.INI' then return 'path'
if SysSearchPath('PATH','NOFILE.TXT') \== '' then return 'missing file'
if SysIni(,'PM_SystemFonts','DefaultFont') \== '9.WarpSans'||'00'x then return 'font'
if SysIni('BOTH','PM_SPOOLER','DIR') \== 'C:\SPOOL;'||'00'x then return 'spool'
if SysIni('USER','PM_SPOOLER','DIR') \== 'ERROR:' then return 'profile isolation'
if SysIni('SYSTEM','ALL:','apps.') \== '' then return 'apps'
if apps.0 < 1 | apps.1 \== 'PM_SPOOLER' then return 'app names'
file = 'C:\DATA.INI'
payload = copies('002AFF'x, 100)
if SysIni(file,'Test','First',payload) \== '' then return 'write'
if SysIni(file,'Test','First') \== payload then return 'read'
if SysIni(file,'Test','ALL:','keys.') \== '' then return 'keys'
if keys.0 \= 1 | keys.1 \== 'First' then return 'key names'
if SysIni(file,'Test','First','DELETE:') \== '' then return 'delete key'
if SysIni(file,'Test','First') \== 'ERROR:' then return 'deleted key'
if SysIni(file,'Test','Second','abc') \== '' then return 'second'
if SysIni(file,'Test','DELETE:') \== '' then return 'delete app'
if SysIni(file,'Test','Second') \== 'ERROR:' then return 'deleted app'
return 42
`

    checkReginaSource(t, strings.ReplaceAll(script, "\n", "\r\n"))
}

// TestREXXUtilityDispatch covers REXXAPI.21, the alternative to Regina's
// direct procedure lookup. An unrelated DLL or export cannot be invoked
// through the host's utility dispatcher.
func TestREXXUtilityDispatch(t *testing.T) {
    const (
        field       = 64 // Space for one guest function name, argument or result.
        name        = rasterPage
        status      = name + field
        result      = status + dwordBytes
        output      = result + rexxStringBytes
        arguments   = output + field
        app         = arguments + field
        key         = app + field
        count       = 3 // Omitted profile, application and key.
        omitted     = 0 // An absent RXSTRING has zero bytes and a null pointer.
        function    = "READPROFILE"
        application = "PM_SystemFonts"
        setting     = "DefaultFont"
        expected    = "9.WarpSans\x00"
    )

    m := newAPIMachine(t)

    if err := m.Drive.installSystemFiles(); err != nil {
        t.Fatal(err)
    }

    if m.moduleHandle("REXXUTIL") != nullHandle || m.moduleHandle("REGUTIL") != nullHandle {
        t.Fatal("an absent interpreter offered external functions")
    }

    m.Image.libraries = []library{{name: "REXX.DLL", handle: firstDLLHandle, image: &Image{}}}
    m.services.rexx = map[string]rexxEntry{function: {module: "REXXUTIL", export: "sysini"}}

    m.putText(name, function, field)
    m.putText(app, application, field)
    m.putText(key, setting, field)
    m.words(arguments, omitted, nullPointer, len(application), app, len(setting), key)
    m.words(result, field, output)

    invoke := params{name, count, arguments, status, result, nullPointer}

    rc := m.rexxCallFunction(invoke)

    if rc != rcOK || m.word(status) != rcOK ||
        m.word(result) != len(expected) || string(m.read(output, len(expected))) != expected {
        t.Fatal("REXXAPI did not return the counted PM profile data", rc, m.word(status), m.word(result))
    }

    m.services.rexx[function] = rexxEntry{module: "REGUTIL", export: "DosDelete"}

    if m.rexxCallFunction(invoke) != rexxBadExport {
        t.Fatal("accepted an unrelated export as a REXX function")
    }

    m.services.rexx[function] = rexxEntry{module: "DOSCALLS", export: "DosDelete"}

    if m.rexxCallFunction(invoke) != rexxBadModule {
        t.Fatal("accepted a non-REXX system module")
    }
}

// TestREXXUtilityProvider keeps a guest's chosen DLL ahead of the optional
// virtual REXX utilities, even before a LIBPATH module is first loaded.
func TestREXXUtilityProvider(t *testing.T) {
    const (
        folder   = "C:\\TOOLS"
        path     = folder + "\\REGUTIL.DLL"
        provider = firstDLLHandle + 1
    )

    m := newAPIMachine(t)
    m.Image.libraries = []library{{name: "REGINA.DLL", handle: firstDLLHandle, image: &Image{}}}
    m.process.boot = &bootConfig{libpath: folder}

    if m.moduleHandle("REGUTIL") != regUtilModule {
        t.Fatal("the SAA utility adapter was unavailable")
    }

    if _, err := m.Drive.Put(path, []byte("guest DLL candidate")); err != nil {
        t.Fatal(err)
    }

    if m.moduleHandle("REGUTIL") != nullHandle || m.searchableFile(systemLibraryPath("REGUTIL")) {
        t.Fatal("a virtual module masked an installed LIBPATH library")
    }

    m.Image.libraries = append(m.Image.libraries, library{name: path, handle: provider, image: &Image{}})

    if m.moduleHandle("REGUTIL") != provider {
        t.Fatal("an explicitly loaded guest utility library was replaced")
    }
}
