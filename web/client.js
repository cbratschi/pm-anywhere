'use strict';

// PMApp menu IDs from PMAPP.PAS, used by WinFileDlg integration.
const pmFileOpen = 24330;
const pmFileSaveAs = 24334;

// PM keyboard modifiers and VK_* values carried by WM_CHAR.
const pmShift = 8;
const pmCtrl = 16;
const pmAlt = 32;
const firstFunctionKey = 32;
const pmVideoModifiers = Object.freeze({ Shift: 9, Control: 10, Alt: 11 });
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

/**
 * Compares guest controls in tab order. Go maps can deliver their properties
 * in a different order on each snapshot. Only choices contain an array.
 * @param {object[]} previous Fields displayed before a passive repaint.
 * @param {object[]} next New controls, including geometry and guest values.
 * @returns {boolean} Whether the same editors can stay attached.
 */
function sameDialogFields(previous, next) {
    if (!previous || !next || previous.length !== next.length) {
        return false;
    }

    for (const [index, field] of next.entries()) {
        const old = previous[index];
        const keys = Object.keys(field);

        if (keys.length !== Object.keys(old).length) {
            return false;
        }

        for (const key of keys) {
            if (key === 'choices') {
                if (JSON.stringify(field.choices) !== JSON.stringify(old.choices)) {
                    return false;
                }
            } else if (field[key] !== old[key]) {
                return false;
            }
        }
    }

    return true;
}

// Paint the same guest text strips and control rectangles as the Tk host.
// The PM procedure owns editing, hit testing and the mixer level meters.
/**
 * Rebuilds the guest client area from PM drawing operations.
 * @param {boolean} first Whether the frame or its decorations changed.
 * @param {boolean} [restoring] Keep the saved origin after a dialog or style change.
 * @param {boolean} [keepFields] Leave unchanged editors and their dropdowns connected.
 */
function renderClient(first, restoring = false, keepFields = false) {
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

    const drawing = document.createDocumentFragment();

    drawing.append(controlLayer(pane, v));

    if (v.picture) {
        const image = document.createElement('canvas');

        paint(image, v.picture.image);
        Object.assign(image.style, {
            position: 'absolute',
            left: v.picture.x + 'px',
            top: v.picture.y + 'px',
            pointerEvents: 'none',
        });
        drawing.append(image);
    }

    textLayer(drawing, v.runs);

    if (keepFields) {
        for (const child of pane.querySelectorAll(
            ':scope > :not(.pmField, .pmChoiceBar, .pmListBar)',
        )) {
            child.remove();
        }

        pane.prepend(drawing);
    } else {
        pane.replaceChildren(drawing);
        fieldLayer(pane, v.fields);
    }

    if (v.outline?.length) {
        const tracking = marksLayer(pane, v.outline);

        tracking.style.mixBlendMode = 'difference';

        pane.append(tracking);
    }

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

    if (panel && panel.handle !== tool?.handle) {
        if (menu && panel.contains(menu.anchor)) {
            dismiss();
        }

        panel.move?.abort();
        panel.remove();

        panel = null;
    }

    if (!tool) {
        return;
    }

    if (!panel) {
        panel = createTool(tool.handle);

        frame.append(panel);
    }

    const view = panel.querySelector('.toolView');
    const close = panel.querySelector('.toolClose');
    const system = panel.querySelector('.toolSystem');

    panel.querySelector('.toolName').textContent = tool.title;

    close.parentElement.setAttribute('aria-label', local('Close', 'Schliessen'));
    system.setAttribute('aria-label', local('System menu', 'Systemmenü'));

    paint(system.firstElementChild, artwork.system[0]);
    paint(close, artwork.close[0]);
    paint(view, tool.image);

    view.style.width = tool.width + 'px';
    view.style.height = 'auto';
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
    const system = document.createElement('button');
    const close = document.createElement('button');
    const glyph = document.createElement('canvas');
    const view = document.createElement('canvas');

    panel.handle = handle;
    panel.className = 'pmTool';
    bar.className = 'toolBar';
    title.className = 'toolName';
    view.className = 'toolView';
    glyph.className = 'toolClose';

    system.className = 'toolSystem';

    system.setAttribute('aria-haspopup', 'menu');
    system.setAttribute('aria-expanded', 'false');
    system.append(document.createElement('canvas'));
    close.append(glyph);
    bar.append(system, title, close);
    panel.append(bar, view);

    close.onpointerdown = () => paint(glyph, artwork.close[1]);
    close.onpointerleave =
        close.onpointerup =
        close.onpointercancel =
            () => paint(glyph, artwork.close[0]);

    /** Sends only SC_CLOSE to the modeless guest frame. */
    function closeTool() {
        dismiss();
        send('toolClose', handle);
    }

    /** Opens the fixed palette's commands independently of the document. */
    function toolMenu() {
        if (menu?.anchor === system) {
            dismiss();

            return;
        }

        popup(system, [
            { label: local('~Move', '~Verschieben'), action: () => startToolPlacement(panel) },
            {},
            { label: local('~Close', '~Schliessen'), action: closeTool },
        ]);
    }

    system.onclick = toolMenu;
    system.ondblclick = closeTool;

    /**
     * Reserves the tool's system menu for its upper-left button.
     * @param {MouseEvent} event Context click on the caption.
     */
    bar.oncontextmenu = (event) => {
        event.preventDefault();

        if (system.contains(event.target)) {
            toolMenu();
        }
    };

    close.onclick = closeTool;
    view.onpointerdown = pressTool;
    title.onpointerdown = (event) => beginToolMove(panel, event);

    return panel;
}

