'use strict';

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

// Return sends VK_NEWLINE. Only the numeric keypad sends VK_ENTER.
const pmKeypadEnter = 30;

/**
 * Applies the pointer returned by the guest without replacing the bitmap
 * or any controls under the mouse. An empty shape restores the CSS cursor.
 */
function updateImageCursor() {
    const shape = guest?.browser?.cursor ?? guest?.canvas?.imageCursor ?? '';
    const cursor = guest?.hidePointer ? '' : shape;

    el('filePane').style.cursor = cursor;
    el('toolbar').style.cursor = guest?.browser ? cursor : '';
}

/**
 * Places PM's inverted device pixels over the client, below child scrollbars.
 * @param {DocumentFragment} parent The new client layers in painting order.
 * @param {object} view Coordinates and bounded images from the shared painter.
 */
function paintInversions(parent, view) {
    const scale = Math.max(1, Math.min(devicePixelRatio, 4));

    for (const layer of view.inversions ?? []) {
        const image = document.createElement('canvas');

        image.className = 'gpi tracking';

        paint(image, layer);
        Object.assign(image.style, {
            left: layer.left / scale + 'px',
            top: layer.top / scale + 'px',
            width: layer.width / scale + 'px',
            height: layer.height / scale + 'px',
        });
        parent.append(image);
    }
}

/**
 * Draws the control background and the optional device-resolution scrollbar.
 * @param {HTMLElement} pane Active client or its inactive copy.
 * @param {object} v Control and GPI data for this guest presentation.
 * @returns {HTMLCanvasElement} Backing canvas for the supplied view.
 */
