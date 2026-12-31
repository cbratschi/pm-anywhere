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
        (text) =>
            !guest.busy &&
            (guest.canvas ?? guest.browser)?.runs.some((run) => run[3].endsWith(text)),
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
        (caption) =>
            (guest.canvas ?? guest.browser).runs.find((run) => run[3] === caption)?.slice(0, 2),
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
 * Checks the PM glyph layer while the native editor still owns the draft.
 * An IME must temporarily regain the browser surface without committing.
 * @param {import('playwright').Locator} field Focused entry or multiline input.
 * @param {string} draft Uncommitted text starting with the first selected word.
 */
async function checkEditorLayer(field, draft) {
    const firstGlyph = { x: 6, y: 8 }; // Inside the first PM cell beyond the bevel.
    const firstWord = draft.split(' ')[0];

    /**
     * Reports the visible text owner and the PM selection direction.
     * @returns {Promise<object>} Native selection and glyph ownership.
     */
    async function state() {
        return field.evaluate((node) => {
            const surface = node.nextElementSibling;
            const canvas = surface?.querySelector('canvas.pmGlyphs');

            return {
                focused: document.activeElement === node,
                native: getComputedStyle(node).opacity === '1',
                painted:
                    !!surface?.classList.contains('pmEditorSurface') &&
                    !!canvas?.width &&
                    !!canvas?.height,
                selection: node.value.slice(node.selectionStart, node.selectionEnd),
            };
        });
    }

    await field.fill(draft);
    await field.dblclick({ position: firstGlyph });

    const active = { focused: true, native: false, painted: true, selection: firstWord };

    assert.deepEqual(await state(), active);
    await field.evaluate((node) => node.dispatchEvent(new CompositionEvent('compositionstart')));
    assert.deepEqual(await state(), { ...active, native: true, painted: false });
    await field.evaluate((node) => node.dispatchEvent(new CompositionEvent('compositionend')));
    assert.deepEqual(await state(), active);
    assert.equal(await field.inputValue(), draft);
}

/**
 * Edits a new WC_MLE, saves it through the guest dialog and reopens the
 * result. Both the original and the reopened child must be available to
 * the guest Window menu and stay inside the owning client.
 * @param {import('playwright').Page} page Private MDI Editor page.
 */
async function editor(page) {
    const frame = await launch(page, 'mdiedit');
    const pane = frame.locator('#filePane');
    const fields = pane.locator('textarea.pmField');
    const file = 'C:\\MDITEST.TXT';
    const text = 'First line\nSecond line';
    const cutWord = 'Second';
    const search = 'line';
    // A modeless PM tool is a separate window. Its placement must never
    // override the lower-left origin of a toolbar button.
    const toolbar = await frame.evaluate(() => {
        const bar = document.getElementById('toolbar').getBoundingClientRect();

        return guest.buttons.map(({ handle }) => {
            const button = document.getElementById('control' + handle);
            const bounds = button.getBoundingClientRect();
            const face = button.querySelector('canvas');

            return {
                handle,
                visible:
                    bounds.top >= bar.top &&
                    bounds.bottom <= bar.bottom &&
                    bounds.left >= bar.left &&
                    bounds.right <= bar.right,
                painted: !!face?.width && !!face.height,
            };
        });
    });

    assert.ok(toolbar.length > 0);

    for (const button of toolbar) {
        assert.ok(button.visible && button.painted, 'Invisible toolbar button ' + button.handle);
    }

    /**
     * Selects a nested menu command by its visible PM captions.
     * @param {string} heading Menu heading.
     * @param {string} caption Unique part of the command caption.
     */
    async function command(heading, caption) {
        await frame.locator('#menus').getByRole('menuitem', { name: heading, exact: true }).click();
        await frame.locator('.popup button').filter({ hasText: caption }).click();
    }

    /**
     * Supplies the same absolute virtual path to Save As and Open.
     * @param {string} action Dialog confirmation caption.
     */
    async function choose(action) {
        await label(frame, 'File name');
        await pane.locator('input.pmField').fill(file);
        await click(frame, action);
        await frame.waitForFunction(() => !guest.busy && !guest.modal);
    }

    /**
     * Reads the HTML editing surface after the guest changes its selection.
     * @returns {Promise<number[]>} Anchor and cursor in LF-normalized text.
     */
    async function selection() {
        return fields.evaluate((node) =>
            node.selectionDirection === 'backward'
                ? [node.selectionEnd, node.selectionStart]
                : [node.selectionStart, node.selectionEnd],
        );
    }

    /**
     * Moves one PM frame edge or caption through actual browser pointer events.
     * @param {number} x Horizontal page coordinate of the frame hit target.
     * @param {number} y Vertical page coordinate of the frame hit target.
     * @param {number} dx Horizontal displacement in CSS pixels.
     * @param {number} dy Vertical displacement in CSS pixels.
     */
    async function drag(x, y, dx, dy) {
        const steps = 4; // Exercise intermediate WinTrackRect outlines before release.

        await page.mouse.move(x, y);
        await page.mouse.down();
        await page.mouse.move(x + dx, y + dy, { steps });
        await page.mouse.up();
    }

    await command('File', 'New');
    await label(frame, '(Untitled)');

    const windows = frame.locator('#menus').getByRole('menuitem', { name: 'Window', exact: true });
    const active = frame.locator('.popup').getByRole('menuitemcheckbox');

    await windows.click();
    await active.waitFor();

    assert.match(await active.innerText(), /\(Untitled\)/);
    await page.keyboard.press('Escape');
    await frame.locator('.popup').waitFor({ state: 'detached' });

    const titleInset = 9; // Center of the 18-pel title bar above the editor.
    const edgeInset = 2; // Center of the four-pel sizing border.
    const move = { x: 18, y: 23 }; // Unequal displacements check both axes.
    const shrink = { x: 36, y: 28 };

    /**
     * Reads layout coordinates before the iframe's transform rounds device pixels.
     * @returns {Promise<object>} The editor viewport in unscaled CSS pixels.
     */
    async function viewport() {
        return fields.evaluate((node) => ({
            x: node.offsetLeft,
            y: node.offsetTop,
            width: node.offsetWidth,
            height: node.offsetHeight,
        }));
    }

    const box = await fields.boundingBox();
    const original = await viewport();

    await drag(box.x + box.width / 2, box.y - titleInset, move.x, move.y);

    const moved = await viewport();
    const target = await fields.boundingBox();
    const control = await frame.evaluate(() => guest.canvas.fields[0]);

    assert.deepEqual(moved, {
        ...original,
        x: original.x + move.x,
        y: original.y + move.y,
    });
    assert.equal(moved.width, control.viewport.width);
    assert.equal(moved.height, control.viewport.height);
    await drag(
        target.x + control.width + edgeInset,
        target.y + control.height + edgeInset,
        -shrink.x,
        -shrink.y,
    );
    assert.deepEqual(await viewport(), {
        ...moved,
        width: moved.width - shrink.x,
        height: moved.height - shrink.y,
    });

    const columns = 10; // Wider than this MLE in either PM font.
    const wideLine = 'A wide text column '.repeat(columns);
    const rows = 40; // More than one viewport at the default PM line height.
    const draft = (wideLine + '\n').repeat(rows);
    const startOfText = 0; // LF-normalized insertion point at the beginning.
    const line = 'Élan in Zürich';
    const middle = 'i';
    const sample = [line, middle, line].join('\n');
    const column = line.indexOf('in') + 1; // Inside the second word on both long lines.
    const lastRow = sample.lastIndexOf(line);

    await checkEditorLayer(fields, sample);
    await fields.evaluate((node, pos) => node.setSelectionRange(pos, pos), column);
    await fields.press('ArrowDown');
    await fields.press('Shift+ArrowDown');
    assert.deepEqual(await selection(), [lastRow - 1, lastRow + column]);

    // A toolbar hover repaints the client's PM drawing without replacing the editor.
    await frame.locator('#toolbar button:visible').first().hover();
    await fields.hover();
    assert.equal(await fields.inputValue(), sample);
    assert.deepEqual(await selection(), [lastRow - 1, lastRow + column]);

    const firstCell = { x: 3, y: 9 }; // Start of the first text cell after the MLE inset.
    const editorBox = await fields.boundingBox();
    const from = { x: editorBox.x + firstCell.x, y: editorBox.y + firstCell.y };
    const crossRows = { x: editorBox.width / 2, y: 27 }; // Beyond the final glyph on the third line.

    await drag(from.x, from.y, crossRows.x, crossRows.y);
    assert.deepEqual(await selection(), [startOfText, sample.length]);

    await fields.fill(draft);
    await fields.evaluate((area, pos) => area.setSelectionRange(pos, pos), startOfText);
    await fields.hover();
    await page.mouse.wheel(0, lineWheel);
    await frame.waitForFunction(() => guest.canvas.fields[0].viewport.top > 0);
    await page.mouse.wheel(lineWheel, 0);
    await frame.waitForFunction(() => guest.canvas.fields[0].viewport.left > 0);

    const position = await fields.evaluate((area) => ({
        focused: area === document.activeElement,
        top: area.scrollTop,
        left: area.scrollLeft,
    }));

    assert.ok(position.focused && position.top > 0 && position.left > 0);
    assert.equal(await fields.inputValue(), draft);
    assert.deepEqual(await selection(), [startOfText, startOfText]);
    await fields.fill(text);

    const start = text.indexOf(cutWord);
    const end = start + cutWord.length;

    // Going straight to the Edit menu must also commit the backwards selection.
    await fields.evaluate(
        (node, [from, to]) => node.setSelectionRange(from, to, 'backward'),
        [start, end],
    );
    await command('Edit', 'Copy');
    assert.deepEqual(await selection(), [end, start]);
    await command('Edit', 'Cut');
    assert.equal(await fields.inputValue(), text.replace(cutWord, ''));
    await command('Edit', 'Paste');
    assert.equal(await fields.inputValue(), text);
    await command('Edit', 'Undo');
    assert.equal(await fields.inputValue(), text.replace(cutWord, ''));
    await command('Edit', 'Paste');

    await command('Edit', 'Find');
    await pane.locator('input.pmField').fill(search);
    await click(frame, 'Ok');

    const match = text.indexOf(search);
    const next = text.lastIndexOf(search);

    assert.deepEqual(await selection(), [match, match + search.length]);
    await command('Edit', 'Search again');
    assert.deepEqual(await selection(), [next, next + search.length]);
    await command('Edit', 'Replace');
    await pane.locator('input.pmField').last().fill('row');
    await click(frame, 'Ok');
    assert.equal(await fields.inputValue(), text.replace(search, 'row'));
    await command('Edit', 'Undo');
    assert.deepEqual(await selection(), [next, next + search.length]);

    await label(frame, 'Second line');
    await command('File', 'Save as');
    await choose('Save');
    await label(frame, file);
    await command('File', 'Open');
    await choose('Open');
    await windows.click();
    await active.waitFor();

    const documentsInMenu = frame.locator('.popup button').filter({ hasText: 'MDITEST.TXT' });
    const expectedDocuments = 2; // The same document was saved and then opened again.

    assert.equal(await documentsInMenu.count(), expectedDocuments);
    assert.match(await active.innerText(), /MDITEST\.TXT/);
    await page.keyboard.press('Escape');
    await frame.locator('.popup').waitFor({ state: 'detached' });
    await command('Window', 'Tile');
    await fields.nth(1).waitFor();

    // Query and measure in one turn. A host repaint can replace the
    // editors between Playwright's locator lookup and its callback.
    const documents = await frame.evaluate(() =>
        Array.from(document.querySelectorAll('#filePane textarea.pmField'), (node) => ({
            text: node.value,
            bounds: node.getBoundingClientRect().toJSON(),
        })),
    );
    // Sibling enumeration follows PM Z order. Tile may activate either child.
    const [first, second] = documents.map((doc) => doc.bounds).sort((a, b) => a.left - b.left);

    assert.deepEqual(
        documents.map((doc) => doc.text),
        [text, text],
    );
    assert.ok(
        first.width > 0 && second.width > 0 && first.right <= second.left,
        'Tiled fields overlap',
    );

    await capture(page, 'mdiedit');
    await command('Window', 'Cascade');
    await fields.nth(1).waitFor({ state: 'detached' });
    await command('Window', 'Close All');
    await fields.waitFor({ state: 'detached' });
    await close(frame);
}

/**
 * Renders two original samples with the guest image worker. The exported
 * HTML is read as text, so links cannot leave the private virtual drive.
 * @param {import('playwright').Page} page Private FBTHUMB page.
 */
async function thumbnails(page) {
    const frame = await launch(page, 'fbthumb');
    const jpeg = 'C:\\PHOTOS\\INDEX.JPG';
    const html = 'C:\\PHOTOS\\INDEX.HTML';
    const cell = 64; // Side of a square thumbnail in the original dialog.
    const gap = 10; // Logical pels separating the two images.
    const images = ['JULIA.BMP', 'SPIRAL.BMP'];
    const pane = frame.locator('#filePane');
    const log = pane.locator('textarea.pmField');
    const arrowInset = 4; // Inside the upper arrow in logical pels.

    await click(frame, 'Image settings...');
    await click(frame, 'Ok');
    await click(frame, 'Proceed');
    await frame.waitForFunction((name) => !guest.busy && guest.files.includes(name), html);

    const bars = await frame.evaluate(() => guest.canvas.scrollControls);
    const vertical = bars.find((box) => box.height > box.width);
    const horizontal = bars.find((box) => box.width > box.height);
    const bottom = await log.evaluate((area) => area.scrollTop);

    assert.ok(vertical && horizontal);
    assert.ok(bottom > 0);
    assert.equal(await log.evaluate((area) => getComputedStyle(area).overflow), 'hidden');
    assert.match(await log.inputValue(), /directory scanned: 2 images/);
    await pane.click({
        position: { x: vertical.x + vertical.width / 2, y: vertical.y + arrowInset },
    });
    await frame.waitForFunction(
        (before) => document.querySelector('#filePane textarea.pmField').scrollTop < before,
        bottom,
    );
    await log.hover();
    await page.mouse.wheel(0, lineWheel);
    await frame.waitForFunction(
        (before) => document.querySelector('#filePane textarea.pmField').scrollTop === before,
        bottom,
    );

    const output = await frame.evaluate(
        /** Decode the JPEG locally without navigating to the generated page. */
        async ([picture, index]) => {
            const data = pmAction('export', picture);
            const bitmap = await createImageBitmap(new Blob([data], { type: 'image/jpeg' }));
            const size = [bitmap.width, bitmap.height];

            bitmap.close();

            return {
                size,
                html: new TextDecoder().decode(pmAction('export', index)),
            };
        },
        [jpeg, html],
    );

    assert.deepEqual(output.size, [images.length * cell + gap, cell]);
    assert.ok(output.html.includes('<a href=".">C:\\PHOTOS</a>'));
    assert.ok(output.html.includes('<img src="index.jpg" usemap="#map1"'));

    for (const image of images) {
        assert.ok(output.html.includes('href="' + image + '"'));
    }

    await capture(page, 'fbthumb');
    await close(frame);
}

/**
 * Checks the original guest caption and keyboard target independently from
 * the physical backing resolution. The browser must not stretch this mask.
 * @param {import('playwright').Locator} row Menu heading or popup command.
 */
async function checkMenuInk(row) {
    // CSS subpixel geometry can round to the nearest physical pixel.
    const tolerance = 0.5;
    const label = await row.getAttribute('aria-label');
    const glyphs = row.locator('.pmMenuInk').first();

    assert.equal(await glyphs.textContent(), label);

    /** Measure the PM backing against the displayed canvas in CSS pixels. */
    const result = await glyphs.locator('canvas').evaluate((canvas) => {
        const alpha = 3; // Alpha position in the RGBA channel order.
        const stride = 4; // Bytes per RGBA pixel.
        const rect = canvas.getBoundingClientRect();
        const scale = window.devicePixelRatio;
        const pixels = canvas.getContext('2d').getImageData(0, 0, canvas.width, canvas.height);

        return {
            visible: pixels.data.some((byte, i) => i % stride === alpha && byte),
            dx: Math.abs(canvas.width - rect.width * scale),
            dy: Math.abs(canvas.height - rect.height * scale),
        };
    });

    assert.ok(result.visible && result.dx <= tolerance && result.dy <= tolerance, label);
}

