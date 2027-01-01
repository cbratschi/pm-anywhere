'use strict';

// Maximum size of a prepared VP kit. Larger inputs need the installer path.
const preparedKitBytes = 8 * 1024 * 1024;

// A file opened directly has an opaque origin. Only the desktop and its own
// srcdoc children share this object. Hosted pages keep the HTTP transport.
const offlineKit = globalThis.pmOffline || window.frameElement?.pmOffline;

// Only the packaged transport script selects a build. A shared launch link
// can choose a program, but its search parameters never change asset URLs.
const pmBuild = globalThis.document?.currentScript?.src
    ? new URL(document.currentScript.src).searchParams.get('build')
    : null;

/**
 * Carries the hosted build to sessions, workers and packaged binary inputs.
 * @param {string} path Relative application URL, including any session mode.
 * @returns {string} Versioned URL or the original local or external address.
 */
function pmAsset(path) {
    if (!pmBuild || offlineKit || /^(?:\.\.\/)?local\//.test(path)) {
        return path;
    }

    const url = new URL(path, document.baseURI);

    if (url.origin !== location.origin) {
        return path;
    }

    url.searchParams.set('build', pmBuild);

    return url.href;
}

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
        return fetch(pmAsset(path), options);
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
        frame.src = pmAsset(url);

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
    try {
        const record = await archiveTransaction('readonly', (store) => store.get([name, url]));

        if (record?.bytes instanceof Uint8Array) {
            return new Response(record.bytes, { headers: record.headers });
        }
    } catch {
        //try the previous cache when IndexedDB is unavailable
    }

    if (location.protocol === 'file:') {
        return;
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
    try {
        await archiveTransaction('readwrite', (store) =>
            store.put({ bytes, headers }, [name, url]),
        );

        return true;
    } catch {
        //an older browser may only offer Cache Storage
    }

    //only IndexedDB may accept a file URL as an archive key
    if (location.protocol === 'file:') {
        return false;
    }

    try {
        const store = await caches.open(name);

        await store.put(url, new Response(bytes, { headers }));

        return true;
    } catch {
        return false;
    }
}

// This namespace locates a candidate. The running Go worker checks its PMApp
// recipe before reuse, including older kits at the same URL.
const compilerCache = 'pm-anywhere-pmapp-279-v1';
const compilerCacheHeader = 'X-PM-Cached-Compiler';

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
                    return new Response(bytes, { headers: { [compilerCacheHeader]: 'candidate' } });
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

// Keep cached launches quiet. Each slow request owns its indicator until the
// first complete guest frame appears, even if another program starts sooner.
const launchDelayMS = 200;
const launchPhases = {
    loading: ['Loading', 'Laden'],
    downloading: ['Downloading', 'Herunterladen'],
    verifying: ['Verifying', 'Prüfen'],
    unpacking: ['Extracting', 'Entpacken'],
    starting: ['Starting', 'Starten'],
};

/** Shows one host-side transfer or startup without taking input from the user. */
class LaunchProgress {
    /**
     * Creates an independent indicator for one launch.
     * @param {string} name Application name from the desktop or file picker.
     */
    constructor(name) {
        this.name = name;
        this.row = document.createElement('section');
        this.label = document.createElement('span');
        this.bar = document.createElement('progress');
        this.detail = document.createElement('span');
        this.translate = () => this.render();

        this.label.setAttribute('role', 'status');
        this.detail.setAttribute('aria-hidden', 'true');
        this.row.append(this.label, this.detail, this.bar);

        this.timer = setTimeout(() => this.show(), launchDelayMS);

        this.update('loading');
    }

    /** Displays the pending launch and tracks later language changes. */
    show() {
        byId('launches').append(this.row);
        language.addEventListener('change', this.translate);
        this.render();
    }

    /**
     * Records a real stage, optionally with a byte count. Missing lengths stay
     * indeterminate. Only the phase name is a live announcement.
     * @param {string} phase Key in launchPhases.
     * @param {number} [received] Bytes read so far.
     * @param {number} [total] Expected uncompressed bytes, if known.
     */
    update(phase, received = 0, total = 0) {
        this.phase = phase;
        this.received = received;
        this.total = total;

        if (this.row.isConnected) {
            this.render();
        }
    }

