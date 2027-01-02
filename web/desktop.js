'use strict';

// Reject oversized LX files received from the IDE before creating a new session.
const builtProgramBytes = 16 * 1024 * 1024;

// Each guest gets a same-origin frame. Only explicit desktop members share a drive.
/**
 * Finds a desktop element by its ID.
 */
const byId = (id) => document.getElementById(id);
const workspace = byId('workspace');
const stylePicker = byId('stylePicker');
const language = byId('language');
const sessions = new Map();
// A smaller workspace can move a window temporarily without changing its restore point.
const windowPositions = new WeakMap();
// Older loopback launchers only serve assets known to their build.
// Keep installed applications usable if they omit the optional download host.
const downloads = typeof createDownloads === 'function' ? createDownloads() : null;
// Preserve the original hash links alongside the catalog launch URLs.
// Third-party sources always require a desktop click.
const preparedLinks = new Map([
    ['#bitmap-viewer', 'bitmapViewer'],
    ['#file-browser', 'fileBrowser'],
    ['#editor', 'editor'],
    ['#mixomat', 'mixomat'],
]);
const catalog = {
    bitmapViewer: 'Bitmap Viewer',
    fileBrowser: 'File Browser',
    editor: 'Editor+',
    mixomat: 'Mixomat',
    pmview: 'PMView Pro',
    sysbench: 'SysBench',
    doom: 'DOOM for OS/2',
    vpIDE: 'Virtual Pascal',
};
/**
 * Chooses English or German text for the active language.
 */
const local = (english, german) => (language.value === 'de' ? german : english);

const workplace = createWorkplace();

let active,
    fontFile,
    nextLayer = 1;

// Cache only immutable code. Every application instantiates fresh CPU and Go heaps.
const modules = new Map();

/**
 * Compiles a single Wasm resource from the offline bundle or HTTP host.
 * @param {string} path Relative path to the CPU or Go module.
 * @returns {Promise<WebAssembly.Module>} Compiled code ready to instantiate.
 */
async function compileResource(path) {
    const response = await pmRead(path);

    if (!response.ok) {
        throw Error(path + ' (HTTP ' + response.status + ')');
    }

    if (
        WebAssembly.compileStreaming &&
        response.headers.get('Content-Type') === 'application/wasm'
    ) {
        return WebAssembly.compileStreaming(response);
    }

    return WebAssembly.compile(await response.arrayBuffer());
}

/**
 * Shares compiled WebAssembly code while keeping guest memory private.
 * @param {string} path URL of the Wasm module.
 * @returns {Promise<WebAssembly.Module>} Shared compilation result.
 */
function compiledModule(path) {
    if (!modules.has(path)) {
        const job = compileResource(path);

        modules.set(path, job);
        job.catch(() => modules.delete(path));
    }

    return modules.get(path);
}

/**
 * Delivers a desktop event to one guest frame.
 */
function sendTo(task, type, options = {}) {
    pmPost(task.frame.contentWindow, { type, ...options });
}

/**
 * Saves one suspended frame per modal loop. On return, the owner keeps
 * its previous bounds and the task keeps its current stacking order.
 * @param {object} task Desktop session containing the live guest frame.
 * @param {number} depth Number of active modal loops in that guest.
 */
function updateOwners(task, depth) {
    const { frame, node, owners } = task;
    const restoring = owners.at(-1)?.depth > depth;

    while (owners.length && owners.at(-1).depth > depth) {
        const state = owners.pop();

        frame.ownerViews.delete(state.depth);
        state.view?.remove();
        node.classList.toggle('full', state.full);
        node.classList.toggle('fixedDialog', state.fixed);
        windowPositions.delete(node);
        Object.assign(node.style, state.bounds);

        if (!state.full) {
            placeWindow(node);
        }
    }

    if (restoring) {
        sendTo(task, 'measureClient');
    }

    if (depth <= (owners.at(-1)?.depth || 0)) {
        return;
    }

    const bounds = windowBounds(node);
    const view = frame.ownerViews.get(depth);

    owners.push({
        depth,
        view,
        bounds,
        fixed: node.classList.contains('fixedDialog'),
        full: node.classList.contains('full'),
    });
    windowPositions.delete(node);
    node.classList.remove('full');

    if (view) {
        view.hidden = node.hidden;

        // The owner may have sent its initial size after the frame was cloned.
        Object.assign(view.style, bounds);
        node.before(view);
        placeWindow(view);

        view.style.zIndex = String(++nextLayer);
        node.style.zIndex = String(++nextLayer);
    }
}

/**
 * Raises the selected task together with its modal owner.
 */
function setActive(task, focus = true) {
    if (task?.audioOnly) {
        return;
    }

    closeMenus();

    active = task;

    if (task?.engine.live && task.engine.member !== undefined) {
        task.engine.live.invoke(task.engine, ['raise']);
    }

    for (const other of sessions.values()) {
        const selected = other === task;

        other.button.setAttribute('aria-pressed', String(selected));
        other.node.classList.toggle('inactive', !selected);

        if (other.ready) {
            sendTo(other, 'active', { selected, restored: selected && other.node.hidden });
        }
    }

    if (!task) {
        return;
    }

    for (const { view } of task.owners) {
        if (view) {
            view.hidden = false;
            view.style.zIndex = String(++nextLayer);
        }
    }

    const wasHidden = task.node.hidden;

    task.node.hidden = false;

    if (wasHidden) {
        fitTask(task);
    }

    task.node.style.zIndex = String(++nextLayer);

    if (focus) {
        //focusing the iframe element alone can leave keys in the previous guest
        task.frame.contentWindow.focus();
    }
}

