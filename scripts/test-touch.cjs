'use strict';

const assert = require('node:assert/strict');
const { setTimeout: sleep } = require('node:timers/promises');

// Hold past the long-press threshold and deliver several independent moves.
const longPressMS = 800;
const motionSteps = 6;
const motionIntervalMS = 50;

/**
 * Sends a real Chromium touchscreen sequence across the guest iframe.
 * A missing end point holds the initial contact for a context menu.
 * @param {import('playwright').Frame} frame Running guest.
 * @param {number[]} from Start in client CSS pixels.
 * @param {number[] | null} to End in the same coordinate space.
 * @param {Function} [during] Assertion made before lifting the finger.
 */
async function drag(frame, from, to, during) {
    const page = frame.page();
    const bounds = await frame.locator('#filePane').boundingBox();
    const input = await page.context().newCDPSession(page);

    /**
     * Positions one finger relative to the top-level viewport.
     * @param {string} type Chromium touch event.
     * @param {number} x Horizontal position in the PM client.
     * @param {number} y Vertical position in the PM client.
     */
    async function contact(type, x, y) {
        const point = { x: Math.round(bounds.x + x), y: Math.round(bounds.y + y) };

        await input.send('Input.dispatchTouchEvent', { type, touchPoints: [point] });
    }

    try {
        await contact('touchStart', ...from);

        if (to) {
            for (let i = 1; i <= motionSteps; i++) {
                const fraction = i / motionSteps;

                await contact(
                    'touchMove',
                    from[0] + (to[0] - from[0]) * fraction,
                    from[1] + (to[1] - from[1]) * fraction,
                );
                await sleep(motionIntervalMS);
            }
        } else {
            await sleep(longPressMS);
        }

        if (during) {
            await during();
        }
    } finally {
        await input.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] });
        await input.detach();
    }
}

/**
 * Taps the overlay itself without a host keyboard or a focused form field.
 * @param {import('playwright').Frame|import('playwright').Page} scope Guest window.
 * @param {string[]} names Commands and DOM key values to press in order.
 */
async function keys(scope, names) {
    for (const key of names) {
        await scope.locator('[data-pm-key="' + key + '"]').tap();
    }
}

/**
 * Checks the rendered guest row in the browser until the caret and the
 * text runs describe the same line.
 * @param {string} text Expected contents, including blank cells.
 * @returns {boolean} Whether every run fits at its expected column.
 */
function matchesEditorRow(text) {
    const view = guest.canvas;

    if (guest.busy || !view?.caret) {
        return false;
    }

    const [, top, cellWidth] = view.caret;
    const runs = view.runs.filter((row) => row[1] === top).sort(([a], [b]) => a - b);

    if (!runs.length || cellWidth <= 0) {
        return false;
    }

    const [origin] = runs[0];

    let line = '';

    for (const [x, , , word] of runs) {
        const column = (x - origin) / cellWidth;

        if (!Number.isInteger(column) || column < line.length || column > text.length) {
            return false;
        }

        line = line.padEnd(column) + word;
    }

    return line === text;
}

/**
 * Compares the entire fixed-pitch editor row, including any erased cells.
 * A repaint can split one line into separate glyph runs on either side of
 * the caret. A gap is a space only when it spans a whole character cell.
 * @param {import('playwright').Frame} frame Editor+ client.
 * @param {string} expected Visible text of the first document line.
 */
async function editorRow(frame, expected) {
    await frame.waitForFunction(matchesEditorRow, expected);
}

/**
 * Opens Editor+ input, switches layouts and types into the actual PM caret.
 * @param {import('playwright').Frame} frame Editor+ client.
 * @param {string} locale Browser region selected independently of the PM language.
 */
async function edit(frame, locale) {
    await frame.locator('#filePane').tap({ position: { x: 12, y: 6 } });
    await keys(frame, ['Shift', 'A', 'b', 'c', ' ', 'numbers', '4', '2', 'move']);
    await editorRow(frame, 'Abc 42where');
    await frame.locator('.pmKeyboard.atTop').waitFor();
    await keys(frame, ['close']);
    await frame.locator('.pmKeyboard').waitFor({ state: 'hidden' });

    await frame.page().locator('#languageButton').tap();
    await frame.page().locator('#languageList-de').tap();
    await frame.waitForFunction(() => document.documentElement.lang === 'de');
    await frame.locator('#system').tap();
    await frame
        .locator('.popup button')
        .filter({ hasText: /Bildschirmtastatur/i })
        .tap();

    const backspace = frame.getByRole('button', { name: 'Rücktaste' });
    const control = frame.getByRole('button', { name: 'Steuerung' });
    const swiss = locale === 'de-CH';
    const absentKey = swiss ? 'ß' : '-';

    assert.equal(await frame.evaluate(() => navigator.language), locale);
    assert.equal(await control.textContent(), swiss ? 'Ctrl' : 'Strg');
    assert.equal(await frame.locator('[data-pm-key="' + absentKey + '"]').isVisible(), false);

    //Editor+ opens NOTES.TXT in overwrite mode and preserves the rest of the line
    await backspace.tap();
    await editorRow(frame, 'Abc 4 where');
    await keys(frame, ['ä', 'Shift', 'Ö', swiss ? '-' : 'ß']);
    await editorRow(frame, swiss ? 'Abc 4äÖ-ere' : 'Abc 4äÖßere');
    await keys(frame, ['close']);
}