/**
 * Opens the desktop tree, navigates it by retained segment hit testing and
 * checks the original Help menu with its sibling library attached.
 * @param {import('playwright').Page} page Private PMTree page.
 */
async function tree(page) {
    const frame = await launch(page, 'pmtree');
    const menus = frame.locator('#menus');
    const windowMenu = menus.getByRole('menuitem', { name: 'Window', exact: true });
    const desktop = frame.locator('.popup button').filter({ hasText: 'Desktop' });

    await checkMenuInk(windowMenu);
    await windowMenu.click();
    await checkMenuInk(desktop);
    await desktop.click();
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

    await menus.getByRole('menuitem', { name: 'Services', exact: true }).click();
    await frame.locator('.popup button').filter({ hasText: 'Search...' }).click();
    await frame.waitForFunction(() => guest.modalDepth === 2 && !guest.busy);
    await frame.locator('#filePane input.pmField').fill('discard');
    await click(frame, 'Cancel');
    await label(frame, 'Help for Key Assignments');
    await click(frame, 'Previous');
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

    await click(frame, 'Suchen...');
    await click(frame, 'Index');
    await query.fill(heading);
    await click(frame, 'Suchen');
    await label(frame, 'Suchergebnisse (1) - GpiPlayMetaFile');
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
    await label(frame, 'Suchergebnisse (1) - GpiPlayMetaFile');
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

    await label(initial, 'Suchergebnisse (3) - Desktop');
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

    await click(frame, 'Search...');
    await click(frame, 'All sections');
    await capture(page, 'help-search');
    await query.fill('Desktop');
    await click(frame, 'Search');
    await label(frame, 'Search results (3) - Desktop');
    await click(frame, 'Help for Parent');
    await frame.waitForFunction(() => guest.canvas.runs[0][3] === 'Help for Parent');
    await click(frame, 'Previous');
    await label(frame, 'Search results (3) - Desktop');
    await page.locator('#languageButton').click();
    await page.locator('#languageList-de').click();
    await label(frame, 'Suchergebnisse (3) - Desktop');
    await moreBooks(page, frame);
    await click(frame, 'Zurück');
    await frame.waitForFunction(() => guest.canvas.runs[0][3] === 'Cancel Button');
    await close(frame);
}

/**
 * Instruments Web Audio in each isolated test frame. The real audio source
 * still receives all PCM samples and fires its own completion event.
 * @param {boolean} silent Use the browser's device-independent rendering sink.
 */
