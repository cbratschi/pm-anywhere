'use strict';

// Exercise locally prepared file pages. No guest or book is embedded here.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { pathToFileURL } = require('node:url');

const { chromium, firefox } = require('playwright');

const target = path.resolve(process.argv[2] || '../browser');
const output = process.argv[3];
const channel = process.env.PM_BROWSER || 'chrome';
const timeout = 15000; // Allow slower first-time Wasm compilation on a clean profile.
const lineWheel = 120; // A single positive mouse wheel notch in CSS pixels.
const display = {
    viewport: { width: 1180, height: 820 },
    deviceScaleFactor: 1.5, // Exercise fractional-pixel glyph and control placement.
};

/**
 * Returns the first active PM client after a file page loads.
 * @param {import('playwright').Page} page Fresh browser desktop.
 * @param {string} app Private launcher basename.
 * @returns {Promise<import('playwright').Frame>} The guest session.
 */
async function launch(page, app) {
    await page.goto(pathToFileURL(path.join(target, app + '.html')).href);
    await page.locator('iframe').first().waitFor({ state: 'attached' });

    const frame = page.frames()[1];

    await frame.waitForFunction(() => typeof guest !== 'undefined' && guest?.title && !guest.busy);
    await page.locator('.window:not(.starting)').first().waitFor();

    return frame;
}

/**
 * Waits for a caption in a guest paint, including dynamic window handles.
 * @param {import('playwright').Frame} frame Live guest.
 * @param {string} suffix Expected end of a rendered label.
 */
async function label(frame, suffix) {
    await frame.waitForFunction(
        (text) => !guest.busy && guest.canvas?.runs.some((run) => run[3].endsWith(text)),
        suffix,
    );
}

/**
 * Clicks inside a rendered label or link without assuming a fixed window origin.
 * @param {import('playwright').Frame} frame Active guest.
 * @param {string} text Full caption.
 * @param {boolean} double Send a double-click.
 */
async function click(frame, text, double = false) {
    const inset = { x: 3, y: 6 }; // Logical pels inside the first printed character.

    await label(frame, text);

    const point = await frame.evaluate(
        (caption) => guest.canvas.runs.find((run) => run[3] === caption)?.slice(0, 2),
        text,
    );

    assert.ok(point, 'Missing caption ' + text);

    const pane = frame.locator('#filePane');
    const position = { x: point[0] + inset.x, y: point[1] + inset.y };

    if (double) {
        await pane.dblclick({ position });
    } else {
        await pane.click({ position });
    }
}

/**
 * Saves only the foreground PM window when an evidence directory is requested.
 * @param {import('playwright').Page} page Desktop under test.
 * @param {string} name Capture basename.
 */
async function capture(page, name) {
    if (output) {
        await page
            .locator('.window:not(.ownerView)')
            .last()
            .screenshot({
                path: path.join(output, name + '.png'),
            });
    }
}

/**
 * Closes one independent session and waits until its iframe is gone.
 * @param {import('playwright').Frame} frame Active guest.
 */
async function close(frame) {
    await Promise.all([
        frame.page().waitForEvent('framedetached', (previous) => previous === frame),
        frame.locator('#closeApp').click(),
    ]);
}

/**
 * Exercises PMCalc's original captions, push buttons, angle selectors and keys.
 * @param {import('playwright').Page} page Private PMCalc page.
 */
async function calculator(page) {
    const frame = await launch(page, 'pmcalc');

    for (const text of ['0.', 'π', '÷', '∙', 'x↔y', 'x↔M']) {
        await label(frame, text);
    }

    await capture(page, 'pmcalc');

    for (const text of ['7', 'x', '6', '=']) {
        await click(frame, text);
    }

    await label(frame, '42.');
    await click(frame, 'AC');
    await label(frame, '0.');
    await frame.locator('#title').click();
    await page.keyboard.type('2+3*4');
    await page.keyboard.press('Enter');
    await label(frame, '14.');
    await click(frame, 'Rad');
    await click(frame, 'π');
    await label(frame, '3.14159265359');
    await close(frame);
}

