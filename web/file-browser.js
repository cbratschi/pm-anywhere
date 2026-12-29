'use strict';

// Pointer Events assigns button zero to the primary click in a PM session.
const primaryButton = 0;

// Original IDs shared by the File Browser toolbar, shortcuts and mouse buttons.
const fileCommands = Object.freeze({
    back: 102,
    forward: 103,
    home: 104,
    reload: 105,
    accept: 140,
    cancel: 141,
});

// Match the virtual drive limits before reading a dropped directory into memory.
const guestFileBytes = 16 * 1024 * 1024;
const mountFileLimit = 128;
const mountByteLimit = 32 * 1024 * 1024;
const addressLimit = 230;

// Durations in milliseconds for the history menu and bookmark edge scrolling.
const historyDelayMS = 500;
const bookmarkIntervalMS = 80;

// Match the native popup's edge zone and wheel increment in logical pixels.
const bookmarkEdge = 12;
const bookmarkStep = 8;

// OS/2 SYSCLR_MENUHILITE identifies the selected menu text in a GPI run.
const menuHighlight = -45;

// Ignore slight pointer movement within a click, in logical client pixels.
const mouseDragThreshold = 3;

// Stage the original archive and two documents before the first guest instruction.
/**
 * Starts the file manager with sample documents on its virtual drive.
 */
async function fileDemo() {
    el('fileDemo').disabled = true;

    try {
        const [zip, notes, xml] = await Promise.all(
            ['fbrowser.zip', 'notes.txt', 'hello.xml'].map((name) =>
                asset('demos/file-browser/' + name),
            ),
        );

        await load('fbrowser.zip', zip, 'FBROWSER.EXE', 'NOTES.TXT', notes, 'HELLO.XML', xml);
    } catch (error) {
        message('File Browser', String(error));
    } finally {
        el('fileDemo').disabled = false;
    }
}

/**
 * Looks up a localized tooltip by command ID.
 */
function toolName(id) {
    return (
        {
            [fileCommands.back]: local('Back', 'Zurück'),
            [fileCommands.forward]: local('Forward', 'Vorwärts'),
            [fileCommands.home]: local('Home', 'Startseite'),
            [fileCommands.reload]: local('Reload', 'Neu laden'),
            [fileCommands.accept]: local('OK', 'OK'),
            [fileCommands.cancel]: local('Cancel', 'Abbrechen'),
        }[id] || String(id)
    );
}

// The editable field sends Enter through File Browser's own WM_CHAR handler.
// Import is a host action. The executable can only access the resulting copy.
/**
 * Renders toolbar buttons from the file manager's control data.
 */
function fileTools(bar) {
    const address = document.createElement('input');

    address.id = 'address';
    address.maxLength = addressLimit;
    address.spellcheck = false;
    address.autocomplete = 'off';
    address.onkeydown = (e) => {
        if (e.key === 'Enter') {
            send('address', address.value);
        }

        if (e.key === 'Escape') {
            address.value = guest.browser.address;
        }
    };

    const arrow = button('', () => send('history'));

    arrow.id = 'comboArrow';

    arrow.setAttribute('aria-haspopup', 'listbox');
    arrow.setAttribute('aria-label', local('Window history', 'Fensterverlauf'));
    address.setAttribute('role', 'combobox');
    address.setAttribute('aria-controls', 'pmPopup');
    bar.append(address, arrow);
}

// Replay the same clipped GPI fills and strokes as the desktop canvas.
/**
 * Renders PM drawing primitives on a device-scaled canvas.
 * @param {HTMLElement} target Client whose current dimensions provide defaults.
 * @param {Array} marks Guest lines and fills in logical pixels.
 * @param {number} [height] Guest height when the containing frame is still resizing.
 * @param {number} [width] Guest width when the containing frame is still resizing.
 * @returns {HTMLCanvasElement} A backing store bounded like a PM drawing surface.
 */
function marksLayer(target, marks, height = target.clientHeight, width = target.clientWidth) {
    // Match the runtime limits on physical axes and full backing store area.
    const maxSurfaceAxis = 8192;
    const maxSurfacePixels = 16_000_000;
    const logicalScale = 1;
    const maxScale = 4; // The Wasm renderer accepts at most four device pixels per PM pixel.
    const layer = document.createElement('canvas');

    layer.className = 'gpi';

    const scale = Math.max(logicalScale, Math.min(devicePixelRatio, maxScale));
    const px = (n) => Math.round(n * scale);
    const w = px(width);
    const h = px(height);

    if (w < 0 || h < 0 || w > maxSurfaceAxis || h > maxSurfaceAxis || w * h > maxSurfacePixels) {
        throw RangeError('PM drawing surface exceeds the size limit');
    }

    layer.width = w;
    layer.height = h;
    layer.style.width = layer.width / scale + 'px';
    layer.style.height = layer.height / scale + 'px';

    const ctx = layer.getContext('2d');
    const hairline = 1; // PM stroke width in logical pixels.

    /** Snap stroke weight independently of the origin at fractional zoom. */
    function rect(x, y, w, h) {
        const width = w === hairline ? px(hairline) : px(x + w) - px(x);
        const height = h === hairline ? px(hairline) : px(y + h) - px(y);

        ctx.fillRect(px(x), px(y), width, height);
    }

    for (const [x, y, w, h, rgb, dots, disk, triangle] of marks) {
        ctx.fillStyle = '#' + rgb.toString(16).padStart(6, '0');

        if (triangle) {
            ctx.beginPath();

            for (const [left, top] of triangle) {
                ctx.lineTo(px(left), px(top));
            }

            ctx.closePath();
            ctx.fill();
        } else if (disk) {
            const radius = (w * scale) / 2;
            const fullCircle = 2 * Math.PI;

            ctx.beginPath();
            ctx.arc(x * scale + radius, y * scale + radius, radius, 0, fullCircle);
            ctx.fill();
        } else if (dots) {
            for (let i = 0; i < Math.max(w, h); i += 2) {
                rect(x + (w > 1 ? i : 0), y + (h > 1 ? i : 0), 1, 1);
            }
        } else {
            rect(x, y, w, h);
        }
    }

    return layer;
}

// Text pixels and advances come from the same Go font as GpiQueryTextBox.
// Keep decoded text available to keyboard and screen reader users.
/**
 * Creates a canvas for guest-rasterized text.
 */
function glyphCanvas(art, text) {
    const canvas = document.createElement('canvas');

    paint(canvas, art);

    canvas.className = 'pmGlyphs';

    const scale = Math.max(1, Math.min(devicePixelRatio, 4));

    canvas.style.width = canvas.width / scale + 'px';
    canvas.style.height = canvas.height / scale + 'px';
    canvas.textContent = text;

    return canvas;
}