function controlLayer(pane, v) {
    if (v.controls || v.controlBands) {
        const layer = document.createElement('canvas');

        if (v.controls) {
            paint(layer, v.controls);
        } else {
            const last = v.controlBands.at(-1);

            layer.width = last.width;
            layer.height = last.top + last.height;

            const ctx = layer.getContext('2d');

            for (const band of v.controlBands) {
                const strip = new ImageData(band.data, band.width, band.height);

                ctx.putImageData(strip, 0, band.top);
            }
        }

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
 * Places shared WC_SCROLLBAR rasters above the client's text and icons.
 * @param {ParentNode} parent Active drawing fragment or suspended pane.
 * @param {object} view PM client with child positions in logical pixels.
 */
function appendScrollbars(parent, view) {
    for (const bar of view.scrollImages || []) {
        const layer = document.createElement('canvas');

        paint(layer, bar.image);

        layer.className = 'gpi controls pmScroll';

        Object.assign(layer.style, {
            left: bar.x + 'px',
            top: bar.y + 'px',
            width: bar.width + 'px',
            height: bar.height + 'px',
        });
        parent.append(layer);
    }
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

    for (const label of pane.querySelectorAll('.pmText, .pmScroll')) {
        label.remove();
    }

    textLayer(pane, view.runs, undefined, pane);
    appendScrollbars(pane, view);

    for (const field of view.fields || []) {
        const area = field.list ? field.rows : field;

        for (const node of pane.querySelectorAll(`[data-handle="${field.handle}"]`)) {
            Object.assign(node.style, {
                left: area.x + 'px',
                top: area.y + 'px',
                width: area.width + 'px',
                height: area.height + 'px',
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
 * @param {object} view Dialog or explicit document client size reported by PM.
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
    const requested = view === guest?.clientRequest;

    if (requested) {
        // The guest already laid out this surface. Only echo a different
        // size when the host must constrain it to the available workspace.
        currentSize = clientSizeKey(view.width, view.height);
    }

    if (desktop) {
        const details = { width, height, center, depth, requested };

        if (requested) {
            pendingFit = ++fitSequence;
            details.fitID = pendingFit;
        }

        notifyDesktop('fit', details);
    } else if (!root.classList.contains('full')) {
        if (requested) {
            root.style.setProperty('--requested-width', width + 'px');
            root.style.setProperty('--requested-height', height + 'px');
        }

        root.style.width = width + 'px';
        root.style.height = height + 'px';
    }
}

/**
 * Compares guest controls, independent of the property order in each snapshot.
 * @param {object} old Field displayed before the repaint.
 * @param {object} field Next field in the same position.
 * @returns {boolean} Whether the same widget and event handlers can stay attached.
 */
function sameDialogField(old, field) {
    if (!old || typeof old !== 'object' || Array.isArray(old) !== Array.isArray(field)) {
        return false;
    }

    const keys = Object.keys(field);

    if (keys.length !== Object.keys(old).length) {
        return false;
    }

    for (const key of keys) {
        const value = field[key];

        if (value === old[key]) {
            continue;
        }

        // Every snapshot materializes new objects for list bounds and clip rectangles.
        if (!value || typeof value !== 'object' || !sameDialogField(old[key], value)) {
            return false;
        }
    }

    return true;
}

/**
 * Keeps live fields in PM order. Saving one field during blur can synchronously
 * repaint its siblings while the browser is still focusing one of them.
 * @param {object[]} previous Fields in the last snapshot.
 * @param {object[]} next Fields in the incoming snapshot.
 * @returns {Set<string>|false} Unchanged control handles or false for a full redraw.
 */
function retainedFields(previous, next) {
    if (!previous?.length || !next?.length) {
        return false;
    }

    const handles = new Set();

    for (const [index, field] of next.entries()) {
        if (sameDialogField(previous[index], field)) {
            // The connected selection handlers track changes to the live PM list origin.
            next[index] = previous[index];

            handles.add(String(field.handle));
        }
    }

    return handles.size ? handles : false;
}

/**
 * Replaces the PM drawing behind live widgets without detaching their input,
 * selection or popup. Each editable combo may own both a list and an entry.
 * @param {HTMLElement} pane Current PM client.
 * @param {DocumentFragment} drawing Next PM drawing layers.
 * @param {Set<string>|false} keepFields Unchanged controls in this client.
 * @param {object[]} fields Visible guest fields in PM order.
 */
function replaceClientDrawing(pane, drawing, keepFields, fields) {
    if (!keepFields) {
        pane.replaceChildren(drawing);
        fieldLayer(pane, fields);

        return;
    }

    const anchors = new Map();

    for (const child of Array.from(pane.children)) {
        const widget = child.classList.contains('pmField');
        const handle = widget ? child.dataset.handle : child.dataset.editorHandle;

        if (!keepFields.has(handle)) {
            child.remove();
        } else if (widget && !anchors.has(handle)) {
            anchors.set(handle, child);
        }
    }

    const editor = pane.querySelector('.pmEditorSurface');

    if (editor) {
        showEditorDraft(drawing, editor, editor.classList.contains('pmCaretOnly'));
    }

    pane.prepend(drawing);
    fieldLayer(pane, fields, anchors);
}

/**
 * Draws a nonactivating PM desktop child above either client surface.
 * Pointer hit testing belongs to the guest's class procedure.
 * @param {HTMLElement} pane Client viewport.
 * @param {object} layer Guest geometry and GPI drawing.
 */
function renderTip(pane, layer) {
    if (!layer) {
        return;
    }

    for (const sibling of layer.behind || []) {
        renderTip(pane, sibling);
    }

    const overlayLevel = 3; // Same stacking level as guest popups above the controls.
    const tip = document.createElement('div');
    const { x, y, width, height, marks, runs, icons } = layer;

    Object.assign(tip.style, {
        position: 'absolute',
        left: x + 'px',
        top: y + 'px',
        width: width + 'px',
        height: height + 'px',
        pointerEvents: 'none',
        overflow: 'hidden',
        zIndex: overlayLevel,
    });

    pane.append(tip);
    tip.append(marksLayer(tip, marks));
    iconLayer(tip, icons || []);
    textLayer(tip, runs);
}

/**
 * Rebuilds the guest client area from PM drawing operations.
 * @param {boolean} first Whether the frame or its decorations changed.
 * @param {boolean} [restoring] Keep the saved origin after a dialog or style change.
 * @param {Set<string>|false} [keepFields] Live editors and their dropdowns.
 */
function renderClient(first, restoring = false, keepFields = false) {
    const v = guest.canvas,
        pane = el('filePane'),
        status = el('fileStatus');

    pane.classList.toggle('pmClient', !!v);
    pane.classList.toggle('pmTextClient', !!v && !v.dialog);
    pane.classList.toggle('pmEditable', !!v?.textInput);

    const surface = v ?? guest.browser;

    pane.hidden = !surface;
    status.hidden = !surface?.statusHeight;
    status.style.height = surface ? surface.statusHeight + 'px' : '';

    if (!surface?.dialog) {
        fittedDialog = undefined;
    } else if (
        first ||
        fittedDialog?.width !== surface.width ||
        fittedDialog?.height !== surface.height
    ) {
        fitDialog(frame, surface, first && !restoring);

        fittedDialog = { width: surface.width, height: surface.height };
    }

    if (!v) {
        return renderFileBrowser(keepFields);
    }

    updateImageCursor();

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

    iconLayer(drawing, v.icons || []);
    textLayer(drawing, v.runs, undefined, pane);
    paintInversions(drawing, v);
    appendScrollbars(drawing, v);

    replaceClientDrawing(pane, drawing, keepFields, v.fields);

    renderTip(pane, v.tip);
    renderPopup(v.popup, v);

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

    updateToolCursor(tool);

    if (panel.pmLeft !== tool.left || panel.pmTop !== tool.top) {
        const [left, top] = toolOffset(panel);

        panel.pmLeft = tool.left;
        panel.pmTop = tool.top;

        //PM positions the painted client. Account for the actual host trim.
        placeTool(
            panel,
            panel.offsetLeft + tool.left - left,
            panel.offsetTop + tool.top - top,
            true,
        );
    }
}

/**
 * Applies a PM pointer without replacing the canvas or taking keyboard focus.
 * @param {object} tool Current modeless frame.
 */
function updateToolCursor(tool) {
    const panel = frame.querySelector('.pmTool');

    if (panel?.handle === tool.handle) {
        panel.querySelector('.toolView').style.cursor = guest.hidePointer ? 'none' : tool.cursor;
    }
}

/**
 * Measures the two client origins independently of title and border widths.
 * @param {HTMLElement} panel Modeless PM frame.
 * @returns {number[]} Upper-left tool origin in document client pels.
 */
function toolOffset(panel) {
    const surface = panel.querySelector('.toolView').getBoundingClientRect();
    const base = client.getBoundingClientRect();

    return [
        Math.round(surface.left - base.left - client.clientLeft),
        Math.round(surface.top - base.top - client.clientTop),
    ];
}

/**
 * Commits a caption move to PM so subsequent messages have desktop coordinates.
 * @param {HTMLElement} panel Modeless PM frame.
 */
function commitToolMove(panel) {
    if (!panel.isConnected || panel.handle !== guest?.tool?.handle) {
        return;
    }

    const [left, top] = toolOffset(panel);

    panel.pmLeft = left;
    panel.pmTop = top;

    send('toolPlace', panel.handle, left, top);
}

/**
 * Maps a live pointer event into unscaled top-left tool coordinates.
 * @param {HTMLCanvasElement} view Modeless client canvas.
 * @param {PointerEvent} event Pointer sample in the session viewport.
 * @param {object} tool Current logical client extent.
 * @returns {number[]} Signed client coordinates.
 */
function toolPoint(view, event, tool) {
    const bounds = view.getBoundingClientRect();

    return [
        Math.floor(((event.clientX - bounds.left) * tool.width) / bounds.width),
        Math.floor(((event.clientY - bounds.top) * tool.height) / bounds.height),
    ];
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

    let pending;
    let entering = false;

    /**
     * Preserves delivery order with an outgoing document hover sample.
     * @param {PointerEvent} event Unpressed movement across the palette.
     */
    function hoverTool(event) {
        if (
            event.pointerType === 'touch' ||
            event.buttons ||
            menu ||
            guest?.tool?.handle !== handle
        ) {
            return;
        }

        entering ||= event.type === 'pointerenter';

        cancelAnimationFrame(pending);

        /** Coalesces motion without losing the first cursor update after entry. */
        pending = requestAnimationFrame(() => {
            if (
                panel.isConnected &&
                !menu &&
                guest?.tool?.handle === handle &&
                !view.hasPointerCapture(event.pointerId)
            ) {
                send(
                    'toolPointer',
                    handle,
                    ...toolPoint(view, event, guest.tool),
                    entering ? 'enter' : 'move',
                );

                entering = false;
            }
        });
    }

    view.onpointerenter = hoverTool;
    view.onpointermove = hoverTool;
    view.onpointerleave = (event) => {
        cancelAnimationFrame(pending);

        entering = false;

        if (event.pointerType !== 'touch' && !event.buttons && guest?.tool?.handle === handle) {
            send('toolPointer', handle, ...toolPoint(view, event, guest.tool), 'leave');
        }
    };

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

    const tool = guest.tool;
    const { handle } = tool;
    const { currentTarget: view, pointerId } = event;
    const capture = new AbortController();
    const options = { signal: capture.signal };

    /** Keeps only the original button or spin half depressed. */
    function track(pointer) {
        if (pointer.pointerId === pointerId) {
            send('trackButton', ...toolPoint(view, pointer, tool));
        }
    }

    /** Releases once, canceling a lost pointer without activating its button. */
    function release(pointer) {
        if (pointer.pointerId !== pointerId) {
            return;
        }

        capture.abort();

        if (pointer.type === 'pointerup') {
            send('toolClick', handle, ...toolPoint(view, pointer, tool));
        } else {
            const outside = -1;

            send('press', outside, outside);
        }
    }

    view.setPointerCapture(pointerId);
    view.addEventListener('pointermove', track, options);
    view.addEventListener('pointerup', release, options);
    view.addEventListener('lostpointercapture', release, options);
    send('toolPress', handle, ...toolPoint(view, event, tool));
}

/**
 * Moves a palette within its session while keeping the caption accessible.
 * @param {HTMLElement} panel Modeless PM window.
 * @param {number} x Left edge in client pixels.
 * @param {number} y Top edge in client pixels.
 * @param {boolean} [fit] Fit the entire tool when first presented.
 */
function placeTool(panel, x, y, fit = false) {
    const height = fit ? panel.offsetHeight : panel.querySelector('.toolBar').offsetHeight;

    panel.style.right = 'auto';
    panel.style.left = Math.max(0, Math.min(frame.clientWidth - panel.offsetWidth, x)) + 'px';
    panel.style.top = Math.max(0, Math.min(frame.clientHeight - height, y)) + 'px';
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
        commitToolMove(panel);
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
                commitToolMove(panel);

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
    const left = panel.offsetLeft;
    const top = panel.offsetTop;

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

        if (left !== panel.offsetLeft || top !== panel.offsetTop) {
            commitToolMove(panel);
        }
    };
}

/**
 * Maps a physical pointer sample to the same logical PM pel as other client
 * gestures. Keep a stationary sample consistent across press and release.
 * @param {MouseEvent} event Sample relative to the client pane.
 * @returns {number[]} Horizontal and vertical client coordinates.
 */
function clientPoint(event) {
    return [Math.round(event.offsetX), Math.round(event.offsetY)];
}

/**
 * Locates the PM press target before the underlying client can begin a drag.
 * @param {PointerEvent} event Primary press in logical client coordinates.
 * @returns {object|undefined} Exposed part of the button under the pointer.
 */
function overClientButton(event) {
    if (event.target !== el('filePane')) {
        return undefined;
    }

    return controlButton(guest?.canvas ?? guest?.browser, ...clientPoint(event));
}

/**
 * Finds the exposed button at a point in a frame or client surface.
 * @param {object} view Current PM surface.
 * @param {number} x Horizontal position in logical pels.
 * @param {number} y Vertical position from the top in logical pels.
 * @returns {object|undefined} Live press target, if any.
 */
function controlButton(view, x, y) {
    return view?.buttons?.find(
        (box) => x >= box.x && y >= box.y && x < box.x + box.width && y < box.y + box.height,
    );
}

/**
 * Commits an editor before a button press reaches PM. BS_NOPOINTERFOCUS
 * keeps the editor's selection and keyboard focus while the owner reads it.
 * @param {PointerEvent} event Press on the original button or painted face.
 * @param {object} [button] PM control under the pointer.
 */
function prepareControlPress(event, button) {
    const editor = document.activeElement;

    if (button?.noPointerFocus) {
        event.preventDefault();

        const view = editor?.closest('#toolbar') ? guest.strip : (guest.canvas ?? guest.browser);
        const field = view?.fields?.find((item) => item.handle === Number(editor?.dataset.handle));

        if (field && editor.matches('input, textarea')) {
            commitEditor(editor, field);
        }
    } else if (editor?.matches('input.pmField, textarea.pmField')) {
        //the normal press can repaint the dialog before the browser blurs the editor
        editor.blur();
    }
}

/**
 * Mirrors a captured dialog or form press while leaving WM_COMMAND to the click handler.
 * @param {PointerEvent} event Initial press over a painted control.
 */
function pressClientButton(event) {
    const pane = el('filePane');
    const button = overClientButton(event);

    if (
        event.target !== pane ||
        event.button !== primaryButton ||
        (!guest?.canvas?.dialog && !button)
    ) {
        return;
    }

    const { pointerId } = event;
    const [x, y] = clientPoint(event);

    prepareControlPress(event, button);
    pane.setPointerCapture(pointerId);
    send('press', x, y, pointerFlags(event));

    /**
     * Restores the normal bevel when the pointer leaves the original button.
     */
    function move(e) {
        if (e.pointerId === pointerId) {
            send('trackButton', ...clientPoint(e));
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

        if ((guest?.canvas || guest?.browser) && e.type !== 'pointerup') {
            send('press', -1, -1);
        }
    }

    pane.addEventListener('pointermove', move);
    pane.addEventListener('pointerup', release);
    pane.addEventListener('lostpointercapture', release);
}

document.addEventListener('pointerdown', pressClientButton);

// PointerEvent.buttons bits in OS/2 order, primary, secondary, then middle.
const videoButtons = [1, 2, 4];

/**
 * Maps a video event to logical PM client pixels, including captured positions
 * outside the image. Both button edges and motion use this transform.
 * @param {PointerEvent} event Pointer sample in viewport coordinates.
 * @returns {number[]} Client coordinates measured from the top left.
 */
function videoPoint(event) {
    const rect = client.getBoundingClientRect();

    return [
        Math.floor(((event.clientX - rect.left) * client.clientWidth) / rect.width),
        Math.floor(((event.clientY - rect.top) * client.clientHeight) / rect.height),
    ];
}

/**
 * Forwards motion in the same order as physical button edges. The PM queue
 * coalesces adjacent samples while the guest is rendering.
 * @param {PointerEvent} event Hover, captured drag or departure from the client.
 */
function moveVideo(event) {
    if (
        !running ||
        !guest?.videoInput ||
        guest.busy ||
        !event.isPrimary ||
        ![client, bitmap].includes(event.target)
    ) {
        return;
    }

    const leaving = event.type === 'pointerout';

    if (leaving && client.contains(event.relatedTarget)) {
        return;
    }

    send('move', ...videoPoint(event), leaving ? 'leave' : 'move');
}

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

        const [x, y] = videoPoint(pointer);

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
document.addEventListener('pointermove', moveVideo);
document.addEventListener('pointerout', moveVideo);
document.addEventListener('contextmenu', videoContextMenu);

/**
 * Checks the active PM client's keyboard traversal policy.
 * @returns {boolean} Whether Tab belongs to this guest.
 */
function hasTabStops() {
    const client = guest?.canvas ?? guest?.browser;

    return client?.dialog || client?.tabStops || guest?.strip?.tabStops;
}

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
        !hasTabStops() ||
        (guest.canvas ?? guest.browser)?.popup ||
        guest.busy ||
        menu ||
        frame.hidden ||
        document.querySelector('dialog[open]')
    ) {
        return;
    }

    const editor = editorTarget(event.target);
    const dialog = guest.dialogID;
    const noEditor = 0;

    event.preventDefault();
    event.stopPropagation();

    if (editor) {
        event.target.blur();
    }

    if (!hasTabStops() || guest.dialogID !== dialog) {
        return;
    }

    send('dialogTab', editor ? Number(editor.handle) : noEditor, event.shiftKey);

    if (!hasTabStops() || guest.dialogID !== dialog) {
        return;
    }

    focusClientControl(guest.canvas ?? guest.browser ?? guest.strip, true);
}

/**
 * Places host focus on the guest's current editor or painted client.
 * Closing a popup leaves an existing draft and selection undisturbed.
 * @param {object} view Active guest client, including its focused HWND.
 * @param {boolean} [select] Select all text on dialog Tab traversal.
 */
function focusClientControl(view, select = false) {
    const pane = el('filePane');
    const selector = '.pmField[data-handle="' + view.focus + '"]';
    const field =
        el('toolbar').querySelector('input' + selector) ||
        el('toolbar').querySelector(selector) ||
        pane.querySelector('input' + selector) ||
        pane.querySelector(selector);

    if (field) {
        field.focus({ preventScroll: true });

        if (select && field instanceof HTMLInputElement) {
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
    const focusedLayer = (guest?.canvas ?? guest?.browser)?.popup;
    const clientFocus = focusedLayer || (guest?.browser && e.target === el('filePane'));
    const frameKey =
        !focusedLayer &&
        e.target instanceof HTMLInputElement &&
        e.target.closest('#toolbar') &&
        (e.altKey || /^F([1-9]|1[0-2])$/.test(e.key));
    //an expanded drop-down owns Escape before the enclosing PM dialog
    const cancelDialog =
        (guest?.modal || guest?.canvas?.dialog) &&
        e.key === 'Escape' &&
        e.target instanceof HTMLSelectElement &&
        e.target.matches('#filePane select.pmField:not(.pmChoices)');

    if (
        e.defaultPrevented ||
        !running ||
        (release && !guest?.videoInput) ||
        (!frameKey &&
            !clientFocus &&
            !guest?.canvas &&
            !guest?.browser?.tabStops &&
            !guest?.fullScreen &&
            !guest?.videoInput) ||
        frame.hidden ||
        menu ||
        e.isComposing ||
        e.metaKey ||
        document.querySelector('dialog[open]') ||
        (e.target.closest('input,select,textarea') &&
            !cancelDialog &&
            !frameKey &&
            !(e.key === 'F1' && e.target.closest('#filePane .pmField')))
    ) {
        return;
    }

    const vk =
        (e.code === 'NumpadEnter' && pmKeypadEnter) ||
        pmVirtualKeys[e.key] ||
        (guest.videoInput && pmVideoModifiers[e.key]) ||
        (/^F([1-9]|1[0-2])$/.test(e.key) ? firstFunctionKey + Number(e.key.slice(1)) - 1 : 0);
    const ch = e.key.length === 1 ? e.key.codePointAt(0) : 0;

    if (!ch && !vk) {
        return;
    }

    e.preventDefault();

    const press = desktop && focusedLayer ? 'desktopPopupKey' : 'key';

    send(release ? 'keyUp' : press, ch, vk, pointerFlags(e));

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
 * @param {boolean} [asZIP=false] Keep OS/2 EAs even for a single document.
 */
function downloadFiles(paths, asZIP = false) {
    const singleFile = 1;
    const result = pmAction('exportFiles', paths, asZIP);

    if (typeof result === 'string') {
        return message('PM Anywhere', result);
    }

    const type =
        asZIP || paths.length > singleFile ? 'application/zip' : 'application/octet-stream';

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