/**
 * Exercises function keys, arrows, one-shot Alt and save handling in VP2.
 * @param {import('playwright').Page|import('playwright').Frame} scope Terminal container.
 */
async function pascal(scope) {
    const screen = scope.locator('#vio');

    await scope.waitForFunction(() =>
        document.querySelector('#vio').textContent.includes('MAIN.PAS'),
    );

    const bounds = await screen.boundingBox();

    await screen.tap({
        position: { x: Math.floor(bounds.width / 4), y: Math.floor(bounds.height / 3) },
    });
    assert.equal(await scope.evaluate(() => window.firstPointer), 'touch');
    await keys(scope, ['functions', 'F10', 'ArrowRight', 'ArrowDown']);
    await scope.waitForFunction(() => document.querySelector('#vio').textContent.includes('Undo'));
    await keys(scope, ['Escape', 'Escape', 'letters', ' ', 'Alt', 'x']);
    await scope.waitForFunction(() =>
        document.querySelector('#vio').textContent.includes('modified. Save?'),
    );
    await keys(scope, ['Escape', 'functions', 'F2', 'letters', 'Alt', 'x']);
}

/**
 * Samples the visible grip down its center, clear of the two arrow buttons.
 * @returns {object} Device boundaries and dark rows relative to the first ridge.
 */
function scrollBands() {
    const { scrollLeft, scrollBar, scrollWidth, width } = guest.canvas;
    const canvas = document.querySelector('#filePane > canvas.gpi');
    const scale = Math.max(1, Math.min(devicePixelRatio, 4));
    const inset = Math.ceil(20 * scale);
    const center = scrollLeft + Math.floor(scrollBar.width / 2);
    const { data } = canvas
        .getContext('2d')
        .getImageData(center, inset, 1, canvas.height - 2 * inset);
    const dark = [];

    for (let i = 0; i < data.length; i += 4) {
        if (data[i] === 0 && data[i + 3] === 255) {
            dark.push(i / 4);
        }
    }

    return {
        left: scrollLeft,
        right: scrollLeft + scrollBar.width,
        expectedLeft: Math.round((width - scrollWidth) * scale),
        expectedRight: Math.round(width * scale),
        rows: dark.map((row) => row - dark[0]),
    };
}

/**
 * Verifies the PM scrollbar, including the arrow next to the host resize grip.
 * @param {import('playwright').Frame} frame SysBench window.
 * @param {boolean} gestures Whether native multi-event touch input is available.
 */
