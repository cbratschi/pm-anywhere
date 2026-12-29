/**
 * @file Drives the PM Anywhere offline desktop in isolated browser profiles.
 */
'use strict';

// These probes run exclusively in Playwright's disposable offline contexts.
const assert = require('node:assert/strict');
const path = require('node:path');
const { setTimeout: sleep } = require('node:timers/promises');
const { pathToFileURL } = require('node:url');
const { resultHeight } = require('./sysbench.cjs');

const localMirrors = new Map([
    ['https://cbratschi.github.io/pm-anywhere/downloads/pmvos2e_323.exe', 'pmview'],
    ['https://archive.org/cors/hobbes-archive-2020-02/os2/util/benchmark/sysb095d.zip', 'sysbench'],
]);

/**
 * Records the desktop clock before navigation and hooks each new engine once.
 * The normal guest, message queue and renderer still perform every operation.
 */
function observeDesktop() {
    if (window !== window.top) {
        return;
    }

    const now = () => performance.now();

    let shortcuts = 0;
    let origin = 0;
    let active;

    /**
     * Starts a measurement on the shared desktop clock.
     * @param {number} start Time in milliseconds since navigation.
     * @returns {object} Timers for this operation.
     */
    function timer(start) {
        return {
            start,
            runtime: 0,
            emulation: 0,
            entries: 0,
            render: 0,
            longest: 0,
            resizes: 0,
        };
    }

    /**
     * Times just the outer calls in each layer, keeping nested costs separate.
     * @param {Window} host Newly initialized guest frame.
     */
    function attach(host) {
        const node = host.frameElement.parentElement;
        const invoke = host.pmAction;
        const emulate = host.pmEmulate;
        const draw = host.render;

        let current = timer(origin);
        let size;
        let ready;
        let lastWork = 0;

        /** Records each x86 engine entry, including native code reached inside it. */
        host.pmEmulate = function (...args) {
            const start = now();

            try {
                return emulate.apply(this, args);
            } finally {
                current.entries++;

                current.emulation += now() - start;
            }
        };

        /** Measures a synchronous runtime request and any suspended guest work. */
        host.pmAction = function (...args) {
            const start = now();

            try {
                const result = invoke.apply(this, args);

                if (args[0] === 'resize') {
                    current.resizes++;

                    size = args.slice(1, 3);
                }

                return result;
            } finally {
                lastWork = now();

                const elapsed = lastWork - start;

                current.runtime += elapsed;
                current.longest = Math.max(current.longest, elapsed);
            }
        };

        /** Measures JavaScript presentation, which can itself call the runtime. */
        host.render = function (...args) {
            const start = now();

            try {
                return draw.apply(this, args);
            } finally {
                lastWork = now();
                current.render += lastWork - start;
            }
        };

        /** Marks the first unhidden client without waiting for Playwright polling. */
        function presented() {
            if (!node.classList.contains('starting')) {
                ready = now();

                observer.disconnect();
            }
        }

        const observer = new MutationObserver(presented);

        observer.observe(node, { attributes: true, attributeFilter: ['class'] });
        presented();

        host.bench = {
            /** Exposes the last logical PM client size delivered by the adapter. */
            get size() {
                return size;
            },

            /** Times the next operation independently of validation and setup. */
            begin() {
                current = timer(now());
            },

            /** Copies scalar timings only, excluding documents and guest memory. */
            end(step) {
                const { start, ...sample } = current;
                const stop = step === 'open' ? Math.max(ready, lastWork) : now();

                if (!(stop >= start)) {
                    throw Error('Missing start or end of ' + step);
                }

                if (step === 'open') {
                    sample.visible = ready - start;
                }

                return { step, ms: stop - start, ...sample };
            },
        };

        active = host;
    }

    /** Marks the first usable program shortcuts, before the default guest loads. */
    function checkShortcuts() {
        if (document.querySelector('#shortcuts [data-program="bitmapViewer"]')) {
            shortcuts = now();

            icons.disconnect();
        }
    }

    const icons = new MutationObserver(checkShortcuts);

    icons.observe(document, { childList: true, subtree: true });

    /** Hooks only frames created by this local desktop. */
    function onReady(event) {
        if (event.data?.type === 'ready' && event.source?.frameElement?.closest('#workspace')) {
            attach(event.source);
        }
    }

    window.addEventListener('message', onReady, true);

    window.benchDesktop = {
        /** Returns the time when program shortcuts became available. */
        get shortcuts() {
            return shortcuts;
        },

        /** Selects only the current session after a launch has completed. */
        current() {
            const host = active?.frameElement;

            return host && !host.parentElement.classList.contains('starting') ? host : null;
        },

        /** Starts an independent instance from the original desktop shortcut. */
        launch(key) {
            const button = document.querySelector('#shortcuts [data-program="' + key + '"]');

            if (!button || button.disabled) {
                throw Error('Shortcut unavailable for ' + key);
            }

            active = null;
            origin = now();

            button.click();
        },
    };
}

