'use strict';

// Bound the number of companion files supplied to a single program launch.
const guestInputLimit = 32;

const sessionMode = window.frameElement?.pmMode || location.hash;
const ideFrame = sessionMode === '#vp' && parent !== window;
const desktop = (sessionMode === '#desktop' && parent !== window) || ideFrame;

const terminalFrame = ideFrame || (desktop && frameElement.installedTerminal);

let terminalWindow;
let lastCaption;
let pendingStyle = false;
let displaySize = '0x0';
let toolbarWidth = 0;
let alarmAudio;

// All guest frames on this desktop exchange only virtual output controls.
const playback = new PMPlayback();

globalThis.pmMixer = desktop ? (parent.pmMixer ??= {}) : {};

/** A background player's permission dialog alone decides whether to start it. */
function enableOnGesture() {
    if (!guest?.audioOnly) {
        playback.enable();
    }
}

document.addEventListener('pointerdown', enableOnGesture, true);
document.addEventListener('keydown', enableOnGesture, true);

/**
 * Plays a brief PM alarm when the browser has enabled audio for this frame.
 * A suspended audio context stays silent. Volume and mute remain host settings.
 * @param {number} type OS/2 alarm type requested by WinAlarm.
 */
function playAlarm(type) {
    if (!window.AudioContext || document.hidden || !navigator.userActivation?.hasBeenActive) {
        return;
    }

    try {
        alarmAudio ??= new AudioContext();
    } catch {
        return;
    }

    if (alarmAudio.state !== 'running') {
        return;
    }

    const now = alarmAudio.currentTime;
    const oscillator = alarmAudio.createOscillator();
    const volume = alarmAudio.createGain();

    oscillator.frequency.value = [660, 880, 440][type] ?? 660;

    volume.gain.setValueAtTime(0.04, now);
    volume.gain.exponentialRampToValueAtTime(0.0001, now + 0.12);
    oscillator.connect(volume).connect(alarmAudio.destination);
    oscillator.start(now);
    oscillator.stop(now + 0.12);
}

/**
 * Sends a session event to its owning desktop frame.
 * @param {string} type Desktop command.
 * @param {object} [details] Command-specific data.
 */
function notifyDesktop(type, details = {}) {
    if (desktop) {
        pmPost(parent, { type, ...details });
    }
}

/**
 * Finds a session element by its ID.
 */
const el = (id) => document.getElementById(id);
const touchKeyboard = new PMKeyboard(document.body, el(terminalFrame ? 'vio' : 'filePane'));
const frame = el('frame'),
    client = el('client'),
    bitmap = el('bitmap');
const words = {
    '~Save': '~Speichern',
    'S~ave as...': 'Speichern ~unter...',
    '~File': '~Datei',
    '~New': '~Neu',
    '~Open...': 'Ö~ffnen...',
    '~Quit': '~Beenden',
    '~Bitmap': '~Bitmap',
    '~Stretch': '~Strecken',
    '~Next': '~Weiter',
    '~Previous': '~Zurück',
    '~Help': '~Hilfe',
    '~About': '~Info',
};
/**
 * Chooses English or German text for the active language.
 */
const local = (en, de) => (el('language').value === 'de' ? de : en);
/**
 * Returns the menu caption for a toolbar command without its mnemonic marker.
 */
const label = (text) => {
    const [name] = text.split(menuSeparator);

    return (translateMenu ? words[name] : name).replace('~', '');
};

// Each suspended PM frame owns its zoom state and any uncommitted editor text.
const suspendedFrames = new Map();

// A PM entry key can yield inside its owner before the next complete frame.
let pendingEntry = null;

let hasDemo = false,
    cpuModule,
    session = 0;
let guest,
    menu,
    currentSize = '',
    graphical = false,
    workerTimer,
    drag,
    titleTarget,
    running = false;
let menuSignature = '',
    resizeFrame = 0,
    pendingResize = false;

// A guest size request crosses the iframe boundary asynchronously. Only the
// reply to the most recent fit can authorize another host measurement.
let fitSequence = 0,
    pendingFit,
    presentAfterFit = false;

/**
 * Shows an application error without discarding the session.
 */
function message(title, body) {
    el('subject').textContent = title;
    el('body').textContent = body;

    el('message').showModal();
    notifyDesktop('present');

    if (desktop && !guest) {
        el('message').onclose = () => notifyDesktop('close');
    }
}

/**
 * Copies an RGBA raster into the backing store of a canvas.
 */
function paint(canvas, pixels) {
    if (canvas.width !== pixels.width) {
        canvas.width = pixels.width;
    }

    if (canvas.height !== pixels.height) {
        canvas.height = pixels.height;
    }

    canvas
        .getContext('2d')
        .putImageData(new ImageData(pixels.data, pixels.width, pixels.height), 0, 0);
}

/**
 * Refreshes the active guest's status text.
 */
function status() {
    const text = local(guest.notice, guest.noticeDE);

    el('notice').textContent = text;
    el('notice').hidden = !text;
}

/**
 * Confirms an emergency stop without routing the request through guest code.
 * Esc and the default button leave the application running.
 */
function confirmSessionEnd() {
    const dialog = el('endSession');

    el('liveEndWarning').hidden = !desktop || !frameElement.engine?.live;
    dialog.returnValue = 'cancel';
    dialog.onclose = finishSessionEnd;

    dialog.showModal();
}

/**
 * Releases only the current guest's frames. A forced end never commits the
 * installed system's incomplete drive to browser storage.
 */
function finishSessionEnd() {
    if (el('endSession').returnValue !== 'end') {
        return;
    }

    if (terminalWindow) {
        terminalWindow.close();

        return;
    }

    endSession(true);
}

// Release a failed CPU before offering another launch. Hide stale guest pixels
// and menus so an error can never look like a successful but empty window.
/**
 * Releases the current guest and clears its presentation state.
 * @param {boolean} force Discard all windows of this session without saving.
 */
function endSession(force = false) {
    playback.stop();
    suspendedFrames.clear();
    discardInput();
    notifyDesktop(force ? 'endSession' : 'close');
    renderPopup(null);
    dismiss(false);
    clearTimeout(workerTimer);

    pendingStyle = false;
    pendingEntry = null;
    running = false;
    guest = null;

    if (!desktop) {
        pmAction('release');
    }

    frame.hidden = true;
    el('restore').hidden = true;
    el('empty').hidden = false;
    el('empty').textContent = hasDemo
        ? local('Open a program or choose a sample.', 'Programm öffnen oder Beispiel wählen.')
        : local('Open an OS/2 EXE or ZIP.', 'OS/2-EXE oder ZIP öffnen.');
    el('state').textContent = 'WebAssembly';
}

// A Wasm trap may leave the x86 engine unusable even for a new guest.
// Replace its entire linear memory before accepting another program.
/**
 * Reports a runtime failure with the guest's last available diagnostics.
 */
async function failed(reason) {
    const report = pmAction('explain', programName, String(reason), el('language').value);

    if (desktop) {
        notifyDesktop('error', { message: report });

        return;
    }

    endSession();

    el('launch').disabled = el('fileDemo').disabled = el('demo').disabled = true;

    try {
        globalThis.pmCPU = await createCPU();
    } catch (error) {
        message(
            'PM Anywhere',
            report + '\\n' + String(error) + '\\n' + local('Reload this page.', 'Seite neu laden.'),
        );

        return;
    }

    el('launch').disabled = el('fileDemo').disabled = el('demo').disabled = false;

    message(
        local('Application stopped', 'Programm angehalten'),
        report + '\n\n' + el('empty').textContent,
    );
}

/**
 * Reconciles toolbar controls with the guest command state.
 */
function toolbar(first) {
    const bar = el('toolbar');

    if (first) {
        bar.replaceChildren();
    }

    const live = new Set(guest.buttons.map((b) => 'control' + b.handle));

    for (const b of bar.querySelectorAll('.pmToolbarButton')) {
        if (!live.has(b.id)) {
            b.remove();
        }
    }

    bar.style.height = guest.toolbarHeight + 'px';

    const minimum = guest.toolbarMinimum;

    if (minimum !== toolbarWidth) {
        toolbarWidth = minimum;

        if (desktop) {
            notifyDesktop('toolbar', { width: minimum });
        } else if (minimum) {
            frame.style.setProperty('--toolbar-width', minimum + 'px');
        } else {
            frame.style.removeProperty('--toolbar-width');
        }
    }

    for (const tool of guest.buttons) {
        let b = el('control' + tool.handle);

        if (!b) {
            b = document.createElement('button');
            b.id = 'control' + tool.handle;
            b.className = 'pmToolbarButton';

            bindToolbarButton(b, tool.handle);
            bar.append(b);
        }

        if (tool.icon) {
            const icon = b.querySelector('canvas') || document.createElement('canvas');

            paint(icon, tool.icon);
            b.replaceChildren(icon);
        }

        // Coordinates are relative to the lower-left corner of the PM toolbar.
        Object.assign(b.style, {
            left: tool.x + 'px',
            bottom: tool.y + 'px',
            width: tool.width + 'px',
            height: tool.height + 'px',
            clipPath: controlClip(tool.clips),
        });

        const text = guest.menus
            .flatMap((m) => m.children)
            .find((item) => item.id === tool.id)?.label;

        b.setAttribute(
            'aria-label',
            tool.label || (text ? label(text) : local('Button ', 'Schaltfläche ') + tool.id),
        );

        // Keep a fully covered control attached for its captured release.
        const skipFocus = -1;
        const normalFocus = 0;

        b.tabIndex = tool.clips?.length === 0 ? skipFocus : normalFocus;
        b.disabled = tool.disabled;
    }

    renderStrip(bar, guest.strip);
}