/**
 * Tracks a tool control in logical PM coordinates even in a narrow session.
 * @param {PointerEvent} event Primary press over the tool surface.
 */
function pressTool(event) {
    if (event.button !== primaryButton || !guest?.tool) {
        return;
    }

    const { handle, width, height } = guest.tool;
    const { currentTarget: view, pointerId } = event;
    const capture = new AbortController();
    const options = { signal: capture.signal };

    /** Maps the live client rectangle back to the unscaled tool surface. */
    function point(pointer) {
        const bounds = view.getBoundingClientRect();

        return [
            Math.floor(((pointer.clientX - bounds.left) * width) / bounds.width),
            Math.floor(((pointer.clientY - bounds.top) * height) / bounds.height),
        ];
    }

    /** Keeps only the original button or spin half depressed. */
    function track(pointer) {
        if (pointer.pointerId === pointerId) {
            send('trackButton', ...point(pointer));
        }
    }

    /** Releases once, canceling a lost pointer without activating its button. */
    function release(pointer) {
        if (pointer.pointerId !== pointerId) {
            return;
        }

        capture.abort();

        if (pointer.type === 'pointerup') {
            send('toolClick', handle, ...point(pointer));
        } else {
            const outside = -1;

            send('press', outside, outside);
        }
    }

    view.setPointerCapture(pointerId);
    view.addEventListener('pointermove', track, options);
    view.addEventListener('pointerup', release, options);
    view.addEventListener('lostpointercapture', release, options);
    send('toolPress', handle, ...point(event));
}

/**
 * Moves a palette within its session while keeping the caption accessible.
 * @param {HTMLElement} panel Modeless PM window.
 * @param {number} x Left edge in client pixels.
 * @param {number} y Top edge in client pixels.
 */
function placeTool(panel, x, y) {
    const caption = panel.querySelector('.toolBar');

    panel.style.right = 'auto';
    panel.style.left = Math.max(0, Math.min(frame.clientWidth - panel.offsetWidth, x)) + 'px';
    panel.style.top = Math.max(0, Math.min(frame.clientHeight - caption.offsetHeight, y)) + 'px';
}

/**
 * Tracks the system menu's Move command until confirmation or cancellation.
 * @param {HTMLElement} panel Modeless PM window.
 */
