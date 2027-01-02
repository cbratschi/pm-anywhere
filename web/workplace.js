'use strict';

/**
 * Opens the origin's shared drive. The small shortcut catalog and the
 * binary snapshot have separate keys so a desktop visit reads no guest files.
 * @returns {Promise<IDBDatabase>} Browser-local storage for installed programs.
 */
function openWorkplaceStore() {
    return new Promise((resolve, reject) => {
        const request = indexedDB.open('pm-anywhere-workplace');

        request.onupgradeneeded = () => request.result.createObjectStore('drive');
        request.onsuccess = () => resolve(request.result);
        request.onerror = () => reject(request.error);
    });
}

/**
 * Reads a consistent revision or saves one completed guest. Comparing inside
 * the write transaction prevents an older tab from overwriting newer files.
 * @param {boolean} includeDrive Load guest bytes only for an explicit action.
 * @param {object} [change] Expected revision and replacement drive with shortcuts.
 * @returns {Promise<object>} Catalog, revision and optionally the shared C: image.
 */
async function workplaceStorage(includeDrive, change) {
    const db = await openWorkplaceStore();
    const initialRevision = 0; // No committed guest drive yet.

    try {
        return await new Promise((resolve, reject) => {
            const transaction = db.transaction('drive', change ? 'readwrite' : 'readonly');
            const store = transaction.objectStore('drive');
            const catalog = store.get('catalog');
            const volume = includeDrive && !change ? store.get('volume') : null;

            let result;
            let conflict;

            /** Commits the catalog and drive together or leaves both untouched. */
            catalog.onsuccess = () => {
                result = catalog.result || { revision: initialRevision, programs: [] };

                if (!change) {
                    return;
                }

                if (change.revision !== result.revision) {
                    conflict = new Error(
                        local(
                            'Another tab changed shared C:. Your changes were not saved. Reopen the drive.',
                            'Ein anderer Tab hat C: geändert. Änderungen nicht gespeichert. Laufwerk erneut öffnen.',
                        ),
                    );

                    transaction.abort();

                    return;
                }

                result = { revision: result.revision + 1, programs: change.programs };

                store.put(result, 'catalog');
                store.put(change.system, 'volume');
            };

            transaction.onabort = () => reject(conflict || transaction.error);

            /** Report success only after both writes are durable to this browser. */
            transaction.oncomplete = () => {
                if (volume && result.revision !== initialRevision && !volume.result) {
                    reject(new Error(local('Shared C: is missing.', 'Gemeinsames C: fehlt.')));

                    return;
                }

                resolve({ ...result, system: volume?.result || change?.system });
            };
        });
    } finally {
        db.close();
    }
}

/**
 * Creates an idle guest engine only while browsing shared C:. The browser
 * never decodes OS/2 profiles, associations or executable headers itself.
 * @returns {Promise<HTMLIFrameElement>} Hidden same-origin controller.
 */
function workplaceInspector() {
    return new Promise((resolve, reject) => {
        const frame = document.createElement('iframe');

        /** Trust only this frame's boot or failure notification. */
        function ready(event) {
            if (event.source !== frame.contentWindow || event.origin !== window.origin) {
                return;
            }

            const { type, message } = event.data;

            if (type === 'ready' || type === 'error') {
                window.removeEventListener('message', ready);

                if (type === 'ready') {
                    resolve(frame);
                } else {
                    frame.remove();
                    reject(new Error(message));
                }
            }
        }

        frame.hidden = true;
        frame.engine = { host: frame, frames: new Set([frame]) };
        frame.compiledModule = compiledModule;
        frame.title = local('Shared drive', 'Gemeinsames Laufwerk');

        window.addEventListener('message', ready);
        pmSession(frame, 'session.html#desktop');
        document.body.append(frame);
    });
}

/**
 * Reads the packaged VP distribution for OS/2 commands on a virtual drive.
 * The guest compiler checks the archive before it builds PM Cmd.
 */
async function commandArchive() {
    const response = await pmRead('pascal/vp21b279.zip', { mode: 'same-origin' });

    if (!response.ok) {
        throw new Error('PM Cmd — Virtual Pascal HTTP ' + response.status);
    }

    return new Uint8Array(await response.arrayBuffer());
}

/**
 * Owns the installed application group and the shared drive dialog.
 * All guest labels are plain text. A caller must select a live object
 * on this drive. The experimental live desktop has a separate command policy.
 * @returns {object} Startup, completion and failure callbacks for the desktop.
 */