/**
 * Fits a temporary guest display without resizing its suspended owner.
 * Keep source pixels at their original size whenever the workspace permits.
 */
function fitWorkerDisplay() {
    if (!desktop) {
        return;
    }

    const width = guest.workerDisplay ? guest.rect[2] + frame.offsetWidth - client.clientWidth : 0;
    const height = guest.workerDisplay
        ? guest.rect[3] + frame.offsetHeight - client.clientHeight
        : 0;
    const size = width + 'x' + height;

    if (displaySize !== size) {
        displaySize = size;

        notifyDesktop('display', { width, height });
    }
}

// Retain the uploaded source. The browser compositor can scale it on the GPU
// without another round trip through either Wasm module.
/**
 * Maps the guest bitmap into the current client after a paint or resize.
 */
function positionBitmap() {
    const [x, y, w, h] = guest.rect;
    const fit = guest.busy ? Math.min(1, client.clientWidth / w, client.clientHeight / h) : 1;
    const scaleX = (fit * w) / bitmap.width;
    const scaleY = (fit * h) / bitmap.height;

    bitmap.style.transform = `translate(${x}px,${y}px) scale(${scaleX},${scaleY})`;
}

// The guest owns the size of an unframed top-level window. Keep its
// client in desktop coordinates and let owned popups extend beyond it.
let desktopSizeKey = '';

/**
 * Anchors one side in the unused logical space, measured in whole PM pels.
 * @param {number} fraction Position between the near and far desktop edges.
 * @param {number} size Guest extent on this axis.
 * @returns {string} CSS position that follows workspace resizes.
 */
function desktopOffset(fraction, size) {
    return `round(nearest, (100% - ${size}px) * ${fraction}, 1px)`;
}

/**
 * Leaves other tasks clickable through the transparent parts of a desktop
 * session. An open popup needs the whole workspace for outside clicks.
 * @param {object} [placement] Top-left anchor and guest client extent.
 * @returns {boolean} Whether the host must recompute its available area.
 */
function placeDesktopClient(placement) {
    const size = placement ? placement.width + 'x' + placement.height : '';
    const changed = desktopSizeKey !== size;

    desktopSizeKey = size;

    if (placement) {
        const { width, height, left, top, visible } = placement;
        const x = desktopOffset(left, width);
        const y = desktopOffset(top, height);

        frame.style.setProperty('--desktop-left', x);
        frame.style.setProperty('--desktop-top', y);
        frame.style.setProperty('--desktop-width', width + 'px');
        frame.style.setProperty('--desktop-height', height + 'px');

        if (desktop) {
            const tracking = guest.context || (guest.canvas ?? guest.browser)?.popup;
            const right = `calc(100% - ${x} - ${width}px)`;
            const bottom = `calc(100% - ${y} - ${height}px)`;

            frameElement.style.clipPath = tracking ? '' : `inset(${y} ${right} ${bottom} ${x})`;
        }

        frame.classList.toggle('desktopHidden', !visible);
    } else if (changed) {
        frame.classList.remove('desktopHidden');

        if (desktop) {
            frameElement.style.removeProperty('clip-path');
        }
    }

    frame.classList.toggle('desktopClient', !!placement);

    return changed;
}

/**
 * Applies the latest guest snapshot to the active frame.
 * @param {boolean} first Whether to rebuild frame-dependent controls.
 * @param {boolean} [restoring] Whether the desktop is restoring saved owner bounds.
 * @param {Set<string>|false} [keepFields] Unchanged controls during a repaint.
 */
function render(first, restoring = false, keepFields = false) {
    drawTitle();

    if (desktop && lastCaption !== guest.title) {
        lastCaption = guest.title;

        notifyDesktop('title', { title: guest.title || programName });
    }

    el('state').textContent = 'WebAssembly · ' + guest.calls + ' API calls';

    if (guest.code < 0 && (guest.canvas || guest.rect || guest.browser)) {
        graphical = true;
    }

    if (guest.code >= 0 && (!guest.output || (guest.code === 0 && graphical))) {
        endSession();

        return;
    }

    if ('icon' in guest) {
        el('appIcon').hidden = !guest.icon;

        if (guest.icon) {
            paint(el('appIcon'), guest.icon);
        }
    }

    if (first) {
        drawCaption();
    }

    const placement = guest.placement;
    const moved = placeDesktopClient(placement);
    const fixed = !!(guest.canvas ?? guest.browser)?.dialog;
    const screen = !!guest.fullScreen;
    const bar = guest.browser?.scroll;
    const verticalBar = !!guest.canvas?.scrollWidth || (bar?.width > 0 && bar.height > bar.width);

    if (
        frame.classList.contains('fixedDialog') !== fixed ||
        frame.classList.contains('guestScreen') !== screen ||
        frame.classList.contains('verticalBar') !== verticalBar ||
        moved
    ) {
        notifyDesktop('bounds', { fixed, screen, verticalBar, placement });
    }

    frame.classList.toggle('fixedDialog', fixed);
    frame.classList.toggle('guestScreen', screen);
    frame.classList.toggle('verticalBar', verticalBar);
    frame.classList.toggle('hidePointer', !!guest.hidePointer);

    menus();
    toolbar(first);
    renderClient(first, restoring, keepFields);
    renderTool(guest.tool);

    if (guest.context && guest.context.handle !== menu?.context) {
        popup(el('filePane'), guest.context.items, guest.context);
    }

    if (guest.pixels) {
        paint(bitmap, guest.pixels);
    }

    bitmap.hidden = !guest.rect;

    fitWorkerDisplay();

    if (guest.clientRequest && !fixed && !screen) {
        fitDialog(frame, guest.clientRequest, false);

        delete guest.clientRequest;
    }

    if (guest.framePosition) {
        notifyDesktop('framePosition', guest.framePosition);

        delete guest.framePosition;
    }

    if (guest.rect) {
        positionBitmap();
    }

    el('console').hidden = !guest.output || !!guest.canvas || !!guest.rect || guest.busy;
    el('console').textContent = guest.output;

    status();

    if (Number.isInteger(guest.alarm)) {
        playAlarm(guest.alarm);

        delete guest.alarm;
    }

    for (const d of guest.dialogs) {
        message(d.title, d.text);
    }
}

// The first window owns the Go and CPU modules. Other PM frames select
// their window tree synchronously in that same process for each operation.
/**
 * Connects this frame to the shared engine for a guest process.
 */
function connectEngine(engine) {
    if (!engine.invoke) {
        const raw = engine.command ? (...args) => engine.command.invoke(args) : globalThis.pmAction;

        //typed arrays passed to Go must belong to the original Wasm realm
        if (engine.live && !engine.live.raw) {
            /** Copies foreign arguments only when entering the owning frame. */
            engine.live.raw = (args) =>
                raw(...(args instanceof Array ? args : structuredClone(args)));
        }

        /** Dispatches into this process with its own render caches and queue. */
        const invoke = engine.live ? (...args) => engine.live.invoke(engine, args) : raw;

        /**
         * Selects the requested guest frame before forwarding an engine call.
         */
        engine.invoke = (id, args) => {
            // A suspended callback can create a new frame. Resume its current stack
            // before selecting the previous desktop window for another action.
            if (
                id &&
                !['chrome', 'caption', 'menuCaptions', 'resume', 'explain'].includes(args[0])
            ) {
                const state = invoke('activateFrame', id);

                if (state === 'blocked') {
                    return { unchanged: true, blocked: true };
                }

                if (!state) {
                    return { closed: true };
                }
            }

            const localArgs = args instanceof Array ? args : structuredClone(args);

            return invoke(...localArgs);
        };
    }

    globalThis.pmAction = (...args) => engine.invoke(frameElement.handle, args);
}

/**
 * Routes a guest window change to its desktop frame.
 */