async function results(frame, gestures) {
    const pane = frame.locator('#filePane');
    const [left, top] = await frame.evaluate(() =>
        guest.canvas.runs.find((line) => line[3] === 'OK').slice(0, 2),
    );

    await pane.tap({ position: { x: left + 4, y: top + 4 } });
    await frame.waitForFunction(() => !guest.modal && !guest.busy);
    await pane.tap({ position: { x: 17, y: 23 } });
    await frame.waitForFunction(() => guest.canvas.runs.some((row) => row[3].includes('BitBlt')));

    const [width, height, bar, initial] = await frame.evaluate(() => [
        guest.canvas.width,
        guest.canvas.height,
        guest.canvas.scrollWidth,
        guest.canvas.runs[0][1],
    ]);
    const x = width - Math.floor(bar / 2);
    const arrowCenter = 10;
    const thumbInset = 30;
    const grip = await frame.evaluate(scrollBands);

    assert.ok(bar > 0);
    assert.equal(grip.left, grip.expectedLeft);
    assert.equal(grip.right, grip.expectedRight);
    assert.ok(grip.rows.length > 0);

    await pane.tap({ position: { x, y: height - arrowCenter } });
    await frame.waitForFunction((start) => guest.canvas.runs[0][1] < start, initial);
    assert.deepEqual(await frame.evaluate(scrollBands), grip);

    await pane.tap({ position: { x, y: arrowCenter } });
    await frame.waitForFunction((start) => guest.canvas.runs[0][1] === start, initial);

    if (gestures) {
        const high = [150, 50];
        const low = [150, 220];

        await drag(frame, low, high);
        await frame.waitForFunction((start) => guest.canvas.runs[0][1] < start, initial);
        await drag(frame, high, [low[0], low[1] + thumbInset]);
        await frame.waitForFunction((start) => guest.canvas.runs[0][1] === start, initial);

        await drag(frame, [x, thumbInset], [x, height - thumbInset]);
        await frame.waitForFunction((start) => guest.canvas.runs[0][1] < start, initial);
        await drag(frame, [x, height - thumbInset], [x, arrowCenter]);
        await frame.waitForFunction((start) => guest.canvas.runs[0][1] === start, initial);

        //holding the arrow must move more than a single 16-pixel line
        await drag(frame, [x, height - arrowCenter], null, () =>
            frame.waitForFunction(
                (start) => guest.canvas.scrollDelay > 0 && guest.canvas.runs[0][1] <= start - 32,
                initial,
            ),
        );
        await frame.waitForFunction(() => !guest.canvas.scrollDelay);

        const released = await frame.evaluate(() => guest.canvas.runs[0][1]);
        const twoRepeatIntervalsMS = 150;

        await sleep(twoRepeatIntervalsMS);
        assert.equal(await frame.evaluate(() => guest.canvas.runs[0][1]), released);
    }
}

/**
 * Draws a selection in the guest and holds the second file for its PM menu.
 * @param {import('playwright').Frame} frame File Browser at its root directory.
 */
async function files(frame) {
    const [[x, y], [xmlX, xmlY]] = await frame.evaluate(() =>
        ['NOTES.TXT', 'HELLO.XML'].map((name) =>
            guest.browser.runs.find((row) => row[3] === name).slice(0, 2),
        ),
    );

    await drag(frame, [x + 164, y + 30], [x - 29, y - 10], () =>
        frame.waitForFunction(() => guest.browser.outline.length === 4),
    );
    await frame.waitForFunction(() => guest.browser.outline.length === 0);
    await drag(frame, [xmlX + 4, xmlY + 4], null);
    await frame.locator('.popup .conditional').first().waitFor();
}

/**
 * Checks touch input without attaching a mouse or a hardware keyboard.
 * @param {import('playwright').Page} page Standalone desktop or playground.
 * @param {import('playwright').Frame} frame Active program.
 * @param {string} name Name of the corresponding desktop scenario.
 * @param {string} [locale] Browser locale for the Editor+ keyboard check.
 */
async function checkTouch(page, frame, name, locale) {
    const gestures = page.context().browser().browserType().name() === 'chromium';
    //some desktop engines report zero physical devices even for a trusted tap
    const target = name === 'playground' ? page : frame;

    /** Observes the first trusted pointer type inside the guest document. */
    function watchFirstPointer() {
        /** Saves the contact type even when no hardware device is reported. */
        function rememberPointer(event) {
            window.firstPointer = event.pointerType;
        }

        document.addEventListener('pointerdown', rememberPointer, { capture: true, once: true });
    }

    await target.evaluate(watchFirstPointer);

    switch (name) {
        case 'editor':
            await edit(frame, locale);

            break;

        case 'sysbench':
            await results(frame, gestures);

            break;

        case 'vpIDE':
            await pascal(frame);
            await page.waitForFunction(() => document.querySelectorAll('iframe').length === 1);

            break;

        case 'playground':
            if (gestures) {
                const initial = await frame.evaluate(() => JSON.stringify(guest.canvas.marks));

                await drag(frame, [74, 70], [213, 78], () =>
                    frame.waitForFunction(
                        (before) => JSON.stringify(guest.canvas.marks) !== before,
                        initial,
                    ),
                );
            }

            await page.locator('#original:enabled').tap();
            await pascal(page);
            await page.locator('#terminal[open]').waitFor({ state: 'hidden' });

            break;

        case 'fileBrowser':
            if (gestures) {
                await files(frame);
            }

            await frame.locator('#toolbar input.pmField').tap();
            await frame.waitForFunction(() =>
                document.activeElement.matches('#toolbar input.pmField'),
            );

            break;

        default:
            assert.fail('Unknown touch scenario ' + name);
    }

    if (name !== 'vpIDE') {
        assert.equal(await target.evaluate(() => window.firstPointer), 'touch');
    }
}

module.exports = { checkTouch };