/**
 * Saves an actual tree through the guest dialog and downloads the resulting
 * OS/2 graphics object from the virtual drive.
 * @param {import('playwright').Frame} frame PMTree session showing its own frame.
 */
async function saveTree(frame) {
    const file = 'C:\\PMTREE.MET';
    const picker = frame.locator('#picker');
    const menu = frame.locator('#menus').getByRole('menuitem', { name: 'Window', exact: true });

    await menu.click();
    await frame.locator('.popup button').filter({ hasText: 'Save to Metafile' }).click();
    await label(frame, 'Name:');
    await frame.locator('#filePane input.pmField').fill(file);
    await click(frame, 'OK');
    await frame.waitForFunction(() => !guest.busy && !guest.modal);
    await label(frame, ' Tree Window');
    await frame.locator('#system').click();
    await frame
        .locator('.popup button')
        .filter({ hasText: /^Export…$/ })
        .click();
    await picker.locator('#files').selectOption(file);

    const download = frame.page().waitForEvent('download');

    await picker.locator('#exportFiles').click();

    const saved = await download;
    const data = fs.readFileSync(await saved.path());

    assert.equal(saved.suggestedFilename(), 'PMTREE.MET');
    assert.ok(data.includes(' Tree Window') && data.includes(' Titlebar'));

    if (output) {
        fs.writeFileSync(path.join(output, saved.suggestedFilename()), data);
    }
}

/**
 * Opens the desktop tree, navigates it by retained segment hit testing and
 * checks the original Help menu with its sibling library attached.
 * @param {import('playwright').Page} page Private PMTree page.
 */
async function tree(page) {
    const frame = await launch(page, 'pmtree');
    const menus = frame.locator('#menus');

    await menus.getByRole('menuitem', { name: 'Window', exact: true }).click();
    await frame.locator('.popup button').filter({ hasText: 'Desktop' }).click();
    await label(frame, 'PMTREE 3.0');
    await click(frame, 'PMTREE 3.0', true);
    await label(frame, ' Tree Window');
    await label(frame, ' Titlebar');
    await capture(page, 'pmtree');
    await saveTree(frame);
    await menus.getByRole('menuitem', { name: 'Help', exact: true }).click();
    await frame.locator('.popup button').filter({ hasText: 'Keys help' }).click();
    await label(frame, 'Help for Key Assignments');

    assert.equal(await frame.evaluate(() => guest.modal), true);

    await click(frame, 'Close');
    await frame.waitForFunction(() => !guest.modal && !guest.busy);
    await label(frame, ' Tree Window');
    await close(frame);
}

/**
 * Searches a multi-panel Toolkit manual and checks the actual viewport
 * links after a scroll and a round trip through Previous.
 * @param {import('playwright').Frame} frame GPI2.INF session.
 */
async function splitBook(frame) {
    const query = frame.locator('#filePane input.pmField');
    const heading = 'GpiPlayMetaFile';

    await query.fill(heading);
    await query.press('Enter');
    await label(frame, 'Suchergebnisse (31)');
    await click(frame, heading);
    await label(frame, 'Remarks');
    await frame.waitForFunction(
        () => !guest.busy && guest.canvas.runs.some((run) => run[3].includes('INCL_GPIMETAFILES')),
    );
    await capture(frame.page(), 'gpi-panels');
    await click(frame, 'Parameters');
    await frame.waitForFunction(
        () => !guest.busy && guest.canvas.runs.some((run) => run[3].includes('Count of elements')),
    );

    const before = await frame.evaluate(() => guest.canvas.runs.map((run) => run[3]).join('\n'));

    await frame.locator('#filePane').hover();
    await frame.page().mouse.wheel(0, lineWheel);
    await frame.waitForFunction(
        (text) => !guest.busy && guest.canvas.runs.map((run) => run[3]).join('\n') !== text,
        before,
    );

    const scrolled = await frame.evaluate(() => guest.canvas.runs.map((run) => run[3]).join('\n'));

    await click(frame, 'Remarks');
    await frame.waitForFunction(
        () =>
            !guest.busy &&
            guest.canvas.runs.some((run) => run[3].includes('executes the contents')),
    );
    await label(frame, 'Example Code');
    await click(frame, 'Zurück');
    await frame.waitForFunction(
        (text) => !guest.busy && guest.canvas.runs.map((run) => run[3]).join('\n') === text,
        scrolled,
    );
    await click(frame, 'Zurück');
    await frame.waitForFunction(
        () => !guest.busy && guest.canvas.runs.some((run) => run[3].includes('INCL_GPIMETAFILES')),
    );
    await click(frame, 'Zurück');
    await label(frame, 'Suchergebnisse (31)');
}