function reconcileFrame(result) {
    if (result.closed) {
        endSession();

        return null;
    }

    const id = frameElement.handle;

    // Selecting a sibling to recover its snapshot would switch the presentation
    // underneath a pending PM callback. Reconcile at the next input boundary.
    if (result.busy) {
        return result;
    }

    if (!id || id === result.frameID) {
        frameElement.handle = result.frameID;

        return result;
    }

    // A changed handle means either WinCreateStdWindow or WM_DESTROY.
    const restored = pmAction('snapshot');

    if (restored.closed || restored.blocked) {
        // A completed call can replace a splash or enter a modal loop on a
        // different owner. A blocked activation contains no paint data.
        const siblings = frameElement.engine.frames;

        if (result.frameID && ![...siblings].some((frame) => frame.handle === result.frameID)) {
            frameElement.handle = result.frameID;

            return result;
        }

        if (restored.blocked) {
            notifyDesktop('frame', { handle: result.frameID, refresh: true });
        } else {
            endSession();
        }

        return null;
    }

    notifyDesktop('frame', { handle: result.frameID });

    return restored;
}

// freezeOwner retains the last PM frame while its input queue is suspended.
// A shadow root isolates the inactive controls from the live dialog IDs.
/**
 * Keeps a noninteractive copy of the owner visible behind a modal dialog.
 */
function freezeOwner() {
    const host = parent.document.createElement('div');
    const surface = parent.document.createElement('div');
    const shadow = host.attachShadow({ mode: 'open' });
    const sheet = document.querySelector('link[rel="stylesheet"]').cloneNode();
    const copy = frame.cloneNode(true);
    const originals = frame.querySelectorAll('canvas');

    sheet.href = new URL(sheet.getAttribute('href'), document.baseURI).href;
    host.className = frameElement.parentElement.className + ' ownerView';

    if (guest.placement) {
        host.dataset.clientWidth = String(guest.placement.width);
        host.dataset.clientHeight = String(guest.placement.height);
    }

    host.classList.toggle('fixedDialog', frame.classList.contains('fixedDialog'));

    host.style.cssText = frameElement.parentElement.style.cssText;
    host.inert = true;

    //scale the same outer surface as the live iframe, outside the PM frame's size limits
    surface.setAttribute('part', 'surface');

    surface.style.position = 'absolute';
    surface.style.inset = '0';

    copy.style.width = '100%';
    copy.style.height = '100%';
    copy.style.inset = '0';
    copy.style.resize = 'none';

    for (const [i, canvas] of copy.querySelectorAll('canvas').entries()) {
        if (canvas.width && canvas.height) {
            canvas.getContext('2d').drawImage(originals[i], 0, 0);
        }
    }

    const selects = frame.querySelectorAll('select');

    for (const [i, select] of copy.querySelectorAll('select').entries()) {
        if (select.multiple) {
            for (const option of select.options) {
                option.selected = selects[i].options[option.index].selected;
            }
        } else {
            select.selectedIndex = selects[i].selectedIndex;
        }
    }

    surface.append(copy);
    shadow.append(sheet, surface);

    return host;
}

/**
 * Captures the immediate owner before a nested PM loop replaces its client.
 * Desktop messages arrive asynchronously, so each depth keeps its own image.
 * @param {number} depth Number of active modal loops in this task.
 * @param {object|null} editor Uncommitted state of a focused guest field.
 */
function suspendOwner(depth, editor) {
    if (!desktop || frame.hidden) {
        return;
    }

    const owner = pmAction('ownerSnapshot');

    if (owner && typeof owner !== 'string') {
        // A fixed owner can open a dialog before its first layout reaches the desktop.
        const canvas = owner.canvas;
        const fit =
            canvas?.dialog &&
            (client.clientWidth !== canvas.width || client.clientHeight !== canvas.height);

        guest = owner;

        render(fit);
    }

    if (guest) {
        restoreEditor(editor, false);
        frameElement.ownerViews.set(depth, freezeOwner());
    }
}

/**
 * Repaints the disabled owner's bitmap without replacing the live dialog.
 * @param {object} result Guest view containing a new background image.
 */
function updatePreview(result) {
    const view = frameElement.ownerViews.get(result.modalDepth);
    const canvas = view?.shadowRoot.getElementById('bitmap');

    if (!canvas) {
        return;
    }

    const [x, y, width, height] = result.previewRect;
    const scaleX = width / result.preview.width;
    const scaleY = height / result.preview.height;

    paint(canvas, result.preview);

    canvas.hidden = false;
    canvas.style.transform = `translate(${x}px,${y}px) scale(${scaleX},${scaleY})`;
}

// A message yields to rendering and input without accumulating the nested
// timer delay on each CPU slice. Ignore outstanding work from a closed session.
const jobs = new MessageChannel();
const background = new MessageChannel();

let queuedSession;

/** Queues one idle CPU turn per guest, even if input arrives before it runs. */
function scheduleWorker() {
    if (queuedSession !== session) {
        queuedSession = session;

        background.port2.postMessage(session);
    }
}

/**
 * Keeps the latest frame interactive until its runnable workers finish.
 * @param {MessageEvent} event Session ID associated with the pending CPU turn.
 */
function runBackground({ data }) {
    if (data === queuedSession) {
        queuedSession = undefined;

        if (guest?.background) {
            wakeWorker(data);
        }
    }
}

background.port1.onmessage = runBackground;
jobs.port1.onmessage = (event) => {
    if (event.data === session && running && guest?.busy) {
        send('resume');
    }
};

/**
 * Wakes the next sleeping guest worker without locking normal input.
 * A stale timer must never run a different program or a paused job.
 */
function wakeWorker(current) {
    if (session === current && running && !guest?.busy && !guest?.fileRequest) {
        send('workerWake');
    }
}

/**
 * Schedules the next file playback turn after audio is enabled. The guest
 * owns only a PM object window, so leave its desktop task in the background.
 * @param {object} result Audio packets and delay from one guest turn.
 */
function playBackground(result) {
    const first = !guest?.audioOnly;

    guest = result;
    running = true;

    clearTimeout(workerTimer);

    /** Submit the first packet only after the browser allows playback. */
    function deliver() {
        if (guest !== result) {
            return;
        }

        if (first) {
            frame.hidden = true;

            notifyDesktop('audioOnly');
        }

        if (result.audio) {
            playback.play(result.audio);

            delete result.audio;
        }

        if (result.workerDelay > 0) {
            workerTimer = setTimeout(wakeWorker, result.workerDelay, session);
        } else {
            endSession();
        }
    }

    if (!first) {
        deliver();

        return;
    }

    playback.requested = true;

    playback.enable();

    const context = playback.context;

    if (!context) {
        return failed(local('Audio is unavailable.', 'Audio ist nicht verfügbar.'));
    }

    if (context.state === 'running') {
        deliver();

        return;
    }

    const prompt = el('message');
    const accept = prompt.querySelector('.pmBody button');
    const label = accept.textContent;

    let asked = false;
    let waiting = false;
    let finished = false;

    /** Release the permission dialog before reusing it for another session. */
    function finish() {
        finished = true;

        context.removeEventListener('statechange', resume);

        prompt.onclose = null;
        prompt.onsubmit = null;
        accept.textContent = label;

        if (prompt.open) {
            prompt.close();
        }
    }

    /** A gesture can resume a suspended context without losing the first note. */
    function resume() {
        if (
            finished ||
            context.state !== 'running' ||
            guest !== result ||
            (asked && !prompt.open)
        ) {
            return;
        }

        finish();
        deliver();
    }

    /** Closing the dialog or pressing Escape abandons the pending player. */
    function cancel() {
        finish();

        if (guest === result) {
            endSession();
        }
    }

    /**
     * Keep the dialog available until playback really starts. The browser can
     * leave resume() pending indefinitely when there is no output device.
     * @param {SubmitEvent} event OK or the caption's close button.
     */
    function submit(event) {
        if (waiting || event.submitter?.value === 'cancel') {
            return;
        }

        event.preventDefault();

        waiting = true;
        accept.textContent = local('Cancel', 'Abbrechen');
        el('body').textContent = local('Waiting for audio output.', 'Warte auf Audioausgabe.');

        context.resume().then(resume, (error) => {
            if (!finished && prompt.open && guest === result) {
                finish();
                failed(error);
            }
        });
    }

    /** Ask only if automatic playback is still suspended on the next frame. */
    function requestPlayback() {
        if (finished || guest !== result || context.state === 'running') {
            return;
        }

        asked = true;
        prompt.returnValue = '';

        message(programName, local('Press OK to play audio.', 'Mit OK die Wiedergabe starten.'));

        prompt.onsubmit = submit;
        prompt.onclose = cancel;
    }

    context.addEventListener('statechange', resume);

    //allow an automatically starting AudioContext to enter the running state
    requestAnimationFrame(requestPlayback);
}

/**
 * Transfers PM focus only when the requested control has a live DOM field.
 * A painted client has no editor to focus.
 */
function focusRequestedField() {
    const client = guest?.canvas ?? guest?.browser;
    const view = [client, guest?.strip].find((surface) =>
        surface?.fields?.some((field) => field.handle === surface.focus),
    );

    if (view) {
        focusClientControl(view);
    }
}

