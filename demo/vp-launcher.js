'use strict';

// A local desktop reuses the launcher's installed VP2 kit across server ports.
// Static sites can install a user-selected archive in this origin's storage.
/**
 * Manages local installation and launch of the original VP IDE.
 */
function createVPLauncher() {
    let installed = false;
    let localKit = false;
    let cachedCompiler = false;
    let archive;
    let opening = false;

    const distribution = 'pascal/vp21b279.zip';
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
                const stored = await storedArchive(storeName, kitURL);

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

        const progress = new LaunchProgress(catalog.vpIDE);

        let kit = archive;

        opening = true;

        try {
            if (!kit) {
                const response = localKit
                    ? await pmRead('local/vp', {
                          mode: 'same-origin',
                          cache: 'no-store',
                          headers: { 'X-PM-Compiler': 'VP2' },
                      })
                    : await readCompiler(distribution);

                if (!response.ok) {
                    installed = response.status !== 404;

                    throw Error('HTTP ' + response.status);
                }

                cachedCompiler = !localKit && response.headers.has(compilerCacheHeader);
                kit = await progress.readKit(response);
            }

            launch('vpIDE', { kit, progress, options: { cachedCompiler } });
        } catch (error) {
            progress.finish();

            const hint = installed
                ? local(
                      'Could not load Virtual Pascal. Choose VP IDE to retry.',
                      'Virtual Pascal konnte nicht geladen werden. Zum Wiederholen VP IDE wählen.',
                  )
                : local(
                      'Virtual Pascal is missing. Extract the complete web archive.',
                      'Virtual Pascal fehlt. Bitte das gesamte Webarchiv entpacken.',
                  );

            report(hint + '\n' + String(error));
        } finally {
            opening = false;
        }
    }

    /**
     * Reuses the units built by the IDE and remembers them on supported hosts.
     * @param {Uint8Array} kit Compiler files without the user's source or output.
     */
    function prepared(kit) {
        if (
            (cachedCompiler || archive?.byteLength > preparedKitBytes) &&
            kit instanceof Uint8Array &&
            kit.byteLength > 0 &&
            kit.byteLength <= preparedKitBytes
        ) {
            archive = kit;
            cachedCompiler = false;

            if (!localKit) {
                void saveCompiler(distribution, kit);
            }
        }
    }

    /**
     * Retains an archive only after the real IDE reaches VIO, so interrupted
     * downloads can be retried. Manually selected kits can also be saved.
     * @param {object} task IDE session that reached its first visible screen.
     */
    async function started(task) {
        if (!task.kit) {
            return;
        }

        archive = task.kit;

        if (installed) {
            return;
        }

        register();

        if (!(await storeArchive(storeName, kitURL, archive))) {
            report(
                local(
                    'Storage unavailable. VP IDE will stay installed until this desktop closes.',
                    'Speicher nicht verfügbar. Die VP IDE bleibt bis zum Schliessen dieses Desktops installiert.',
                ),
            );
        }
    }

    return { init, open, started, prepared };
}

const vpLauncher = createVPLauncher();
