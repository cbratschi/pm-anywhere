'use strict';

// Exercise public or private desktops through normal mouse and keyboard events.
const assert = require('node:assert/strict');
const { createHash } = require('node:crypto');
const fs = require('node:fs');
const path = require('node:path');
const { setTimeout: sleep } = require('node:timers/promises');
const { pathToFileURL } = require('node:url');

const { chromium, firefox, webkit } = require('playwright');

const { checkPlayback, pmWorkers } = require('./check-host.cjs');
const { scores, resultHeight } = require('./sysbench.cjs');

const channel = process.env.PM_BROWSER || 'msedge';
const desktop = process.argv.includes('--desktop');
const target = process.argv.slice(2).find((arg) => !arg.startsWith('--'));
const online = process.argv.includes('--online');
const site = online && new URL(target || 'https://cbratschi.github.io/pm-anywhere/');
const root = path.resolve(online ? '.' : target || (desktop ? 'demo' : 'release/private/Browser'));
const selected = process.env.PM_TEST_APPS && process.env.PM_TEST_APPS.split(',');
const fullSuite = process.argv.includes('--sysbench-all');
const paceMedia = process.argv.includes('--pace-media');
const touch = process.argv.includes('--touch');
const resultPath = process.env.PMANYWHERE_SYSBENCH_RESULT;
const trialURL = 'https://cbratschi.github.io/pm-anywhere/downloads/pmvos2e_323.exe';

// The host window option belongs only to the native desktop adapter.
const webStyles = ['OS/2 Warp 4', 'OS/2 Warp 3', 'CandyBarZ', 'eComStation'];

// Keep benchmark runs at native density. At 150% a single PM rule spans two
// physical pixels, and dragging a dialog can cross half-pixel boundaries.
const benchmarkDensity = 1;
const defaultDensity = 1.25;
const halfPixelDensity = 1.5;
const testDensity = process.argv.includes('--scale-150') ? halfPixelDensity : defaultDensity;

// Report a failed scenario or runner error to the caller after closing the browser.
const testFailureExitCode = 1;

/**
 * Returns the rendered client text without copying the guest framebuffer.
 */
function clientText() {
    return guest.canvas.runs.map((row) => row[3]);
}

/**
 * Returns the displayed calculator value above the keypad in client coordinates.
 * PM may paint the last button in the dialog template before the display.
 * @returns {string[]} All labels on the topmost visible text row.
 */
function calculatorDisplay() {
    const rows = guest.canvas.runs;
    const top = Math.min(...rows.map((row) => row[1]));

    return rows.filter((row) => row[1] === top).map((row) => row[3]);
}

/**
 * Clicks the first matching guest-drawn label in logical client coordinates.
 * @param {import('playwright').Frame} frame Active guest frame.
 * @param {string} label Exact caption from the guest.
 */
async function clickLabel(frame, label) {
    const point = await frame.evaluate(
        (name) => guest.canvas.runs.find((row) => row[3] === name)?.slice(0, 2),
        label,
    );

    assert.ok(point, 'Missing control ' + label);

    await frame.locator('#filePane').click({ position: { x: point[0] + 5, y: point[1] + 6 } });
}

/**
 * Selects an item in the original guest menu, including its enabled state.
 */
async function choose(frame, heading, caption) {
    await frame.locator('#menus').getByRole('menuitem', { name: heading, exact: true }).click();
    await frame.locator('.popup button').filter({ hasText: caption }).click();
}

/**
 * Checks the actual displayed bitmap, including frames with no new pixel payload.
 */
function bitmap() {
    return document.querySelector('#bitmap').toDataURL();
}

/**
 * Changes the desktop language and checks the complete menu bar in both modes.
 * @param {import('playwright').Page} page Offline desktop.
 * @param {import('playwright').Frame} frame Active guest window.
 * @param {string[]} german Expected menu bar when the host uses German.
 */
async function checkLanguage(page, frame, german) {
    const labels = frame.locator('#menus button');
    const original = await labels.allTextContents();

    await page.locator('#languageButton').click();
    await page.locator('#languageList-de').click();
    await frame.waitForFunction(() => document.documentElement.lang === 'de');
    assert.deepEqual(await labels.allTextContents(), german);

    await page.locator('#languageButton').click();
    await page.locator('#languageList-en').click();
    await frame.waitForFunction(() => document.documentElement.lang === 'en');
    assert.deepEqual(await labels.allTextContents(), original);
}

/**
 * Clicks the title and reverses a resize while the desktop temporarily
 * constrains the document. The original bounds must return at full width.
 * @param {import('playwright').Frame} frame Resized Bitmap Viewer.
 */
async function checkConstrainedFrame(frame) {
    const page = frame.page();
    const host = await frame.frameElement();
    const viewport = page.viewportSize();
    const original = await host.boundingBox();
    const narrow = { width: 405, height: 660 };

    await page.setViewportSize(narrow);

    const area = await page.locator('#workspace').boundingBox();
    const height = Math.min(original.height, area.height);

    await frame.waitForFunction(hasGuestSize, [area.width, height]);
    await frame.locator('#title').click();

    const box = await host.boundingBox();
    const x = box.x + box.width - 2;
    const y = box.y + box.height / 2;
    const distance = 50;

    await page.mouse.move(x, y);
    await page.mouse.down();
    await page.mouse.move(x - distance, y);
    await frame.waitForFunction(hasGuestSize, [area.width - distance, height]);

    await page.mouse.move(x, y);
    await page.mouse.up();
    await frame.waitForFunction(hasGuestSize, [area.width, height]);

    await page.setViewportSize(viewport);
    await frame.waitForFunction(hasGuestSize, [original.width, original.height]);

    assert.deepEqual(await host.boundingBox(), original);
}

/**
 * Drags all eight grips, checking the opposite edges and the final guest size.
 * @param {import('playwright').Frame} frame Resizable document.
 */
async function checkFrameEdges(frame) {
    const page = frame.page();
    const host = await frame.frameElement();
    const original = await host.boundingBox();
    const inset = 2;
    const distance = 24;

    for (const edge of ['nw', 'n', 'ne', 'e', 'se', 's', 'sw', 'w']) {
        const box = await host.boundingBox();
        const left = edge.includes('w');
        const top = edge.includes('n');
        const horizontal = left || edge.includes('e');
        const vertical = top || edge.includes('s');
        const x = box.x + (horizontal ? (left ? inset : box.width - inset) : box.width / 2);
        const y = box.y + (vertical ? (top ? inset : box.height - inset) : box.height / 2);
        const dx = horizontal ? (left ? -distance : distance) : 0;
        const dy = vertical ? (top ? -distance : distance) : 0;

        await page.mouse.move(x, y);
        await page.mouse.down();
        await page.mouse.move(x - dx, y - dy);
        await page.mouse.move(x + dx, y + dy);
        await page.mouse.up();
        await frame.waitForFunction(hasGuestSize, [
            box.width + Math.abs(dx),
            box.height + Math.abs(dy),
        ]);

        const moved = await host.boundingBox();

        assert.ok(
            Math.abs(moved.x - box.x - Math.min(dx, 0)) <= 1,
            edge + ' moved the opposite side',
        );
        assert.ok(
            Math.abs(moved.y - box.y - Math.min(dy, 0)) <= 1,
            edge + ' moved the opposite side',
        );
    }

    const expanded = await host.boundingBox();
    const title = frame.locator('#title');

    assert.ok(expanded.width > original.width && expanded.height > original.height);

    await title.dblclick();
    await page.locator('.window.full').waitFor();
    assert.equal(await page.locator('.window.full .resizeGrip:visible').count(), 0);

    await title.dblclick();
    await page.locator('.window.full').waitFor({ state: 'detached' });
    await frame.waitForFunction(hasGuestSize, [expanded.width, expanded.height]);
    assert.deepEqual(await host.boundingBox(), expanded);
}

/**
 * Checks the two Warp 4 frame rules on fixed dialogs and resize grips
 * without changing the client inset or the separately shaded caption.
 * @param {import('playwright').Locator} dialog Host dialog or guest PM frame.
 */
async function checkPMFrame(dialog) {
    /** Reads the actual edges, including the guest frame's noninteractive border. */
    function edges(node) {
        const guestFrame = node.id === 'frame';
        const frame = getComputedStyle(node, guestFrame ? '::before' : null);
        const caption = getComputedStyle(
            node.querySelector(guestFrame ? '#title' : '.pmCaption b'),
        );
        const client = guestFrame && node.querySelector('#client');

        return {
            clientEdges: client && [
                client.offsetLeft,
                node.clientWidth - client.offsetLeft - client.offsetWidth,
            ],
            border: parseFloat(frame.borderTopWidth),
            inset: parseFloat(frame.getPropertyValue('--pm-inset')),
            frame: [frame.borderTopColor, frame.borderBottomColor],
            caption: [caption.borderBottomColor, caption.borderTopColor],
            relief: frame.boxShadow,
        };
    }

    const { frame, caption, border, inset, relief, clientEdges } = await dialog.evaluate(edges);
    const seamlessInset = 4; // Warp document grips and dialog borders in logical PM pixels.
    const frameRule = 1; // One logical pel per line inside the frame inset.
    const dark = 'rgb(128, 128, 128)';
    const light = 'rgb(255, 255, 255)';
    const outer = 'rgb(0, 0, 0)';

    if (clientEdges) {
        assert.deepEqual(clientEdges, [seamlessInset, seamlessInset]);
    }

    assert.equal(inset, seamlessInset);
    assert.equal(border, frameRule);
    assert.deepEqual(frame, [dark, outer]);
    assert.ok(relief.includes(light) && relief.includes(dark));
    assert.notEqual(caption[0], caption[1]);
    assert.notDeepEqual(caption, frame);
}

/**
 * Confirms that the desktop settings use the same menu as Start.
 * Test cancellation by key and by a click in the guest's separate document.
 * @param {import('playwright').Page} page Application desktop.
 * @param {import('playwright').Frame} frame Active File Browser.
 */
async function checkDesktopPickers(page, frame) {
    const theme = page.locator('#stylePickerButton');
    const list = page.locator('#stylePickerList');
    const active = list.locator('[aria-checked=true]');
    const model = page.locator('#stylePicker');

    await theme.click();
    await list.waitFor();
    assert.deepEqual(await list.locator('button').allTextContents(), webStyles);
    assert.deepEqual(await frame.locator('#stylePicker option').allTextContents(), webStyles);
    assert.equal(await active.textContent(), 'OS/2 Warp 4');
    assert.equal(await model.isVisible(), false);

    /**
     * Checks that the PM arrow stays inside the ordinary Start button padding.
     * @param {HTMLButtonElement} button Desktop theme selector.
     */
    function matchesStart(button) {
        const start = getComputedStyle(document.getElementById('start'));
        const arrow = getComputedStyle(button, '::after');
        const panel = document.getElementById(button.getAttribute('aria-controls'));

        return (
            panel.className === document.getElementById('programs').className &&
            arrow.clipPath.startsWith('polygon(') &&
            getComputedStyle(button).gap === start.gap &&
            parseFloat(getComputedStyle(button).paddingRight) > 0
        );
    }

    assert.ok(await theme.evaluate(matchesStart));
    await page.keyboard.press('ArrowDown');
    assert.equal(await list.locator('button:focus').textContent(), 'OS/2 Warp 3');
    assert.equal(await model.inputValue(), 'warp4');
    await page.keyboard.press('Escape');
    await list.waitFor({ state: 'hidden' });

    await theme.press('Alt+ArrowDown');
    await list.waitFor();
    await frame.locator('#title').click();
    await list.waitFor({ state: 'hidden' });
    assert.equal(await model.inputValue(), 'warp4');
}

/**
 * Closes the host's program picker without launching a second guest.
 * @param {import('playwright').Frame} frame Active application session.
 */
async function checkProgramDialog(frame) {
    const dialog = frame.locator('#programs');

    await frame.evaluate(() => {
        void chooseMember('test.zip', ['first.exe', 'test.exe']);
    });
    await dialog.waitFor();
    await checkPMFrame(dialog);
    assert.equal(await dialog.locator('#members').inputValue(), 'test.exe');
    await dialog.getByRole('button', { name: 'Close', exact: true }).click();
    await dialog.waitFor({ state: 'hidden' });
    assert.equal(await dialog.evaluate((node) => node.returnValue), 'cancel');
}

/**
 * Uses the visible WinFileDlg row after the preceding dialog was closed.
 * The first click may repaint the list but must leave its focus intact.
 * @param {import('playwright').Frame} frame Bitmap Viewer window.
 * @param {string} file Image already present in the private virtual drive.
 * @param {'Return'|'double-click'} action Final selection gesture.
 */
async function checkFileListActivation(frame, file, action) {
    await choose(frame, 'File', /^Open/);
    await frame.waitForFunction(() => guest.modal && !guest.busy);

    const list = frame.locator('#filePane select.pmField[size]').filter({
        has: frame.getByRole('option', { name: file, exact: true }),
    });
    // A host list may resolve an empty point to its nearest option. Only
    // populated PM rows can select or activate a file.
    const blank = await list.evaluate((node) => {
        const field = guest.canvas.fields.find(
            (item) => String(item.handle) === node.dataset.handle,
        );
        const height = node.options.length * field.rowHeight;

        if (height >= field.rows.height) {
            return null;
        }

        return {
            x: field.rows.width / 2,
            y: (height + field.rows.height) / 2,
            selection: node.selectedIndex,
        };
    });

    assert.ok(blank, 'Expected some space below the last file');
    await list.click({ position: { x: blank.x, y: blank.y } });
    assert.equal(await list.evaluate((node) => node.selectedIndex), blank.selection);

    /** The native select and its PM overlay share the same row centers. */
    const position = await list.evaluate((node, name) => {
        const option = Array.from(node.options).find((row) => row.label === name);
        const row = option.getBoundingClientRect();

        return {
            x: Math.floor(row.width / 2),
            y: Math.floor(row.y - node.getBoundingClientRect().y + row.height / 2),
        };
    }, file);

    if (action === 'Return') {
        await list.click({ position });
        await frame.waitForFunction(() => guest.modal && !guest.busy);
        assert.equal(await list.evaluate((node) => node === document.activeElement), true);
        await frame.page().keyboard.press('Enter');
    } else {
        await list.dblclick({ position });
    }

    await frame.waitForFunction((name) => !guest.modal && guest.title.includes(name), file);
    await frame.page().locator('.ownerView').waitFor({ state: 'detached' });
}

/**
 * Navigates both ways through the image collection, then opens a separate image.
 */
async function bitmapViewer(page, frame) {
    const original = await frame.evaluate(bitmap);

    await checkLanguage(page, frame, ['Datei', 'Bitmap', 'Hilfe']);
    await frame.locator('#system').click();
    await frame.locator('.popup button:disabled').filter({ hasText: 'Temporary C:' }).waitFor();
    await frame.locator('.popup button').filter({ hasText: 'End session' }).click();
    await frame.locator('#endSession[open] button[value="cancel"]:focus').waitFor();
    await page.keyboard.press('Escape');
    await frame.locator('#endSession').waitFor({ state: 'hidden' });
    assert.equal(await frame.evaluate(bitmap), original);

    if (desktop && !online) {
        await checkProgramDialog(frame);
    }

    await choose(frame, 'Bitmap', /^Next/);
    assert.ok((await frame.evaluate(bitmap)) !== original);

    await choose(frame, 'Bitmap', /^Previous/);
    assert.ok((await frame.evaluate(bitmap)) === original);

    await choose(frame, 'File', /^Open/);
    await frame.waitForFunction(() => guest.modal);
    await checkPMFrame(frame.locator('#frame'));

    const filter = frame.locator('#filePane select.pmField').filter({
        has: frame.locator('option').filter({ hasText: /^\*\.BMP$/ }),
    });

    await filter.click();
    assert.equal(await filter.getAttribute('aria-expanded'), 'true');
    await filter.press('ArrowDown');
    await clickLabel(frame, 'Cancel');
    assert.equal(await filter.getAttribute('aria-expanded'), 'false');
    assert.equal(await filter.inputValue(), '*.BMP');

    const files = frame.locator('#filePane select.pmField').filter({
        has: frame.locator('option').filter({ hasText: /^JULIA\.BMP$/ }),
    });

    await files.selectOption({ label: 'JULIA.BMP' });
    await frame.waitForFunction(() => !guest.busy && guest.modal);
    await clickLabel(frame, 'Open');
    await frame.waitForFunction(() => guest.title.includes('JULIA.BMP'));
    await page.locator('.ownerView').waitFor({ state: 'detached' });

    await checkFileListActivation(frame, 'SPIRAL.BMP', 'Return');
    await checkFileListActivation(frame, 'JULIA.BMP', 'double-click');
    await checkFrameEdges(frame);
    await checkConstrainedFrame(frame);
    await frame.locator('#system').dblclick();
    await page.waitForFunction(() => !document.querySelector('iframe'));

    if (desktop && !online) {
        await require('./test-progress.cjs').checkProgress(page);

        //a cold shared link must open a host dialog without contacting a mirror
        await page.goto(new URL('?launch=doom', page.url()).href);

        const dialog = page.locator('.pmDialog[open]');

        await checkPMFrame(dialog);
        await dialog.getByRole('button', { name: 'Close', exact: true }).click();
        await dialog.waitFor({ state: 'hidden' });
        assert.equal(await page.evaluate(() => document.querySelector('iframe') === null), true);
    }
}

/**
 * Verifies status updates and both directions of a live selection drag.
 * @param {import('playwright').Page} page Offline desktop.
 * @param {import('playwright').Frame} frame File Browser window.
 */
async function fileSelection(page, frame) {
    const pane = frame.locator('#filePane');
    const box = await pane.boundingBox();
    const [notes, xml] = await frame.evaluate(() =>
        ['NOTES.TXT', 'HELLO.XML'].map((name) =>
            guest.browser.runs.find((row) => row[3] === name).slice(0, 2),
        ),
    );
    const [x, y] = notes;
    const xmlRow = { x: xml[0] + 3, y: xml[1] + 5 }; // CSS pixels inside the XML label.

    await checkSelectionDrag(frame, box, x, y);

    for (const [left, top] of [notes, xml]) {
        await page.mouse.move(box.x + left + 4, box.y + top + 5);
        await frame.waitForFunction(
            (name) => guest.browser.status.some((line) => line.includes(name)),
            left === x && top === y ? 'NOTES.TXT' : 'HELLO.XML',
        );
    }

    await pane.click({ button: 'right', position: xmlRow });
    await frame.locator('.popup .conditional').first().waitFor();
    await page.keyboard.press('Home');
    await page.keyboard.press('ArrowRight');
    await frame.locator('.popup .defaultItem').waitFor();
    await page.keyboard.press('ArrowLeft');
    await frame.locator('.popup .conditional:focus').waitFor();
    await page.keyboard.press('Escape');
    await frame.locator('.popup').waitFor({ state: 'hidden' });

    // Info replaces the view that owned the popup. Finish tracking first.
    await pane.click({ button: 'right', position: xmlRow });
    await frame.locator('.popup button').filter({ hasText: /^Info/ }).click();
    await frame.waitForFunction(() => guest.browser?.address === 'about:file(C:\\HELLO.XML)');
    await goBack(frame);
}

/**
 * Drags across the NOTES.TXT row and back. Compare the composited pixels
 * because a change in browser scaling can leave the guest canvas intact.
 * @param {import('playwright').Frame} frame File Browser window.
 * @param {{x: number, y: number, height: number}} box File pane bounds in page coordinates.
 * @param {number} x Left of the filename in logical client pixels.
 * @param {number} y Top of the filename in logical client pixels.
 */
async function checkSelectionDrag(frame, box, x, y) {
    const page = frame.page();
    // The sample has blank space below and to the right of the filename.
    // Drag past its icon, then back over the text. Offsets are logical pixels.
    const startX = box.x + x + 164;
    const startY = box.y + y + 30;
    const top = box.y + y - 10;
    const blank = box.x + x + 111;
    const left = box.x + x - 29;
    const inside = box.x + x + 44;
    // File Browser draws one inverted stroke for each side of the rectangle.
    const sides = 4;
    // Allow two logical pixels on each side for fractional device rounding.
    const margin = 2;
    // The tree, information panel and icons should stay unchanged while the
    // rectangle is over blank space. The guest updates the panel over a file.
    const icons = {
        x: box.x,
        y: box.y,
        width: x,
        height: box.height,
    };
    const edge = {
        x: startX - margin,
        y: box.y + y,
        width: margin * 2,
        height: Math.floor((startY - top) / 2),
    };

    await page.mouse.move(startX, startY);

    const initial = await frame.evaluate(() => guest.browser.status);
    const before = await page.screenshot({ clip: icons });
    const clear = await page.screenshot({ clip: edge });

    await page.mouse.down();
    await page.mouse.move(blank, top);
    await frame.waitForFunction((count) => guest.browser.outline.length === count, sides);

    const narrow = await frame.evaluate(() => guest.browser.outline[0][2]);

    assert.ok(before.equals(await page.screenshot({ clip: icons })), 'drag changed nearby icons');
    assert.ok(!clear.equals(await page.screenshot({ clip: edge })), 'selection edge is invisible');

    await page.mouse.move(left, top);
    await frame.waitForFunction(
        ([count, previous]) =>
            guest.browser.outline.length === count && guest.browser.outline[0][2] > previous,
        [sides, narrow],
    );

    const width = await frame.evaluate(() => guest.browser.outline[0][2]);

    await page.mouse.move(inside, top);
    await frame.waitForFunction(
        ([count, previous]) =>
            guest.browser.outline.length === count && guest.browser.outline[0][2] < previous,
        [sides, width],
    );

    assert.ok(!clear.equals(await page.screenshot({ clip: edge })), 'selection edge disappeared');

    await page.mouse.up();
    await frame.waitForFunction(() => guest.browser.outline.length === 0);

    assert.ok(clear.equals(await page.screenshot({ clip: edge })), 'selection edge remained');

    //the guest keeps the last selected file until a click in empty space
    const selected = await frame.evaluate(() => guest.browser.status);

    assert.ok(
        selected.some((line) => /^1 file\/.* selected$/.test(line)),
        'lost file selection',
    );
    assert.ok(
        !before.equals(await page.screenshot({ clip: icons })),
        'selection did not change icons',
    );

    await page.mouse.move(startX, startY);
    await page.mouse.down();
    await page.mouse.up();

    assert.deepEqual(await frame.evaluate(() => guest.browser.status), initial);
    assert.ok(before.equals(await page.screenshot({ clip: icons })), 'deselection changed icons');
}

/**
 * Opens one of File Browser's own settings pages through the address field.
 * @param {import('playwright').Frame} frame Active File Browser session.
 * @param {string} page Guest settings page name.
 */
async function openBrowserSettings(frame, page) {
    const address = frame.locator('#toolbar input.pmField');
    const path = 'about:settings(' + page + ')';

    await address.fill(path);
    await address.press('Enter');
    await frame.waitForFunction(
        (name) => !guest.busy && guest.browser.address.toLowerCase() === name,
        path,
    );
}

/**
 * Reads a device pixel from the guest's GPI layer.
 * @param {number[]} point Logical client coordinates and optional number of
 * single-pixel PM rules to skip vertically after scaling.
 * @returns {number[]} Red, green, blue and alpha components.
 */
function browserColorAt([x, y, rules = 0]) {
    const logicalScale = 1; // At least one device pixel per PM pixel.
    const maximumScale = 4; // Maximum density supported by the GPI canvas.
    const sampleSide = 1; // Read one physical pixel, including its alpha.
    const layer = document.querySelector('#filePane > canvas.gpi');
    const scale = Math.max(logicalScale, Math.min(maximumScale, devicePixelRatio));
    const left = Math.round(x * scale);
    //a snapped rule can end either side of the first rounded fill coordinate
    const firstFill = Math.round((y + rules) * scale);
    const afterRules = Math.round(y * scale) + rules * Math.round(scale);
    const top = Math.max(firstFill, afterRules);
    const pixel = layer.getContext('2d').getImageData(left, top, sampleSide, sampleSide);

    return Array.from(pixel.data);
}

/**
 * Compares the actual glyph pixels through focus and selection changes.
 * Only the caret may change when focusing an unchanged PM entry.
 * @param {import('playwright').Locator} field A populated single-line PM editor.
 */
