'use strict';

// Maximum size of a prepared VP kit. Larger inputs need the installer path.
const preparedKitBytes = 8 * 1024 * 1024;

// A file opened directly has an opaque origin. Only the desktop and its own
// srcdoc children share this object. Hosted pages keep the HTTP transport.
const offlineKit = globalThis.pmOffline || window.frameElement?.pmOffline;

/**
 * Opens the ready-to-run demo when someone double-clicks a source page.
 * Packaged file pages already have their offline data and stay in place.
 * @returns {boolean} Whether the current page was redirected.
 */
function pmOpenDemo() {
    if (offlineKit || location.protocol !== 'file:') {
        return false;
    }

    const url = new URL(location.href);
    const path = url.pathname.replace(/\/web\/(playground\/)?index\.html$/, '/demo/$1index.html');

    if (path === url.pathname) {
        throw Error('Open the offline package or serve this web build over HTTP.');
    }

    url.pathname = path;

    location.replace(url);

    return true;
}

/**
 * Reads a packaged resource or delegates to the local HTTP server.
 * @param {string} path Application asset relative to the current page.
 * @param {RequestInit} [options] HTTP request options for the server build.
 * @returns {Promise<Response>} A fresh body for each guest.
 */
async function pmRead(path, options) {
    if (!offlineKit) {
        return fetch(path, options);
    }

    const key = path.replace(/^\.\.\//, '');
    const data = offlineKit.files[key];

    if (typeof data !== 'string') {
        return new Response(null, { status: 404 });
    }

    const headers = new Headers();

    if (key === 'demos/index.json') {
        if (offlineKit.ide) {
            headers.set('X-PM-VP', 'VP2');
        }

        if (offlineKit.files['local/pmview']) {
            headers.set('X-PM-View', '1');
        }
    }

    headers.set(
        'Content-Type',
        key.endsWith('.wasm') ? 'application/wasm' : 'application/octet-stream',
    );

    const bytes = Uint8Array.fromBase64
        ? Uint8Array.fromBase64(data)
        : Uint8Array.from(atob(data), (ch) => ch.charCodeAt(0));

    return new Response(bytes, { headers });
}

/**
 * Initializes a session with the same document access as its owner. Separate
 * file URLs would isolate the guest from the desktop in Chromium and Firefox.
 * @param {HTMLIFrameElement} frame Guest window or playground preview.
 * @param {string} url Hosted session path and mode.
 */
function pmSession(frame, url) {
    if (!offlineKit) {
        frame.src = url;

        return;
    }

    frame.pmOffline = offlineKit;
    frame.pmMode = url.slice(url.indexOf('#'));
    frame.srcdoc = url.startsWith('../') ? offlineKit.preview : offlineKit.session;
}

/**
 * Sends a message to an owned window. File URLs require a wildcard target,
 * so verify same-document access before posting any program or file data.
 * @param {Window} target Parent desktop or its session.
 * @param {object} data Message to deliver.
 */
function pmPost(target, data) {
    if (!offlineKit) {
        target.postMessage(data, location.origin);

        return;
    }

    if (target.pmOffline === offlineKit || target.frameElement?.pmOffline === offlineKit) {
        target.postMessage(data, '*');
    }
}

// Storage is optional. A blocked database must never hold up desktop startup.
const archiveOpenLimitMS = 2000;
const archiveStore = 'archives';

/**
 * Runs one operation and closes its database connection as soon as the
 * transaction has been scheduled. A write succeeds only after it commits.
 * @param {IDBTransactionMode} mode Access required for this operation.
 * @param {(store: IDBObjectStore) => IDBRequest} request Read or write to issue.
 * @returns {Promise<unknown>} The result, or a rejection if storage is unavailable.
 */
function archiveTransaction(mode, request) {
    /**
     * Opens the archive database for the lifetime of this operation only.
     * @param {Function} resolve Receives the committed request result.
     * @param {Function} reject Reports a blocked connection or failed request.
     */
    function openArchive(resolve, reject) {
        let expired = false;

        const opening = indexedDB.open('pm-anywhere-archives');
        const deadline = setTimeout(unavailable, archiveOpenLimitMS);

        /** Lets the caller fall back when a browser blocks the database. */
        function unavailable() {
            clearTimeout(deadline);

            expired = true;

            reject(Error('Archive storage unavailable'));
        }

        /** Installs the single store on the first visit to this origin. */
        function initialize() {
            opening.result.createObjectStore(archiveStore);
        }

        /** Issues the request synchronously while the transaction is active. */
        function execute() {
            clearTimeout(deadline);

            const database = opening.result;

            try {
                if (expired) {
                    return;
                }

                const transaction = database.transaction(archiveStore, mode);
                const result = request(transaction.objectStore(archiveStore));

                transaction.oncomplete = () => resolve(result.result);
                transaction.onabort = () => reject(transaction.error);
            } catch (error) {
                reject(error);
            } finally {
                database.close();
            }
        }

        opening.onblocked = unavailable;
        opening.onerror = unavailable;
        opening.onupgradeneeded = initialize;
        opening.onsuccess = execute;
    }

    return new Promise(openArchive);
}

/**
 * Reads an installation scoped to its version and absolute URL. Some WebKit
 * profiles discard Cache Storage on navigation, even within the same site.
 * Existing installations in that cache remain readable after an upgrade.
 * @param {string} name Versioned collection of related files.
 * @param {string} url Absolute key for this site and program.
 * @returns {Promise<Response|undefined>} Unverified data for the caller to check.
 */
async function storedArchive(name, url) {
    if (location.protocol === 'file:') {
        return;
    }

    try {
        const record = await archiveTransaction('readonly', (store) => store.get([name, url]));

        if (record?.bytes instanceof Uint8Array) {
            return new Response(record.bytes, { headers: record.headers });
        }
    } catch {
        //try the previous cache when IndexedDB is unavailable
    }

    try {
        return await caches.match(url, { cacheName: name });
    } catch {
        //the desktop can still use its own copy in memory
    }
}

/**
 * Retains only verified installation files. A browser that denies both
 * storage mechanisms leaves the current desktop's in-memory copy intact.
 * @param {string} name Versioned collection of related files.
 * @param {string} url Absolute key shared by the desktop and the playground.
 * @param {Uint8Array} bytes Original archive or private compiler kit.
 * @param {Record<string, string>} [headers] Checksum for a locally built kit.
 * @returns {Promise<boolean>} True if a store accepted the file.
 */
async function storeArchive(name, url, bytes, headers = {}) {
    if (location.protocol === 'file:') {
        return false;
    }

    try {
        await archiveTransaction('readwrite', (store) =>
            store.put({ bytes, headers }, [name, url]),
        );

        return true;
    } catch {
        //an older browser may only offer Cache Storage
    }

    try {
        const store = await caches.open(name);

        await store.put(url, new Response(bytes, { headers }));

        return true;
    } catch {
        return false;
    }
}

// Bump the cache version when PMApp or the required set of VP units changes.
const compilerCache = 'pm-anywhere-pmapp-279-v1';

/**
 * Calculates a checksum for a generated compiler kit kept on this device.
 * @param {Uint8Array} bytes Validated ZIP from the compiler worker.
 * @returns {Promise<string>} Base64-encoded SHA-256 digest.
 */
async function kitDigest(bytes) {
    const hash = await crypto.subtle.digest('SHA-256', bytes);

    return btoa(String.fromCharCode(...new Uint8Array(hash)));
}

/**
 * Retrieves only compiler files built from the shipped VP and PMApp sources.
 * The desktop and playground share a cache scoped to this installation.
 * @param {string} path Relative path of the complete VP distribution.
 * @returns {Promise<Response>} A private kit or the original distribution.
 */
async function readCompiler(path) {
    if (!offlineKit) {
        try {
            const url = new URL(path, location.href).href;
            const saved = await storedArchive(compilerCache, url);

            if (saved) {
                const bytes = new Uint8Array(await saved.arrayBuffer());

                if (
                    bytes.length > 0 &&
                    bytes.length <= preparedKitBytes &&
                    (await kitDigest(bytes)) === saved.headers.get('X-PM-Checksum')
                ) {
                    return new Response(bytes);
                }
            }
        } catch {
            //a failed read falls back to the original distribution
        }
    }

    return pmRead(path, { mode: 'same-origin' });
}

/**
 * Saves only the compiler's fixed file list. Edits and built applications
 * remain on their private drives. Storage failures leave the worker usable.
 * @param {string} path Relative path of the complete VP distribution.
 * @param {Uint8Array} bytes Compiler kit built from that distribution.
 */
async function saveCompiler(path, bytes) {
    if (offlineKit || !bytes.length || bytes.length > preparedKitBytes) {
        return;
    }

    try {
        const url = new URL(path, location.href).href;
        const headers = { 'X-PM-Checksum': await kitDigest(bytes) };

        await storeArchive(compilerCache, url, bytes, headers);
    } catch {
        //a full or disabled cache must not interrupt the running program
    }
}

/**
 * Shows real compiler output and elapsed time while VPC builds a long unit.
 * Each display supplies its own labels without changing the guest screen.
 */
class VPBuildProgress {
    /**
     * Creates a timer that stays idle until the compiler finishes a unit.
     * @param {Function} display Renders the last unit, count and elapsed seconds.
     */
    constructor(display) {
        this.display = display;
    }

    /**
     * Updates the last completed interface from the worker.
     * @param {string} name Unit name reported by the compiler.
     * @param {number} completed Number of completed interfaces.
     */
    update(name, completed) {
        this.name = name;
        this.completed = completed;

        if (!this.timer) {
            this.started = performance.now();
            this.timer = setInterval(() => this.refresh(), 1000);
        }

        this.refresh();
    }

    /** Updates the elapsed time even while VPC is busy compiling PMApp. */
    refresh() {
        const seconds = Math.floor((performance.now() - this.started) / 1000);

        this.display(this.name, this.completed, seconds);
    }

    /**
     * Stops the clock when setup completes or the session ends.
     * @returns {boolean} Whether a progress label needs to be cleared.
     */
    stop() {
        if (!this.timer) {
            return false;
        }

        clearInterval(this.timer);

        this.timer = null;

        return true;
    }
}

/**
 * Creates the Pascal compiler from the packaged scripts or the server URL.
 * @param {string} url Worker path relative to the calling page.
 * @param {boolean} [shared] The caller already supplies both compiled modules.
 * @returns {Worker} Isolated compiler with its own guest memory.
 */
function pmCompiler(url, shared = false) {
    if (!offlineKit) {
        return new Worker(url);
    }

    const binaries = shared
        ? {}
        : {
              'cpu.wasm': offlineKit.files['vendor/cpu.wasm'],
              'pm.wasm': offlineKit.files['vendor/pm.wasm'],
          };
    const script = new Blob(
        ['self.pmBinaries = ', JSON.stringify(binaries), ';\n', offlineKit.worker],
        { type: 'text/javascript' },
    );

    return new OfflineCompiler(script);
}

/**
 * Keeps the local script alive until the worker reads it. WebKit can still
 * be loading the blob when the Worker constructor returns.
 */
class OfflineCompiler extends Worker {
    /**
     * Starts a private compiler and releases the URL if creation fails.
     * @param {Blob} script Compiler scripts and optional Wasm modules.
     */
    constructor(script) {
        const source = URL.createObjectURL(script);

        try {
            super(source);
        } catch (error) {
            URL.revokeObjectURL(source);

            throw error;
        }

        this.source = source;

        this.addEventListener('message', this.releaseSource, { once: true });
        this.addEventListener('error', this.releaseSource, { once: true });
    }

    /**
     * Releases the blob after the first reply, a load error or early shutdown.
     */
    releaseSource() {
        if (this.source) {
            URL.revokeObjectURL(this.source);

            this.source = null;
        }
    }

    /**
     * Stops the worker even if it has not sent a reply yet.
     */
    terminate() {
        this.releaseSource();

        super.terminate();
    }
}
