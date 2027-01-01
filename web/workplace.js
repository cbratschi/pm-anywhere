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
 * Owns the installed application group and the shared drive dialog.
 * All guest labels are plain text. A caller must select a live object
 * and permissions are reset for every visit.
 * @returns {object} Startup, completion and failure callbacks for the desktop.
 */
function createWorkplace() {
    const dialog = byId('systemDialog');
    const files = byId('systemFiles');
    const name = byId('systemName');
    const permission = byId('systemCommands');
    const handler = byId('systemHandler');
    const status = byId('systemStatus');
    const inputs = byId('systemInputs');
    const open = byId('systemOpen');
    const register = byId('systemRegister');
    const add = byId('systemImport');
    const occupied = () =>
        local('Close the shared C: program first.', 'Zuerst das Programm auf C: schliessen.');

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

    /** Replaces only registered items, preserving the built-in desktop. */
    function display(entries) {
        for (const id of ['installedShortcuts', 'installedPrograms']) {
            const group = byId(id);

            group.replaceChildren();

            for (const program of entries) {
                const button = taskButton(program.title);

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
    async function start(program, document = '', commands = false) {
        if (activeDrive) {
            warning(occupied());

            return;
        }

        activeDrive = true;

        try {
            const current = state || (await workplaceStorage(true));

            if (!current.system) {
                throw new Error(local('Reopen shared C:.', 'C: erneut öffnen.'));
            }

            if (dialog.open) {
                dialog.close();
            }

            const installed = {
                system: current.system,
                revision: current.revision,
                key: program.key,
                document,
                commands,
                title: program.title,
                terminal: program.terminal,
            };

            if (commands) {
                const response = await pmRead('pascal/vp21b279.zip', { mode: 'same-origin' });

                if (!response.ok) {
                    throw new Error('PM Cmd — Virtual Pascal HTTP ' + response.status);
                }

                installed.commandArchive = new Uint8Array(await response.arrayBuffer());
            }

            if (!launch(null, { installed })) {
                activeDrive = false;
            }
        } catch (error) {
            activeDrive = false;

            warning(error);
        }
    }

    /** Saves only a completed root session before releasing the shared drive. */
    async function finish(engine, completed) {
        try {
            if (completed) {
                const update = engine.invoke(null, ['saveWorkplace']);

                if (typeof update === 'string') {
                    throw new Error(update);
                }

                const saved = await workplaceStorage(false, {
                    revision: engine.revision,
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
        const rows = inspect({}).files;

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
        add.disabled = open.disabled = register.disabled = files.disabled = true;
        status.textContent = local('Reading shared C:…', 'Gemeinsames C: wird gelesen…');

        try {
            await operation();
        } catch (error) {
            warning(error);
        } finally {
            pending = false;
            add.disabled = files.disabled = !inspector;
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
                void start(program, files.value, permission.checked);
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
        permission.checked = false;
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

        permission.checked = false;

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
    files.onchange = select;
    files.ondblclick = handler.ondblclick = open.onclick = openSelection;
    register.onclick = () => edit(() => change({ register: files.value, title: name.value }, []));
    add.onclick = () => inputs.click();

    /** Clears the input so a later import can select the same files again. */
    inputs.onchange = () => {
        const selected = [...inputs.files];

        inputs.value = '';

        if (selected.length) {
            void edit(() => importFiles(selected));
        }
    };

    /** Lets any pending transaction finish before releasing its controller. */
    dialog.onclose = () => {
        if (!pending) {
            release();
        }
    };

    return { refresh, finish };
}