/**
 * Opens several selected manuals over an existing reader using the desktop
 * file picker. Original illustrations and the first reading position must survive.
 * @param {import('playwright').Page} page Private desktop.
 * @param {import('playwright').Frame} initial Reader that should remain open.
 */
async function moreBooks(page, initial) {
    const books = [
        process.env.PMANYWHERE_TEST_HLP,
        process.env.PMANYWHERE_TEST_INF,
        process.env.PMANYWHERE_TEST_GPI,
    ].filter(Boolean);

    if (!books.length) {
        return;
    }

    await page.locator('#start').click();

    const [chooser] = await Promise.all([
        page.waitForEvent('filechooser'),
        page.locator('#openHelp').click(),
    ]);

    assert.ok(chooser.isMultiple());

    await chooser.setFiles(books);
    await page.waitForFunction(
        (count) => document.querySelectorAll('.window:not(.starting) iframe').length === count,
        books.length + 1,
    );

    for (const frame of page.frames().slice(2).reverse()) {
        await frame.waitForFunction(
            () => typeof guest !== 'undefined' && guest?.title && !guest.busy,
        );
        await label(frame, 'Inhalt');

        const title = await frame.evaluate(() => guest.title);

        if (title === 'PMView Help') {
            await click(frame, 'General Help');
            await frame.waitForFunction(() => guest.canvas?.picture && !guest.busy);
            await capture(page, 'pmview-help');
        } else if (title === `PM123 User's Manual`) {
            await click(frame, 'Migrating to PM123 1.40');
            await frame.waitForFunction(() => guest.canvas?.picture && !guest.busy);
        } else if (title === 'GPI Guide and Reference') {
            await splitBook(frame);
        } else {
            assert.fail('Unexpected test book ' + title);
        }

        await close(frame);
    }

    await label(initial, 'Suchergebnisse (3)');
}

/**
 * Checks the independent HLP reader with scrolling, the compiled keyword
 * index, link history, entry-field search and language changes.
 * @param {import('playwright').Page} page Private PMTREE.HLP page.
 */
async function reader(page) {
    const frame = await launch(page, 'help');

    await label(frame, 'PMTREE Main Window');
    await frame.locator('#filePane').hover();
    await page.mouse.wheel(0, lineWheel);
    await frame.waitForFunction(() => guest.canvas.runs[1][3] !== 'PMTREE Main Window');
    await click(frame, 'Index');
    await label(frame, 'Enter Metafile Name Dialog');
    await capture(page, 'help-index');
    await click(frame, 'Cancel Button');
    await frame.waitForFunction(() => guest.canvas.runs[0][3] === 'Cancel Button');

    const query = frame.locator('#filePane input.pmField');

    await query.fill('Desktop');
    await query.press('Enter');
    await label(frame, 'Search results (3)');
    await click(frame, 'Help for Parent');
    await frame.waitForFunction(() => guest.canvas.runs[0][3] === 'Help for Parent');
    await click(frame, 'Previous');
    await label(frame, 'Search results (3)');
    await page.locator('#languageButton').click();
    await page.locator('#languageList-de').click();
    await label(frame, 'Suchergebnisse (3)');
    await moreBooks(page, frame);
    await click(frame, 'Zurück');
    await frame.waitForFunction(() => guest.canvas.runs[0][3] === 'Cancel Button');
    await close(frame);
}

/**
 * Instruments Web Audio in each isolated test frame. The real audio source
 * still receives all PCM samples and fires its own completion event.
 */