/**
 * Dispatches an input or command to the current guest session.
 */
function send(...args) {
    //an object window takes no input or resize events while waiting for sound permission
    if (
        guest?.audioOnly &&
        !['workerWake', 'quit', 'load', 'loadSession', 'loadFind'].includes(args[0])
    ) {
        return;
    }

    if (guest?.fileRequest && !['fileReply', 'quit', 'load'].includes(args[0])) {
        return;
    }

    if (guest?.busy && !['resume', 'quit', 'load'].includes(args[0])) {
        if (deferInput(args)) {
            return;
        }

        //retain releases and lost capture without reentering the suspended CPU
        const release =
            args[0] === 'click' ||
            args[0] === 'doubleClick' ||
            (args[0] === 'press' && (args[1] < 0 || args[2] < 0)) ||
            (args[0] === 'drag' && args[3]) ||
            (args[0] === 'videoButton' && !args[5]) ||
            args[0] === 'keyUp' ||
            args[0] === 'releaseKeys';

        if (!release) {
            return;
        }
    }

    let result;

    try {
        result =
            desktop && args[0] === 'entryKey'
                ? pmAction('desktopEntryKey', ...args.slice(1))
                : pmAction(...args);
    } catch (err) {
        return failed(err);
    }

    if (typeof result === 'string') {
        return failed(result);
    }

    if (result.audioOnly) {
        return playBackground(result);
    }

    if (guest?.audioOnly && result.code >= 0) {
        const current = guest;

        /** Ends only the original session after the device clock catches up with its callback. */
        function finishPlayback() {
            if (guest === current) {
                endSession();
            }
        }

        //the device clock can run a few samples behind the guest callback
        playback.drain().then(finishPlayback);

        return;
    }

    if (result.audio) {
        playback.play(result.audio);

        delete result.audio;
    }

    if (result.busy) {
        const current = session;

        if (globalThis.pmActivePool?.pending) {
            globalThis.pmActivePool.whenReady(() => jobs.port2.postMessage(current));
        } else if (result.delay > 0) {
            setTimeout(() => jobs.port2.postMessage(current), result.delay);
        } else {
            jobs.port2.postMessage(current);
        }
    }

    if (result.starting) {
        const first = !guest?.starting;

        guest = result;
        running = true;

        if (first) {
            drawCaption();
        }

        return;
    }

    if (pendingResize && !result.busy && !result.starting && !result.fileRequest) {
        scheduleSize();
    }

    const entry = ['entryKey', 'field', 'entryEdit'].includes(args[0])
        ? {
              source: document.activeElement,
              handle: args[1],
              text: args[0] === 'entryEdit' ? args[2].text : args[2],
              edit: args[0] === 'entryEdit',
          }
        : args[0] === 'resume'
          ? pendingEntry
          : null;

    if (result.paused) {
        //a synchronous callback still owns the guest frame
        guest.busy = true;

        if (entry) {
            pendingEntry = entry;
        }

        return;
    }

    pendingEntry = null;

    if (result.unchanged) {
        if (result.background) {
            guest.background = true;

            scheduleWorker();
        } else if (result.workerDelay !== undefined) {
            clearTimeout(workerTimer);

            if (result.workerDelay > 0) {
                workerTimer = setTimeout(wakeWorker, result.workerDelay, session);
            }
        }

        if (result.toolCursor !== undefined && guest?.tool?.handle === result.toolHandle) {
            guest.tool.cursor = result.toolCursor;
            guest.hidePointer = result.hidePointer;

            frame.classList.toggle('hidePointer', guest.hidePointer);
            updateToolCursor(guest.tool);
        }

        if (result.imageCursor !== undefined && (guest?.canvas || guest?.browser)) {
            if (guest.browser) {
                guest.browser.cursor = result.imageCursor;
            } else {
                guest.canvas.imageCursor = result.imageCursor;
            }

            guest.hidePointer = result.hidePointer;

            frame.classList.toggle('hidePointer', guest.hidePointer);
            updateImageCursor();
        }

        resumeInput();

        return;
    }

    if (result.warning) {
        return message('PM Anywhere', result.warning);
    }

    if (desktop && result.newSession) {
        notifyDesktop('newSession', { start: result.newSession });

        delete result.newSession;
    }

    if (desktop && (result.closed || result.frameID)) {
        result = reconcileFrame(result);

        if (!result) {
            return;
        }
    }

    const opened = guest?.starting && args[0] === 'resume';
    const previousDepth = guest?.modalDepth || 0;
    const depth = result.modalDepth || 0;
    const transition =
        previousDepth !== depth ||
        guest?.dialogID !== result.dialogID ||
        guest?.frameID !== result.frameID;

    if (transition) {
        touchKeyboard.toggle(false);

        const ownerSize = currentSize;

        currentSize = '';
        drag = null;
        titleTarget = null;

        if (depth > previousDepth) {
            const editor = suspendEditor();
            const full = frame.classList.contains('full');

            suspendedFrames.set(previousDepth, { editor, full, ownerSize });
            suspendOwner(depth, editor);

            //a new dialog has its own title bar, even over a maximized owner
            if (desktop) {
                frame.classList.remove('full');
            }
        } else if (desktop && depth < previousDepth) {
            const owner = suspendedFrames.get(depth);

            currentSize = owner?.ownerSize || '';

            frame.classList.toggle('full', !!owner?.full);
        }

        if (depth !== previousDepth) {
            notifyDesktop('modal', { depth });
        }
    } else if (desktop && result.preview) {
        updatePreview(result);
    }

    //a hover or thumbnail repaint must not blur a draft or close an expanded list
    const hover =
        ['desktopToolbarPointer', 'toolbarPointer'].includes(args[0]) &&
        ['enter', 'leave'].includes(args[2]);
    const passive =
        hover ||
        ['focusField', 'move', 'toolPointer', 'toolPlace', 'workerWake', 'resume'].includes(
            args[0],
        );
    const active = document.activeElement;
    const entrySource =
        !transition &&
        active === entry?.source &&
        (active instanceof HTMLInputElement || active instanceof HTMLTextAreaElement) &&
        active.dataset.handle === String(entry.handle);
    const target = editorTarget(active);
    const priorFocus = (guest?.canvas ?? guest?.browser ?? guest?.strip)?.focus;
    const focused = (result.canvas ?? result.browser ?? result.strip)?.focus;
    const keepFields =
        !transition &&
        (args[0] === 'field' ||
            entrySource ||
            (target && (passive || focused === Number(target.handle)))) &&
        retainedFields(
            (guest?.canvas ?? guest?.browser)?.fields,
            (result.canvas ?? result.browser)?.fields,
        );

    if (
        entrySource &&
        !active.closest('#toolbar') &&
        (!keepFields || !keepFields.has(String(entry.handle)))
    ) {
        //a replaced node must not send the committed draft a second time
        active.onblur = null;
    }

    guest = result;
    running = result.code < 0;

    if (transition || guest.fileRequest || !running) {
        if (menu?.layers.at(-1)?.pending) {
            dismiss(false);
        }

        discardInput();
    }

    clearTimeout(workerTimer);

    if (running && guest.background) {
        scheduleWorker();
    } else if (running && guest.workerDelay > 0) {
        workerTimer = setTimeout(wakeWorker, guest.workerDelay, session);
    }

    if (guest.fileRequest) {
        return showFilePicker(guest.fileRequest === 'save');
    }

    try {
        const client = guest.canvas ?? guest.browser;

        if (args[0] === 'popupMove' && client?.popup) {
            renderPopup(client.popup, client);
        } else if (args[0] === 'move' && guest.browser && !transition) {
            toolbar(false);
            renderFileBrowser(keepFields);
        } else {
            render(
                opened ||
                    transition ||
                    ['load', 'loadSession', 'loadFind', 'snapshot', 'theme'].includes(args[0]),
                desktop && (depth < previousDepth || (args[0] === 'theme' && !transition)),
                keepFields,
            );

            //the owner can leave the selection in place, move it to
            //another entry or transfer focus to a painted control
            if (entrySource && running && client && !client.popup) {
                focusClientControl(client);

                const next = document.activeElement;

                if (
                    !entry.edit &&
                    client.focus === entry.handle &&
                    next !== active &&
                    (next instanceof HTMLInputElement || next instanceof HTMLTextAreaElement) &&
                    next.value === entry.text &&
                    next.dataset.selectSerial === active.dataset.selectSerial
                ) {
                    //preserve further typing during a suspended edit only
                    //when the guest accepted the submitted text unchanged
                    next.value = active.value;

                    next.setSelectionRange(
                        active.selectionStart,
                        active.selectionEnd,
                        active.selectionDirection,
                    );
                }
            }

            // A PM focus change can come from WM_INITDLG or any guest callback.
            // Keep a live input during passive updates and after IME composition.
            const replaced = target && !active.isConnected && Number(target.handle) === focused;

            if (
                (transition || priorFocus !== focused || replaced) &&
                depth >= previousDepth &&
                running &&
                !client?.popup &&
                !menu &&
                !document.querySelector('dialog[open]') &&
                !document.body.classList.contains('inactive')
            ) {
                focusRequestedField();
            }

            if (depth < previousDepth) {
                const editor = suspendedFrames.get(depth)?.editor;

                for (let level = depth; level < previousDepth; level++) {
                    suspendedFrames.delete(level);
                }

                restoreEditor(editor, true);
            }
        }

        if (args[0] === 'theme') {
            restyleOwners(el('stylePicker').value);
        }

        if (opened) {
            finishLoad();
        } else if (pendingStyle && !guest?.busy && !guest?.fileRequest) {
            applyWindowStyle();
        }

        resumeInput();
    } catch (err) {
        return failed(err);
    }
}