function observeAudio(silent) {
    if (silent) {
        /** Keep the real audio engine and media clock on a host with no output device. */
        window.AudioContext = class TestAudioContext extends AudioContext {
            /** Direct this test context to Web Audio's silent sink. */
            constructor(options) {
                super({ ...options, sinkId: { type: 'none' } });

                if (this.sinkId?.type !== 'none') {
                    throw new Error('The requested silent audio sink is unavailable');
                }
            }
        };
    }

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
 * Keeps the output device suspended even after a gesture. A pending
 * AudioContext.resume() promise is a valid result on a device with no clock.
 */
function suspendOutput() {
    window.AudioContext = class SuspendedContext extends EventTarget {
        state = 'suspended';

        /** Count explicit attempts and hold this context pending indefinitely. */
        resume() {
            console.debug('pending-resume');

            return new Promise(() => {});
        }
    };
}

/**
 * Checks that a windowless program can still be canceled before and after OK.
 * @param {import('playwright').Page} page Private QPlay page.
 */
async function soundPermission(page) {
    let attempts = 0;

    page.on('console', (message) => {
        if (message.text() === 'pending-resume') {
            attempts++;
        }
    });

    await page.addInitScript(suspendOutput);

    for (const action of ['escape', 'close', 'pending']) {
        await page.goto(pathToFileURL(path.join(target, 'qplay.html')).href);
        await page.locator('iframe').first().waitFor({ state: 'attached' });

        const frame = page.frames()[1];
        const prompt = frame.locator('#message');
        const accept = prompt.locator('.pmBody button');

        await accept.waitFor();

        const before = attempts;

        if (action === 'escape') {
            await accept.press('Escape');
        } else if (action === 'close') {
            await prompt.locator('button[value="cancel"]').click();
        } else {
            await accept.click();

            assert.ok(await prompt.isVisible(), 'Audio permission left a blank session');
            assert.equal(await accept.textContent(), 'Cancel');

            await accept.click();
        }

        await page.waitForFunction(() => !document.querySelector('iframe'));

        const requested = action === 'pending' ? 1 : 0; // Only OK may resume the player.

        assert.equal(attempts, before + requested, action + ' resumed a canceled player');
    }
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

    const silent = process.env.PM_TEST_AUDIO_SINK === 'none';

    if (silent) {
        console.log('Using Web Audio with no output device.');
    }

    await page.addInitScript(observeAudio, silent);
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
 * Verifies independent cancellation of a combo preview and its PM dialog.
 * @param {import('playwright').Frame} frame Live PM Controls sample.
 */
async function checkComboCancel(frame) {
    await click(frame, 'Font...');
    await frame.waitForFunction(() => guest.modal && !guest.busy);

    const size = frame.locator('#filePane select.pmField').last();
    const original = await size.inputValue();
    const rows = frame.locator('#filePane canvas.pmPopupRows');
    const keyboard = frame.page().keyboard;

    await size.press('F4');
    await rows.waitFor();
    await keyboard.press('ArrowDown');
    assert.notEqual(await size.inputValue(), original);
    await keyboard.press('Escape');
    await rows.waitFor({ state: 'detached' });
    assert.equal(await size.inputValue(), original);
    assert.ok(await frame.evaluate(() => guest.modal));
    await keyboard.press('Escape');
    await frame.waitForFunction(() => !guest.modal && !guest.busy);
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

        if (name === 'controls') {
            const entry = frame.locator('#filePane input.pmField').first();
            const draft = 'Élan in Zürich';

            // The modeless sample reads the text on WM_CONTROL and ignores DID_CANCEL.
            await checkEditorLayer(entry, draft);
            await entry.press('Escape');
            await label(frame, 'Entry field: ' + draft);
            assert.equal(await entry.inputValue(), draft);
            await entry.press('Enter');
            await label(frame, 'Push button: default action');

            await checkComboCancel(frame);
        }

        await close(frame);
    }
}

/**
 * Reads the glyph strips in a Pascal probe client. Its numbered rows
 * wrap, so chronological order can differ from the order of the controls.
 * @returns {string} The visible messages in serial order.
 */
function visibleTrace() {
    const pane = document.getElementById('filePane');
    const client = pane.getBoundingClientRect();
    const lines = [];

    for (const glyphs of pane.querySelectorAll('.pmText .pmGlyphs')) {
        const rect = glyphs.getBoundingClientRect();
        const text = glyphs.textContent.trim().replace(/\s+/g, ' ');

        if (
            !rect.width ||
            !rect.height ||
            rect.left < client.left ||
            rect.right > client.right ||
            rect.top < client.top ||
            rect.bottom > client.bottom
        ) {
            throw new Error('Clipped probe label ' + text);
        }

        const row = /^(\d+) (.+)$/.exec(text);

        if (row) {
            lines.push({ serial: Number(row[1]), message: row[2] });
        }
    }

    return lines
        .sort((a, b) => a.serial - b.serial)
        .map((line) => line.message)
        .join('\n');
}

/**
 * Checks the two Pascal subclasses, their owner's forwarding and the
 * queried focus before WM_CONTROL arrives. Both HWNDs come from the EXE.
 * @param {string} trace Numbered rows after checking Capture and Queue A/B.
 */
function checkTraceFocus(trace) {
    const capture = /Control id=101 code=1 mp2=([0-9A-F]{8}) check=1 C=- F=101/.exec(trace);
    const queue = /Control id=102 code=1 mp2=([0-9A-F]{8}) check=1 C=- F=102/.exec(trace);

    assert.ok(capture && queue, trace);
    assert.notEqual(capture[1], queue[1]);

    const losing = queue[1] + ' 00000000 C=- F=101';
    const gaining = capture[1] + ' 00000001 C=- F=102';
    const transfer = [
        'S FocusChange 101 ' + losing,
        'S FocusChange Pad ' + losing,
        'S SetFocus 101 ' + losing,
        'S FocusChange 102 ' + gaining,
        'S FocusChange Pad ' + gaining,
        'S SetFocus 102 ' + gaining,
        queue[0],
    ];

    assert.ok(trace.includes(transfer.join('\n')), trace);
}

/**
 * Verifies that the queue snapshot survives the next read, including the
 * final empty peek after B, and matches the live pointer during capture.
 * @param {string} trace Visible PM messages.
 * @param {string} tag Guest marker A or B.
 * @param {string} read Subsequent Get or Remove action.
 * @param {string} point Desktop x,y in PM pels.
 */
function checkTraceMarker(trace, tag, read, point) {
    const prefix = 'Peek ' + tag + ' Q=';
    const time = trace.split(prefix)[1]?.split('@')[0];

    assert.match(time ?? '', /^[0-9A-F]{8}$/, trace);

    const sample = time + '@' + point;
    const queried = 'M=' + sample + ' P=' + point + ' C=Pad F=102';
    const expected = [
        prefix + sample + ' ' + queried,
        read + ' ' + tag + ' Q=' + sample + ' ' + queried,
    ];

    if (read === 'Remove') {
        expected.push('After empty ' + queried);
    }

    assert.ok(trace.includes(expected.join('\n')), trace);
}

/**
 * Exercises real Shift-drag input and the application's queue inspection
 * while a motion-end message for the client is waiting behind the release.
 * @param {import('playwright').Page} page Fresh local desktop.
 */
async function focusTrace(page) {
    const frame = await launch(page, 'pmtrace');

    await click(frame, 'Alpha');
    await click(frame, 'Buttons');

    const buttons = await frame.evaluate(visibleTrace);

    assert.match(buttons, /Target Hilite query=0 set=0 query=1 restore=1 query=0/);
    assert.match(buttons, /Target Default set=1 clear=1 enabled=1 radio index=0/);
    assert.match(buttons, /Target BM_CLICK .*?\nCommand id=105 source=1/);
    await click(frame, 'Reset');
    await click(frame, 'Capture');
    await click(frame, 'Queue A/B');
    checkTraceFocus(await frame.evaluate(visibleTrace));
    await capture(page, 'pmtrace-focus');

    const start = { x: 148, y: 80 }; // Blank band below the checkboxes.
    const end = { x: 300, y: 92 }; // Cross both motion thresholds.
    const origin = { x: 8, y: 20 }; // FrameX and FrameY in PMTRACE.PAS.
    const shift = '00080000'; // KC_SHIFT in the high word of mouse mp2.
    const client = await frame.locator('#filePane').boundingBox();
    const top = await frame.evaluate(() => guest.canvas.height - 1);
    const down = start.x + ',' + (top - start.y);
    const up = end.x + ',' + (top - end.y);

    await page.mouse.move(client.x + start.x, client.y + start.y);
    await page.keyboard.down('Shift');
    await page.mouse.down();
    await page.mouse.move(client.x + end.x, client.y + end.y);
    await frame.waitForFunction(
        () => !guest.busy && guest.canvas.runs.some((r) => r[3].includes('Q Move Pad')),
    );

    const press = await frame.evaluate(visibleTrace);

    assert.ok(press.includes('Q Down Pad ' + down + ' ' + shift + ' Q='), press);
    assert.ok(press.includes('Capture=1 C=Pad'), press);
    assert.ok(press.includes('Q Start Pad ' + down + ' '), press);
    assert.ok(press.includes('Q Move Pad ' + up + ' ' + shift + ' Q='), press);
    checkTraceMarker(press, 'A', 'Get', start.x + origin.x + ',' + (top - start.y + origin.y));
    await page.mouse.up();
    await page.keyboard.up('Shift');
    await frame.waitForFunction(
        () => !guest.busy && guest.canvas.runs.some((r) => r[3].includes('Q End Pad')),
    );

    const release = await frame.evaluate(visibleTrace);

    assert.ok(release.includes('Q Up Pad ' + up + ' ' + shift + ' Q='), release);
    checkTraceMarker(release, 'B', 'Remove', end.x + origin.x + ',' + (top - end.y + origin.y));
    assert.ok(release.includes('Release=1 C=- F=102\nQ End Pad ' + up + ' '), release);
    await capture(page, 'pmtrace-drag');
    await page.keyboard.press('x');
    assert.match(await frame.evaluate(visibleTrace), /Q Char 102 00010001 00000078/);
    await close(frame);
}

/**
 * Compares the glyph strips with the probe's independent EM_QUERYFIRSTCHAR
 * results, including the fixed and right-aligned entries that stay at zero.
 * @param {import('playwright').Frame} frame PMENTRY session.
 * @param {string} prefix Visible start of the auto-scrolling entries.
 * @param {string} result Expected Set, First and Length label for those entries.
 */
async function checkEntryRows(frame, prefix, result) {
    const glyphs = frame.locator('#filePane .pmText .pmGlyphs');
    const labels = await glyphs.evaluateAll((strips) =>
        strips
            .sort((a, b) => a.getBoundingClientRect().top - b.getBoundingClientRect().top)
            .map((strip) => strip.textContent.trim().replace(/\s+/g, ' ')),
    );
    const values = labels.filter((text) => /^(?:BEGIN:)?Alpha Bravo/.test(text));
    const results = labels.filter((text) => text.startsWith('Set '));
    const fixed = 'BEGIN:Alpha Bravo';
    const rejected = 'Set FALSE First 0 [B] Length 17';
    const starts = [prefix, fixed, fixed, prefix];

    assert.deepEqual(results, [result, rejected, rejected, result]);
    assert.equal(values.length, starts.length);

    for (const [index, start] of starts.entries()) {
        assert.ok(values[index].startsWith(start), values[index]);
    }
}

/**
 * Uses the first visible word to check an active PM editor's hit testing
 * after hiding BEGIN:. Then checks the static glyphs and callback order
 * on Tab, invalid input and reset. UI23 repeats this sequence on eCS.
 * @param {import('playwright').Page} page Fresh local desktop.
 */
async function entryProbe(page) {
    const frame = await launch(page, 'pmentry');
    const entry = frame.locator('#filePane input.pmField').first();
    const firstGlyph = { x: 6, y: 8 }; // Inside the first PM cell past the recessed edge.
    const skipped = 'Set TRUE First 6 [A] Length 55';

    await click(frame, 'Focus 101');
    await frame.waitForFunction(() => !guest.busy);

    assert.ok(await entry.evaluate((field) => document.activeElement === field));

    await click(frame, 'Skip 6');
    await click(frame, 'Query');
    await checkEntryRows(frame, 'Alpha Bravo', skipped);
    await entry.dblclick({ position: firstGlyph });

    const selection = await entry.evaluate((field) =>
        field.value.slice(field.selectionStart, field.selectionEnd),
    );

    assert.equal(selection, 'Alpha');
    assert.ok((await entry.inputValue()).startsWith('BEGIN:Alpha Bravo'));
    await capture(page, 'pmentry-focus');
    await page.keyboard.press('Tab');
    await frame.waitForFunction(() => !guest.busy);
    await checkEntryRows(frame, 'Alpha Bravo', skipped);
    await capture(page, 'pmentry-tab');
    await click(frame, 'Query');
    await click(frame, 'Invalid 81');
    await checkEntryRows(frame, 'Alpha Bravo', 'Set FALSE First 6 [A] Length 55');
    await click(frame, 'Reset 0');
    await checkEntryRows(frame, 'BEGIN:Alpha Bravo', 'Set TRUE First 0 [B] Length 55');

    const trace = await frame.evaluate(visibleTrace);

    assert.match(
        trace,
        /101 EN_SCROLL \(8\) First 6 Focus 101 mp2 \d+\n104 CBN_EFSCROLL \(2\) First 6/,
    );
    assert.match(
        trace,
        /101 EN_KILLFOCUS \(2\) First 6 Focus 101 mp2 \d+\n102 EN_SETFOCUS \(1\) First 0/,
    );
    assert.ok(trace.includes('Query Focus 102\nRequest 81 Focus 102\nRequest 0 Focus 102'), trace);
    assert.match(
        trace,
        /101 EN_SCROLL \(8\) First 0 Focus 102 mp2 \d+\n104 CBN_EFSCROLL \(2\) First 0/,
    );
    await capture(page, 'pmentry-reset');
    await close(frame);
}

/**
 * Reads one logical pel from the PM control layer, including at fractional
 * device scales. Text runs have separate surfaces above this backing store.
 * @param {import('playwright').Frame} frame PM Pane Probe session.
 * @param {{x:number,y:number}} point Top-left client coordinates.
 * @returns {Promise<number[]>} Visible RGB triplet below the glyph layer.
 */
async function panePixel(frame, point) {
    const canvas = frame.locator('#filePane canvas.gpi.controls').first();

    return canvas.evaluate((layer, p) => {
        const center = 0.5; // Read the middle of a PM pel on a high-density display.
        const sample = 1; // One physical pixel in each dimension.
        const x = Math.floor(((p.x + center) * layer.width) / layer.clientWidth);
        const y = Math.floor(((p.y + center) * layer.height) / layer.clientHeight);
        const [red, green, blue] = layer.getContext('2d').getImageData(x, y, sample, sample).data;

        return [red, green, blue];
    }, point);
}

/**
 * Clicks the real pane and checks the local coordinates delivered to both
 * Pascal handlers. Read the owner labels after the release has been drawn.
 * @param {import('playwright').Frame} frame PM Pane Probe session.
 * @param {{x:number,y:number}} point Top-left client coordinates.
 * @param {string} target Expected guest name and PM-local point.
 */
async function checkPaneHit(frame, point, target) {
    await frame.locator('#filePane').click({ position: point });
    await frame.waitForFunction(() => !guest.busy);

    const rows = await frame.locator('#filePane .pmText .pmGlyphs').allTextContents();
    const messages = rows
        .filter((text) => /^(Down|Up) \d+/.test(text))
        .map((text) => text.replace(/\s+/g, ' ').replace(/ \d+ /, ' '));

    assert.deepEqual(messages, ['Down ' + target, 'Up ' + target]);
}

/**
 * Confirms clipping, exposure and local input on both PM boards. Leave
 * the direct-write overlap on B for the same executable to measure on eCS.
 * @param {import('playwright').Page} page Isolated offline desktop.
 */
async function paneProbe(page) {
    const frame = await launch(page, 'pmpane');
    const spotA = { x: 139, y: 142 }; // Centers of the original yellow squares.
    const spotB = { x: 439, y: 142 };
    const moved = { x: 203, y: 176 }; // New center after Move.
    const base = { x: 260, y: 57 }; // Exposed area of the parent in A.
    const gap = { x: 14, y: 173 }; // Outside A but inside the nominal rear bounds.
    const stroke = { x: 52, y: 142 }; // Visible corner of the direct PS strokes.
    const yellow = [255, 255, 0]; // Default PM palette values in RGB order.
    const rear = [0, 128, 128];
    const pink = [255, 0, 255];
    const green = [0, 128, 0]; // Repainted back.
    const blue = [0, 0, 255]; // Repainted base.

    await label(frame, 'A front');
    await label(frame, 'B front');

    const labels = await frame.locator('#filePane .pmText .pmGlyphs').allTextContents();

    for (const covered of ['L', 'D', 'A joint', 'B joint']) {
        assert.ok(!labels.includes(covered), 'Unexpected exposed text ' + covered);
    }

    assert.deepEqual(await panePixel(frame, spotA), yellow);
    assert.deepEqual(await panePixel(frame, spotB), yellow);
    await checkPaneHit(frame, gap, 'client x=14 y=160');
    await checkPaneHit(frame, base, 'A base x=224 y=150');
    await checkPaneHit(frame, spotB, 'B front x=21 y=23');
    await checkPaneHit(frame, spotA, 'A front x=21 y=23');
    await capture(page, 'pmpane-initial');
    await click(frame, 'Move');
    await label(frame, 'A joint');
    assert.deepEqual(await panePixel(frame, spotA), rear);
    assert.deepEqual(await panePixel(frame, moved), yellow);
    await checkPaneHit(frame, spotA, 'A back x=131 y=85');
    await capture(page, 'pmpane-moved');
    await click(frame, 'Move');
    await click(frame, 'Hide');
    await label(frame, 'B joint');
    await checkPaneHit(frame, spotB, 'B back x=131 y=85');
    await click(frame, 'Show');
    await checkPaneHit(frame, spotA, 'A front x=21 y=23');
    await click(frame, 'Direct');
    await label(frame, 'using WinGetPS');
    assert.deepEqual(await panePixel(frame, stroke), pink);
    assert.deepEqual(await panePixel(frame, spotA), yellow);
    await capture(page, 'pmpane-direct');
    await click(frame, 'Redraw all');
    assert.deepEqual(await panePixel(frame, stroke), rear);
    await click(frame, 'Paint back');
    assert.deepEqual(await panePixel(frame, stroke), green);
    await click(frame, 'Paint base');
    assert.deepEqual(await panePixel(frame, base), blue);
    assert.deepEqual(await panePixel(frame, spotA), yellow);
    await capture(page, 'pmpane-paint');
    await close(frame);
}

/**
 * Reads one complete line drawn by a PM probe.
 * @param {import('playwright').Frame} frame Live probe session.
 * @param {string} prefix Unique beginning of the line.
 * @returns {Promise<string>} Label and values with spacing normalized.
 */
async function probeLine(frame, prefix) {
    const row = await frame.waitForFunction((text) => {
        if (guest.busy) {
            return false;
        }

        for (const run of (guest.canvas ?? guest.browser).runs) {
            const line = run[3].trim().replace(/\s+/gu, ' ');

            if (line.startsWith(text)) {
                return line;
            }
        }

        return false;
    }, prefix);

    return row.jsonValue();
}

/**
 * Checks cache independence, private painting and both directions of a
 * sibling reorder. The program supplies all handle values at run time.
 * @param {import('playwright').Page} page Fresh offline desktop.
 */
async function psProbe(page) {
    const frame = await launch(page, 'pmps');

    /**
     * Compares color, color table, font and position independently of HPS reuse.
     * @param {string} prefix Measurement label.
     * @returns {Promise<string>} Recorded PS attributes.
     */
    async function attributes(prefix) {
        const line = await probeLine(frame, prefix);

        assert.match(line, / PS \d+ C /u);

        return line.split(/ PS \d+ /u).at(-1);
    }

    await click(frame, 'Cache');
    await label(frame, 'Release C=1');

    const initial = await attributes('Get A ');
    const changed = await attributes('A set=');

    assert.notEqual(initial, changed);
    assert.equal(await attributes('Get B '), initial);
    assert.equal(await attributes('A with B '), changed);
    assert.equal(await attributes('Paint null '), initial);
    assert.equal(await attributes('Get C '), initial);

    await capture(page, 'pmps-cache');
    await click(frame, 'Private');
    await label(frame, 'Destroy=1');

    const saved = await attributes('C set=');

    assert.notEqual(await attributes('Inside set='), saved);
    assert.equal(await attributes('After paint '), saved);
    assert.equal(await attributes('Restore -1=1 '), await attributes('B set='));

    await capture(page, 'pmps-private');
    await click(frame, 'Clip');

    const legend = await probeLine(frame, 'Left ');
    const [, left, target, marker, right] = legend.match(
        /^Left (\d+) target (\d+) marker (\d+) right (\d+)$/u,
    );
    const original = ['Top to bottom', right, marker, target, left].join(' ');
    const reversed = ['Top to bottom', left, marker, target, right].join(' ');
    const moved = ' Bottom=1 Top=1'; // Both PMApp moves succeeded.

    assert.equal(await probeLine(frame, 'Top to bottom '), original);

    await capture(page, 'pmps-clip');
    await click(frame, 'Reverse');
    await label(frame, 'Top=1');

    assert.equal(await probeLine(frame, 'Top to bottom '), reversed + moved);

    await capture(page, 'pmps-reverse');
    await click(frame, 'Reverse');

    assert.equal(await probeLine(frame, 'Top to bottom '), original + moved);

    await click(frame, 'Clear');

    assert.ok(
        await frame.evaluate(
            () => !guest.canvas.runs.some((run) => run[3].startsWith('Top to bottom ')),
        ),
    );

    await close(frame);
}

/**
 * Verifies that nested panels deliver the same hits and keyboard navigation
 * as the Pascal guest observes on its own screen.
 * @param {import('playwright').Page} page Fresh offline desktop.
 */
async function orderProbe(page) {
    const frame = await launch(page, 'pmorder');
    const keys = frame.page().keyboard;
    const chain = 'Current QW_TOP / QW_NEXT ';
    const focus = 'Latest Focus ';

    await click(frame, 'Enum');

    const before = 'Before QW_TOP / QW_NEXT ';
    const after = 'After QW_TOP / QW_NEXT ';
    const original = (await probeLine(frame, before)).slice(before.length);
    const moved = (await probeLine(frame, after)).slice(after.length);

    assert.notEqual(original, moved);
    assert.equal(await probeLine(frame, 'Pass one '), 'Pass one ' + original);
    assert.equal(await probeLine(frame, 'Pass two '), 'Pass two ' + original);
    assert.equal(await probeLine(frame, 'Fresh pass '), 'Fresh pass ' + moved);

    await capture(page, 'pmorder-enum');
    await click(frame, 'Hit');

    assert.match(await probeLine(frame, 'Y at '), /sent -1 saved -1 default 0$/u);

    await capture(page, 'pmorder-hit');
    await click(frame, 'Bottom');

    assert.equal(await probeLine(frame, chain), chain + 'A B C NULL');

    await click(frame, 'Radio A');

    // Read records guest focus without moving it on a mouse press.
    const movements = [
        ['ArrowRight', 'B', '0 1 0'],
        ['Tab', 'C', '0 1 1'],
        ['Shift+Tab', 'B', '0 1 1'],
        ['ArrowLeft', 'A', '1 0 1'],
    ];

    for (const [key, name, checks] of movements) {
        await keys.press(key);
        await click(frame, 'Read');

        const current = await probeLine(frame, focus);

        assert.ok(current.startsWith(focus + name + ' checks A/B/C ' + checks + ' '), current);
    }

    await capture(page, 'pmorder-focus');
    await click(frame, 'Move B');

    assert.equal(await probeLine(frame, chain), chain + 'A C B NULL');

    await click(frame, 'Radio A');
    await click(frame, 'Radio B');
    await click(frame, 'Read');

    assert.equal(
        await probeLine(frame, focus),
        focus + 'B checks A/B/C 1 1 0 group indices A/B/C 0 1 1',
    );

    await capture(page, 'pmorder-moved');
    await close(frame);
}

/**
 * Reads the translated QMSG records in their original order. Table handles
 * vary across launches, so the check compares just the resulting messages.
 * @param {import('playwright').Page} page Fresh offline desktop.
 */
async function keysProbe(page) {
    const frame = await launch(page, 'pmkeys');
    // PMWIN.H messages printed by the probe as ULONG values.
    const wmNull = '00000000';
    const wmCommand = '00000020';
    const wmSysCommand = '00000021';
    const wmHelp = '00000022';
    const wmChar = '0000007A';
    const trials = [
        ['Explicit', 'F5 table ', [wmCommand, wmChar, wmHelp, wmCommand]],
        ['Current', 'Both q Q ', [wmCommand, wmChar, wmChar, wmCommand]],
        ['Disabled', 'Restore=1 disabled ', [wmNull, wmNull, wmCommand, wmHelp]],
        ['Shared ID', 'Restore=1/1 disabled ', [wmNull, wmSysCommand, wmCommand, wmNull]],
    ];

    /** Returns each output message shown in the live guest, ignoring the input records. */
    function outputMessages() {
        const messages = [];

        for (const run of guest.canvas.runs) {
            const match = /^Out H [\dA-F]+ M ([\dA-F]+) /u.exec(
                run[3].trim().replace(/\s+/gu, ' '),
            );

            if (match) {
                messages.push(match[1]);
            }
        }

        return messages;
    }

    for (const [action, prompt, expected] of trials) {
        await click(frame, action);
        await probeLine(frame, prompt);

        assert.deepEqual(await frame.evaluate(outputMessages), expected, action);
        await capture(page, 'pmkeys-' + action.toLowerCase().replaceAll(' ', '-'));
    }

    await close(frame);
}

/**
 * Verifies that the overhanging button's glyphs are clipped in the actual
 * backing pixels. The caption keeps its original origin left of the panel.
 * @param {import('playwright').Frame} frame Running PMSTACK guest.
 */
async function checkStackClip(frame) {
    const edge = 456; // EdgeX in PMSTACK.PAS, measured from the client left.
    const glyph = frame.locator('#filePane .pmText[aria-label^="++++++"] .pmGlyphs');

    /** Locate the first nontransparent column in the physical glyph strip. */
    function firstInk(canvas, left) {
        const stride = 4; // RGBA bytes in ImageData.
        const alpha = 3;
        const { width, height } = canvas;
        const origin = parseFloat(canvas.parentElement.style.left);
        const clip = Math.round(left * devicePixelRatio) - Math.round(origin * devicePixelRatio);
        const { data } = canvas.getContext('2d').getImageData(0, 0, width, height);

        let first = width;

        for (let i = alpha; i < data.length; i += stride) {
            if (data[i]) {
                first = Math.min(first, Math.floor(i / stride) % width);
            }
        }

        return { clip, first, width };
    }

    const { clip, first, width } = await glyph.evaluate(firstInk, edge);

    assert.ok(clip > 0 && first >= clip && first < width, 'E lost its clipped caption');
}

/**
 * Exercises actual pointer and Space commands over covered push buttons.
 * Compare the panel margins before and after the guest reorders two parents.
 * @param {import('playwright').Page} page Fresh offline desktop.
 */
async function stackProbe(page) {
    const frame = await launch(page, 'pmstack');
    const pane = frame.locator('#filePane');
    // PMSTACK.TXT points converted from the lower-left origin of the 380-pel client.
    const pair = { x: 176, y: 67 };
    const bevel = { x: 176, y: 41 }; // B's top inside edge.
    const left = { x: 56, y: 67 }; // Exposed part of A.
    const gap = { x: 408, y: 67 }; // E's nominal bounds outside its parent.
    const edge = { x: 510, y: 67 };
    const nested = { x: 175, y: 165 };
    const radio = { x: 135, y: 203 };
    const blue = { x: 108, y: 165 }; // D's left margin over C.
    const green = { x: 204, y: 183 }; // First exposed row below C's button.
    // Aim inside the gap. At fractional DPI the browser can round the pointer up a pel.
    const inside = { x: 204, y: 187 };
    const darkBlue = [0, 0, 128]; // Default PM palette.
    const darkGreen = [0, 128, 0];
    // Actual panel and button IDs printed by the Pascal WM_COMMAND owners.
    const a = 'owner 101 id 111 source 1 pointer 1';
    const b = 'owner 101 id 112 source 1 pointer 1';
    const space = 'owner 101 id 112 source 1 pointer 0';
    const c = 'owner 103 id 113 source 1 pointer 1';
    const d = 'owner 104 id 114 source 1 pointer 1';
    const e = 'owner 105 id 115 source 1 pointer 1';

    let total = 0;

    /**
     * Verifies the running total, including clicks that send no push command.
     * @param {string} [expected] Receiver and message fields when activated.
     */
    async function command(expected) {
        if (expected) {
            total++;

            assert.equal(await probeLine(frame, 'Last command '), 'Last command ' + expected);
        }

        const counts = await probeLine(frame, 'WM_COMMAND total ');

        assert.ok(counts.startsWith('WM_COMMAND total ' + total + ' '), counts);
    }

    /** Compare drawn captions independently of host paint order. */
    async function captions(...visible) {
        const labels = await pane.locator('.pmText .pmGlyphs').allTextContents();
        const covered = ['A Alpha', 'B Bravo', 'C Copper', 'D Denim', 'Radio'];

        assert.deepEqual(labels.filter((text) => covered.includes(text)).sort(), visible.sort());
    }

    await label(frame, 'B Bravo');
    await captions('B Bravo', 'D Denim');
    await pane.hover({ position: pair });

    const raised = await panePixel(frame, bevel);

    await page.mouse.down();

    try {
        assert.notDeepEqual(await panePixel(frame, bevel), raised);
        await command();
        await capture(page, 'pmstack-pressed');
    } finally {
        await page.mouse.up();
    }

    await command(b);
    await page.keyboard.press('Space');
    await command(space);
    await click(frame, 'Block');

    assert.match(await probeLine(frame, 'QW_TOP '), /pair B A .*enabled A B 1 0$/u);

    await pane.click({ position: pair });
    await command();
    await pane.click({ position: left });
    await command(a);
    await capture(page, 'pmstack-disabled');
    await click(frame, 'Enable');
    await click(frame, 'A top');
    await captions('A Alpha', 'D Denim');
    await pane.click({ position: pair });
    await command(a);
    await click(frame, 'Align');
    await click(frame, 'A low');
    await captions('B Bravo', 'D Denim');
    await pane.click({ position: pair });
    await command(b);
    await capture(page, 'pmstack-aligned');
    await click(frame, 'Align');
    await pane.click({ position: gap });
    await command();
    await pane.click({ position: edge });
    await command(e);
    await checkStackClip(frame);
    await capture(page, 'pmstack-clipped');

    assert.deepEqual(await panePixel(frame, blue), darkBlue);
    await pane.click({ position: blue });
    await command();
    await pane.click({ position: radio });
    await command(d);
    await click(frame, 'Panels');
    await captions('B Bravo', 'C Copper', 'Radio');
    assert.deepEqual(await panePixel(frame, green), darkGreen);
    assert.deepEqual(await panePixel(frame, inside), darkGreen);
    await pane.click({ position: inside });
    await command();
    await pane.click({ position: nested });
    await command(c);
    await pane.click({ position: radio });
    await command();
    assert.match(await probeLine(frame, 'WM_CONTROL '), /BN_CLICKED 1 checked 1$/u);
    await capture(page, 'pmstack-exposed');
    await click(frame, 'Panels');
    await captions('B Bravo', 'D Denim');
    assert.deepEqual(await panePixel(frame, blue), darkBlue);
    await pane.click({ position: nested });
    await command(d);
    await capture(page, 'pmstack-restored');
    await close(frame);
}

/**
 * Replays PMCLIP.TXT on actual web inputs, including points where a
 * WC_BUTTON covers an entry, MLE bar or list bar. The Pascal owner reads
 * back both edited fields after a move, reorder and full occlusion.
 * @param {import('playwright').Page} page Fresh offline desktop.
 */
async function clipProbe(page) {
    const frame = await launch(page, 'pmclip');
    const pane = frame.locator('#filePane');
    const inputs = pane.locator('input.pmField');
    // Convert PMCLIP.TXT's lower-left coordinates to the 420-pel client.
    const text = { x: 209, y: 62 };
    const targets = [
        { position: text, id: 111, caption: 'T Text' },
        { position: { x: 340, y: 180 }, id: 112, caption: 'V Vertical' },
        { position: { x: 178, y: 249 }, id: 113, caption: 'H Horizontal' },
        { position: { x: 588, y: 180 }, id: 114, caption: 'S List' },
    ];
    const left = { x: 26, y: 52 }; // Exposed entry A, left of T.
    const row = { x: 22, y: 115 }; // First MLE line.
    const choice = { x: 425, y: 140 }; // Third visible list row, above S.
    const partial = { x: 366, y: 50 }; // A and B when B starts at x=322.
    const inside = { x: 211, y: 50 }; // B fully within A, starting at x=121.
    const counts = { T: 0, V: 0, H: 0, S: 0 }; // Only the four push commands.
    const separate = 2; // Independent WC_ENTRYFIELD widgets.
    const single = 1; // B hidden entirely by A.

    /**
     * Sample both MLE bar canvases in physical pixels. The list bar uses
     * CSS clipping, so check its live hit targets in client coordinates.
     * @param {HTMLElement} client PM client in the guest iframe.
     * @returns {boolean[][]} First arrow, center and last arrow of each bar.
     */
    function sampleBars(client) {
        const pixel = 1; // Read a single backing pixel per sample.
        const transparent = 0; // Alpha where a covering button owns the pixel.
        const alpha = 3; // RGBA channel.
        const result = [];

        for (const bar of client.querySelectorAll('canvas.pmScroll')) {
            const { width, height } = bar;
            const ctx = bar.getContext('2d');
            const across = width > height;
            const radius = Math.floor(Math.min(width, height) / 2);
            const length = Math.max(width, height);
            const offsets = [radius, Math.floor(length / 2), length - radius];

            result.push(
                offsets.map((offset) => {
                    const x = across ? offset : radius;
                    const y = across ? radius : offset;

                    return ctx.getImageData(x, y, pixel, pixel).data[alpha] !== transparent;
                }),
            );
        }

        const list = client.querySelector('canvas.pmListBar');
        const box = list.getBoundingClientRect();
        const x = box.left + box.width / 2;
        const offsets = [box.width / 2, box.height / 2, box.height - box.width / 2];

        result.push(offsets.map((y) => document.elementFromPoint(x, box.top + y) === list));

        return result;
    }

    /**
     * Check the two arrows and the center of each strip independently.
     * @param {boolean} covered Whether the buttons are in front of the bars.
     */
    async function checkBars(covered) {
        const strip = [true, !covered, true];

        assert.deepEqual(await pane.evaluate(sampleBars), [strip, strip, strip]);
    }

    /** Press the button over each underlying input and verify every command at its owner. */
    async function pressMasks() {
        await checkBars(true);

        const captions = await pane.locator('.pmText .pmGlyphs').allTextContents();
        const visible = captions.map((caption) => caption.trim().replace(/\s+/gu, ' '));

        for (const { position, id, caption } of targets) {
            assert.ok(visible.includes(caption), caption);
            await pane.click({ position });

            counts[caption[0]]++;

            const { T, V, H, S } = counts;
            const expected = `WM_COMMAND T ${T} V ${V} H ${H} S ${S} id ${id} source 1 pointer 1`;

            assert.equal(await probeLine(frame, 'WM_COMMAND '), expected);
        }
    }

    /**
     * Type through the front field chosen by the browser at a client point.
     * Read requests BS_NOPOINTERFOCUS and samples the actual guest controls.
     * @param {{x:number,y:number}} position Client point to target.
     * @param {string} name Focus tag from the Pascal window.
     * @param {string} prefix Distinctive text to insert at the start of the line.
     * @param {string} original Expected beginning of that line before this edit.
     */
    async function typeAt(position, name, prefix, original) {
        await pane.click({ position });
        await page.keyboard.press('Home');
        await page.keyboard.type(prefix);

        const active = frame.locator('#filePane .pmField:focus');

        assert.ok((await active.inputValue()).startsWith(prefix + original));

        if (name === 'M') {
            await capture(page, 'pmclip-edit');
        }

        await click(frame, 'Read');

        const order = await probeLine(frame, 'Top ');
        const result = await probeLine(frame, name === 'M' ? 'MLE lines ' : name + ' first ');

        assert.ok(order.endsWith('Focus ' + name), order);
        assert.ok(result.includes(prefix + original), result);
    }

    assert.equal(await frame.evaluate(() => guest.title), 'PM Clip Probe 1.0');
    assert.equal(await inputs.count(), separate);
    await capture(page, 'pmclip-strips');
    await pressMasks();
    await typeAt(left, 'A', 'EDIT-', 'A left');
    await typeAt(row, 'M', 'MLE-', 'Line 1');
    await pane.click({ position: choice });
    await click(frame, 'Read');

    assert.match(await probeLine(frame, 'List top '), /selection 2 Item 3 /u);
    await click(frame, 'Behind');
    await checkBars(false);
    await typeAt(text, 'A', 'NEW-', 'EDIT-A left');
    await click(frame, 'Move B');
    await typeAt(partial, 'B', 'PART-', 'B second');
    await click(frame, 'A top');
    await typeAt(partial, 'A', 'TOP-', 'NEW-EDIT-A');
    await capture(page, 'pmclip-partial');
    await click(frame, 'B top');
    await click(frame, 'Move B');
    await typeAt(inside, 'B', 'IN-', 'PART-B');
    await capture(page, 'pmclip-inside');
    await click(frame, 'A top');

    assert.equal(await inputs.count(), single);
    assert.ok((await inputs.inputValue()).startsWith('TOP-NEW-EDIT-A'));
    await click(frame, 'B top');
    assert.equal(await inputs.count(), separate);
    await click(frame, 'Move B');
    await click(frame, 'Covers');
    await pressMasks();
    assert.match(await probeLine(frame, 'B first '), /IN-PART-B second field$/u);
    assert.match(await probeLine(frame, 'MLE lines '), /MLE-Line 1 /u);
    await capture(page, 'pmclip-restored');
    await close(frame);
}

/**
 * Exercise BS_NOPOINTERFOCUS with an actual browser selection and pending
 * text. A correct WinQueryFocus result alone cannot detect a blurred input.
 * @param {import('playwright').Page} page Fresh offline desktop.
 */
async function clipFocusProbe(page) {
    const frame = await launch(page, 'pmclip');
    const pane = frame.locator('#filePane');
    // Exposed text in A, the first MLE row and B, in top-left client pels.
    const fields = [
        { name: 'A', position: { x: 30, y: 52 }, original: 'A left' },
        { name: 'M', position: { x: 22, y: 115 }, original: 'Line 1' },
        { name: 'B', position: { x: 465, y: 51 }, original: 'B second' },
    ];
    const choice = { x: 425, y: 140 }; // Third visible row of the WC_LISTBOX.
    const button = { x: 209, y: 62 }; // Ordinary T button takes focus.
    const prefix = 'DONE';
    const keep = 'DO';
    const replacement = 'Z';

    /** Read focus and selection from the live HTML widget and guest frame. */
    function focusState() {
        const active = document.activeElement;

        return {
            host: active.dataset.handle,
            guest: String(guest.canvas.focus),
            start: active.selectionStart,
            end: active.selectionEnd,
            direction: active.selectionDirection,
        };
    }

    for (const { name, position, original } of fields) {
        await pane.click({ position });
        await page.keyboard.press('Home');
        await page.keyboard.type(prefix);
        await page.keyboard.press('Shift+ArrowLeft');
        await page.keyboard.press('Shift+ArrowLeft');

        const before = await frame.evaluate(focusState);

        assert.equal(before.host, before.guest);
        assert.equal(before.start, keep.length);
        assert.equal(before.end, prefix.length);
        assert.equal(before.direction, 'backward');
        await click(frame, 'Read');

        const order = await probeLine(frame, 'Top ');

        assert.ok(order.endsWith('Focus ' + name), order);
        assert.deepEqual(await frame.evaluate(focusState), before, name + ' after Read');

        const sample = await probeLine(frame, name === 'M' ? 'MLE lines ' : name + ' first ');

        assert.ok(sample.includes(`sel ${keep.length},${prefix.length} ${prefix}`), sample);

        // The next key must replace NE in the same field without another click.
        await page.keyboard.type(replacement);

        const active = pane.locator('.pmField:focus');
        const edited = keep + replacement + original;

        assert.ok((await active.inputValue()).startsWith(edited), name);
        await click(frame, 'Read');

        const row = await probeLine(frame, name === 'M' ? 'MLE lines ' : name + ' first ');

        assert.ok(row.includes(edited), row);
    }

    await pane.click({ position: choice });
    await click(frame, 'Read');

    const list = await frame.evaluate(focusState);

    assert.match(await probeLine(frame, 'Top '), /Focus L$/u);
    assert.match(await probeLine(frame, 'List top '), /selection 2 Item 3 /u);
    assert.equal(list.host, list.guest);
    await page.keyboard.press('ArrowDown');
    await click(frame, 'Read');

    assert.match(await probeLine(frame, 'List top '), /selection 3 Item 4 /u);
    await pane.click({ position: button });

    assert.match(await probeLine(frame, 'Top '), /Focus T$/u);
    assert.equal(await frame.evaluate(() => document.activeElement.matches('.pmField')), false);
    await close(frame);
}

/**
 * Reads a point from the list's shared row image in logical PM pels.
 * @param {import('playwright').Locator} rows Visible WC_LISTBOX artwork.
 * @param {{x:number,y:number}} point Sample within the list interior.
 */
async function listPixel(rows, point) {
    return rows.evaluate((layer, pos) => {
        const sample = 1; // Sample a single device pixel inside the solid brush.
        const x = Math.floor((pos.x * layer.width) / layer.clientWidth);
        const y = Math.floor((pos.y * layer.height) / layer.clientHeight);
        const [red, green, blue] = layer.getContext('2d').getImageData(x, y, sample, sample).data;

        return [red, green, blue];
    }, point);
}

/**
 * Checks owner callbacks, visible rows and guest readback using PMLIST.EXE.
 * @param {import('playwright').Page} page Private list probe.
 */
async function listProbe(page) {
    const frame = await launch(page, 'pmlist');
    const pane = frame.locator('#filePane');
    const fields = pane.locator('select.pmField[size]');
    const rows = pane.locator('canvas.pmChoiceRows').last();
    // PMLIST.PAS draws its own selection and an eight-pel square on each row.
    const marker = [0, 128, 128];
    const selected = [0, 0, 128];
    const plain = [255, 255, 255];
    const icon = { x: 8, y: 11 };
    const first = { x: 173, y: 11 };
    const second = { x: 173, y: 33 };
    const baker = { x: 490, y: 67 }; // Second row in list 103.
    const right = { x: 189, y: 175 }; // Horizontal increment arrow in list 101.
    const down = { x: 624, y: 159 }; // Vertical increment arrow in list 103.
    const echo = { x: 277, y: 66 }; // First combo row after Top 5.
    const targetTop = 5; // ScrollIndex in the list probe.
    const height = 22; // WM_MEASUREITEM height, in logical pels.

    await rows.waitFor();
    assert.deepEqual(await listPixel(rows, icon), marker);
    assert.deepEqual(await listPixel(rows, first), selected);
    assert.deepEqual(await listPixel(rows, second), plain);

    await pane.click({ position: baker });
    await click(frame, 'Read');
    assert.match(await probeLine(frame, '103 top '), /sel 1 tag 702 Baker$/u);
    assert.match(await probeLine(frame, 'WM_MEASUREITEM '), /WM_DRAWITEM 8 changes 2$/u);
    assert.deepEqual(await listPixel(rows, first), plain);
    assert.deepEqual(await listPixel(rows, second), selected);

    await click(frame, 'Top 5');
    await frame.waitForFunction((top) => {
        const last = Array.from(document.querySelectorAll('#filePane select.pmField[size]')).at(-1);

        return last?.scrollTop === top;
    }, targetTop * height);
    await pane.click({ position: down });
    await pane.click({ position: right });
    await click(frame, 'Read');
    assert.match(await probeLine(frame, '101 top '), /^101 top 5 sel 0/u);
    assert.match(await probeLine(frame, '102 top '), /^102 top 5 sel 0/u);
    assert.match(await probeLine(frame, '103 top '), /^103 top 6 sel 1/u);
    assert.match(await probeLine(frame, 'Select 101/'), /Scroll 1 0 0 /u);
    assert.deepEqual(await listPixel(rows, icon), marker);

    await click(frame, 'List off');
    assert.ok(await fields.nth(1).isDisabled());

    const area = await pane.boundingBox();

    await page.mouse.click(area.x + echo.x, area.y + echo.y);
    await click(frame, 'Enable');
    assert.match(await probeLine(frame, '102 top '), /^102 top 5 sel 0/u);
    await pane.click({ position: echo });
    await click(frame, 'Read');
    assert.match(await probeLine(frame, '102 top '), /^102 top 5 sel 5 .*Echo$/u);

    await click(frame, 'Height');
    await click(frame, 'Width');
    await click(frame, 'Read');
    assert.equal(await probeLine(frame, 'LM_SETITEMWIDTH '), 'LM_SETITEMWIDTH 480 rc 101/103 1 1');
    assert.match(await probeLine(frame, 'WM_MEASUREITEM '), /^WM_MEASUREITEM 19 index 17 /u);

    // Only the owner-drawn list should receive these two LN_SCROLL notices.
    const horizontalPels = 18; // Pan past the marker and back without hitting the far end.

    for (const deltaX of [horizontalPels, -horizontalPels]) {
        await fields.last().dispatchEvent('wheel', { deltaX, cancelable: true });
    }

    await click(frame, 'Read');
    assert.match(await probeLine(frame, 'Select 101/'), /Scroll 1 0 2 /u);
    assert.match(await probeLine(frame, '103 top '), /sel 1 tag 702 Baker$/u);
    await click(frame, 'Batch A-Z');
    assert.match(await probeLine(frame, '101 top '), /tag 701 Kilo first Able last Zulu$/u);

    await capture(page, 'pmlist');
    await close(frame);
}

/**
 * Checks that the active notebook page is independent of a press or cursor.
 * PMBOOK's second template must stay unloaded until a confirmed page turn.
 * @param {import('playwright').Page} page Private notebook probe.
 */
async function bookProbe(page) {
    const frame = await launch(page, 'pmbook');
    const pane = frame.locator('#filePane');
    const pending = 'WM_INITDLG Now 1 Later 0';
    const loaded = 'WM_INITDLG Now 1 Later 1';
    const inset = { x: 3, y: 6 }; // Inside the tab label in logical client pels.

    await label(frame, 'Immediate dialog');

    const area = await pane.boundingBox();

    assert.ok(area);

    /**
     * Locates a tab by its text above the page, independent of the title width.
     * @param {string} caption Tab label.
     */
    async function moveToTab(caption) {
        const pos = await frame.evaluate(
            (text) => guest.canvas.runs.find((run) => run[3] === text)?.slice(0, 2),
            caption,
        );

        assert.ok(pos, 'Missing tab ' + caption);
        await page.mouse.move(area.x + pos[0] + inset.x, area.y + pos[1] + inset.y);
    }

    await moveToTab('Later');
    await page.mouse.down();
    await moveToTab('Shared');
    await page.mouse.up();

    assert.match(await probeLine(frame, 'Top '), /^Top 1 HWND /u);
    assert.ok((await probeLine(frame, 'WM_INITDLG ')).startsWith(pending));

    await click(frame, 'Now');
    await page.keyboard.press('ArrowRight');

    assert.match(await probeLine(frame, 'Top '), /^Top 1 HWND /u);
    assert.ok((await probeLine(frame, 'WM_INITDLG ')).startsWith(pending));

    await capture(page, 'pmbook-cursor');
    await page.keyboard.press('Enter');
    await label(frame, 'Deferred dialog');

    assert.match(await probeLine(frame, 'Top '), /^Top 2 HWND /u);
    assert.ok((await probeLine(frame, 'WM_INITDLG ')).startsWith(loaded));
    assert.equal(await probeLine(frame, 'Pending '), 'Pending 2 Init 2 Selected 2');

    await click(frame, 'Now');
    await label(frame, 'Immediate dialog');
    await click(frame, 'Later');
    await label(frame, 'Deferred dialog');

    assert.equal(await probeLine(frame, 'Pending '), 'Pending 2 Selected 2');

    await moveToTab('Shared');
    await page.mouse.down({ button: 'right' });
    await page.mouse.up({ button: 'right' });

    const pageList = frame.locator('.popup[role="menu"]');

    await pageList.waitFor();
    assert.deepEqual(await pageList.locator('button').allTextContents(), [
        'Now',
        'Later',
        'Shared',
    ]);
    await pageList.getByRole('menuitem', { name: 'Now' }).click();
    await label(frame, 'Immediate dialog');
    assert.match(await probeLine(frame, 'Top '), /^Top 1 HWND /u);

    await capture(page, 'pmbook');
    await close(frame);
}

/**
 * Edits four stock entries and moves a nested group between two PM parents.
 * The frame and its left sibling must survive without an upper-strip button.
 * @param {import('playwright').Page} page PMSTRIP offline desktop.
 */
async function stripProbe(page) {
    const frame = await launch(page, 'pmstrip');
    const tools = frame.locator('#toolbar input.pmField');
    const body = frame.locator('#filePane input.pmField');
    const nested = 1; // Second entry, inside PMSTRIP's movable group.
    const move = 52; // Horizontal difference between the two guest positions.
    const pair = 2; // Initial entry count in each parent.
    const inside = 370; // Guest height inside the fixed frame, including the upper strip.

    await label(frame, 'Left sibling');

    assert.equal(await tools.count(), pair);
    assert.equal(await body.count(), pair);

    const titles = await frame.evaluate(() => guest.strip.runs.map((run) => run[3]));

    assert.ok(titles.includes('Top A') && titles.includes('B'));

    const geometry = await frame.evaluate(() => {
        const strip = document.querySelector('#toolbar .toolBackground');

        return {
            height: (guest.canvas ?? guest.browser).height + guest.toolbarHeight,
            painted: strip.width > 0 && strip.offsetWidth === guest.strip.width,
        };
    });

    assert.equal(geometry.height, inside);
    assert.ok(geometry.painted, 'Paint upper field borders before the first edit');

    await capture(page, 'pmstrip');
    await click(frame, 'Read');

    assert.equal(await probeLine(frame, 'A '), 'A top alpha');
    assert.equal(await probeLine(frame, 'B nested '), 'B nested beta');
    assert.equal(await probeLine(frame, 'C '), 'C body gamma');
    assert.equal(await probeLine(frame, 'D '), 'D body delta');

    /**
     * Edits through an actual focused control, then reads the text through PMApp.
     * @param {import('playwright').Locator} field Target entry at its live position.
     * @param {string} row Unique prefix in the Pascal report.
     * @param {string} value Replacement text.
     */
    async function typeAndRead(field, row, value) {
        await field.click();
        await field.selectText();
        await page.keyboard.type(value);
        await click(frame, 'Read');

        assert.equal(await probeLine(frame, row + ' ' + value), row + ' ' + value);
    }

    await typeAndRead(tools.first(), 'A', 'first');
    await typeAndRead(tools.nth(nested), 'B', 'second');
    await typeAndRead(body.first(), 'C', 'third');
    await typeAndRead(body.last(), 'D', 'fourth');

    const second = tools.nth(nested);
    const handle = await second.getAttribute('data-handle');
    const start = await second.evaluate((entry) => entry.offsetLeft);

    await click(frame, 'Move B');

    assert.equal(await second.evaluate((entry) => entry.offsetLeft), start + move);
    assert.equal(await second.inputValue(), 'second');

    await click(frame, 'Move B');
    await click(frame, 'Parent B');

    const moved = frame.locator('#filePane input[data-handle="' + handle + '"]');

    assert.equal(await tools.count(), pair - 1);
    assert.equal(await moved.inputValue(), 'second');

    await typeAndRead(moved, 'B', 'moved');
    await click(frame, 'Top');

    assert.equal(await tools.count(), 0);

    await typeAndRead(moved, 'B', 'only body');
    await click(frame, 'Left');
    await click(frame, 'Read');

    assert.equal(await probeLine(frame, 'D '), 'D fourth');

    await click(frame, 'Left');
    await click(frame, 'Top');
    await click(frame, 'Parent B');
    await label(frame, 'Left sibling');

    assert.equal(await tools.count(), pair);
    assert.equal(await body.count(), pair);
    assert.equal(await second.inputValue(), 'only body');
    assert.equal(await tools.first().inputValue(), 'first');

    await close(frame);
}

/**
 * Checks the clipped automatic and manual notebook pages with PMPAGE.
 * The program reports sizes, hits and WM_SIZE order in its own controls.
 * @param {import('playwright').Page} page Desktop under test.
 */
async function pageProbe(page) {
    const frame = await launch(page, 'pmpage');
    const pane = frame.locator('#filePane');
    // PMPAGE places Target at (317, 131), 96 by 28 pels. Edge bisects it.
    const left = 317;
    const top = 131;
    const width = 96;
    const height = 28;
    const position = { x: left + width / 2, y: top + height / 2 };

    await click(frame, 'Target');
    await click(frame, 'Edge');

    assert.match(await probeLine(frame, 'Order '), /^Order \[NA\]/u);

    await capture(page, 'pmpage-edge');
    await pane.click({ position });
    await click(frame, 'Read');

    assert.match(await probeLine(frame, 'Automatic ('), /Hits 1$/u);

    await click(frame, 'Target');

    assert.match(await probeLine(frame, 'Automatic ('), /Hits 2$/u);

    await click(frame, 'Narrow');
    await pane.click({ position });
    await click(frame, 'Read');

    assert.match(await probeLine(frame, 'Automatic ('), /Hits 2$/u);

    await click(frame, 'Manual');
    await click(frame, 'Fit manual');
    await click(frame, 'Wide');

    assert.match(await probeLine(frame, 'Top '), /^Top Manual /u);
    assert.match(await probeLine(frame, 'Order '), /^Order \[NA\]/u);
    assert.equal(
        await frame.evaluate(() => guest.canvas.runs.some((run) => run[3] === 'Target')),
        false,
    );

    await click(frame, 'Fit manual');

    assert.match(await probeLine(frame, 'Order '), /^Order \[M\]/u);

    await click(frame, 'Target');

    assert.match(await probeLine(frame, 'Manual ('), /Hits 1$/u);

    await close(frame);
}

/**
 * Exercises PMBAND's duplicate control rows through the real input bindings.
 * The two parents receive the same pointer and keyboard gestures.
 * @param {import('playwright').Page} page Desktop under test.
 */
async function bandProbe(page) {
    const frame = await launch(page, 'pmband');
    // Centers, spin triangles, list row and slider end in PMBAND's top-left pels.
    const check = { x: 191, y: 22 };
    const radio = { x: 399, y: 22 };
    const up = { x: 227, y: 75 };
    const down = { x: 236, y: 84 };
    const arm = { x: 320, y: 130 };
    const beyond = { x: 450, y: 158 };
    const earth = { x: 466, y: 101 };
    const rows = [
        { selector: '#toolbar .pmFrameStrip', title: 'Upper frame', text: 'upper' },
        { selector: '#filePane', title: 'Client', text: 'client' },
    ];

    await label(frame, 'Read both');
    await capture(page, 'pmband');

    for (const { selector, title, text } of rows) {
        const pane = frame.locator(selector);
        const box = await pane.boundingBox();
        const width = await pane.evaluate((surface) => surface.offsetWidth);
        const scale = box.width / width;
        const entry = pane.locator('input.pmField');

        /**
         * Keeps the mouse down across separate HWNDs and across the client edge.
         * @param {{x:number, y:number}} from Press point.
         * @param {{x:number, y:number}} to Release point.
         */
        async function drag(from, to) {
            await page.mouse.move(box.x + scale * from.x, box.y + scale * from.y);
            await page.mouse.down();
            await page.mouse.move(box.x + scale * to.x, box.y + scale * to.y);
            await page.mouse.up();
        }

        /**
         * Reads only this row. A stale report from its peer cannot satisfy
         * the result because PMBAND increments the row's own read counter.
         * @param {string} first Expected report starting with the read count.
         * @param {string} second Expected spin, slider, text and focus fields.
         */
        async function read(first, second) {
            if (text === 'upper') {
                await frame.locator('#toolbar .pmToolbarButton[aria-label="Read upper"]').click();
            } else {
                await click(frame, 'Read client');
            }

            const name = title + ' Read ';
            const summary = await probeLine(frame, name);
            const values = await frame.evaluate((prefix) => {
                const lines = guest.canvas.runs
                    .filter((run) => run[3].includes('   '))
                    .sort((a, b) => a[1] - b[1])
                    .map((run) => run[3].trim().replace(/\s+/gu, ' '));

                return lines[lines.findIndex((line) => line.startsWith(prefix)) + 1];
            }, name);

            assert.equal(summary, name + first);
            assert.equal(values, second);
        }

        await drag(check, radio);
        await drag(up, down);
        await read(
            '1 Check 0 A 1 B 0 Choice Red List Mercury',
            'Spin 5 Slider 5 Entry [' + text + '] Focus Other',
        );

        for (const position of [check, radio, up]) {
            await pane.click({ position });
        }

        await drag(arm, beyond);
        await read(
            '2 Check 1 A 0 B 1 Choice Red List Mercury',
            'Spin 6 Slider 10 Entry [' + text + '] Focus Spin',
        );

        await pane.locator('select.pmField:not([size])').click();
        await page.keyboard.press('ArrowDown');
        await page.keyboard.press('Enter');
        await pane.click({ position: earth });
        await read(
            '3 Check 1 A 0 B 1 Choice Green List Earth',
            'Spin 6 Slider 10 Entry [' + text + '] Focus List',
        );

        await entry.click();
        await entry.selectText();
        await page.keyboard.type('plans');
        await read(
            '4 Check 1 A 0 B 1 Choice Green List Earth',
            'Spin 6 Slider 10 Entry [plans] Focus Entry',
        );

        assert.ok(await entry.evaluate((field) => field === document.activeElement));

        await page.keyboard.press('Shift+ArrowLeft');
        await page.keyboard.type('t');
        await read(
            '5 Check 1 A 0 B 1 Choice Green List Earth',
            'Spin 6 Slider 10 Entry [plant] Focus Entry',
        );

        await pane.click({ position: radio });
        await read(
            '6 Check 1 A 0 B 1 Choice Green List Earth',
            'Spin 6 Slider 10 Entry [plant] Focus B',
        );
    }

    await close(frame);
}

/**
 * Covers both PMBAND Read buttons with the program's WC_STATIC children.
 * Hit the middle, both exposed ends and a fully covered captured handle.
 * @param {import('playwright').Page} page Desktop under test.
 */
async function coverProbe(page) {
    const frame = await launch(page, 'pmband');
    const top = frame.locator('#toolbar .pmFrameStrip');
    const body = frame.locator('#filePane');
    const labels = ['Upper frame Read ', 'Client Read '];
    // PMBAND uses read buttons at x=500..599 with a cover at x=532..567.
    const middle = 550;
    const left = 515;
    const right = 590;
    const row = 22;

    /** Reads each owner's count without pressing a button.
     * @param {number} upper Expected count in the frame.
     * @param {number} client Expected count in FID_CLIENT.
     */
    async function counts(upper, client) {
        for (const [i, count] of [upper, client].entries()) {
            const line = await probeLine(frame, labels[i]);

            assert.ok(line.startsWith(labels[i] + count + ' '), line);
        }
    }

    await click(frame, 'Read both');
    await click(frame, 'Cover');
    await label(frame, 'Mid');
    await capture(page, 'pmband-split');

    const surfaces = [await top.boundingBox(), await body.boundingBox()];

    for (const box of surfaces) {
        await page.mouse.click(box.x + middle, box.y + row);
    }

    await counts(1, 1);

    for (const box of surfaces) {
        for (const x of [left, right]) {
            await page.mouse.click(box.x + x, box.y + row);
        }
    }

    await counts(3, 3);

    const target = frame.locator('#toolbar .pmToolbarButton[aria-label="Read upper"]');
    const held = await target.elementHandle();

    await click(frame, 'After 2s');
    await page.mouse.move(surfaces[0].x + right, surfaces[0].y + row);
    await page.mouse.down();

    try {
        await label(frame, 'Covered');

        assert.ok(await held.evaluate((button) => button.isConnected && button.tabIndex < 0));
    } finally {
        await page.mouse.up();
        await held.dispose();
    }

    await target.waitFor({ state: 'detached' });
    await counts(3, 3);

    for (const box of surfaces) {
        await page.mouse.click(box.x + middle, box.y + row);
    }

    await counts(3, 3);
    await click(frame, 'Cover');
    await target.click();
    await counts(4, 3);
    await close(frame);
}

/**
 * Exercises three custom PM desktop windows sharing their class procedure.
 * @param {import('playwright').Page} page PMDESK offline desktop.
 */
async function deskProbe(page) {
    const frame = await launch(page, 'pmdesk');
    const pane = frame.locator('#filePane');
    const overlapX = 170; // PMDESK's two overlapping rectangles.
    const badgeX = 372; // Inside the independent HT_TRANSPARENT badge.
    const sampleY = 145; // Common horizontal line in PM client pels.
    const height = await frame.evaluate(() => guest.canvas.height);
    const y = height - 1 - sampleY;
    const overlap = { x: overlapX, y };

    await click(frame, 'Show layers');
    await label(frame, 'Right raised');
    await capture(page, 'pmdesk-right');

    //PMDESK returns distinct hit codes in the low word, with KC_SHIFT in the high word
    await pane.click({ position: overlap, modifiers: ['Shift'] });
    await label(frame, 'Press on Right');
    await label(frame, 'Hit and flags   Down 912/8   Up 912/8   Click 912/8');
    await click(frame, 'Swap order');
    await label(frame, 'Left raised');
    await capture(page, 'pmdesk-left');
    await pane.click({ position: overlap });
    await label(frame, 'Press on Left');
    await label(frame, 'Hit and flags   Down 701/0   Up 701/0   Click 701/0');
    await pane.click({ position: { x: badgeX, y } });
    await label(frame, 'Press on client');
    await click(frame, 'Hide layers');
    await label(frame, 'No layers visible');
    await click(frame, 'Cascade');
    await frame.locator('#pmPopup:focus').waitFor();

    /**
     * Checks the layer covering the sample and the independent keyboard owner.
     * @param {string} text Caption of the front desktop child.
     */
    async function checkFront(text) {
        await frame.waitForFunction(
            (label) => !guest.busy && guest.canvas.runs.some((r) => r[3] === label),
            text + ' raised',
        );

        const visible = await frame.evaluate(({ x, y }) => {
            const area = document.getElementById('filePane');
            const rect = area.getBoundingClientRect();
            const node = document.elementFromPoint(
                rect.left + (x * rect.width) / area.offsetWidth,
                rect.top + (y * rect.height) / area.offsetHeight,
            );
            const popup = guest.canvas.popup;
            const layers = [popup, ...popup.parents];
            const front = layers.find((item) => String(item.handle) === node?.dataset.handle);

            return [front?.text, popup.text, document.activeElement.id];
        }, overlap);

        assert.deepEqual(visible, [text, 'Right', 'pmPopup']);
    }

    await checkFront('Right');
    await capture(page, 'pmdesk-cascade');
    await page.keyboard.press('F6');
    await checkFront('Left');
    await capture(page, 'pmdesk-owner');
    await page.keyboard.press('Escape');
    await frame.locator('.pmAncestor').waitFor({ state: 'detached' });
    await frame.locator('#pmPopup:focus').waitFor();
    await label(frame, 'Focus = Left');
    await page.keyboard.press('Escape');
    await frame.locator('#pmPopup').waitFor({ state: 'detached' });
    await label(frame, 'Layers closed');
    await click(frame, 'Cascade');
    await frame.locator('#pmPopup:focus').waitFor();
    await pane.click({ position: { x: badgeX, y } });
    await frame.locator('#pmPopup').waitFor({ state: 'detached' });
    await label(frame, 'Layers closed');
    await close(frame);
}

/**
 * Uses the desktop folder command on an original bundled archive. An unexpected
 * file must leave the desktop alone. A valid ZIP exposes its sibling documents
 * in the guest directory without a custom adapter.
 * @param {import('playwright').Page} page A fresh offline desktop.
 */
async function zipFolder(page) {
    const sample = path.resolve(__dirname, '../apps/bitmap.zip');
    const original = fs.readFileSync(sample);
    const documentPath = 'C:\\BITMAP\\LICENSE.HTM';
    const picker = page.locator('#zipFolder');
    const frames = page.locator('iframe');

    await page.goto(pathToFileURL(path.join(target, 'index.html')).href);
    await frames.first().waitFor({ state: 'attached' });

    const before = await frames.count();

    await picker.setInputFiles({
        name: 'other.txt',
        mimeType: 'text/plain',
        buffer: Buffer.from('No archive'),
    });
    await page.locator('#notice:visible').waitFor();

    assert.match(await page.locator('#notice').textContent(), /ZIP/);
    assert.equal(await frames.count(), before);
    assert.equal(await picker.inputValue(), '');

    await page.locator('#start').click();

    const [chooser] = await Promise.all([
        page.waitForEvent('filechooser'),
        page.locator('#openZipFolder').click(),
    ]);

    assert.ok(!chooser.isMultiple());

    await chooser.setFiles(sample);

    const window = await frames.last().elementHandle();
    const client = await window.contentFrame();

    await client.waitForFunction(
        (name) => typeof guest !== 'undefined' && !guest?.busy && guest?.files?.includes(name),
        documentPath,
    );

    assert.equal(await picker.inputValue(), '');
    assert.deepEqual(fs.readFileSync(sample), original);

    await close(client);
}

/**
 * Exercises DosStartSession through the original guest's address field.
 * A second machine must start the requested ZIP companion and leave its
 * caller's editor alive. No network or host file access is involved.
 * @param {import('playwright').Page} page Fresh private offline desktop.
 */
async function packagedProgram(page) {
    const parent = await launch(page, 'fbcenter');
    const entry = parent.locator('#filePane input.pmField');
    const location = 'about:settings(directory)';
    const second = 1; // The companion is the second iframe on a fresh desktop.
    const windows = page.locator('iframe');

    await entry.click();
    await entry.fill(location);
    await entry.press('Enter');
    await windows.nth(second).waitFor({ state: 'attached' });

    const frame = await windows.nth(second).elementHandle();
    const browser = await frame.contentFrame();

    await browser.waitForFunction(
        (address) =>
            typeof guest !== 'undefined' && !guest?.busy && guest?.browser?.address === address,
        location,
    );

    assert.match(await browser.evaluate(() => guest.title), /File Browser/);
    assert.equal(await windows.count(), second + 1);
    assert.ok(await entry.isVisible());
    await label(parent, 'Start');
}

/**
 * Converts a label position to fractions of its visible layer. The desktop
 * fits a wide bar into the browser and its popups can scroll separately.
 * @param {{caption:string,popup:boolean,selector:string}} target Label and client layer.
 * @returns {{x:number,y:number}} Horizontal and vertical fractions of the layer.
 */
function barPosition({ caption, popup, selector }) {
    const inset = 5; // Pels inside the first letter of the caption.
    const layer = document.querySelector(selector);
    const view = popup ? guest.canvas.popup : guest.canvas;
    const [x, y] = view.runs.find((run) => run[3] === caption);

    return {
        x: (x + inset) / layer.clientWidth,
        y: (y + inset - layer.scrollTop) / layer.clientHeight,
    };
}

/**
 * Targets a printed caption on the scaled desktop bar or its active popup.
 * A submenu must open from motion alone before the next caption is visible.
 * @param {import('playwright').Frame} frame Desktop bar session.
 * @param {string} caption Exact guest text.
 * @param {'left'|'right'|'hover'} action Pointer gesture.
 */
async function barItem(frame, caption, action) {
    const popup = caption !== 'Start';
    const selector = popup ? '#pmPopup' : '#filePane';

    await frame.waitForFunction(
        ({ caption, popup }) => {
            const view = popup ? guest.canvas?.popup : guest.canvas;

            return !guest.busy && view?.runs?.some((run) => run[3] === caption);
        },
        { caption, popup },
    );

    const box = await frame.locator(selector).boundingBox();

    assert.ok(box, 'Missing desktop layer for ' + caption);

    const point = await frame.evaluate(barPosition, { caption, popup, selector });
    const mouse = frame.page().mouse;
    const x = box.x + box.width * point.x;
    const y = box.y + box.height * point.y;

    if (action === 'hover') {
        await mouse.move(x, y);
    } else {
        await mouse.click(x, y, { button: action });
    }
}

/**
 * Opens one command on a fresh bar and waits for a single independent session.
 * @param {import('playwright').Page} page Private desktop.
 * @param {string} group Top-level popup row.
 * @param {string} command Submenu command.
 * @returns {Promise<import('playwright').Frame>} Newly opened session.
 */
async function barSession(page, group, command) {
    const second = 1; // The original bar occupies the first desktop iframe.
    const frame = await launch(page, 'fbcenter');
    const windows = page.locator('iframe');

    await barItem(frame, 'Start', 'left');
    await barItem(frame, group, 'hover');
    await barItem(frame, command, 'left');
    await windows.nth(second).waitFor({ state: 'attached' });

    const window = await windows.nth(second).elementHandle();
    const child = await window.contentFrame();

    await child.waitForFunction(() => typeof guest !== 'undefined' && guest?.title && !guest.busy);
    await frame.locator('#pmPopup').waitFor({ state: 'detached' });
    await label(frame, 'Start');
    assert.equal(await windows.count(), second + 1);

    return child;
}

/**
 * Launches a sibling program from the original guest's Programs menu.
 * @param {import('playwright').Page} page Private desktop.
 */
async function barProgram(page) {
    const browser = await barSession(page, 'Programs', 'FileBrowser');

    await browser.waitForFunction(() => guest.browser?.address);
    assert.match(await browser.evaluate(() => guest.title), /File Browser/);
    await close(browser);
}

/**
 * Types into Find before any focus click and checks the virtual file list.
 * @param {import('playwright').Page} page Private desktop.
 */
async function barSearch(page) {
    const mask = '*.ex?'; // Exercise both wildcards and case folding.
    const find = await barSession(page, 'Search', 'Files...');

    await find.waitForFunction(() => document.activeElement.matches('#filePane input.pmField'));
    await page.keyboard.type(mask);
    await page.keyboard.press('Enter');
    await find.waitForFunction((query) => guest.title.endsWith(query), mask);

    const results = await find.locator('#filePane select option').allTextContents();

    assert.ok(results.includes('C:\\FBCENTER.EXE'));
    await Promise.all([
        page.waitForEvent('framedetached', (frame) => frame === find),
        page.keyboard.press('Escape'),
    ]);
}

/**
 * Changes all four desktop edges using the guest's own Settings dialog.
 * This unframed window has a separate Start popup larger than the owner.
 * @param {import('playwright').Page} page A fresh private desktop.
 */
async function desktopBar(page) {
    const frame = await launch(page, 'fbcenter');
    const pane = frame.locator('#filePane');
    const popup = frame.locator('#pmPopup');
    const work = await page.locator('#workspace').boundingBox();
    const center = { x: work.x + work.width / 2, y: work.y + work.height / 2 };
    const tolerance = 1; // Less than one CSS pixel after fitting the guest desktop.

    /**
     * Compares the visible edge with the actual workspace, including desktop
     * controls outside the frame. Check both the captured and idle hit area.
     * @param {string} side Current guest setting.
     */
    async function checkEdge(side) {
        await label(frame, 'Start');
        await page.locator('.window.desktopClient:not(.ownerView)').waitFor();
        await frame.waitForFunction(
            () =>
                frameElement.style.clipPath &&
                client.offsetWidth <= innerWidth &&
                client.offsetHeight <= innerHeight,
        );

        const box = await pane.boundingBox();
        const gaps = {
            Top: box.y - work.y,
            Bottom: work.y + work.height - box.y - box.height,
            Left: box.x - work.x,
            Right: work.x + work.width - box.x - box.width,
        };

        assert.ok(Math.abs(gaps[side]) < tolerance, `${side} gap ${gaps[side]}`);
        assert.ok(await frame.locator('#caption').isHidden());
        assert.ok(
            await page.evaluate(
                ({ x, y }) => document.elementFromPoint(x, y)?.tagName !== 'IFRAME',
                center,
            ),
        );

        await barItem(frame, 'Start', 'left');
        await popup.waitFor();

        const menu = await popup.boundingBox();

        assert.ok(menu.width > box.width || menu.height > box.height);
        assert.ok(menu.x >= work.x - tolerance && menu.y >= work.y - tolerance);
        assert.ok(menu.x + menu.width <= work.x + work.width + tolerance);
        assert.ok(menu.y + menu.height <= work.y + work.height + tolerance);

        if (side === 'Bottom') {
            await page.keyboard.press('Escape');
        } else {
            await page.mouse.click(center.x, center.y);
        }

        await popup.waitFor({ state: 'detached' });
    }

    await checkEdge('Bottom');

    for (const side of ['Top', 'Right', 'Left', 'Bottom']) {
        await barItem(frame, 'Start', 'right');
        await frame.locator('.popup button').first().click();
        await label(frame, 'Settings');

        const choice = pane.locator('select.pmField:not([size])');
        const original = await choice.inputValue();

        // Cancel a temporary choice. No change should reach the owner.
        await choice.click();
        await page.keyboard.press(side === 'Bottom' ? 'Home' : 'End');
        await page.keyboard.press('Escape');

        assert.equal(await choice.inputValue(), original);

        await choice.click();
        await page.keyboard.press(side === 'Bottom' ? 'Home' : 'ArrowDown');
        await page.keyboard.press('Enter');
        await frame.waitForFunction(
            (name) => guest.canvas.fields.some((field) => field.text === name),
            side,
        );
        await click(frame, 'Ok');
        await checkEdge(side);
    }

    await barItem(frame, 'Start', 'right');
    await frame.locator('.popup button').last().click();
    await page.locator('iframe').waitFor({ state: 'detached' });
}

/**
 * Exercises the host's drive menu on a guest with no navigation field.
 * A mount must be visible to the session without invoking a guest action.
 * @param {import('playwright').Frame} frame Guest with its original C volume.
 */
async function driveMenu(frame) {
    const dialog = frame.locator('#drives');
    const roots = dialog.locator('#roots');
    const letter = dialog.locator('#letter');

    /**
     * Opens the system command and checks the mounted roots and first free letter.
     * @param {string} mounted Visible volume names.
     * @param {string} free Expected letter for the next mount.
     */
    async function checkVolumes(mounted, free) {
        await frame.locator('#system').click();
        await frame
            .locator('.popup button')
            .filter({ hasText: /^Drives…$/u })
            .click();
        await dialog.waitFor();

        assert.equal(await roots.textContent(), mounted);
        assert.equal(await roots.locator('button,a').count(), 0);
        assert.equal(await letter.inputValue(), free);
    }

    await checkVolumes('C:\\', 'D');

    // Supply one relative file as provided by the directory chooser.
    await frame.locator('#folder').evaluate((picker) => {
        const file = new File(['Read only'], 'Notes.txt');
        const selection = new DataTransfer();

        Object.defineProperty(file, 'webkitRelativePath', { value: 'Folder/Notes.txt' });

        selection.items.add(file);

        picker.files = selection.files;

        picker.dispatchEvent(new Event('change'));
    });
    await frame.waitForFunction(() => !guest.busy && guest.letters === 'CD');
    await checkVolumes('C:\\  D:\\', 'E');
    await dialog.getByRole('button', { name: 'Cancel' }).click();
    await dialog.waitFor({ state: 'hidden' });
}

/**
 * Compares PMBOUND's fixed entry with its own previous SWP after each click.
 * @param {import('playwright').Page} page Local PMBOUND page.
 */
async function boundsProbe(page) {
    const frame = await launch(page, 'pmbound');
    const fixed = '128,419 100x16 A0 C0';
    const moved = '134,419 106x16 A1 C1 F3 R0 old 128,419 100x16';
    const steps = [
        ['Read', 'Read 2', fixed],
        ['Text', 'Text 3', fixed],
        ['No adjust', 'No adjust 4', fixed],
        ['Place', 'Place 5', moved],
        ['Same', 'Same 6', moved],
        ['Reuse +1', 'Reuse 7', '135,419 107x16 A2 C2 F3 R0 old 134,419 106x16'],
        ['No adjust', 'No adjust 8', '128,419 100x16 A2 C3 F3 R0 old 135,419 107x16'],
    ];

    await capture(page, 'pmbound-initial');
    await driveMenu(frame);
    await probeLine(frame, 'Initial 1 Errors 0');

    assert.equal(await probeLine(frame, '128,419 '), fixed);

    for (const [button, status, report] of steps) {
        await click(frame, button);
        await probeLine(frame, status + ' Errors 0');

        assert.equal(await probeLine(frame, report.split(' ')[0] + ' '), report);
    }

    await capture(page, 'pmbound-restored');
    await close(frame);
}

/**
 * Checks the initial and final state of a packed WinCreateDlg template.
 * @param {import('playwright').Page} page Private PMDLG page.
 */
async function templateProbe(page) {
    const frame = await launch(page, 'pmdlg');
    const fields = frame.locator('#filePane input.pmField');
    const entries = 8; // Four plain fields and four with ES_MARGIN.
    const initial = 3; // DLGTEMPLATE.iItemFocus identifies the fourth field.
    const typed = 'z'; // Absent from the initial text.
    const actions = [
        ['OK', '1'],
        ['Cancel', '2'],
        ['Escape', '2'],
    ];

    for (const [button, expected] of actions) {
        await click(frame, 'Open');
        await frame.waitForFunction(() => guest.modal && !guest.busy);

        assert.equal(await fields.count(), entries);

        const focused = fields.nth(initial);

        assert.equal(await focused.inputValue(), 'projects.xls');
        assert.ok(await focused.evaluate((input) => document.activeElement === input));

        await capture(page, 'pmdlg-open');

        if (button === 'Escape') {
            // The text already fills the 12-character field.
            await page.keyboard.press('Home');
            await page.keyboard.press('Shift+End');
            await page.keyboard.type(typed);

            assert.equal(await focused.inputValue(), typed);

            await page.keyboard.press('Tab');

            assert.ok(
                await fields.nth(initial + 1).evaluate((input) => document.activeElement === input),
            );

            await page.keyboard.press('Shift+Tab');

            assert.ok(await focused.evaluate((input) => document.activeElement === input));

            await page.keyboard.press('Escape');
        } else {
            await click(frame, button);
        }

        await frame.waitForFunction(() => !guest.modal && !guest.busy);

        assert.equal(
            await probeLine(frame, 'Init '),
            'Init 1 Focus 104 Self 1 Desktop 1 Owner frame',
        );
        assert.equal(
            await probeLine(frame, 'Before '),
            'Before Live 1 Visible 0 Dismissed 0 Result 0',
        );
        assert.equal(
            await probeLine(frame, 'Return '),
            'Return ' + expected + ' Live 1 Visible 0 Dismissed 1 Result ' + expected,
        );
        assert.equal(await probeLine(frame, 'After cleanup'), 'After cleanup Live 0');

        await capture(page, 'pmdlg-return');
    }

    for (const [button, resumed] of [
        ['Reuse', 'first.xls'],
        ['Edit hidden', 'hidden.xls'],
    ]) {
        await click(frame, button);
        await frame.waitForFunction(() => guest.modal && !guest.busy);

        const field = fields.nth(initial);
        const handle = await field.getAttribute('data-handle');

        await field.fill('first.xls');
        await click(frame, 'OK');
        await frame.waitForFunction(() => guest.modal && !guest.busy);

        assert.equal(await field.getAttribute('data-handle'), handle);
        assert.equal(await field.inputValue(), resumed);

        await field.fill('last.xls');
        await click(frame, 'Cancel');
        await frame.waitForFunction(() => !guest.modal && !guest.busy);

        assert.ok((await probeLine(frame, 'Reuse ')).endsWith('Same dialog 1 Same field 1'));
        assert.equal(
            await probeLine(frame, 'After clear'),
            'After clear Live 1 Visible 0 Dismissed 0 Result 1 [' + resumed + ']',
        );
        assert.equal(await probeLine(frame, 'After cleanup'), 'After cleanup Live 0');

        await capture(page, 'pmdlg-' + button.split(' ')[0].toLowerCase());
    }

    await click(frame, 'Early');

    assert.equal(
        await probeLine(frame, 'Return '),
        'Return 73 Live 1 Visible 0 Dismissed 1 Result 73',
    );

    await click(frame, 'Owner');

    assert.equal(
        await probeLine(frame, 'After owner'),
        'After owner Owner 0 Dialog 0 Field 0 Final Live 0',
    );

    await close(frame);
}

/**
 * Confirms that the application sees each edit, including a refused key
 * and a whole selection replacement before the owner increases the limit.
 * @param {import('playwright').Page} page Private PMLIMIT page.
 */
async function entryLimitProbe(page) {
    const frame = await launch(page, 'pmlimit');
    const fields = frame.locator('#filePane input.pmField');
    const field = fields.nth(1);
    const original = 'projects.xls';
    const extra = 'x';

    /** Return the visible text, selection and keyboard owner together. */
    async function selection() {
        return field.evaluate((input) => [
            input.value,
            input.value.slice(input.selectionStart, input.selectionEnd),
            document.activeElement === input,
        ]);
    }

    await click(frame, 'Select all');

    assert.deepEqual(await selection(), [original, original, true]);

    await click(frame, 'Select');

    assert.deepEqual(await selection(), [original, 'roj', true]);

    await capture(page, 'pmlimit-selection');
    await click(frame, 'Clear log');
    await page.keyboard.insertText('ABCD');

    assert.deepEqual(await selection(), [original, 'roj', true]);
    assert.equal(
        await probeLine(frame, '1 102'),
        '1 102 EN_OVERFLOW HWND 1 Length 12 Sel 1..4 [projects.xls]',
    );

    await page.keyboard.press('End');
    await page.keyboard.type(extra);

    assert.deepEqual(await selection(), [original, '', true]);
    assert.equal(
        await probeLine(frame, '2 102'),
        '2 102 EN_OVERFLOW HWND 1 Length 12 Sel 12..12 [projects.xls]',
    );

    await click(frame, 'Retry');
    await page.keyboard.type(extra);

    assert.deepEqual(await selection(), [original + extra, '', true]);
    assert.equal(
        await probeLine(frame, '3 102'),
        '3 102 EN_OVERFLOW HWND 1 Length 12 Sel 12..12 [projects.xls]',
    );
    assert.equal(await probeLine(frame, '4 102'), '4 102 SetTextLimit 64 rc 1 Overflow reply 1');
    assert.equal(
        await probeLine(frame, '5 102'),
        '5 102 EN_CHANGE HWND 1 Length 13 Sel 13..13 [projects.xlsx]',
    );

    await page.keyboard.press('Backspace');
    await page.keyboard.insertText('ü');

    assert.deepEqual(await selection(), [original + 'ü', '', true]);
    assert.equal(
        await probeLine(frame, '7 102'),
        '7 102 EN_CHANGE HWND 1 Length 13 Sel 13..13 [projects.xlsü]',
    );

    await capture(page, 'pmlimit-retry');
    await close(frame);
}

/**
 * Checks that independent copies still render after a system bitmap refresh.
 * @param {import('playwright').Page} page Private PMSBMP page.
 */
async function systemBitmapProbe(page) {
    const frame = await launch(page, 'pmsbmp');

    for (const name of ['SBMP_CHECKBOXES', 'SBMP_TREEPLUS', 'SBMP_TREEMINUS', 'SBMP_COMBODOWN']) {
        await probeLine(frame, name);
    }

    await click(frame, 'Refresh');
    await probeLine(frame, 'SBMP_COMBODOWN');
    await capture(page, 'pmsbmp-refreshed');
    await close(frame);
}

/**
 * Checks GP13 using the guest's own readouts in screen order. Both
 * plates have the same four sample positions, including the clip hole.
 * @param {import('playwright').Page} page Private PMERASE page.
 */
async function eraseProbe(page) {
    const frame = await launch(page, 'pmerase');
    const original = '2 2 2 2';
    const cleared = '2 0 2 0';
    const replayed = '2 0 2 4';
    const rgb = 'FF0000 FF0000 FF0000 FF0000';
    const rgbCleared = 'FF0000 000000 FF0000 000000';
    const trials = [
        ['Erase', 'GpiErase', original, cleared],
        ['RGB', 'GpiErase RGB', rgb, rgbCleared],
        ['Replay', 'GpiDrawSegment', original, replayed],
        ['Repeat', 'GpiDrawSegment', original, replayed],
        ['Window', 'WinGetPS GpiErase', original, cleared],
        ['Paint', 'WinBeginPaint GpiErase', original, cleared],
    ];

    await probeLine(frame, 'GP13 Run 0 Reset');

    for (const [index, [action, operation, before, after]] of trials.entries()) {
        await click(frame, action);
        await probeLine(
            frame,
            'GP13 Run ' + (index + 1) + ' ' + operation + ' Result 1 PM error 00000000',
        );

        const readings = await frame.evaluate(() =>
            (guest.canvas ?? guest.browser).runs
                .filter((run) => /^(?:\d|[A-F\d]{6})$/u.test(run[3].trim()))
                .sort((left, right) => left[0] - right[0])
                .map((run) => run[3].trim())
                .join(' '),
        );

        assert.equal(readings, before + ' ' + after, action);

        if (action === 'Window' || action === 'Paint') {
            assert.ok((await probeLine(frame, 'DCTL_DISPLAY')).endsWith('Child -1 / 000220EF'));
        }
    }

    await capture(page, 'pmerase-paint');
    await click(frame, 'Reset');
    await probeLine(frame, 'GP13 Run 0 Reset');
    await close(frame);
}

/**
 * Checks GP42 to GP44. World clip endpoints include the last pel.
 * The detached device region ends one pel beyond it on both axes.
 * @param {import('playwright').Page} page Private PMRGN page.
 */
async function regionProbe(page) {
    const frame = await launch(page, 'pmrgn');
    const solid = '16,32 to 144,128';
    const moved = '64,16 to 192,112';
    const fresh = 'GP44 Released box 3 ' + moved + ' Equal to ring 1 PM error 00000000';

    await probeLine(frame, 'GP43 Solid Run 1');
    await probeLine(frame, 'Ring box 3 ' + solid + ' Equal to strips 2 Equal to solid 1');
    await probeLine(frame, 'PtVisible 2 2 2 2 2 1');
    await click(frame, 'Exclude');
    await probeLine(frame, 'GP43 Exclude Run 2');
    await probeLine(frame, 'RectVisible Hole 1 Edge 2 Right 3');
    await probeLine(frame, 'GP44 Released box 3 ' + solid + ' Equal to ring 2 PM error 00000000');
    await click(frame, 'Offset');
    await probeLine(frame, 'GP43 Offset Run 3');
    await probeLine(frame, 'Set clip 2 Exclude 3 Offset 3');
    await probeLine(frame, 'PtVisible 1 1 2 1 1 2');
    await probeLine(frame, 'Clip box 3 64,16 to 191,111');
    await probeLine(frame, fresh);
    await capture(page, 'pmrgn-offset');
    await click(frame, 'Repeat');
    await probeLine(frame, 'GP43 Offset Run 4');
    await probeLine(frame, fresh);
    await click(frame, 'Solid');
    await probeLine(frame, 'GP43 Solid Run 5');
    await probeLine(frame, 'RectVisible Hole 3 Edge 3 Right 3');
    await close(frame);
}

/**
 * Checks GP19 end to end. The caller splits a request, sends a reply,
 * closes both endpoints and reuses its local name on the next exchange.
 * @param {import('playwright').Page} page Private PMPIPE page.
 */
async function pipeProbe(page) {
    const frame = await launch(page, 'pmpipe');

    await probeLine(frame, 'GP19 Run 1');
    await probeLine(frame, 'Arg 5 512 Arg 6 2048');
    await probeLine(frame, 'Out 512 In 2048 Name 23 Inst 1/1');
    await probeLine(frame, 'Ready 0000C501');
    await probeLine(frame, 'Initial 00000401');
    await probeLine(frame, 'Ready 00008501');
    await capture(page, 'pmpipe-connections');
    await click(frame, 'Messages');
    await probeLine(frame, 'State 3 Pipe 9 Msg 7 REQUEST');
    await probeLine(frame, 'Limit 3 REQ');
    await probeLine(frame, 'State 3 Pipe 6 Msg 4 UEST');
    await probeLine(frame, 'State 3 Pipe 7 Msg 5 REPLY');
    await probeLine(frame, 'State 4 Pipe 0 Msg 0');
    await probeLine(frame, 'State 1 Pipe 0 Msg 0');
    await capture(page, 'pmpipe-messages');
    await click(frame, 'Repeat');
    await probeLine(frame, 'GP19 Run 2');
    await probeLine(frame, 'State 3 Pipe 7 Msg 5 REPLY');
    await click(frame, 'Connections');
    await probeLine(frame, 'Listen again');
    await probeLine(frame, 'Limit 10 ms');
    await close(frame);
}

/**
 * Follows the PMTEXT guest tables through each page. GP11 preserves the
 * embedded NUL for the counted DOS call. GP12 shows output guards as CC.
 * @param {import('playwright').Page} page Private PMTEXT page.
 */
async function textProbe(page) {
    const frame = await launch(page, 'pmtext');

    await probeLine(frame, '9D9A8E99 00610067');
    await probeLine(frame, '9D9A8E99 00410067');
    await capture(page, 'pmtext-bytes');
    await click(frame, 'Insertions');
    await probeLine(frame, '4F532F32 25324F53 2F32CC');
    await probeLine(frame, '41004F53 2F320D0A CCCCCC');
    await capture(page, 'pmtext-insertions');
    await click(frame, 'Diagnostic');
    await probeLine(frame, 'SYS0320:');
    await capture(page, 'pmtext-diagnostic');
    await click(frame, 'Translate');
    await probeLine(frame, 'GP23 WinCpTranslateChar');
    await probeLine(frame, '9B > BD');
    await probeLine(frame, '9B > FF');
    await probeLine(frame, 'F4 > 05');
    await probeLine(frame, '5B > BA');
    await probeLine(frame, '5B > 4A');
    await probeLine(frame, '00021003');
    await probeLine(frame, 'CCCCCCCC CCCCCCCC CCCCCCCC');
    await probeLine(frame, 'CC545241 4E534C41 544500CC');
    await capture(page, 'pmtext-translate');
    await click(frame, 'Pointers');
    await probeLine(frame, 'GP24 WinNextChar');
    await probeLine(frame, '0 > 0');
    await probeLine(frame, '1 > 2');
    await probeLine(frame, '3 > 3');
    await probeLine(frame, '3 > 2');
    await probeLine(frame, 'CC418142 00CC');
    await capture(page, 'pmtext-pointers');
    await click(frame, 'Substitutions');
    await probeLine(frame, 'GP38 WinSubstituteStrings');
    await probeLine(frame, '3/0,9,0');
    await probeLine(frame, 'CC253294 253200CC CCCCCCCC');
    await probeLine(frame, 'CC819400 CCCCCCCC CCCCCCCC');
    await probeLine(frame, 'CC4F532F 00CC');
    await capture(page, 'pmtext-substitutions');
    await click(frame, 'Case mapping');
    await probeLine(frame, '9D9A8E99 00410067');
    await close(frame);
}

/**
 * Tracks the Help button in the PM client from the very first paint.
 * A transient placeholder resize can put the label outside its new frame.
 */
function observeHelpButton() {
    if (window === window.top) {
        return;
    }

    const positions = [];

    globalThis.helpPositions = positions;

    /** Measure the caption relative to the pane, independent of frame moves. */
    function rememberPosition() {
        const pane = document.getElementById('filePane');
        const label = pane?.querySelector('.pmText[aria-label="Help"]');

        if (label) {
            const top = label.getBoundingClientRect().top - pane.getBoundingClientRect().top;

            if (top !== positions.at(-1)) {
                positions.push(top);
            }
        }
    }

    /** Observe the final session document after the offline iframe loads. */
    function observePaints() {
        const pane = document.getElementById('filePane');

        if (pane) {
            new MutationObserver(rememberPosition).observe(pane, {
                childList: true,
                subtree: true,
            });
        }
    }

    window.addEventListener('DOMContentLoaded', observePaints, { once: true });
}

/**
 * Check both copies of the same guest label at different subpixel positions.
 * A comparison of the source canvases alone misses compositor resampling.
 * @param {import('playwright').Frame} frame Live PM Frame Size session.
 */
async function checkSizeGlyphs(frame) {
    const screenshot = await frame.page().screenshot({ scale: 'device' });
    const tables = 2; // PMSIZE draws "Fit client" in both the size and message tables.

    /** Compare the visible label to a one-to-one draw over its plain PM background. */
    async function matchingLabels(encoded) {
        const bytes = Uint8Array.from(atob(encoded), (value) => value.charCodeAt(0));
        const image = await createImageBitmap(new Blob([bytes], { type: 'image/png' }));
        const host = window.frameElement.getBoundingClientRect();
        const copy = document.createElement('canvas');
        const context = copy.getContext('2d', { willReadFrequently: true });
        const selector = '#filePane .pmText[aria-label="Fit client"] .pmGlyphs';
        const tolerance = 1; // Eight-bit alpha compositing may round one channel level.

        let matches = 0;

        for (const canvas of document.querySelectorAll(selector)) {
            const box = canvas.getBoundingClientRect();
            const x = Math.round((Math.round(host.left) + box.left) * devicePixelRatio);
            const y = Math.round((Math.round(host.top) + box.top) * devicePixelRatio);
            const { width, height } = canvas;

            copy.width = width;
            copy.height = height;

            context.drawImage(image, -x, -y);

            const actual = context.getImageData(0, 0, width, height).data;
            //the top left pixel is inside the label's transparent margin
            const [red, green, blue] = actual;

            context.fillStyle = `rgb(${red} ${green} ${blue})`;

            context.fillRect(0, 0, width, height);
            context.drawImage(canvas, 0, 0);

            const original = context.getImageData(0, 0, width, height).data;

            if (original.every((value, index) => Math.abs(value - actual[index]) <= tolerance)) {
                matches++;
            }
        }

        image.close();

        return matches;
    }

    const matched = await frame.evaluate(matchingLabels, screenshot.toString('base64'));

    assert.equal(matched, tables, 'PM glyphs changed during browser composition');
}

/**
 * Checks the report after the guest requests outer, fitted and repeated
 * sizes, then restores its own frame. No host resize is involved.
 * @param {import('playwright').Page} page Local PM Frame Size launcher.
 */
async function sizeProbe(page) {
    await page.addInitScript(observeHelpButton);

    const frame = await launch(page, 'pmsize');
    const target = '300x300'; // The sample uses this square for both requests.

    await probeLine(frame, 'Run 1 Target client ' + target);
    await probeLine(frame, 'Measured trim ');
    await probeLine(frame, 'Fit client');
    await probeLine(frame, 'Yes 0/0');
    await probeLine(frame, 'Yes 1/1');

    const initial = await frame.evaluate(() => [guest.canvas.width, guest.canvas.height]);

    await click(frame, 'Repeat');
    await probeLine(frame, 'Run 2 Target client ' + target);
    await probeLine(frame, 'Yes 0/0');
    assert.deepEqual(
        await frame.evaluate(() => [guest.canvas.width, guest.canvas.height]),
        initial,
    );

    const positions = await frame.evaluate(() => globalThis.helpPositions);
    const snap = 1 / display.deviceScaleFactor; // At most one device pixel of rounding.

    assert.ok(positions.length > 0, 'Missing painted Help caption');
    assert.ok(Math.max(...positions) - Math.min(...positions) <= snap, positions.join(', '));
    await checkSizeGlyphs(frame);
    await capture(page, 'pmsize-repeat');
    await page.keyboard.press('F1');
    await frame.waitForFunction(() => guest.modal && !guest.busy);
    await label(frame, 'OK');
    await page.keyboard.press('Enter');
    await frame.waitForFunction(() => !guest.modal && !guest.busy);
    await probeLine(frame, 'Run 2 Target client ' + target);
    await close(frame);
}

/**
 * Opens the guest instructions by clicking the painted Help button. Load the
 * next file only after the dialog has dismissed and returned to the client.
 * @param {import('playwright').Page} page Offline desktop for the Pascal examples.
 */
async function probeInstructions(page) {
    const examples = [
        'controls',
        'pmcheck',
        'pmtrace',
        'pmkeys',
        'pmlist',
        'pmentry',
        'pmlimit',
        'pmbound',
        'pmdlg',
        'pmbook',
        'pmpage',
        'pmband',
        'pmstrip',
        'pmorder',
        'pmstack',
        'pmclip',
        'pmpane',
        'pmdesk',
        'pmps',
        'pmsbmp',
        'pmsize',
        'pmerase',
        'pmrgn',
        'pmpipe',
        'pmtext',
        'pmthread',
    ];

    for (const example of examples) {
        const frame = await launch(page, example);

        await click(frame, 'Help');
        await frame.waitForFunction(() => guest.modal && !guest.busy);
        await label(frame, 'OK');
        await page.keyboard.press('Enter');
        await frame.waitForFunction(() => !guest.modal && !guest.busy);
        await label(frame, 'Help');
        await close(frame);
    }
}

/**
 * Checks both the PM client size and the physical GL canvas in the guest frame.
 * @param {{w: number, h: number}} size Expected client size in PM pels.
 * @returns {boolean} Whether both surfaces match at the current pixel ratio.
 */
function readyGLViewport({ w, h }) {
    const layer = document.querySelector('#filePane canvas.gpi');

    return (
        guest.canvas?.width === w &&
        guest.canvas.height === h &&
        layer?.width === Math.round(w * devicePixelRatio) &&
        layer.height === Math.round(h * devicePixelRatio)
    );
}

/**
 * Waits for the real PM client and its GL presentation to agree on the first
 * viewport. Later frames can replace the canvas while a key is in flight.
 * @param {import('playwright').Frame} frame Guest session.
 * @param {number} width Client width requested by the program in PM pels.
 * @param {number} height Client height requested by the program in PM pels.
 */
async function glViewport(frame, width, height) {
    await frame.waitForFunction(readyGLViewport, { w: width, h: height });
}

/**
 * Reads a changed GL raster only after the guest finishes its current turn.
 * @param {string} before Previously displayed raster.
 * @returns {string|false} New PNG data URL or false while waiting.
 */
function changedGLRaster(before) {
    const layer = document.querySelector('#filePane canvas.gpi');

    if (!layer || guest.busy) {
        return false;
    }

    const current = layer.toDataURL();

    return current !== before && current;
}

/**
 * Reads the current raster after a guest paint. The encoded pixels stay in
 * memory so a failed assertion never prints the contents of a private model.
 * @param {import('playwright').Frame} frame Session with a GL client.
 * @param {string} previous Raster that must be replaced, if any.
 * @returns {Promise<string>} A PNG data URL for comparison in this browser.
 */
async function glRaster(frame, previous = '') {
    const result = await frame.waitForFunction(changedGLRaster, previous);

    return result.jsonValue();
}

/**
 * Pauses the IBM Wave sample before the first click and cycles both texture
 * coordinate modes. The untextured frame must be restored exactly.
 * @param {import('playwright').Page} page Local Wave launcher.
 */
async function waveDemo(page) {
    const side = 300; // The sample requests a square client at startup.
    const frame = await launch(page, 'wave');

    await glViewport(frame, side, side);
    await page.keyboard.press('Space');
    await frame.waitForFunction(() => !guest.workerDelay && !guest.busy);

    const lit = await glRaster(frame);

    await page.keyboard.press('l');

    const unlit = await glRaster(frame, lit);

    await page.keyboard.press('c');

    const object = await glRaster(frame, unlit);

    await page.keyboard.press('c');

    const eye = await glRaster(frame, object);

    assert.ok(eye !== unlit, 'Missing eye-linear contours');
    await capture(page, 'wave-contours');
    await page.keyboard.press('c');
    assert.ok((await glRaster(frame, eye)) === unlit, 'Contours did not switch off');
    await page.keyboard.press('Space');
    await frame.waitForFunction(() => guest.workerDelay > 0);
    await close(frame);
}

/**
 * Drags the GLUT logo through an actual browser pointer sequence.
 * @param {import('playwright').Page} page Local 3D Logo launcher.
 */
async function glLogo(page) {
    const client = { width: 392, height: 374 }; // Original GLUT client in a 400-pel frame.
    const drag = { x: 80, y: 60, steps: 6 }; // Interior diagonal drag in CSS pixels.
    const frame = await launch(page, 'gllogo');

    await glViewport(frame, client.width, client.height);

    const initial = await glRaster(frame);
    // The guest can replace the canvas after any paint. The PM client keeps its bounds.
    const bounds = await frame.locator('#filePane').boundingBox();

    assert.ok(bounds, 'The GL client must be visible');

    const x = bounds.x + bounds.width / 2;
    const y = bounds.y + bounds.height / 2;

    await page.mouse.move(x, y);
    await page.mouse.down();
    await page.mouse.move(x + drag.x, y + drag.y, { steps: drag.steps });
    await page.mouse.up();
    await glRaster(frame, initial);
    await capture(page, 'logo-rotated');
    await close(frame);
}

/**
 * Opens a relative model from a ZIP folder and orbits without clicking the
 * small client. A host minimum width would silently resize the GL viewport.
 * @param {import('playwright').Page} page Local Mesh Tool launcher.
 */
async function meshTool(page) {
    const client = { width: 92, height: 74 }; // The guest requests a 100-pel outer frame.
    const frame = await launch(page, 'mesh');

    await glViewport(frame, client.width, client.height);
    assert.match(await frame.evaluate(() => guest.title), /\[2101\.3DS\]/i);

    const initial = await glRaster(frame);

    await page.keyboard.press('ArrowRight');
    await glRaster(frame, initial);
    await capture(page, 'mesh-orbit');
    await close(frame);
}

/**
 * Looks for green felt in the center of the splash or below the rack in
 * the overhead view. Ignore partial worker turns during texture loading.
 * @param {number} row Sample row as a fraction of the client height.
 * @returns {boolean} Whether the requested part of the table is visible.
 */
function visibleFelt(row) {
    const sample = 1; // One physical pixel in each dimension.
    const layer = document.querySelector('#filePane canvas.gpi');

    if (!layer || guest.busy || guest.background) {
        return false;
    }

    const context = layer.getContext('2d');
    const [red, green, blue] = context.getImageData(
        layer.width / 2,
        layer.height * row,
        sample,
        sample,
    ).data;

    return green > red && green > blue;
}

/**
 * Compares the same central rack region as the native input test. Keep
 * pixel buffers in the frame and exclude the FPS counter and HUD.
 * @param {Uint8ClampedArray|null} before Last settled region in this frame.
 * @returns {Uint8ClampedArray|false} The next changed region when available.
 */
function changedRack(before) {
    const layer = document.querySelector('#filePane canvas.gpi');

    if (!layer || guest.busy || guest.background) {
        return false;
    }

    const { width, height } = layer;
    const context = layer.getContext('2d');
    const pixels = context.getImageData(width / 4, height / 4, width / 2, height / 4).data;

    return !before || pixels.some((byte, index) => byte !== before[index]) ? pixels : false;
}

/**
 * Exercises the original IBM OpenGL build through the desktop. The guest's
 * first shot can occupy its worker for several seconds on Wasm. Wait for
 * completed frames instead of treating a fixed delay as proof of motion.
 * @param {import('playwright').Page} page Private offline desktop.
 */
async function billardGL(page) {
    const width = 632; // Default IBM OpenGL client size in PM pels.
    const height = 454;
    const startup = 90000; // Allow software texture generation on slower hosts, in milliseconds.
    const settle = 1200; // Allow the same transition interval in milliseconds as TestBillardGLPGL.
    const motionFrames = 4; // Require sustained motion beyond a single camera change.
    const splashRow = 1 / 2;
    const overheadRow = 1 / 4;
    const dismiss = { x: width / 2, y: height / 2 };
    const training = { x: 223, y: 210 }; // Original menu text at the default resolution.
    const eightBall = { x: 253, y: 210 };
    const frame = await launch(page, 'billardgl');

    await glViewport(frame, width, height);
    await frame.waitForFunction(visibleFelt, splashRow, { timeout: startup });

    /** Wait for another completed guest turn after the menu or stance change. */
    async function transition() {
        const previous = await frame.evaluate(() => ({
            calls: guest.calls,
            time: performance.now(),
        }));

        await frame.waitForFunction(
            ({ calls, time, delay }) =>
                !guest.busy &&
                !guest.background &&
                guest.calls > calls &&
                performance.now() - time >= delay,
            { ...previous, delay: settle },
        );
    }

    for (const point of [dismiss, training, eightBall]) {
        const bounds = await frame.locator('#filePane').boundingBox();

        assert.ok(bounds, 'The table must remain visible');
        await page.mouse.click(
            bounds.x + (point.x * bounds.width) / width,
            bounds.y + (point.y * bounds.height) / height,
        );
        await transition();
    }

    await frame.waitForFunction(visibleFelt, overheadRow);

    // The OS/2 readme specifies T to release the ball after placing, aiming and setting power.
    for (const key of ['Space', 'Space', 'Space', 't']) {
        await page.keyboard.press(key);
        await transition();
    }

    let previous = await frame.waitForFunction(changedRack, null);

    for (let index = 0; index < motionFrames; index++) {
        const next = await frame.waitForFunction(changedRack, previous);

        await previous.dispose();

        previous = next;
    }

    await previous.dispose();
    await capture(page, 'billardgl-shot');
    await close(frame);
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

        for (const check of [
            calculator,
            editor,
            thumbnails,
            tree,
            reader,
            soundPermission,
            sound,
            controls,
            probeInstructions,
            entryLimitProbe,
            systemBitmapProbe,
            eraseProbe,
            regionProbe,
            pipeProbe,
            textProbe,
            sizeProbe,
            focusTrace,
            entryProbe,
            paneProbe,
            psProbe,
            orderProbe,
            keysProbe,
            stackProbe,
            clipProbe,
            clipFocusProbe,
            listProbe,
            bookProbe,
            stripProbe,
            templateProbe,
            boundsProbe,
            desktopBar,
            barProgram,
            barSearch,
            packagedProgram,
            zipFolder,
            deskProbe,
            coverProbe,
            pageProbe,
            bandProbe,
            ...(fs.existsSync(path.join(target, 'wave.html')) ? [waveDemo] : []),
            ...(fs.existsSync(path.join(target, 'gllogo.html')) ? [glLogo] : []),
            ...(fs.existsSync(path.join(target, 'mesh.html')) ? [meshTool] : []),
            ...(fs.existsSync(path.join(target, 'billardgl.html')) ? [billardGL] : []),
        ]) {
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