/**
 * Hides the live frame and any suspended owner as one task.
 * @param {object} task Desktop session to hide.
 */
function hideTask(task) {
    task.node.hidden = true;

    for (const { view } of task.owners) {
        if (view) {
            view.hidden = true;
        }
    }
}

/**
 * Shows the desktop without leaving a suspended owner above the shortcuts.
 */
function showDesktop() {
    for (const task of sessions.values()) {
        hideTask(task);
    }

    setActive(null);
}

/**
 * Minimizes one session and activates the frontmost remaining window.
 * @param {object} task Desktop session to minimize.
 */
function minimize(task) {
    hideTask(task);

    const visible = [...sessions.values()].filter((other) => !other.node.hidden);

    visible.sort((a, b) => Number(b.node.style.zIndex) - Number(a.node.style.zIndex));
    setActive(visible[0]);
}

/**
 * Releases a task and removes its desktop elements.
 */
function dispose(task, completed = false) {
    for (const { view } of task.owners) {
        view?.remove();
    }

    task.progress?.finish();
    task.frame.ownerViews.clear();
    task.engine.frames.delete(task.frame);
    sessions.delete(task.frame.contentWindow);

    //keep the original Wasm realm alive until the last PM frame closes
    if (task.node !== task.engine.host) {
        task.node.remove();
    }

    task.node.hidden = true;

    if (![...sessions.values()].some((other) => other.engine === task.engine)) {
        finishEngine(task.engine, completed);
    }

    task.button.remove();

    if (active === task) {
        minimize(task);
    }
}

/**
 * Keeps a workspace and its Wasm realm alive while borrowed windows remain.
 * A forced session end discards dependents before disposing the drive.
 */
function finishEngine(engine, completed) {
    if (engine.commands?.size) {
        engine.finished = completed;

        if (completed) {
            engine.invoke(null, ['commandWindow', 'detach']);
        } else {
            for (const other of [...sessions.values()]) {
                if (engine.commands.has(other.engine) && sessions.has(other.frame.contentWindow)) {
                    dispose(other);
                }
            }
        }

        return;
    }

    if (engine.command) {
        const { owner, id, foreground } = engine.command;

        owner.commands.delete(engine);

        const view = owner.invoke(null, [
            'commandWindow',
            owner.finished === false ? 'abandon' : 'close',
            id,
            completed,
        ]);

        engine.host.remove();

        if (foreground && owner.finished === undefined) {
            returnToPrompt(owner, view);
        }

        if (owner.finished !== undefined && !owner.commands.size) {
            finishEngine(owner, owner.finished);
        }

        return;
    }

    if (engine.live) {
        engine.live.detach(engine, completed);

        return;
    }

    if (engine.revision !== undefined) {
        void workplace.finish(engine, completed);
    }

    engine.host.remove();
}

/** Restores the calling VIO frame after a PM application releases EXEC_SYNC. */
function returnToPrompt(engine, view) {
    const task = [...sessions.values()].find((other) => other.engine === engine);

    if (task) {
        sendTo(task, 'commandResult', { view });
        setActive(task);
    }
}

/**
 * Opens a prompt on a live guest volume or adopts its pending PM command.
 * Only the parent engine can address this borrowed process.
 */
async function openCommand(task, name) {
    const owner = task.engine;
    const foreground = Boolean(name);

    if (owner.openingPrompt && !foreground) {
        return;
    }

    if (!foreground) {
        owner.openingPrompt = true;
    }

    try {
        const request = foreground ? ['foreground'] : ['prompt', await commandArchive()];

        if (sessions.get(task.frame.contentWindow) !== task) {
            return;
        }

        const id = owner.invoke(null, ['commandWindow', ...request]);

        if (typeof id !== 'number') {
            if (foreground) {
                returnToPrompt(owner, owner.invoke(null, ['commandWindow', 'interrupt']));
            }

            throw new Error(String(id));
        }

        const command = {
            owner,
            root: owner.command?.root || owner,
            id,
            foreground,
            /** Forward only the session's own calls with its assigned process ID. */
            invoke(args) {
                if (args[0] === 'loadInstalled') {
                    args = ['begin'];
                }

                return owner.invoke(null, ['commandWindow', 'call', id, ...args]);
            },
        };
        const installed = foreground
            ? { title: name }
            : { title: 'PM Cmd', terminal: true, mode: 'prompt' };
        const opened = launch(null, { installed, command, family: task.family });

        if (!opened) {
            const view = owner.invoke(null, ['commandWindow', 'close', id, false]);

            if (foreground) {
                returnToPrompt(owner, view);
            }

            return;
        }

        owner.commands ??= new Set();

        owner.commands.add(opened.engine);

        if (foreground) {
            hideTask(task);
        }
    } catch (error) {
        report(String(error));
    } finally {
        if (!foreground) {
            owner.openingPrompt = false;
        }
    }
}

