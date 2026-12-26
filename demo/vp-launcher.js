'use strict';

// A local desktop reuses the launcher's installed VP2 kit across server ports.
// Static sites can install a user-selected archive in this origin's storage.
/**
 * Manages local installation and launch of the original VP IDE.
 */
function createVPLauncher() {
    let installed = false;
    let localKit = false;
    let archive;
    let opening = false;

    const storeName = 'pm-anywhere-vp2-v1';
    const kitURL = new URL('local/vp21-local.zip', location.href).href;

    /**
     * Adds a shortcut once the VP toolkit is available.
     */
    function register() {
        const entry = byId('vpIDE');
        const label = entry.lastElementChild;

        label.dataset.en = label.dataset.de = label.textContent = 'VP IDE';
        entry.dataset.program = 'vpIDE';

        if (!byId('vpShortcut')) {
            const shortcut = taskButton('VP IDE', 'vpIDE');

            shortcut.id = 'vpShortcut';
            shortcut.dataset.program = 'vpIDE';
            shortcut.onclick = open;

            byId('otherShortcuts').append(shortcut);
        }

        installed = true;
    }

    /**
     * Discovers a local toolkit or restores the browser's cached installation.
     */
    async function init(manifest) {
        const entry = byId('vpIDE');
        const picker = byId('vpArchive');

        entry.onclick = open;
        picker.onchange = choose;

        localKit = manifest.headers.get('X-PM-VP') === 'VP2';

        if (!localKit) {
            try {
                const stored = await caches.match(kitURL, { cacheName: storeName });

                if (stored) {
                    archive = new Uint8Array(await stored.arrayBuffer());
                }
            } catch {
                //private browsing can disable persistent storage
            }
        }

        register();

        entry.disabled = false;
    }

    /**
     * Reads a user-selected VP archive for installation.
     */
    async function choose(event) {
        const file = event.target.files[0];

        event.target.value = '';

        if (!file) {
            return;
        }

        if (!file.size || file.size > preparedKitBytes) {
            report(
                local(
                    'Select vp21-local.zip (up to 8 MiB).',
                    'Bitte vp21-local.zip auswählen (maximal 8 MiB).',
                ),
            );

            return;
        }

        opening = true;

        try {
            const pack = new Uint8Array(await file.arrayBuffer());

            launch('vpIDE', { kit: pack });
        } catch (error) {
            report(String(error));
        } finally {
            opening = false;
        }
    }

    /**
     * Launches the bundled IDE, with a local picker for incomplete packages.
     */
    async function open() {
        closeMenus();

        for (const task of sessions.values()) {
            if (task.key === 'vpIDE') {
                setActive(task);

                return;
            }
        }

        if (opening) {
            return;
        }

        if (!installed) {
            byId('vpArchive').click();

            return;
        }

        opening = true;

        try {
            if (!archive) {
                const path = localKit ? 'local/vp' : 'pascal/vp21b279.zip';
                const response = await pmRead(path, {
                    mode: 'same-origin',
                    cache: 'no-store',
                    headers: { 'X-PM-Compiler': 'VP2' },
                });

                if (!response.ok) {
                    installed = false;

                    throw Error(
                        local(
                            'Could not read Virtual Pascal. Extract the complete web archive.',
                            'Virtual Pascal fehlt. Bitte das gesamte Webarchiv entpacken.',
                        ),
                    );
                }

                archive = new Uint8Array(await response.arrayBuffer());
            }

            launch('vpIDE', { kit: archive });
        } catch (error) {
            report(String(error));
        } finally {
            opening = false;
        }
    }

    // Only remember a manual installation after the real IDE reaches VIO.
    /**
     * Reuses a verified build in memory until the desktop closes. Only a
     * manually selected archive is eligible for the existing browser cache.
     * @param {object} task IDE session that reached its first VIO screen.
     * @param {Uint8Array} [prepared] Units built from the full VP distribution.
     */
    async function started(task, prepared) {
        if (!task.kit) {
            return;
        }

        if (installed) {
            if (
                task.kit.byteLength > preparedKitBytes &&
                prepared instanceof Uint8Array &&
                prepared.byteLength > 0 &&
                prepared.byteLength <= preparedKitBytes
            ) {
                archive = prepared;
            }

            return;
        }

        archive = task.kit;

        register();

        try {
            const storage = await caches.open(storeName);

            await storage.put(kitURL, new Response(archive));
        } catch {
            report(
                local(
                    'Storage unavailable. VP IDE will stay installed until this desktop closes.',
                    'Speicher nicht verfügbar. Die VP IDE bleibt bis zum Schließen dieses Desktops installiert.',
                ),
            );
        }
    }

    return { init, started };
}

const vpLauncher = createVPLauncher();