/**
 * Exercises the original OS/2 guest through the desktop adapter.
 * Commands use the same IDs as the native suite. Verification runs after timing.
 * @param {object} options Program, first action, resize path and optional workloads.
 * @returns {Promise<object[]>} Measurements ending at a browser frame opportunity.
 */
async function exerciseWindow({ app, steps, extended, second, resultHeight }) {
    const samples = [bench.end('open')];
    const nextImage = 202;
    const negative = 1087;
    const solarize = 1086;
    const expandAll = 5108;
    const dhrystone = 5121;
    const graphics = 5119;
    const dive = 5154;
    const maxWait = extended ? 8 * 60 * 1000 : 10000;

    /** Yields to the browser between PM updates. */
    function nextFrame() {
        return new Promise((resolve) => requestAnimationFrame(resolve));
    }

    /** Fails closed when the guest stalls or stops before the expected result. */
    async function until(done) {
        const deadline = performance.now() + maxWait;

        do {
            await nextFrame();

            if (
                !guest ||
                guest.code >= 0 ||
                guest.dialogs?.length ||
                performance.now() > deadline
            ) {
                throw Error('Guest stopped or timed out in ' + app);
            }
        } while (guest.busy || guest.starting || !done());
    }

    /** Runs one command, including asynchronous resume calls and a frame boundary. */
    async function measure(step, start, done = () => true) {
        bench.begin();
        start();
        await until(done);
        samples.push(bench.end(step));
    }

    /** Locates a specific program-drawn control in the current PM client. */
    function label(text) {
        const row = guest.canvas.runs.find((run) => run[3] === text);

        if (!row) {
            throw Error('Missing control ' + text);
        }

        return () => send('click', row[0] + 4, row[1] + 5, 0);
    }

    /** Reads the original bitmap canvas at its natural resolution. */
    function image() {
        const canvas = document.getElementById('bitmap');

        if (!canvas.width || !canvas.height || canvas.hidden) {
            throw Error('Missing image');
        }

        return canvas.getContext('2d').getImageData(0, 0, canvas.width, canvas.height);
    }

    /** Compares every component after an operation without timing the readback. */
    function compare(before, mode) {
        const after = image();

        if (after.width !== before.width || after.height !== before.height) {
            throw Error('Image dimensions changed during ' + mode);
        }

        let changed = false;

        for (let i = 0; i < before.data.length; i++) {
            const value = before.data[i];
            const expected = mode === 'negative' && i % 4 !== 3 ? 255 - value : value;

            if (mode !== 'different' && after.data[i] !== expected) {
                throw Error('Unexpected pixels after ' + mode);
            }

            changed ||= after.data[i] !== value;
        }

        if (mode === 'different' && !changed) {
            throw Error('Image never changed');
        }
    }

    /**
     * Confirms PMView drew a multicolor thumbnail above each file name. The sample
     * covers the same interior as the offline dialog test, outside the timed step.
     * @param {string} name Original BMP file name on the virtual drive.
     */
    function verifyThumbnail(name) {
        // Logical pixels inside the tile, excluding the border and label.
        const sampleWidth = 48;
        const sampleHeight = 75;
        const minimumColors = 16; // Reject blank tiles and plain selection backgrounds.
        const { picture, runs } = guest.canvas;
        const row = runs.find((item) => item[3] === name);
        const layer = document.querySelector('#filePane > canvas:not(.gpi, .pmGlyphs)');

        if (!picture || !row || !layer) {
            throw Error('Missing File Open thumbnail for ' + name);
        }

        const x = row[0] - picture.x;
        const y = row[1] - picture.y - sampleHeight;
        const pixels = layer.getContext('2d').getImageData(x, y, sampleWidth, sampleHeight);
        const colors = new Set(new Uint32Array(pixels.data.buffer));

        if (colors.size < minimumColors) {
            throw Error('Empty File Open thumbnail for ' + name);
        }
    }

    /** Times two visits to PMView's File Open dialog and both returns to the image. */
    async function fileDialog() {
        const fileOpen = 1003; // PMView Pro 3.23 File > Open command.
        const files = ['SPIRAL.BMP', 'JULIA.BMP'];
        const original = image();
        const title = guest.title;

        /** Checks both the desktop bounds and the size acknowledged by the session. */
        function settled(fixed) {
            const size = client.clientWidth + 'x' + client.clientHeight + '@' + devicePixelRatio;
            const host = frameElement.parentElement;

            return (
                host.classList.contains('fixedDialog') === fixed &&
                currentSize === size &&
                !pendingResize &&
                !resizeFrame
            );
        }

        /** Waits for both directory entries and the real Cancel button. */
        function populated() {
            const runs = guest.canvas?.runs;

            return (
                guest.modal &&
                guest.title === 'File Open' &&
                settled(true) &&
                frameElement.ownerViews.has(guest.modalDepth) &&
                runs &&
                [...files, 'Cancel'].every((name) => runs.some((row) => row[3] === name))
            );
        }

        /** Waits until the underlying document has its own input and final size. */
        function documentReady() {
            return (
                !guest.modal &&
                guest.title === title &&
                !frameElement.ownerViews.size &&
                settled(false)
            );
        }

        for (const prefix of ['', 'repeat ']) {
            await measure(prefix + 'file dialog', () => command(fileOpen), populated);

            // Both samples start at File > Open. Older runtimes finish all
            // thumbnails before handing the frame to the host.
            if (guest.background) {
                await until(() => populated() && !guest.background);
            }

            samples.push(bench.end(prefix + 'file thumbnails'));

            for (const name of files) {
                verifyThumbnail(name);
            }

            await measure(prefix + 'cancel file dialog', label('Cancel'), documentReady);
            compare(original, 'cancel');
        }
    }

    /** Tests the PMView filter, verifies the palette and checks exact Undo. */
    async function filters() {
        const before = image();

        await measure('negative', () => command(negative));
        compare(before, 'negative');

        const undo = guest.menus[1]?.children[0]?.id;

        if (undo === undefined) {
            throw Error('Missing Edit menu after Negative');
        }

        await measure('undo', () => command(undo));
        compare(before, 'undo');

        if (!second) {
            await measure('solarize dialog', () => command(solarize));

            if (!guest.modal) {
                throw Error('Missing Solarize dialog');
            }

            /** Waits for the actual document instead of timing an intermediate preview. */
            function restored() {
                const canvas = document.getElementById('bitmap');

                return (
                    !guest.modal &&
                    !frameElement.ownerViews.size &&
                    !pendingResize &&
                    !resizeFrame &&
                    canvas.width === before.width &&
                    canvas.height === before.height
                );
            }

            await measure('solarize', label('OK'), restored);

            if (guest.modal || guest.background) {
                throw Error('Solarize returned the owner before the filter finished');
            }

            compare(before, 'different');
            await measure('undo solarize', () => command(undo));
            compare(before, 'undo');
        }
    }

    /** Checks that the benchmark saw the expanded original results, including scrolling. */
    async function results() {
        await measure('accept', label('OK'));

        if (guest.modal || !guest.title.includes('Ready')) {
            throw Error('SysBench did not reach Ready');
        }

        if (second) {
            return;
        }

        await measure('expand', () => command(expandAll));

        const rowHeight = 16; // SysBench scrolls by one complete result row.

        for (let index = 0; index < steps; index++) {
            //the top row can disappear through the PS clip
            const before = guest.canvas.runs.find((row) => row[1] >= rowHeight);

            await measure('scroll', () => send('scroll', true, false));

            const moved =
                before &&
                guest.canvas.runs.some(
                    (row) =>
                        row[0] === before[0] &&
                        row[3] === before[3] &&
                        before[1] - row[1] === rowHeight,
                );

            if (!moved) {
                throw Error('Results did not scroll by one line');
            }
        }

        if (extended) {
            for (const [name, id] of [
                ['Dhrystone', dhrystone],
                ['PM Graphics', graphics],
                ['DIVE', dive],
            ]) {
                await measure(name, () => command(id));

                if (guest.modal || !guest.title.includes('Ready') || guest.dialogs?.length) {
                    throw Error('Incomplete SysBench test ' + name);
                }
            }

            if (!guest.canvas.runs.some((row) => row[3].includes('Dhrystone'))) {
                command(expandAll);
                await until(() => true);
            }

            const { width, height } = guest.canvas;

            send('resize', width, resultHeight);
            await until(() => guest.canvas.height === resultHeight);

            samples.at(-1).rows = guest.canvas.runs.map((row) => row[3]);

            send('resize', width, height);
            await until(() => guest.canvas.height === height);
        }
    }

    /** Changes actual window bounds, then waits for PM to acknowledge each client size. */
    async function resize() {
        const outer = frameElement.parentElement;
        const width = outer.offsetWidth;
        const height = outer.offsetHeight;
        const startWidth = client.clientWidth;
        const startHeight = client.clientHeight;
        const dx = 16;
        const dy = 10;

        for (let i = 1; i <= steps; i++) {
            const scale = Math.min(i, steps - i);
            const x = scale * dx;
            const y = scale * dy;

            /** Changes only host geometry, leaving the normal resize handler in control. */
            function change() {
                outer.style.width = width + x + 'px';
                outer.style.height = height + y + 'px';
            }

            /** Requires the requested geometry on both sides of the adapter. */
            function applied() {
                return (
                    client.clientWidth === startWidth + x &&
                    client.clientHeight === startHeight + y &&
                    bench.size?.[0] === client.clientWidth &&
                    bench.size?.[1] === client.clientHeight
                );
            }

            await measure('resize', change, applied);

            if (!samples.at(-1).resizes) {
                throw Error('Missed resize step ' + i);
            }
        }
    }

    switch (app) {
        case 'bitmapViewer': {
            const before = image();

            await measure('next', () => command(nextImage));
            compare(before, 'different');
            break;
        }

        case 'fileBrowser': {
            const name = 'NOTES.TXT';
            const row = guest.browser.runs.find((entry) => entry[3] === name);

            if (!row) {
                throw Error('Missing File Browser test document');
            }

            await measure('hover', () => send('move', row[0] + 4, row[1] + 5));

            if (!guest.browser.status.some((line) => line.includes(name))) {
                throw Error('File Browser did not update its status');
            }

            break;
        }

        case 'editor':
            await measure('type', () => send('key', 'x'.charCodeAt(0), 0, 0));

            if (!guest.canvas.runs.some((row) => row[3].startsWith('x'))) {
                throw Error('Editor did not insert the test character');
            }

            break;

        case 'mixomat':
            await measure('tab', label('Refresh'));

            if (!guest.canvas.runs.some((row) => row[3] === 'Master')) {
                throw Error('Mixomat did not change pages');
            }

            break;

        case 'pmview':
            if (!second) {
                await fileDialog();
            }

            await filters();
            break;

        case 'sysbench':
            await results();
            break;

        default:
            throw Error('Unknown program ' + app);
    }

    if (!second && app !== 'mixomat') {
        await nextFrame();
        await resize();
    }

    return samples;
}