/**
 * Fits oversized dialogs as a unit. Resizable frames keep their grips
 * outside the scaled surface when the desktop is narrower than the toolbar.
 * The guest still receives pointer events in its original coordinates.
 * @param {HTMLElement} node Live session or frozen owner.
 */
function fitWorkspace(node) {
    if (node.classList.contains('desktopClient')) {
        const natural = 1;
        const width = Math.max(natural, Number(node.dataset.clientWidth));
        const height = Math.max(natural, Number(node.dataset.clientHeight));
        const scale = Math.min(
            natural,
            workspace.clientWidth / width,
            workspace.clientHeight / height,
        );

        node.style.setProperty('--surface-scale', String(scale || natural));

        return;
    }

    const fixed = node.classList.contains('fixedDialog');
    const toolbar = parseFloat(node.style.getPropertyValue('--toolbar-width'));
    const compact = !fixed && toolbar > workspace.clientWidth;

    node.classList.toggle('compact', compact);

    if (compact) {
        node.style.setProperty('--surface-scale', String(workspace.clientWidth / toolbar));
    }

    if (!fixed) {
        return;
    }

    const scale = Math.min(
        1,
        workspace.clientWidth / node.offsetWidth,
        workspace.clientHeight / node.offsetHeight,
    );

    node.style.setProperty('--dialog-scale', String(scale));
}

/**
 * Saves the normal position even when the workspace temporarily clips it.
 * @param {HTMLElement} node Live session or suspended owner.
 * @returns {object} CSS bounds to apply when restoring this window.
 */
function windowBounds(node) {
    const { left, top } = windowPositions.get(node) || node.style;
    const { width, height } = node.style;

    return { left, top, width, height };
}

/**
 * Aligns a moved or resized edge with the same device pixel it will occupy
 * when a suspended owner is restored after a dialog closes.
 * @param {number} offset Position relative to the workspace in CSS pixels.
 * @returns {number} Closest physical pixel position in CSS units.
 */
function snapWindowEdge(offset) {
    return Math.round(offset * devicePixelRatio) / devicePixelRatio;
}

/**
 * Places a window on physical pixel boundaries, accounting for any scaling.
 * Explicit moves commit a new position. Automatic layout keeps the last one.
 * @param {HTMLElement} node Live session or suspended owner to position.
 * @param {number} [left] Requested horizontal offset in CSS pixels.
 * @param {number} [top] Requested vertical offset in CSS pixels.
 */
function placeWindow(node, left, top) {
    if (node.hidden || node.matches('.guestScreen, .workerDisplay')) {
        return;
    }

    fitWorkspace(node);

    if (node.matches('.full, .desktopClient')) {
        return;
    }

    const origin = windowBounds(node);
    const { width, height } = node.getBoundingClientRect();
    const x = left ?? parseFloat(origin.left);
    const y = top ?? parseFloat(origin.top);

    node.style.left =
        snapWindowEdge(Math.max(0, Math.min(workspace.clientWidth - width, x))) + 'px';
    node.style.top =
        snapWindowEdge(Math.max(0, Math.min(workspace.clientHeight - height, y))) + 'px';

    if (left !== undefined) {
        windowPositions.set(node, { left: node.style.left, top: node.style.top });
    } else if (!windowPositions.has(node)) {
        windowPositions.set(node, { left: origin.left, top: origin.top });
    }
}

/**
 * Captures both the visible bounds and the user's preferred window size
 * before a drag. The two may differ on a small desktop.
 * @param {HTMLElement} node Window being moved or resized.
 * @returns {object} Starting position and size in desktop pixels and CSS bounds.
 */
function dragBounds(node) {
    return {
        left: parseFloat(node.style.left),
        top: parseFloat(node.style.top),
        width: node.offsetWidth,
        height: node.offsetHeight,
        normal: windowBounds(node),
    };
}

/**
 * Keeps the preferred position along axes that returned to their starting
 * point. Clicking a constrained title or edge must leave Restore unchanged.
 * @param {HTMLElement} node Window being moved or resized.
 * @param {object} start Visible and preferred bounds at pointer down.
 */
function rememberDrag(node, start) {
    const { left, top } = node.style;

    windowPositions.set(node, {
        left: parseFloat(left) === start.left ? start.normal.left : left,
        top: parseFloat(top) === start.top ? start.normal.top : top,
    });
}

/**
 * Applies a PM frame or dialog size. Keep the same bounds on the frozen
 * owner and the live frame that replaces it when the modal loop returns.
 * @param {object} task Desktop session.
 * @param {object} data Outer size, optional owner depth and centering policy.
 */