function createWorkplace() {
    const allowLive = new URLSearchParams(location.search).get('liveDesktop') === '1';

    let live;

    const dialog = byId('systemDialog');
    const files = byId('systemFiles');
    const name = byId('systemName');
    const handler = byId('systemHandler');
    const status = byId('systemStatus');
    const inputs = byId('systemInputs');
    const open = byId('systemOpen');
    const register = byId('systemRegister');
    const add = byId('systemImport');
    const promptButton = byId('systemPrompt');
    const get = byId('systemGet');
    const offer = byId('systemOffer');
    const occupied = () =>
        local('Close the shared C: program first.', 'Zuerst das Programm auf C: schliessen.');

    let installer;
    let download;
    let inspector;
    let state;
    let activeDrive = false;
    let pending = false;
    let programs = [];

    /** Routes a diagnostic to the active picker or the main desktop. */
    function warning(error) {
        if (dialog.open) {
            status.textContent = String(error);
        } else {
            report(String(error));
        }
    }

    /** Keeps a dynamically created drive label in sync with the desktop language. */
    function label(node, english, german) {
        node.dataset.en = english;
        node.dataset.de = german;
        node.textContent = local(english, german);
    }

    /** Replaces only registered items, preserving the built-in desktop. */
    function display(entries) {
        const heading = byId('installedTitle');
        const together = allowLive && entries.some((program) => !program.terminal);
        const mixed = together && entries.some((program) => program.terminal);

        //keep icons aligned with adjacent columns when one label covers the group
        if (mixed) {
            label(heading, 'Installed', 'Installiert');
        } else if (together) {
            label(heading, 'Installed · Live C:', 'Installiert · Live C:');
        } else {
            label(heading, 'Installed · Shared C:', 'Installiert · Gemeinsames C:');
        }

        for (const id of ['installedShortcuts', 'installedPrograms']) {
            const group = byId(id);

            group.replaceChildren();

            for (const program of entries) {
                const button = taskButton(program.title);

                if (mixed || id === 'installedPrograms') {
                    const scope = document.createElement('small');

                    if (allowLive && !program.terminal) {
                        label(scope, 'Live C:', 'Live C:');
                    } else {
                        label(scope, 'Shared C:', 'Gemeinsames C:');
                    }

                    button.append(scope);
                }

                button.title = program.title + ' — ' + program.executable;
                button.onclick = () => start(program);

                group.append(button);
            }
        }
    }

    /** Loads just the catalog on an ordinary desktop visit. */
    async function refresh() {
        try {
            const saved = await workplaceStorage(false);

            display(saved.programs);
        } catch {
            // Storage restrictions must not prevent transient applications.
        }
    }

    /** Checks whether the clicked task may acquire this desktop's shared drive. */
    async function start(program, document = '') {
        const share = allowLive && !program.terminal && !document;

        if (activeDrive && share && live?.ready) {
            const installed = {
                key: program.key,
                title: program.title,
                revision: live.revision,
                document,
            };

            launch(null, { installed, live });

            return;
        }

        if (activeDrive) {
            warning(occupied());

            return;
        }

        activeDrive = true;

        try {
            const current = state || (await workplaceStorage(true));

            if (!current.system && !program.prompt) {
                throw new Error(local('Reopen shared C:.', 'C: erneut öffnen.'));
            }

            if (dialog.open) {
                dialog.close();
            }

            const installed = {
                system: current.system,
                revision: current.revision,
                key: program.key,
                mode: program.prompt ? 'prompt' : undefined,
                document,
                commands: !share,
                title: program.title,
                terminal: program.terminal,
            };

            if (!share) {
                installed.commandArchive = await commandArchive();
            }

            live = share ? liveWorkplace(current.revision) : null;

            if (!launch(null, { installed, live })) {
                activeDrive = false;
                live = null;
            }
        } catch (error) {
            activeDrive = false;
            live = null;

            warning(error);
        }
    }

    /** Saves the drive once, after every participant completes cleanly. */
    async function finish(engine, completed) {
        try {
            const group = live;

            live = null;

            const final = group?.raw?.(['liveDesktop', 'finish', completed]);

            if (completed) {
                const update = group ? final : engine.invoke(null, ['saveWorkplace']);

                if (!update) {
                    return;
                }

                if (update.interrupted) {
                    warning(
                        local(
                            'A program was interrupted. Shared C: kept its last saved contents.',
                            'Ein Programm wurde abgebrochen. C: behält den letzten gespeicherten Stand.',
                        ),
                    );

                    return;
                }

                if (typeof update === 'string') {
                    throw new Error(update);
                }

                const saved = await workplaceStorage(false, {
                    revision: group?.revision ?? engine.revision,
                    ...update,
                });

                display(saved.programs);
            }
        } catch (error) {
            warning(error);
            await refresh();
        } finally {
            activeDrive = false;
        }
    }

    /** Sends one data-only operation through the same runtime as native. */
    function inspect(options, ...pairs) {
        const result = inspector.engine.invoke(null, [
            'workplace',
            { system: state.system, ...options },
            ...pairs,
        ]);

        if (typeof result === 'string') {
            throw new Error(result);
        }

        return result;
    }

    /** Updates program naming and discards handler choices for other files. */
    function select() {
        const executable = /\.exe$/i.test(files.value);

        programs = [];
        open.disabled = !files.value || pending;
        register.disabled = !executable || pending;
        byId('systemRegistration').hidden = !executable;
        byId('systemHandlers').hidden = true;
        name.value = files.value
            .split('\\')
            .pop()
            .replace(/\.exe$/i, '');
        status.textContent = '';

        handler.replaceChildren();
    }

    /** Fills the picker with original guest paths after an import or reboot. */
    function list(selected = files.value) {
        const listing = inspect({ catalog: downloads?.hasInstallers() });
        const rows = listing.files;

        installer = listing.installer;
        byId('systemCatalog').hidden = !installer;

        if (installer?.setup) {
            label(offer, '4OS/2 requires ' + installer.name, '4OS/2 benötigt ' + installer.name);
            label(get, 'Set up WarpIN…', 'WarpIN einrichten…');
        } else if (installer) {
            label(offer, 'WarpIN · ' + installer.name, 'WarpIN · ' + installer.name);
            label(get, 'Install 4OS/2…', '4OS/2 installieren…');
        }

        files.replaceChildren();

        for (const path of rows) {
            files.add(new Option(path, path, false, path === selected));
        }

        select();
    }

    /** Disables conflicting changes until the browser transaction completes. */
    async function edit(operation) {
        if (pending) {
            return;
        }

        pending = true;
        get.disabled =
            promptButton.disabled =
            add.disabled =
            open.disabled =
            register.disabled =
            files.disabled =
                true;
        status.textContent = local('Reading shared C:…', 'Gemeinsames C: wird gelesen…');

        try {
            return await operation();
        } catch (error) {
            warning(error);
        } finally {
            pending = false;
            get.disabled = !inspector || !installer;
            promptButton.disabled = add.disabled = files.disabled = !inspector;
            open.disabled = !files.value || !inspector;
            register.disabled = !/\.exe$/i.test(files.value) || !inspector;

            if (!dialog.open) {
                release();
            }
        }
    }

    /** Commits one explicit change and rebuilds both views from the result. */
    async function change(options, pairs, selected) {
        const update = inspect(options, ...pairs);

        state = await workplaceStorage(false, { revision: state.revision, ...update });

        display(state.programs);
        list(selected);
    }

    /** Requests just the current step. Closing the window cancels staging. */
    async function getInstaller() {
        const item = installer;

        status.textContent = local('Verifying download…', 'Download wird geprüft…');

        let archive;

        download = new AbortController();

        try {
            archive = await downloads.installer(item, download.signal);
        } catch (error) {
            if (download.signal.aborted) {
                return;
            }

            throw error;
        } finally {
            download = null;
        }

        if (!dialog.open) {
            return;
        }

        const { change, selected } = inspect({ installer: item.key, archive });

        if (typeof change === 'string') {
            throw new Error(change);
        }

        state = await workplaceStorage(false, { revision: state.revision, ...change });

        display(state.programs);
        list(selected);

        return selected;
    }

    /** Bounds browser allocations before reading selected files into Wasm. */
    async function importFiles(chosen) {
        // Match the portable file and volume limits in internal/drivequota.
        const fileLimit = 16 * 1024 * 1024;
        const volumeLimit = 2 * fileLimit;
        const maxFiles = 128;
        const pairs = [];

        if (
            chosen.length > maxFiles ||
            chosen.some((file) => file.size > fileLimit) ||
            chosen.reduce((total, file) => total + file.size, 0) > volumeLimit
        ) {
            throw new Error(
                local(
                    'Selection exceeds browser drive limits.',
                    'Auswahl überschreitet das Browserlimit.',
                ),
            );
        }

        for (const file of chosen) {
            pairs.push(file.name, new Uint8Array(await file.arrayBuffer()));
        }

        await change({}, pairs, 'C:\\' + chosen[0].name.toUpperCase());
    }

    /** Resolves the selected document. Several associations require a choice. */
    function openSelection() {
        if (pending || !files.value) {
            return;
        }

        try {
            if (!programs.length) {
                programs = inspect({ document: files.value }).handlers;

                if (!programs.length) {
                    throw new Error(local('No associated program.', 'Kein zugeordnetes Programm.'));
                }

                if (programs.length > 1) {
                    for (const program of programs) {
                        handler.add(new Option(program.title + ' — ' + program.executable));
                    }

                    byId('systemHandlers').hidden = false;

                    handler.focus();

                    return;
                }
            }

            const program = programs.length === 1 ? programs[0] : programs[handler.selectedIndex];

            if (program) {
                void start(program, files.value);
            }
        } catch (error) {
            warning(error);
        }
    }

    /** Drops the inspector and its private copy on close. */
    function release() {
        inspector?.remove();

        inspector = null;
        state = null;
        programs = [];

        files.replaceChildren();
        handler.replaceChildren();
    }

    /** Opens the picker without changing or executing any installed program. */
    async function show() {
        closeMenus();

        if (activeDrive || pending) {
            warning(occupied());

            return;
        }

        select();
        dialog.showModal();
        await edit(loadPicker);
    }

    /** Reads a consistent snapshot before asking the guest about its files. */
    async function loadPicker() {
        state = await workplaceStorage(true);
        inspector = await workplaceInspector();

        list();
    }

    byId('sharedDrive').onclick = show;
    byId('systemBack').onclick = () => dialog.close();
    promptButton.onclick = () => start({ title: 'PM Cmd', terminal: true, prompt: true });
    files.onchange = select;
    files.ondblclick = handler.ondblclick = open.onclick = openSelection;
    register.onclick = () => edit(() => change({ register: files.value, title: name.value }, []));
    add.onclick = () => inputs.click();

    /** Open only the verified file, through its current Workplace association. */
    get.onclick = async () => {
        const selected = await edit(getInstaller);

        if (selected && dialog.open && files.value === selected && !pending) {
            openSelection();
        }
    };

    /** Clears the input so a later import can select the same files again. */
    inputs.onchange = () => {
        const selected = [...inputs.files];

        inputs.value = '';

        if (selected.length) {
            void edit(() => importFiles(selected));
        }
    };

    /** Stop any transfer and let a pending storage transaction finish. */
    dialog.onclose = () => {
        download?.abort();

        if (!pending) {
            release();
        }
    };

    return { refresh, finish };
}