/**
 * Tracks real pointer delivery and the last acknowledged resize on the frame's
 * own clock. The completion time includes the first frame after button release.
 * @param {object} target Expected logical client delta and gesture label.
 * @returns {object} CSS coordinates of the corner grip in the desktop viewport.
 */
function watchDrag({ dx, dy, step }) {
    const corner = frameElement.parentElement.querySelector('.resizeGrip.corner');
    const bounds = corner.getBoundingClientRect();
    // A frame scrollbar leaves only the outer strips of this grip clickable.
    const x = Math.floor(bounds.right) - 2;
    const y = Math.floor(bounds.bottom) - 2;
    const initial = client.clientWidth;
    const width = initial + dx;
    const height = client.clientHeight + dy;
    const deadline = performance.now() + 30000;
    const changes = new Set();
    const clock = corner.ownerDocument.defaultView.performance;

    if (corner.ownerDocument.elementFromPoint(x, y) !== corner) {
        throw Error('Resize grip is not reachable for ' + step);
    }

    let pressed;
    let released;
    let previous;
    let maxGap = 0;
    let moves = 0;
    let inputWait = 0;
    let releaseWait;

    /** Counts received motion events, which may be coalesced by the engine. */
    function moved(event) {
        inputWait = Math.max(inputWait, clock.now() - event.timeStamp);

        moves++;
    }

    /** Samples visible geometry while waiting for the guest's final update. */
    function tick() {
        const now = performance.now();

        if (now > deadline || !guest || guest.code >= 0 || guest.dialogs?.length) {
            window.dragResult = { error: 'Lost or stalled gesture during ' + step };

            return;
        }

        if (released === undefined) {
            if (client.clientWidth !== initial) {
                changes.add(client.clientWidth);
            }

            maxGap = Math.max(maxGap, now - previous);
            previous = now;
        } else if (
            !guest.busy &&
            !pendingResize &&
            !resizeFrame &&
            client.clientWidth === width &&
            client.clientHeight === height &&
            bench.size?.[0] === width &&
            bench.size?.[1] === height
        ) {
            window.dragResult = {
                ...bench.end(step),
                ms: now - pressed,
                release: now - released,
                maxGap,
                moves,
                frameWidths: changes.size,
                inputWait: Math.max(inputWait, releaseWait),
                releaseWait,
            };

            return;
        }

        requestAnimationFrame(tick);
    }

    /** Starts timing on the original grip's pointer press. */
    function press() {
        pressed = performance.now();
        previous = pressed;

        bench.begin();
        corner.addEventListener('pointermove', moved);
        requestAnimationFrame(tick);
    }

    /** Separates drag latency from final guest layout and redraw. */
    function release(event) {
        released = performance.now();
        releaseWait = Math.max(0, clock.now() - event.timeStamp);
        maxGap = Math.max(maxGap, released - previous);

        corner.removeEventListener('pointermove', moved);
    }

    window.dragResult = null;

    corner.addEventListener('pointerdown', press, { once: true });
    corner.addEventListener('pointerup', release, { once: true });

    return { x, y };
}