async function checkEntryFocus(field) {
    const still = { caret: 'hide', style: '.pmEditorSurface .pmCursor {display:none!important}' };
    const idle = await field.screenshot(still);

    await field.focus();

    assert.ok(
        await field.evaluate((node) => {
            const view = guest.canvas ?? guest.browser;

            return document.activeElement === node && view.focus === Number(node.dataset.handle);
        }),
        'the unchanged entry did not receive guest focus',
    );

    await field.press('Home');
    assert.ok(idle.equals(await field.screenshot(still)), 'focus changed the entry text');
    assert.ok(
        await field.evaluate((node) => {
            const caret = node.nextElementSibling?.querySelector('.pmCursor');

            return !caret?.hidden && !!caret?.offsetWidth && !!caret?.offsetHeight;
        }),
        'the PM insertion caret is missing',
    );

    const start = 0; // First insertion point in a browser entry.
    const end = (await field.inputValue()).length;

    /** Return both selection endpoints even for a collapsed caret. */
    function selection() {
        return field.evaluate((node) => [node.selectionStart, node.selectionEnd]);
    }

    await field.press('Shift+End');

    assert.deepEqual(await selection(), [start, end]);
    assert.ok(!idle.equals(await field.screenshot(still)), 'selection did not change the field');

    await field.press('Home');

    assert.deepEqual(await selection(), [start, start]);
    assert.ok(idle.equals(await field.screenshot(still)), 'selection changed unselected glyphs');
}

/**
 * Delivers navigation to the original Home entry procedure. The owner
 * keeps Down on Home and transfers Up to its painted Apply button.
 * @param {import('playwright').Frame} frame Active File Browser session.
 * @param {import('playwright').Locator} home General settings entry.
 */
async function checkEntryNavigation(frame, home) {
    const original = await home.inputValue();
    const handle = Number(await home.getAttribute('data-handle'));
    const pane = frame.locator('#filePane');
    const beginning = 0; // First insertion position in the browser field.

    for (const text of [original, 'Élan']) {
        await home.focus();
        await frame.waitForFunction((id) => guest.browser.focus === id, handle);
        await home.press('Home');
        await home.press('ArrowDown');

        assert.equal(await frame.evaluate(() => guest.browser.focus), handle);
        assert.equal(await home.evaluate((node) => node.selectionStart), beginning);

        if (text !== original) {
            await home.fill(text);
        }

        await home.press('ArrowUp');
        await frame.waitForFunction(() => !guest.busy);

        const state = await frame.evaluate(
            (id) => ({
                focus: guest.browser.focus,
                text: guest.browser.fields.find((field) => field.handle === id).text,
            }),
            handle,
        );

        assert.ok(state.focus && state.focus !== handle, 'the Home owner did not move focus');
        assert.equal(state.text, text);
        assert.equal(await home.inputValue(), text);
        assert.ok(await pane.evaluate((node) => document.activeElement === node));
    }

    await home.fill(original);
    await home.press('Home');
    await home.press('PageUp');

    assert.equal(await home.inputValue(), original);
    assert.equal(await home.evaluate((node) => node.selectionStart), beginning);
    assert.ok(await home.evaluate((node) => document.activeElement === node));
}

/**
 * Checks the original settings controls and the selection border that
 * File Browser paints after a mouse click in the PM value set.
 * @param {import('playwright').Frame} frame Active File Browser session.
 */
async function checkBrowserSettings(frame) {
    const pane = frame.locator('#filePane');
    const fields = pane.locator('input.pmField');
    const list = pane.locator('select.pmField');

    await openBrowserSettings(frame, 'general');

    const home = fields.first();
    const firstGlyph = { x: 6, y: 8 }; // Inside the first PM cell beyond the field bevel.
    const word = 'Élan';

    assert.equal(await home.inputValue(), 'about:help');

    const address = frame.locator('#toolbar input.pmField');
    const idleAddress = frame.locator('#toolbar [data-editor-owner] canvas.pmGlyphs');

    // The guest calls EM_SETSEL on the full address after navigation.
    // The selected layer replaces the idle glyphs until Home gets focus.
    await frame.locator('#toolbar .pmEditorSurface:not(.pmCaretOnly) canvas.pmGlyphs').waitFor();
    assert.ok(await idleAddress.isHidden());
    assert.ok(
        await address.evaluate(
            (field) =>
                document.activeElement === field &&
                field.selectionStart === 0 &&
                field.selectionEnd === field.value.length,
        ),
    );
    await checkEntryFocus(home);
    await idleAddress.waitFor();
    await checkPopupFocus(frame, home);
    await checkEntryNavigation(frame, home);
    await home.fill(word + ' in Zürich');
    await home.dblclick({ position: firstGlyph });
    await pane.locator('.pmEditorSurface canvas.pmGlyphs').waitFor();
    assert.equal(
        await home.evaluate((input) => input.value.slice(input.selectionStart, input.selectionEnd)),
        word,
    );
    //the original owner keeps a changed Home value on Escape
    await home.press('Escape');
    await frame.waitForFunction(
        (value) => !guest.busy && guest.browser.fields[0].text === value,
        word + ' in Zürich',
    );
    assert.equal(await home.inputValue(), word + ' in Zürich');
    await home.fill('about:help');
    await home.press('PageUp');

    await openBrowserSettings(frame, 'replacelist');

    assert.equal(await list.inputValue(), 'localhost');
    assert.equal(await fields.nth(0).inputValue(), 'localhost');
    assert.equal(await fields.nth(1).inputValue(), 'http://127.0.0.1');

    await openBrowserSettings(frame, 'color');

    assert.equal(await list.locator('option').count(), 10);

    await list.selectOption({ label: 'Background' });
    await frame.waitForFunction(() => !guest.busy && guest.browser.fields[0].selected === 1);

    const swatch = await frame.evaluate(() =>
        guest.browser.marks.find((mark) => mark[4] === 0xff0000 && mark[2] > 4 && mark[3] > 4),
    );

    assert.ok(swatch, 'The color palette must contain a red swatch');

    const [x, y, width, height] = swatch;
    const center = x + Math.floor(width / 2);
    const position = { x: center, y: y + Math.floor(height / 2) };
    //the bevel has a constant physical thickness even at half-pixel origins
    const bevel = 1; // One PM rule above the color sample.
    const selectionInset = 2; // Distance from the outer selection to the color sample.
    const border = y - bevel;
    const shadow = [85, 85, 85, 255];
    const red = [255, 0, 0, 255];

    assert.deepEqual(await frame.evaluate(browserColorAt, [center, border]), shadow);
    assert.deepEqual(await frame.evaluate(browserColorAt, [center, border, bevel]), red);

    await pane.click({ position });
    await frame.waitForFunction(() => !guest.busy);

    assert.deepEqual(
        await frame.evaluate(browserColorAt, [center, y - selectionInset]),
        [0, 0, 0, 255],
    );
    assert.deepEqual(await frame.evaluate(browserColorAt, [center, y]), [255, 255, 255, 255]);
    assert.deepEqual(await frame.evaluate(browserColorAt, [center, position.y]), red);
}

/**
 * Checks the live PM button extents after the desktop scales a wide toolbar.
 * @param {number} width Available desktop width in CSS pixels.
 * @returns {boolean} Whether every button fits inside the visible frame.
 */
function toolbarFits(width) {
    const bar = document.getElementById('toolbar');
    const bounds = frameElement.getBoundingClientRect();
    const buttons = Array.from(bar.querySelectorAll('.pmToolbarButton'));

    return (
        Math.abs(bounds.width - width) < 1 &&
        !guest.busy &&
        !guest.modal &&
        buttons.length > 0 &&
        buttons.every((button) => button.offsetLeft + button.offsetWidth <= bar.clientWidth)
    );
}

/**
 * Uses the original buttons on a desktop narrower than the PM toolbar.
 * @param {import('playwright').Frame} frame File Browser or Editor+.
 * @param {(frame: import('playwright').Frame) => Promise<void>} interact Checks a scaled button.
 */
async function checkNarrowToolbar(frame, interact) {
    const page = frame.page();
    const viewport = page.viewportSize();
    const host = await frame.frameElement();
    const original = await host.boundingBox();
    const narrow = { width: 320, height: 690 };
    const logicalMinimum = await frame.evaluate(() => guest.toolbarMinimum);

    await page.setViewportSize(narrow);
    await frame.waitForFunction(toolbarFits, narrow.width);

    // The iframe can receive a resize before the outer workspace chooses its scale.
    assert.ok(await frame.evaluate((minimum) => innerWidth >= minimum, logicalMinimum));

    await interact(frame);
    await frame.waitForFunction(toolbarFits, narrow.width);

    await page.setViewportSize(viewport);
    await frame.waitForFunction(hasGuestSize, [original.width, original.height]);

    assert.deepEqual(await host.boundingBox(), original);
}

/**
 * Uses a button beyond the original clipping point to return to the file list.
 * @param {import('playwright').Frame} frame File Browser viewing NOTES.TXT.
 */
async function goBack(frame) {
    const backID = 102; // File Browser's Back WC_BUTTON.
    const handle = await frame.evaluate(
        (id) => guest.buttons.find((b) => b.id === id)?.handle,
        backID,
    );

    assert.ok(handle);

    await frame.locator('#control' + handle).click();
    await frame.waitForFunction(() => guest.browser.runs.some((row) => row[3] === 'HELLO.XML'));
    assert.equal(await frame.locator('#toolbar input.pmField').inputValue(), 'C:\\');
}

/**
 * Closes the owner's painted window and checks the editor the PM queue
 * restored. The toolbar entry and a settings entry have different HWNDs.
 * @param {import('playwright').Frame} frame Active File Browser session.
 * @param {import('playwright').Locator} field Visible text entry.
 */
async function checkPopupFocus(frame, field) {
    const caption = frame.locator('#toolbar .pmText[aria-label^="Address"]').first();
    const popup = frame.locator('#pmPopup');
    const handle = await field.evaluate((input) => Number(input.dataset.handle));

    await field.focus();
    await frame.waitForFunction((id) => guest.browser.focus === id, handle);

    //a key in a single-line editor must not scroll the underlying PM page
    const pageKeys = ['PageDown', 'PageUp'];
    const position = await field.boundingBox();

    for (const key of pageKeys) {
        const before = await frame.evaluate(() => guest.calls);

        await field.press(key);
        await frame.waitForFunction(() => !guest.busy);

        assert.ok((await frame.evaluate(() => guest.calls)) > before, key + ' missed the entry');
        assert.deepEqual(await field.boundingBox(), position, key + ' moved the parent page');
        assert.ok(await field.evaluate((input) => document.activeElement === input));
    }

    const original = await field.inputValue();
    const limit = await frame.evaluate((id) => {
        const view = guest.browser;

        return id === view.entryHandle
            ? view.entryLimit
            : view.fields.find((item) => item.handle === id).limit;
    }, handle);
    const full = 'ü'.repeat(limit); // One CP850 byte per umlaut.

    await field.fill(full);
    await field.press('x');

    assert.equal(await field.inputValue(), full);

    await field.fill(original);
    await caption.click();
    await popup.waitFor();
    await frame.locator('#fileStatus').click();
    await popup.waitFor({ state: 'detached' });

    assert.equal(await frame.evaluate(() => guest.browser.focus), handle);
    assert.ok(await field.evaluate((input) => document.activeElement === input));

    // A genuine WM_CHAR reaches the guest. Tab stays in its popup and
    // Escape detaches the window without assigning another editor.
    const noFocus = 0;

    await caption.click();
    await popup.waitFor();
    await popup.press('Tab');

    assert.ok(await popup.evaluate((node) => document.activeElement === node));

    await popup.press('Escape');
    await popup.waitFor({ state: 'detached' });

    assert.equal(await frame.evaluate(() => guest.browser.focus), noFocus);
    assert.ok(await frame.locator('#filePane').evaluate((pane) => document.activeElement === pane));

    for (const key of ['x', ...pageKeys]) {
        const before = await frame.evaluate(() => guest.calls);

        await frame.page().keyboard.press(key);

        assert.ok((await frame.evaluate(() => guest.calls)) > before);
        assert.equal(await frame.evaluate(() => guest.browser.focus), noFocus);
    }
}

/**
 * Opens an original bookmark's context menu twice and checks the first paint
 * before moving over it. Escape should return focus to the underlying menu.
 * @param {import('playwright').Frame} frame Active File Browser session.
 */
async function checkBookmarkContext(frame) {
    const address = frame.locator('#toolbar .pmText[aria-label^="Address"]').first();
    const popup = frame.locator('#pmPopup');
    const link = popup.locator('.pmText[aria-label="My Homepage"]');
    const edit = popup.locator('.pmText[aria-label="Edit..."]');

    await address.click();
    await link.waitFor();

    const owner = await popup.getAttribute('data-handle');

    for (const attempt of ['initial', 'reopened']) {
        // The painted label has pointer-events disabled. Its layer owns the click.
        await link.click({ button: 'right', force: true });
        await edit.waitFor();

        assert.notEqual(await popup.getAttribute('data-handle'), owner, attempt);
        assert.equal(await frame.locator('.pmAncestor').getAttribute('data-handle'), owner);
        assert.ok(await popup.locator('canvas.gpi').isVisible(), attempt);

        await popup.press('Escape');
        await link.waitFor();

        assert.equal(await popup.getAttribute('data-handle'), owner, attempt);
        assert.equal(await frame.locator('.pmAncestor').count(), 0);
    }

    await checkBookmarkKeys(frame);

    const height = await popup.evaluate((layer) => layer.scrollHeight);

    await popup.press('Escape');
    await popup.waitFor({ state: 'detached' });
    await checkBookmarkScroll(frame, height);

    await address.click();
    await link.waitFor();

    assert.equal(await popup.getAttribute('data-handle'), owner);
    assert.ok(await popup.locator('canvas.gpi').evaluate(hasBookmarkInk), 'blank reopened menu');

    await checkBookmarkEdit(frame, link, edit);
    await popup.press('Escape');
    await popup.waitFor({ state: 'detached' });
}

/**
 * Navigates the guest's Settings submenu after a bookmark context menu closes.
 * Left must restore the selected parent row so Right and Space can reopen it.
 * @param {import('playwright').Frame} frame Active File Browser session.
 */
async function checkBookmarkKeys(frame) {
    const popup = frame.locator('#pmPopup');
    const settings = popup.locator('.pmText[aria-label="Settings"]');
    const general = popup.locator('.pmText[aria-label="General"]');
    const keyboard = frame.page().keyboard;

    // Painted text is transparent to pointer events. Hover its position on the menu.
    await settings.hover({ force: true });
    await general.waitFor();

    for (const key of ['ArrowRight', 'Space']) {
        await keyboard.press('ArrowLeft');
        await settings.waitFor();

        // The owner draws the selection. Reopening the same submenu verifies
        // the guest's keyboard state without relying on a text color.
        assert.equal(await settings.getAttribute('aria-selected'), null);
        assert.equal(await popup.getAttribute('role'), null);

        await keyboard.press(key);
        await general.waitFor();
    }

    await keyboard.press('ArrowLeft');
    await settings.waitFor();
}

/**
 * Checks the same bookmark at a nonzero offset. Shrinking the desktop to
 * the menu height leaves the taskbar's height unavailable to the popup.
 * @param {import('playwright').Frame} frame Active File Browser session.
 * @param {number} height Unclipped guest menu height in logical pixels.
 */
async function checkBookmarkScroll(frame, height) {
    const page = frame.page();
    const viewport = page.viewportSize();
    const host = await frame.frameElement();
    const original = await host.boundingBox();
    const address = frame.locator('#toolbar .pmText[aria-label^="Address"]').first();
    const popup = frame.locator('#pmPopup');
    const parent = frame.locator('.pmAncestor');
    const link = popup.locator('.pmText[aria-label="My Homepage"]');
    const scrollOffset = (layer) => layer.scrollTop;

    await page.setViewportSize({ width: viewport.width, height });
    await frame.waitForFunction((menuHeight) => innerHeight < menuHeight && !guest.busy, height);
    await address.click();
    await link.waitFor();
    await popup.dispatchEvent('wheel', { deltaY: height });

    const offset = await popup.evaluate(scrollOffset);

    assert.ok(offset > 0, 'short desktop did not scroll the menu');

    await link.click({ button: 'right', force: true });
    await popup.locator('.pmText[aria-label="Edit..."]').waitFor();

    assert.equal(await parent.evaluate(scrollOffset), offset);

    await popup.press('Escape');
    await link.waitFor();

    assert.equal(await popup.evaluate(scrollOffset), offset);

    await popup.press('Escape');
    await popup.waitFor({ state: 'detached' });
    await page.setViewportSize(viewport);
    await frame.waitForFunction(hasGuestSize, [original.width, original.height]);
}

/**
 * Detects a uniform popup before any hover can trigger a second paint.
 * @param {HTMLCanvasElement} canvas Retained menu surface in the guest frame.
 * @returns {boolean} Whether at least one pixel differs from the first pixel.
 */
function hasBookmarkInk(canvas) {
    const context = canvas.getContext('2d');
    const pixels = context.getImageData(0, 0, canvas.width, canvas.height);
    const colors = new Uint32Array(pixels.data.buffer);

    return colors.some((color) => color !== colors[0]);
}

/**
 * Exercises the guest's Bookmark dialog. Cancel must leave the original label
 * in place and OK must rename the link in this disposable session.
 * @param {import('playwright').Frame} frame Active File Browser session.
 * @param {import('playwright').Locator} link Original bookmark in the parent menu.
 * @param {import('playwright').Locator} edit Edit command in the guest context menu.
 */
async function checkBookmarkEdit(frame, link, edit) {
    const fields = frame.locator('#filePane input.pmField');
    const name = fields.first();
    const captions = ['Name:', 'Link:', 'Description:'];
    const renamed = 'Local Bookmark';
    const original = await frame.evaluate(() => [innerWidth, innerHeight]);
    const popup = frame.locator('#pmPopup');

    /** Returns the bookmark popup's origin within the restored document. */
    function menuOrigin(node) {
        return [node.offsetLeft, node.offsetTop];
    }

    const origin = await popup.evaluate(menuOrigin);

    for (const command of ['Cancel', 'Ok']) {
        await link.click({ button: 'right', force: true });
        await edit.click({ force: true });
        await name.waitFor();

        assert.equal(await fields.count(), captions.length);
        assert.equal(await name.inputValue(), 'My ~Homepage');

        const visible = await frame.evaluate(clientText);

        for (const caption of captions) {
            assert.ok(
                visible.some((text) => text.trim() === caption),
                caption,
            );
        }

        await name.fill(renamed);
        await clickLabel(frame, command);
        await fields.first().waitFor({ state: 'detached' });

        //the menu is visible before the desktop restores the document height
        await frame.waitForFunction(hasGuestSize, original);
        assert.deepEqual(await popup.evaluate(menuOrigin), origin);
    }

    await frame.locator('#pmPopup .pmText[aria-label="' + renamed + '"]').waitFor();
}

/**
 * Compares the actual tree canvas before a folder hover, during a timer
 * repaint and after leaving the pane. A changing timer alone is insufficient.
 * @param {import('playwright').Frame} frame Active File Browser session.
 */
async function checkFolderHover(frame) {
    /**
     * Locates the folder by guest coordinates even after a canvas replacement.
     * @param {{pixels: string, moving: boolean}} [expected] Optional comparison.
     * @returns {object|boolean} Initial pixels and center, or a matching frame.
     */
    function folderImage(expected) {
        const { icons, runs, tree, treeTop } = guest.browser;
        const row = runs.find(
            ([left, top, , text]) => left < tree && top >= treeTop && text === 'C:\\',
        );
        const folder =
            row &&
            icons.find(
                ([left, top, , height]) => left < tree && top <= row[1] && row[1] < top + height,
            );

        if (!folder) {
            return false;
        }

        const [x, y, width, height] = folder;
        const canvas = [...document.querySelectorAll('#filePane canvas')].find(
            (item) =>
                item.offsetLeft === x &&
                item.offsetTop === y &&
                item.offsetWidth === width &&
                item.offsetHeight === height &&
                getComputedStyle(item).pointerEvents === 'none',
        );

        if (!canvas) {
            return false;
        }

        const pixels = canvas.toDataURL();

        if (expected) {
            return (pixels !== expected.pixels) === expected.moving;
        }

        return { pixels, position: { x: x + width / 2, y: y + height / 2 } };
    }

    const original = await frame.evaluate(folderImage);

    assert.ok(original, 'Missing tree folder canvas');
    await frame.locator('#filePane').hover({ position: original.position });
    await frame.waitForFunction(folderImage, { pixels: original.pixels, moving: true });
    await frame.locator('#toolbar input.pmField').hover();
    await frame.waitForFunction(folderImage, { pixels: original.pixels, moving: false });
}

/**
 * Checks that the toolbar uses the original CP resource at its PM hotspot.
 * @param {import('playwright').Frame} frame Active File Browser session.
 */
async function checkBrowserPointer(frame) {
    const caption = frame.locator('#toolbar .pmText[aria-label^="Address"]').first();
    const hotspot = ' 12 9, default'; // CP 100 in FBROWSER.EXE, measured from the top left.
    const extent = 32; // Original pointer side in PM pels.

    await caption.hover();
    await frame.waitForFunction((suffix) => {
        const caption = document.querySelector('#toolbar .pmText');
        const shape = getComputedStyle(caption).cursor;

        return shape.startsWith('url("data:image/png;base64,') && shape.endsWith(suffix);
    }, hotspot);

    const size = await caption.evaluate(async (node) => {
        const image = new Image();

        image.src = getComputedStyle(node).cursor.split('"')[1];

        await image.decode();

        return [image.width, image.height];
    });

    assert.deepEqual(size, [extent, extent]);
    await frame.locator('#toolbar input.pmField').hover();
    await frame.waitForFunction(
        () => !document.querySelector('#toolbar').style.cursor.includes('url('),
    );
}

/**
 * Checks cancellation, direct downloads and ZIP round trips through the virtual drive.
 * @param {import('playwright').Page} page Desktop receiving browser downloads.
 * @param {import('playwright').Frame} frame File Browser with both example documents.
 */
async function checkFileDownloads(page, frame) {
    const notes = 'C:\\NOTES.TXT';
    const xml = 'C:\\HELLO.XML';
    const examples = path.join(__dirname, '..', 'examples');
    const picker = frame.locator('#picker');
    const files = picker.locator('#files');
    const accept = picker.locator('#exportFiles');
    const zip = picker.locator('#exportZIP');
    const downloads = [];

    /** Opens the host picker through the actual system button. */
    async function openExport() {
        await frame.locator('#system').click();
        await frame
            .locator('.popup button')
            .filter({ hasText: /^Export…$/ })
            .click();
        await picker.waitFor();
        await checkPMFrame(picker);
        assert.ok(await files.evaluate((list) => list.multiple));
    }

    /** Records each download to catch unexpected actions after canceling. */
    function capture(download) {
        downloads.push(download.suggestedFilename());
    }

    page.on('download', capture);

    try {
        await openExport();
        await files.selectOption([]);
        assert.ok(await accept.isDisabled());
        await files.press('Escape');
        await picker.waitFor({ state: 'hidden' });

        await openExport();
        await files.selectOption(notes);

        const direct = page.waitForEvent('download');

        await accept.click();

        const saved = fs.readFileSync(await (await direct).path());

        assert.deepEqual(saved, fs.readFileSync(path.join(examples, 'NOTES.TXT')));

        await openExport();
        await files.selectOption(notes);

        const singleArchive = page.waitForEvent('download');

        await zip.click();

        const single = fs.readFileSync(await (await singleArchive).path());

        //NOTES.TXT mentions HELLO.XML, so check the extracted paths independently of the text
        assert.ok(single.includes(saved));
        await frame.locator('#addArchive').setInputFiles({
            name: 'SINGLE.ZIP',
            mimeType: 'application/zip',
            buffer: single,
        });

        const message = frame.locator('#message');

        await message.waitFor();
        assert.match(await message.locator('#body').innerText(), /C:\\SINGLE$/);
        await message.getByRole('button', { name: 'OK' }).click();

        await openExport();

        const imported = await files.locator('option').allTextContents();

        assert.deepEqual(
            imported.filter((name) => name.startsWith('C:\\SINGLE\\')),
            ['C:\\SINGLE\\NOTES.TXT'],
        );
        await files.selectOption([notes, xml]);
        assert.ok(await zip.isHidden());

        const multiple = page.waitForEvent('download');

        await files.press('Enter');

        const archive = fs.readFileSync(await (await multiple).path());

        assert.deepEqual(downloads, ['NOTES.TXT', 'PMAnywhere.zip', 'PMAnywhere.zip']);
        assert.ok(archive.includes('NOTES.TXT') && archive.includes('HELLO.XML'));
        assert.ok(archive.includes(saved));
        assert.ok(archive.includes(fs.readFileSync(path.join(examples, 'hello.xml'))));
        assert.equal(await files.evaluate((list) => list.multiple), false);
    } finally {
        page.off('download', capture);
    }
}

/**
 * Opens a virtual document, follows the guest's Back command and tests settings.
 * @param {import('playwright').Page} page Offline desktop.
 * @param {import('playwright').Frame} frame Active File Browser session.
 */