/**
 * Connects the PM windows of one explicitly requested live desktop.
 * Only its first iframe owns the Wasm module and imports the saved drive.
 * All other applications receive independent guest IDs and UI state.
 * @param {number} revision Saved drive version checked again at final close.
 */
function liveWorkplace(revision) {
    const members = new Set();
    const notified = new Set();

    let queued = false;

    /** Finds a particular PM window without trusting a process-local HWND alone. */
    function taskFor(id, handle) {
        let first;

        for (const task of sessions.values()) {
            if (task.engine.live !== group || task.engine.member !== id) {
                continue;
            }

            if (task.frame.handle === handle) {
                return task;
            }

            first ||= task;
        }

        return first;
    }

    /** Resolves notifications only after returning from the active Wasm stack. */
    function deliver() {
        queued = false;

        if (!members.size || !group.raw) {
            return;
        }

        const events = group.raw(['liveDesktop', 'events']);

        if (!events) {
            notified.clear();

            return;
        }

        for (const id of notified) {
            if (!events.wake.includes(id)) {
                notified.delete(id);
            }
        }

        for (const id of events.wake) {
            const task = taskFor(id);

            if (task && !notified.has(id)) {
                notified.add(id);
                sendTo(task, 'desktopWake');
            }
        }

        if (events.activate) {
            const task = taskFor(events.activate, events.window);

            if (task) {
                setActive(task);
            }
        }
    }

    /** Schedules one delivery pass for a synchronous batch of guest actions. */
    function schedule() {
        if (!queued) {
            queued = true;

            queueMicrotask(deliver);
        }
    }

    /** Resolves an object against the live drive or adopts a prepared process. */
    function invoke(engine, args) {
        if (!members.has(engine)) {
            return { closed: true };
        }

        if (args[0] === 'loadInstalled') {
            const id = engine.member ?? group.raw(['liveDesktop', 'open', args[1]]);

            if (typeof id !== 'number') {
                return id;
            }

            engine.member = id;
            group.ready = true;
            args = ['begin'];
        }

        if (engine.member === undefined) {
            const setup = ['font', 'chrome', 'caption', 'menuCaptions', 'explain'];

            return setup.includes(args[0]) ? group.raw(args) : { closed: true };
        }

        const result = group.raw(['liveDesktop', 'call', engine.member, ...args]);

        schedule();

        return result;
    }

    /** Registers a distinct engine before its iframe is loaded. */
    function attach(engine) {
        group.host ||= engine.host;

        members.add(engine);
    }

    /** Retains the original iframe until all applications have gone away. */
    function detach(engine, completed) {
        members.delete(engine);

        if (engine.member !== undefined) {
            group.raw(['liveDesktop', 'close', engine.member, completed]);
            notified.delete(engine.member);
        }

        if (engine.host !== group.host) {
            engine.host.remove();
        }

        if (members.size) {
            schedule();

            return;
        }

        void workplace.finish(engine, completed);
        group.host.remove();
    }

    const group = { attach, detach, invoke, revision, ready: false };

    return group;
}