/**
 * Issues 24 moves at 60 Hz in each direction, even when the page is busy.
 * Waiting for each mouse acknowledgment would hide input queueing.
 * @param {import('playwright').Frame} frame Current guest on the offline desktop.
 * @returns {Promise<object[]>} Press-to-settle measurements and frame gaps.
 */
async function dragWindow(frame) {
    const mouse = frame.page().mouse;
    const steps = 24;
    const interval = 1000 / 60;
    const samples = [];

    for (const direction of [1, -1]) {
        const step = direction > 0 ? 'drag out' : 'drag back';
        const dx = direction * 144;
        const dy = direction * 84;
        const { x, y } = await frame.evaluate(watchDrag, { dx, dy, step });

        await mouse.move(x, y);
        await mouse.down();

        const start = performance.now();

        /** Schedules against one clock so a slow guest cannot stretch the input path. */
        async function sendPoint(_, index) {
            const point = index + 1;

            await sleep(Math.max(0, start + point * interval - performance.now()));

            if (point > steps) {
                const issued = performance.now() - start;

                await mouse.up();

                return issued;
            }

            await mouse.move(x + (point * dx) / steps, y + (point * dy) / steps);
        }

        const times = await Promise.all(Array.from({ length: steps + 1 }, sendPoint));

        await frame.waitForFunction(() => window.dragResult);

        const sample = await frame.evaluate(() => window.dragResult);

        assert.ok(!sample.error, sample.error);
        assert.ok(sample.resizes, 'Missing guest resize');
        samples.push({ ...sample, issued: times.at(-1), requests: steps });
    }

    return samples;
}

