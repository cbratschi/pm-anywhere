'use strict';

// Only these public, byte-for-byte verified versions have prepared launch paths.
// The loopback host can fetch the originals directly. Browsers use the full
// PMView trial on Pages and the original ZIPs at the Internet Archive.
const optionalPrograms = {
    pmview: {
        name: 'PMView Pro 3.23 (English trial)',
        file: 'pmvos2e_323.exe',
        original: 'https://hobbes.os2voice.org/sw/graphics/viewer/old/pmvos2e_323.exe',
        mirror: 'https://cbratschi.github.io/pm-anywhere/downloads/pmvos2e_323.exe',
        bytes: 4571708,
        sha256: 'ee4af351f3a68621e1b77ee7e8ddaf8976555287f5b1b9b9c25614516a690f80',
    },
    doom: {
        name: 'DOOM for OS/2 Warp 1.9b (shareware)',
        file: 'dmos219s.zip',
        original: 'https://ecsoft2.org/system/files/repository/dmos219s.zip',
        mirror: 'https://archive.org/cors/hobbes-archive-2020-02/os2/games/action/doom/dmos219s.zip',
        bytes: 2437561,
        sha256: 'cb2f8ef6e806dc7b05d156c5f0a148966e5d49e4b4b6e990fd654238f4bc81d5',
    },
    sysbench: {
        name: 'SysBench 0.9.5d',
        file: 'sysb095d.zip',
        original: 'https://hobbes.os2voice.org/sw/util/benchmark/sysb095d.zip',
        mirror: 'https://archive.org/cors/hobbes-archive-2020-02/os2/util/benchmark/sysb095d.zip',
        bytes: 697534,
        sha256: 'c817d9b439001d6ec938807301d4432d10ed62bc3383ae214efd982d3eb2f054',
    },
};

/**
 * Checks the exact original archive before the host gives any bytes to Wasm.
 * @param {object} program Expected byte length, filename and SHA-256 digest.
 * @param {Uint8Array} bytes Local file, cache entry or network response.
 * @returns {Promise<boolean>} Whether the bytes are the supported version.
 */
async function verifiedArchive(program, bytes) {
    if (bytes.length !== program.bytes) {
        return false;
    }

    const hash = new Uint8Array(await crypto.subtle.digest('SHA-256', bytes));
    const hex = Array.from(hash, (byte) => byte.toString(16).padStart(2, '0')).join('');

    return hex === program.sha256;
}

/**
 * Reads a response with a strict upper bound even if it omits Content-Length.
 * @param {Response} response Archive returned by a fixed source.
 * @param {number} size Exact byte count for this version.
 * @param {LaunchProgress} [progress] Optional network transfer indicator.
 * @returns {Promise<Uint8Array>} A complete archive ready for verification.
 */
async function readArchive(response, size, progress) {
    if (!response.ok || !response.body) {
        throw Error('Download unavailable');
    }

    const bytes = new Uint8Array(size);
    const reader = response.body.getReader();

    let offset = 0;

    try {
        while (true) {
            const { done, value } = await reader.read();

            if (done) {
                return bytes.subarray(0, offset);
            }

            if (value.length > size - offset) {
                throw Error('Unexpected archive size');
            }

            bytes.set(value, offset);

            offset += value.length;

            progress?.update('downloading', offset, size);
        }
    } finally {
        await reader.cancel();
    }
}

/**
 * Keeps optional downloads inside the host desktop. A guest cannot supply a URL
 * or trigger a network request through its virtual drive or session messages.
 * @returns {object} Methods for registering and opening optional programs.
 */