/**
 * Places guest text runs at physical pixel boundaries.
 */
function textLayer(parent, runs, action) {
    const scale = Math.max(1, Math.min(devicePixelRatio, 4));
    const snap = (n) => Math.round(n * scale) / scale;

    for (const [x, y, ink, text, rgb, art] of runs) {
        const click = action?.(x, y, ink);
        const run = click ? button('', click) : document.createElement('span');

        run.className = 'pmText';

        run.setAttribute('aria-label', text);

        if (art) {
            run.append(glyphCanvas(art, text));
        } else {
            run.textContent = text;
        }

        Object.assign(run.style, {
            left: snap(x) + 'px',
            top: snap(y) + 'px',
            color: '#' + rgb.toString(16).padStart(6, '0'),
        });
        parent.append(run);
    }
}

/**
 * Packs the KC_* flags shared by PM pointer and keyboard messages.
 * @param {MouseEvent|KeyboardEvent} event Pointer, mouse or keyboard input.
 * @returns {number} OS/2 modifier mask.
 */
function pointerFlags(event) {
    return (
        (event.shiftKey ? pmShift : 0) | (event.ctrlKey ? pmCtrl : 0) | (event.altKey ? pmAlt : 0)
    );
}

/**
 * Adds guest icons and optional hit targets to a view.
 */
function iconLayer(parent, icons, clickable) {
    for (const [x, y, w, h, art] of icons) {
        const icon = document.createElement('canvas');

        paint(icon, art);
        Object.assign(icon.style, {
            position: 'absolute',
            left: x + 'px',
            top: y + 'px',
            width: w + 'px',
            height: h + 'px',
        });

        if (clickable?.(x, y)) {
            icon.onclick = (event) =>
                send('click', x + Math.floor(w / 2), y + Math.floor(h / 2), pointerFlags(event));
        } else {
            icon.style.pointerEvents = 'none';
        }

        parent.append(icon);
    }
}

// A short press uses the primary action. The arrow corner, a long press,
// or a secondary click invokes PMApp's own button context handler.
/**
 * Distinguishes a navigation click from a request for the history menu.
 */
function historyButton(b, tool) {
    let timer, opened;

    const cancel = () => clearTimeout(timer);
    const open = () => {
        cancel();

        if (opened || b.disabled || !b.isConnected) {
            return;
        }

        opened = true;

        send('buttonMenu', tool.handle);
    };

    b.onpointerdown = (e) => {
        opened = false;

        if (e.button !== primaryButton) {
            return;
        }

        if (e.offsetX >= tool.width - 9 && e.offsetY >= tool.height - 9) {
            open();
        } else {
            timer = setTimeout(open, historyDelayMS);
        }
    };
    b.onpointerup = b.onpointercancel = b.onpointerleave = cancel;
    b.oncontextmenu = (e) => {
        e.preventDefault();
        open();
    };
    b.onclick = (e) => {
        if (!opened || !e.detail) {
            command(tool.id);
        }
    };
}

// Keep the window stable across pointer events. Only the latest position in
// each animation frame crosses into Wasm. A stale timer can never activate
// a different menu after a click, application switch or guest restart.
let hoverFrame, dwellTimer, dwellKey;
let edgeTimer, pointerTask, pointerKey;

// Match a guest timer to its original session and window across repaints.
/**
 * Advances guest hover handling while the pointer is stationary.
 */
function pointerTimer(view) {
    const key = view?.hoverSerial ? [session, view.hoverWindow, view.hoverSerial].join('/') : '';

    if (key === pointerKey) {
        return;
    }

    clearTimeout(pointerTask);

    pointerKey = key;

    if (key) {
        pointerTask = setTimeout(() => {
            if (pointerKey === key && guest?.browser?.hoverSerial === view.hoverSerial) {
                send('pointerTimeout', view.hoverWindow, view.hoverSerial);
            }
        }, view.hoverDelay);
    }
}

/**
 * Tracks movement over an open guest popup.
 * @param {PointerEvent} e Position inside the visible part of the menu layer.
 */
function movePopup(e) {
    if (e.pointerType === 'touch') {
        return;
    }

    const layer = e.currentTarget;
    const handle = Number(layer.dataset.handle);
    const x = Math.floor(e.offsetX);
    const y = Math.floor(e.offsetY);
    //keep the current offset unless the pointer enters an edge zone
    const stationary = 0;

    let step = stationary;

    if (y < bookmarkEdge) {
        step = -bookmarkStep;
    } else if (y > layer.clientHeight - bookmarkEdge) {
        step = bookmarkStep;
    }

    clearTimeout(edgeTimer);

    /**
     * Delivers the pending popup position on the next animation frame.
     */
    function track() {
        if (!layer.isConnected || Number(layer.dataset.handle) !== handle) {
            return;
        }

        const key = [handle, x, y + layer.scrollTop].join('/');

        if (layer.dataset.point !== key) {
            layer.dataset.point = key;

            cancelAnimationFrame(hoverFrame);

            hoverFrame = requestAnimationFrame(() => {
                if (layer.isConnected && guest?.browser?.popup) {
                    send('popupMove', handle, x, Math.floor(y + layer.scrollTop));
                }
            });
        }

        if (step !== stationary && layer.scrollHeight > layer.clientHeight) {
            edgeTimer = setTimeout(() => {
                const old = layer.scrollTop;

                layer.scrollTop += step;

                if (layer.scrollTop !== old) {
                    track();
                }
            }, bookmarkIntervalMS);
        }
    }

    track();
}

/**
 * Routes either button to the original guest window in scrolled popup coordinates.
 * @param {MouseEvent} event A click or context menu request on the active or parent layer.
 */
function pressPopup(event) {
    const layer = event.currentTarget;
    const handle = Number(layer.dataset.handle);
    const action = event.type === 'contextmenu' ? 'popupContextAt' : 'popupClickAt';
    const x = Math.floor(event.offsetX);
    const y = Math.floor(event.offsetY + layer.scrollTop);

    event.preventDefault();
    event.stopPropagation();
    cancelAnimationFrame(hoverFrame);
    clearTimeout(edgeTimer);

    if (layer.isConnected && guest?.browser?.popup) {
        send(action, handle, x, y);
    }
}

/**
 * Paints one menu and restores its scroll offset when the guest changes focus.
 * Clamp against the live frame so a dialog's last size cannot pin a restored
 * bookmark menu to the wrong row before the desktop resizes its iframe.
 * @param {HTMLElement} layer Active popup or one of its visible ancestors.
 * @param {object} view Original menu geometry, drawing commands, and text.
 * @param {Map<number, number>} offsets Scroll positions in logical pixels by guest HWND.
 */