/**
 * Starts an LX executable with private copies of its input files.
 */
function load(name, data, member = '', ...input) {
    return loadImage('load', name, data, member, input);
}

/**
 * Presents the first frame of a program, reader or Workplace Shell search.
 * An independent session opens only the document selected by the guest.
 * @param {'load'|'loadSession'|'loadFind'} action Runtime load operation.
 * @param {string} name Selected image, archive or system window title.
 * @param {Uint8Array|object} data Authorized bytes or a snapshot of virtual names.
 * @param {string|object} member Archive entry, launcher settings or independent session document.
 * @param {Array<string|Uint8Array>} input Guest names and contents, each
 * followed by OS/2 file status for independent sessions.
 * @returns {unknown} Result of the initial guest command.
 */
function loadImage(action, name, data, member, input) {
    playback.stop();
    suspendedFrames.clear();
    discardInput();
    dismiss();

    el('restore').hidden = true;
    el('empty').hidden = true;

    frame.style.removeProperty('--requested-width');
    frame.style.removeProperty('--requested-height');

    frame.hidden = false;
    currentSize = '';
    pendingResize = false;
    pendingFit = undefined;
    presentAfterFit = false;
    graphical = false;
    pendingEntry = null;

    session++;

    const entry = typeof member === 'string' ? member : member.member;

    programName = action === 'loadSession' ? name : entry || name;

    const pending =
        action === 'loadInstalled'
            ? send(action, data)
            : send(action, name, data, member, ...input);

    if (guest?.starting) {
        notifyDesktop('starting');
    } else {
        finishLoad();
    }

    return pending;
}

/**
 * Applies the selected theme and client size when the first complete frame arrives.
 */
function finishLoad() {
    if (guest?.audioOnly) {
        return;
    }

    if (running && (el('stylePicker').value !== 'warp4' || el('language').value === 'de')) {
        send('theme', el('stylePicker').value, el('language').value);
    }

    presentClient();
}

/**
 * Keeps the first layout hidden until the desktop has sized the iframe.
 * Measuring its placeholder first would send a second WM_SIZE to the guest.
 */
function presentClient() {
    if (resizeFrame) {
        cancelAnimationFrame(resizeFrame);
    }

    applyClientSize();

    presentAfterFit = pendingFit !== undefined;

    if (!presentAfterFit) {
        notifyDesktop('present');
    }
}

// Asset names are fixed by the launcher. Private programs use the loopback server.
// Selected programs and imported documents never become fetch arguments.
/**
 * Fetches a binary resource and reports HTTP failures with the requested path.
 */
async function asset(path, options) {
    const response = await pmRead(path, options);

    if (!response.ok) {
        throw new Error(path + ' (HTTP ' + response.status + ')');
    }

    return new Uint8Array(await response.arrayBuffer());
}

/**
 * Starts Bitmap Viewer with the example bitmaps.
 */
async function demo() {
    el('demo').disabled = true;

    try {
        const [program, spiral, julia] = await Promise.all(
            ['bitmap.zip', 'spiral.bmp', 'julia.bmp'].map((file) =>
                asset('demos/bitmap-viewer/' + file),
            ),
        );
        const options = { example: 'bitmap', arguments: 'C:\\GALLERY.BMP' };

        await load('bitmap.zip', program, options, 'SPIRAL.BMP', spiral, 'JULIA.BMP', julia);
    } catch (err) {
        message('Bitmap Viewer', String(err));
    } finally {
        el('demo').disabled = false;
    }
}

/**
 * Coalesces client area changes before notifying the guest.
 */
function scheduleSize() {
    if (resizeFrame) {
        return;
    }

    resizeFrame = requestAnimationFrame(applyClientSize);
}

/**
 * Identifies the surface currently laid out by the guest.
 * @param {number} width Logical surface width including frame scrollbars.
 * @param {number} height Logical surface height including frame scrollbars.
 * @returns {string} Extent and current display density.
 */
function clientSizeKey(width, height) {
    return width + 'x' + height + '@' + devicePixelRatio;
}

/**
 * Sends the current bounds on first display and after pending layout changes.
 */
function applyClientSize() {
    resizeFrame = 0;

    const w = client.clientWidth,
        h = client.clientHeight;
    const size = clientSizeKey(w, h);

    if (!running || !w || !h || pendingFit !== undefined) {
        return;
    }

    // The desktop acknowledges the final frame after a drag or modal restore.
    // Sending the dialog's old size to its owner would trigger two full repaints.
    if (desktop) {
        const moving = frameElement.resizing && !frameElement.resizeSettled;

        if (moving || frameElement.ownerViews.size > guest.modalDepth) {
            return;
        }
    }

    //the owner can regain its exact guest size after a temporary menu wrap
    realignGlyphLayer(el('filePane'));
    realignGlyphLayer(el('fileStatus'));

    // Replay the final measurement after a CPU slice or file picker yields.
    pendingResize = !!(guest?.busy || guest?.starting || guest?.fileRequest);

    if (pendingResize) {
        if (guest.rect) {
            positionBitmap();
        }

        return;
    }

    if (size === currentSize) {
        return;
    }

    const scaleChanged = currentSize && !currentSize.endsWith('@' + devicePixelRatio);

    currentSize = size;

    // A fixed PM dialog owns its size. Echoing an owner restore as a
    // resize would destroy the editor immediately after it regained focus.
    if (((guest?.canvas ?? guest?.browser)?.dialog || guest?.placement) && !scaleChanged) {
        return;
    }

    send('resize', w, h);
}

/**
 * Opens the virtual drive picker for a pending WinFileDlg or a host operation.
 * @param {boolean} save Whether to accept a new file name.
 * @param {boolean} exporting Whether to select files for a browser download.
 */
function showFilePicker(save, exporting = false) {
    const firstDocument = 0;

    notifyDesktop('present');

    if (save) {
        el('newName').value = '';
        el('saveName').returnValue = 'cancel';

        el('saveName').showModal();

        return;
    }

    // Selection is restricted to session files. Export never triggers a guest command.
    const files = el('files');
    const choices = exporting ? guest.files.filter(exportableFile) : guest.files;

    el('import').accept = guest.canvas ? '' : '.bmp,.bma,.ico';
    el('exportHint').hidden = !exporting;

    for (const b of el('picker').querySelectorAll('button')) {
        b.hidden =
            b.value === 'export'
                ? !exporting
                : (exporting && b.value !== 'cancel') ||
                  (!!guest.fileRequest && b.value === 'import');
    }

    files.multiple = exporting;

    files.replaceChildren(...choices.map((name) => new Option(name, name)));

    files.selectedIndex = firstDocument;

    updateExportButton();

    el('picker').returnValue = 'cancel';

    el('picker').showModal();
}

/**
 * Reads a selected file subject to the guest file size limit.
 */
async function readFile(file) {
    if (file.size > guestFileBytes) {
        throw new Error('Maximum file size: 16 MiB');
    }

    return new Uint8Array(await file.arrayBuffer());
}

// Use a non-blocking PM-style list for archives with more than one EXE.
/**
 * Prompts for an executable when an archive has several candidates.
 */
function chooseMember(name, members) {
    const dialog = el('programs'),
        list = el('members');

    if (dialog.open) {
        return '';
    }

    const preferred = name.replace(/\.zip$/i, '.exe').toUpperCase();

    list.replaceChildren(...members.map((path) => new Option(path, path)));

    list.selectedIndex = Math.max(
        0,
        members.findIndex((path) => path.toUpperCase() === preferred),
    );
    dialog.returnValue = 'cancel';
    list.ondblclick = () => dialog.close('open');

    return new Promise((resolve) => {
        dialog.onclose = () => resolve(dialog.returnValue === 'open' ? list.value : '');

        //show the hidden desktop frame before asking which executable to run
        notifyDesktop('present');
        dialog.showModal();
    });
}

/**
 * Opens a guest program or supplies document data to the active program.
 * @param {File} file Program, archive or document.
 * @param {boolean} [asInput=false] Supply a document to the running guest.
 * @param {File[]} [inputs=[]] DLLs and documents selected alongside the program.
 * @param {object} [options] Archive member, folder mode, arguments and virtual import directory.
 */