function fitWindow(task, data) {
    const state = data.depth && task.owners.find((item) => item.depth === data.depth);
    const node = data.depth ? state?.view : task.node;

    if (!node || !(data.width > 0 && data.height > 0)) {
        return;
    }

    if (data.requested && !state) {
        node.style.setProperty('--requested-width', data.width + 'px');
        node.style.setProperty('--requested-height', data.height + 'px');
    }

    node.style.width = data.width + 'px';
    node.style.height = data.height + 'px';

    if (data.center === false || state) {
        placeWindow(node);
    } else {
        fitWorkspace(node);

        const owner = task.owners.at(-1)?.view || workspace;
        const box = owner.getBoundingClientRect();
        const target = node.getBoundingClientRect();
        const area = workspace.getBoundingClientRect();

        placeWindow(
            node,
            box.left - area.left + (box.width - target.width) / 2,
            box.top - area.top + (box.height - target.height) / 2,
        );
    }

    if (state) {
        state.bounds = windowBounds(node);
    }
}

/**
 * Keeps visible frames inside the available area after a workspace resize.
 * @param {object} task Session with any number of suspended owners.
 */
function fitTask(task) {
    placeWindow(task.node);

    for (const { view } of task.owners) {
        if (view) {
            placeWindow(view);
        }
    }
}

// Each grip shares the same drag logic. Compass letters select the moving edges.
const resizeDirections = {
    corner: 'se',
    right: 'e',
    bottom: 's',
    top: 'n',
    left: 'w',
    topLeft: 'nw',
    topRight: 'ne',
    bottomLeft: 'sw',
};

/**
 * Captures a resize drag outside the guest's input queue.
 * @param {object} task Desktop session whose outer size changes.
 * @param {string} edge Border that owns the gesture.
 * @returns {HTMLElement} Transparent hit area in the window frame.
 */
function resizeGrip(task, edge) {
    const { node } = task;
    const grip = document.createElement('div');
    const direction = resizeDirections[edge];
    const pauseMS = 120; // Let a held grip settle for several display frames before repainting.

    let drag = null;
    let pauseTimer;

    grip.className = 'resizeGrip ' + edge;

    /**
     * Saves the initial size so reversing a drag also works at the limits.
     * @param {PointerEvent} event Primary press on this border.
     */
    function begin(event) {
        const primaryButton = 0; // Pointer Events uses the main mouse button for resize drags.

        if (event.button !== primaryButton || !event.isPrimary || drag || task.frame.resizing) {
            return;
        }

        event.preventDefault();
        setActive(task);
        grip.setPointerCapture(event.pointerId);

        task.frame.resizing = true;

        window.addEventListener('blur', finish);

        drag = {
            id: event.pointerId,
            x: event.clientX,
            y: event.clientY,
            ...dragBounds(node),
        };
    }

    /**
     * Requests a guest repaint when the pointer stops but the grip stays down.
     * Continuous motion keeps the previous pixels without a WM_SIZE per move.
     */
    function settle() {
        if (drag && node.isConnected) {
            task.frame.resizeSettled = true;

            sendTo(task, 'measureClient');
        }
    }

    /**
     * Moves the frame immediately and restarts the stationary pointer timer.
     * @param {PointerEvent} event Current or final position in CSS pixels.
     */
    function resize(event) {
        if (event.pointerId !== drag?.id || !grip.offsetWidth) {
            return;
        }

        const dx = Math.round(event.clientX - drag.x);
        const dy = Math.round(event.clientY - drag.y);
        const right = drag.left + drag.width;
        const bottom = drag.top + drag.height;

        // Read the actual CSS minimum after layout to keep the opposite edge still.
        if (direction.includes('w')) {
            node.style.width = Math.max(0, Math.min(drag.width - dx, right)) + 'px';
            node.style.left = snapWindowEdge(Math.max(0, right - node.offsetWidth)) + 'px';
        } else if (direction.includes('e')) {
            node.style.width =
                Math.max(0, Math.min(drag.width + dx, workspace.clientWidth - drag.left)) + 'px';
        }

        if (direction.includes('n')) {
            node.style.height = Math.max(0, Math.min(drag.height - dy, bottom)) + 'px';
            node.style.top = snapWindowEdge(Math.max(0, bottom - node.offsetHeight)) + 'px';
        } else if (direction.includes('s')) {
            node.style.height =
                Math.max(0, Math.min(drag.height + dy, workspace.clientHeight - drag.top)) + 'px';
        }

        rememberDrag(node, drag);
        clearTimeout(pauseTimer);

        task.frame.resizeSettled = false;
        pauseTimer = setTimeout(settle, pauseMS);
    }

    /**
     * Restores the original CSS size for unchanged axes, including canceled drags.
     * @param {PointerEvent|FocusEvent} event Release, cancellation, capture loss or window blur.
     */
    function finish(event) {
        if (!drag || (event.type !== 'blur' && drag.id !== event.pointerId)) {
            return;
        }

        if (node.offsetWidth === drag.width) {
            node.style.width = drag.normal.width;
        }

        if (node.offsetHeight === drag.height) {
            node.style.height = drag.normal.height;
        }

        const { id } = drag;

        clearTimeout(pauseTimer);

        drag = null;
        task.frame.resizing = false;
        task.frame.resizeSettled = false;

        window.removeEventListener('blur', finish);

        if (grip.hasPointerCapture(id)) {
            grip.releasePointerCapture(id);
        }

        if (node.isConnected) {
            sendTo(task, 'measureClient');
        }
    }

    grip.onpointerdown = begin;
    grip.onpointermove = resize;
    grip.onpointerup = (event) => {
        resize(event);
        finish(event);
    };
    grip.onlostpointercapture = finish;
    grip.onpointercancel = finish;

    return grip;
}