function paintPopup(layer, view, offsets) {
    const top = client.offsetTop + client.clientTop + view.y;
    const left = client.offsetLeft + client.clientLeft + view.x;
    // New handles start at the top. A reused DOM layer can now own a different HWND.
    const topOfMenu = 0;

    if (Number(layer.dataset.handle) !== view.handle) {
        delete layer.dataset.point;
    }

    layer.dataset.handle = String(view.handle);

    Object.assign(layer.style, {
        left: `clamp(0px, ${left}px, 100% - ${view.width}px)`,
        top: `clamp(0px, ${top}px, 100% - ${view.height}px)`,
        width: view.width + 'px',
        height: `min(${view.height}px, 100%)`,
    });
    layer.replaceChildren(marksLayer(layer, view.marks, view.height));
    iconLayer(layer, view.icons);
    textLayer(layer, view.runs);

    layer.scrollTop = offsets.get(view.handle) ?? topOfMenu;
    layer.onpointermove = movePopup;
    layer.onpointerleave = () => clearTimeout(edgeTimer);
    layer.onwheel = (event) => {
        event.preventDefault();

        layer.scrollTop += event.deltaY;
    };
    layer.onclick = pressPopup;
    layer.oncontextmenu = pressPopup;
}

/**
 * Keeps parent menus mapped while a submenu has focus. A guest menu may
 * move between the keyboard layer and a parent layer without losing its row.
 * @param {object|null} view Focused guest popup with its ancestors, or null on dismissal.
 */
function renderPopup(view) {
    const previous = el('pmPopup');
    const key = view?.serial ? [session, view.handle, view.serial].join('/') : '';

    if (key !== dwellKey) {
        clearTimeout(dwellTimer);

        dwellKey = key;

        if (key) {
            dwellTimer = setTimeout(() => {
                if (dwellKey === key && guest?.browser?.popup?.handle === view.handle) {
                    send('popupTimeout', view.handle, view.serial);
                }
            }, view.delay);
        }
    }

    if (!view && !previous) {
        return;
    }

    const ancestors = frame.querySelectorAll('.pmAncestor');

    if (!view) {
        for (const layer of ancestors) {
            layer.remove();
        }

        if (previous.contains(document.activeElement)) {
            el('address')?.focus({ preventScroll: true });
        }

        previous.remove();

        return;
    }

    const offsets = new Map();
    const parents = view.parents || [];
    const popup = previous || document.createElement('div');

    if (previous) {
        offsets.set(Number(previous.dataset.handle), previous.scrollTop);
    }

    for (const [depth, layer] of ancestors.entries()) {
        offsets.set(Number(layer.dataset.handle), layer.scrollTop);

        if (depth >= parents.length) {
            layer.remove();
        }
    }

    if (!previous) {
        popup.id = 'pmPopup';
        popup.tabIndex = -1;

        popup.setAttribute('role', 'listbox');
        frame.append(popup);
        popup.focus({ preventScroll: true });
    }

    for (const [depth, parent] of parents.entries()) {
        const layer = ancestors[depth] || document.createElement('div');

        if (!ancestors[depth]) {
            layer.className = 'pmAncestor';

            popup.before(layer);
        }

        paintPopup(layer, parent, offsets);
    }

    popup.setAttribute('aria-label', view.text);
    paintPopup(popup, view, offsets);

    for (const [i, node] of popup.querySelectorAll('.pmText').entries()) {
        node.setAttribute('role', 'option');
        node.setAttribute('aria-selected', String(view.runs[i][2] === menuHighlight));
    }
}

/**
 * Identifies a PM field across a repaint without retaining its old DOM node.
 * @param {EventTarget|null} field Current or incoming focus target.
 * @returns {object|null} Guest window and control identity for a PM field.
 */
function editorTarget(field) {
    if (
        !guest ||
        !(field instanceof HTMLElement) ||
        !field.matches('#filePane .pmField[data-handle]')
    ) {
        return null;
    }

    return {
        frame: guest.frameID,
        dialog: guest.dialogID,
        handle: field.dataset.handle,
        tag: field.localName,
    };
}

/**
 * Saves the active control before PM starts a nested message loop. Removing
 * the old editor must not send a late change to the new dialog.
 * @returns {object|null} The owner, control handle and any uncommitted edit.
 */
function suspendEditor() {
    const field = document.activeElement;
    const target = editorTarget(field);

    if (!target) {
        return null;
    }

    field.onchange = null;
    field.onblur = null;

    return {
        ...target,
        original: field.defaultValue,
        value: field.value,
        start: field.selectionStart,
        end: field.selectionEnd,
        direction: field.selectionDirection,
        scroll: field.scrollLeft,
    };
}

/**
 * Restores focus to the matching control and reinstates any pending draft
 * only when the guest left the field unchanged. The inactive copy shows the
 * edit without taking focus from the new dialog.
 * @param {object|null} saved Field identity or editor state captured by suspendEditor.
 * @param {boolean} active Whether the original dialog is active again.
 */
function restoreEditor(saved, active) {
    if (!saved || guest?.frameID !== saved.frame || guest?.dialogID !== saved.dialog) {
        return;
    }

    const controls = el('filePane').querySelectorAll('.pmField');
    const field = Array.from(controls).find(
        (node) => node.localName === saved.tag && node.dataset.handle === saved.handle,
    );

    if (!field) {
        return;
    }

    const entry =
        (field instanceof HTMLInputElement || field instanceof HTMLTextAreaElement) &&
        field.defaultValue === saved.original;

    if (entry && !field.readOnly && saved.value !== field.value) {
        field.value = saved.value;
    }

    if (active) {
        field.focus({ preventScroll: true });
    }

    if (entry) {
        field.setSelectionRange(saved.start, saved.end, saved.direction);

        field.scrollLeft = saved.scroll;
    }
}

// Keep the native selection model and keyboard navigation. Expanding the
// list inside the client avoids a separate platform menu over PM chrome.
const comboArrowWidth = 17; // Width of the PM arrow and its outer edge in logical pixels.
const comboRowHeight = 16; // Logical line height including the selection margin.
const maxComboRows = 10; // Keep long lists within a small client and scroll remaining rows.
const comboListHandle = 0; // NULLHANDLE identifies an expanded combo.
const listBorder = 2; // One logical pixel at each edge of the list.
const minListRows = 2; // HTML selects enter list mode only above one visible row.

/**
 * Adds the shared PM scrollbar alongside a list box or an expanded combo.
 * The select retains focus, highlighting and keyboard navigation.
 * @param {HTMLSelectElement} list The visible list in the guest client.
 * @param {number} [listHandle] WC_LISTBOX handle, or NULLHANDLE for a combo.
 * @returns {Function|undefined} Cleanup function for a scrollable list.
 */
