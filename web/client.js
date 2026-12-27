'use strict';

// PMApp menu IDs from PMAPP.PAS, used by WinFileDlg integration.
const pmFileOpen = 24330;
const pmFileSaveAs = 24334;

// PM keyboard modifiers and VK_* values carried by WM_CHAR.
const pmShift = 8;
const pmCtrl = 16;
const pmAlt = 32;
const firstFunctionKey = 32;
const pmVirtualKeys = Object.freeze({
    Backspace: 5,
    Tab: 6,
    Enter: 8,
    Escape: 15,
    ' ': 16,
    PageUp: 17,
    PageDown: 18,
    End: 19,
    Home: 20,
    ArrowLeft: 21,
    ArrowUp: 22,
    ArrowRight: 23,
    ArrowDown: 24,
    Insert: 26,
    Delete: 27,
});

// File Browser popups use VK_ENTER from the keypad. Text clients use VK_NEWLINE.
const pmKeypadEnter = 30;
const popupKeys = Object.freeze({
    Escape: pmVirtualKeys.Escape,
    ' ': pmVirtualKeys[' '],
    ArrowLeft: pmVirtualKeys.ArrowLeft,
    ArrowUp: pmVirtualKeys.ArrowUp,
    ArrowRight: pmVirtualKeys.ArrowRight,
    ArrowDown: pmVirtualKeys.ArrowDown,
    Enter: pmKeypadEnter,
});

/**
 * Applies the pointer returned by the guest without replacing the bitmap
 * or any controls under the mouse. An empty shape restores the CSS cursor.
 */
function updateImageCursor() {
    el('filePane').style.cursor = guest.hidePointer ? '' : guest.canvas.imageCursor || '';
}

/**
 * Draws the control background and the optional device-resolution scrollbar.
 * @param {HTMLElement} pane Active client or its inactive copy.
 * @param {object} v Control and GPI data for this guest presentation.
 * @returns {HTMLCanvasElement} Backing canvas for the supplied view.
 */
function controlLayer(pane, v) {
    if (v.controls) {
        const layer = document.createElement('canvas');

        paint(layer, v.controls);

        layer.className = 'gpi controls';
        layer.style.width = v.width + 'px';
        layer.style.height = v.height + 'px';

        return layer;
    }

    // A new PM dialog can paint before the desktop resizes the owning iframe.
    // Its first backing store must already cover the entire guest client.
    // The same applies when the owner returns while the iframe still fits the dialog.
    const layer = marksLayer(pane, v.marks, v.height, v.width);

    if (v.scrollBar) {
        const { data, width, height } = v.scrollBar;

        layer.getContext('2d').putImageData(new ImageData(data, width, height), v.scrollLeft, 0);
    }

    return layer;
}

/**
 * Updates a suspended client without replacing its disabled fields, their
 * unsaved text or the guest's current bitmap preview.
 * @param {HTMLElement} pane Inactive client in the owner's shadow tree.
 * @param {object} view Fresh controls for the current theme.
 */
function restyleClient(pane, view) {
    const layer = pane.querySelector('.gpi');

    if (!view || !layer) {
        return;
    }

    layer.replaceWith(controlLayer(pane, view));

    for (const label of pane.querySelectorAll('.pmText')) {
        label.remove();
    }

    textLayer(pane, view.runs);

    for (const field of view.fields || []) {
        for (const node of pane.querySelectorAll(`[data-handle="${field.handle}"]`)) {
            Object.assign(node.style, {
                left: field.x + 'px',
                top: field.y + 'px',
                width: field.width + 'px',
                height: field.height + 'px',
            });
        }
    }
}

// The guest may resize a dialog without changing its window handle.
let fittedDialog;

/**
 * Fits the frame around the guest's logical client, including the current
 * theme's caption and borders. A theme change must not recenter a moved window.
 * @param {HTMLElement} root Live frame or a suspended owner's copy.
 * @param {object} view Fixed client as reported by PM.
 * @param {boolean} center Whether this is the dialog's first appearance.
 * @param {number} [depth] Suspended owner level, or zero for the live frame.
 */
function fitDialog(root, view, center, depth = 0) {
    const area = root.querySelector('#client');

    if (!root.offsetWidth || !root.offsetHeight) {
        return;
    }

    const width = view.width + root.offsetWidth - area.clientWidth;
    const height = view.height + root.offsetHeight - area.clientHeight;

    if (desktop) {
        notifyDesktop('fit', { width, height, center, depth });
    } else if (!root.classList.contains('full')) {
        root.style.width = width + 'px';
        root.style.height = height + 'px';
    }
}