async function fileBrowser(page, frame) {
    const address = frame.locator('#toolbar input.pmField');

    await checkPMFrame(frame.locator('#frame'));
    await checkDesktopPickers(page, frame);
    await checkFileDownloads(page, frame);
    await checkBrowserPointer(frame);
    await checkFolderHover(frame);
    await fileSelection(page, frame);
    await checkPopupFocus(frame, address);
    await checkBookmarkContext(frame);
    await address.fill('C:\\NOTES.TXT');
    await address.press('NumpadEnter');
    await frame.waitForFunction(() =>
        guest.browser.runs.some((row) => row[3].includes('PM Anywhere')),
    );

    await checkNarrowToolbar(frame, goBack);
    await checkBrowserSettings(frame);
}

/**
 * Checks the caret after the desktop has restored the editor's bounds.
 * A repaint can replace the cursor while a modal dialog is closing.
 * @param {import('playwright').Frame} frame Editor or its active dialog.
 * @param {boolean} active Whether the editor should accept keyboard input.
 */
async function checkEditorCaret(frame, active) {
    /**
     * Reads the current owner or client without sampling the blink phase.
     * @param {boolean} expected Whether the caret should be blinking.
     * @returns {boolean} Whether the current paint matches the focus state.
     */
    function matchesCaret(expected) {
        const root = guest.modalDepth
            ? frameElement.ownerViews.get(guest.modalDepth)?.shadowRoot
            : document;
        const caret = root?.querySelector('.pmCursor');

        if (!caret) {
            return false;
        }

        const style = getComputedStyle(caret);

        return expected
            ? style.display !== 'none' && style.animationName === 'pmFlash'
            : style.display === 'none' && style.animationName === 'none';
    }

    await frame.waitForFunction(matchesCaret, active);
}

/**
 * Reads the text starting at the guest's fixed-width caret on the matching line.
 * @returns {string} Remainder of the line, or an empty string for a missing row.
 */
function editorMatch() {
    const { caret, runs } = guest.canvas;
    const [x, y, width] = caret;
    const line = runs.find((row) => row[1] === y);

    return line ? line[3].slice((x - line[0]) / width) : '';
}

/**
 * Finds a word, edits both replacement fields and verifies the displayed and
 * saved document. A repaint of the first field must preserve the next click.
 * @param {import('playwright').Frame} frame Editor with NOTES.TXT open.
 */
async function checkEditorSearch(frame) {
    const fields = frame.locator('#filePane input.pmField');
    const keyboard = frame.page().keyboard;

    /**
     * The first paint on return can still be clipped to the dialog bounds.
     * @returns {boolean} Whether the editor has repainted at its full size.
     */
    function editorReady() {
        return (
            !guest.modalDepth &&
            !guest.busy &&
            !frameElement.ownerViews.size &&
            guest.canvas.width === client.clientWidth &&
            guest.canvas.height === client.clientHeight
        );
    }

    await choose(frame, 'Search', /^Find/);
    await fields.first().fill('virtual');
    await clickLabel(frame, 'Ok');
    await frame.waitForFunction(editorReady);

    assert.equal(await frame.evaluate(editorMatch), 'virtual drive.');

    await choose(frame, 'Search', /^Replace/);
    assert.equal(await fields.first().inputValue(), 'virtual');

    const destination = await fields.last().elementHandle();

    await fields.first().fill('HELLO');
    await fields.last().click();

    assert.ok(await destination.evaluate((node) => node === document.activeElement));

    await keyboard.type('WORLD');

    assert.equal(await fields.last().inputValue(), 'WORLD');

    await destination.dispose();
    await clickLabel(frame, 'Ok');
    await frame.waitForFunction(editorReady);

    const lines = await frame.evaluate(clientText);

    assert.ok(lines.includes('Open WORLD.XML to see the XML view.'));
    assert.ok(!lines.some((line) => line.includes('HELLO.XML')));
    await keyboard.press('F2');

    const saved = await frame.evaluate(() =>
        new TextDecoder().decode(pmAction('export', 'C:\\NOTES.TXT')),
    );

    assert.match(saved, /Open WORLD\.XML to see the XML view\./);
    assert.doesNotMatch(saved, /HELLO\.XML/);
}

/**
 * Checks that the guest owns the keyboard and receives hits in the center
 * of its window, even when another task completely covers its old position.
 * @param {string} title Expected PM caption.
 * @returns {boolean} Whether the intended window is in front.
 */
function guestInFront(title) {
    const box = frameElement.getBoundingClientRect();
    const hit = parent.document.elementFromPoint(box.x + box.width / 2, box.y + box.height / 2);

    return (
        guest?.title === title &&
        document.hasFocus() &&
        !document.body.classList.contains('inactive') &&
        hit === frameElement
    );
}

/**
 * Reselects the existing modeless calculator, then opens a guest dialog
 * and the system file dialog without first closing the tool.
 * @param {import('playwright').Page} page Desktop holding both frames.
 * @param {import('playwright').Frame} frame Editor document.
 * @param {import('playwright').Frame} calc Running calculator.
 */
async function checkEditorFocus(page, frame, calc) {
    const tasks = page.locator('#tasks button');
    const count = await tasks.count();
    const documentTitle = await frame.evaluate(() => guest.title);
    const buttons = frame.locator('#toolbar button canvas');
    const icons = await buttons.count();

    assert.ok(icons > 0, 'Editor+ should start with its bitmap buttons');

    for (const [menu, entry, title] of [
        ['Options', /^Preferences/, 'Editor Options'],
        ['File', /^Open/, 'Open'],
    ]) {
        await choose(frame, 'Tools', /^Calc/);
        await calc.waitForFunction(guestInFront, 'Calc');
        assert.equal(await tasks.count(), count);
        assert.deepEqual(await calc.evaluate(calculatorDisplay), ['10']);

        await choose(frame, menu, entry);
        await frame.waitForFunction(guestInFront, title);
        await page.keyboard.press('Escape');
        await frame.waitForFunction(guestInFront, documentTitle);

        assert.equal(await buttons.count(), icons, 'Closing ' + title + ' lost toolbar bitmaps');
        await checkEditorCaret(frame, true);

        await tasks.filter({ hasText: /^Calc$/ }).click();
        await calc.waitForFunction(guestInFront, 'Calc');
    }
}

/**
 * Opens and closes a fresh calculator while the editor keeps its document.
 * @param {import('playwright').Page} page Desktop that hosts both frames.
 * @param {import('playwright').Frame} frame Editor window.
 */
async function checkCalculator(page, frame) {
    const title = await frame.evaluate(() => guest.title);

    await choose(frame, 'Tools', 'Calc');
    await frame.waitForFunction(
        () => document.body.classList.contains('inactive') || guest.code >= 0,
    );

    const state = await frame.evaluate(() => ({ code: guest.code, output: guest.output }));

    assert.equal(state.code, -1, state.output);
    await checkEditorCaret(frame, false);

    const calc = page.frames().at(-1);

    await calc.waitForFunction(() => typeof guest !== 'undefined' && guest?.title === 'Calc');

    for (const key of ['7', '+', '3', '=']) {
        await clickLabel(calc, key);
    }

    assert.deepEqual(await calc.evaluate(calculatorDisplay), ['10']);
    await checkEditorFocus(page, frame, calc);
    await Promise.all([
        page.waitForEvent('framedetached', (current) => current === calc),
        calc.locator('#closeApp').click(),
    ]);
    await frame.waitForFunction(guestInFront, title);
    await checkEditorCaret(frame, true);

    //the notebook starts its own workers even when closed at the first opportunity
    await choose(frame, 'Options', /^Preferences/);
    await frame.waitForFunction(guestInFront, 'Editor Options');
    await page.keyboard.press('Escape');
    await frame.waitForFunction(guestInFront, title);
    await checkEditorCaret(frame, true);
}

/**
 * Checks the suspended document has the same scale as the live editor.
 * @param {import('playwright').Frame} frame Editor+ with a narrow toolbar.
 */
async function openNarrowFind(frame) {
    const findButtonID = 0x7f06; // Editor+ creates the Find button with its own WC_BUTTON ID.
    const owner = frame.page().locator('.ownerView');
    const handle = await frame.evaluate(
        (id) => guest.buttons.find((b) => b.id === id)?.handle,
        findButtonID,
    );

    assert.ok(handle);

    await frame.locator('#control' + handle).click();
    await owner.waitFor();

    const outer = await owner.boundingBox();
    const inner = await owner.locator('#frame').boundingBox();

    assert.ok(Math.abs(inner.width - outer.width) < 1);
    assert.ok(Math.abs(inner.height - outer.height) < 1);

    await frame.page().keyboard.press('Escape');
    await owner.waitFor({ state: 'detached' });
}

/**
 * Confirms that a modal dialog can move over a maximized document. A drag
 * to the workspace boundary and back must preserve its original grab point.
 * @param {import('playwright').Page} page Desktop containing Editor+.
 * @param {import('playwright').Frame} frame Editor window and its Find dialog.
 */
async function checkMaximizedEditor(page, frame) {
    const host = await frame.frameElement();
    const initial = await host.boundingBox();
    const title = frame.locator('#title');

    await frame.locator('#maximize').click();
    await page.locator('.window.full:not(.ownerView)').waitFor();

    const expanded = await host.boundingBox();

    await frame.waitForFunction(hasGuestSize, [expanded.width, expanded.height]);
    await choose(frame, 'Search', /^Find/);
    await page.locator('.ownerView.full').waitFor();
    await frame.locator('#frame.fixedDialog:not(.full)').waitFor();

    const original = await host.boundingBox();
    const bar = await title.boundingBox();
    const x = bar.x + bar.width / 2;
    const y = bar.y + bar.height / 2;
    const dx = 85;
    const dy = 45;

    await page.mouse.move(x, y);
    await page.mouse.down();
    await page.mouse.move(x + dx, y + dy, { steps: 13 });
    await page.mouse.up();
    await page.waitForFunction(dialogAt, [original.x + dx, original.y + dy]);

    await page.mouse.down();
    await page.mouse.move(8, 8, { steps: 9 });
    await page.mouse.move(x, y, { steps: 17 });
    await page.mouse.up();
    await page.waitForFunction(dialogAt, [original.x, original.y]);
    assert.deepEqual(await host.boundingBox(), original);

    await clickLabel(frame, 'Cancel');
    await page.locator('.ownerView').waitFor({ state: 'detached' });
    await frame.locator('#frame.full').waitFor();
    await frame.waitForFunction(hasGuestSize, [expanded.width, expanded.height]);
    assert.deepEqual(await host.boundingBox(), expanded);

    await frame.locator('#maximize').click();
    await frame.waitForFunction(hasGuestSize, [initial.width, initial.height]);
    assert.deepEqual(await host.boundingBox(), initial);
}

/**
 * Waits for the final cross-frame position after a drag with fractional scaling.
 * @param {number[]} point Desired left and top in desktop CSS pixels.
 * @returns {boolean} Whether the active dialog is within a pixel of the target.
 */
function dialogAt([left, top]) {
    const dialog = document.querySelector('.window.fixedDialog:not(.ownerView)');
    const box = dialog?.getBoundingClientRect();

    return !!box && Math.abs(box.x - left) <= 1 && Math.abs(box.y - top) <= 1;
}

/**
 * Checks the caret around About, Find and Replace, F2 and repeated calculator launches.
 * @param {import('playwright').Page} page Desktop containing Editor+.
 * @param {import('playwright').Frame} frame Editor window.
 */
async function editor(page, frame) {
    await frame.waitForFunction(() => document.hasFocus());
    await checkCalculator(page, frame);
    await page.keyboard.press('F10');
    await frame.locator('.popup').waitFor();
    await page.keyboard.press('Escape');
    await page.keyboard.press('Control+Escape');
    await page.locator('#windows').waitFor();
    await page.keyboard.press('Escape');
    await page.locator('#windows').waitFor({ state: 'hidden' });
    await page.keyboard.press('F10');
    await frame.locator('.popup').waitFor();
    await page.keyboard.press('Escape');

    await checkLanguage(page, frame, ['File', 'Edit', 'Search', 'Tools', 'Options', 'Help']);
    await frame.locator('#filePane').click({ position: { x: 9, y: 5 } });
    await page.keyboard.type('xyz');
    await page.keyboard.press('F2');

    const first = await frame.evaluate(() =>
        new TextDecoder().decode(pmAction('export', 'C:\\NOTES.TXT')).slice(0, 3),
    );

    assert.equal(first, 'xyz');

    await checkEditorCaret(frame, true);
    await choose(frame, 'Help', /^About/);
    await page.locator('.ownerView').waitFor();
    await checkEditorCaret(frame, false);
    await clickLabel(frame, 'Ok');
    await page.locator('.ownerView').waitFor({ state: 'detached' });
    await checkEditorCaret(frame, true);
    await checkEditorSearch(frame);
    await checkMaximizedEditor(page, frame);
    await checkNarrowToolbar(frame, openNarrowFind);

    await choose(frame, 'File', /^Save as/);

    const name = frame.locator('#filePane input.pmField');

    for (const invalid of ['D:TEST.TXT', 'sub/TEST.TXT', 'sub\\TEST.TXT']) {
        await name.fill(invalid);
        await name.press('Tab');
        await clickLabel(frame, 'Save');
        await frame.waitForFunction(
            () =>
                !guest.busy &&
                guest.modal &&
                guest.canvas.runs.some((r) => r[3] === 'Enter a file name.'),
        );
    }

    await name.fill('SECOND.TXT');
    await name.press('Tab');
    await clickLabel(frame, 'Save');
    await frame.waitForFunction(() => guest.title.includes('SECOND.TXT'));

    //the second launch exercises the guest's cleanup of its first calculator
    await checkCalculator(page, frame);
}

/**
 * Waits for the current dialog and the disabled mixer to fit their PM clients.
 * @returns {boolean} Whether a redraw and any parent messages have completed.
 */
function mixerFits() {
    const mixer = frameElement.ownerViews.get(1)?.shadowRoot.getElementById('client');
    const area = guest.canvas;

    return (
        area?.dialog &&
        client.clientWidth === area.width &&
        client.clientHeight === area.height &&
        (!guest.modal || (mixer?.clientWidth === 602 && mixer.clientHeight === 344))
    );
}

/**
 * Checks that the active mixer fits the visible desktop after scaling.
 * @returns {boolean} Whether all four edges are accessible on screen.
 */
function mixerVisible() {
    const mixer = document.querySelector('.window.fixedDialog:not(.ownerView)');
    const box = mixer?.getBoundingClientRect();

    return (
        !!box &&
        box.width > 0 &&
        box.height > 0 &&
        box.left >= -1 &&
        box.top >= -1 &&
        box.right <= innerWidth + 1 &&
        box.bottom <= innerHeight + 1
    );
}

/**
 * Locates Settings in the guest before the host scales the frame.
 * @returns {number[]} Horizontal and vertical fractions of the original window.
 */
function mixerSettingsPoint() {
    const label = guest.canvas.runs.find((row) => row[3].startsWith('Settings'));

    return [
        (client.offsetLeft + label[0] + 5) / innerWidth,
        (client.offsetTop + label[1] + 6) / innerHeight,
    ];
}

/**
 * Checks the fixed mixer at a phone width without changing its PM coordinates.
 * @param {import('playwright').Page} page Desktop containing the mixer.
 * @param {import('playwright').Frame} frame Active guest session.
 */
async function checkSmallMixer(page, frame) {
    const viewport = page.viewportSize();
    const host = await frame.frameElement();
    const original = await host.boundingBox();

    await page.setViewportSize({ width: 390, height: 690 });
    await page.waitForFunction(mixerVisible);
    await frame.waitForFunction(mixerFits);

    const bounds = await host.boundingBox();
    const target = await frame.evaluate(mixerSettingsPoint);

    await page.mouse.click(
        bounds.x + bounds.width * target[0],
        bounds.y + bounds.height * target[1],
    );
    await frame.waitForFunction(() => guest.modal);
    await frame.waitForFunction(mixerFits);
    await page.setViewportSize(viewport);
    await frame.waitForFunction(mixerFits);
    await clickLabel(frame, 'Ok');
    await frame.waitForFunction(() => !guest.modal);
    await page.locator('.ownerView').waitFor({ state: 'detached' });
    await frame.waitForFunction(mixerFits);

    assert.deepEqual(await host.boundingBox(), original, 'A narrow desktop moved the mixer');
}

/**
 * Switches notebook pages and changes the guest mixer's controls.
 */
async function mixomat(page, frame) {
    if (!online) {
        await checkPlayback(frame);
    }

    const host = await frame.frameElement();
    const grip = await host.evaluate(
        (node) => node.parentElement.querySelector('.resizeGrip')?.offsetWidth,
    );

    assert.equal(grip, 0, 'A fixed Mixomat dialog must hide the desktop grip');

    const mixer = page.locator('.ownerView #client');
    const owner = await mixer.boundingBox();
    //verify integer CSS layout separately from the fractional screen position used on restore
    const dimensions = await mixer.evaluate((node) => [node.offsetWidth, node.offsetHeight]);

    assert.deepEqual(dimensions, [602, 344]);

    await frame.locator('#system').click();
    await frame.locator('.popup button:disabled').filter({ hasText: 'Maximize' }).waitFor();
    await page.keyboard.press('Escape');

    const task = page.locator('#tasks button').last();

    await task.click();
    await page.locator('#stylePickerButton').click();
    await page.locator('#stylePickerList-warp3').click();
    await frame.waitForFunction(
        () => document.getElementById('frame').classList.contains('warp3'),
        null,
        { polling: 50 },
    );
    await task.click();
    await frame.waitForFunction(mixerFits);

    //Warp 3 puts the launcher below the workspace, shifting page coordinates
    const theme = page.locator('#stylePickerButton');

    await theme.click();

    const panel = await page.locator('#stylePickerList').boundingBox();
    const button = await theme.boundingBox();

    //fractional CSS coordinates must meet on the same device pixel
    assert.equal(
        Math.round((panel.y + panel.height) * testDensity),
        Math.round(button.y * testDensity),
    );

    await page.keyboard.press('Home');
    await page.keyboard.press('Enter');
    await frame.locator('#frame.warp4').waitFor();
    await frame.waitForFunction(mixerFits);

    for (const style of ['warp3', 'candybarz', 'ecs']) {
        await selectStyle(frame, style);
        await frame.waitForFunction(mixerFits);
    }

    await clickLabel(frame, 'Refresh');
    assert.ok((await frame.evaluate(clientText)).includes('Master'));

    await clickLabel(frame, 'General 1');
    await clickLabel(frame, 'Ok');
    await frame.waitForFunction(() => !guest.modal && guest.title.includes('Mixomat'));
    await page.locator('.ownerView').waitFor({ state: 'detached' });

    await frame.waitForFunction(mixerFits);
    await selectStyle(frame, 'warp4');
    await frame.waitForFunction(mixerFits);

    const restored = await frame.locator('#client').boundingBox();

    assert.deepEqual(restored, owner, 'Closing Settings must restore the original fixed mixer');
    await checkSmallMixer(page, frame);

    const before = await frame.evaluate(() => JSON.stringify(guest.canvas.marks));

    await frame.locator('#filePane').click({ position: { x: 210, y: 12 } });
    assert.notEqual(await frame.evaluate(() => JSON.stringify(guest.canvas.marks)), before);
}

/**
 * Inspects a running guest without transferring its framebuffer or result tree.
 * @returns {object} Completion state, exit code and any open message.
 */
function sysbenchState() {
    const notice = document.querySelector('dialog[open]') || document.querySelector('#notice');

    return {
        title: guest.title,
        busy: guest.busy,
        code: guest.code,
        modal: guest.modal,
        notice: notice?.innerText.trim(),
        readError: guest.output?.includes('Disk read error.'),
    };
}

/**
 * Runs the original full suite from the File menu. Startup, expanding the
 * tree and saving results are outside the timed interval.
 * @param {import('playwright').Page} page Offline desktop.
 * @param {import('playwright').Frame} frame SysBench guest.
 * @returns {Promise<object>} Validated raw values and elapsed wall time.
 */
async function completeSysbench(page, frame) {
    const start = performance.now();
    const limit = 2 * 60 * 60 * 1000;

    await choose(frame, 'File', 'Do all tests');
    await frame.waitForFunction(() => guest.busy || guest.modal || guest.code !== -1);

    let next = start;
    let state;

    for (;;) {
        state = await frame.evaluate(sysbenchState);

        assert.equal(state.code, -1, 'SysBench exited during a test');
        assert.ok(!state.readError, 'A raw disk read failed. No benchmark scores saved.');
        assert.ok(!state.modal && !state.notice, state.notice || state.title);

        if (!state.busy) {
            break;
        }

        const now = performance.now();

        assert.ok(now - start < limit, 'Timed out during ' + state.title);

        if (now >= next) {
            console.log(Math.round((now - start) / 1000) + 's', state.title);

            next = now + 30000;
        }

        await sleep(1450);
    }

    const seconds = (performance.now() - start) / 1000;

    assert.match(state.title, / - Ready$/);
    await choose(frame, 'File', 'Expand All');
    await frame.waitForFunction(
        () => !guest.busy && guest.canvas?.runs.some((row) => row[3].includes('Dhrystone')),
    );
    await frame.evaluate((height) => send('resize', guest.canvas.width, height), resultHeight);
    await frame.waitForFunction(
        (height) => !guest.busy && guest.canvas?.height === height,
        resultHeight,
    );

    const rows = await frame.evaluate(clientText);

    scores(rows);

    return {
        host: page.context().browser().version(),
        title: state.title,
        seconds,
        rows,
    };
}

/**
 * Checks the PM system bitmaps at both ends of the Graphics heading after
 * resizing. Each click must change the guest's rows and both signs.
 * @param {import('playwright').Frame} frame SysBench results window.
 */
async function checkResultButtons(frame) {
    const pane = frame.locator('#filePane');
    const width = await frame.evaluate(() => guest.canvas.width - guest.canvas.scrollWidth);
    const centers = [17, width - 21];
    const white = [255, 255, 255, 255];
    const black = [0, 0, 0, 255];

    for (const x of centers) {
        for (const expanded of [true, false]) {
            await pane.click({ position: { x, y: 23 } });
            await frame.waitForFunction(
                (open) =>
                    !guest.busy &&
                    guest.canvas.runs.some((row) => row[3].includes('BitBlt')) === open,
                expanded,
            );

            for (const center of centers) {
                const vertical = await frame.evaluate(browserColorAt, [center, 20]);

                assert.deepEqual(vertical, expanded ? black : white);
                assert.deepEqual(await frame.evaluate(browserColorAt, [center, 23]), white);
                assert.deepEqual(await frame.evaluate(browserColorAt, [center + 6, 23]), white);
            }
        }
    }
}

/**
 * Opens the frame menu, verifies it appears during the click and applies a
 * style to the active frame and its suspended owners.
 * @param {import('playwright').Frame} frame Active PM session.
 * @param {string} style Desktop theme identifier.
 */
async function selectStyle(frame, style) {
    const system = frame.locator('#system');
    const caption = await frame.locator('#stylePicker option[value="' + style + '"]').textContent();

    /** Observes the result of the click before any pending timer can run. */
    function watchMenu() {
        /** Captures menu visibility at the end of the icon click. */
        function checkVisible() {
            window.menuWasImmediate = !!document.querySelector('.popup')?.offsetWidth;
        }

        document.addEventListener('click', checkVisible, { once: true });
    }

    const iconBox = await system.boundingBox();

    await system.hover();

    const hover = await system.evaluate((button) => getComputedStyle(button).boxShadow);

    assert.notEqual(hover, 'none', 'Missing system button hover bevel');
    await frame.evaluate(watchMenu);
    await system.click();
    assert.equal(await frame.evaluate(() => window.menuWasImmediate), true, 'Delayed system menu');
    assert.deepEqual(await system.boundingBox(), iconBox, 'The menu moved its button');

    const item = frame.locator('.popup button').filter({ hasText: caption });

    await item.hover();
    assert.equal(
        await item.evaluate((button) => getComputedStyle(button).color),
        'rgb(255, 255, 255)',
    );
    await item.click();
    await frame.locator('#frame.' + style).waitFor();

    const states = await frame.evaluate(() =>
        Array.from(frameElement.ownerViews.values(), (owner) => [
            owner.shadowRoot.getElementById('frame').className,
            owner.shadowRoot.getElementById('closeApp').hidden,
        ]),
    );

    for (const [classes, hidden] of states) {
        assert.ok(classes.split(' ').includes(style), 'Stale owner theme ' + classes);
        assert.equal(hidden, style === 'warp3');
    }
}

/**
 * Checks each suspended frame, the return from browser chrome and the
 * original position after changing styles with a modal dialog open.
 * @param {import('playwright').Frame} frame Active dialog.
 */
async function checkDialogStyles(frame) {
    /** Waits for the desktop's fit message to resize the outer iframe. */
    function clientFits() {
        const area = document.querySelector('#client');

        return area.clientWidth === guest.canvas.width && area.clientHeight === guest.canvas.height;
    }

    const host = await frame.frameElement();

    await frame.waitForFunction(clientFits);

    const bounds = await host.boundingBox();
    const title = await frame.evaluate(() => guest.title);

    for (const style of ['warp3', 'ecs', 'candybarz', 'warp4']) {
        await selectStyle(frame, style);
        await frame.waitForFunction(clientFits);
        assert.equal(await frame.evaluate(() => guest.title), title);
    }

    assert.deepEqual(await host.boundingBox(), bounds);
}