function observeAudio() {
    const start = AudioBufferSourceNode.prototype.start;
    const left = 0; // Web Audio channel indices begin at zero.

    /** Records the real packet size, sample rate, signal and drain event. */
    AudioBufferSourceNode.prototype.start = function observedStart(...args) {
        const buffer = this.buffer;
        const signal = buffer.getChannelData(left).some((sample) => sample !== 0);

        console.debug('pcm-start', buffer.length, buffer.sampleRate, signal, this.context.state);
        this.addEventListener('ended', () => console.debug('pcm-end'));

        return start.apply(this, args);
    };
}

/**
 * Plays the full local chime through the windowless QPlay guest. A blocked
 * autoplay policy must wait for a click before sending its first packet.
 * @param {import('playwright').Page} page Private QPlay page.
 */
async function sound(page) {
    const rate = 22050; // CHIME.WAV uses 22.05 kHz, independent of the host device.
    const duration = 1.5; // Length of the local fixture in seconds.
    const polling = 50; // Milliseconds. A hidden player does not receive animation frames.

    let frames = 0;
    let packets = 0;
    let ended = 0;
    let audible = false;

    /** Collects packet counts outside the session that will close after playback. */
    function collect(message) {
        const [tag, count, hz, signal, state] = message.text().split(' ');

        if (tag === 'pcm-start') {
            assert.equal(Number(hz), rate);
            assert.equal(state, 'running');

            packets++;

            frames += Number(count);
            audible ||= signal === 'true';
        } else if (tag === 'pcm-end') {
            ended++;
        }
    }

    page.on('console', collect);

    await page.addInitScript(observeAudio);
    await page.goto(pathToFileURL(path.join(target, 'qplay.html')).href);
    await page.locator('iframe').first().waitFor({ state: 'attached' });

    const frame = page.frames()[1];

    await frame.waitForFunction(
        () =>
            typeof guest !== 'undefined' &&
            guest?.audioOnly &&
            (document.getElementById('message').open || playback.context?.state === 'running'),
        null,
        { polling },
    );

    const ok = frame.locator('#message button:visible').last();

    if (await ok.isVisible()) {
        await ok.click();
    }

    await page.waitForFunction(() => !document.querySelector('iframe'));

    assert.ok(audible, 'No nonzero PCM reached the browser');
    assert.equal(frames, rate * duration);
    assert.equal(ended, packets);

    console.log('QPlay delivered %d PCM frames in %d packets.', frames, packets);
}

/**
 * Starts both Pascal control samples from their local shortcuts.
 * @param {import('playwright').Page} page New desktop.
 */
async function controls(page) {
    for (const [name, text] of [
        ['controls', 'Buttons and notebook'],
        ['pmcheck', 'Signed short'],
    ]) {
        const frame = await launch(page, name);

        await label(frame, text);
        await close(frame);
    }
}

/**
 * Runs each group with separate desktop preferences, offline networking and
 * session lifetime. Never allow optional web downloads during these checks.
 */
async function main() {
    const browser = await (channel === 'firefox'
        ? firefox.launch({ executablePath: process.env.PM_FIREFOX_EXECUTABLE })
        : chromium.launch({ channel }));

    try {
        if (output) {
            fs.mkdirSync(output, { recursive: true });
        }

        for (const check of [calculator, tree, reader, sound, controls]) {
            const page = await browser.newPage({ ...display, offline: true });
            const failures = [];

            page.setDefaultTimeout(timeout);
            page.on('pageerror', (error) => failures.push(error.message));

            /** Fail on remote requests even when offline mode blocks the response. */
            page.on('request', (request) => {
                if (/^https?:/.test(request.url())) {
                    failures.push('Unexpected network request');
                }
            });

            try {
                await check(page);

                assert.deepEqual(failures, []);

                console.log(channel, check.name, 'passed');
            } catch (error) {
                if (output) {
                    await page
                        .screenshot({ path: path.join(output, check.name + '-failure.png') })
                        .catch(() => {}); // Preserve the original failure if the renderer stopped.
                }

                throw error;
            } finally {
                await page.close();
            }
        }
    } finally {
        await browser.close();
    }
}

/**
 * Reports the first failed scenario after closing its browser.
 * @param {Error} error Failure from a browser or assertion.
 */
function reportFailure(error) {
    const failed = 1; // Node process status for a failed browser scenario.

    console.error(error);

    process.exitCode = failed;
}

main().catch(reportFailure);