/**
 * Drags a real image selection once the resized document has settled. Time
 * through Selection Info, then clear the selection before opening the next instance.
 * @param {import('playwright').Frame} frame PMView showing the sample bitmap.
 * @returns {Promise<object>} Press-to-selection time including mouse dispatch.
 */
async function selectImage(frame) {
    const pane = frame.locator('#filePane');
    const info = frame.locator('.pmTool .toolName');
    const mouse = frame.page().mouse;
    const bounds = await pane.boundingBox();

    await mouse.move(bounds.x + 85, bounds.y + 85);
    await frame.evaluate(() => bench.begin());
    await mouse.down();
    await mouse.move(bounds.x + 210, bounds.y + 163);
    await mouse.up();
    await frame.waitForFunction(() => guest.tool && !guest.modal && !guest.busy);

    const result = await frame.evaluate(() => bench.end('selection'));

    assert.equal(await info.textContent(), 'Selection Info');
    await mouse.move(bounds.x + 315, bounds.y + 230);
    await mouse.click(bounds.x + 370, bounds.y + 258);
    await frame.waitForFunction(() => !guest.tool && !guest.busy);

    return result;
}

/**
 * Measures a normal file desktop in a fresh browser context. Optional downloads
 * use their exact local archive via Playwright and still undergo verification.
 * @param {import('playwright').Browser} browser Isolated headless browser.
 * @param {object} options Local demo directory, guest and benchmark settings.
 * @returns {Promise<object[]>} First and second launches in the same desktop.
 */