/**
 * Resizes the results tree, then verifies the rendered pixels after each
 * dialog. A stale clip left most of the larger window unpainted.
 * @param {import('playwright').Frame} frame SysBench results window.
 */
async function checkResultsRedraw(frame) {
    const host = await frame.frameElement();
    const bounds = await host.boundingBox();
    const page = frame.page();
    const workspace = await page.locator('#workspace').boundingBox();
    const mouse = page.mouse;
    //grab the frame itself, leaving the adjacent down arrow to the guest
    const inset = 2;
    //unequal, odd growth in CSS pixels exposes a stale clip on either axis
    const growWidth = 73;
    const growHeight = 41;
    //a tall guest window can already touch the bottom of the workspace
    const right = bounds.x + bounds.width;
    const bottom = bounds.y + bounds.height;
    const fromLeft = right + growWidth > workspace.x + workspace.width;
    const fromTop = bottom + growHeight > workspace.y + workspace.height;
    const x = fromLeft ? bounds.x + inset : right - inset;
    const y = fromTop ? bounds.y + inset : bottom - inset;
    const enlarged = [bounds.width + growWidth, bounds.height + growHeight];

    await mouse.move(x, y);
    await mouse.down();
    await mouse.move(
        x + (fromLeft ? -growWidth : growWidth),
        y + (fromTop ? -growHeight : growHeight),
    );
    await mouse.up();
    await frame.waitForFunction(hasGuestSize, enlarged);

    const pane = frame.locator('#filePane');
    const clientBox = await pane.boundingBox();
    const pixels = await pane.screenshot();

    for (const command of ['About', 'Machine data']) {
        await choose(frame, 'File', command);
        await frame.waitForFunction(() => guest.modal && !guest.busy);

        if (command === 'About') {
            await checkDialogStyles(frame);
            assert.ok(!(await frame.evaluate(clientText)).some((line) => line.includes('\x14')));
        }

        await clickLabel(frame, 'OK');
        await frame.waitForFunction(() => !guest.modal && guest.title.includes('Ready'));
        await frame.waitForFunction(hasGuestSize, enlarged);

        assert.deepEqual(await pane.boundingBox(), clientBox, command + ' moved the results');
        assert.ok(pixels.equals(await pane.screenshot()), command + ' changed the results');
    }
}

/**
 * Accepts the initial machine dialog and waits for the SysBench results window.
 * @param {import('playwright').Frame} frame Newly launched SysBench session.
 */
async function acceptMachineConfiguration(frame) {
    await clickLabel(frame, 'OK');
    await frame.waitForFunction(() => !guest.modal && guest.title.includes('Ready'));
}

/**
 * Checks About and Dhrystone or returns a full set of offline measurements.
 * @param {import('playwright').Page} page Offline desktop.
 * @param {import('playwright').Frame} frame SysBench guest.
 * @returns {Promise<object|undefined>} Raw results only for the full suite.
 */
async function sysbench(page, frame) {
    await acceptMachineConfiguration(frame);

    if (fullSuite) {
        return completeSysbench(page, frame);
    }

    await checkResultsRedraw(frame);
    await checkResultButtons(frame);
    await choose(frame, 'CPU-int', 'Dhrystone');
    await frame.waitForFunction(() => !guest.busy && guest.title.includes('Ready'), null, {
        timeout: 90000,
    });
    await choose(frame, 'File', 'Expand All');

    const rows = await frame.evaluate(clientText);

    assert.ok(rows.some((line) => /Dhrystone\s*:\s*\d+\.\d+/.test(line)));
}

/**
 * Exercises the task list with a suspended owner and another running program.
 * @param {import('playwright').Page} page Offline desktop with two tasks.
 */
async function switchDialog(page) {
    const owner = page.locator('.ownerView');
    const tasks = page.locator('#tasks button');

    await owner.waitFor();
    await page.locator('#start').click();
    await page.locator('#showDesktop').click();
    assert.equal(await page.locator('.window:visible').count(), 0);

    await tasks.last().click();
    await owner.waitFor();
    await tasks.first().click();
    await tasks.last().click();
}

/**
 * Checks that a resumed owner kept its new stacking order.
 * @param {import('playwright').Page} page Offline desktop after dialog dismissal.
 */
async function checkRestoredOwner(page) {
    await page.locator('.ownerView').waitFor({ state: 'detached' });

    const [other, active] = await page
        .locator('.window')
        .evaluateAll((windows) => windows.map((node) => Number(node.style.zIndex)));

    assert.ok(active > other, 'The active owner fell behind the other task');
}

/**
 * Drags from Cancel to OK. Neither button should deliver a command.
 * @param {import('playwright').Page} page Offline desktop.
 * @param {import('playwright').Frame} frame Window with a modal dialog.
 */
async function dragAcrossButtons(page, frame) {
    const box = await frame.locator('#filePane').boundingBox();
    const [cancel, ok] = await frame.evaluate(() =>
        ['Cancel', 'OK'].map((label) =>
            guest.canvas.runs.find((row) => row[3] === label).slice(0, 2),
        ),
    );

    await page.mouse.move(box.x + cancel[0] + 5, box.y + cancel[1] + 6);
    await page.mouse.down();
    await page.mouse.move(box.x + ok[0] + 5, box.y + ok[1] + 6);
    await page.mouse.up();
    assert.ok(await frame.evaluate(() => guest.modal && !guest.busy));
}

// A blank tile or plain selection highlight has fewer colors than an image.
const minimumPreviewColors = 16;

/**
 * Counts distinct visible colors just above a file caption on the painted
 * bitmap layer. A text-only listing or a blank preview must fail.
 * @param {string} label File name shown by the original guest.
 * @returns {number} Number of nontransparent RGB values in the thumbnail.
 */
function thumbnailColors(label) {
    const { picture, runs } = guest.canvas;
    const row = runs.find((item) => item[3] === label);
    const layer = document.querySelector('#filePane > canvas:not(.gpi, .pmGlyphs)');

    if (!picture || !row || !layer) {
        return 0;
    }

    const x = row[0] - picture.x;
    const y = row[1] - picture.y - 75;
    const pixels = layer.getContext('2d').getImageData(x, y, 48, 75).data;
    const colors = new Set();

    for (let i = 0; i < pixels.length; i += 4) {
        if (pixels[i + 3]) {
            colors.add((pixels[i] << 16) | (pixels[i + 1] << 8) | pixels[i + 2]);
        }
    }

    return colors.size;
}

/**
 * Checks a dialog inside a file dialog, including the two suspended owners,
 * the separate smaller client and the restored position of the first dialog.
 * @param {import('playwright').Frame} frame Active PMView session.
 */
async function checkBitmapOptions(frame) {
    const owners = frame.page().locator('.ownerView');
    const pane = frame.locator('#filePane');
    const bounds = await pane.boundingBox();

    await clickLabel(frame, 'Options...');
    await frame.waitForFunction(() => guest.modalDepth === 2 && !guest.busy);
    await owners.nth(1).waitFor();
    await checkDialogStyles(frame);

    const nested = await pane.boundingBox();

    assert.equal(await frame.evaluate(() => guest.title), 'OS/2 Bitmap Save Options');
    assert.ok(nested.width < bounds.width && nested.height < bounds.height);
    assert.ok(Math.abs(nested.x - bounds.x + (nested.width - bounds.width) / 2) <= 1);
    assert.ok(Math.abs(nested.y - bounds.y + (nested.height - bounds.height) / 2) <= 1);
    assert.ok((await frame.evaluate(clientText)).includes('OS/2 2.x'));

    await clickLabel(frame, 'Cancel');
    await frame.waitForFunction(() => guest.modalDepth === 1 && !guest.busy);
    await owners.nth(1).waitFor({ state: 'detached' });

    assert.equal(await owners.count(), 1);
    assert.deepEqual(await pane.boundingBox(), bounds);
}

/**
 * Builds two 16 by 16 grayscale pages in a little-endian, uncompressed TIFF.
 * Each image directory has ten single-value entries and a single strip.
 * @returns {number[]} Bytes for a private in-memory file.
 */
function twoPageTIFF() {
    const directorySize = 2 + 10 * 12 + 4;
    const pageSize = directorySize + 256;
    const data = Buffer.alloc(8 + 2 * pageSize);

    data.write('II');
    data.writeUInt16LE(42, 2);
    data.writeUInt32LE(8, 4);

    for (let i = 0; i < 2; i++) {
        const start = 8 + i * pageSize;
        const strip = start + directorySize;
        const tags = [
            [256, 4, 16],
            [257, 4, 16],
            [258, 3, 8],
            [259, 3, 1],
            [262, 3, 1],
            [273, 4, strip],
            [277, 3, 1],
            [278, 4, 16],
            [279, 4, 256],
            [284, 3, 1],
        ];

        data.writeUInt16LE(tags.length, start);

        for (const [index, [id, type, value]] of tags.entries()) {
            const offset = start + 2 + index * 12;

            data.writeUInt16LE(id, offset);
            data.writeUInt16LE(type, offset + 2);
            data.writeUInt32LE(1, offset + 4);
            data.writeUInt32LE(value, offset + 8);
        }

        data.writeUInt32LE(i ? 0 : start + pageSize, strip - 4);
        data.fill(i ? 224 : 16, strip, strip + 256);
    }

    return Array.from(data);
}

/**
 * Checks the visible backing canvas for PMView's file dialog after a repaint.
 * A narrow owner must never truncate a wider dialog's control layer.
 * @returns {boolean} Whether the backing canvas covers the complete dialog.
 */
function completeFileDialog() {
    const v = guest.canvas;
    const layer = document.querySelector('#filePane > canvas.gpi');
    const logicalScale = 1;
    const maximumScale = 4; // Match the control renderer's physical DPI limit.
    const scale = Math.max(logicalScale, Math.min(devicePixelRatio, maximumScale));

    return (
        !!v?.dialog &&
        !!layer &&
        layer.getClientRects().length > 0 &&
        layer.width === Math.round(v.width * scale) &&
        layer.height === Math.round(v.height * scale)
    );
}

/**
 * Locates the spiral label and an empty spot between the previews and the list edge.
 * @returns {{x: number, y: number}[]} Pointer positions in PM client coordinates.
 */
function fileDialogHoverPositions() {
    const { picture, runs } = guest.canvas;
    const [x, y] = runs.find((row) => row[3] === 'SPIRAL.BMP');

    return [
        { x, y },
        {
            x: picture.x + picture.image.width / 2,
            y: picture.y + picture.image.height / 2,
        },
    ];
}

/**
 * Moves from a file label into the empty list after thumbnail work stops.
 * PMView repaints on leaving the item. No later worker can unhide the pane.
 * @param {import('playwright').Frame} frame Active PMView file dialog.
 */
async function checkFileDialogHover(frame) {
    const pane = frame.locator('#filePane');
    const positions = await frame.evaluate(fileDialogHoverPositions);

    for (const position of positions) {
        await pane.hover({ position });

        //the client coalesces pointer motion until the next animation frame
        await frame.evaluate(() => new Promise((resolve) => requestAnimationFrame(resolve)));
        assert.ok(await frame.evaluate(completeFileDialog), 'File dialog disappeared on hover');
    }
}

/**
 * Starts editing while PMView creates its previews. Neither background
 * painting nor the subsequent hover may submit or discard the draft.
 * @param {import('playwright').Frame} frame Active PMView file dialog.
 */
async function checkFileDialogDraft(frame) {
    const field = frame.locator('#filePane input.pmField');
    const original = await field.inputValue();
    const draft = 'JUL';

    await field.fill(draft);
    await field.selectText();
    await frame.waitForFunction(() => guest.modal && !guest.busy && !guest.background);
    await checkFileDialogHover(frame);

    await frame.locator('#filePane .pmEditorSurface canvas.pmGlyphs').waitFor();
    assert.equal(await field.evaluate((input) => getComputedStyle(input).opacity), '0');
    assert.equal(await field.inputValue(), draft);
    assert.ok(await field.evaluate((input) => input === document.activeElement));
    assert.equal(
        await field.evaluate((input) =>
            input.value.slice(input.selectionStart, input.selectionEnd),
        ),
        draft,
    );

    //Escape belongs to the window procedure and can close this dialog
    await field.fill(original);
}

/**
 * Applies masks as described in PMView's File Open help. Each physical Enter
 * key filters the list. Escape dismisses the dialog through its PM owner.
 * @param {import('playwright').Frame} frame Active PMView file dialog.
 */
async function checkFileNameKeys(frame) {
    const field = frame.locator('#filePane input.pmField');

    //return to the editable combo through PM tab traversal
    await field.press('Shift+Tab');
    await frame.page().keyboard.press('Tab');
    assert.ok(await field.evaluate((input) => input === document.activeElement));

    for (const [key, mask, visible] of [
        ['Enter', 'JUL*.BMP', false],
        ['NumpadEnter', '*.BMP', true],
    ]) {
        await field.fill(mask);
        await field.press(key);
        await frame.waitForFunction(() => guest.modal && !guest.busy && !guest.background);

        const labels = await frame.evaluate(clientText);

        assert.ok(labels.includes('JULIA.BMP'));
        assert.equal(labels.includes('SPIRAL.BMP'), visible, mask);
        assert.ok(await field.evaluate((input) => input === document.activeElement));
    }

    await field.press('Escape');
}

/**
 * Finds the format selector by one of its guest-supplied file types.
 * @param {import('playwright').Frame} frame Active PMView file dialog.
 * @returns {import('playwright').Locator} The file type combo box.
 */
function pmViewTypeList(frame) {
    return frame.locator('#filePane select.pmField').filter({
        has: frame.locator('option').filter({ hasText: /^TIF -/ }),
    });
}

/**
 * Checks the PM row painter and scrollbar at the actual browser density.
 * A blank canvas or a native select with no PM image must fail the check.
 * @param {import('playwright').Locator} surface One list canvas.
 */
async function checkChoiceSurface(surface) {
    await surface.waitFor();

    const result = await surface.evaluate((canvas) => {
        const { width, height } = canvas;
        const data = canvas.getContext('2d').getImageData(0, 0, width, height).data;
        const pixels = new Uint32Array(data.buffer);

        return {
            width,
            height,
            expectedWidth: Math.round(canvas.offsetWidth * devicePixelRatio),
            expectedHeight: Math.round(canvas.offsetHeight * devicePixelRatio),
            interpolation: getComputedStyle(canvas).imageRendering,
            hasInk: pixels.some((pixel) => pixel !== pixels[0]),
        };
    });

    assert.equal(result.width, result.expectedWidth);
    assert.equal(result.height, result.expectedHeight);
    assert.equal(result.interpolation, 'auto');
    assert.ok(result.hasInk, 'Empty PM list image');
}

/**
 * Keeps the file type list open through any outstanding thumbnail updates.
 * @param {import('playwright').Frame} frame Active PMView file dialog.
 */
async function checkFileDialogList(frame) {
    const types = pmViewTypeList(frame);

    await types.press('F4');
    await frame.waitForFunction(() => guest.modal && !guest.busy && !guest.background);

    assert.equal(await types.getAttribute('aria-expanded'), 'true');
    assert.ok(await types.evaluate((list) => list === document.activeElement));
    assert.ok(await frame.locator('#filePane .pmChoiceBar').isVisible());

    await types.press('Escape');
    await checkFileDialogHover(frame);
}

/**
 * Exercises File Open's long type list without committing a format.
 * @param {import('playwright').Frame} frame Active PMView session.
 * @param {import('playwright').Locator} types The file type combo box.
 */
async function checkPMViewTypeList(frame, types) {
    const pane = frame.locator('#filePane');
    const bar = pane.locator('canvas.pmChoiceBar');
    const original = await types.inputValue();
    const labels = await frame.evaluate(clientText);
    const edge = 4; // Inside the last arrow, in CSS pixels.
    const outsideList = { x: 55, y: 44 }; // CSS pixels in the pane above the open list.

    for (const letter of ['A', 'B', 'C']) {
        assert.ok(labels.includes('Drive ' + letter), 'Missing drive ' + letter);
    }

    await types.click();
    await bar.waitFor();
    await checkChoiceSurface(bar);
    await checkChoiceSurface(pane.locator('canvas.pmPopupRows'));

    const bounds = await bar.boundingBox();
    const x = bounds.width / 2;

    await bar.click({ position: { x, y: bounds.height - edge } });
    await frame.waitForFunction(() => document.querySelector('select.pmChoices')?.scrollTop > 0);
    assert.equal(await types.inputValue(), original);

    const first = await types.evaluate((list) => list.scrollTop);

    await bar.hover();
    await frame.page().mouse.wheel(0, bounds.height);
    await frame.waitForFunction(
        (previous) => document.querySelector('select.pmChoices')?.scrollTop > previous,
        first,
    );
    await frame.page().keyboard.press('Escape');
    await bar.waitFor({ state: 'detached' });
    assert.equal(await types.inputValue(), original);
    assert.equal(await frame.evaluate(() => guest.title), 'File Open');

    await types.click();
    await bar.waitFor();
    await pane.click({ position: outsideList });
    await bar.waitFor({ state: 'detached' });
    assert.equal(await types.inputValue(), original);
}

/**
 * Opens one of the fixture files by clicking PMView's own thumbnail label.
 * @param {import('playwright').Frame} frame Active PMView session.
 * @param {string} name File on the guest's virtual drive.
 */
async function openPMViewImage(frame, name) {
    await choose(frame, 'File', /^Open/);
    await frame.waitForFunction(() => guest.modal && !guest.busy && !guest.background);

    assert.ok(await frame.evaluate(completeFileDialog));

    if (name.endsWith('.TIF')) {
        // PMView retains the last directory until the user changes the filter.
        const types = pmViewTypeList(frame);

        await checkPMViewTypeList(frame, types);
        await types.selectOption({ label: 'TIF - Tagged Interchange File Format' });
        await frame.waitForFunction(
            () => !guest.busy && guest.canvas.runs.some((row) => row[3] === 'TWO.TIF'),
        );

        const filtered = await frame.evaluate(clientText);

        assert.ok(!filtered.includes('SPIRAL.BMP') && !filtered.includes('NEWCOPY.BMP'));

        await types.selectOption({ label: '<All Types>' });
        await frame.waitForFunction(
            () =>
                !guest.busy &&
                !guest.background &&
                guest.canvas.runs.some((row) => row[3] === 'SPIRAL.BMP'),
        );

        assert.ok((await frame.evaluate(thumbnailColors, 'SPIRAL.BMP')) >= minimumPreviewColors);
    }

    await clickLabel(frame, name);
    await frame.waitForFunction(() => !guest.busy);
    await clickLabel(frame, 'Open');
    await frame.waitForFunction(
        (file) => !guest.modal && !guest.busy && guest.title.toUpperCase().includes(file),
        name,
    );
}

/**
 * Commits a typed file name by clicking Save, then exercises PMView's
 * thumbnail workers, nested page menu and multi-page decoder.
 * @param {import('playwright').Frame} frame Active PMView session.
 * @param {string} original Displayed pixels before entering File Save.
 */
async function checkPMViewFiles(frame, original) {
    await choose(frame, 'File', /^Save as/i);
    await frame.waitForFunction(() => guest.modal && !guest.busy);
    await frame.locator('#filePane input.pmField').fill('NEWCOPY.bmp');
    await clickLabel(frame, 'Save');
    await frame.waitForFunction(
        () => !guest.modal && !guest.busy && guest.title.toUpperCase().includes('NEWCOPY.BMP'),
    );

    const imported = await frame.evaluate(
        (data) => pmAction('import', 'TWO.TIF', new Uint8Array(data)),
        twoPageTIFF(),
    );

    assert.ok(imported.path);

    await openPMViewImage(frame, 'TWO.TIF');
    await frame.waitForFunction(() => guest.title.includes('Page 1 of 2'));
    await choose(frame, 'View', /^Page/);
    await frame
        .locator('.popup button')
        .filter({ hasText: /^Go to/ })
        .click();
    await frame.waitForFunction(() => guest.modal && guest.title === 'Goto Page');
    await clickLabel(frame, 'Cancel');
    await frame.waitForFunction(() => !guest.modal && !guest.busy);
    await choose(frame, 'View', /^Page/);
    await frame.locator('.popup button').filter({ hasText: /^Next/ }).click();
    await frame.waitForFunction(() => !guest.busy && guest.title.includes('Page 2 of 2'));

    await openPMViewImage(frame, 'NEWCOPY.BMP');
    assert.ok((await frame.evaluate(bitmap)) === original);

    await openPMViewImage(frame, 'SPIRAL.BMP');
    assert.ok((await frame.evaluate(bitmap)) === original);
}

/**
 * Follows a link from the guest keyboard help, scrolls with the mouse and
 * checks F1 on top of an open dialog with both owners still visible.
 * @param {import('playwright').Frame} frame Active PMView session.
 */
async function checkPMViewHelp(frame) {
    const page = frame.page();
    const owners = page.locator('.ownerView');
    const pane = frame.locator('#filePane');
    const window = await frame.frameElement();
    const original = await window.boundingBox();

    await choose(frame, 'Help', /^Keys Help/);
    await frame.waitForFunction(() => !guest.busy && guest.title === 'PMView Help');

    assert.equal(await frame.evaluate(() => guest.canvas.runs[0][3]), 'Shortcut keys');

    await clickLabel(frame, 'General keys...');
    await frame.waitForFunction(() => !guest.busy && guest.canvas.runs[0][3] === 'General keys');

    const first = await frame.evaluate(() => guest.canvas.runs[1][3]);
    const [bar] = await frame.evaluate(() => guest.canvas.scrollControls ?? []);

    assert.ok(bar, 'Missing Help scrollbar');
    assert.ok(
        bar.x + bar.width <= (await pane.boundingBox()).width,
        'Help scrollbar outside client',
    );

    await pane.hover();
    await page.mouse.wheel(0, 120);
    await frame.waitForFunction((line) => !guest.busy && guest.canvas.runs[1][3] !== line, first);
    await clickLabel(frame, 'Previous');

    assert.equal(await frame.evaluate(() => guest.canvas.runs[0][3]), 'Shortcut keys');

    await frame.locator('#closeApp').click();
    await frame.waitForFunction(() => !guest.modal && !guest.busy);
    await owners.waitFor({ state: 'detached' });

    assert.deepEqual(await window.boundingBox(), original);

    await choose(frame, 'View', /^Preferences/);
    await frame.waitForFunction(() => guest.modalDepth === 1 && !guest.busy);

    const dialog = await window.boundingBox();

    await frame.locator('body').focus();
    await page.keyboard.press('F1');
    await frame.waitForFunction(() => guest.modalDepth === 2 && !guest.busy);
    await owners.nth(1).waitFor();

    assert.equal(await frame.evaluate(() => guest.canvas.runs[0][3]), 'View');
    assert.equal(await owners.count(), 2);

    await clickLabel(frame, 'Previous');
    await frame.waitForFunction(() => guest.modalDepth === 1 && !guest.busy);
    await owners.nth(1).waitFor({ state: 'detached' });

    assert.equal(await frame.evaluate(() => guest.title), 'PMView Preferences');
    assert.deepEqual(await window.boundingBox(), dialog);

    await clickLabel(frame, 'Cancel');
    await frame.waitForFunction(() => !guest.modal && !guest.busy);
    await owners.waitFor({ state: 'detached' });

    assert.deepEqual(await window.boundingBox(), original);
}

/**
 * Checks PMView's guest-built windows twice in the same process, including
 * notebook input and the file list rendered by the guest's window procedure.
 * @param {import('playwright').Frame} frame Active PMView window.
 */