function choiceScroll(list, listHandle = comboListHandle) {
    const singleRow = 1; // Minimum viewport for the disabled bar of an empty WC_LISTBOX.
    const total = list.options.length;
    const height = list.clientHeight;
    const overflow = list.scrollHeight > height;

    if (!height || (!listHandle && !overflow)) {
        return;
    }

    const edge = list.clientTop;
    const rowHeight = overflow && total ? list.scrollHeight / total : height;
    const visible = overflow
        ? Math.max(singleRow, Math.floor(height / rowHeight))
        : Math.max(singleRow, total);
    const bar = document.createElement('canvas');

    let timer;

    bar.className = listHandle ? 'pmListBar' : 'pmChoiceBar';

    list.parentElement.append(bar);

    /** Repeats a held arrow or shaft only while the same list is open. */
    function repeat() {
        timer = undefined;

        update('repeat');
    }

    /**
     * Sends logical list-relative coordinates to the PM scrollbar handler.
     * @param {string} action The list or pointer action.
     * @param {PointerEvent} [event] An optional captured pointer.
     */
    function update(action, event) {
        if (!list.isConnected || !list.size) {
            return;
        }

        //a clipped final row leaves less than a full line of travel at the bottom
        const first =
            overflow && list.scrollTop >= list.scrollHeight - height
                ? total - visible
                : Math.round(list.scrollTop / rowHeight);
        const state = pmAction(
            'choiceBar',
            first,
            visible,
            total,
            height,
            action,
            Math.floor(event?.offsetX ?? 0),
            Math.floor(event?.offsetY ?? 0),
            listHandle,
        );

        if (!state?.image) {
            bar.remove();

            return;
        }

        if (action === 'open') {
            list.classList.add('pmScrollList');

            list.style.paddingRight = state.width + 'px';

            Object.assign(bar.style, {
                top: list.offsetTop + edge + 'px',
                left: list.offsetLeft + list.offsetWidth - edge - state.width + 'px',
                width: state.width + 'px',
                height: height + 'px',
            });
        }

        paint(bar, state.image);

        if (state.first !== first) {
            list.scrollTop = state.first * rowHeight;
        }

        if (!state.delay) {
            clearTimeout(timer);

            timer = undefined;
        } else if (timer === undefined) {
            timer = setTimeout(repeat, state.delay);
        }
    }

    /** Capture only the primary button and leave the list focused. */
    bar.onpointerdown = (event) => {
        event.preventDefault();
        event.stopPropagation();

        if (event.button === primaryButton) {
            bar.setPointerCapture(event.pointerId);
            update('press', event);
        }
    };

    /** Continue a drag even when the thumb leaves the bar. */
    bar.onpointermove = (event) => {
        if (bar.hasPointerCapture(event.pointerId)) {
            update('drag', event);
        }
    };

    /** Stop a repeat without accepting or dismissing the current row. */
    bar.onpointerup = bar.onpointercancel = (event) => {
        if (bar.hasPointerCapture(event.pointerId)) {
            update('release', event);
            bar.releasePointerCapture(event.pointerId);
        }
    };

    /** Wheel motion over the bar belongs to this list and never its owner. */
    bar.onwheel = (event) => {
        event.preventDefault();
        event.stopPropagation();

        const unit =
            event.deltaMode === WheelEvent.DOM_DELTA_LINE
                ? rowHeight
                : event.deltaMode === WheelEvent.DOM_DELTA_PAGE
                  ? height
                  : 1;

        list.scrollTop += event.deltaY * unit;
    };
    bar.oncontextmenu = (event) => event.preventDefault();
    list.onscroll = () => update('paint');

    update('open');

    /** Release the temporary surface and any pending repetition. */
    return function removeBar() {
        clearTimeout(timer);

        list.classList.remove('pmScrollList');

        list.onscroll = null;
        list.style.paddingRight = '';

        bar.remove();
    };
}

/**
 * Opens a square, theme-colored list at the PM field's logical position.
 * @param {HTMLSelectElement} node Selection surface above the PM control.
 * @param {object} field Guest geometry, entries and current selection.
 */
function bindCombo(node, field) {
    let removeBar;

    node.setAttribute('aria-expanded', 'false');

    /** Places the list above the field if its preferred height will not fit below. */
    function open() {
        if (node.size || !node.options.length) {
            return;
        }

        const bottom = field.y + field.height;
        const below = node.parentElement.clientHeight - bottom;
        const room = Math.max(below, field.y);
        const rows = Math.min(maxComboRows, node.options.length);
        const height = Math.min(rows * comboRowHeight + listBorder, room);

        node.size = Math.max(minListRows, rows);
        node.style.top = (height <= below ? bottom : field.y - height) + 'px';
        node.style.height = height + 'px';

        node.classList.add('pmChoices');
        node.setAttribute('aria-expanded', 'true');
        node.focus({ preventScroll: true });

        if (node.selectedIndex >= 0) {
            node.scrollTop = Math.max(
                0,
                (node.selectedIndex + 1) * comboRowHeight - height + listBorder,
            );
        }

        removeBar = choiceScroll(node);
    }

    /**
     * Resolves a pending selection without modifying the guest on cancellation.
     * @param {boolean} commit Whether the user confirmed the highlighted item.
     */
    function close(commit) {
        if (!node.size) {
            return;
        }

        removeBar?.();

        removeBar = undefined;

        node.removeAttribute('size');

        node.style.top = field.y + 'px';
        node.style.height = field.height + 'px';

        node.classList.remove('pmChoices');
        node.setAttribute('aria-expanded', 'false');

        if (commit) {
            node.onchange();
        } else {
            node.selectedIndex = field.selected;
        }
    }

    /** Suppresses the platform chooser on the collapsed control only. */
    node.onmousedown = (event) => {
        if (!node.size && event.button === primaryButton) {
            event.preventDefault();
            open();
        }
    };

    /** Commit only clicks on a row, leaving scrollbar presses to the list. */
    node.onclick = (event) => {
        if (event.target instanceof HTMLOptionElement) {
            close(true);
        }
    };

    node.onblur = () => close(false);

    /** Use the list's own cursor keys and cancel unconfirmed navigation on Escape. */
    node.onkeydown = (event) => {
        event.stopPropagation();

        if (
            event.key === 'Escape' ||
            event.key === 'F4' ||
            event.key === 'Enter' ||
            event.key === ' '
        ) {
            event.preventDefault();

            if (node.size) {
                close(event.key !== 'Escape');
            } else if (event.key !== 'Escape') {
                open();
            }
        } else if (!node.size && ['ArrowDown', 'ArrowUp'].includes(event.key)) {
            event.preventDefault();
            open();
        }
    };
}

