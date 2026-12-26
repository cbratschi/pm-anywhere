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