/**
 * Creates a labeled launcher with the program's icon.
 * @param {string} name Visible application name.
 * @param {string} key Catalog identifier.
 * @returns {HTMLButtonElement} Unattached task button.
 */
function taskButton(name, key) {
    const button = document.createElement('button');
    const icon = document.createElement('img');
    const label = document.createElement('span');

    if (downloads?.optional(key)) {
        icon.src = 'icons/' + key + '.png';
    } else {
        icon.src = key === 'vpIDE' ? 'vp.svg' : key ? 'demos/launcher/' + key + '.png' : 'logo.svg';
    }

    icon.alt = '';
    label.textContent = name;

    button.append(icon, label);

    button.title = name;

    return button;
}

/**
 * Opens a desktop frame for a program or a secondary guest window.
 * An independent DosStartSession request gets its own CPU and drive.
 * @param {string|null} key Catalog program or null for a selected file.
 * @param {object} [options] Guest files, existing launch progress or a frame owner.
 */
function launch(
    key,
    {
        file,
        inputs,
        options,
        installed,
        owner,
        handle,
        kit,
        start,
        family,
        progress,
        live,
        command,
    } = {},
) {
    closeMenus();

    byId('notice').hidden = true;

    //each independent launch reserves a separate CPU
    if (!owner && new Set([...sessions.values()].map((task) => task.engine)).size >= 8) {
        progress?.finish();
        report(
            local(
                'Close a window before starting another program.',
                'Bitte zuerst ein Fenster schliessen.',
            ),
        );

        return;
    }

    const name =
        owner?.button.title || installed?.title || file?.name || start?.name || catalog[key];
    const node = document.createElement('section');
    const frame = document.createElement('iframe');
    const button = taskButton(name, key);
    const engine = owner?.engine || {
        host: node,
        frames: new Set(),
        revision: installed?.revision,
        member: installed?.member,
        live,
        command,
    };

    live?.attach(engine);

    const task = {
        node,
        frame,
        button,
        key,
        file,
        inputs,
        options,
        installed,
        engine,
        //only guest-created windows share style, never two independent launches
        family: owner?.family || family || { style: stylePicker.value },
        kit,
        installation: key === 'pmview' && kit ? downloads.prepareTrial(kit) : null,
        start,
        owners: [],
        ready: false,
        progress: owner ? null : progress || new LaunchProgress(name),
    };

    task.progress?.update('loading');

    frame.ownerViews = new Map();
    frame.engine = engine;

    engine.frames.add(frame);

    frame.compiledModule = compiledModule;
    frame.handle = handle;

    node.className = 'window starting';
    frame.title = name;

    button.setAttribute('aria-busy', 'true');

    if (key === 'vpIDE') {
        node.classList.add('vpWindow');
    } else if (installed?.terminal) {
        frame.installedTerminal = true;

        node.classList.add('vioWindow');
    }

    pmSession(frame, key === 'vpIDE' ? 'session.html#vp' : 'session.html#desktop');

    node.append(frame);

    for (const edge of Object.keys(resizeDirections)) {
        node.append(resizeGrip(task, edge));
    }

    workspace.append(node);

    const offset = (sessions.size % 6) * 26;

    placeWindow(
        node,
        (workspace.clientWidth - node.offsetWidth) / 2 + offset,
        (workspace.clientHeight - node.offsetHeight) / 2 + offset,
    );
    sessions.set(frame.contentWindow, task);
    byId('tasks').append(button);

    button.onclick = () => (active === task ? minimize(task) : setActive(task));

    setActive(task);

    return task;
}

/**
 * Starts a single selected program with its DLLs and documents already on
 * its drive. A standalone IPF book opens in a separate reader, even while
 * another program has focus.
 * @param {FileList|File[]} files Files explicitly selected or dropped by the user.
 * @param {object} [options] Archive member, folder mode, private launcher arguments and virtual directory.
 */
function openFiles(files, options) {
    const selected = Array.from(files);
    const libraries = selected.filter((file) => /\.dll$/i.test(file.name));
    const programs = selected.filter((file) => /\.(exe|zip)$/i.test(file.name));
    const documents = selected.filter(
        (file) => !/\.(exe|zip|dll|ttf|otf|ttc|otc|fnt)$/i.test(file.name),
    );

    if (libraries.length && programs.length !== 1) {
        report(
            local('Select one program with its DLLs.', 'Ein Programm mit seinen DLLs auswählen.'),
        );

        return;
    }

    for (const file of selected) {
        if (/\.dll$/i.test(file.name)) {
            continue;
        }

        if (/\.(ttf|otf|ttc|otc|fnt)$/i.test(file.name)) {
            fontFile = file;

            report(local('Font for new windows', 'Schrift für neue Fenster') + ' · ' + file.name);
        } else if (/\.(exe|zip)$/i.test(file.name)) {
            const inputs = programs.length === 1 ? [...libraries, ...documents] : libraries;

            launch(null, { file, inputs, options });
        } else if (programs.length === 1) {
            continue;
        } else if (/\.(hlp|inf)$/i.test(file.name)) {
            launch(null, { file });
        } else if (active) {
            sendTo(active, 'document', { file });
        } else {
            report(local('Open a program first.', 'Zuerst ein Programm öffnen.'));
        }
    }
}