    /** Updates the localized label and progress without stealing focus. */
    render() {
        const caption = this.name + ' · ' + local(...launchPhases[this.phase]);

        if (this.label.textContent !== caption) {
            this.label.textContent = caption;

            this.bar.setAttribute('aria-label', caption);
        }

        if (this.total > 0 && this.received <= this.total) {
            this.bar.max = this.total;
            this.bar.value = this.received;
            this.detail.textContent = Math.floor((100 * this.received) / this.total) + '%';
        } else {
            this.bar.removeAttribute('value');

            this.detail.textContent = this.received ? Math.ceil(this.received / 1024) + ' KiB' : '';
        }
    }

    /**
     * Reads an IDE response, forwarding actual byte counts while preserving
     * the existing cache and local-file paths.
     * @param {Response} response Checked toolkit response.
     * @returns {Promise<Uint8Array>} Original archive or a prepared kit.
     */
    async readKit(response) {
        if (!response.url || !response.body || typeof TransformStream === 'undefined') {
            return new Uint8Array(await response.arrayBuffer());
        }

        const progress = this;
        const total = response.headers.get('Content-Encoding')
            ? 0
            : Number(response.headers.get('Content-Length'));

        let received = 0;

        /**
         * Counts bytes as the browser releases them and forwards the original chunk.
         * @param {Uint8Array} chunk Decoded archive bytes.
         * @param {TransformStreamDefaultController<Uint8Array>} controller Stream output.
         */
        function countBytes(chunk, controller) {
            received += chunk.byteLength;

            progress.update('downloading', received, total);
            controller.enqueue(chunk);
        }

        const counter = new TransformStream({ transform: countBytes });
        const stream = response.body.pipeThrough(counter);

        return new Uint8Array(await new Response(stream).arrayBuffer());
    }

    /** Cancels a pending appearance or removes the indicator after completion. */
    finish() {
        clearTimeout(this.timer);
        language.removeEventListener('change', this.translate);
        this.row.remove();
    }
}

/**
 * Shows real compiler output and elapsed time while VPC builds a long unit.
 * Each display supplies its own labels without changing the guest screen.
 */
class VPBuildProgress {
    /**
     * Creates a timer that stays idle until a build or unit notification.
     * @param {Function} display Renders the last unit, count and elapsed seconds.
     */
    constructor(display) {
        this.display = display;
    }

    /** Returns whether a compiler job is keeping the guest editor busy. */
    get active() {
        return this.timer !== undefined;
    }

    /**
     * Starts on the compiler call, before the first unit is available.
     * @param {string} [name] Last completed unit, if the kit needs preparation.
     * @param {number} [completed] Number of completed interfaces.
     */
    update(name = '', completed = 0) {
        this.name = name;
        this.completed = completed;

        if (!this.active) {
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
        if (!this.active) {
            return false;
        }

        clearInterval(this.timer);

        this.timer = undefined;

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
        return new Worker(pmAsset(url));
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

    return new OfflineWorker(script);
}

/**
 * Starts one independent x86 worker. Its compiled Wasm module comes from
 * the owner after construction, including on opaque file origins.
 * @returns {Worker} Worker without any guest files or shared heap.
 */
function pmProcessor() {
    if (!offlineKit) {
        return new Worker(pmAsset('cpu-worker.js'));
    }

    return new OfflineWorker(new Blob([offlineKit.processor], { type: 'text/javascript' }));
}

/**
 * Starts a short-lived archive reader using the same code offline and on HTTP.
 * @returns {Worker} Isolated worker that receives the shared Go module.
 */
function pmUnpacker() {
    if (!offlineKit) {
        return new Worker(pmAsset('unpack.js'));
    }

    const script = new Blob([offlineKit.unpack], { type: 'text/javascript' });

    return new OfflineWorker(script);
}

/**
 * Keeps the local script alive until the worker reads it. WebKit can still
 * be loading the blob when the Worker constructor returns.
 */
class OfflineWorker extends Worker {
    /**
     * Starts a private worker and releases the URL if creation fails.
     * @param {Blob} script Packaged scripts and optional Wasm modules.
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