// The guest supplies geometry, values, limits and list entries. The host
// supplies the editing surface only while the underlying control is active.
/**
 * Overlays an entry field that honors the guest's current read-only state.
 * The drop-down arrow retains its own hit target for editable combos.
 *
 * @param {HTMLElement} parent The guest client surface.
 * @param {object} field The current PM field snapshot.
 */
function addFieldEditor(parent, field) {
    const input = document.createElement(field.multiline ? 'textarea' : 'input');
    const width = Math.max(1, field.width - (field.choices ? comboArrowWidth : 0));

    input.className = 'pmField';
    input.dataset.handle = field.handle;
    input.defaultValue = field.text;
    input.maxLength = field.limit;
    input.readOnly = Boolean(field.readOnly);
    input.autocomplete = 'off';
    input.spellcheck = false;

    Object.assign(input.style, {
        left: field.x + 'px',
        top: field.y + 'px',
        width: width + 'px',
        height: field.height + 'px',
    });

    /**
     * Ends field editing without triggering the dialog's default button.
     * Escape restores the guest text before focus leaves the input.
     * @param {KeyboardEvent} event Key pressed in the active entry field.
     */
    input.onkeydown = (event) => {
        if (field.choices && (event.key === 'F4' || (event.altKey && event.key === 'ArrowDown'))) {
            event.preventDefault();
            event.stopPropagation();
            input.previousElementSibling.dispatchEvent(new KeyboardEvent('keydown', { key: 'F4' }));

            return;
        }

        if (
            field.inPlace &&
            (event.key === 'Enter' || event.key === 'Escape') &&
            !event.isComposing
        ) {
            event.preventDefault();
            event.stopPropagation();

            input.onblur = null;

            send('editDone', field.handle, input.value, event.key === 'Enter');

            return;
        }

        if (field.multiline && event.key === 'Enter' && !event.ctrlKey) {
            event.stopPropagation();

            return;
        }

        if (event.key === 'Escape') {
            input.value = field.text;
        }

        if (event.key === 'Enter' || event.key === 'Escape') {
            event.preventDefault();
            event.stopPropagation();
            input.blur();
        }
    };

    // An assigned value alone does not cause a native change on blur.
    /**
     * Sends a changed entry to the guest without choosing a dropdown item.
     * Blur identifies the next field before the guest repaints the dialog.
     * @param {FocusEvent} event Focus transfer to another control.
     */
    input.onblur = function commitField(event) {
        if (!input.isConnected || input.readOnly || input.value === field.text) {
            return;
        }

        const next = editorTarget(event.relatedTarget);

        send('field', field.handle, input.value, -1);

        if (next && !event.relatedTarget.isConnected) {
            restoreEditor(next, true);
        }
    };

    parent.append(input);

    if (field.inPlace) {
        input.focus({ preventScroll: true });
        input.setSelectionRange(input.value.length, input.value.length);
    }
}

/**
 * Places editable controls at guest-provided bounds.
 *
 * @param {HTMLElement} parent The guest client surface.
 * @param {object[]} fields The visible controls on the current page.
 */
function fieldLayer(parent, fields) {
    for (const f of fields || []) {
        if (!f.choices) {
            addFieldEditor(parent, f);

            continue;
        }

        const node = document.createElement('select');

        node.className = 'pmField';
        node.dataset.handle = f.handle;

        Object.assign(node.style, {
            left: f.x + 'px',
            top: f.y + 'px',
            width: f.width + 'px',
            height: f.height + 'px',
        });

        if (f.list) {
            const available = f.height - listBorder;

            node.style.setProperty('--pm-list-row', f.rowHeight + 'px');

            node.size = Math.max(minListRows, Math.floor(available / f.rowHeight));
        }

        for (const choice of f.choices) {
            node.add(new Option(choice, choice));
        }

        node.selectedIndex = f.selected;

        /** Defer list navigation in a combo until the selected row is confirmed. */
        node.onchange = () => {
            if (f.list || !node.size) {
                send('field', f.handle, node.value, node.selectedIndex);
            }
        };

        if (!f.list) {
            bindCombo(node, f);
        }

        parent.append(node);

        if (f.list) {
            /** Waits for the file pane to attach the list before measuring its rows. */
            function attachListBar() {
                if (node.isConnected) {
                    choiceScroll(node, f.handle);
                }
            }

            queueMicrotask(attachListBar);
        }

        if (f.editable) {
            addFieldEditor(parent, f);
        }
    }
}

/**
 * Forwards a context menu request to the guest at the pointer location.
 */
function fileContext(e) {
    if ((!guest?.browser && !guest?.canvas) || e.target.closest('input,select,textarea')) {
        return;
    }

    e.preventDefault();

    const box = el('filePane').getBoundingClientRect();

    send('context', Math.floor(e.clientX - box.left), Math.floor(e.clientY - box.top));
}

// Cancel browser navigation on all three mouse phases and dispatch once.
/**
 * Maps mouse side buttons to navigation commands.
 */
function sideButton(e) {
    if (e.button !== 3 && e.button !== 4) {
        return 0;
    }

    e.preventDefault();

    return e.type === 'mouseup' ? (e.button === 3 ? fileCommands.back : fileCommands.forward) : 0;
}

/**
 * Suppresses duplicate navigation events for a single button press.
 */
function mouseNavigation(e) {
    if (!guest?.browser || frame.hidden || document.querySelector('dialog[open]')) {
        return;
    }

    const id = sideButton(e);

    if (!id) {
        return;
    }

    dismiss();

    if (guest.browser.popup) {
        send('dismissPopup');
    }

    command(id);
}

// Only the child WC_ENTRYFIELD edits text. Its parent paints its own
// caption, underline, border and dropdown button in the toolbar's PS.
/**
 * Reconciles the tree, document pane and status line with the guest view.
 */