/**
 * Sends desktop theme and language settings to a running guest.
 */
function preferences(task) {
    sendTo(task, 'preferences', { style: task.family.style, language: language.value });
}

/**
 * Shares a system-menu change with the other frames of this launch, including
 * independent DosStartSession children. Later children inherit this choice.
 * @param {object} source Task requesting the change.
 * @param {string} style Desktop theme identifier.
 */
function styleApplication(source, style) {
    if (
        style === source.family.style ||
        !Array.from(stylePicker.options).some((o) => o.value === style)
    ) {
        return;
    }

    source.family.style = style;

    for (const task of sessions.values()) {
        if (task !== source && task.family === source.family) {
            preferences(task);
        }
    }
}

/** Applies an explicit desktop-wide style choice to every application. */
function styleDesktop() {
    for (const task of sessions.values()) {
        task.family.style = stylePicker.value;
    }

    updateDesktop();
}

/**
 * Applies the selected language and theme to open windows.
 */
function updateDesktop() {
    closeMenus();

    document.body.className = stylePicker.value;
    document.documentElement.lang = language.value;
    byId('switch').title = local('Window list', 'Fensterliste');

    byId('switch').setAttribute('aria-label', byId('switch').title);

    for (const node of document.querySelectorAll('[data-de]')) {
        node.dataset.en ??= node.textContent;
        node.textContent = local(node.dataset.en, node.dataset.de);
    }

    downloads?.refreshLabels();

    for (const task of sessions.values()) {
        preferences(task);
    }
}

/**
 * Reveals the first painted frame with any startup dialogs. A background
 * session must leave the foreground task and its keyboard focus alone.
 * @param {object} task Session whose first client layout is complete.
 */
function presentTask(task) {
    const { node, button, frame } = task;

    if (!node.classList.contains('starting')) {
        return;
    }

    task.progress?.finish();

    task.progress = null;

    node.classList.remove('starting');
    button.removeAttribute('aria-busy');

    for (const { view } of task.owners) {
        view?.classList.remove('starting');
    }

    if (task === active && !openMenu && !node.hidden) {
        frame.focus();
        sendTo(task, 'active', { selected: true, firstPaint: true });
    }
}

/**
 * Starts a session after its runtime and any installer worker are ready.
 * Older clients and browsers without workers receive the original installer.
 * @param {object} task One desktop session.
 * @param {boolean} acceptsTrialFiles Whether the session accepts unpacked files.
 * @returns {Promise<void>} Resolves once started or if the frame already closed.
 */
async function startSession(task, acceptsTrialFiles) {
    const files = acceptsTrialFiles && task.installation ? await task.installation : null;

    if (sessions.get(task.frame.contentWindow) !== task) {
        return;
    }

    sendTo(task, 'start', {
        key: task.key,
        file: task.file,
        inputs: task.inputs,
        options: task.options,
        installed: task.installed,
        font: fontFile,
        kit: files ? null : task.kit,
        trial: files,
        start: task.start,
    });

    if (downloads?.optional(task.key)) {
        task.kit = null;
    }

    task.installation = null;
    task.start = null;
    task.installed = null;
    task.file = null;
    task.inputs = null;
    task.options = null;
}

/**
 * Handles window management requests from known sessions.
 * @param {MessageEvent} event Frame message with a session-specific payload.
 */