async function checkPMViewDialogs(frame) {
    const commands = [
        ['View', /^Preferences/, 'PMView Preferences', 'Normal screen view'],
        ['File', /^Info/, 'Image Information', '640 x 420 pixels'],
        ['File', /^Open/, 'File Open', 'JULIA.BMP'],
        ['File', /^Save as/i, 'File Save', 'SPIRAL.BMP'],
        ['File', /^Convert/, 'File Convert', 'Convert'],
    ];
    const window = await frame.frameElement();
    const original = await window.boundingBox();

    for (let pass = 0; pass < 2; pass++) {
        for (const [heading, item, title, label] of commands) {
            await choose(frame, heading, item);
            await frame.waitForFunction(() => guest.modal && !guest.busy);

            assert.equal(await frame.evaluate(() => guest.title), title);

            if (title === 'File Open' && pass === 0) {
                await checkFileDialogList(frame);
            } else if (title === 'File Open' || title === 'File Save') {
                await checkFileDialogDraft(frame);
            } else {
                await frame.waitForFunction(() => !guest.busy && !guest.background);
            }

            assert.ok((await frame.evaluate(clientText)).includes(label), title);

            if (heading === 'View') {
                await clickLabel(frame, 'Window');

                const labels = await frame.evaluate(clientText);

                assert.ok(labels.includes('Window size'));
                assert.ok(!labels.includes('Normal screen view'));
            }

            if (pass === 0 && ['File Save', 'File Convert'].includes(title)) {
                await checkBitmapOptions(frame);
            }

            if (title === 'File Open' || title === 'File Save') {
                const labels = await frame.evaluate(clientText);

                for (const name of ['SPIRAL.BMP', 'JULIA.BMP']) {
                    assert.deepEqual(
                        labels.filter((text) => text === name),
                        [name],
                    );
                    assert.ok(
                        (await frame.evaluate(thumbnailColors, name)) >= minimumPreviewColors,
                        name,
                    );
                }
            }

            if (title === 'Image Information') {
                await frame.locator('#closeApp').click();
            } else if (title === 'File Open' && pass !== 0) {
                await checkFileNameKeys(frame);
            } else {
                await clickLabel(frame, 'Cancel');
            }

            await frame.waitForFunction(
                () => !guest.busy && !guest.modal && guest.title.includes('SPIRAL.BMP'),
            );

            await frame.page().locator('.ownerView').waitFor({ state: 'detached' });

            assert.equal(await frame.evaluate(() => guest.code), -1);
            assert.deepEqual(await window.boundingBox(), original, title);
        }
    }
}

/**
 * Compares both virtual files in the guest frame without transferring the
 * bitmap through Playwright.
 * @returns {boolean} Whether Copy preserved the entire original file.
 */
function samePMViewCopy() {
    const source = pmAction('export', 'C:\\SPIRAL.BMP');
    const backup = pmAction('export', 'C:\\BACKUP\\SPIRAL.BMP');

    return (
        source instanceof Uint8Array &&
        backup instanceof Uint8Array &&
        source.length === 806454 &&
        source.length === backup.length &&
        source.every((value, index) => value === backup[index])
    );
}

/**
 * Requests context help from an active edit. Let the owner finish its
 * resize cycle before checking the pending draft and selection direction.
 * @param {import('playwright').Frame} frame Active PMView session.
 * @param {import('playwright').Locator} target Editable destination path.
 */
async function checkFieldHelp(frame, target) {
    await target.press('End');
    await target.press('Shift+ArrowLeft');
    await frame.page().keyboard.press('F1');
    await frame.waitForFunction(() => guest.modalDepth === 2 && !guest.busy);

    assert.equal(await frame.evaluate(() => guest.canvas.runs[0][3]), 'Copy/Move File');

    await frame.locator('#closeApp').click();
    await frame.waitForFunction(() => guest.modalDepth === 1 && !guest.busy && !resizeFrame);

    assert.equal(await target.inputValue(), 'C:\\BACKUP');
    assert.ok(await target.evaluate((field) => field === document.activeElement));
    assert.deepEqual(
        await target.evaluate((field) => [
            field.selectionStart,
            field.selectionEnd,
            field.selectionDirection,
        ]),
        [8, 9, 'backward'],
    );
}

/**
 * Checks source protection and the destination after visiting context help,
 * then commits Copy through the guest's OK button.
 * @param {import('playwright').Frame} frame Active PMView session.
 */
async function checkPMViewCopy(frame) {
    const folder = await frame.evaluate(() =>
        pmAction('import', 'BACKUP/README.TXT', new Uint8Array([10])),
    );

    assert.ok(folder.path);

    await choose(frame, 'File', /^Copy to/);
    await frame.waitForFunction(() => guest.modal && !guest.busy);

    const source = frame.locator('#filePane input.pmField[readonly]');
    const target = frame.locator('#filePane input.pmField:not([readonly])').first();
    const list = frame.locator('#filePane select.pmField[size]');
    const bar = frame.locator('#filePane canvas.pmListBar');
    const rows = frame.locator('#filePane canvas.pmChoiceRows');

    await checkChoiceSurface(bar);
    await rows.waitFor();

    const entry = await target.boundingBox();
    const history = await list.boundingBox();
    const strip = await bar.boundingBox();
    const listInset = 2; // One horizontal dialog unit on the virtual PM display.

    assert.equal(history.y, entry.y + entry.height);
    assert.equal(history.x, entry.x + listInset);
    assert.equal(history.x + history.width, strip.x);
    assert.equal(strip.x + strip.width, entry.x + entry.width);
    assert.equal(strip.y, history.y);
    assert.equal(strip.height, history.height);

    await source.press('End');
    await source.press('x');

    assert.equal(await source.inputValue(), 'C:\\');
    assert.ok(await target.isEditable());

    await target.fill('C:\\BACKUP');
    await checkFieldHelp(frame, target);
    await clickLabel(frame, 'OK');
    await frame.waitForFunction(() => !guest.modal && !guest.busy);

    assert.ok(await frame.evaluate(samePMViewCopy));
}

/**
 * Decodes the exported PNG with the browser's image codec. The bundled
 * 640-pixel fixture has unpadded, bottom-up, 24-bit BGR scan lines.
 * @returns {Promise<number>} Number of identical RGBA pixels.
 */
async function countConvertedPixels() {
    const original = pmAction('export', 'C:\\SPIRAL.BMP');
    const output = pmAction('export', 'C:\\COPY.PNG');

    if (!(original instanceof Uint8Array) || !(output instanceof Uint8Array)) {
        throw new Error('Missing virtual source or converted image');
    }

    const header = new DataView(original.buffer, original.byteOffset, original.byteLength);
    const start = header.getUint32(10, true);
    const width = header.getUint32(18, true);
    const height = header.getUint32(22, true);
    const png = await createImageBitmap(new Blob([output], { type: 'image/png' }));

    try {
        if (png.width !== width || png.height !== height || header.getUint16(28, true) !== 24) {
            throw new Error('Unexpected converted image dimensions or source depth');
        }

        const canvas = document.createElement('canvas');

        canvas.width = width;
        canvas.height = height;

        const context = canvas.getContext('2d');

        context.drawImage(png, 0, 0);

        const pixels = context.getImageData(0, 0, width, height).data;

        for (let y = 0; y < height; y++) {
            const row = start + (height - y - 1) * width * 3;

            for (let x = 0; x < width; x++) {
                const src = row + 3 * x;
                const dst = (y * width + x) * 4;

                if (
                    pixels[dst] !== original[src + 2] ||
                    pixels[dst + 1] !== original[src + 1] ||
                    pixels[dst + 2] !== original[src] ||
                    pixels[dst + 3] !== 255
                ) {
                    throw new Error('PNG conversion changed pixel (' + x + ', ' + y + ')');
                }
            }
        }

        return width * height;
    } finally {
        png.close();
    }
}

/**
 * Converts a complete image with the trial's own PNG encoder and verifies
 * that both nested dialogs return to the same document window.
 * @param {import('playwright').Frame} frame Active PMView session.
 */
async function checkPMViewConversion(frame) {
    const window = await frame.frameElement();
    const owner = await window.boundingBox();

    await choose(frame, 'File', /^Convert/);
    await frame.waitForFunction(() => guest.modal && !guest.busy);

    // Saving Copy settings can make PMView select the source directory.
    const hasTarget = await frame.evaluate(() =>
        guest.canvas.fields.some((field) => field.editable),
    );

    if (!hasTarget) {
        await clickLabel(frame, 'Use same directory as original');
        await frame.waitForFunction(
            () => !guest.busy && guest.canvas.fields.some((field) => field.editable),
        );
    }

    const bounds = await window.boundingBox();

    for (const label of ['New...', 'Browse...']) {
        await clickLabel(frame, label);
        await frame.waitForFunction(() => guest.modalDepth === 2 && !guest.busy);
        await clickLabel(frame, 'Cancel');
        await frame.waitForFunction(() => guest.modalDepth === 1 && !guest.busy);

        assert.equal(await frame.evaluate(() => guest.title), 'File Convert');
        assert.deepEqual(await window.boundingBox(), bounds);
    }

    const formats = frame.locator('select.pmField').filter({
        has: frame.locator('option', { hasText: /^PNG - / }),
    });

    await formats.selectOption({ label: 'PNG - Portable Network Graphics' });
    await frame.waitForFunction(() => !guest.busy);
    await clickLabel(frame, 'Use same directory as original');

    const name = frame.locator('#filePane input.pmField');

    await name.fill('COPY.PNG');
    await name.press('Enter');

    //give the runtime time to report its own absolute output deadline
    await frame.waitForFunction(() => !guest.modal && !guest.busy, null, {
        timeout: 15 * 60 * 1000 + 10000,
    });

    assert.equal(await frame.evaluate(() => guest.code), -1);
    assert.ok(await frame.evaluate(() => guest.title.includes('SPIRAL.BMP')));
    assert.deepEqual(await window.boundingBox(), owner);
    assert.equal(await frame.evaluate(countConvertedPixels), 640 * 420);
}

/**
 * Reads the actual bitmap behind the active PM dialog.
 * @param {import('playwright').Frame} frame Active guest frame.
 * @returns {Promise<string>} Losslessly encoded owner pixels.
 */
async function previewBitmap(frame) {
    return frame
        .page()
        .locator('.ownerView #bitmap')
        .evaluate((canvas) => canvas.toDataURL());
}

/**
 * Checks all eight guest-selected cursors, the center and the outside.
 * The original image surface must survive pointer-only events.
 * @param {import('playwright').Frame} frame Guest with a completed selection.
 * @param {string} outside Original PMView pointer including its hotspot.
 */
async function checkImagePointers(frame, outside) {
    const surface = await frame.locator('#bitmap').elementHandle();
    const bounds = await frame.locator('#filePane').boundingBox();
    const before = await frame.evaluate(bitmap);

    for (const [x, y, cursor] of [
        [90, 86, 'nwse-resize'],
        [187, 86, 'ns-resize'],
        [285, 86, 'nesw-resize'],
        [285, 158, 'ew-resize'],
        [285, 231, 'nwse-resize'],
        [187, 231, 'ns-resize'],
        [90, 231, 'nesw-resize'],
        [90, 158, 'ew-resize'],
        [180, 140, 'move'],
        [345, 252, outside], // PMView restores its own crosshair outside the selection.
    ]) {
        await frame.page().mouse.move(bounds.x + x, bounds.y + y);
        await frame.waitForFunction(
            (shape) => document.querySelector('#filePane').style.cursor === shape,
            cursor,
            { timeout: 5000 },
        );
    }

    assert.ok(await surface.evaluate((node) => node === document.querySelector('#bitmap')));
    assert.ok((await frame.evaluate(bitmap)) === before);
}

/**
 * Opens the original View > Show cascade and checks PMView's option.
 * @param {import('playwright').Frame} frame Active PMView document.
 * @param {boolean} checked Expected guest checkmark before the click.
 * @returns {Promise<import('playwright').Locator>} The original command.
 */
async function selectionInfoItem(frame, checked) {
    await frame.locator('#menus').getByRole('menuitem', { name: 'View', exact: true }).click();
    await frame.locator('.popup button[aria-haspopup]').filter({ hasText: /^Show/ }).hover();

    const item = frame.locator('.popup button').filter({ hasText: /^Selection Info/ });

    assert.equal((await item.getAttribute('aria-checked')) === 'true', checked);

    return item;
}

/**
 * Interrupts a live PMView drag, then checks that ordinary motion leaves
 * the rectangle alone and a fresh outside click dismisses it.
 * @param {import('playwright').Frame} frame Active PMView guest.
 * @param {string} original Unselected bitmap data URL.
 */
async function interruptSelection(frame, original) {
    const pane = frame.locator('#filePane');
    const bounds = await pane.boundingBox();
    const mouse = frame.page().mouse;

    await mouse.move(bounds.x + 85, bounds.y + 85);
    await mouse.down();
    await mouse.move(bounds.x + 210, bounds.y + 163);
    await frame.waitForFunction(() => guest.tool && !guest.busy && !guest.modal);

    const marked = await frame.evaluate(bitmap);
    const tool = await frame.locator('.pmTool .toolView').boundingBox();
    const position = await frame.evaluate(() => [guest.tool.left, guest.tool.top]);

    assert.ok(marked !== original);
    assert.deepEqual([tool.x - bounds.x, tool.y - bounds.y], position);
    await frame.evaluate(() => window.dispatchEvent(new Event('blur')));
    await mouse.move(bounds.x + 295, bounds.y + 190);
    await mouse.up();
    await mouse.move(bounds.x + 366, bounds.y + 250);

    assert.ok((await frame.evaluate(bitmap)) === marked);

    await mouse.click(bounds.x + 366, bounds.y + 250);
    await frame.waitForFunction(() => !guest.tool && !guest.busy);

    assert.ok((await frame.evaluate(bitmap)) === original);
}

/**
 * Checks the two PM client origins, then moves the tool by its caption.
 * An unpressed spin control must not extend the selection or steal focus.
 * @param {import('playwright').Frame} frame PMView document.
 * @param {import('playwright').Locator} panel Original Selection Info window.
 */
async function checkToolWindow(frame, panel) {
    const mouse = frame.page().mouse;
    const spinX = 88; // First spin control's midpoint in PM client pels.
    const spinY = 74;
    const shiftX = 26; // Move away from the bottom edge without clamping.
    const shiftY = -22;
    const view = panel.locator('.toolView');
    const surface = await view.boundingBox();
    const caption = await panel.locator('.toolName').boundingBox();
    const owner = await frame.locator('#filePane').boundingBox();
    const workspace = await frame.locator('#frame').boundingBox();
    const outer = await panel.boundingBox();
    const requested = await frame.evaluate(() => [guest.tool.left, guest.tool.top]);
    const position = [surface.x - owner.x, surface.y - owner.y];
    const selected = await frame.evaluate(bitmap);
    const focus = await frame.evaluateHandle(() => document.activeElement);
    // A guest desktop position below the viewport must keep the entire tool reachable.
    const bottomTrim = outer.y + outer.height - surface.y - surface.height;
    const lastTop = workspace.y + workspace.height - bottomTrim - surface.height - owner.y;

    assert.deepEqual(position, [requested[0], Math.min(requested[1], lastTop)]);

    await mouse.move(surface.x + spinX, surface.y + spinY);
    await frame.waitForFunction(
        () => !guest.busy && document.querySelector('.toolView').style.cursor === 'default',
    );

    assert.ok(await focus.evaluate((node) => node === document.activeElement));
    assert.equal(await frame.evaluate(bitmap), selected);

    const x = caption.x + caption.width / 2;
    const y = caption.y + caption.height / 2;

    await mouse.move(x, y);
    await mouse.down();
    await mouse.move(x + shiftX, y + shiftY);
    await mouse.up();
    await frame.waitForFunction(
        ([left, top]) => !guest.busy && guest.tool?.left === left && guest.tool.top === top,
        [position[0] + shiftX, position[1] + shiftY],
    );

    const moved = await view.boundingBox();

    assert.deepEqual(moved, { ...surface, x: surface.x + shiftX, y: surface.y + shiftY });
    assert.equal(await frame.evaluate(bitmap), selected);
}

/**
 * Drags over the real bitmap and checks the modeless tool, Crop and Undo.
 * @param {import('playwright').Frame} frame PMView application session.
 * @param {string} original Initial lossless bitmap data.
 */
async function checkPMViewSelection(frame, original) {
    const pane = frame.locator('#filePane');
    const bounds = await pane.boundingBox();
    const mouse = frame.page().mouse;

    await mouse.move(bounds.x + 345, bounds.y + 252);
    await frame.waitForFunction(
        () => !guest.busy && document.querySelector('#filePane').style.cursor.startsWith('url('),
    );

    const outside = await pane.evaluate((node) => node.style.cursor);

    // The trial's 32-pel crosshair has its hotspot at (15, 16).
    assert.match(outside, /^url\(.*data:image\/png;base64,.*\) 15 16, default$/);

    await frame.locator('#system').click();
    await frame.locator('.popup').first().waitFor();
    await pane.click({ position: { x: 405, y: 275 } });
    await frame.waitForFunction(() => !menu && !guest.busy);

    assert.equal(await frame.evaluate(() => !!guest.tool || !!guest.modal), false);
    assert.ok((await frame.evaluate(bitmap)) === original);

    await mouse.move(bounds.x + 90, bounds.y + 86);

    assert.equal(await frame.evaluate(() => !!guest.tool || !!guest.modal), false);
    assert.ok((await frame.evaluate(bitmap)) === original);

    await mouse.down();

    for (const [x, y] of [
        [125, 128],
        [240, 210],
        [316, 262],
        [285, 231],
    ]) {
        await mouse.move(bounds.x + x, bounds.y + y);
        await frame.waitForFunction(() => guest.tool && !guest.busy && !guest.modal);

        assert.deepEqual(await pane.boundingBox(), bounds);
    }

    await mouse.up();

    assert.equal(await frame.locator('.pmTool .toolName').textContent(), 'Selection Info');
    assert.ok((await frame.evaluate(bitmap)) !== original);

    const selected = await frame.evaluate(bitmap);
    const hide = await selectionInfoItem(frame, true);

    await hide.click();
    await frame.waitForFunction(() => !guest.tool && !guest.busy);

    const show = await selectionInfoItem(frame, false);

    await show.click();
    await frame.waitForFunction(() => guest.tool && !guest.modal && !guest.busy);
    await mouse.move(bounds.x + 392, bounds.y + 276);

    assert.equal(await frame.locator('.pmTool .toolName').textContent(), 'Selection Info');
    assert.ok((await frame.evaluate(bitmap)) === selected);

    const panel = frame.locator('.pmTool');
    const system = panel.locator('.toolSystem');

    await checkToolWindow(frame, panel);

    const originalTool = await panel.boundingBox();
    const keyboard = frame.page().keyboard;

    await system.click();
    await frame.locator('.popup button').filter({ hasText: 'Move' }).click();
    await keyboard.press('ArrowDown');

    const movedTool = await panel.boundingBox();

    assert.ok(movedTool.y > originalTool.y, 'Move did not reach the tool');
    await keyboard.press('Escape');
    assert.deepEqual(await panel.boundingBox(), originalTool);
    assert.deepEqual(await pane.boundingBox(), bounds);
    await system.click();
    await frame.locator('.popup button').filter({ hasText: 'Close' }).click();
    await frame.waitForFunction(() => !guest.tool && !guest.busy);
    await checkImagePointers(frame, outside);
    await choose(frame, 'Edit', /^Crop/);
    await frame.waitForFunction(() => !guest.busy && !guest.title.includes('640x420'));

    const [width, height] = await frame.evaluate(() => guest.rect.slice(2));

    assert.ok(width > 0 && width < 320 && height > 0 && height < 250);

    await choose(frame, 'Edit', /^Undo Crop/);
    await frame.waitForFunction(() => !guest.busy && guest.title.includes('640x420'));

    assert.ok((await frame.evaluate(bitmap)) === original);
}

/**
 * Reads the bitmap's CSS position relative to the inside of the client border.
 * @returns {object} Client size, guest destination and displayed rectangle.
 */
function imagePlacement() {
    const bounds = client.getBoundingClientRect();
    const picture = document.querySelector('#bitmap').getBoundingClientRect();

    return {
        width: client.clientWidth,
        height: client.clientHeight,
        destination: guest.rect,
        displayed: [
            Math.round(picture.x - bounds.x - client.clientLeft),
            Math.round(picture.y - bounds.y - client.clientTop),
            Math.round(picture.width),
            Math.round(picture.height),
        ],
    };
}

/**
 * Waits for the last drag event to reach both the iframe and the guest.
 * @param {number[]} expected Requested outer width and height in CSS pixels.
 * @returns {boolean} Whether the final client layout is available.
 */
function hasGuestSize([width, height]) {
    const size = client.clientWidth + 'x' + client.clientHeight + '@' + devicePixelRatio;

    return (
        Math.abs(innerWidth - width) <= 1 &&
        Math.abs(innerHeight - height) <= 1 &&
        !guest.busy &&
        !resizeFrame &&
        currentSize === size
    );
}

/**
 * Checks PMView's own full-screen command from both normal and maximized
 * windows. A viewport change must leave the image and restore position intact.
 * @param {import('playwright').Page} page Desktop containing the image.
 * @param {import('playwright').Frame} frame PMView document.
 * @param {string} original Initial image before any edit.
 */
async function checkPMViewScreen(page, frame, original) {
    const viewport = page.viewportSize();
    const workspace = page.locator('#workspace');
    const host = await frame.frameElement();
    const normal = await host.boundingBox();

    for (const maximized of [false, true]) {
        if (maximized) {
            const area = await workspace.boundingBox();

            await frame.locator('#maximize').click();
            await frame.waitForFunction(hasGuestSize, [area.width, area.height]);
        }

        const before = await host.boundingBox();

        await choose(frame, 'View', 'Full Screen');
        await frame.waitForFunction(() => guest.fullScreen && !guest.busy);

        for (const size of [{ width: 390, height: 690 }, viewport]) {
            await page.setViewportSize(size);

            const area = await workspace.boundingBox();

            await frame.waitForFunction(hasGuestSize, [area.width, area.height]);

            const view = await frame.evaluate(imagePlacement);

            assert.deepEqual(await host.boundingBox(), area);
            assert.deepEqual(view.displayed, view.destination);
        }

        await page.keyboard.press('Escape');
        await frame.waitForFunction(() => !guest.fullScreen && !guest.busy);
        await frame.waitForFunction(hasGuestSize, [before.width, before.height]);

        assert.deepEqual(await host.boundingBox(), before);

        if (maximized) {
            await frame.locator('#maximize').click();
            await frame.waitForFunction(hasGuestSize, [normal.width, normal.height]);
        }

        assert.deepEqual(await host.boundingBox(), normal);
        assert.ok((await frame.evaluate(bitmap)) === original, 'Full Screen changed the image');
    }
}

/**
 * Remembers the real browser pointer ID for an interrupted resize.
 * @param {HTMLIFrameElement} host Window whose grip will receive the press.
 */
function rememberResizePointer(host) {
    /** Records the grip and pointer for one real browser capture. */
    function remember(event) {
        host.testGrip = event.target;
        host.testPointer = event.pointerId;
    }

    host.parentElement.addEventListener('gotpointercapture', remember, { once: true });
}

/**
 * Ends a drag without an ordinary mouse release. The following real release
 * must leave the same final client size in place.
 * @param {HTMLIFrameElement} host Window holding pointer capture.
 * @param {string} reason Interruption to reproduce.
 */
function interruptResize(host, reason) {
    const grip = host.testGrip;
    const pointerId = host.testPointer;

    delete host.testGrip;
    delete host.testPointer;

    if (!host.resizing || !grip?.hasPointerCapture(pointerId)) {
        throw Error('Expected the desktop grip to hold pointer capture');
    }

    switch (reason) {
        case 'blur':
            window.dispatchEvent(new FocusEvent('blur'));

            break;

        case 'pointercancel':
            grip.dispatchEvent(new PointerEvent(reason, { pointerId }));

            break;

        case 'lostpointercapture':
            grip.releasePointerCapture(pointerId);

            break;

        default:
            throw Error('Unknown resize interruption ' + reason);
    }
}

/**
 * Watches the client size across a held grip, including pauses between moves.
 * @returns {() => string} Stops tracking and reports the first unexpected size change, if any.
 */
function watchPMViewResize() {
    const host = frameElement;
    const border = host.parentElement;

    let accepted = currentSize;
    let failure = '';

    /** Capture the previous step before the grip clears its stationary flag. */
    function sample() {
        if (!host.resizing || currentSize === accepted) {
            return;
        }

        if (!host.resizeSettled && !failure) {
            failure = 'Client changed from ' + accepted + ' to ' + currentSize + ' during motion';
        }

        accepted = currentSize;
    }

    border.addEventListener('pointermove', sample, true);

    /** Include the final move, which has no subsequent pointer motion. */
    return function finish() {
        border.removeEventListener('pointermove', sample, true);
        sample();

        return host.resizing ? failure : 'The grip lost capture before release';
    };
}

/**
 * Drags the desktop resize grip while the image stays at its natural size.
 * A moved image window can retain its existing pixels across every step.
 * @param {import('playwright').Frame} frame Independent PMView session.
 */