function renderFileBrowser() {
    const pane = el('filePane'),
        status = el('fileStatus');
    const view = guest.browser;

    pointerTimer(view);

    pane.style.cursor = view?.cursor || '';
    el('toolbar').style.cursor = view?.cursor || '';

    pane.hidden = status.hidden = !view;

    if (!view) {
        return renderPopup(null);
    }

    const { entry, field } = view;
    const address = el('address'),
        arrow = el('comboArrow');

    Object.assign(address.style, {
        left: entry.x + 'px',
        bottom: entry.y + 'px',
        width: entry.width + 'px',
        height: entry.height + 'px',
    });
    address.setAttribute('aria-label', view.caption.text.trim());
    address.setAttribute('aria-expanded', String(!!view.popup));

    if (address.dataset.path !== view.address) {
        address.value = address.dataset.path = view.address;
    }

    const start = entry.x + entry.width;

    Object.assign(arrow.style, {
        left: start + 'px',
        bottom: field.y + 'px',
        width: field.x + field.width - start + 'px',
        height: field.height + 'px',
    });

    const toolbar = el('toolbar');

    for (const layer of toolbar.querySelectorAll('.gpi,.pmText')) {
        layer.remove();
    }

    toolbar.prepend(marksLayer(toolbar, view.toolMarks));
    textLayer(toolbar, view.toolText, () => () => send('bookmarks'));

    for (const caption of toolbar.querySelectorAll('.pmText')) {
        caption.oncontextmenu = fileContext;

        caption.setAttribute('aria-haspopup', 'menu');
    }

    status.replaceChildren(marksLayer(status, view.statusMarks));
    textLayer(status, view.statusText);

    const display = document.createDocumentFragment();

    display.append(marksLayer(pane, view.marks));

    const isLink = (x, y) => x >= view.split + view.tree || (x < view.tree && y >= view.treeTop);

    iconLayer(display, view.icons, isLink);
    textLayer(display, view.runs, (x, y, ink) => {
        if (isLink(x, y) && (x < view.tree || ink === 1 || ink === 9)) {
            return (event) => send('click', x + 2, y + 8, pointerFlags(event));
        }
    });
    fieldLayer(display, view.fields);

    //keep the same compositing boundary at fractional scale, including between drags
    const selection = document.createElement('div');

    Object.assign(selection.style, {
        position: 'absolute',
        inset: '0',
        pointerEvents: 'none',
        mixBlendMode: 'difference',
    });

    if (view.outline.length) {
        //white difference inverts every underlying pixel, including glyphs and icons
        selection.append(marksLayer(pane, view.outline));
    }

    display.append(selection);

    if (view.scrollMarks?.length) {
        display.append(marksLayer(pane, view.scrollMarks));
    }

    pane.replaceChildren(display);

    if (view.tip) {
        const tip = document.createElement('div');
        const { x, y, width, height, marks, runs } = view.tip;

        Object.assign(tip.style, {
            position: 'absolute',
            left: x + 'px',
            top: y + 'px',
            width: width + 'px',
            height: height + 'px',
            pointerEvents: 'none',
            overflow: 'hidden',
            zIndex: 3,
        });
        pane.append(tip);
        tip.append(marksLayer(tip, marks));
        textLayer(tip, runs);
    }

    renderPopup(view.popup);
}

// Only the browser file chooser can provide a folder. Paths presented to
// the guest are relative to that root and never refer back to a host API.
/**
 * Offers available virtual drive letters for a folder snapshot.
 */
function drivePicker() {
    const { letters } = guest.browser;
    const dialog = el('drives');
    const free = [...'DEFGHIJKLMNOPQRSTUVWXYZ'].filter((l) => !letters.includes(l));

    el('roots').replaceChildren(
        ...[...letters].map((l) =>
            button(l + ':\\', () => {
                dialog.close();
                send('address', l + ':\\');
            }),
        ),
    );
    el('letter').replaceChildren(...free.map((l) => new Option(l + ':', l)));

    el('mountControls').hidden = !free.length;
    el('mountFolder').onclick = () => el('folder').click();

    dialog.showModal();
}

// Prepare File API objects in selection order without sending a host
// directory name to Wasm. A failed read must leave the drive untouched.
/**
 * Collects relative paths and contents for a virtual drive.
 */
async function folderEntries(files, translate) {
    if (files.length > mountFileLimit || files.reduce((n, f) => n + f.size, 0) > mountByteLimit) {
        throw Error(
            translate(
                'Choose a smaller folder (128 files, 32 MiB total).',
                'Bitte einen kleineren Ordner auswählen (128 Dateien, insgesamt 32 MiB).',
            ),
        );
    }

    const rows = [];

    for (const file of files) {
        const name = file.webkitRelativePath || '';
        const slash = name.indexOf('/');

        if (slash < 1) {
            throw Error(
                translate('Folder selection is unavailable.', 'Ordnerauswahl nicht verfügbar.'),
            );
        }

        if (file.size > guestFileBytes) {
            throw Error(
                translate('Maximum file size is 16 MiB.', 'Maximale Dateigrösse ist 16 MiB.'),
            );
        }

        rows.push([name.slice(slash + 1), new Uint8Array(await file.arrayBuffer())]);
    }

    return rows;
}

// The Node integration test runs the same conversion before loading the drives.
if (typeof module !== 'undefined' && module.exports) {
    module.exports = { folderEntries, sideButton };
}

/**
 * Imports a user-selected directory into the private guest filesystem.
 * @param {FileList|File[]} files Snapshot of the selected folder.
 */
async function mountFolder(files) {
    if (!files.length) {
        return;
    }

    const letter = el('letter').value;
    const instance = session;

    el('drives').close();

    try {
        const rows = await folderEntries(files, local);

        if (!guest?.browser || instance !== session) {
            return;
        }

        const result = pmAction('mount', letter, rows);

        if (typeof result === 'string') {
            return message('PM Anywhere', result);
        }

        send('address', result.path);
    } catch (error) {
        if (instance === session) {
            message('PM Anywhere', String(error));
        }
    }
}

/**
 * Gives a standard frame or child scrollbar first access to a mouse, pen or finger.
 * The guest decides when and how often a held part repeats.
 * @param {HTMLElement} pane Persistent client surface shared by all frames.
 */
