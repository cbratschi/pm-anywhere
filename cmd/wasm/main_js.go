// Command wasm hosts the same Go LX runtime inside the browser.
package main

import (
    "errors"
    "fmt"
    "os"
    "strings"
    "syscall/js"

    "pmanywhere/internal/chrome"
    "pmanywhere/internal/diagnostic"
    "pmanywhere/internal/drivequota"
    "pmanywhere/internal/pmfont"
    "pmanywhere/internal/vio"
    "pmanywhere/internal/vp"
    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

// guest holds the active OS/2 process for this WebAssembly instance.
var guest *pm.Machine

// configureFileSystem applies the host selection before checking storage
// requirements. HPFS can fit more small files in the same byte budget.
func configureFileSystem(drive *pm.Drive) error {
    if os.Getenv("PMANYWHERE_FILESYSTEM") == pm.HPFS {
        return drive.SetFileSystem(pm.HPFS)
    }

    return nil
}

// configureStorage applies only explicit compatibility switches set by
// the browser host. Guest environment strings cannot change these values.
func configureStorage(m *pm.Machine) error {
    if err := configureFileSystem(m.Drive); err != nil {
        return err
    }

    configureMedia(m)

    return nil
}

// configureMedia reports virtual disk boundary errors to the browser
// console in both timing modes. Only an explicit request enables simulated
// delays. The switch never attaches devices to an ordinary guest.
func configureMedia(m *pm.Machine) {
    const enabled = "1" // Explicit URL flag value accepted by the desktop.

    if !m.Profile.VirtualMedia {
        return
    }

    m.MediaWarning = func(message string) {
        js.Global().Get("console").Call("warn", message)
    }

    if os.Getenv("PMANYWHERE_PACE_MEDIA") == enabled {
        m.Profile.PaceMedia = true

        js.Global().Get("console").Call("info", pm.MediaPacingNotice())
    }
}

// preparedKit holds the first compiler setup result until the worker receives
// its next complete IDE screen. It never contains MAIN.PAS or its executable.
var preparedKit []byte

// showBuiltUnit reports real compiler progress separately from VP2's screen.
func showBuiltUnit(name string, completed int) {
    if notify := js.Global().Get("pmBuildProgress"); notify.Type() == js.TypeFunction {
        notify.Invoke(name, completed)
    }
}

// keepKit records the single private kit produced by a cold IDE launch.
func keepKit(kit []byte) {
    preparedKit = kit
}

// browserBytes copies guest output into an independent browser buffer.
func browserBytes(data []byte) js.Value {
    out := js.Global().Get("Uint8Array").New(len(data))

    js.CopyBytesToJS(out, data)

    return out
}

// bytesFrom copies a user-selected file out of a browser Uint8Array.
func bytesFrom(value js.Value) []byte {
    if value.Length() > drivequota.FileBytes {
        panic("file larger than 16 MiB")
    }

    b := make([]byte, value.Length())

    js.CopyBytesToGo(b, value)

    return b
}

// terminalView collects the visible VIO runs, cursor and exit status for the worker.
func terminalView() (map[string]any, error) {
    cells, cursor, err := guest.TerminalViewport()

    if err != nil {
        return nil, err
    }

    var runs []any

    for _, r := range vio.Render(cells, cursor) {
        runs = append(runs, []any{r.Text, r.Fore, r.Back})
    }

    result := map[string]any{
        "code":        guest.ExitCode,
        "runs":        runs,
        "cursor":      cursor,
        "busy":        guest.ActiveTerminal().Busy(),
        "workerDelay": guest.TerminalWakeDelay(),
    }

    if guest.WindowedTerminal() {
        result["title"] = guest.ActiveTerminal().HostTitle()
        result["barWidth"] = pm.ChoiceBarWidth

        if child := guest.ForegroundProgram(); child != nil {
            result["foreground"] = child.Name
        }
    }

    return result, nil
}

// showCompilerScreen publishes VP2's message window before VPC takes over the CPU.
func showCompilerScreen() {
    view, err := terminalView()

    if err == nil {
        js.Global().Call("pmProgress", view["runs"])
    }
}

// startPresentation enables the regular browser input, dialog and paint
// policies before either an archive or installed PM program starts.
func startPresentation() any {
    guest.AsyncFiles = true
    guest.StandardDialogs = true

    guest.EnableInteractiveScheduling()

    guest.AsyncFrames = true
    guest.AsyncStartup = true

    return startupView()
}

// startupView advances the initial guest call without publishing a partial
// frame. The host resumes a busy startup until the guest waits for input,
// exits or returns an error. Each slice shares the original execution limits.
func startupView() any {
    var err error

    guest, err = guest.RunStartup()

    if err != nil {
        return err.Error()
    }

    if guest.Busy() {
        return map[string]any{
            "busy":     true,
            "starting": true,
            "code":     -1,
        }
    }

    guest.AsyncStartup = false
    guest.AsyncWorkers = true

    return view(true)
}

// action advances the guest by one explicit browser event. The theme event
// also selects the language of subsequent system dialogs. A submenu event
// returns just the requested branch to preserve the open menu hierarchy.
// A modal owner snapshot leaves the live window's image caches intact.
func action(_ js.Value, args []js.Value) (result any) {
    defer func() {
        if v := recover(); v != nil {
            result = fmt.Sprint(v)
        }
    }()

    if args[0].String() == "liveDesktop" {
        return desktopRequest(args[1:])
    }

    if args[0].String() == "commandWindow" {
        return commandRequest(args[1:])
    }

    //measuring a guest menu never changes the active frame or its mixer
    if args[0].String() == "menuCaptions" {
        return menuCaptions(args[1], args[2].Bool())
    }

    readMixer()

    defer writeMixer()

    var err error

    switch args[0].String() {
        case "prepare-pmview":
            files, err := program.UnpackPMView(bytesFrom(args[1]))

            if err != nil {
                return err.Error()
            }

            return map[string]any{
                "program": browserBytes(files.Executable),
                "tips":    browserBytes(files.Tips),
                "help":    browserBytes(files.Help),
            }

        case "decode":
            return vp.DecodeSource(bytesFrom(args[1]))

        case "workplace":
            return workplaceAction(args)

        case "saveWorkplace":
            return saveWorkplace()

        case "loadInstalled":
            return loadInstalled(args)

        case "saveSystem":
            return saveSystem()

        case "vio-scroll":
            return terminalScroll(args)

        case "vio", "vio-key", "vio-mouse", "vio-resume", "ide", "ide-key", "ide-mouse":
            if args[0].String() == "ide" {
                if guest != nil {
                    guest.Close()

                    guest = nil
                }

                preparedKit = nil
                guest, err = vp.OpenIDEWithEvents(
                    bytesFrom(args[1]),
                    string(bytesFrom(args[2])),
                    vp.IDEEvents{
                        UnitBuilt: showBuiltUnit,
                        KitReady:  keepKit,
                    },
                )

                if err == nil {
                    err = configureStorage(guest)
                }

                if err == nil && js.Global().Get("pmProgress").Type() == js.TypeFunction {
                    guest.TerminalRefresh = showCompilerScreen
                }
            } else if args[0].String() == "vio" {
                err = openTerminalArchive(args)
            } else {
                if guest == nil {
                    return "Terminal unavailable"
                }

                switch args[0].String() {
                    case "vio-resume":
                        const noKey = 0 // Continue a timed VIO poll without synthesizing input.

                        err = guest.TerminalKey(noKey)

                    case "ide-mouse", "vio-mouse":
                        err = guest.TerminalMouse(args[1].Int(), args[2].Int(), args[3].Int())

                    default:
                        err = guest.TerminalKey(vio.Key(args[1].String(), args[2].Int()))
                }
            }

            if err != nil {
                return err.Error()
            }

            view, err := terminalView()

            if err != nil {
                return err.Error()
            }

            if preparedKit != nil {
                view["kit"] = browserBytes(preparedKit)
                preparedKit = nil
            }

            if book := guest.TakeTerminalHelp(); book != nil {
                view["help"] = map[string]any{
                    "name":    book.Name,
                    "data":    browserBytes(book.Data),
                    "keyword": book.Keyword,
                }

                book.Close()
            }

            if image := guest.TakeTerminalLaunch(); image != nil {
                out := js.Global().Get("Uint8Array").New(len(image))

                js.CopyBytesToJS(out, image)

                view["launch"] = out
            }

            return view

        case "current-vp":
            usable, ide := vp.CacheStatus(bytesFrom(args[1]), false)

            return usable && ide

        case "prepare-vp":
            if args[1].Length() != vp.DistributionSize {
                return "expected the original vp21b279.zip"
            }

            archive := bytesFrom(args[1])

            if kit, err := vp.PrepareWithProgress(archive, nil, true, showBuiltUnit); err != nil {
                return err.Error()
            } else {
                return browserBytes(kit)
            }

        case "compile":
            if args[1].Length() > 8 << 20 || args[2].Length() > vp.MaxSource {
                return "compiler input exceeds limit"
            }

            r, e := vp.Compile(bytesFrom(args[1]), string(bytesFrom(args[2])))

            if e != nil {
                return fmt.Sprintf("%s\n%v", r.Output, e)
            }

            out := js.Global().Get("Uint8Array").New(len(r.EXE))

            js.CopyBytesToJS(out, r.EXE)

            return map[string]any{"code": r.Code, "log": r.Output, "exe": out}

        case "font":
            // Font selection affects both guest layout and pixels. Only change it
            // before loading an executable so existing windows retain their metrics.
            if len(args) > 1 {
                if guest != nil {
                    return "cannot change PM fonts during execution"
                }

                if args[1].Length() < 1 || args[1].Length() > pmfont.MaxFontBytes {
                    return "incorrect font selection size"
                }

                if err := pmfont.Install(bytesFrom(args[1])); err != nil {
                    return err.Error()
                }
            }

            return map[string]any{"source": pmfont.Default.Metrics().Source}

        case "explain":
            return diagnostic.Failure(args[1].String(), fmt.Errorf("%s", args[2].String()), args[3].String())

        case "activateFrame":
            if guest != nil && (guest.Busy() || guest.Modal()) && guest.HostFrame() != args[1].Int() {
                return "blocked"
            }

            return guest != nil && guest.ActivateFrame(args[1].Int())

        case "theme":
            if len(args) > 2 {
                guest.SystemLanguage = args[2].String()
            }

            guest.SetControlTheme(args[1].String())

            return view(true)

        case "ownerStyle":
            return ownerStyle(args[1].Int(), args[2].Int())

        case "ownerSnapshot":
            owner := guest.ModalOwner()

            if owner == nil {
                return nil
            }

            active, icon, bitmap := guest.Presentation, paintedIcon, lastBitmap
            preview := lastPreview
            frame, buttons := paintedFrame, paintedButtons

            defer func() {
                guest.Presentation, paintedIcon, lastBitmap = active, icon, bitmap
                lastPreview = preview
                paintedFrame, paintedButtons = frame, buttons
            }()

            //the owner snapshot must not reuse the live toolbar's backing array
            paintedButtons = nil
            guest.Presentation = owner

            return view(true)

        case "snapshot":
            return view(true)

        case "release":
            // A Wasm fault can also prevent uc_close. Drop references first.
            old := guest
            guest, lastBitmap, lastPreview = nil, nil, nil
            preparedKit = nil
            editorLayout = pm.EditorLayout{}

            if old != nil {
                closeCommandWindows(old)
                old.Close()
            }

            return nil

        case "editor":
            return editLayer(args[1])

        case "choiceKey":
            request := args[1]
            view := pm.ChoiceViewport{
                First:   request.Get("first").Int(),
                Visible: request.Get("visible").Int(),
                Total:   request.Get("total").Int(),
            }
            row, first := view.Navigate(request.Get("cursor").Int(), request.Get("key").Int())

            return map[string]any{"row": row, "first": first}

        case "choiceRows":
            if guest == nil || guest.Presentation == nil {
                return nil
            }

            request := args[1]
            rows := pm.ChoiceRows{
                Handle:    request.Get("handle").Int(),
                Width:     request.Get("width").Int(),
                Height:    request.Get("height").Int(),
                First:     request.Get("first").Int(),
                Offset:    request.Get("offset").Int(),
                Highlight: request.Get("highlight").Int(),
                Focused:   request.Get("focused").Bool(),
            }

            if err := guest.PrepareChoice(rows.Handle); err != nil {
                return err.Error()
            }

            layer := guest.ChoiceImage(rows, displayDPI(), &painter)

            if layer == nil {
                return nil
            }

            return uploadPixels(layer, true)

        case "choiceBar":
            if guest == nil {
                return nil
            }

            //arguments after the command name match choiceScroll in file-browser.js
            const (
                firstRowArg = 1 + iota
                visibleRowsArg
                rowCountArg
                heightArg
                actionArg
                xArg
                yArg
                listHandleArg
            )

            viewport := pm.ChoiceViewport{
                First:      args[firstRowArg].Int(),
                Visible:    args[visibleRowsArg].Int(),
                Total:      args[rowCountArg].Int(),
                Height:     args[heightArg].Int(),
                ListHandle: args[listHandleArg].Int(),
            }
            action := args[actionArg].String()
            x, y := args[xArg].Int(), args[yArg].Int()

            layer, first, delay := guest.ChoiceBar(viewport, displayDPI(), action, x, y)

            if layer == nil {
                return nil
            }

            return map[string]any{
                "image": pixels(layer),
                "width": pm.ChoiceBarWidth,
                "first": first,
                "delay": delay,
            }

        case "caption":
            if guest == nil {
                return nil
            }

            batch := paintBatch{dpi: max(96, min(384, args[1].Int())), budget: 4096 * 16}

            text := guest.Title()

            if len(args) > 2 {
                text = args[2].String()
            }

            return batch.strip(pm.CaptionRun(text))

        case "chrome":
            theme, size := args[1].String(), max(12, min(120, args[2].Int()))

            arrowSize := size

            if theme == "ecs" {
                arrowSize = (size * chrome.MenuCell + chrome.ECSCell / 2) / chrome.ECSCell
            }

            art := map[string]any{
                "cascade":     pixels(chrome.MenuArrow(arrowSize, false)),
                "conditional": pixels(chrome.MenuArrow(arrowSize, true)),
            }

            for _, kind := range []string{"min", "max", "restore", "close", chrome.ToolMenu} {
                art[kind] = []any{
                    pixels(chrome.Control(theme, kind, size, false)),
                    pixels(chrome.Control(theme, kind, size, true)),
                }
            }

            return art

        case "members":
            names, err := program.ArchivePrograms(bytesFrom(args[1]))

            if err != nil {
                return err.Error()
            }

            members := make([]any, len(names))

            for i, name := range names {
                members[i] = name
            }

            return members

        case "loadFind":
            search, err := openObjectSearch(args[2])

            if err != nil {
                return err.Error()
            }

            if guest != nil {
                guest.Close()
            }

            guest = search
            lastBitmap, lastPreview = nil, nil

            return startupView()

        case "load", "loadSession":
            independent := args[0].String() == "loadSession"
            selection := args[3]
            member := selection.String()
            stride := loadPair

            var line, directory, example string

            loadInputs := program.ArchiveInputs

            if !independent && selection.Type() == js.TypeObject {
                member = launchOption(selection, "member")
                line = launchOption(selection, "arguments")
                directory = launchOption(selection, "directory")
                example = launchOption(selection, "example")

                if selection.Get("zipFolder").Equal(js.ValueOf(true)) {
                    loadInputs = program.ArchiveFolder
                }
            }

            if independent {
                line, member = member, ""
                stride = sessionStride

                if (len(args) - loadInputStart) % sessionStride != 0 {
                    return "incomplete session input"
                }
            }

            archive := bytesFrom(args[2])

            if !independent && program.IsHelpFile(args[1].String()) {
                reader, err := pm.NewHelpViewerAt(args[1].String(), archive, line)

                if err != nil {
                    return err.Error()
                }

                if guest != nil {
                    guest.Close()
                }

                guest = reader
                lastBitmap, lastPreview = nil, nil

                return startupView()
            }

            name, data := args[1].String(), archive
            inputs := program.Companions{Libraries: program.Libraries{}}

            if !independent {
                name, data, err = program.Decode(name, archive, member)

                if err != nil {
                    return err.Error()
                }

                inputs, err = loadInputs(archive, member)

                if err != nil {
                    return err.Error()
                }
            }

            for i := loadInputStart; i + 1 < len(args); i += stride {
                file := args[i].String()

                if strings.HasSuffix(strings.ToUpper(file), ".DLL") {
                    if err := inputs.Libraries.Add(file, bytesFrom(args[i + 1])); err != nil {
                        return err.Error()
                    }
                } else if !independent && line == "" {
                    first, err := program.ImportPath(directory, file)

                    if err != nil {
                        return err.Error()
                    }

                    line = inputs.DocumentArgument(first)
                }
            }

            //validate the package and its attachments before retiring the current process
            if guest != nil {
                guest.Close()

                guest = nil
            }

            lastBitmap, lastPreview = nil, nil

            if independent {
                //the parent supplied an authorized LX image and virtual path
                guest, err = pm.NewSessionImage(name, data, line, inputs.Libraries)
            } else {
                guest, err = pm.NewWithDirectory(name, data, line, inputs.Libraries, inputs.Directory)
            }

            if err != nil {
                return err.Error()
            }

            readMixer()
            guest.SetSessionPrograms(inputs.SessionImages)

            if err := inputs.ApplyMetadata(guest.Drive); err != nil {
                guest.Close()

                guest = nil

                return err.Error()
            }

            if !independent && strings.EqualFold(args[1].String(), program.PMViewInstaller) {
                if err := program.PMViewFiles(guest.Drive, archive); err != nil {
                    return err.Error()
                }
            }

            if example == "sysbench" {
                guest.Profile = pm.BenchmarkProfile()
                guest.Tools, err = program.SysbenchFiles(guest.Drive, archive)

                if err != nil {
                    return err.Error()
                }
            }

            if err := configureStorage(guest); err != nil {
                guest.Close()

                guest = nil

                return err.Error()
            }

            if example == "bitmap" && len(args) == galleryArgs {
                first, second := bytesFrom(args[galleryFirst]), bytesFrom(args[gallerySecond])
                gallery, e := program.BitmapArray(first, second)

                if e != nil {
                    return e.Error()
                }

                if _, err = guest.Drive.Put("GALLERY.BMP", gallery); err != nil {
                    return err.Error()
                }
            }

            if example == "files" {
                if err := program.FileBrowserExamples(guest.Drive, archive); err != nil {
                    return err.Error()
                }
            }

            if len(args) > loadInputStart {
                for i := loadInputStart; i + 1 < len(args); i += stride {
                    path := args[i].String()

                    if inputs.Libraries[strings.ToUpper(path)] != nil {
                        continue
                    }

                    var status []byte

                    if independent {
                        status = bytesFrom(args[i + sessionStatusOffset])
                    }

                    path, err = program.ImportPath(directory, path)

                    if err != nil {
                        return err.Error()
                    }

                    content := bytesFrom(args[i + 1])

                    if err = guest.Drive.PutSessionFile(path, content, status); err != nil {
                        return err.Error()
                    }
                }
            }

            return startPresentation()

        case "export":
            b, e := guest.Drive.CopyFile(args[1].String())

            if e != nil {
                return e.Error()
            }

            return browserBytes(b)

        case "exportFiles":
            const formatIndex = 2 // Optional boolean after the selection array.

            asZIP := len(args) > formatIndex && args[formatIndex].Truthy()
            name, data, err := exportSelection(guest, args[1], asZIP)

            if err != nil {
                return err.Error()
            }

            return map[string]any{"name": name, "bytes": browserBytes(data)}

        case "trackButton":
            var changed bool

            changed, err = guest.TrackControl(args[1].Int(), args[2].Int())

            if !changed && err == nil {
                return map[string]any{"unchanged": true}
            }

        case "submenu":
            if items, err := guest.TrackSubmenu(args[1].Int(), args[2].Bool()); err != nil {
                return err.Error()
            } else if items != nil {
                return menus(items)
            }

            return nil

        case "toolbarPointer":
            err = guest.ToolbarPointer(args[1].Int(), args[2].String(), args[3].Int(), args[4].Int())

        case "toolbarButton", "toolbarKey":
            if args[0].String() == "toolbarButton" {
                err = guest.ToolbarButton(args[1].Int())
            } else {
                err = guest.ToolbarKey(args[1].Int())
            }

        case "desktopCommand", "desktopToolbarButton", "desktopToolbarKey", "desktopToolbarPointer",
            "desktopPopupClickAt", "desktopPopupKey":
            var starts []*pm.SessionStart

            switch args[0].String() {
                case "desktopCommand":
                    starts, err = guest.SessionStarts(args[1].Int(), nextSessionID, desktopSessionSlots)

                case "desktopPopupClickAt":
                    starts, err = guest.PopupClickStarts(
                        args[1].Int(),
                        args[2].Int(),
                        args[3].Int(),
                        nextSessionID,
                        desktopSessionSlots,
                    )

                case "desktopPopupKey":
                    starts, err = guest.KeyStarts(
                        rune(args[1].Int()),
                        args[2].Int(),
                        args[3].Int(),
                        nextSessionID,
                        desktopSessionSlots,
                    )

                case "desktopToolbarPointer":
                    starts, err = guest.ToolbarPointerStarts(
                        args[1].Int(),
                        args[2].String(),
                        args[3].Int(),
                        args[4].Int(),
                        nextSessionID,
                        desktopSessionSlots,
                    )

                default:
                    pointer := args[0].String() == "desktopToolbarButton"

                    starts, err = guest.ToolbarStarts(args[1].Int(), pointer, nextSessionID, desktopSessionSlots)
            }

            if err != nil {
                return err.Error()
            }

            if len(starts) == 0 {
                //most desktop commands use the same suspended frame path as other input
                break
            }

            return sessionResult(starts)

        case "command":
            if len(args) > 2 {
                path := args[2].String()

                guest.Choose = func() string { return path }
            }

            err = guest.Command(args[1].Int())
            guest.Choose = nil

        case "fileReply":
            err = guest.ReplyFile(args[1].String())

        case "workerWake":
            if guest.WindowedTerminal() {
                return advanceTerminal()
            }

            before := guest.Presentation
            drawing := guest.Drawing
            title := guest.HostTitle()
            changed, err := guest.WakeWorker()

            if err != nil {
                return err.Error()
            }

            if guest.HostTitle() == title && (!changed ||
                guest.VideoPending() && guest.Presentation == before && guest.Drawing == drawing) {
                result := map[string]any{
                    "unchanged":  true,
                    "background": guest.BackgroundReady() || guest.VideoPending(),
                }

                if audio := audioPackets(); len(audio) != 0 {
                    result["audio"] = audio
                }

                result["workerDelay"] = guest.WakeDelay()

                return result
            }

        case "resume":
            if !guest.ActiveTerminal().Busy() {
                return map[string]any{"unchanged": true}
            }

            if guest.WindowedTerminal() {
                return advanceTerminal()
            }

            if guest.AsyncStartup {
                return startupView()
            }

            title := guest.HostTitle()
            frame := guest.FrameHandle()

            err = guest.Run()

            //a worker can close its display while the parent job is still busy
            if err == nil && guest.Busy() && !guest.FramePending() &&
                guest.Drawing == nil && lastBitmap == nil &&
                guest.FrameHandle() == frame && guest.HostTitle() == title {
                return map[string]any{
                    "busy":      true,
                    "unchanged": true,
                    "delay":     guest.ResumeDelay(),
                }
            }

        case "scroll":
            const axisArgument = 3 // Optional horizontal flag following direction and page.

            //older hosts can pass an explicit undefined for a view without child bars
            horizontal := len(args) > axisArgument &&
                args[axisArgument].Type() == js.TypeBoolean && args[axisArgument].Bool()

            err = guest.ScrollAxis(args[1].Bool(), args[2].Bool(), horizontal)

        case "editDone":
            err = guest.FinishEdit(args[1].Int(), args[2].String(), args[3].Bool())

        case "listPan":
            err = guest.PanList(args[1].Int(), args[2].Int())

        case "listRow":
            const modifiers = 4 // PM KC_* flags follow the handle, row and virtual key.

            err = guest.SelectListRow(args[1].Int(), args[2].Int(), args[3].Int(), args[modifiers].Int())

        case "entryKey", "desktopEntryKey":
            const modifiers = 4 // KC_* flags follow the HWND, entry text and PM virtual key.

            var ran bool

            if args[0].String() == "desktopEntryKey" {
                var starts []*pm.SessionStart

                ran, starts, err = guest.EntryKeyStarts(
                    args[1].Int(),
                    args[2].String(),
                    args[3].Int(),
                    args[modifiers].Int(),
                    nextSessionID,
                    desktopSessionSlots,
                )

                if err == nil && len(starts) != 0 {
                    return sessionResult(starts)
                }
            } else {
                ran, err = guest.EntryKey(args[1].Int(), args[2].String(), args[3].Int(), args[modifiers].Int())
            }

            if err != nil && !guest.Stopped() {
                return map[string]any{"warning": err.Error()}
            }

            if err == nil && !ran {
                return map[string]any{"unchanged": true}
            }

        case "focusField":
            var changed bool

            changed, err = guest.FocusField(args[1].Int())

            if err == nil && !changed {
                return map[string]any{"unchanged": true}
            }

        case "entryEdit":
            err = guest.TryEntryEdit(args[1].Int(), readDraft(args[3]), readDraft(args[2]))

            //the PM owner decides whether a complete replacement fits
            if errors.Is(err, pm.ErrEntryOverflow) {
                err = nil
            }

            if err != nil && !guest.Stopped() {
                return map[string]any{"warning": err.Error()}
            }

        case "field":
            const cursorArgument = 4 // Live editors send a cursor after their selection anchor.

            if len(args) > cursorArgument {
                err = guest.SetEditor(args[1].Int(), args[2].String(), args[3].Int(), args[cursorArgument].Int())
            } else {
                err = guest.SetField(args[1].Int(), args[2].String(), args[3].Int())
            }

            if err != nil && !guest.Stopped() {
                return map[string]any{"warning": err.Error()}
            }

        case "toolPlace":
            err = guest.MoveTool(args[1].Int(), args[2].Int(), args[3].Int())

        case "toolPointer":
            const phase = 4 // Follows the HWND and the two client coordinates.

            handle := args[1].Int()
            prior, hidden := guest.PointerHandle(), guest.PointerHidden()

            var changed bool

            changed, err = guest.MoveToolPointer(handle, args[2].Int(), args[3].Int(), args[phase].String() == "leave")

            if err == nil && !changed {
                if prior != guest.PointerHandle() || hidden != guest.PointerHidden() || args[phase].String() == "enter" {
                    return map[string]any{
                        "unchanged":   true,
                        "toolHandle":  handle,
                        "toolCursor":  cursorValue(),
                        "hidePointer": guest.PointerHidden(),
                    }
                }

                return map[string]any{"unchanged": true}
            }

        case "toolPress":
            var changed bool

            changed, err = guest.PressToolControl(args[1].Int(), args[2].Int(), args[3].Int())

            if !changed && err == nil {
                return map[string]any{"unchanged": true}
            }

        case "toolClick":
            err = guest.ClickTool(args[1].Int(), args[2].Int(), args[3].Int())

        case "toolClose":
            err = guest.CloseTool(args[1].Int())

        case "repeatScroll":
            err = guest.RepeatScroll()

        case "beginDrag":
            err = guest.BeginDrag(args[1].Int(), args[2].Int(), args[3].Int())

        case "drag":
            paused := guest.Busy()
            err = guest.DragTo(args[1].Int(), args[2].Int(), args[3].Bool())

            //the original job already scheduled its next resume
            if paused && err == nil {
                return map[string]any{"unchanged": true}
            }

        case "move":
            const phase = 3 // An optional leave follows the two client coordinates.

            var changed bool

            prior := guest.PointerHandle()
            hidden := guest.PointerHidden()

            if len(args) > phase && args[phase].String() == "leave" {
                changed, err = guest.LeavePointer(args[1].Int(), args[2].Int())
            } else {
                changed, err = guest.MovePointer(args[1].Int(), args[2].Int())
            }

            if err == nil && !changed {
                if (guest.InBrowser() || guest.TracksClientPointer()) &&
                    (prior != guest.PointerHandle() || hidden != guest.PointerHidden()) {
                    return map[string]any{
                        "unchanged":   true,
                        "imageCursor": cursorValue(),
                        "hidePointer": guest.PointerHidden(),
                    }
                }

                return map[string]any{"unchanged": true}
            }

        case "context":
            err = guest.ContextAt(args[1].Int(), args[2].Int())

        case "dismissContext":
            err = guest.DismissContext()

        case "popupMove":
            err = guest.PopupMove(args[1].Int(), args[2].Int(), args[3].Int())

        case "pointerTimeout":
            err = guest.PointerTimeout(args[1].Int(), args[2].Int())

        case "popupClickAt":
            err = guest.PopupClickAt(args[1].Int(), args[2].Int(), args[3].Int())

        case "popupContextAt":
            err = guest.PopupContextAt(args[1].Int(), args[2].Int(), args[3].Int())

        case "dismissPopup":
            err = guest.DismissPopup()

        case "popupTimeout":
            err = guest.PopupTimeout(args[1].Int(), args[2].Int())

        case "popupClick":
            err = guest.PopupClick(args[1].Int(), args[2].Int())

        case "popupKey":
            err = guest.PopupKey(args[1].Int())

        case "dialogTab":
            err = guest.TabDialog(args[1].Int(), args[2].Bool())

        case "key":
            err = guest.Key(rune(args[1].Int()), args[2].Int(), args[3].Int())

        case "videoButton":
            err = guest.VideoButton(
                args[1].Int(),
                args[2].Int(),
                args[3].Int(),
                args[4].Int(),
                args[5].Bool(),
            )

        case "keyUp":
            err = guest.KeyUp(rune(args[1].Int()), args[2].Int(), args[3].Int())

        case "releaseKeys":
            err = guest.ReleaseKeys()

        case "press", "click", "doubleClick":
            paused := guest.Busy()

            var flags int

            if len(args) > 3 {
                flags = args[3].Int()
            }

            x, y := args[1].Int(), args[2].Int()

            switch args[0].String() {
                case "press":
                    var changed bool

                    changed, err = guest.PressControl(x, y, flags)

                    if !changed && err == nil {
                        return map[string]any{"unchanged": true}
                    }

                case "doubleClick":
                    err = guest.DoubleClick(x, y, flags)

                default:
                    err = guest.ClickWithModifiers(x, y, flags)
            }

            //the interrupted callback already has a scheduled resume
            if paused && err == nil {
                return map[string]any{"unchanged": true}
            }

        case "address":
            err = guest.EnterAddress(args[1].String())

            if err != nil && !guest.Stopped() {
                return map[string]any{"warning": err.Error()}
            }

        case "resize":
            err = guest.Resize(args[1].Int(), args[2].Int())

        case "mount":
            // Reject the whole selection on errors. Only relative names cross
            // the browser boundary. No host file handles reach the guest.
            rows := args[2]

            if rows.Length() > 128 {
                return "Too many files in the selected folder."
            }

            folder := make(map[string][]byte)
            total := 0

            for i := 0; i < rows.Length(); i++ {
                row := rows.Index(i)
                name, data := row.Index(0).String(), row.Index(1)
                total += data.Length()

                if total > 32 << 20 {
                    return "Folder exceeds the 32 MiB session limit."
                }

                if _, duplicate := folder[name]; duplicate {
                    return "Duplicate path in folder."
                }

                folder[name] = bytesFrom(data)
            }

            letter := args[1].String()

            if e := guest.Mount(letter, folder); e != nil {
                return e.Error()
            }

            return map[string]any{"path": letter + ":\\"}

        case "importZIP":
            root, err := program.ImportZIP(guest.Drive, args[1].String(), bytesFrom(args[2]))

            if err != nil {
                return err.Error()
            }

            return map[string]any{"path": root}

        case "import":
            path, e := guest.Drive.Put(args[1].String(), bytesFrom(args[2]))

            if e != nil {
                return e.Error()
            }

            return map[string]any{"path": path, "selected": guest.SelectImportedFile(path)}

        case "quit":
            if guest.Busy() {
                guest.Close()

                return map[string]any{"code": 0}
            }

            err = guest.Quit()
    }

    if err != nil {
        return err.Error()
    }

    if guest.FramePending() {
        return map[string]any{
            "busy":      true,
            "paused":    true,
            "unchanged": true,
        }
    }

    return view(false)
}

// main holds the Wasm module open while DOM events drive the machine.
func main() {
    js.Global().Set("pmAction", js.FuncOf(action))

    select {}
}