async function checkPMViewResize(frame) {
    const host = await frame.frameElement();
    const mouse = frame.page().mouse;
    // Pixel offsets hit the lower corner, right edge, bottom edge and corner again.
    const gestures = [
        [14, 14, 125, 62],
        [7, 70, 128, 0, 'pointercancel'],
        [70, 7, 0, 65, 'blur'],
        [4, 4, -42, -45, 'lostpointercapture'],
    ];
    const dragSteps = 5; // Give ResizeObserver several opportunities to fire.

    for (const [right, bottom, dx, dy, interruption] of gestures) {
        const bounds = await host.boundingBox();
        const x = bounds.x + bounds.width - right;
        const y = bounds.y + bounds.height - bottom;

        // The restored owner can still be measuring its client after File Open.
        await frame.waitForFunction(hasGuestSize, [bounds.width, bounds.height]);

        if (interruption) {
            await host.evaluate(rememberResizePointer);
        }

        await mouse.move(x, y);
        await mouse.down();

        const tracking = await frame.evaluateHandle(watchPMViewResize);

        if (!interruption) {
            // A stationary grip can repaint. Resume from that size on the same press.
            const halfX = Math.round(dx / 2);
            const halfY = Math.round(dy / 2);

            await mouse.move(x + halfX, y + halfY);
            await frame.waitForFunction(hasGuestSize, [
                bounds.width + halfX,
                bounds.height + halfY,
            ]);
        }

        await mouse.move(x + dx, y + dy, { steps: dragSteps });

        const failure = await tracking.evaluate((finish) => finish());

        await tracking.dispose();

        assert.equal(failure, '', interruption || 'Pause and resume');

        if (interruption) {
            await host.evaluate(interruptResize, interruption);
            await mouse.move(x + dx, y + dy);
            await frame.waitForFunction(hasGuestSize, [bounds.width + dx, bounds.height + dy]);

            assert.equal(await host.evaluate((node) => node.resizing), false);
        }

        await mouse.up();
        await frame.waitForFunction(hasGuestSize, [bounds.width + dx, bounds.height + dy]);

        const view = await frame.evaluate(imagePlacement);
        const [left, top, width, height] = view.destination;

        assert.deepEqual(view.displayed, view.destination);
        assert.deepEqual([width, height], [640, 420]);
        assert.ok(Math.abs(view.width - width - 2 * left) <= 1);
        assert.ok(Math.abs(view.height - height - 2 * top) <= 1);
    }
}

/**
 * Opens a separate PM session with the original File menu. Both startup
 * dialogs must belong to that session. Closing it leaves the original image.
 * @param {import('playwright').Page} page Offline desktop.
 * @param {import('playwright').Frame} frame Original guest window.
 */
async function checkPMViewWindow(page, frame) {
    const original = await frame.evaluate(bitmap);
    const title = await frame.evaluate(() => guest.title);
    const count = await page.locator('iframe').count();

    await frame.locator('#menus').getByRole('menuitem', { name: 'File', exact: true }).click();
    await frame.locator('.popup button[aria-haspopup]').filter({ hasText: /^New/ }).hover();
    await frame.locator('.popup button').filter({ hasText: 'PMView Window' }).click();
    await page.waitForFunction((n) => document.querySelectorAll('iframe').length === n + 1, count);

    const second = page.frames().at(-1);

    await second.waitForFunction(
        () => typeof guest !== 'undefined' && guest?.modal && guest.title === 'About PMView',
    );
    await selectStyle(second, 'warp3');
    await frame.locator('#frame.warp3').waitFor({ state: 'attached' });

    //the separately started Bitmap Viewer must keep its own style
    const independent = page
        .frames()
        .find((item) => item.parentFrame() && item !== frame && item !== second);

    if (independent) {
        assert.equal(await independent.locator('#stylePicker').inputValue(), 'warp4');
    }

    await selectStyle(second, 'warp4');
    await frame.locator('#frame.warp4').waitFor({ state: 'attached' });
    await second.locator('body').focus();

    // The About dialog groups the two order buttons separately from OK.
    const buttons = ['OK', 'Order now', 'How to order'];
    const focus = new Set();
    const dotted = 5; // PM mark flag after the rectangle and foreground color.
    const sides = 4; // One mark on each side of the focus rectangle.

    for (const caption of buttons) {
        await page.keyboard.press('Tab');

        const view = await second.evaluate(
            (index) => ({
                handle: guest.canvas.focus,
                edges: guest.canvas.marks.filter((mark) => mark[index]).length,
            }),
            dotted,
        );

        assert.equal(view.edges, sides, caption);
        assert.ok(view.handle && !focus.has(view.handle), caption);
        focus.add(view.handle);
    }

    await page.keyboard.press('Tab');
    assert.equal(await second.evaluate(() => guest.canvas.focus), [...focus][0]);
    await page.keyboard.press('Shift+Tab');
    assert.equal(await second.evaluate(() => guest.canvas.focus), [...focus].at(-1));
    await page.keyboard.press('Tab');
    await page.keyboard.press('Enter');
    await second.waitForFunction(() => guest.modal && guest.title === 'Tip of the Day');
    await clickLabel(second, 'Close');
    await second.waitForFunction(() => !guest.modal && !guest.busy);
    assert.equal(await second.evaluate(() => guest.code), -1);
    assert.ok(!(await second.evaluate(() => guest.title)).includes('.BMP'));

    await choose(second, 'File', /^Open/);
    await second.waitForFunction(
        () => guest.modal && !guest.busy && guest.canvas.runs.some((row) => row[3] === 'JULIA.BMP'),
    );

    assert.ok(await second.evaluate(completeFileDialog));
    await clickLabel(second, 'JULIA.BMP');
    await second.waitForFunction(() => !guest.busy);
    await clickLabel(second, 'Open');
    await second.waitForFunction(
        () => !guest.modal && !guest.busy && !guest.background && guest.title.includes('JULIA.BMP'),
    );
    await checkPMViewResize(second);
    await second.locator('#closeApp').click();
    await page.waitForFunction((n) => document.querySelectorAll('iframe').length === n, count);
    assert.equal(await frame.evaluate(() => guest.title), title);
    assert.ok((await frame.evaluate(bitmap)) === original);
}

/**
 * Closes both Help dialogs after Undo Crop. The desktop restores the owner
 * before the guest receives its final resize, so check both transitions.
 * @param {import('playwright').Frame} frame PMView application session.
 * @param {string} original Displayed bitmap before changing the selection.
 */
async function checkPMViewInformation(frame, original) {
    const host = await frame.frameElement();
    const bounds = await host.boundingBox();
    const placement = await frame.evaluate(imagePlacement);

    for (const [caption, title] of [
        ['About PMView', 'About PMView'],
        ['System Info', 'System Information'],
    ]) {
        await choose(frame, 'Help', caption);
        await frame.waitForFunction(() => guest.modal && !guest.busy);

        assert.equal(await frame.evaluate(() => guest.title), title);

        await frame.locator('#closeApp').click();
        await frame.waitForFunction(
            () => !guest.modal && !guest.busy && guest.title.includes('SPIRAL.BMP'),
        );
        await checkRestoredOwner(frame.page());
        await frame.waitForFunction(hasGuestSize, [bounds.width, bounds.height]);

        assert.equal(await frame.evaluate(() => guest.code), -1, title);
        assert.deepEqual(await host.boundingBox(), bounds, title);
        assert.deepEqual(await frame.evaluate(imagePlacement), placement, title);
        assert.ok(await frame.locator('#bitmap').isVisible(), title);
        assert.ok((await frame.evaluate(bitmap)) === original, title + ' changed the image');
    }
}

/**
 * Measures the gap between the rendered caption and accelerator, excluding CSS padding.
 * @param {HTMLSpanElement} shortcut Accelerator in the current PM menu row.
 * @returns {number} Horizontal gap in CSS pixels.
 */
function shortcutGap(shortcut) {
    const range = document.createRange();
    const caption = shortcut.previousElementSibling;

    range.selectNodeContents(shortcut);

    return range.getBoundingClientRect().left - caption.getBoundingClientRect().right;
}

/**
 * Checks the PMView cascades after the guest installs its shortcuts.
 * Moving to a sibling must dismiss the cascade without stopping the guest.
 * @param {import('playwright').Frame} frame Active PMView document.
 */
async function checkPMViewSubmenus(frame) {
    const headings = frame.locator('#menus');
    const parent = frame.locator('.popup').first();
    const child = frame.locator('.popup').nth(1);
    const cases = [
        ['File', 'Next/Previous', 'Previous', 'PgUp', 'Open...'],
        ['Edit', 'Paste', 'As Selection', 'Ctrl+V', 'Copy'],
        ['View', 'Page', 'Previous', 'Alt+PgUp', 'Zoom to Fit'],
        ['View', 'Zoom', '1:1 (100%)', 'Ctrl+1', 'Zoom to Fit'],
    ];

    await choose(frame, 'Edit', /^Copy/);
    await frame.waitForFunction(() => !menu && !guest.busy);

    for (const [heading, branch, caption, key, sibling] of cases) {
        await headings.getByRole('menuitem', { name: heading, exact: true }).click();

        if (heading === 'Edit') {
            assert.equal(
                await parent.locator(':scope > :last-child').getAttribute('aria-label'),
                'Crop',
            );
        }

        await parent.getByRole('menuitem', { name: branch, exact: true }).hover();

        const row = child.locator('button[aria-label="' + caption + '"]');
        const shortcut = row.locator('.shortcut');

        assert.equal(await shortcut.textContent(), key);

        assert.ok((await shortcut.evaluate(shortcutGap)) > 0, branch + ' overlaps ' + caption);

        await parent.locator('button[aria-label="' + sibling + '"]').hover();
        await child.waitFor({ state: 'detached' });
        await frame.page().keyboard.press('Escape');
        await parent.waitFor({ state: 'detached' });

        assert.equal(await frame.evaluate(() => guest.code), -1, branch);
    }
}

/**
 * Applies Negative, checks the dynamic Undo caption and verifies exact restoration.
 * Checks the initial Selection Info state and both radio captions, then commits Solarize.
 */
async function pmview(page, frame) {
    const original = await frame.evaluate(bitmap);
    const view = await frame.evaluate(imagePlacement);

    //fractional display scaling must keep the same guest coordinates
    assert.deepEqual([view.width, view.height], [640, 409]);
    assert.deepEqual(view.destination, [8, 0, 624, 409]);
    assert.deepEqual(view.displayed, view.destination);

    const bar = frame.locator('#menus');
    const help = bar.getByRole('menuitem', { name: 'Help', exact: true });
    const right = await bar.evaluate((item) => item.getBoundingClientRect().right);

    assert.equal(await help.evaluate((item) => item.getBoundingClientRect().right), right);

    await checkPMViewScreen(page, frame, original);
    await interruptSelection(frame, original);
    await checkPMViewSubmenus(frame);
    await selectionInfoItem(frame, true);
    assert.equal(await frame.locator('.pmTool:visible').count(), 0);
    await page.keyboard.press('Escape');
    await page.keyboard.press('Escape');

    await page.keyboard.press('F10');
    await frame.locator('.popup button:focus').waitFor();
    await page.keyboard.press('ArrowRight');
    await frame.locator('.popup').nth(1).locator('button:focus').waitFor();
    await page.keyboard.press('Escape');
    await frame.locator('.popup button[aria-haspopup]:focus').waitFor();
    await page.keyboard.press('Escape');

    await checkPMViewWindow(page, frame);
    await checkPMViewHelp(frame);
    await checkPMViewDialogs(frame);
    await checkPMViewCopy(frame);
    await checkPMViewConversion(frame);
    await checkPMViewFiles(frame, original);
    await checkPMViewSelection(frame, original);

    await checkPMViewInformation(frame, original);

    await choose(frame, 'Color', 'Negative');
    await frame.waitForFunction(() => !guest.busy);
    assert.ok((await frame.evaluate(bitmap)) !== original);

    await choose(frame, 'Edit', /^Undo Negative/);
    await frame.waitForFunction(() => !guest.busy);
    assert.ok((await frame.evaluate(bitmap)) === original);

    await choose(frame, 'Color', 'Solarize');
    await frame.waitForFunction(() => guest.modal && !guest.busy && !guest.background);
    assert.ok((await frame.evaluate(clientText)).includes('Darken'));

    await switchDialog(page);
    await dragAcrossButtons(page, frame);

    const dark = await previewBitmap(frame);

    assert.ok(dark !== original);
    await clickLabel(frame, 'Brighten');

    // The controls can respond before PMView publishes its new preview.
    await frame.waitForFunction(() => !guest.busy && !guest.background);

    const bright = await previewBitmap(frame);

    assert.ok(bright !== dark && bright !== original);
    await clickLabel(frame, 'Cancel');
    await frame.waitForFunction(() => !guest.modal && !guest.busy);
    await checkRestoredOwner(page);
    assert.ok((await frame.evaluate(bitmap)) === original);

    await choose(frame, 'Color', 'Solarize');
    await frame.waitForFunction(() => guest.modal && !guest.busy);
    await clickLabel(frame, 'Brighten');
    await frame.waitForFunction(() => !guest.busy);
    await clickLabel(frame, 'OK');
    await frame.waitForFunction(() => !guest.modal && !guest.busy);
    await checkRestoredOwner(page);
    assert.ok((await frame.evaluate(bitmap)) === bright);
}

/**
 * Observes the size of the kit on its way to a new IDE session. The
 * dedicated compiler worker takes ownership of the buffer immediately.
 */
function observeVPKit() {
    window.addEventListener('message', recordKitSize);

    /**
     * Records the kit size before the IDE transfers its buffer to the worker.
     * @param {MessageEvent} event Launch message from the desktop.
     */
    function recordKitSize({ data }) {
        if (data?.type === 'start' && data.key === 'vpIDE') {
            window.testVPKitBytes = data.kit.byteLength;
        }
    }
}

/**
 * Reopens the IDE on this desktop. The second launch must reuse a prepared
 * kit even when the first launch had to compile the bundled PMApp sources.
 * @param {import('playwright').Page} page Offline desktop.
 * @param {import('playwright').Frame} frame IDE that launched the preview.
 * @param {import('playwright').Frame} preview Application built in the IDE.
 */
async function reopenVP(page, frame, preview) {
    const original = await frame.evaluate(() => window.testVPKitBytes);

    assert.ok(original > 0);

    await Promise.all([
        page.waitForEvent('framedetached', (current) => current === preview),
        preview.locator('#closeApp').click(),
    ]);
    await Promise.all([
        page.waitForEvent('framedetached', (current) => current === frame),
        frame.locator('#closeApp').click(),
    ]);

    await page.locator('#start').click();
    await page.locator('#showDesktop').click();

    const [reopened] = await Promise.all([
        page.waitForEvent('frameattached'),
        page.locator('#vpShortcut').click(),
    ]);

    await reopened.locator('#vio').filter({ hasText: 'MAIN.PAS' }).waitFor({ timeout: 75000 });

    const size = await reopened.evaluate(() => window.testVPKitBytes);
    const screen = reopened.locator('#vio');

    assert.ok(size > 0 && size <= 8 * 1024 * 1024 && size <= original);
    assert.ok((await screen.textContent()).includes('MAIN.PAS'));

    await screen.focus();
    await checkFailedBuild(reopened);
    await screen.press('Space');
    await screen.press('Alt+x');
    await reopened.waitForFunction(
        () => document.querySelector('#vio').textContent.includes('modified. Save?'),
        null,
        { timeout: 8000 },
    );
    await screen.press('Escape');
    await screen.press('F2');

    await Promise.all([
        page.waitForEvent('framedetached', {
            predicate: (current) => current === reopened,
            timeout: 8000,
        }),
        screen.press('Alt+x'),
    ]);
}

/**
 * Exercises a compiler diagnostic in a fresh private session. Correct the
 * sample and verify that a second build uses the same working editor.
 * @param {import('playwright').Frame} frame Reopened Virtual Pascal IDE.
 */
async function checkFailedBuild(frame) {
    const screen = frame.locator('#vio');

    await screen.press('x');
    await screen.press('F9');
    await frame.waitForFunction(() => !terminalWindow.pending);
    await screen.filter({ hasText: /Error 36: BEGIN expected/ }).waitFor();
    assert.match(await screen.textContent(), /Error 36: BEGIN expected/);
    assert.equal(await screen.getAttribute('aria-busy'), null);

    await screen.press('Escape');
    await screen.press('Control+Home');
    await screen.press('Delete');
    await checkMake(frame);
    await screen.press('Escape');
    await frame.waitForFunction(() => !terminalWindow.pending);
}

/**
 * Checks the actual VP2 cells after a resize. Individual menu mnemonics share
 * the same gray background as their labels, including at fractional zoom.
 * @returns {boolean} All cells fit and the menu and status backgrounds are solid.
 */
function vioGridFits() {
    const screen = document.querySelector('#vio');
    const layer = screen.querySelector('canvas');
    const rows = screen.textContent.split('\n');
    const area = screen.parentElement;

    if (
        layer?.width !== 80 ||
        layer.height !== 25 ||
        rows.length !== layer.height ||
        rows.some((line) => line.length !== layer.width) ||
        screen.clientWidth > area.clientWidth + 1 ||
        screen.clientHeight > area.clientHeight + 1
    ) {
        return false;
    }

    for (const index of [0, layer.height - 1]) {
        const pixels = layer.getContext('2d').getImageData(0, index, layer.width, 1).data;

        if (!pixels.every((value, i) => value === (i % 4 === 3 ? 255 : 170))) {
            return false;
        }
    }

    return true;
}

/**
 * Exercises a synchronous Make while the desktop continues to accept input.
 * @param {import('playwright').Frame} frame Virtual Pascal terminal.
 */
async function checkMake(frame) {
    const screen = frame.locator('#vio');
    const task = frame.page().locator('#tasks button').last();

    await screen.press('F9');
    await frame.locator('#vio[aria-busy="true"]').waitFor();
    await task.filter({ hasText: /^VP · / }).waitFor();
    assert.match(await screen.textContent(), /Compiling\.\.\./);

    await screen.press('Escape');
    await screen.press('x');
    await frame.waitForFunction(() => !terminalWindow.pending);
    await frame.page().waitForFunction(() => !document.querySelector('#tasks button[aria-busy]'));

    //the compiler can return before the IDE's next timed poll shows its result
    await screen.filter({ hasText: /Success\./ }).waitFor();
    assert.match(await screen.textContent(), /Success\./);
    assert.equal(await screen.getAttribute('aria-busy'), null);
}

/**
 * Saves an edit in VP2, compiles the sample and launches the built LX in a new frame.
 */
async function vpIDE(page, frame) {
    const screen = frame.locator('#vio');
    const original = await screen.textContent();

    for (const full of [true, false]) {
        await frame.locator('#maximize').click();
        await frame.waitForFunction(
            (expected) => document.querySelector('#frame').classList.contains('full') === expected,
            full,
        );
        await frame.waitForFunction(vioGridFits, null, { timeout: 5000 });
        assert.equal(await screen.textContent(), original);
    }

    await screen.focus();
    await screen.press('Space');
    await screen.press('F2');
    await frame.waitForFunction(() => !terminalWindow.pending);

    //the IDE keeps its saved source in a worker and uses the desktop download path
    await frame.locator('#system').click();

    const [source] = await Promise.all([
        page.waitForEvent('download'),
        frame
            .locator('.popup button')
            .filter({ hasText: /^Export saved MAIN\.PAS/ })
            .click(),
    ]);

    assert.equal(source.suggestedFilename(), 'MAIN.PAS');
    assert.match(fs.readFileSync(await source.path(), 'utf8'), /program Coast;/i);

    await screen.focus();
    await checkMake(frame);

    await screen.press('Enter');

    const [preview] = await Promise.all([
        page.waitForEvent('frameattached'),
        screen.press('Control+F9'),
    ]);

    await preview.locator('#title').filter({ hasText: 'Afterglow' }).waitFor();

    const pane = preview.locator('#filePane');
    const trackpadStep = 3; // Small vertical wheel delta in CSS pixels.

    await pane.waitFor();

    // The graphical program has no scrollbars. A wheel event must leave
    // the drawing intact and the next pointer action must reach the guest.
    const coast = await pane.screenshot();

    await pane.hover();
    await page.mouse.wheel(0, trackpadStep);
    await preview.evaluate(() => new Promise((resolve) => requestAnimationFrame(resolve)));
    assert.ok(coast.equals(await pane.screenshot()), 'wheel changed the unscrollable preview');

    await pane.click();
    assert.ok(
        !coast.equals(await pane.screenshot()),
        'preview stopped accepting input after scrolling',
    );

    await reopenVP(page, frame, preview);
}

/**
 * Checks the bilingual PMApp note before the first build replaces it with output.
 * @param {import('playwright').Page} page Pascal playground with the bundled Afterglow preview.
 */
async function checkPMAppNote(page) {
    const picker = page.locator('#language');
    const note = page.locator('#log .sample-note');
    const samples = page.locator('#example option');
    const consoleSample = page.locator('#example option[value="CONSOLE"]');

    await note.waitFor();
    await page.locator('#run:enabled').waitFor();

    const english = await note.innerText();

    assert.ok(english.includes('I wrote PMApp'));
    assert.ok(english.includes('TView.WMMouseMove'));
    assert.ok(english.includes('COAST.EXE'));
    assert.equal(await samples.filter({ hasText: 'PMApp' }).count(), 3);
    assert.doesNotMatch(await consoleSample.textContent(), /PMApp/);

    await picker.selectOption('de');

    const german = await note.innerText();

    assert.ok(german.includes('Ich habe PMApp'));
    assert.ok(german.includes('TView.WMMouseMove'));
    assert.ok(german.includes('COAST.EXE läuft'));
    assert.match(
        await page.locator('#status').innerText(),
        /^(Compiler (wird vorbereitet…|bereit)|Units erstellen · \d+ · \w+ · \d+ s)$/,
    );

    const size = page.viewportSize();

    try {
        await page.setViewportSize({ width: 390, height: 844 });

        const fits = await page
            .locator('#log, #reset, #run')
            .evaluateAll((controls) =>
                controls.every(
                    (control) =>
                        control.scrollWidth <= control.clientWidth + 1 &&
                        control.scrollHeight <= control.clientHeight + 1,
                ),
            );

        assert.ok(fits, 'PMApp note and editor controls must fit in German');
    } finally {
        await page.setViewportSize(size);
    }

    await picker.selectOption('en');

    assert.equal(await note.innerText(), english);
    assert.match(
        await page.locator('#status').innerText(),
        /^(Preparing compiler…|Compiler ready|Building units · \d+ · \w+ · \d+ s)$/,
    );
}

/**
 * Runs each Pascal sample, toggles the PM greeting and checks console output.
 * @param {import('playwright').Page} page Pascal editor and build controls.
 * @param {import('playwright').Frame} frame Embedded program preview.
 */
async function playground(page, frame) {
    assert.deepEqual(await page.locator('#theme option').allTextContents(), webStyles);

    //a cached playground may still request the retired Browser style
    await page.locator('#theme').selectOption('ecs');
    await frame.locator('#frame.ecs').waitFor();
    await page.evaluate(() => tellPreview({ type: 'theme', theme: 'native' }));
    await frame.locator('#frame.warp4').waitFor();
    assert.equal(await frame.locator('#stylePicker').inputValue(), 'warp4');
    await page.locator('#theme').selectOption('warp4');

    await checkPMAppNote(page);

    const startX = 130;
    const endX = 242;
    const startY = 105;
    const examples = page.locator('#example');
    const client = frame.locator('#filePane');
    const sky = await frame.evaluate(() => JSON.stringify(guest.canvas.marks));

    await client.click({ position: { x: startX, y: startY } });

    const pane = await client.boundingBox();
    const row = pane.y + startY;
    const clicked = await frame.evaluate(() => JSON.stringify(guest.canvas.marks));

    assert.notEqual(clicked, sky);

    //allow the long compiler timeout only for building a program
    const motionTimeout = { timeout: 10000 };

    await page.mouse.move(pane.x + startX, row);
    await page.mouse.down();

    try {
        await page.mouse.move(pane.x + endX, row);
        await frame.waitForFunction(
            (original) => JSON.stringify(guest.canvas.marks) !== original,
            clicked,
            motionTimeout,
        );
        await page.mouse.move(pane.x + startX, row);
        await frame.waitForFunction(
            (original) => JSON.stringify(guest.canvas.marks) === original,
            clicked,
            motionTimeout,
        );
    } finally {
        await page.mouse.up();
    }

    const source = page.locator('#source');
    const original = await source.inputValue();

    assert.ok(original.includes('$251752'));

    await source.fill(original.replace('$251752', '$092E54'));
    await source.press('Control+Enter');
    await page.waitForFunction(
        () => document.querySelector('#download:enabled, #status.error') !== null,
    );

    assert.equal(
        await page.locator('#download').isEnabled(),
        true,
        await page.locator('#log').textContent(),
    );

    assert.equal(await page.locator('#log .sample-note').count(), 0);
    assert.ok((await page.locator('#log').textContent()).includes('Virtual Pascal'));

    await examples.selectOption('LIFE');
    await frame.waitForFunction(() => guest?.title?.includes('Life') && !guest.busy);

    const board = await frame.evaluate(() => JSON.stringify(guest.canvas.marks));

    await clickLabel(frame, 'Next generation');
    assert.notEqual(await frame.evaluate(() => JSON.stringify(guest.canvas.marks)), board);

    await clickLabel(frame, 'Reset');
    assert.equal(await frame.evaluate(() => JSON.stringify(guest.canvas.marks)), board);

    await examples.selectOption('HELLO');
    await frame.waitForFunction(() => guest?.title?.includes('Hello World') && !guest.busy);
    await frame.locator('#filePane').click({ position: { x: 130, y: 105 } });
    assert.ok((await frame.evaluate(clientText)).includes('Hallo Welt!'));

    await examples.selectOption('CONTROLS');
    await frame.waitForFunction(() => guest?.title === 'PM Controls 1.0' && !guest.busy);
    await checkPascalMenus(frame);
    await checkPascalControls(frame);

    await examples.selectOption('CONSOLE');
    await frame.locator('#console').getByText('Hello World!').waitFor();

    if (online) {
        await checkCompilerCache(page);
    }
}

