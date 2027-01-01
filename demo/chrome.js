'use strict';

// The desktop adapter and this canvas use identical device-pixel artwork.
let artwork,
    artKey = '',
    programName = '';
// Keep the title's accessible text and pointer target when using PM glyphs.
let paintedTitle, titleDPI;

/**
 * Paints the selected theme's title bar.
 */
function drawTitle() {
    const title = el('title');
    const text = guest.title || 'PM Anywhere';
    const dpi =
        el('stylePicker').value === 'warp4'
            ? Math.round(96 * Math.max(1, Math.min(4, window.devicePixelRatio || 1)))
            : 0;

    if (paintedTitle === text && titleDPI === dpi) {
        return;
    }

    paintedTitle = text;
    titleDPI = dpi;

    title.setAttribute('aria-label', text);

    const art = dpi && guest.title && pmAction('caption', dpi, text);

    if (art && art.data) {
        title.replaceChildren(glyphCanvas(art, text));
    } else {
        title.textContent = text;
    }
}

/**
 * Updates caption buttons and their pressed states.
 */
function drawCaption() {
    drawTitle();

    const theme = el('stylePicker').value;
    const full = frame.classList.contains('full');
    const side = parseFloat(getComputedStyle(frame).getPropertyValue('--pm-control'));
    const pixels = Math.round(side * Math.min(5, window.devicePixelRatio || 1));
    const key = theme + ':' + pixels;

    if (key !== artKey) {
        artwork = pmAction('chrome', theme, pixels);
        artKey = key;
    }

    captionButtons(frame, theme, full);
    el('system').setAttribute('aria-label', local('System menu', 'Systemmenü'));
}

/**
 * Paints the same controls on a live window and its inactive owners.
 * @param {HTMLElement} root Frame whose caption contains the buttons.
 * @param {string} theme Selected PM style.
 * @param {boolean} full Whether the maximize button should show Restore.
 */
function captionButtons(root, theme, full) {
    const controls = [
        ['closeApp', 'close', local('Close', 'Schliessen')],
        ['minimize', 'min', local('Minimize', 'Minimieren')],
        [
            'maximize',
            full ? 'restore' : 'max',
            full ? local('Restore', 'Wiederherstellen') : local('Maximize', 'Maximieren'),
        ],
    ];

    //the menu glyph is revealed when the application icon is absent or cleared
    paint(root.querySelector('.systemGlyph'), artwork.system[0]);

    for (const [id, kind, text] of controls) {
        const b = root.querySelector('#' + id);

        b.hidden = id === 'closeApp' && theme === 'warp3';

        b.setAttribute('aria-label', text);

        const canvas = b.firstElementChild;
        const draw = (state) => paint(canvas, artwork[kind][state]);

        if (root === frame) {
            b.onpointerdown = () => draw(1);
            b.onpointerleave = b.onpointerup = b.onpointercancel = () => draw(0);
        }

        draw(0);
    }
}

/**
 * Uses the system menu's choices for both active and suspended frames.
 * @param {HTMLElement} root Frame whose other window flags must survive.
 * @param {string} theme Selected PM style.
 */
function setFrameTheme(root, theme) {
    for (const option of el('stylePicker').options) {
        root.classList.toggle(option.value, option.value === theme);
    }
}

/**
 * Replicates a theme change on each visible owner of a modal dialog.
 * Preserve the stacking order and refit each fixed client in place.
 * @param {string} theme Selected PM style.
 */
function restyleOwners(theme) {
    if (!desktop || !frameElement.ownerViews.size) {
        return;
    }

    const dpi = Math.round(96 * Math.max(1, Math.min(4, devicePixelRatio)));

    for (const [depth, host] of frameElement.ownerViews) {
        const root = host.shadowRoot.getElementById('frame');
        const title = root.querySelector('#title');
        const view = pmAction('ownerStyle', depth, dpi);

        if (!view?.title && !view?.canvas) {
            continue;
        }

        setFrameTheme(root, theme);
        captionButtons(root, theme, root.classList.contains('full'));

        if (theme === 'warp4' && view.caption?.data) {
            title.replaceChildren(glyphCanvas(view.caption, view.title));
        } else {
            title.textContent = view.title || 'PM Anywhere';
        }

        restyleClient(root.querySelector('#filePane'), view.canvas);

        if (view.canvas?.dialog) {
            fitDialog(root, view.canvas, false, depth);
        }
    }
}