async function openFile(file, asInput = false, inputs = [], options) {
    if (!file || el('launch').disabled) {
        return;
    }

    try {
        const data = await readFile(file);

        if (!running && !asInput && /\.(ttf|otf|ttc|otc|fnt)$/i.test(file.name)) {
            const result = pmAction('font', data);

            if (typeof result === 'string') {
                return message('PM Anywhere', result);
            }

            paintedTitle = undefined;
            el('empty').textContent = local('Font', 'Schriftart') + ' · ' + result.source;

            console.info('PM screen font', result.source);

            return;
        }

        if (
            asInput ||
            /\.bmp$/i.test(file.name) ||
            (running &&
                (guest.browser || (guest.canvas && !guest.canvas.dialog)) &&
                !/\.(zip|exe|hlp|inf)$/i.test(file.name))
        ) {
            if (!running) {
                return message('PM Anywhere', 'Open Bitmap Viewer first.');
            }

            const result = pmAction('import', file.name, data);

            if (typeof result === 'string') {
                return message('PM Anywhere', result);
            }

            // A copy updates the virtual drive. Only the guest can open a file dialog.
            send('snapshot');

            return;
        }

        let member = '';

        if (/\.zip$/i.test(file.name)) {
            const members = pmAction('members', data);

            if (typeof members === 'string' || !members.length) {
                return message(
                    file.name,
                    pmAction(
                        'explain',
                        file.name,
                        typeof members === 'string' ? members : 'missing or oversized EXE',
                        el('language').value,
                    ),
                );
            }

            if (options?.member && members.includes(options.member)) {
                member = options.member;
            } else if (members.length > 1) {
                member = await chooseMember(file.name, members);

                if (!member) {
                    return notifyDesktop('close');
                }
            }
        }

        const companions = [];

        let size = 0;

        for (const input of inputs) {
            size += input.size;

            if (size > guestFileBytes || inputs.length > guestInputLimit) {
                throw Error('Application inputs exceed the 16 MiB or 32 file limit.');
            }

            companions.push(input.name, new Uint8Array(await input.arrayBuffer()));
        }

        const selection = options
            ? {
                  member,
                  directory: options.directory,
                  arguments: options.arguments,
                  zipFolder: options.zipFolder === true,
              }
            : member;

        load(file.name, data, selection, ...companions);
    } catch (error) {
        message('PM Anywhere', String(error));
    }
}

/**
 * Requests an orderly close through the guest's message loop.
 */
function quit() {
    if (terminalWindow) {
        if (terminalWindow.prompt && !terminalWindow.waiting) {
            return terminalWindow.close(pmAction('commandWindow', 'quit') === true);
        }

        return terminalWindow.close();
    }

    //WinProcessDlg may reuse the owner frame while its main window is suspended
    const resume = running && (guest.modal || guest.previousFrame);

    if (running) {
        send('quit');
    }

    if (!resume && guest) {
        endSession();
    }
}

/**
 * Checks whether the active guest frame permits maximizing or restoring.
 */
function canZoom() {
    return !guest?.canvas?.dialog && !guest?.fullScreen;
}

/**
 * Toggles between the saved frame bounds and the available desktop area.
 */
function zoom() {
    if (!canZoom()) {
        return;
    }

    drag = null;
    titleTarget = null;

    frame.classList.toggle('full');
    notifyDesktop('maximize', { full: frame.classList.contains('full') });
    drawCaption();
}

/**
 * Finds the pointer in the desktop's coordinate system before measuring
 * the grab offset. The iframe moves with the pointer and a large dialog
 * may also be scaled. Keep the fractional coordinates until the desktop
 * places the window on the device grid.
 * @param {PointerEvent} event Captured title bar event.
 * @returns {{x: number, y: number}} Pointer position in CSS pixels.
 */
function titlePointer(event) {
    if (!desktop) {
        return { x: event.clientX, y: event.clientY };
    }

    const bounds = frameElement.getBoundingClientRect();

    return {
        x: bounds.left + (event.clientX * bounds.width) / innerWidth,
        y: bounds.top + (event.clientY * bounds.height) / innerHeight,
    };
}

/**
 * Resumes an unrounded drag only if the next press picks up the same
 * point. Each axis that hit a workspace edge starts from its visible
 * position. Rounding both drag legs independently can lose a device pixel.
 * @param {number} x Horizontal pointer position in CSS pixels.
 * @param {number} y Vertical pointer position in CSS pixels.
 * @returns {{left: number, top: number}} Origin for the next grab offset.
 */
function titleOrigin(x, y) {
    if (!desktop) {
        return { left: frame.offsetLeft, top: frame.offsetTop };
    }

    const position = frameElement.parentElement.style;
    const left = parseFloat(position.left);
    const top = parseFloat(position.top);
    const last = titleTarget;
    const pixel = (value) => Math.round(value * devicePixelRatio);

    titleTarget = null;

    if (!last || pixel(Math.abs(x - last.x)) || pixel(Math.abs(y - last.y))) {
        return { left, top };
    }

    return {
        left: pixel(last.left) === pixel(left) ? last.left : left,
        top: pixel(last.top) === pixel(top) ? last.top : top,
    };
}

/**
 * Saves the grab point once so rounding and clamping cannot accumulate.
 * @param {PointerEvent} event Initial title bar press.
 */
function startTitleDrag(event) {
    if (
        event.button !== primaryButton ||
        !event.isPrimary ||
        drag ||
        frame.classList.contains('full') ||
        frame.classList.contains('guestScreen')
    ) {
        return;
    }

    const { x, y } = titlePointer(event);
    const { left, top } = titleOrigin(x, y);

    drag = { id: event.pointerId, x: x - left, y: y - top };

    event.currentTarget.setPointerCapture(event.pointerId);
}

/**
 * Places the same point of the title bar under the pointer on each event.
 * Some browsers withhold screen coordinates.
 * @param {PointerEvent} event Motion or final release of the captured pointer.
 */
function moveTitle(event) {
    if (event.pointerId !== drag?.id) {
        return;
    }

    const { x, y } = titlePointer(event);
    const left = x - drag.x;
    const top = y - drag.y;

    if (desktop) {
        if (event.type === 'pointerup') {
            titleTarget = { x, y, left, top };
        }

        notifyDesktop('move', {
            first: !drag.sent,
            last: event.type === 'pointerup',
            left,
            top,
        });

        drag.sent = true;

        return;
    }

    const workspace = el('workspace');

    frame.style.left =
        Math.max(0, Math.min(workspace.clientWidth - frame.offsetWidth, left)) + 'px';
    frame.style.top = Math.max(0, Math.min(workspace.clientHeight - 30, top)) + 'px';
}

/**
 * Ends only the active drag. A canceled pointer has no final position.
 * @param {PointerEvent} event Release, cancel or capture change.
 */
function finishTitleDrag(event) {
    if (event.pointerId !== drag?.id) {
        return;
    }

    if (event.type === 'pointerup') {
        moveTitle(event);
    }

    drag = null;
}

el('title').ondblclick = zoom;
el('title').onpointerdown = startTitleDrag;
el('title').onpointermove = moveTitle;
el('title').onpointerup = finishTitleDrag;
el('title').onpointercancel = finishTitleDrag;
el('title').onlostpointercapture = finishTitleDrag;
el('maximize').onclick = zoom;
el('minimize').onclick = () => {
    if (desktop) {
        return notifyDesktop('minimize');
    }

    frame.hidden = true;
    el('restore').hidden = false;
    el('restore').textContent = guest.title || 'PM Anywhere';
};
el('restore').onclick = () => {
    el('restore').hidden = true;
    frame.hidden = false;
};
el('closeApp').onclick = quit;
// The popup opens below the icon and leaves it available for a double-click.
el('system').onclick = () => (menu?.anchor === el('system') ? dismiss() : systemMenu());
el('system').ondblclick = quit;
/**
 * Applies session translations while preserving guest strings.
 */
el('language').onchange = () => {
    document.documentElement.lang = el('language').value;

    touchKeyboard.render();

    for (const n of document.querySelectorAll('[data-de]')) {
        if (!n.dataset.en) {
            n.dataset.en = n.textContent;
        }

        n.textContent = local(n.dataset.en, n.dataset.de);
    }

    if (terminalWindow || guest?.starting) {
        drawCaption();

        return;
    }

    if (guest) {
        if (running) {
            send('theme', el('stylePicker').value, el('language').value);
        }

        menus();
        toolbar(false);
        drawCaption();
        status();
        renderClient(false);
    }
};

/**
 * Updates this frame while retaining its bounds, draft field and selection.
 * A busy guest receives the latest choice when it yields to the host.
 */
function applyWindowStyle() {
    const style = el('stylePicker').value;

    dismiss();
    setFrameTheme(frame, style);

    if (!guest) {
        return;
    }

    drawCaption();

    pendingStyle = running && !!(guest.busy || guest.fileRequest);

    if (running && !pendingStyle) {
        const draft = suspendEditor();

        send('theme', style, el('language').value);
        restoreEditor(draft, true);
    }
}