/**
 * Checks the guest-built action bar, its disabled command, both halves of
 * a conditional cascade and dismissal of a regular submenu by keyboard.
 * @param {import('playwright').Frame} frame Live PM Controls preview.
 */
async function checkPascalMenus(frame) {
    const page = frame.page();
    const bar = frame.locator('#menus');
    const heading = bar.getByRole('menuitem', { name: 'Menu tests' });
    const toggle = frame.locator('.popup button[aria-label="Check mark"]');
    const action = frame.locator('.popup button.conditional');

    await heading.click();
    assert.equal(await toggle.getAttribute('aria-checked'), 'true');
    assert.ok(await frame.locator('.popup button[aria-label="Disabled item"]').isDisabled());
    assert.equal(await frame.locator('.popup hr').count(), 1);

    await toggle.click();
    assert.ok((await frame.evaluate(clientText)).includes('Menu check mark: off'));
    await heading.click();
    assert.equal(await toggle.getAttribute('aria-checked'), null);
    await toggle.click();
    assert.ok((await frame.evaluate(clientText)).includes('Menu check mark: on'));

    await heading.click();
    await action.click();
    assert.ok((await frame.evaluate(clientText)).includes('Menu: first command (default)'));

    await heading.click();

    const arrow = await action.locator('canvas.cascadeArrow').boundingBox();

    await page.mouse.click(arrow.x + arrow.width / 2, arrow.y + arrow.height / 2);
    assert.equal(await frame.locator('.popup .defaultItem').textContent(), 'First command');
    await frame.locator('.popup button[aria-label="Second command"]').click();
    assert.ok((await frame.evaluate(clientText)).includes('Menu: second command'));

    await heading.click();
    await page.keyboard.press('s');
    await frame.locator('.popup button[aria-label="Font..."]').waitFor();
    await page.keyboard.press('Escape');
    await page.keyboard.press('Escape');
    await frame.locator('.popup').waitFor({ state: 'hidden' });
    assert.ok((await frame.evaluate(clientText)).includes('Menu: second command'));

    await bar.getByRole('menuitem', { name: 'Help' }).click();
    await frame.locator('.popup button[aria-label="How to test menus"]').click();
    await frame.waitForFunction(() => guest.modal && !guest.busy);
    await page.keyboard.press('Escape');
    await frame.waitForFunction(() => !guest.modal && guest.title === 'PM Controls 1.0');
    await frame.locator('.popup').waitFor({ state: 'hidden' });
    await clickLabel(frame, 'Push button');
    assert.ok((await frame.evaluate(clientText)).includes('Push button: default action'));
}

/**
 * Reports when the guest list has reached its last visible row.
 * @returns {boolean} Whether the bottom of the list is visible.
 */
function listAtBottom() {
    const node = document.querySelector('#filePane select.pmField[size]');

    return node.scrollTop >= node.scrollHeight - node.clientHeight;
}

/**
 * Checks a permanent PM list bar, including the disabled case. Moving the
 * viewport with an arrow must leave the selected item alone.
 * @param {import('playwright').Frame} frame Guest with a WC_LISTBOX.
 * @param {boolean} overflow Whether more items exist below the visible rows.
 */
async function checkListArrow(frame, overflow) {
    const panel = frame.locator('#filePane');
    const bar = panel.locator('canvas.pmListBar');
    const list = panel.locator('select.pmField[size]');
    const arrowInset = 5; // CSS pixels from the bottom, inside the down arrow.
    const top = 0; // The samples initially show their first item.

    await checkChoiceSurface(bar);
    await checkChoiceSurface(panel.locator('canvas.pmChoiceRows'));

    const box = await bar.boundingBox();
    const layout = await list.evaluate((node) => {
        const field = guest.canvas.fields.find(
            (item) => String(item.handle) === node.dataset.handle,
        );
        const rows = node.parentElement.querySelector('canvas.pmChoiceRows');
        const scroll = node.parentElement.querySelector('canvas.pmListBar');

        return {
            left: node.offsetLeft,
            width: node.offsetWidth,
            top: node.offsetTop,
            outerHeight: node.offsetHeight,
            expectedRows: field.rows,
            expectedBar: field.bar,
            inside: node.offsetLeft + node.clientLeft,
            insideWidth: node.clientWidth,
            rowLeft: rows.offsetLeft,
            rowWidth: rows.offsetWidth,
            barLeft: scroll.offsetLeft,
            barWidth: scroll.offsetWidth,
            barTop: scroll.offsetTop,
            barHeight: scroll.offsetHeight,
            height: node.clientHeight,
            row: node.options[0].offsetHeight,
            extent: node.scrollHeight,
            offset: node.scrollTop,
            selected: node.selectedIndex,
        };
    });

    assert.equal(layout.left, layout.expectedRows.x);
    assert.equal(layout.top, layout.expectedRows.y);
    assert.equal(layout.width, layout.expectedRows.width);
    assert.equal(layout.outerHeight, layout.expectedRows.height);
    assert.equal(layout.rowLeft, layout.inside);
    assert.equal(layout.rowWidth, layout.insideWidth);
    assert.equal(layout.barLeft, layout.expectedBar.x);
    assert.equal(layout.barTop, layout.expectedBar.y);
    assert.equal(layout.barWidth, layout.expectedBar.width);
    assert.equal(layout.barHeight, layout.expectedBar.height);
    assert.ok(layout.row > 0);
    assert.equal(layout.height % layout.row, 0, 'Only complete text rows should fit');
    assert.equal(layout.extent > layout.height, overflow);
    assert.equal(layout.offset, top);

    await bar.click({ position: { x: box.width / 2, y: box.height - arrowInset } });

    const first = await list.evaluate((node) => node.scrollTop);

    assert.equal(first, overflow ? layout.row : top);
    assert.equal(await list.evaluate((node) => node.selectedIndex), layout.selected);

    if (overflow) {
        await bar.hover();
        await frame.page().mouse.wheel(0, layout.extent);
        await frame.waitForFunction(listAtBottom);

        assert.equal(await list.evaluate((node) => node.selectedIndex), layout.selected);
    }
}

/**
 * Opens the original self-extractor via the offline file chooser or the
 * loopback server's catalog. Check that the wizard is centered. Go back
 * from the license page without accepting terms and confirm only the exit.
 * @param {import('playwright').Page} page Disposable local browser context.
 */
async function warpIN(page) {
    const file = 'warpin-1-0-26.zip';
    const expected = '87f68e4cce4a8a6d87505b7f90ed1c5b7dddfdf72a8e2cc0f8a9378d0b9b2199';
    const data = fs.readFileSync(path.join(process.env.PMANYWHERE_TEST_WARPIN, file));
    const startupTimeout = 90000; // Milliseconds for cold guest decompression and splash timers.
    const rounding = 1; // One CSS pixel for opposite edges rounded to device pixels.

    assert.equal(createHash('sha256').update(data).digest('hex'), expected);

    if (online) {
        await page.locator('#start').click();
        await page.locator('#sharedDrive').click();
        await page.locator('#systemGet').waitFor();
    }

    const [frame] = await Promise.all([
        page.waitForEvent('frameattached'),
        online
            ? page.locator('#systemGet').click()
            : page
                  .locator('#file')
                  .setInputFiles({ name: file, mimeType: 'application/zip', buffer: data }),
    ]);

    /**
     * Waits for guest text on a stable page before dispatching any clicks.
     * @param {string} text Visible phrase in the expected prompt.
     */
    async function shown(text) {
        await frame.waitForFunction(
            /**
             * Checks the current paint runs after the guest finishes a startup slice.
             * @param {string} phrase Expected text in the guest window.
             * @returns {boolean} Whether the guest has painted the requested page.
             */
            (phrase) =>
                typeof guest !== 'undefined' &&
                !guest?.busy &&
                guest?.canvas?.runs
                    .map((run) => run[3])
                    .join('')
                    .includes(phrase),
            text,
            { timeout: startupTimeout },
        );
    }

    const welcome = 'Welcome to WarpIN!';

    await shown(welcome);

    const host = await frame.frameElement();
    const area = await page.locator('#workspace').boundingBox();

    await page.waitForFunction(
        /**
         * Compares the frame center with the workspace center after the splash closes.
         * @param {object} geometry Frame element, workspace bounds and CSS pixel tolerance.
         * @returns {boolean} Whether both center coordinates match within that tolerance.
         */
        ({ host, area, rounding }) => {
            const box = host.getBoundingClientRect();

            return (
                Math.abs(box.x - area.x + (box.width - area.width) / 2) <= rounding &&
                Math.abs(box.y - area.y + (box.height - area.height) / 2) <= rounding
            );
        },
        { host, area, rounding },
    );
    await clickLabel(frame, 'Next \x10');
    await shown('GNU GENERAL PUBLIC LICENSE');
    await clickLabel(frame, '\x11 Back');
    await shown(welcome);
    await clickLabel(frame, 'Cancel');
    await shown('Are you sure you wish');

    const closed = page.waitForEvent('framedetached', (removed) => removed === frame);

    await clickLabel(frame, 'Yes');
    await closed;
}

/**
 * Opens an installed object from Start, even if a window covers the desktop icon.
 * @param {import('playwright').Page} page Active offline desktop.
 * @param {string} name Registered program title.
 */
async function openInstalledShortcut(page, name) {
    await page.locator('#start').click();
    await page.locator('#installedPrograms').getByText(name, { exact: true }).click();
}

/**
 * Opens CMD.EXE on the active application's drive, runs a second PM guest,
 * then reopens Shared C: to check persistence and workspace isolation.
 */
async function workspacePrompt(page, frame) {
    const timeout = 60000; // Cold offline VP compilation and first guest startup in milliseconds.
    const terminal = page.locator('.vioWindow > iframe');
    const screen = terminal.contentFrame().locator('#vio');
    const greeting = 'Type HELP for commands';
    const lonePrompt = 1; // The last window attached to the departed PM owner.

    page.setDefaultTimeout(timeout);

    /** Sends one guest command via the VIO keyboard, including spaces. */
    async function enter(line) {
        await screen.pressSequentially(line);
        await screen.press('Enter');
    }

    /** Reopens the shared drive without requiring an installed shortcut. */
    async function sharedPrompt() {
        await page.locator('#start').click();
        await page.locator('#sharedDrive').click();
        await page.locator('#systemPrompt').click();
        await screen.filter({ hasText: greeting }).waitFor();
    }

    await frame.locator('#system').click();
    await frame.locator('.popup button').filter({ hasText: 'Command prompt' }).click();
    await screen.filter({ hasText: greeting }).waitFor();
    await enter('dir');
    await screen.filter({ hasText: 'BITMAP.EXE' }).waitFor();
    await enter('echo PRIVATE>LOCAL.TXT');

    const [child] = await Promise.all([page.waitForEvent('frameattached'), enter('bitmap')]);

    await child.waitForFunction(() => typeof guest !== 'undefined' && guest?.title && !guest.busy);
    await child.locator('#system').dblclick();
    await screen.waitFor();
    await enter('type local.txt');
    await screen.filter({ hasText: /PRIVATE[\s\S]*PRIVATE/ }).waitFor();
    await enter('exit');
    await terminal.waitFor({ state: 'detached' });
    await frame.locator('#system').click();
    await frame.locator('.popup button').filter({ hasText: 'Command prompt' }).click();
    await screen.filter({ hasText: greeting }).waitFor();

    //the owner can exit before the last window using this drive
    const tasks = page.locator('#tasks button');

    await tasks.first().click();
    await frame.locator('#system').dblclick();
    await page.waitForFunction(
        (count) => document.querySelectorAll('#tasks button').length === count,
        lonePrompt,
    );
    await enter('type local.txt');
    await screen.filter({ hasText: 'PRIVATE' }).waitFor();
    await enter('exit');
    await terminal.waitFor({ state: 'detached' });

    await sharedPrompt();
    await enter('dir');
    await screen.filter({ hasText: 'CONFIG.SYS' }).waitFor();

    assert.doesNotMatch(await screen.textContent(), /LOCAL\.TXT|BITMAP\.EXE/);

    await enter('echo SHARED>CHECK.TXT');
    await enter('exit');
    await terminal.waitFor({ state: 'detached' });
    await page.waitForFunction(async () => (await workplaceStorage(false)).revision > 0);
    await page.reload();
    await page.locator('#vpShortcut').waitFor();
    await sharedPrompt();
    await enter('type check.txt');
    await screen.filter({ hasText: 'SHARED' }).waitFor();

    const session = terminal.contentFrame();
    const revision = await page.evaluate(async () => (await workplaceStorage(false)).revision);

    await enter('echo UNSAVED>CHECK.TXT');
    await session.locator('#system').click();
    await session.locator('.popup button').filter({ hasText: 'End session' }).click();
    await session.locator('#endSession button[value="end"]').click();
    await terminal.waitFor({ state: 'detached' });
    await page.waitForFunction(() => !document.querySelector('#sharedDrive').disabled);

    assert.equal(
        await page.evaluate(async () => (await workplaceStorage(false)).revision),
        revision,
    );

    await sharedPrompt();
    await enter('type check.txt');
    await screen.filter({ hasText: 'SHARED' }).waitFor();
    await session.locator('#system').dblclick();
    await terminal.waitFor({ state: 'detached' });
    await page.waitForFunction(
        async (saved) => (await workplaceStorage(false)).revision > saved,
        revision,
    );
}

/**
 * Installs a real WPI through the guest's own file association, reloads
 * the desktop and uses the installer-created VIO program shortcut. On
 * loopback only, request the original package through the catalog.
 * @param {import('playwright').Page} page Disposable local browser context.
 */
async function warpINWorkplace(page) {
    const fixtures = {
        'WARPIN.EXE': '34d0b4ed49d202add20b3a4c58377352b8768e437100abdf07393fac2394bc5b',
        'WPIRTL.DLL': '2824232892b1e7096cdd160c15dd7850b2a7e0532e3a64427f9f598d16c29764',
        'WARPIN.HLP': 'c87e594a05d37d5fd24317bb93c8bdefb392244418b439bda3ce4ec120c87414',
        'WARPIN.TMF': '7634bed02b5b19e0c8d99c76b3d3f7c1befec0ac1ee2c7e94e775d21bffebf5d',
        'WIC.EXE': '8885b4edca2804b6316aaa51c52c07b7fd6168f44fd338a897de47b775c6a426',
        '4os2_5.00.0.wpi': '5acb2ae5d456ae0f0cf5f680581493224d90094ccba4dac83d4daa1cd6599fc4',
    };
    const shell = '4OS/2 (Window)';
    const slowGuest = 90000; // Milliseconds for cold Wasm startup and guest disk operations.
    const euro = 0xd5; // CP850 with the Warp Euro update.

    /** Verifies each original before presenting it to the browser's file picker. */
    function fixtureFile([name, hash]) {
        const buffer = fs.readFileSync(path.join(process.env.PMANYWHERE_TEST_WARPIN, name));

        assert.equal(createHash('sha256').update(buffer).digest('hex'), hash);

        return { name, buffer, mimeType: 'application/octet-stream' };
    }

    const source = Object.entries(fixtures)
        .filter(([name]) => !online || !name.endsWith('.wpi'))
        .map(fixtureFile);
    const list = page.locator('#systemFiles');
    const installed = page.locator('#installedShortcuts');

    page.setDefaultTimeout(slowGuest);

    /** Opens the desktop picker and waits for the idle OS/2 inspector. */
    async function manage() {
        await page.locator('#start').click();
        await page.locator('#sharedDrive').click();
        await page.waitForFunction(() => !document.querySelector('#systemImport').disabled);
        assert.equal(await page.locator('#systemCommands').count(), 0);
    }

    /** Chooses one guest file using the standard Open action. */
    async function open(file) {
        await list.selectOption('C:\\' + file);

        const [frame] = await Promise.all([
            page.waitForEvent('frameattached'),
            page.locator('#systemOpen').click(),
        ]);

        return frame;
    }

    /** Clicks a painted button only after the requested guest page appears. */
    async function press(frame, phrase, button) {
        /** Waits for a complete guest turn and the target page's text. */
        function pageVisible(text) {
            return (
                typeof guest !== 'undefined' &&
                !guest?.busy &&
                guest?.canvas?.runs
                    .map((run) => run[3])
                    .join('')
                    .includes(text)
            );
        }

        await frame.waitForFunction(pageVisible, phrase);
        await clickLabel(frame, button);
    }

    await manage();
    await page.locator('#systemInputs').setInputFiles(source);

    await list.selectOption('C:\\WIC.EXE');
    await page.locator('#systemName').fill('Installer command line');
    await page.locator('#systemRegister').click();
    await installed
        .getByText('Installer command line', { exact: true })
        .waitFor({ state: 'attached' });

    const priorRevision = await page.evaluate(async () => (await workplaceStorage(false)).revision);
    const setup = await open('WARPIN.EXE');

    await press(setup, 'registered as the active WarpIN installation', 'Yes');
    await press(setup, 'Workplace Shell folder and objects', 'OK');
    await page.waitForFunction(
        async (before) => (await workplaceStorage(false)).revision > before,
        priorRevision,
    );

    const database = installed.getByText('WarpIN', { exact: true });

    assert.equal(await database.count(), 0);
    await manage();

    /** Downloads the WPI on request and waits for its registered handler. */
    async function installFromCatalog() {
        const [frame, response] = await Promise.all([
            page.waitForEvent('frameattached'),
            page.waitForResponse(new URL('local/download/4os2-wpi', site).href),
            page.locator('#systemGet').click(),
        ]);

        assert(response.ok());

        return frame;
    }

    const installer = online ? await installFromCatalog() : await open('4OS2_5.00.0.WPI');

    await press(installer, '4OS/2 Base', 'Next \x10');
    await press(installer, 'Yes', 'Yes');
    await press(installer, 'Modify CONFIG.SYS', 'Next \x10');
    await press(installer, 'Install \x10', 'Install \x10');
    await press(installer, 'Yes', 'Yes');
    await press(installer, 'Installation has completed', 'OK');
    await installed.getByText(shell, { exact: true }).waitFor();
    assert.equal(await database.count(), 1);
    await page.reload();
    await installed.getByText(shell, { exact: true }).waitFor();
    assert.equal(await database.count(), 1);

    assert.equal(await page.locator('#installedTitle').textContent(), 'Installed · Shared C:');

    await installed.getByText(shell, { exact: true }).click();

    // The default desktop application can attach its frame after the shortcut click.
    // Follow the installed VIO window through changes to its guest title.
    const terminal = page.locator('.vioWindow > iframe');
    const screen = terminal.contentFrame().locator('#vio');

    await screen.filter({ hasText: '4OS2 5.00.0' }).waitFor();

    if ((await screen.textContent()).includes('[E/A/S]')) {
        await screen.press('s');
    }

    await screen.pressSequentially('dir c:\\tools\\4os2\\*.exe');
    await screen.press('Enter');
    await screen.filter({ hasText: 'KEYSTACK.EXE' }).waitFor();
    await screen.pressSequentially('echo ');
    await screen.dispatchEvent('keydown', {
        key: '€',
        code: 'KeyE',
        ctrlKey: true,
        altKey: true,
        bubbles: true,
    });
    await screen.filter({ hasText: 'echo €' }).waitFor();
    await screen.pressSequentially(' > %TEMP%\\euro.txt');
    await screen.press('Enter');
    await screen.pressSequentially('echo %DESKTOP% > c:\\desktop.txt');
    await screen.press('Enter');
    await screen.pressSequentially('echo verified > c:\\check.txt');
    await screen.press('Enter');
    await screen.pressSequentially('exit 0');
    await screen.press('Enter');
    await terminal.waitFor({ state: 'detached' });

    /** Waits for the guest's marker to reach IndexedDB after the terminal closes. */
    async function markerSaved() {
        const saved = await workplaceStorage(true);

        return saved.system?.entries.some(
            (name) => typeof name === 'string' && name.endsWith('CHECK.TXT'),
        );
    }

    await page.waitForFunction(markerSaved);

    // A tab still holding the pre-install revision cannot replace either
    // the new desktop entries or the bytes just saved by 4OS/2.
    await assert.rejects(
        page.evaluate(
            (revision) => workplaceStorage(false, { revision, programs: [], system: {} }),
            priorRevision,
        ),
        /Another tab changed|Ein anderer Tab/,
    );

    /** Reads the committed guest bytes after a rejected stale write. */
    async function installedFiles() {
        const contents = 1; // Data follows the name in each name/data/status triple.
        const current = await workplaceStorage(true);
        const entries = current.system.entries;
        const index = entries.indexOf('TEMP/EURO.TXT');

        /** Reads only the requested relative name from the shared guest snapshot. */
        function file(name) {
            const offset = entries.indexOf(name);

            return offset < 0 ? undefined : entries[offset + contents];
        }

        return {
            firstByte: index < 0 ? undefined : entries[index + contents]?.[0],
            desktop: new TextDecoder().decode(file('DESKTOP.TXT')).trim(),
            interpreter: Boolean(file('OS2/CMD.EXE') || file('CMD.EXE')),
            startup: file('TOOLS/4OS2/4START.CMD'),
            sample: file('TOOLS/4OS2/4START.CMD.SAMPLE'),
            titles: current.programs.map((program) => program.title),
        };
    }

    const saved = await page.evaluate(installedFiles);

    assert.equal(saved.firstByte, euro);
    assert.equal(saved.desktop, 'C:\\DESKTOP');
    assert.equal(saved.interpreter, false);
    assert(saved.startup?.length);
    assert.deepEqual(saved.startup, saved.sample);
    assert(saved.titles.includes(shell));
    assert(saved.titles.includes('Installer command line'));

    //A foreground VIO interpreter keeps receiving keys until it exits.
    await manage();
    await page.locator('#systemPrompt').click();
    await screen.filter({ hasText: 'Type HELP for commands' }).waitFor();
    await screen.pressSequentially('cd \\tools\\4os2');
    await screen.press('Enter');
    await screen.pressSequentially('4os2');
    await screen.press('Enter');
    await screen.filter({ hasText: '4OS2 5.00.0' }).waitFor();

    if ((await screen.textContent()).includes('[E/A/S]')) {
        await screen.press('s');
    }

    await screen.pressSequentially('dir /w');
    await screen.press('Enter');
    await screen.filter({ hasText: 'KEYSTACK.EXE' }).waitFor();
    await screen.pressSequentially('exit');
    await screen.press('Enter');
    await screen.pressSequentially('echo RETURNED');
    await screen.press('Enter');
    await screen.filter({ hasText: /RETURNED[\s\S]*RETURNED/ }).waitFor();
    await screen.pressSequentially('exit');
    await screen.press('Enter');
    await terminal.waitFor({ state: 'detached' });

    //a forced stop must not replace the last completed shared drive
    await openInstalledShortcut(page, shell);
    await screen.filter({ hasText: '4OS2 5.00.0' }).waitFor();

    const session = terminal.contentFrame();
    const revision = await page.evaluate(async () => (await workplaceStorage(false)).revision);

    await session.locator('#system').click();
    await session.locator('.popup button:disabled').filter({ hasText: 'Shared C:' }).waitFor();
    await session.locator('.popup button').filter({ hasText: 'End session' }).click();
    await session.locator('#endSession button[value="end"]').click();
    await terminal.waitFor({ state: 'detached' });
    assert.equal(
        await page.evaluate(async () => (await workplaceStorage(false)).revision),
        revision,
    );
}

/**
 * Exercises two original programs with a disposable live desktop. Only the
 * explicitly imported programs receive access to this system instance.
 * @param {import('playwright').Page} page Offline desktop in a fresh context.
 */