async function runWeb(browser, options) {
    const { root, app, archive, scale } = options;
    const context = await browser.newContext({
        viewport: { width: 1440, height: 980 },
        deviceScaleFactor: scale,
        locale: 'en-US',
        serviceWorkers: 'block',
    });
    const errors = [];

    /** Uses only the requested fixture. No network request leaves the context. */
    async function localOnly(route) {
        const key = localMirrors.get(route.request().url());

        if (key && key === app && archive) {
            return route.fulfill({
                path: archive,
                headers: {
                    'Content-Type': 'application/octet-stream',
                    'Access-Control-Allow-Origin': '*',
                },
            });
        }

        errors.push('Unexpected network request');

        return route.abort();
    }

    /** Rejects sockets so the offline run cannot silently use a network service. */
    function rejectSocket(socket) {
        errors.push('Unexpected WebSocket request');
        socket.close();
    }

    try {
        await context.route(/^https?:/i, localOnly);
        await context.routeWebSocket(/^wss?:/i, rejectSocket);

        const page = await context.newPage();
        const results = [];

        page.setDefaultTimeout(60000);
        page.on('pageerror', (error) => errors.push(error.message));

        await page.addInitScript(observeDesktop);
        await page.goto(pathToFileURL(path.join(root, 'index.html')).href, { waitUntil: 'commit' });

        /** Waits for the desktop to reveal the launched application. */
        async function opened() {
            await page.waitForFunction(
                () => benchDesktop.current() || document.querySelector('#downloadDialog')?.open,
            );

            if (await page.locator('#downloadDialog').isVisible()) {
                throw Error('Unavailable or invalid local archive for ' + app);
            }

            const element = await page.evaluateHandle(() => benchDesktop.current());
            const frame = await element.asElement().contentFrame();

            await frame.waitForFunction(
                () =>
                    typeof guest !== 'undefined' &&
                    guest?.title &&
                    !guest.busy &&
                    !guest.starting &&
                    !resizeFrame &&
                    !pendingResize,
            );

            return frame;
        }

        const viewer = await opened();

        if (app === 'bitmapViewer') {
            results.push({
                step: 'shortcuts',
                ms: await page.evaluate(() => benchDesktop.shortcuts),
            });
        }

        for (const second of [false, true]) {
            const initial = !second && app === 'bitmapViewer';

            if (!initial) {
                await page.evaluate((key) => benchDesktop.launch(key), app);
            }

            const frame = initial ? viewer : await opened();
            const samples = await frame.evaluate(exerciseWindow, {
                app,
                steps: options.steps,
                extended: options.extended,
                second,
                resultHeight,
            });

            for (const sample of samples) {
                if (second) {
                    sample.step = 'repeat ' + sample.step;
                }

                results.push(sample);
            }

            if (options.drag && !second && app !== 'mixomat') {
                results.push(...(await dragWindow(frame)));

                if (app === 'pmview') {
                    results.push(await selectImage(frame));
                }
            }
        }

        assert.deepEqual(errors, []);

        return results;
    } finally {
        await context.close();
    }
}

module.exports = { runWeb };