// Paint the same guest text strips and control rectangles as the Tk host.
// The PM procedure owns editing, hit testing and the mixer level meters.
/**
 * Rebuilds the guest client area from PM drawing operations.
 * @param {boolean} first Whether the frame or its decorations changed.
 * @param {boolean} [restoring] Keep the saved origin after a dialog or style change.
 */
function renderClient(first, restoring = false) {
    const v = guest.canvas,
        pane = el('filePane'),
        status = el('fileStatus');

    pane.classList.toggle('pmClient', !!v);
    pane.classList.toggle('pmTextClient', !!v && !v.dialog);
    pane.classList.toggle('pmEditable', !!v?.textInput);

    status.style.height = v ? v.statusHeight + 'px' : '';

    if (!v?.dialog) {
        fittedDialog = undefined;
    }

    if (!v) {
        return renderFileBrowser();
    }

    updateImageCursor();
    renderPopup(null);

    // A bitmap child still receives pointer input through its PM client.
    pane.hidden = false;
    status.hidden = !v.statusHeight;

    if (
        v.dialog &&
        (first || fittedDialog?.width !== v.width || fittedDialog?.height !== v.height)
    ) {
        fitDialog(frame, v, first && !restoring);

        fittedDialog = { width: v.width, height: v.height };
    }

    pane.replaceChildren(controlLayer(pane, v));

    if (v.picture) {
        const image = document.createElement('canvas');

        paint(image, v.picture.image);
        Object.assign(image.style, {
            position: 'absolute',
            left: v.picture.x + 'px',
            top: v.picture.y + 'px',
            pointerEvents: 'none',
        });
        pane.append(image);
    }

    textLayer(pane, v.runs);
    fieldLayer(pane, v.fields);

    if (v.caret) {
        const [x, y, w, h] = v.caret;
        const cursor = document.createElement('span');

        cursor.className = 'pmCursor';

        cursor.classList.toggle('halftone', !!(v.caretStyle & 1));
        cursor.classList.toggle('outline', !!(v.caretStyle & 2));
        cursor.classList.toggle('flash', !!(v.caretStyle & 4));

        Object.assign(cursor.style, {
            left: x + 'px',
            top: y + 'px',
            width: w + 'px',
            height: h + 'px',
        });
        pane.append(cursor);
    }

    if (v.statusHeight) {
        status.replaceChildren(marksLayer(status, v.statusMarks));
        textLayer(status, v.statusText);
    }
}

/**
 * Presents the guest's modeless tool without replacing its image client.
 * @param {object} tool Optional guest frame with a device-resolution surface.
 */
function renderTool(tool) {
    let panel = frame.querySelector('.pmTool');

    if (!tool) {
        panel?.remove();

        return;
    }

    if (!panel || panel.handle !== tool.handle) {
        panel?.remove();

        panel = createTool(tool.handle);

        frame.append(panel);
    }

    const view = panel.querySelector('.toolView');
    const close = panel.querySelector('.toolClose');

    panel.querySelector('.toolName').textContent = tool.title;

    panel.querySelector('button').setAttribute('aria-label', local('Close', 'Schließen'));

    paint(close, artwork.close[0]);
    paint(view, tool.image);

    view.style.width = tool.width + 'px';
    view.style.height = tool.height + 'px';
}

/**
 * Connects tool input to the original modeless frame by guest handle.
 * @param {number} handle Guest window handle.
 * @returns {HTMLElement} Movable tool with the selected theme's close button.
 */
function createTool(handle) {
    const panel = document.createElement('aside');
    const bar = document.createElement('div');
    const title = document.createElement('span');
    const close = document.createElement('button');
    const glyph = document.createElement('canvas');
    const view = document.createElement('canvas');

    panel.handle = handle;
    panel.className = 'pmTool';
    bar.className = 'toolBar';
    title.className = 'toolName';
    view.className = 'toolView';
    glyph.className = 'toolClose';

    close.append(glyph);
    bar.append(title, close);
    panel.append(bar, view);

    close.onpointerdown = () => paint(glyph, artwork.close[1]);
    close.onpointerleave =
        close.onpointerup =
        close.onpointercancel =
            () => paint(glyph, artwork.close[0]);
    close.onclick = () => send('toolClose', handle);
    view.onclick = (event) => send('toolClick', handle, event.offsetX, event.offsetY);
    title.onpointerdown = (event) => beginToolMove(panel, event);

    return panel;
}