async function sharedDesktop(page) {
    const folder = process.env.PMANYWHERE_TEST_LIVE_DESKTOP;
    const remainingChild = 1; // The panel that owns the Wasm module has closed.
    const panelName = 'FBCENTER.EXE';
    const browserName = 'FBROWSER.EXE';
    const programs = [panelName, browserName];
    const files = [...programs, 'FBCHOOK.DLL', 'FBSCRIPT.DLL', 'gbm.dll'];
    const shortcuts = page.locator('#installedShortcuts');
    const settings = 'about:settings(directory)';

    /** Returns the current commit counter without loading guest files. */
    async function revision() {
        return page.evaluate(async () => (await workplaceStorage(false)).revision);
    }

    /** Starts the first program from the desktop and its peer through Start. */
    async function start(name, menu = false) {
        const [frame] = await Promise.all([
            page.waitForEvent('frameattached'),
            menu
                ? openInstalledShortcut(page, name)
                : shortcuts.getByText(name, { exact: true }).click(),
        ]);

        await frame.waitForFunction(
            () => typeof guest !== 'undefined' && guest?.title && !guest.busy,
        );

        return frame;
    }

    /** Waits for the panel's actual PM drawing to lose a closed task. */
    async function removed(frame, count) {
        await frame.waitForFunction((n) => guest.canvas.icons.length === n, count);
    }

    await page.locator('#start').click();
    await page.locator('#sharedDrive').click();
    await page.waitForFunction(() => !document.querySelector('#systemImport').disabled);
    await page.locator('#systemInputs').setInputFiles(files.map((file) => path.join(folder, file)));

    for (const file of programs) {
        await page.locator('#systemFiles').selectOption('C:\\' + file);
        await page.locator('#systemName').fill(file);
        await page.locator('#systemRegister').click();
        await shortcuts.getByText(file, { exact: true }).waitFor({ state: 'attached' });
    }

    await page.locator('#systemBack').click();

    assert.equal(await page.locator('#installedTitle').textContent(), 'Installed · Live C:');
    assert.deepEqual(
        await page.locator('#installedPrograms small').allTextContents(),
        programs.map(() => 'Live C:'),
    );

    const before = await revision();
    const panel = await start(panelName);
    const original = await panel.evaluate(() => guest.canvas.icons.map(([x, y]) => [x, y]));
    const browser = await start(browserName, true);

    await panel.waitForFunction((n) => guest.canvas.icons.length > n, original.length);

    //a live desktop member must address its own C: through the shared Wasm host
    const terminal = page.locator('.vioWindow > iframe');
    const screen = terminal.contentFrame().locator('#vio');

    await browser.locator('#system').click();
    await browser.locator('.popup button').filter({ hasText: 'Command prompt' }).click();
    await screen.filter({ hasText: 'Type HELP for commands' }).waitFor();
    await screen.pressSequentially('dir *.exe');
    await screen.press('Enter');
    await screen.filter({ hasText: panelName }).waitFor();
    await screen.filter({ hasText: browserName }).waitFor();
    await screen.pressSequentially('exit');
    await screen.press('Enter');
    await terminal.waitFor({ state: 'detached' });

    assert.equal(await revision(), before);

    await browser.locator('#minimize').click();
    await browser.waitForFunction(() => frameElement.parentElement.hidden);

    /**
     * Finds the new task's center without mistaking the volume icon for it.
     * @param {number[][]} prior Panel icon positions before the program started.
     */
    function taskCenter(prior) {
        const [x, y, width, height] = guest.canvas.icons.find(
            ([left, top]) => !prior.some(([oldX, oldY]) => left === oldX && top === oldY),
        );

        return { x: x + width / 2, y: y + height / 2 };
    }

    const point = await panel.evaluate(taskCenter, original);

    await panel.locator('#filePane').click({ position: point });
    await browser.waitForFunction(() => !frameElement.parentElement.hidden);
    await browser.locator('#closeApp').click();
    await removed(panel, original.length);

    assert.equal(await revision(), before);

    //a guest-initiated DosStartSession must outlive its first, owning iframe
    const address = panel.locator('input.pmField:visible').first();

    await address.fill(settings);

    const [child] = await Promise.all([page.waitForEvent('frameattached'), address.press('Enter')]);

    await child.waitForFunction(
        (target) =>
            typeof guest !== 'undefined' && !guest?.busy && guest?.browser?.address === target,
        settings,
    );
    await panel.waitForFunction((n) => guest.canvas.icons.length > n, original.length);
    await panel.evaluate(() => quit());
    await page.waitForFunction(
        (n) => [...sessions.values()].filter((t) => t.engine.live).length === n,
        remainingChild,
    );

    assert.equal(await revision(), before);

    await openBrowserSettings(child, 'general');
    await child.locator('#closeApp').click();
    await page.waitForFunction(async (n) => (await workplaceStorage(false)).revision > n, before);

    const committed = await revision();

    assert.equal(committed, before + 1);

    const owner = await start(panelName);
    const peer = await start(browserName);

    await owner.waitForFunction((n) => guest.canvas.icons.length > n, original.length);
    await peer.locator('#system').click();
    await peer.locator('.popup button:disabled').filter({ hasText: 'Live desktop' }).waitFor();
    await peer.locator('.popup button').filter({ hasText: 'End session' }).click();
    await peer.locator('#liveEndWarning').waitFor();
    await peer.locator('#endSession button[value="end"]').click();
    await removed(owner, original.length);
    await owner.evaluate(() => quit());
    await page.locator('#notice').filter({ hasText: 'last saved contents' }).waitFor();

    assert.equal(await revision(), committed);
}

/**
 * Imports a local PMCHECK.EXE and tests list navigation and SHORT boundaries.
 * @param {import('playwright').Page} page Offline demo desktop.
 */
async function pmCheck(page) {
    const [frame] = await Promise.all([
        page.waitForEvent('frameattached'),
        page.locator('#file').setInputFiles(process.env.PMANYWHERE_TEST_PMCHECK),
    ]);

    await frame.waitForFunction(
        () =>
            typeof guest !== 'undefined' && guest?.title === 'PM Control Checks 1.0' && !guest.busy,
    );
    await checkListArrow(frame, true);

    const panel = frame.locator('#filePane');
    const fields = panel.locator('input.pmField');
    const signed = fields.nth(0);
    const unsigned = fields.nth(1);
    const initial = 'Signed: -32768    Unsigned: 65535';

    /** Waits for a notification from the running Pascal application. */
    async function feedback(label) {
        await frame.waitForFunction(
            (expected) => guest.canvas.runs.some((run) => run[3] === expected),
            label,
        );
    }

    await panel.locator('select.pmField[size]').press('End');
    await feedback('List box: Item 24');
    assert.ok(
        await panel
            .locator('select.pmField[size]')
            .evaluate((node) => node === document.activeElement),
    );

    await clickLabel(frame, 'Check values');
    await feedback(initial);

    await signed.fill('32768');
    await clickLabel(frame, 'Check values');
    await feedback('Signed short: conversion failed');

    await signed.fill('-123');
    await clickLabel(frame, 'Check values');
    await feedback('Signed: -123    Unsigned: 65535');

    await unsigned.fill('65536');
    await clickLabel(frame, 'Check values');
    await feedback('Unsigned short: conversion failed');

    await clickLabel(frame, 'Reset');

    assert.equal(await signed.inputValue(), '-32768');
    assert.equal(await unsigned.inputValue(), '65535');
    assert.ok(await fields.nth(2).evaluate((node) => node.readOnly));
}

/**
 * Drives the same PM controls and notifications as the native Pascal sample.
 * @param {import('playwright').Frame} frame Live, newly compiled preview.
 */
async function checkPascalControls(frame) {
    const panel = frame.locator('#filePane');
    const entry = panel.locator('input.pmField').first();
    const initial = await entry.boundingBox();

    await checkListArrow(frame, false);

    await entry.fill('Grüsse aus Basel');
    assert.deepEqual(await entry.boundingBox(), initial);
    await entry.press('Tab');
    assert.ok((await frame.evaluate(clientText)).includes('Entry field: Grüsse aus Basel'));
    assert.equal(await panel.locator('select:focus').inputValue(), 'Mercury');
    await frame.page().keyboard.press('Shift+Tab');
    assert.equal(await panel.locator('input:focus').inputValue(), 'Grüsse aus Basel');
    assert.deepEqual(await entry.boundingBox(), initial);
    await frame.page().keyboard.press('Shift+Tab');
    assert.equal(await panel.locator('select:focus').inputValue(), 'Classic, right tabs');
    await frame.page().keyboard.press('Shift+Tab');
    assert.equal(await panel.evaluate((pane) => pane === document.activeElement), true);
    await frame.page().keyboard.press('Space');
    assert.ok((await frame.evaluate(clientText)).includes('Push button: default action'));

    const memo = panel.locator('textarea.pmField');

    await memo.fill('Alpha\nBeta\nGamma');
    await memo.press('Control+Enter');
    assert.ok((await frame.evaluate(clientText)).includes('Multiline entry: 3 lines'));

    await clickLabel(frame, 'Document');
    assert.ok((await frame.evaluate(clientText)).includes('Container selection: Document'));

    const styles = panel.locator('select.pmField').first();
    const popup = panel.locator('canvas.pmPopupRows');

    await styles.press('F4');
    await checkChoiceSurface(popup);

    const initialRows = await popup.evaluate((canvas) => canvas.toDataURL());

    await styles.press('ArrowDown');
    assert.notEqual(await popup.evaluate((canvas) => canvas.toDataURL()), initialRows);
    await styles.press('Enter');
    await popup.waitFor({ state: 'detached' });
    assert.ok((await frame.evaluate(clientText)).includes('Notebook style: Classic, left tabs'));

    await clickLabel(frame, 'Two');
    assert.ok((await frame.evaluate(clientText)).includes('Notebook page: 2'));

    for (const name of ['Open...', 'Save as...', 'Font...', 'Message...']) {
        await clickLabel(frame, name);
        await frame.waitForFunction(() => guest.modal && !guest.busy);

        if (name === 'Font...') {
            await checkFontSample(frame);
        } else {
            await frame.page().keyboard.press('Escape');
        }

        await frame.waitForFunction(() => !guest.modal && guest.title === 'PM Controls 1.0');

        if (name === 'Font...') {
            assert.ok((await frame.evaluate(clientText)).includes('Font: Go Mono'));
        }
    }
}

/**
 * Checks the family, genuine bold italic cut and rasterized height of the
 * on-screen sample before returning the chosen family to FONTDLG.
 * @param {import('playwright').Frame} frame Active standard font dialog.
 */
async function checkFontSample(frame) {
    const combos = frame.locator('#filePane select.pmField');
    const name = combos.first();
    const style = combos.nth(1);
    const size = combos.last();

    /** Reads the logical height from the final glyph strip in the sample row. */
    function sampleHeight() {
        return guest.canvas.runs.find((row) => row[3] === 'AaBbCc 123').at(-1).h;
    }

    const before = await frame.evaluate(sampleHeight);

    assert.equal(await name.inputValue(), 'Workplace Sans');
    await name.selectOption('Go Mono');
    await style.selectOption('Bold Italic');
    await size.selectOption('18');
    assert.equal(await style.inputValue(), 'Bold Italic');
    assert.ok((await frame.evaluate(sampleHeight)) > before);
    await clickLabel(frame, 'OK');
}

/**
 * Relaunches a verified optional program from a new desktop document. The
 * original installer must not need a second download or a second file picker.
 * @param {import('playwright').Page} page Desktop after the first run.
 * @param {string} key Optional program ID in the Start menu.
 */
async function checkProgramCache(page, key) {
    const requests = [];

    /**
     * Records another transfer of an optional program archive.
     * @param {import('playwright').Request} request Outgoing browser request.
     */
    function recordDownload(request) {
        const url = request.url();

        if (
            url === trialURL ||
            !url.startsWith(site.href) ||
            url.startsWith(site.href + 'local/download/')
        ) {
            requests.push(url);
        }
    }

    page.on('request', recordDownload);

    if (key === 'pmview' && new URL('downloads/pmvos2e_323.exe', site).href === trialURL) {
        await page.goto(new URL('?launch=pmview', site).href);

        const session = page.locator('.window:not(.starting) iframe');

        await session.first().waitFor();

        assert.equal(await session.count(), 1);
        assert.match(await session.getAttribute('title'), /PMView.*SPIRAL/i);
        assert.deepEqual(requests, []);

        return;
    }

    await page.reload();
    await page.locator('#vpShortcut').waitFor();
    await page.locator('.window:not(.starting) iframe').first().waitFor();

    const sessions = await page.locator('iframe').count();

    await page.locator('#start').click();
    await page.locator('#programs [data-program="' + key + '"]').click();
    await page.waitForFunction(
        (previous) =>
            document.querySelectorAll('iframe').length > previous ||
            document.querySelector('#downloadDialog').open,
        sessions,
    );

    assert.equal(await page.locator('#downloadDialog').isVisible(), false, key);

    const frame = page.frames().at(-1);

    await frame.waitForFunction(() => typeof guest !== 'undefined' && guest?.title && !guest.busy);

    if (key === 'sysbench') {
        await acceptMachineConfiguration(frame);
    }

    assert.match(
        await frame.evaluate(() => guest.title),
        key === 'pmview' ? /PMView.*SPIRAL/i : /SysBench.*Ready/i,
    );
    assert.deepEqual(requests, []);
}

/**
 * Crosses from the playground to the original VP2 desktop without fetching
 * the distribution again. The hosted test profile allows persistent storage.
 * @param {import('playwright').Page} page Playground after a successful build.
 */
async function checkCompilerCache(page) {
    const downloads = [];

    /**
     * Records unwanted installer downloads while switching tools.
     * @param {import('playwright').Request} request Outgoing browser request.
     */
    function recordCompilerDownload(request) {
        if (request.url().endsWith('vp21b279.zip')) {
            downloads.push(request.url());
        }
    }

    page.on('request', recordCompilerDownload);
    await page.goto(new URL('#vp-ide', site).href);

    const screen = page.locator('iframe').contentFrame().locator('#vio');

    await screen.filter({ hasText: 'MAIN.PAS' }).waitFor();
    await screen.press('F9');
    await screen.filter({ hasText: 'Success.' }).waitFor();

    await page.goto(new URL('playground/', site).href);
    await page.locator('#status').filter({ hasText: 'Compiler ready' }).waitFor();

    assert.deepEqual(downloads, []);
}

/**
 * Records the first visible desktop frame before any test can interact with it.
 * A hidden bootstrap frame must never reveal the standalone header or blank canvas.
 */
function observeFirstPaint() {
    if (window !== top) {
        return;
    }

    requestAnimationFrame(inspect);

    /** Checks only the first paint at which the window could be seen. */
    function inspect() {
        const node = document.querySelector('#workspace .window');

        if (!node || node.hidden || getComputedStyle(node).visibility === 'hidden') {
            requestAnimationFrame(inspect);

            return;
        }

        const content = node.querySelector('iframe')?.contentDocument;
        const image = content?.querySelector('#bitmap');
        const title = content?.querySelector('#title')?.textContent;

        window.firstPaint = {
            title: title || '',
            bitmap: !!image?.offsetWidth && !image.hidden,
            header: !!content?.querySelector('header')?.offsetHeight,
        };
    }
}

/**
 * Verifies that the shipped default image is ready on the first visible frame.
 * @param {import('playwright').Page} page Fresh desktop with Bitmap Viewer.
 */
async function checkFirstPaint(page) {
    await page.waitForFunction(() => window.firstPaint);

    const first = await page.evaluate(() => window.firstPaint);

    assert.match(first.title, /Bitmap Viewer/);
    assert.equal(first.bitmap, true);
    assert.equal(first.header, false);
}

/**
 * Opens the specified example in a fresh context on disk or at the review site.
 * Unexpected network requests, uncaught exceptions and browser errors fail the check.
 * @param {import('playwright').Browser} browser Browser running the scenario.
 * @param {Function} check Application scenario to exercise.
 * @param {string} [locale] Browser locale for a regional keyboard test.
 */
async function exercise(browser, check, locale) {
    const page = await browser.newPage({
        locale,
        offline: !online && channel !== 'webkit',
        hasTouch: touch,
        isMobile: touch && channel !== 'firefox',
        serviceWorkers: 'block',
        viewport: fullSuite ? { width: 1440, height: 960 } : { width: 1340, height: 920 },
        deviceScaleFactor: fullSuite ? benchmarkDensity : testDensity,
    });
    const errors = [];
    const directory = check === playground ? 'playground/' : './';
    const url = online
        ? new URL(directory, site)
        : pathToFileURL(path.join(root, directory, 'index.html'));
    const started = Date.now();

    let requested = false;
    let mediaPacing = false;

    if (check === sysbench && paceMedia) {
        url.searchParams.set('pace-media', '1');
    }

    //cold toolkit builds include the first compilation of the PMApp units
    page.setDefaultTimeout([vpIDE, playground].includes(check) ? 7 * 60 * 1000 + 10000 : 35000);

    if (check === pmview) {
        //let the guest report its own limit while decoding directory thumbnails
        page.setDefaultTimeout(135000);
    }

    page.on('pageerror', (error) => errors.push(error.message));
    page.on('console', recordConsoleMessage);
    page.on('request', recordNetworkAttempt);

    /**
     * Records the enabled media model and any browser errors, such as
     * an invalid HTML validation pattern.
     * @param {import('playwright').ConsoleMessage} message Browser console event.
     */
    function recordConsoleMessage(message) {
        if (message.text().startsWith('Virtual media pacing enabled.')) {
            mediaPacing = true;
        }

        if (message.type() === 'error') {
            errors.push(message.text());
        }
    }

    /**
     * Rejects unexpected network activity, including requests from offline guests.
     * @param {import('playwright').Request} request Resource requested by the page.
     */
    function recordNetworkAttempt(request) {
        const resource = request.url();

        if (!/^https?:/.test(resource)) {
            return;
        }

        if (online) {
            const benchmark =
                'https://archive.org/cors/hobbes-archive-2020-02/os2/util/benchmark/sysb095d.zip';

            if (
                requested &&
                ((check === sysbench && resource === benchmark) ||
                    (check === pmview && resource === trialURL))
            ) {
                return;
            }

            if (
                resource.startsWith(site.href) &&
                !resource.endsWith('pmvos2e_323.exe') &&
                (!resource.endsWith('vp21b279.zip') ||
                    [vpIDE, playground, warpIN, warpINWorkplace].includes(check))
            ) {
                return;
            }
        }

        errors.push(resource);
    }

    /**
     * Records a WebSocket attempt and closes it before it reaches the network.
     * @param {import('playwright').WebSocketRoute} socket Intercepted connection.
     * @returns {Promise<void>} Resolves when the connection closes.
     */
    async function rejectSocket(socket) {
        errors.push(socket.url());

        await socket.close();
    }

    try {
        if (!online && channel === 'webkit') {
            //WebKit's offline switch also rejects the initial file URL
            await page.context().route(/^https?:/i, (route) => route.abort());
        }

        await page.context().routeWebSocket(/^wss?:/i, rejectSocket);

        if (check === bitmapViewer) {
            await page.addInitScript(observeFirstPaint);
        }

        if (check === fileBrowser) {
            url.hash = 'file-browser';
        }

        if (check === vpIDE) {
            await page.addInitScript(observeVPKit);
        }

        if (check === sharedDesktop) {
            url.searchParams.set('liveDesktop', '1');
        }

        await page.goto(url.href);

        if ((desktop || online) && check !== playground) {
            await page.locator('#vpShortcut').waitFor();

            const prepared = await page.locator('#entries button').allTextContents();

            assert.deepEqual(prepared, ['Bitmap Viewer', 'File Browser', 'Editor+', 'Mixomat']);
            assert.equal(await page.locator('#bratschiShortcuts img').count(), prepared.length);
            await page.waitForFunction(() =>
                [...document.querySelectorAll('#shortcuts img')].every((icon) => icon.naturalWidth),
            );
        }

        if (
            ![
                playground,
                fileBrowser,
                bitmapViewer,
                pmWorkers,
                pmCheck,
                warpIN,
                warpINWorkplace,
                workspacePrompt,
                sharedDesktop,
            ].includes(check)
        ) {
            const sessions = await page.locator('iframe').count();
            const action = touch ? 'tap' : 'click';

            await page.locator('#start')[action]();
            await page.locator('#showDesktop')[action]();

            requested = true;

            await page.locator('#shortcuts [data-program="' + check.name + '"]')[action]();
            await page.waitForFunction(
                (previous) =>
                    document.querySelectorAll('iframe').length > previous ||
                    document.querySelector('#downloadDialog').open,
                sessions,
            );

            assert.equal(
                await page.locator('#downloadDialog').isVisible(),
                false,
                check.name + ' must open with one click',
            );
        }

        await page.locator('iframe').last().waitFor({ state: 'attached' });

        const frame = page.frames().at(-1);

        await frame.locator('#frame').waitFor({ state: 'attached' });
        await frame.waitForFunction(
            () =>
                typeof guest !== 'undefined' &&
                guest?.title &&
                !guest.busy &&
                (!ideFrame || terminalWindow?.ready),
        );

        if (check !== playground) {
            await page.waitForFunction(() => !document.querySelector('.window.starting'));
            await page.locator('#launches section').waitFor({ state: 'detached' });
        }

        if (check === bitmapViewer) {
            await checkFirstPaint(page);
        }

        if (check === sysbench) {
            assert.equal(mediaPacing, paceMedia, 'Unexpected virtual media pacing mode');
        }

        console.log('Ready', check.name, Date.now() - started, 'ms');

        const result = touch
            ? await require('./test-touch.cjs').checkTouch(page, frame, check.name, locale)
            : await check(page, frame);

        if (online && !touch && !fullSuite && [sysbench, pmview].includes(check)) {
            await checkProgramCache(page, check.name);
        }

        assert.deepEqual(errors, []);

        if (fullSuite) {
            fs.writeFileSync(resultPath, JSON.stringify({ ...result, mediaPacing }) + '\n', {
                flag: 'wx',
            });
            console.log('Saved 105 measurements and 10 totals in', resultPath);
        }

        console.log('Passed', locale ? check.name + ' ' + locale : check.name);
    } catch (error) {
        const notice = await page
            .locator('#notice:visible')
            .allTextContents()
            .catch(() => []);

        if (notice.length || errors.length) {
            console.error(...notice, ...errors);
        }

        throw error;
    } finally {
        await page.close();
    }
}

/**
 * Starts a Playwright engine or a specific Chromium channel.
 * @returns {Promise<import('playwright').Browser>} Isolated test browser.
 */
function launchBrowser() {
    switch (channel) {
        case 'firefox':
            return firefox.launch({ executablePath: process.env.PM_FIREFOX_EXECUTABLE });

        case 'webkit':
            return webkit.launch();

        default:
            return chromium.launch({ channel });
    }
}

/**
 * Runs all checks even if an earlier guest failed, then closes the test browser.
 */
async function main() {
    if (fullSuite) {
        assert.ok(
            resultPath && !fs.existsSync(resultPath),
            'Set PMANYWHERE_SYSBENCH_RESULT to a new file',
        );
        assert.ok(!touch && !process.argv.includes('--pascal'), 'Select only one test suite');
    }

    const browser = await launchBrowser();

    console.log(online ? site.href : 'Offline browser', channel, browser.version());

    try {
        if (fullSuite) {
            await exercise(browser, sysbench);

            return;
        }

        const checks = desktop
            ? [bitmapViewer, fileBrowser, editor, mixomat, vpIDE]
            : process.argv.includes('--pascal')
              ? [playground, vpIDE]
              : touch
                ? [fileBrowser, editor, sysbench, vpIDE, playground]
                : [bitmapViewer, fileBrowser, editor, mixomat, sysbench, pmview, vpIDE, playground];

        if (desktop && !online && !touch) {
            checks.push(workspacePrompt);

            if (process.env.PMANYWHERE_TEST_LIVE_DESKTOP) {
                checks.push(sharedDesktop);
            }

            if (process.env.PMANYWHERE_TEST_THREADS) {
                checks.push(pmWorkers);
            }

            if (process.env.PMANYWHERE_TEST_PMCHECK) {
                checks.push(pmCheck);
            }

            if (
                process.env.PMANYWHERE_TEST_WARPIN &&
                fs.existsSync(path.join(process.env.PMANYWHERE_TEST_WARPIN, 'warpin-1-0-26.zip'))
            ) {
                checks.push(warpIN);

                if (fs.existsSync(path.join(process.env.PMANYWHERE_TEST_WARPIN, 'WARPIN.EXE'))) {
                    checks.push(warpINWorkplace);
                }
            }
        }

        //only a local pmweb server can receive the private fixture selections
        if (
            desktop &&
            online &&
            !touch &&
            site.hostname === '127.0.0.1' &&
            process.env.PMANYWHERE_TEST_WARPIN
        ) {
            for (const scenario of [warpIN, warpINWorkplace]) {
                if (selected?.includes(scenario.name)) {
                    checks.push(scenario);
                }
            }
        }

        if (selected) {
            for (const name of selected) {
                assert.ok(
                    checks.some((check) => check.name === name),
                    'Unknown app ' + name,
                );
            }
        }

        for (const check of checks) {
            if (selected && !selected.includes(check.name)) {
                continue;
            }

            //test both German layouts regardless of the host's region
            const locales = touch && check === editor ? ['de-CH', 'de-DE'] : [undefined];

            for (const locale of locales) {
                try {
                    await exercise(browser, check, locale);
                } catch (error) {
                    console.error(locale ? check.name + ' ' + locale : check.name, error);

                    process.exitCode = testFailureExitCode;
                }
            }
        }
    } finally {
        await browser.close();
    }
}

main().catch((error) => {
    console.error(error);

    process.exitCode = testFailureExitCode;
});