/**
 * Keeps a valid menu selection when an older parent requests a retired style.
 * @param {string} style Theme requested by the desktop or the Pascal preview.
 */
function selectWindowStyle(style) {
    const picker = el('stylePicker');

    picker.value = style;

    if (!picker.value) {
        picker.value = 'warp4';
    }
}

/** Propagates a local choice without echoing incoming desktop preferences. */
function chooseWindowStyle() {
    applyWindowStyle();
    notifyDesktop('applicationStyle', { style: el('stylePicker').value });
}

el('stylePicker').onchange = chooseWindowStyle;

el('saveName').onclose = finishSave;

/**
 * Returns the sandbox path to a pending guest dialog or starts a save command.
 */
function finishSave() {
    if (guest?.fileRequest === 'save') {
        const path = el('saveName').returnValue === 'save' ? 'C:\\' + el('newName').value : '';

        send('fileReply', path);
    }
}

el('picker').onclose = finishFilePicker;

/**
 * Resumes a guest file request or applies the selected desktop file action.
 */
function finishFilePicker() {
    const files = el('files');
    const action = el('picker').returnValue;

    if (files.multiple) {
        const paths = Array.from(files.selectedOptions, (option) => option.value);

        files.multiple = false;

        if ((action === 'export' || action === 'exportZIP') && paths.length) {
            downloadFiles(paths, action === 'exportZIP');
        }

        return;
    }

    if (guest?.fileRequest === 'open') {
        const path = action === 'open' ? files.value : '';

        return send('fileReply', path);
    }

    if (action === 'import') {
        el('import').click();
    }
}

el('files').onchange = updateExportButton;
el('files').ondblclick = acceptFileChoice;
el('files').onkeydown = acceptExportKey;

/** An empty selection must never start a download. */
function updateExportButton() {
    const singleFile = 1;
    const files = el('files');
    const count = files.selectedOptions.length;

    el('exportFiles').disabled = !count;
    el('exportZIP').hidden = !files.multiple || count !== singleFile;
}

/** Accepts the entire highlighted range with Enter, leaving guest dialogs alone. */
function acceptExportKey(event) {
    if (event.key === 'Enter' && el('files').multiple) {
        event.preventDefault();
        acceptFileChoice();
    }
}

/**
 * Accepts the highlighted file with the action that opened the picker.
 */
function acceptFileChoice() {
    const files = el('files');

    if (files.selectedOptions.length) {
        el('picker').close(files.multiple ? 'export' : 'open');
    }
}

// The press that dismisses a menu belongs to the menu, even over a bitmap.
let menuPointer;

/**
 * Closes an outside menu before a guest control can capture the same press.
 * @param {PointerEvent} event Initial contact in this document.
 */
function dismissOutsideMenu(event) {
    menuPointer = undefined;

    if (
        !menu ||
        menu.layers.some((layer) => layer.contains(event.target)) ||
        (!menu.context && menu.anchor.contains(event.target))
    ) {
        return;
    }

    if (
        event.button === primaryButton &&
        (el('filePane').contains(event.target) ||
            event.target.closest('.pmTool') ||
            (guest?.videoInput && client.contains(event.target)))
    ) {
        menuPointer = event.pointerId;

        event.preventDefault();
        event.stopImmediatePropagation();
    }

    dismiss();
}

/**
 * Consumes the matching release and browser-generated click. A new pointer
 * press always clears this state, including after capture loss.
 * @param {PointerEvent|MouseEvent} event End of the dismissal gesture.
 */
function finishMenuPointer(event) {
    if (menuPointer === undefined) {
        return;
    }

    if (event.type === 'click') {
        if (!event.detail) {
            return;
        }

        menuPointer = undefined;
    } else if (event.pointerId !== menuPointer) {
        return;
    } else if (event.type === 'pointercancel') {
        menuPointer = undefined;

        return;
    }

    event.preventDefault();
    event.stopImmediatePropagation();
}

document.addEventListener('pointerdown', dismissOutsideMenu, true);
document.addEventListener('pointerup', finishMenuPointer, true);
document.addEventListener('pointercancel', finishMenuPointer, true);
document.addEventListener('click', finishMenuPointer, true);

/**
 * Routes keyboard input to desktop shortcuts, menus or the active guest.
 */
document.addEventListener('keydown', (e) => {
    if (desktop && e.ctrlKey && e.key === 'Escape') {
        e.preventDefault();
        notifyDesktop('switch');

        return;
    }

    if (terminalWindow && !menu && !document.querySelector('dialog[open]')) {
        terminalWindow.key(e);

        return;
    }

    menuKey(e);

    if (e.ctrlKey && e.shiftKey && ['KeyL', 'KeyT'].includes(e.code)) {
        e.preventDefault();

        const select = el(e.code === 'KeyL' ? 'language' : 'stylePicker');

        select.selectedIndex = (select.selectedIndex + 1) % select.length;

        select.dispatchEvent(new Event('change'));

        return;
    }

    clientKey(e);
});
document.addEventListener('keyup', clientKey);

/** Releases held video keys when the session loses focus. */
function releaseVideoKeys() {
    if (running && guest?.videoInput) {
        send('releaseKeys');
    }
}

window.addEventListener('blur', releaseVideoKeys);
window.addEventListener('resize', () => {
    if (guest) {
        drawCaption();
    }
});

/**
 * Reserves the caption's system menu for the upper-left button.
 * @param {MouseEvent} e Context click on the caption.
 */
el('caption').oncontextmenu = (e) => {
    e.preventDefault();

    if (e.target.closest('#system')) {
        systemMenu();
    }
};

window.addEventListener('resize', scheduleSize);
new ResizeObserver(scheduleSize).observe(client);

// Each session owns its linear memory, including after a fault and restart.
/**
 * Instantiates the x86 engine for a single guest.
 */
async function createCPU() {
    const cpu = await MUnicorn({
        instantiateWasm(imports, receive) {
            receive(new WebAssembly.Instance(cpuModule, imports), cpuModule);
        },
    });

    pmTrackX86(cpu);

    return cpu;
}

/**
 * Applies host-only storage choices to the Go runtime on this desktop.
 * Each application inherits the desktop URL, including independent windows.
 * @param {Go} go New WebAssembly runtime, before startup.
 * @param {URLSearchParams} launch Explicit launch parameters.
 */
function configureStorage(go, launch) {
    if (launch.get('filesystem')?.toUpperCase() === 'HPFS') {
        go.env.PMANYWHERE_FILESYSTEM = 'HPFS';
    }

    if (launch.get('pace-media') === '1') {
        go.env.PMANYWHERE_PACE_MEDIA = '1';
    }
}

// Initialize both Wasm modules locally. Never send selected files to a server.
/**
 * Initializes the CPU and Go runtime for the selected launch mode.
 */
async function boot() {
    if (location.protocol === 'file:') {
        throw new Error('Start PMAnywhereWeb.exe or serve the web directory over HTTP.');
    }

    if (
        desktop &&
        (frameElement.engine?.invoke ||
            frameElement.engine?.live?.raw ||
            frameElement.engine?.command)
    ) {
        connectEngine(frameElement.engine);
        bindSession({});

        return;
    }

    const compile =
        (desktop && frameElement.compiledModule) ||
        (async (path) => WebAssembly.compile(await asset(path)));
    const [runtime, manifest, engine] = await Promise.all([
        compile('vendor/pm.wasm'),
        pmRead('demos/index.json'),
        compile('vendor/cpu.wasm'),
    ]);

    cpuModule = engine;

    if (!manifest.ok) {
        throw new Error('Missing web demo manifest. Rebuild the browser files.');
    }

    const demos = await manifest.json();

    hasDemo = demos.bitmapViewer;

    if (!ideFrame) {
        globalThis.pmCPU = await createCPU();

        pmEnableProcessors(cpuModule, pmProcessor);

        globalThis.pmEmulate = (handle, start, end, timeout, count) =>
            pmCPU._uc_emu_start(handle, BigInt(start), BigInt(end), BigInt(timeout), count);
    }

    const go = new Go();
    const launch = new URLSearchParams(desktop ? parent.location.search : location.search);

    configureStorage(go, launch);

    const instance = await instantiatePM(go, runtime);

    go.run(instance);

    // Only the local launcher advertises a user-installed font. Ordinary
    // static hosts always use Workplace Sans inside the Go module.
    if (manifest.headers.get('X-PM-Fonts') === '1') {
        try {
            const response = await pmRead('local/fonts', {
                mode: 'same-origin',
                cache: 'no-store',
                headers: { 'X-PM-Font': '1' },
            });

            if (!response.ok) {
                throw new Error('Unable to read the local screen font');
            }

            const result = pmAction('font', new Uint8Array(await response.arrayBuffer()));

            if (typeof result === 'string') {
                throw new Error(result);
            }
        } catch (error) {
            console.warn('Using bundled Workplace Sans', error);
        }
    }

    console.info('PM screen font', pmAction('font').source);

    if (desktop && frameElement.engine) {
        connectEngine(frameElement.engine);
    }

    bindSession(demos);
}