function bindFrameScroll(pane) {
    let held;
    let suppressClick = false;

    /** Arms one timer after the previous guest command has finished. */
    function schedule() {
        const delay = (guest?.browser ?? guest?.canvas)?.scrollDelay;

        if (!delay) {
            clearTimeout(held.timer);

            held.timer = undefined;
        } else if (held.timer === undefined) {
            held.timer = setTimeout(repeat, delay);
        }
    }

    /** Repeats an arrow or page only while the original frame is active. */
    function repeat() {
        if (!held || held.session !== session || !(guest?.browser ?? guest?.canvas)?.scrollDelay) {
            return;
        }

        held.timer = undefined;

        send('repeatScroll');

        if (held) {
            schedule();
        }
    }

    /**
     * Captures the persistent pane before the first repaint replaces its contents.
     * @param {PointerEvent} event Primary press in the client.
     */
    function start(event) {
        if (!event.isPrimary || event.button !== primaryButton) {
            return;
        }

        suppressClick = false;

        const view = guest?.canvas;

        if (
            (!guest?.browser?.scroll?.width && !view?.scrollWidth && !view?.scrollControls) ||
            guest.busy ||
            menu
        ) {
            return;
        }

        const bounds = pane.getBoundingClientRect();
        const x = Math.floor(event.clientX - bounds.left);
        const y = Math.floor(event.clientY - bounds.top);
        const child =
            guest.browser?.scroll ??
            view.scrollControls?.find(
                (box) =>
                    x >= box.x && y >= box.y && x < box.x + box.width && y < box.y + box.height,
            );

        if (!child && !view.scrollWidth) {
            return;
        }

        const left = child ? child.x : view.width - view.scrollWidth;
        const top = child ? child.y : 0;
        const width = child ? child.width : view.scrollWidth;
        const height = child ? child.height : view.height;

        if (x < left || x >= left + width || y < top || y >= top + height) {
            return;
        }

        event.stopImmediatePropagation();
        event.preventDefault();
        pane.setPointerCapture(event.pointerId);

        held = { id: event.pointerId, session, x, y };
        suppressClick = true;

        send('beginDrag', x, y, pointerFlags(event));

        if (held) {
            schedule();
        }
    }

    /**
     * Tracks a held part outside the window and cancels its repeat on release.
     * @param {Event} event Pointer motion, release, cancellation or lost focus.
     */
    function track(event) {
        if (!held || (event.type !== 'blur' && event.pointerId !== held.id)) {
            return;
        }

        if (event.type !== 'blur') {
            event.stopImmediatePropagation();
        }

        const active = held;
        const done = event.type !== 'pointermove';

        if (!done || event.type === 'pointerup') {
            const bounds = pane.getBoundingClientRect();

            active.x = Math.floor(event.clientX - bounds.left);
            active.y = Math.floor(event.clientY - bounds.top);
        }

        if (done || active.session !== session) {
            clearTimeout(active.timer);

            held = undefined;
        }

        if (active.session === session) {
            send('drag', active.x, active.y, done);

            if (held) {
                schedule();
            }
        }
    }

    /**
     * Discards the click already handled by the initial press, including a
     * delayed touch click. A new pointer press starts a fresh gesture.
     * @param {MouseEvent} event Browser-generated click.
     */
    function finishClick(event) {
        if (suppressClick && event.detail) {
            suppressClick = false;

            event.preventDefault();
            event.stopImmediatePropagation();
        }
    }

    pane.addEventListener('pointerdown', start);
    pane.addEventListener('pointermove', track);
    pane.addEventListener('pointerup', track);
    pane.addEventListener('pointercancel', track);
    pane.addEventListener('lostpointercapture', track);
    pane.addEventListener('click', finishClick, true);
    window.addEventListener('blur', track);
}

// Register browser input once the shared host and controls are ready.
/**
 * Installs pointer, keyboard and drive handlers for a session.
 */