function startToolPlacement(panel) {
    const { left, top, right } = panel.style;
    const move = new AbortController();
    const options = { capture: true, signal: move.signal };

    panel.move = move;

    panel.classList.add('moving');

    /** Releases the temporary bindings even when the guest hides the frame. */
    function finish() {
        panel.classList.remove('moving');

        delete panel.move;
    }

    /** Confirms the new position without passing a press through to the document. */
    function confirmMove(event) {
        menuPointer = event.pointerId;

        event.preventDefault();
        event.stopImmediatePropagation();
        move.abort();
    }

    /** Follows the pointer relative to the position at menu dismissal. */
    function follow(event) {
        placeTool(panel, panel.offsetLeft + event.movementX, panel.offsetTop + event.movementY);
    }

    /** Allows one-pixel adjustments and restores the original edge constraints on Escape. */
    function key(event) {
        event.preventDefault();
        event.stopImmediatePropagation();

        const step = 1;

        switch (event.key) {
            case 'Escape':
                Object.assign(panel.style, { left, top, right });
                move.abort();

                break;

            case 'Enter':

            case ' ':
                move.abort();

                break;

            case 'ArrowLeft':
                placeTool(panel, panel.offsetLeft - step, panel.offsetTop);

                break;

            case 'ArrowRight':
                placeTool(panel, panel.offsetLeft + step, panel.offsetTop);

                break;

            case 'ArrowUp':
                placeTool(panel, panel.offsetLeft, panel.offsetTop - step);

                break;

            case 'ArrowDown':
                placeTool(panel, panel.offsetLeft, panel.offsetTop + step);

                break;
        }
    }

    move.signal.addEventListener('abort', finish, { once: true });
    window.addEventListener('keydown', key, options);
    window.addEventListener('pointermove', follow, options);
    window.addEventListener('pointerdown', confirmMove, options);
    window.addEventListener('blur', () => move.abort(), options);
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

        placeTool(panel, move.clientX - dx, move.clientY - dy);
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

    if (!guest?.canvas?.dialog || event.target !== pane || event.button !== primaryButton) {
        return;
    }

    const { pointerId, offsetX, offsetY } = event;
    const editor = document.activeElement;

    //the button press repaints the dialog and can remove the editor before blur
    if (editor?.matches('#filePane input.pmField, #filePane textarea.pmField')) {
        editor.blur();
    }

    pane.setPointerCapture(pointerId);
    send('press', offsetX, offsetY, pointerFlags(event));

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

// PointerEvent.buttons bits in OS/2 order, primary, secondary, then middle.
const videoButtons = [1, 2, 4];

/**
 * Sends physical button transitions to a DIVE client. Pointer capture
 * keeps releases paired even outside the image or during a button chord.
 * @param {PointerEvent} event First press over the video client.
 */
function pressVideo(event) {
    if (
        !running ||
        !guest?.videoInput ||
        guest.busy ||
        !event.isPrimary ||
        ![client, bitmap].includes(event.target) ||
        !videoButtons.some((bit) => event.buttons & bit)
    ) {
        return;
    }

    const { pointerId } = event;
    const firstButton = 1; // PM button ordinals start with WM_BUTTON1DOWN.
    const released = 0; // Empty PointerEvent.buttons mask on lost capture.

    let held = released;

    /**
     * Converts the host's pressed buttons into individual PM edges.
     * @param {PointerEvent} pointer Captured event in client coordinates.
     */
    function update(pointer) {
        if (pointer.pointerId !== pointerId) {
            return;
        }

        const done = ['pointerup', 'pointercancel', 'lostpointercapture'].includes(pointer.type);
        const buttons = done ? released : pointer.buttons;

        if (done) {
            client.removeEventListener('pointermove', update);
            client.removeEventListener('pointerup', update);
            client.removeEventListener('pointercancel', update);
            client.removeEventListener('lostpointercapture', update);
        }

        if (held === buttons || !guest?.videoInput) {
            return;
        }

        const rect = client.getBoundingClientRect();
        const x = Math.floor(((pointer.clientX - rect.left) * client.clientWidth) / rect.width);
        const y = Math.floor(((pointer.clientY - rect.top) * client.clientHeight) / rect.height);

        for (const [index, bit] of videoButtons.entries()) {
            if ((held ^ buttons) & bit) {
                send(
                    'videoButton',
                    firstButton + index,
                    x,
                    y,
                    pointerFlags(pointer),
                    !!(buttons & bit),
                );
            }
        }

        held = buttons;
    }

    event.preventDefault();
    client.setPointerCapture(pointerId);
    client.addEventListener('pointermove', update);
    client.addEventListener('pointerup', update);
    client.addEventListener('pointercancel', update);
    client.addEventListener('lostpointercapture', update);
    update(event);
}

/**
 * Keeps secondary clicks inside a DIVE client available to its guest.
 * @param {MouseEvent} event Browser context menu request.
 */
function videoContextMenu(event) {
    if (guest?.videoInput && [client, bitmap].includes(event.target)) {
        event.preventDefault();
    }
}

document.addEventListener('pointerdown', pressVideo);
document.addEventListener('contextmenu', videoContextMenu);

/**
 * Commits an editor before following the PM dialog's tab order. Capturing
 * Tab keeps browser focus inside the dialog, including custom combo lists.
 * @param {KeyboardEvent} event Key from the active session.
 */
function dialogTab(event) {
    if (
        event.key !== 'Tab' ||
        event.defaultPrevented ||
        event.isComposing ||
        event.ctrlKey ||
        event.altKey ||
        event.metaKey ||
        !running ||
        !guest?.canvas?.dialog ||
        guest.busy ||
        menu ||
        frame.hidden ||
        document.querySelector('dialog[open]')
    ) {
        return;
    }

    const pane = el('filePane');
    const editor = editorTarget(event.target);
    const dialog = guest.dialogID;
    const noEditor = 0;

    event.preventDefault();
    event.stopPropagation();

    if (editor) {
        event.target.blur();
    }

    if (!guest?.canvas?.dialog || guest.dialogID !== dialog) {
        return;
    }

    send('dialogTab', editor ? Number(editor.handle) : noEditor, event.shiftKey);

    if (!guest?.canvas?.dialog || guest.dialogID !== dialog) {
        return;
    }

    const selector = '.pmField[data-handle="' + guest.canvas.focus + '"]';
    const field = pane.querySelector('input' + selector) || pane.querySelector(selector);

    if (field) {
        field.focus({ preventScroll: true });

        if (field instanceof HTMLInputElement) {
            field.select();
        }
    } else {
        // A painted PM button needs a focus target outside the browser tab order.
        const programmaticFocus = -1;

        pane.tabIndex = programmaticFocus;

        pane.focus({ preventScroll: true });
    }
}

document.addEventListener('keydown', dialogTab, true);

// DOM key names become OS/2 virtual keys. DIVE clients also receive
// release transitions, including for standalone modifier keys.
/**
 * Translates browser keys into PM keyboard messages. F1 requests context
 * help even when an entry field or a combo box has focus.
 * @param {KeyboardEvent} e Host key press or release.
 */
function clientKey(e) {
    const release = e.type === 'keyup';

    if (
        e.defaultPrevented ||
        !running ||
        (release && !guest?.videoInput) ||
        (!guest?.canvas && !guest?.fullScreen && !guest?.videoInput) ||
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
        (guest.videoInput && pmVideoModifiers[e.key]) ||
        (/^F([1-9]|1[0-2])$/.test(e.key) ? firstFunctionKey + Number(e.key.slice(1)) - 1 : 0);
    const ch = e.key.length === 1 ? e.key.codePointAt(0) : 0;

    if (!ch && !vk) {
        return;
    }

    e.preventDefault();

    if (e.key === 'F4' && !e.altKey && guest.canvas && !guest.canvas.dialog) {
        return command(pmFileOpen);
    }

    send(release ? 'keyUp' : 'key', ch, vk, pointerFlags(e));

    if (guest?.videoInput && !release && !e.isTrusted) {
        //the on-screen keyboard dispatches a complete tap as one keydown
        send('keyUp', ch, vk, pointerFlags(e));
    }
}

/**
 * Matches the drive accepted by Drive.CopyFile. Mounted drives remain read-only.
 * @param {string} path Canonical OS/2 document path.
 */
function exportableFile(path) {
    return path.startsWith('C:\\');
}

// Only a deliberate system menu action can copy a virtual file out.
// Use a safe download extension, never a guest-specified host path.
/**
 * Downloads one file or a ZIP of all chosen files as a single browser action.
 * @param {string[]} paths Selected documents on the active virtual drive.
 */
function downloadFiles(paths) {
    const singleFile = 1;
    const result = pmAction('exportFiles', paths);

    if (typeof result === 'string') {
        return message('PM Anywhere', result);
    }

    const type = paths.length > singleFile ? 'application/zip' : 'application/octet-stream';

    downloadDocument(result.name, result.bytes, type);
}

/**
 * Starts a download in the owning desktop. Firefox checks a download in
 * a file-based iframe against the desktop's frame-src policy.
 * @param {string} name Safe download name without a path.
 * @param {BlobPart} data Original bytes or the saved source text.
 * @param {string} type Media type for the downloaded document.
 */
function downloadDocument(name, data, type) {
    //give the browser time to open the Blob before revoking the URL
    const downloadLifetimeMS = 30000;
    const host = desktop ? parent : window;
    const link = host.document.createElement('a');

    link.href = host.URL.createObjectURL(new host.Blob([data], { type }));
    link.download = name;

    link.click();
    host.setTimeout(() => host.URL.revokeObjectURL(link.href), downloadLifetimeMS);
}