/**
 * Keeps the floating caption reachable within the session's viewport.
 * @param {HTMLElement} panel Window being moved.
 * @param {PointerEvent} event Initial caption press.
 */
function beginToolMove(panel, event) {
    const title = event.currentTarget;
    const dx = event.clientX - panel.offsetLeft;
    const dy = event.clientY - panel.offsetTop;

    title.setPointerCapture(event.pointerId);

    /**
     * Tracks a captured movement without sending a document drag.
     */
    title.onpointermove = (move) => {
        if (move.pointerId !== event.pointerId) {
            return;
        }

        panel.style.right = 'auto';
        panel.style.left =
            Math.max(0, Math.min(frame.clientWidth - panel.offsetWidth, move.clientX - dx)) + 'px';
        panel.style.top =
            Math.max(0, Math.min(frame.clientHeight - title.offsetHeight, move.clientY - dy)) +
            'px';
    };
    title.onlostpointercapture = () => {
        title.onpointermove = null;
    };
}

/**
 * Mirrors a captured button press while leaving WM_COMMAND to the click handler.
 */
function pressDialogButton(event) {
    const pane = el('filePane');

    if (!guest?.canvas?.dialog || event.target !== pane || event.button !== 0) {
        return;
    }

    const { pointerId, offsetX, offsetY } = event;
    const editor = document.activeElement;

    //the button press repaints the dialog and can remove the editor before blur
    if (editor?.matches('#filePane input.pmField')) {
        editor.blur();
    }

    pane.setPointerCapture(pointerId);
    send('press', offsetX, offsetY);

    /**
     * Restores the normal bevel when the pointer leaves the original button.
     */
    function move(e) {
        if (e.pointerId === pointerId) {
            send('trackButton', e.offsetX, e.offsetY);
        }
    }

    /**
     * Keeps a normal release for the click handler and cancels lost captures.
     */
    function release(e) {
        if (e.pointerId !== pointerId) {
            return;
        }

        pane.removeEventListener('pointermove', move);
        pane.removeEventListener('pointerup', release);
        pane.removeEventListener('lostpointercapture', release);

        if (guest?.canvas?.dialog && e.type !== 'pointerup') {
            send('press', -1, -1);
        }
    }

    pane.addEventListener('pointermove', move);
    pane.addEventListener('pointerup', release);
    pane.addEventListener('lostpointercapture', release);
}

document.addEventListener('pointerdown', pressDialogButton);

// DOM key names become OS/2 virtual keys. Send one WM_CHAR per keydown,
// preserving the original code page and accelerator table in the guest.
/**
 * Translates browser keys into PM keyboard messages. F1 requests context
 * help even when an entry field or a combo box has focus.
 * @param {KeyboardEvent} e Host key press.
 */
function clientKey(e) {
    if (
        e.defaultPrevented ||
        !running ||
        (!guest?.canvas && !guest?.fullScreen) ||
        frame.hidden ||
        menu ||
        e.isComposing ||
        e.metaKey ||
        document.querySelector('dialog[open]') ||
        (e.target.closest('input,select,textarea') &&
            !(e.key === 'F1' && e.target.closest('#filePane .pmField')))
    ) {
        return;
    }

    const vk =
        pmVirtualKeys[e.key] ||
        (/^F([1-9]|1[0-2])$/.test(e.key) ? firstFunctionKey + Number(e.key.slice(1)) - 1 : 0);
    const ch = e.key.length === 1 ? e.key.codePointAt(0) : 0;

    if (!ch && !vk) {
        return;
    }

    e.preventDefault();

    if (e.key === 'F4' && !e.altKey && guest.canvas && !guest.canvas.dialog) {
        return command(pmFileOpen);
    }

    send('key', ch, vk, pointerFlags(e));
}

// Only a deliberate system menu action can copy a virtual file out.
// Use a safe download extension, never a guest-specified host path.
/**
 * Exports a copy of a virtual file without writing back to its source.
 */
function downloadCopy(path) {
    const bytes = pmAction('export', path);

    if (typeof bytes === 'string') {
        return message('PM Anywhere', bytes);
    }

    const link = document.createElement('a');

    link.href = URL.createObjectURL(new Blob([bytes], { type: 'application/octet-stream' }));
    link.download = /\.txt$/i.test(path) ? 'PMAnywhere.txt' : 'PMAnywhere.bin';

    link.click();
    setTimeout(() => URL.revokeObjectURL(link.href), 30000);
}