function createDownloads() {
    const cacheName = 'pm-anywhere-programs-v1';
    const timeoutMS = 95000; // Bounds the PMView installer worker.
    const archiveTimeoutMS = 150000; // Allow for a cold Internet Archive mirror.
    const available = new Map();
    const installations = new WeakMap();
    const pending = new Set();
    const installed = new Set();
    const prompt = byId('launchDialog');
    const dialog = byId('downloadDialog');
    const picker = byId('downloadFile');

    let loopback = false;
    let installationsAvailable = false;
    let choosing;
    let offered;

    /**
     * Notes which programs the local build already has. No network I/O here.
     * @param {Response} manifest Desktop launcher response.
     * @param {object} demos Applications supplied by the current build.
     */
    function init(manifest, demos) {
        loopback = manifest.headers.get('X-PM-Catalog') === '1';
        installationsAvailable = loopback && manifest.headers.get('X-PM-Installers') === '1';

        for (const key of Object.keys(optionalPrograms)) {
            if (demos[key]) {
                installed.add(key);
            }
        }
    }

    /**
     * Identifies an optional launcher that needs an external archive.
     * @param {string} key Desktop catalog ID.
     * @returns {boolean} True only for a known, unstaged program.
     */
    function optional(key) {
        return Object.hasOwn(optionalPrograms, key) && !installed.has(key);
    }

    /**
     * Identifies an archive served by the desktop itself. A loopback proxy
     * can contact a third party and also needs an explicit click on a cache miss.
     * @param {object} program Fixed catalog entry.
     * @returns {boolean} True only for a mirror in this site's downloads folder.
     */
    function sameSite(program) {
        const directory = new URL('downloads/', location.href).href;

        return !loopback && program.mirror?.startsWith(directory) === true;
    }

    /**
     * Offers a single launch action for a shared link. The browser only
     * contacts the fixed external source after the visitor confirms.
     * @param {string} key Known program without a verified local copy.
     */
    function offer(key) {
        offered = key;
        byId('launchIcon').src = 'icons/' + key + '.png';
        byId('launchName').textContent = optionalPrograms[key].name;

        describeOffer();
        prompt.showModal();
    }

    /** Localizes the launch prompt, including the actual download source. */
    function describeOffer() {
        const bytesPerMB = 1_000_000; // Decimal transfer sizes, as in the browser.
        const decimals = 1; // Round to tenths of a megabyte in the small dialog.
        const program = optionalPrograms[offered];
        const name = catalog[offered];
        const source = new URL(loopback ? program.original : program.mirror).hostname;
        const size = (program.bytes / bytesPerMB).toFixed(decimals);

        byId('launchTitle').textContent = local('Start ' + name, name + ' starten');
        byId('launchSource').textContent = size + local(' MB from ', ' MB von ') + source;
    }

    /** Continues an explicit download from the host dialog, never from a URL. */
    function confirmLaunch() {
        prompt.close();

        return open(offered);
    }

    /**
     * Names the first-use download without replacing the original program icon.
     * @param {string} key Optional catalog ID.
     * @returns {string} Localized tooltip for a desktop or Start entry.
     */
    function label(key) {
        const prefix = available.has(key) ? '' : local('Download ', 'Herunterladen · ');

        return prefix + optionalPrograms[key].name;
    }

    /** Updates the host tooltips after a launch or language change. */
    function refreshLabels() {
        if (prompt.open) {
            describeOffer();
        }

        for (const button of document.querySelectorAll('[data-program]')) {
            const key = button.dataset.program;

            if (optional(key)) {
                button.title = label(key);
            }
        }
    }

    /**
     * Uses an origin-local cache where supported. file: and private windows
     * can deny storage, so the open desktop keeps an in-memory copy too.
     * @param {object} program Verified program descriptor.
     * @param {Uint8Array} [bytes] Verified contents to remember.
     * @param {LaunchProgress} [progress] Launch waiting for the cache check.
     * @returns {Promise<Uint8Array|undefined>} Verified bytes on a cache hit.
     */
    async function cache(program, bytes, progress) {
        //key the local archive by content hash without storing its original path
        const url =
            location.protocol === 'file:'
                ? 'file:///pm-anywhere/' + program.sha256
                : new URL('local/' + program.sha256, location.href).href;

        try {
            if (bytes) {
                await storeArchive(cacheName, url, bytes);

                return;
            }

            const item = await storedArchive(cacheName, url);

            if (item) {
                const saved = await readArchive(item, program.bytes);

                progress?.update('verifying');

                if (await verifiedArchive(program, saved)) {
                    return saved;
                }
            }
        } catch {
            //storage is optional, including when a browser is out of disk space
        }
    }

    /**
     * Opens the host's file picker instructions when there is no readable mirror.
     * @param {string} key Desktop catalog ID.
     * @param {boolean} [failed] A direct fetch or selected file failed verification.
     */
    function choose(key, failed = false) {
        const program = optionalPrograms[key];
        const link = byId('downloadLink');

        choosing = key;

        byId('downloadTitle').textContent = program.name;
        byId('downloadName').textContent = program.file;
        byId('downloadError').hidden = !failed;
        byId('notice').hidden = true;
        link.href = program.original;
        picker.accept = key === 'pmview' ? '.exe' : '.zip';

        if (!dialog.open) {
            dialog.showModal();
        }
    }

    /**
     * Saves the verified archive for repeat launches and starts the original app.
     * @param {string} key Desktop catalog ID.
     * @param {Uint8Array} bytes Unchanged original archive.
     * @param {LaunchProgress} [progress] Transfer indicator handed to the session.
     */
    function start(key, bytes, progress) {
        available.set(key, bytes);
        refreshLabels();

        if (dialog.open && choosing === key) {
            dialog.close();
        }

        launch(key, { kit: bytes, progress });
    }

    /**
     * Prepares the verified trial while its window loads. Each session receives
     * a structured copy. Only the original archive goes into persistent storage.
     * @param {Uint8Array} archive Original installer from the download catalog.
     * @returns {Promise<object|null>} Files or null to use the in-frame verifier.
     */
    function prepareTrial(archive) {
        if (!installations.has(archive)) {
            /** Removes failed work so a later launch can retry the worker. */
            function retryLater() {
                installations.delete(archive);

                return null;
            }

            const preparation = unpackTrial(archive).catch(retryLater);

            installations.set(archive, preparation);
        }

        return installations.get(archive);
    }

    /**
     * Unpacks a single installer away from the UI thread. The download timeout
     * also bounds a worker that cannot finish loading on an older browser.
     * @param {Uint8Array} archive Pinned, unchanged PMView installer.
     * @returns {Promise<object>} Verified executable, tips and help.
     */
    async function unpackTrial(archive) {
        const runtime = await compiledModule('vendor/pm.wasm');
        const worker = pmUnpacker();

        let timer;

        /**
         * Sends the original archive by copy so a failure can be retried.
         * @param {Function} resolve Accepts all three verified trial members.
         * @param {Function} reject Discards an incomplete or failed installation.
         */
        function request(resolve, reject) {
            timer = setTimeout(() => reject(Error('Installer timed out')), timeoutMS);

            /** Accepts one complete response from the dedicated worker. */
            function receive({ data }) {
                const files = [data?.program, data?.tips, data?.help];

                if (
                    data?.error ||
                    !files.every((file) => file instanceof Uint8Array && file.length)
                ) {
                    reject(Error(data?.error || 'Incomplete trial installation'));

                    return;
                }

                resolve(data);
            }

            worker.onerror = reject;
            worker.onmessageerror = reject;
            worker.onmessage = receive;

            worker.postMessage({ runtime, archive });
        }

        try {
            return await new Promise(request);
        } finally {
            clearTimeout(timer);
            worker.terminate();
        }
    }

    /**
     * Checks a file selected or dropped onto the download dialog.
     * @param {File} file The original installer or ZIP on the user's computer.
     */
    async function accept(file) {
        const key = choosing;
        const program = optionalPrograms[key];

        if (!file || !program || pending.has(key)) {
            return;
        }

        pending.add(key);

        try {
            if (file.size === program.bytes) {
                const bytes = new Uint8Array(await file.arrayBuffer());

                if (await verifiedArchive(program, bytes)) {
                    if (dialog.open && choosing === key) {
                        start(key, bytes);
                        await cache(program, bytes);
                    }

                    return;
                }
            }
        } catch {
            //let the user retry a failed read without leaving the desktop
        } finally {
            pending.delete(key);
        }

        if (dialog.open && choosing === key) {
            choose(key, true);
        }
    }

    /**
     * Checks local data before any transfer. A launch link may open a cached
     * or same-site program immediately. Never send local paths or cookies.
     * @param {string} key Desktop catalog ID.
     * @param {object} [options] Whether a shared URL initiated the request.
     */
    async function open(key, { fromLink = false } = {}) {
        closeMenus();

        if (!optional(key) || pending.has(key)) {
            return;
        }

        if (available.has(key)) {
            launch(key, { kit: available.get(key) });

            return;
        }

        const program = optionalPrograms[key];
        const progress = new LaunchProgress(catalog[key]);

        pending.add(key);

        try {
            const saved = await cache(program, undefined, progress);

            if (saved) {
                start(key, saved, progress);

                return;
            }

            if (!loopback && (!program.mirror || !navigator.onLine)) {
                choose(key);

                return;
            }

            if (fromLink && !sameSite(program)) {
                offer(key);

                return;
            }

            progress.update('downloading', 0, program.bytes);

            const response = await fetch(loopback ? 'local/download/' + key : program.mirror, {
                mode: loopback ? 'same-origin' : 'cors',
                headers: loopback ? { 'X-PM-Download': '1' } : {},
                credentials: 'omit',
                referrerPolicy: 'no-referrer',
                redirect: 'error',
                cache: 'no-store',
                signal: AbortSignal.timeout(archiveTimeoutMS),
            });
            const bytes = await readArchive(response, program.bytes, progress);

            progress.update('verifying');

            if (!(await verifiedArchive(program, bytes))) {
                choose(key, true);

                return;
            }

            start(key, bytes, progress);
            await cache(program, bytes);
        } catch {
            choose(key, true);
        } finally {
            pending.delete(key);

            if (!available.has(key)) {
                progress.finish();
            }
        }
    }

    /**
     * Fetches a verified setup archive or document for Shared C: on a button
     * click. The runtime supplies the catalog entry and rechecks the bytes.
     * @param {object} item Current installer from the guest drive inspector.
     * @param {AbortSignal} signal Canceled when the user closes the picker.
     * @returns {Promise<Uint8Array>} Verified bytes, never a host pathname.
     */
    async function installer(item, signal) {
        if (!installationsAvailable) {
            throw new Error('The local download catalog is unavailable.');
        }

        const saved = await cache(item);

        if (saved) {
            return saved;
        }

        const response = await fetch('local/download/' + encodeURIComponent(item.key), {
            mode: 'same-origin',
            headers: { 'X-PM-Download': '1' },
            credentials: 'omit',
            referrerPolicy: 'no-referrer',
            redirect: 'error',
            cache: 'no-store',
            signal: AbortSignal.any([signal, AbortSignal.timeout(archiveTimeoutMS)]),
        });
        const bytes = await readArchive(response, item.bytes);

        if (!(await verifiedArchive(item, bytes))) {
            throw new Error('SHA-256 mismatch for ' + item.file);
        }

        await cache(item, bytes);

        return bytes;
    }

    /** Reads a selection and allows another attempt with the same file. */
    function selectArchive() {
        const file = picker.files[0];

        picker.value = '';

        accept(file);
    }

    /**
     * Keeps a dropped installer out of the desktop's general EXE handler.
     * @param {DragEvent} event Drop onto the host download dialog.
     */
    function dropArchive(event) {
        event.preventDefault();
        event.stopPropagation();
        accept(event.dataTransfer.files[0]);
    }

    byId('confirmLaunch').onclick = confirmLaunch;
    byId('cancelLaunch').onclick = () => prompt.close();
    byId('chooseDownload').onclick = () => picker.click();
    byId('cancelDownload').onclick = () => dialog.close();
    picker.onchange = selectArchive;
    dialog.ondrop = dropArchive;

    return {
        init,
        optional,
        open,
        label,
        refreshLabels,
        prepareTrial,
        installer,
        hasInstallers: () => installationsAvailable,
    };
}