function onSessionMessage(event) {
    const task = sessions.get(event.source);

    if (!task || event.origin !== window.origin) {
        return;
    }

    const data = event.data;
    const { node, frame, button } = task;

    switch (data.type) {
        case 'ready':
            if (task.ready) {
                return;
            }

            task.ready = true;

            task.progress?.update(
                task.kit || /\.zip$/i.test(task.file?.name) ? 'unpacking' : 'starting',
            );

            // A cached session from an earlier deployment has no first-paint signal.
            if (!data.deferred) {
                presentTask(task);
            }

            preferences(task);
            sendTo(task, 'active', { selected: task === active });
            startSession(task, data.acceptsTrialFiles);

            break;

        case 'starting':
            task.progress?.update('starting');

            break;

        case 'present':
            presentTask(task);

            break;

        case 'audioOnly':
            task.audioOnly = true;

            task.progress?.finish();

            task.progress = null;

            button.removeAttribute('aria-busy');

            button.title = local('Stop playback', 'Wiedergabe stoppen') + ' · ' + frame.title;
            button.onclick = () => dispose(task);

            if (task === active) {
                minimize(task);
            } else {
                hideTask(task);
            }

            break;

        case 'ideKit':
            if (task.key === 'vpIDE') {
                vpLauncher.prepared(data.kit);
            }

            break;

        case 'ideReady':
            if (task.key === 'vpIDE') {
                vpLauncher.started(task);

                task.kit = null;
            }

            break;

        case 'workspacePrompt':
            void openCommand(task);

            break;

        case 'commandProgram':
            void openCommand(task, data.name);

            break;

        case 'terminalHelp':
            if (
                (task.engine.revision !== undefined || task.engine.command) &&
                data.book?.data instanceof Uint8Array
            ) {
                openFiles([new File([data.book.data], data.book.name)]);
            }

            break;

        case 'runBuilt':
            if (
                task.key === 'vpIDE' &&
                data.exe instanceof Uint8Array &&
                data.exe.length <= builtProgramBytes
            ) {
                launch(null, { file: new File([data.exe], 'MAIN.EXE') });
            }

            break;

        case 'applicationStyle':
            styleApplication(task, data.style);

            break;

        case 'newSession': {
            const { input, launches } = data.start;

            for (const program of launches) {
                if (program.error) {
                    report(program.error);
                } else if (program.member && task.engine.live) {
                    const live = task.engine.live;
                    const installed = { member: program.member, title: program.name };

                    if (!launch(null, { installed, live })) {
                        live.raw(['liveDesktop', 'close', program.member, false]);
                    }
                } else if (program.find) {
                    const name = local('Find Objects', 'Objekte suchen');

                    //a shell window receives no program, document bytes or DLLs
                    launch(null, { start: { name, find: program.find }, family: task.family });
                } else {
                    launch(task.key, { start: { ...program, input }, family: task.family });
                }
            }

            break;
        }

        case 'frame': {
            //WinSetFocus can return to a live window in the same guest process
            const existing = [...sessions.values()].find(
                (other) => other.engine === task.engine && other.frame.handle === data.handle,
            );

            if (existing) {
                if (data.refresh) {
                    sendTo(existing, 'snapshot');
                }

                setActive(existing);
            } else {
                launch(task.key, { owner: task, handle: data.handle });
            }

            break;
        }

        case 'activate':
            if (task !== active || openMenu) {
                setActive(task, false);
            }

            break;

        case 'title':
            button.lastChild.textContent = data.title;
            button.title = frame.title = data.title;

            if (data.compiling === true) {
                button.setAttribute('aria-busy', 'true');
            } else if (data.compiling === false) {
                button.removeAttribute('aria-busy');
            }

            break;

        case 'move':
            if (!node.classList.contains('full')) {
                if (data.first) {
                    task.moveStart = dragBounds(node);
                }

                //a cached session may still report motion relative to the last event
                placeWindow(
                    node,
                    data.left ?? parseFloat(node.style.left) + data.dx,
                    data.top ?? parseFloat(node.style.top) + data.dy,
                );

                if (task.moveStart) {
                    rememberDrag(node, task.moveStart);
                }

                if (data.last) {
                    task.moveStart = null;
                }
            }

            break;

        case 'modal':
            updateOwners(task, data.depth);

            break;

        case 'bounds':
            node.classList.toggle('fixedDialog', data.fixed);
            node.classList.toggle('guestScreen', data.screen);
            node.classList.toggle('verticalBar', data.verticalBar);
            node.classList.toggle('desktopClient', !!data.placement);

            if (data.placement) {
                node.dataset.clientWidth = String(data.placement.width);
                node.dataset.clientHeight = String(data.placement.height);

                node.classList.remove('compact');
            }

            if (!data.fixed && !data.screen) {
                placeWindow(node);
            }

            break;

        case 'toolbar':
            node.style.setProperty('--toolbar-width', data.width + 'px');
            placeWindow(node);

            break;

        case 'display':
            node.classList.toggle('workerDisplay', data.width > 0 && data.height > 0);

            node.style.setProperty('--display-width', data.width + 'px');
            node.style.setProperty('--display-height', data.height + 'px');
            placeWindow(node);

            break;

        case 'framePosition': {
            // PM positions a frame relative to the space left after its own resize.
            fitWorkspace(node);

            const { width, height } = node.getBoundingClientRect();

            placeWindow(
                node,
                (workspace.clientWidth - width) * data.left,
                (workspace.clientHeight - height) * data.top,
            );

            break;
        }

        case 'fit':
            fitWindow(task, data);

            if (data.fitID !== undefined) {
                sendTo(task, 'measureClient', { fitID: data.fitID });
            }

            break;

        case 'maximize':
            node.classList.toggle('full', data.full);
            placeWindow(node);

            break;

        case 'minimize':
            minimize(task);
            break;

        case 'close':
            dispose(task, !data.discard);
            break;

        case 'endSession':
            for (const other of [...sessions.values()]) {
                if (other.engine === task.engine) {
                    dispose(other);
                }
            }

            break;

        case 'drop':
            openFiles(data.files);
            break;

        case 'switch':
            switchTasks();
            break;

        case 'error':
            for (const other of [...sessions.values()]) {
                if (other.engine === task.engine) {
                    dispose(other);
                }
            }

            report(data.message);
            break;
    }
}

/**
 * Builds the window list from the current desktop sessions.
 */
function switchTasks() {
    const list = byId('windowList');

    list.replaceChildren();

    for (const task of sessions.values()) {
        const entry = taskButton(task.button.title, task.key);

        entry.onclick = () => (task.audioOnly ? dispose(task) : setActive(task));

        list.append(entry);
    }

    if (!sessions.size) {
        list.textContent = local('No windows', 'Keine Fenster');
    }

    toggleMenu(byId('switch'), byId('windows'));
}