function bindFileBrowser() {
    el('folder').onchange = (e) => {
        mountFolder([...e.target.files]);

        e.target.value = '';
    };

    el('addDocument').onchange = (e) => {
        openFile(e.target.files[0], true);

        e.target.value = '';
    };

    for (const type of ['mousedown', 'mouseup', 'auxclick']) {
        frame.addEventListener(type, mouseNavigation, true);
    }

    const pane = el('filePane');
    const bar = el('toolbar');

    let moveFrame, point, lastPoint;
    let press, clickPoint;
    let canceled = false;

    bindFrameScroll(pane);

    /**
     * Checks whether the guest wants uncaptured motion in the client.
     * @returns {boolean} True for an active file pane or a bitmap control.
     */
    function tracksClientMotion() {
        // A move under an expanded list can repaint its owner and detach the list.
        if (pane.querySelector('select.pmChoices')) {
            return false;
        }

        return guest?.browser
            ? !guest.browser.popup && !guest.browser.fields.length
            : guest?.canvas?.imageCursor !== undefined;
    }

    /**
     * Coalesces hover requests before crossing into WebAssembly.
     */
    function queueMove(x, y) {
        const key = [session, x, y].join('/');

        if (key === lastPoint) {
            return;
        }

        lastPoint = key;
        point = [x, y];

        if (moveFrame) {
            return;
        }

        const instance = session;

        /**
         * Sends the latest coordinates only while their guest is still active.
         */
        function deliverMove() {
            moveFrame = 0;

            if (instance !== session || menu || !tracksClientMotion()) {
                lastPoint = '';

                return;
            }

            send('move', ...point);
        }

        moveFrame = requestAnimationFrame(deliverMove);
    }

    /**
     * Converts viewport coordinates to the PM client's host coordinates.
     */
    function position(event) {
        const bounds = pane.getBoundingClientRect();

        //fractional host coordinates can land just short of a logical pixel
        return [Math.round(event.clientX - bounds.left), Math.round(event.clientY - bounds.top)];
    }

    /**
     * Forwards uncaptured mouse or pen movement to the visible PM control.
     * @param {PointerEvent} event Motion in the current client.
     */
    function hoverClient(event) {
        if (!tracksClientMotion() || event.pointerType === 'touch' || event.buttons) {
            return;
        }

        queueMove(...position(event));
    }

    /**
     * Clears the guest's hover state without interrupting a captured drag.
     */
    function leaveClient() {
        if (tracksClientMotion() && !press?.moving) {
            queueMove(-1, -1);
        }
    }

    /**
     * Checks whether the active guest surface can handle a captured drag.
     */
    function acceptsDrag(event) {
        return (
            guest?.browser ||
            (event.currentTarget === pane &&
                guest?.canvas &&
                !guest.canvas.dialog &&
                !guest.canvas.textInput)
        );
    }

    /**
     * Records the initial press until movement distinguishes it from a click.
     */
    function begin(event) {
        clickPoint = undefined;
        canceled = false;

        if (
            !acceptsDrag(event) ||
            event.button !== primaryButton ||
            event.pointerType === 'touch' ||
            event.target.closest('input,select,textarea') ||
            guest.browser?.popup
        ) {
            return;
        }

        const [x, y] = position(event);

        cancelAnimationFrame(moveFrame);

        moveFrame = 0;
        lastPoint = '';

        if (event.target === pane) {
            pane.setPointerCapture(event.pointerId);
        }

        press = {
            id: event.pointerId,
            x,
            y,
            flags: pointerFlags(event),
            moving: false,
            host: event.currentTarget,
            session,
            end: [x, y],
        };
    }

    /**
     * Completes an interrupted drag where the guest last saw the pointer.
     * Browser cancellation events do not reliably include client coordinates.
     * @param {PointerEvent|FocusEvent} event Capture loss, cancellation or blur.
     */
    function cancelDrag(event) {
        if (
            !press ||
            (event.type !== 'blur' && event.pointerId !== press.id) ||
            (event.type === 'lostpointercapture' && event.target !== press.host)
        ) {
            return;
        }

        const active = press;

        press = undefined;
        clickPoint = undefined;
        canceled = true;

        if (active.host.hasPointerCapture(active.id)) {
            active.host.releasePointerCapture(active.id);
        }

        if (active.session === session && active.moving) {
            send('drag', ...active.end, true);
        }
    }

    /**
     * Forwards captured movement and suppresses the synthetic click after release.
     * @param {PointerEvent} event Motion or release over the PM control.
     */
    function drag(event) {
        if (!press || event.pointerId !== press.id) {
            return;
        }

        if (press.session !== session || !acceptsDrag(event)) {
            cancelDrag(event);

            return;
        }

        const [x, y] = position(event);
        const done = event.type !== 'pointermove';

        if (
            !press.moving &&
            Math.max(Math.abs(x - press.x), Math.abs(y - press.y)) >= mouseDragThreshold
        ) {
            press.moving = true;

            if (!done) {
                press.host.setPointerCapture(press.id);
            }

            send('beginDrag', press.x, press.y, press.flags);
        }

        if (press.moving) {
            press.end = [x, y];

            send('drag', x, y, done);
        }

        if (done) {
            const suppress = press.moving;

            //a synthesized click can round the same pointer to the next pixel at fractional DPI
            if (!suppress && event.type === 'pointerup' && press.host === pane) {
                clickPoint = [x, y];
            }

            press = null;

            if (suppress) {
                const cancel = (click) => click.stopImmediatePropagation();

                document.addEventListener('click', cancel, { once: true, capture: true });
                setTimeout(() => document.removeEventListener('click', cancel, true), 0);
            }
        }
    }

    for (const surface of [bar, pane]) {
        surface.addEventListener('pointerdown', begin);
        surface.addEventListener('pointermove', drag);
        surface.addEventListener('pointerup', drag);
        surface.addEventListener('pointercancel', cancelDrag);
        surface.addEventListener('lostpointercapture', cancelDrag);
    }

    window.addEventListener('blur', cancelDrag);

    bar.addEventListener('pointermove', (event) => {
        if (guest?.browser && !event.buttons) {
            queueMove(...position(event));
        }
    });
    bar.addEventListener('pointerleave', () => {
        if (guest?.browser && !press?.moving) {
            queueMove(-1, -1);
        }
    });
    pane.addEventListener('pointermove', hoverClient);
    pane.addEventListener('pointerleave', leaveClient);

    /**
     * Forwards clicks on the PM client itself. Opening a combo moves its
     * select below the pointer on mouse down. Firefox delivers the matching
     * click to the newly exposed pane while the list still owns the press.
     * @param {MouseEvent} e Completed pointer or keyboard activation.
     */
    function clickPane(e) {
        if (e.target !== pane || (canceled && e.detail) || pane.querySelector('select.pmChoices')) {
            return;
        }

        const [x, y] = e.detail && clickPoint ? clickPoint : [e.offsetX, e.offsetY];

        clickPoint = undefined;

        const doubleClickCount = 2; // MouseEvent.detail counts consecutive clicks.
        const action = guest?.canvas && e.detail === doubleClickCount ? 'doubleClick' : 'click';

        send(action, x, y, pointerFlags(e));
    }

    pane.oncontextmenu = fileContext;
    el('fileStatus').oncontextmenu = fileContext;
    pane.onclick = clickPane;

    let dismissing = false;

    /**
     * Close before the target starts a drag or moves focus. Some PM surfaces
     * prevent the browser's default focus change, so blur alone is insufficient.
     * @param {PointerEvent} event Pointer press in this guest window.
     */
    function dismissOnPress(event) {
        const choice = pane.querySelector('select.pmChoices');

        dismissing = false;

        if (choice && !choice.contains(event.target) && !event.target.closest('.pmChoiceBar')) {
            choice.blur();
        } else if (
            guest?.browser?.popup &&
            !event.target.closest('#pmPopup,.pmAncestor,#comboArrow,#toolbar .pmText')
        ) {
            send('dismissPopup');
        } else {
            return;
        }

        dismissing = true;

        event.preventDefault();
        event.stopImmediatePropagation();
    }

    /**
     * Consume the rest of the dismissing gesture without activating the PM
     * control underneath. Keyboard activation has no pointer click count.
     * @param {MouseEvent} event Follow-up release or click.
     */
    function consumeDismissal(event) {
        if (dismissing && (event.type === 'pointerup' || event.detail)) {
            event.preventDefault();
            event.stopImmediatePropagation();

            if (event.type !== 'pointerup') {
                dismissing = false;
            }
        }
    }

    document.addEventListener('pointerdown', dismissOnPress, true);
    document.addEventListener('pointerup', consumeDismissal, true);
    document.addEventListener('click', consumeDismissal, true);

    /**
     * Routes navigation keys to guest popups and editable address controls.
     */
    document.addEventListener('keydown', (e) => {
        if (
            e.defaultPrevented ||
            menu ||
            !guest?.browser ||
            frame.hidden ||
            document.querySelector('dialog[open]')
        ) {
            return;
        }

        if (guest.browser.popup) {
            const vk = popupKeys[e.key];

            if (vk) {
                e.preventDefault();
                send('popupKey', vk);
            } else if (e.key === 'Tab') {
                send('dismissPopup');
            }

            return;
        }

        if (e.target === el('address') && (e.key === 'F4' || (e.altKey && e.key === 'ArrowDown'))) {
            e.preventDefault();
            send('history');

            return;
        }

        if (e.key === 'PageDown' || e.key === 'PageUp') {
            e.preventDefault();
            send('scroll', e.key === 'PageDown', true);

            return;
        }

        const id =
            e.key === 'F5'
                ? fileCommands.reload
                : e.altKey
                  ? { ArrowLeft: fileCommands.back, ArrowRight: fileCommands.forward }[e.key]
                  : 0;

        if (id) {
            e.preventDefault();
            command(id);
        }
    });

    // Coalesce high-resolution trackpad events before crossing the Wasm boundary.
    let wheelFrame = 0;

    /**
     * Checks whether the active client or dialog can handle wheel input.
     */
    function canScroll() {
        return (
            guest?.browser ||
            (guest?.canvas &&
                (!guest.canvas.dialog ||
                    guest.canvas.scrollable ||
                    guest.canvas.scrollControls?.length))
        );
    }

    client.addEventListener(
        'wheel',
        /**
         * Combines wheel events into a single guest scroll per animation frame.
         */
        (e) => {
            const bar = guest?.browser?.scroll ?? guest?.canvas?.scrollControls?.[0];
            const horizontal = bar?.width > bar?.height && Math.abs(e.deltaX) > Math.abs(e.deltaY);
            const delta = horizontal ? e.deltaX : e.deltaY;

            if (!canScroll() || !delta || e.ctrlKey || e.target.closest('select[size]')) {
                return;
            }

            e.preventDefault();

            if (wheelFrame) {
                return;
            }

            wheelFrame = requestAnimationFrame(() => {
                wheelFrame = 0;

                if (canScroll()) {
                    send('scroll', delta > 0, false, horizontal);
                }
            });
        },
        { passive: false },
    );
}