/**
 * Imports a ZIP into a new guest folder without launching its contents.
 * @param {Event} event Explicit archive selection from the host system menu.
 */
async function importArchive(event) {
    const file = event.target.files[0];
    const owner = session;

    event.target.value = '';

    if (!file || !running || !guest) {
        return;
    }

    try {
        const data = await readFile(file);

        if (!running || session !== owner) {
            return;
        }

        const result = pmAction('importZIP', file.name, data);

        if (typeof result === 'string') {
            return message('PM Anywhere', result);
        }

        send('snapshot');
        message('PM Anywhere', local('Imported into ', 'Importiert nach ') + result.path);
    } catch (error) {
        message('PM Anywhere', String(error));
    }
}

/**
 * Binds the session controls to the available demo programs.
 */
function bindSession(demos) {
    el('launch').onclick = () => el('file').click();
    el('addArchive').onchange = importArchive;

    for (const id of ['file', 'import']) {
        el(id).onchange = (e) => {
            openFile(e.target.files[0], id === 'import');

            e.target.value = '';
        };
    }

    window.ondragover = (e) => e.preventDefault();
    window.ondrop = (e) => {
        e.preventDefault();

        if (desktop) {
            notifyDesktop('drop', { files: [...e.dataTransfer.files] });
        } else {
            openFile(e.dataTransfer.files[0]);
        }
    };
    el('demo').hidden = !hasDemo;
    el('demo').onclick = demo;

    bindFileBrowser();
    bindTouchClient(touchKeyboard);

    if (terminalFrame) {
        touchKeyboard.bindTerminal();
    }

    el('fileDemo').hidden = !demos.fileBrowser;
    el('fileDemo').onclick = fileDemo;

    if (desktop) {
        document.body.classList.add('desktop');
        window.addEventListener('message', onDesktopMessage);
        document.addEventListener('pointerdown', () => notifyDesktop('activate'), true);
        notifyDesktop('ready', { deferred: true, acceptsTrialFiles: true });
    } else if (sessionMode === '#preview' && parent !== window) {
        document.body.classList.add('preview');

        el('empty').textContent = '';

        /**
         * Accepts preview commands from the same-origin playground.
         */
        window.addEventListener('message', (event) => {
            if (event.source !== parent || event.origin !== window.origin) {
                return;
            }

            const data = event.data;

            if (data?.type === 'run' && data.exe instanceof Uint8Array) {
                if (guest) {
                    endSession();
                }

                load('MAIN.EXE', data.exe);
            }

            if (data?.type === 'theme') {
                selectWindowStyle(data.theme);
                el('stylePicker').dispatchEvent(new Event('change'));
            }

            if (data?.type === 'language') {
                el('language').value = data.language;

                el('language').dispatchEvent(new Event('change'));
            }
        });
        pmPost(parent, { type: 'ready' });
    } else if (demos.fileBrowser && location.hash === '#file-browser') {
        fileDemo();
    } else if (hasDemo) {
        demo();
    } else {
        el('empty').textContent = 'Open an OS/2 EXE or ZIP';
    }
}

// The launcher transfers files by structured clone. Only fixed local sample
// paths are fetched, and a second request cannot replace a live session.
/**
 * Loads a desktop request with its local guest files, including private help
 * libraries when the user has installed the corresponding application.
 */
async function startProgram(data) {
    if (ideFrame && data.key === 'vpIDE') {
        terminalWindow = new VPWindow();

        return terminalWindow.start(data.kit, data.options?.cachedCompiler);
    }

    if (frameElement.handle) {
        session++;

        el('empty').hidden = true;
        frame.hidden = false;

        send('snapshot');
        presentClient();

        return;
    }

    if (data.font && !frameElement.engine?.command) {
        await openFile(data.font);
    }

    if (data.installed) {
        if (terminalFrame) {
            terminalWindow = new InstalledTerminal();

            return terminalWindow.start(data.installed);
        }

        return loadImage('loadInstalled', data.installed.title, data.installed, '', []);
    }

    if (data.start) {
        const { name, image, input, arguments: line, find } = data.start;

        if (find) {
            return loadImage('loadFind', name, find, '', []);
        }

        return loadImage('loadSession', name, image, line, input);
    }

    if (data.file) {
        return openFile(data.file, false, data.inputs, data.options);
    }

    switch (data.key) {
        case 'bitmapViewer':
            return demo();

        case 'fileBrowser':
            return fileDemo();

        case 'editor':
            return load(
                'edp101b2.zip',
                await asset('demos/launcher/edp101b2.zip'),
                '',
                'NOTES.TXT',
                await asset('demos/file-browser/notes.txt'),
            );

        case 'pmview': {
            if (data.kit) {
                const [spiral, julia] = await Promise.all([
                    asset('demos/bitmap-viewer/spiral.bmp'),
                    asset('demos/bitmap-viewer/julia.bmp'),
                ]);

                return load(
                    'pmvos2e_323.exe',
                    data.kit,
                    '',
                    'SPIRAL.BMP',
                    spiral,
                    'JULIA.BMP',
                    julia,
                );
            }

            const [program, tips, help, spiral, julia] = await Promise.all([
                data.trial?.program ??
                    asset('local/pmview', { headers: { 'X-PM-Guest': 'PMView' } }),
                data.trial?.tips ??
                    asset('local/pmview.tip', { headers: { 'X-PM-Guest': 'PMView' } }),
                data.trial?.help ??
                    asset('local/pmview.hlp', { headers: { 'X-PM-Guest': 'PMView' } }),
                asset('demos/bitmap-viewer/spiral.bmp'),
                asset('demos/bitmap-viewer/julia.bmp'),
            ]);

            return load(
                'PMVIEW.EXE',
                program,
                '',
                'SPIRAL.BMP',
                spiral,
                'JULIA.BMP',
                julia,
                'PMVIEW.TIP',
                tips,
                'PMVIEW.HLP',
                help,
            );
        }

        case 'doom':
            return load('dmos219s.zip', data.kit, 'DOOM.EXE');

        case 'sysbench':
            return load('sysb095d.zip', data.kit || (await asset('demos/launcher/sysb095d.zip')), {
                member: 'SYSBENCH.EXE',
                example: 'sysbench',
            });

        case 'mixomat':
            return load('mixom200.zip', await asset('demos/launcher/mixom200.zip'), 'MIXOMAT.EXE');

        default:
            throw new Error('Unknown application');
    }
}

/**
 * Routes messages from the owning desktop to this session.
 * @param {MessageEvent} event Parent frame message.
 */
function onDesktopMessage(event) {
    if (event.source !== parent || event.origin !== window.origin) {
        return;
    }

    const data = event.data;

    switch (data.type) {
        case 'commandResult':
            terminalWindow?.commandResult(data.view);

            break;

        case 'desktopWake':
            wakeWorker(session);

            break;

        case 'snapshot':
            send('snapshot');

            break;

        case 'start':
            if (!session) {
                startProgram(data).catch((error) =>
                    notifyDesktop('error', { message: String(error) }),
                );
            }

            break;

        case 'measureClient':
            if (data.fitID !== undefined) {
                if (data.fitID !== pendingFit) {
                    break;
                }

                pendingFit = undefined;

                if (presentAfterFit) {
                    presentClient();

                    break;
                }
            }

            scheduleSize();

            break;

        case 'preferences':
            if (el('language').value !== data.language) {
                el('language').value = data.language;

                el('language').onchange();
            }

            if (el('stylePicker').value !== data.style) {
                selectWindowStyle(data.style);
                applyWindowStyle();
            }

            break;

        case 'active':
            document.body.classList.toggle('inactive', !data.selected);

            if (!data.selected) {
                touchKeyboard.toggle(false);
                dismiss();
            } else {
                if (data.restored && guest?.canvas?.dialog) {
                    //hidden frames cannot measure a theme change until restored
                    fitDialog(frame, guest.canvas, false);
                    restyleOwners(el('stylePicker').value);
                }

                //the initial PM focus request can arrive while the iframe is hidden
                if (
                    data.firstPaint &&
                    running &&
                    document.hasFocus() &&
                    document.activeElement === document.body &&
                    !(guest?.canvas ?? guest?.browser)?.popup &&
                    !menu &&
                    !document.querySelector('dialog[open]')
                ) {
                    focusRequestedField();
                }

                terminalWindow?.focus();
            }

            break;

        case 'document':
            if (!terminalFrame) {
                openFile(data.file);
            }

            break;
    }
}

boot().catch((error) => {
    notifyDesktop('error', { message: String(error) });

    el('empty').textContent = String(error);
});