/**
 * Displays a desktop status message.
 */
function report(text) {
    byId('notice').textContent = text;
    byId('notice').hidden = false;
}

/**
 * Refreshes the desktop clock using the host's current time.
 */
function updateClock() {
    const time = new Date();

    byId('clock').textContent = time.toTimeString().slice(0, 5);
}

/**
 * Opens the task switcher or returns keyboard focus to the active window.
 */
function handleKeys(event) {
    if (event.ctrlKey && event.key === 'Escape') {
        event.preventDefault();
        switchTasks();
    } else if (event.key === 'Escape' && openMenu) {
        const target = active?.frame || openMenu.button;

        closeMenus();
        target.focus();
    }
}

/**
 * Loads the demo manifest and places available shortcuts in their program groups.
 */
async function init() {
    if (pmOpenDemo()) {
        return;
    }

    // Compile in parallel with the desktop icons and session scripts.
    if (!offlineKit) {
        void Promise.allSettled([
            compiledModule('vendor/pm.wasm'),
            compiledModule('vendor/cpu.wasm'),
        ]);
    }

    const response = await pmRead('demos/index.json');

    if (!response.ok) {
        throw new Error('Missing web demo manifest');
    }

    const demos = await response.json();

    demos.pmview = response.headers.get('X-PM-View') === '1';

    downloads?.init(response, demos);

    for (const [key, name] of Object.entries(catalog)) {
        const optional = downloads?.optional(key);

        if (!demos[key] && !optional) {
            continue;
        }

        const own = ['bitmapViewer', 'fileBrowser', 'editor', 'mixomat'].includes(key);
        const section = own ? 'entries' : 'otherApps';
        const shortcuts = own ? 'bratschiShortcuts' : 'otherShortcuts';

        for (const group of [shortcuts, section]) {
            const button = taskButton(name, key);

            button.dataset.program = key;

            if (optional) {
                button.title = downloads.label(key);
                button.onclick = () => downloads.open(key);
            } else {
                button.onclick = () => launch(key);
            }

            byId(group).append(button);
        }
    }

    byId('appDivider').hidden = byId('entries').childElementCount === 0;

    void workplace.refresh();
    await vpLauncher.init(response);

    //a private offline launcher can supply local File objects before startup
    if (location.protocol === 'file:' && offlineKit?.startFiles?.length) {
        const files = offlineKit.startFiles;
        const options = offlineKit.startOptions;

        delete offlineKit.startFiles;
        delete offlineKit.startOptions;
        openFiles(files, options);

        return;
    }

    if (location.hash === '#vp-ide') {
        return vpLauncher.open();
    }

    const requested = new URLSearchParams(location.search).get('launch');

    if (window === window.top && Object.hasOwn(catalog, requested)) {
        document.title = catalog[requested] + ' · ' + document.title;

        if (downloads?.optional(requested)) {
            return downloads.open(requested, { fromLink: true });
        }

        if (demos[requested]) {
            return launch(requested);
        }
    }

    const initial = preparedLinks.get(location.hash) || 'bitmapViewer';

    if (demos[initial]) {
        launch(initial);
    }
}

window.addEventListener('message', onSessionMessage);
window.addEventListener('keydown', handleKeys);

/** Refit dialogs even when the launcher changes the workspace without resizing the page. */
function fitDesktop() {
    for (const task of sessions.values()) {
        if (!task.node.hidden) {
            fitTask(task);
        }
    }
}

/**
 * Opens the selected ZIP as a folder. The picker can return unrelated files
 * despite its accept filter. Keep the current desktop intact on cancellation.
 * @param {Event} event Change event from the archive picker.
 */
function selectZipFolder(event) {
    const [archive] = event.target.files;

    event.target.value = '';

    if (!archive) {
        return;
    }

    if (!/\.zip$/i.test(archive.name)) {
        report(local('Choose a ZIP file.', 'Eine ZIP-Datei auswählen.'));

        return;
    }

    openFiles([archive], { zipFolder: true });
}

new ResizeObserver(fitDesktop).observe(workspace);

window.ondragover = (event) => event.preventDefault();
window.ondrop = (event) => {
    event.preventDefault();
    openFiles(event.dataTransfer.files);
};
byId('launch').onclick = () => {
    closeMenus();
    byId('file').click();
};
byId('openZipFolder').onclick = () => {
    closeMenus();
    byId('zipFolder').click();
};
byId('zipFolder').onchange = selectZipFolder;
byId('openHelp').onclick = () => {
    closeMenus();
    byId('helpFiles').click();
};
byId('helpFiles').onchange = byId('file').onchange = (event) => {
    openFiles(event.target.files);

    event.target.value = '';
};

byId('start').onclick = () => toggleMenu(byId('start'), byId('programs'));
byId('switch').onclick = switchTasks;
byId('showDesktop').onclick = showDesktop;
stylePicker.onchange = styleDesktop;
language.onchange = updateDesktop;
byId('notice').onclick = () => {
    byId('notice').hidden = true;
};

updateClock();
setInterval(updateClock, 10000);
updateDesktop();
init().catch((error) => report(String(error)));
