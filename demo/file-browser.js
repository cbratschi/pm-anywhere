'use strict';

// Pointer Events assigns button zero to the primary click in a PM session.
const primaryButton = 0;
const doubleClickCount = 2; // MouseEvent.detail counts consecutive clicks.

// Match the virtual drive limits before reading a dropped directory into memory.
const guestFileBytes = 16 * 1024 * 1024;
const mountFileLimit = 128;
const mountByteLimit = 32 * 1024 * 1024;

// Interval between bookmark edge scrolling steps in milliseconds.
const bookmarkIntervalMS = 80;

// Match the native popup's edge zone and wheel increment in logical pixels.
const bookmarkEdge = 12;
const bookmarkStep = 8;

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
        const options = { member: 'FBROWSER.EXE', example: 'files', arguments: 'C:\\' };

        await load('fbrowser.zip', zip, options, 'NOTES.TXT', notes, 'HELLO.XML', xml);
    } catch (error) {
        message('File Browser', String(error));
    } finally {
        el('fileDemo').disabled = false;
    }
}

// Each frame keeps its own field widgets across unrelated WM_PAINTs.
const paintedStrips = new WeakMap();

/**
 * Uses the client's control, text and editor layers for an upper frame strip.
 * The separate push buttons retain pointer capture during redraws.
 * @param {HTMLElement} bar Host for the complete upper strip.
 * @param {object|undefined} view Current stock controls and guest drawing.
 */
function renderStrip(bar, view) {
    let pane = bar.querySelector('.pmFrameStrip');

    bar.classList.toggle('paintedTools', !!view);

    if (!view) {
        pane?.remove();

        return;
    }

    if (!pane) {
        pane = document.createElement('div');
        pane.className = 'pmFrameStrip';

        bar.prepend(pane);
    }

    const keep = retainedFields(paintedStrips.get(pane), view.fields);
    const active = document.activeElement;

    if (pane.contains(active) && (!keep || !keep.has(active.dataset.handle))) {
        active.onblur = null;
    }

    const drawing = document.createDocumentFragment();
    const layer = controlLayer(pane, view);

    layer.classList.add('toolBackground');
    drawing.append(layer);
    iconLayer(drawing, view.icons);
    textLayer(drawing, view.runs, () => activatePaintedControl, pane);
    paintInversions(drawing, view);
    appendScrollbars(drawing, view);
    replaceClientDrawing(pane, drawing, keep, view.fields);
    paintedStrips.set(pane, view.fields);
}

/**
 * Routes a keyboard activation through the same PM hit test as a pointer.
 * Mouse and touch have already delivered their own press and release.
 * @param {MouseEvent} event Activation of a guest-painted control.
 */
function activatePaintedControl(event) {
    if (event.detail) {
        return;
    }

    const box = event.currentTarget.getBoundingClientRect();
    const pane = el('filePane').getBoundingClientRect();
    const x = Math.floor(box.left + box.width / 2 - pane.left);
    const y = Math.floor(box.top + box.height / 2 - pane.top);

    send('click', x, y, pointerFlags(event));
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
 * Rounds an absolute glyph origin before converting it back to local CSS pels.
 * The parent may start on half a device pixel at fractional zoom.
 * @param {number} value Logical guest coordinate.
 * @param {number} scale Physical pixels per CSS pixel.
 * @param {number} [origin] Containing pane's screen coordinate.
 * @returns {number} Snapped coordinate in the containing pane.
 */
function textOrigin(value, scale, origin = 0) {
    return Math.round((origin + value) * scale) / scale - origin;
}

// A title drag can change the compositor origin without a PM repaint.
let glyphFrameObserver;

/**
 * Track the CSS pixel origin used to composite an embedded session. A frame
 * can move while its guest continues displaying the same glyph canvases.
 * Standalone sessions use the default origin at the document's top left.
 */
function trackGlyphFrame() {
    const session = window.frameElement;

    if (glyphFrameObserver || !session?.parentElement) {
        return;
    }

    /** Publish the iframe's rounded CSS origin before device scaling. */
    function updateOrigin() {
        const box = session.getBoundingClientRect();
        const style = document.documentElement.style;

        style.setProperty('--pm-frame-x', String(Math.round(box.left)));
        style.setProperty('--pm-frame-y', String(Math.round(box.top)));
    }

    glyphFrameObserver = new MutationObserver(updateOrigin);

    glyphFrameObserver.observe(session.parentElement, { attributeFilter: ['style', 'class'] });
    updateOrigin();
}

/**
 * Publishes the text layer's origin once per layout. When an owner returns
 * from a dialog, the old menu may wrap until the iframe regains its width.
 * Existing glyph canvases can then realign without repainting the guest.
 * @param {HTMLElement} layer Connected layer containing PM labels.
 * @returns {DOMRect} Current layout rectangle for editor placement.
 */
function measureGlyphLayer(layer) {
    const bounds = layer.getBoundingClientRect();

    layer.style.setProperty('--pm-layer-x', String(Math.round(bounds.left)));
    layer.style.setProperty('--pm-layer-y', String(Math.round(bounds.top)));

    return bounds;
}

/**
 * Refreshes the position of a visible text layer at fractional density.
 * @param {HTMLElement} layer Client pane or status line after a frame resize.
 */
function realignGlyphLayer(layer) {
    if (!layer.hidden && layer.style.getPropertyValue('--pm-layer-x')) {
        measureGlyphLayer(layer);
    }
}

/**
 * Preserve one physical pixel per guest sample. A fractional CSS canvas
 * width can round before device scaling and filter the original ink twice.
 * Keep the canvas at its intrinsic size and the parent at the logical size
 * for hit testing. Translate the canvas to the nearest physical pixel.
 * @param {HTMLElement} run Label or command containing the canvas.
 * @param {HTMLCanvasElement} canvas Guest rasterized at the display scale.
 * @param {number} scale Number of physical pixels per CSS pixel.
 * @param {number} x Horizontal CSS coordinate inside the layer.
 * @param {number} y Vertical CSS coordinate inside the layer.
 */
function placeGlyphCanvas(run, canvas, scale, x, y) {
    run.style.width = canvas.style.width;
    run.style.height = canvas.style.height;

    canvas.style.width = '';
    canvas.style.height = '';
    canvas.style.transformOrigin = 'top left';

    /**
     * Compute the fractional correction for one axis in CSS pixels.
     * @param {string} axis Coordinate name.
     * @param {number} coordinate Position inside the text layer.
     * @returns {string} CSS length tracking future desktop moves.
     */
    function correction(axis, coordinate) {
        const origin = `var(--pm-frame-${axis}, 0) + var(--pm-layer-${axis}, 0)`;
        const point = `(${origin} + ${Math.round(coordinate)})`;

        return `calc((round(nearest, ${point} * ${scale}, 1) / ${scale} - ${point}) * 1px)`;
    }

    canvas.style.transform = `translate(${correction('x', x)}, ${correction('y', y)}) scale(${1 / scale})`;
}

/**
 * Places guest text runs at physical pixel boundaries.
 * @param {HTMLElement|DocumentFragment} parent Destination for PM text.
 * @param {Array} runs Guest glyph strips and captions.
 * @param {Function} [action] Optional pointer handler factory.
 * @param {HTMLElement} [pane] Connected client containing the field editors.
 */
function textLayer(parent, runs, action, pane) {
    const scale = Math.max(1, Math.min(devicePixelRatio, 4));
    const container = pane ?? parent;
    const fractional =
        !Number.isInteger(scale) &&
        container.isConnected &&
        CSS.supports('left', 'round(nearest, 1px, 1px)');

    let bounds;

    if (fractional && runs.length) {
        trackGlyphFrame();

        bounds = measureGlyphLayer(container);
    }

    for (const [x, y, ink, text, rgb, art] of runs) {
        const owner = art?.editorOwner;
        //editor glyphs share the origin used by the caret and draft surface
        const alignCanvas = fractional && art && !owner;
        const click = action?.(x, y, ink);
        const run = click ? button('', click) : document.createElement('span');

        run.className = 'pmText';

        run.setAttribute('aria-label', text);

        if (owner) {
            run.dataset.editorOwner = String(owner);
            bounds ??= pane?.getBoundingClientRect();
        }

        if (art) {
            const canvas = glyphCanvas(art, text);

            if (alignCanvas) {
                placeGlyphCanvas(run, canvas, scale, x, y);
            }

            run.append(canvas);
        } else {
            run.textContent = text;
        }

        Object.assign(run.style, {
            left: (alignCanvas ? x : textOrigin(x, scale, owner ? bounds?.left : undefined)) + 'px',
            top: (alignCanvas ? y : textOrigin(y, scale, owner ? bounds?.top : undefined)) + 'px',
            color: '#' + rgb.toString(16).padStart(6, '0'),
        });
        parent.append(run);
    }
}

/**
 * Keeps the original glyphs on their existing compositing layer if only
 * the caret moved. Otherwise hide them, including fractional edge pixels.
 * @param {HTMLElement|DocumentFragment} parent Active pane or its pending replacement layers.
 * @param {HTMLElement} surface Active PM editor and caret.
 * @param {boolean} shareText Whether the committed layout matches the draft.
 */
function showEditorDraft(parent, surface, shareText) {
    const handle = surface.dataset.editorHandle;
    const runs = parent.querySelectorAll(`[data-editor-owner="${handle}"]`);
    const caretOnly = shareText && runs.length > 0;

    surface.classList.toggle('pmCaretOnly', caretOnly);

    for (const run of runs) {
        run.style.visibility = caretOnly ? '' : 'hidden';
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
 * Paints icons while leaving hit testing to the PM window under the pointer.
 */
function iconLayer(parent, icons) {
    for (const [x, y, w, h, art] of icons) {
        const icon = document.createElement('canvas');

        paint(icon, art);
        Object.assign(icon.style, {
            position: 'absolute',
            left: x + 'px',
            top: y + 'px',
            width: w + 'px',
            height: h + 'px',
            pointerEvents: 'none',
        });
        parent.append(icon);
    }
}

// Keep the window stable across pointer events. Only the latest position in
// each animation frame crosses into Wasm. A stale timer can never activate
// a different menu after a click, application switch or guest restart.
let hoverFrame, edgeTimer;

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
                if (layer.isConnected && (guest?.canvas ?? guest?.browser)?.popup) {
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
    const click = desktop ? 'desktopPopupClickAt' : 'popupClickAt';
    const action = event.type === 'contextmenu' ? 'popupContextAt' : click;
    const x = Math.floor(event.offsetX);
    const y = Math.floor(event.offsetY + layer.scrollTop);

    event.preventDefault();
    event.stopPropagation();
    cancelAnimationFrame(hoverFrame);
    clearTimeout(edgeTimer);

    if (layer.isConnected && (guest?.canvas ?? guest?.browser)?.popup) {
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
    const top = guest?.placement
        ? `calc(var(--desktop-top) + ${view.y}px)`
        : client.offsetTop + client.clientTop + view.y + 'px';
    const left = guest?.placement
        ? `calc(var(--desktop-left) + ${view.x}px)`
        : client.offsetLeft + client.clientLeft + view.x + 'px';
    // New handles start at the top. A reused DOM layer can now own a different HWND.
    const topOfMenu = 0;

    if (Number(layer.dataset.handle) !== view.handle) {
        delete layer.dataset.point;
    }

    layer.dataset.handle = String(view.handle);

    Object.assign(layer.style, {
        left: `clamp(0px, ${left}, 100% - ${view.width}px)`,
        top: `clamp(0px, ${top}, 100% - ${view.height}px)`,
        width: view.width + 'px',
        height: `min(${view.height}px, 100%)`,
    });
    layer.replaceChildren(controlLayer(layer, view));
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
 * A guest-painted layer exposes its actual caption and text. GPI colors
 * carry no control role, item model or selection state.
 * @param {object|null} view Focused guest popup with its ancestors, or null on dismissal.
 * @param {object} [owner] Active client snapshot, omitted on teardown.
 */
function renderPopup(view, owner) {
    const previous = el('pmPopup');

    if (!view && !previous) {
        return;
    }

    const ancestors = frame.querySelectorAll('.pmAncestor');

    if (!view) {
        for (const layer of ancestors) {
            layer.remove();
        }

        const restore = owner && previous.contains(document.activeElement);

        previous.remove();

        if (restore) {
            focusClientControl(owner);
        }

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

        frame.append(popup);
        popup.focus({ preventScroll: true });
    }

    // PM owners can be raised without moving keyboard focus. Keep the
    // focused node mounted while reordering only the affected siblings.
    let front = popup;

    for (const [depth, parent] of parents.entries()) {
        const layer = ancestors[depth] || document.createElement('div');

        if (!ancestors[depth]) {
            layer.className = 'pmAncestor';
        }

        if (parent.order > view.order) {
            if (front.nextElementSibling !== layer) {
                front.after(layer);
            }

            front = layer;
        } else if (
            !ancestors[depth] ||
            popup.compareDocumentPosition(layer) & Node.DOCUMENT_POSITION_FOLLOWING
        ) {
            popup.before(layer);
        }

        paintPopup(layer, parent, offsets);
    }

    popup.setAttribute('aria-label', view.text);
    paintPopup(popup, view, offsets);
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
        !field.matches('#filePane .pmField[data-handle], #toolbar .pmField[data-handle]')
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
        selection: field.dataset.selection,
        value: field.value,
        start: field.selectionStart,
        end: field.selectionEnd,
        direction: field.selectionDirection,
        scroll: field.scrollLeft,
        listTop: field.multiple ? field.scrollTop : undefined,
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

    const controls = document.querySelectorAll('#filePane .pmField, #toolbar .pmField');
    const field = Array.from(controls).find(
        (node) => node.localName === saved.tag && node.dataset.handle === saved.handle,
    );

    if (!field) {
        return;
    }

    const entry =
        (field instanceof HTMLInputElement || field instanceof HTMLTextAreaElement) &&
        field.defaultValue === saved.original &&
        field.dataset.selection === saved.selection;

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

    if (field.multiple && saved.listTop !== undefined) {
        field.scrollTop = saved.listTop;
    }

    if (field.dataset.viewTop !== undefined && field.value === field.defaultValue) {
        field.scrollTop = Number(field.dataset.viewTop);
        field.scrollLeft = Number(field.dataset.viewLeft);
    }
}

// Keep the native selection model and keyboard navigation. Expanding the
// list inside the client avoids a separate platform menu over PM chrome.
const comboArrowWidth = 17; // Width of the PM arrow and its outer edge in logical pixels.
const maxComboRows = 10; // Keep long lists within a small client and scroll remaining rows.
const comboListHandle = 0; // NULLHANDLE identifies an expanded combo.
const listBorder = 2; // One logical pixel at each edge of the list.
const minListRows = 2; // HTML selects enter list mode only above one visible row.

/**
 * Uses the same PM row painter and scrollbar as the native host.
 * The select retains keyboard, pointer and accessibility behavior.
 * @param {HTMLSelectElement} list The visible list in the guest client.
 * @param {object} field The list box or combo and its PM font metrics.
 * @returns {Function|undefined} Cleanup function for the temporary layers.
 */
function choiceScroll(list, field) {
    const singleRow = 1; // Minimum viewport for the disabled bar of an empty WC_LISTBOX.
    const listHandle = field.list ? field.handle : comboListHandle;
    const total = list.options.length;
    const height = list.clientHeight;
    const overflow = list.scrollHeight > height;

    if (!height || !field.rowHeight) {
        return;
    }

    const edge = list.clientTop;
    const barInset = field.list ? 0 : edge; // A permanent bar spans the full PM control.
    const barHeight = field.list ? field.bar.height : height;
    const rowHeight = field.rowHeight;
    const visible = overflow
        ? Math.max(singleRow, Math.floor(height / rowHeight))
        : Math.max(singleRow, total);
    const bar = document.createElement('canvas');
    const rows = document.createElement('canvas');

    let timer;
    let origin = field.listTop;
    let applied;
    let horizontalRemainder = 0;

    bar.className = listHandle ? 'pmListBar' : 'pmChoiceBar';
    rows.className = listHandle ? 'pmChoiceRows' : 'pmChoiceRows pmPopupRows';

    rows.dataset.editorHandle = list.dataset.handle;
    bar.dataset.editorHandle = list.dataset.handle;

    list.parentElement.append(rows, bar);

    /** Paint text, selected rows and LIT_CURSOR without drawing native option glyphs. */
    function paintRows() {
        if (!list.isConnected || !list.size) {
            return;
        }

        const top = field.list ? origin * rowHeight : Math.max(0, Math.round(list.scrollTop));
        const width = field.list ? list.clientWidth : list.clientWidth - bar.offsetWidth;
        const pixels = pmAction('choiceRows', {
            handle: field.handle,
            first: Math.floor(top / rowHeight),
            offset: top % rowHeight,
            width,
            height,
            highlight: list.selectedIndex,
            focused: document.activeElement === list,
        });

        if (typeof pixels === 'string') {
            return failed(pixels);
        }

        rows.hidden = !pixels;

        if (pixels) {
            Object.assign(rows.style, {
                top: list.offsetTop + edge + 'px',
                left: list.offsetLeft + list.clientLeft + 'px',
                width: width + 'px',
                height: height + 'px',
            });

            if (field.list) {
                clipField(rows, field);
            }

            paint(rows, pixels);
        }
    }

    /** A combo previews a row until Enter, a click, or cancellation. */
    function previewRow(event) {
        if (
            !listHandle &&
            event.target instanceof HTMLOptionElement &&
            event.target.index !== list.selectedIndex
        ) {
            list.selectedIndex = event.target.index;

            paintRows();
        }
    }

    /**
     * Preview the same PM row as a permanent list. The native select still
     * handles text search, and Escape can discard all unconfirmed motion.
     * @param {KeyboardEvent} event Key for the expanded drop-down.
     */
    function navigate(event) {
        if (
            listHandle ||
            event.isComposing ||
            event.defaultPrevented ||
            !['ArrowUp', 'ArrowDown', 'PageUp', 'PageDown', 'Home', 'End'].includes(event.key)
        ) {
            return;
        }

        event.preventDefault();

        const result = pmAction('choiceKey', {
            first: Math.round(list.scrollTop / rowHeight),
            visible,
            total,
            cursor: list.selectedIndex,
            key: pmVirtualKeys[event.key],
        });

        if (result.row >= 0) {
            list.selectedIndex = result.row;
            list.scrollTop = result.first * rowHeight;

            paintRows();
        }
    }

    /** A deliberate viewport change takes precedence over the selection cursor. */
    function scrollList() {
        applied = undefined;
    }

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
            barHeight,
            action,
            Math.floor(event?.offsetX ?? 0),
            Math.floor(event?.offsetY ?? 0),
            listHandle,
        );

        if (!state?.image || (field.list && field.width <= state.width)) {
            bar.remove();
            paintRows();

            return;
        }

        if (action === 'open') {
            list.classList.add('pmScrollList');

            const right = list.offsetLeft + list.offsetWidth - barInset;

            if (!field.list) {
                list.style.paddingRight = state.width + 'px';
            }

            Object.assign(bar.style, {
                top: (field.list ? field.bar.y : list.offsetTop + barInset) + 'px',
                left: (field.list ? field.bar.x : right - state.width) + 'px',
                width: state.width + 'px',
                height: barHeight + 'px',
            });

            if (field.list) {
                clipField(bar, field);
            }
        }

        paint(bar, state.image);

        if (field.list) {
            origin = state.first;
            // choiceBar updates the PM top row without returning a new window snapshot.
            field.listTop = origin;
            list.scrollTop = origin * rowHeight;
            applied = list.scrollTop;
        } else if (state.first !== first) {
            list.scrollTop = state.first * rowHeight;
        }

        paintRows();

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
            scrollList();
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

    /**
     * Direct horizontal gestures to the PM list under the pointer. Native
     * vertical scrolling still owns ordinary wheel events over the rows.
     * @param {WheelEvent} event Wheel or high-resolution trackpad motion.
     */
    function listWheel(event) {
        if (event.ctrlKey || list.disabled) {
            return;
        }

        scrollList();

        const pan = field.horizontal && event.deltaX !== 0;

        if (!pan && event.currentTarget !== bar) {
            return;
        }

        event.preventDefault();
        event.stopPropagation();

        const unit =
            event.deltaMode === WheelEvent.DOM_DELTA_LINE
                ? rowHeight
                : event.deltaMode === WheelEvent.DOM_DELTA_PAGE
                  ? height
                  : 1;

        if (event.deltaY) {
            list.scrollTop += event.deltaY * unit;

            if (pan) {
                // Commit both axes before a guest notification can rebuild the list.
                update('scroll');
            }
        }

        if (pan) {
            const box = list.getBoundingClientRect();
            const step =
                event.deltaMode === WheelEvent.DOM_DELTA_PAGE
                    ? field.rows.width
                    : event.deltaMode === WheelEvent.DOM_DELTA_LINE
                      ? rowHeight
                      : field.rows.width / box.width;

            horizontalRemainder += event.deltaX * step;

            const pels = Math.trunc(horizontalRemainder);

            if (pels && Number.isFinite(pels)) {
                horizontalRemainder -= pels;

                send('listPan', listHandle, pels);
            }
        }
    }

    bar.onwheel = listWheel;
    bar.oncontextmenu = (event) => event.preventDefault();

    /** The first selected item and LIT_CURSOR can be many pages apart. */
    list.onscroll = () => {
        //A newly attached select may reveal its selection after PM set the top row.
        if (field.list && applied !== undefined) {
            if (list.scrollTop !== applied) {
                list.scrollTop = applied;
            }

            return;
        }

        update('scroll');
    };

    if (field.list) {
        // An owner can replace row artwork without changing the list text.
        refreshEditor.set(list, paintRows);
    }

    list.addEventListener('pointerdown', scrollList);
    list.addEventListener('wheel', listWheel, { passive: false });
    list.addEventListener('keydown', navigate);
    list.addEventListener('input', paintRows);
    list.addEventListener('focus', paintRows);
    list.addEventListener('blur', paintRows);
    list.addEventListener('mousemove', previewRow);
    update('open');

    /** Release the temporary surface and any pending repetition. */
    return function removeBar() {
        clearTimeout(timer);

        list.removeEventListener('pointerdown', scrollList);
        list.removeEventListener('wheel', listWheel);
        list.removeEventListener('keydown', navigate);
        list.removeEventListener('input', paintRows);
        list.removeEventListener('focus', paintRows);
        list.removeEventListener('blur', paintRows);
        list.removeEventListener('mousemove', previewRow);
        list.classList.remove('pmScrollList');

        list.onscroll = null;
        list.style.paddingRight = '';

        bar.remove();
        rows.remove();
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
        const parent = node.parentElement;
        const strip = parent.closest('#toolbar');
        const below =
            (strip
                ? frame.getBoundingClientRect().bottom - parent.getBoundingClientRect().top
                : parent.clientHeight) - bottom;
        const room = Math.max(below, field.y);
        const rows = Math.min(maxComboRows, node.options.length);
        const height = Math.min(rows * field.rowHeight + listBorder, room);

        node.size = Math.max(minListRows, rows);
        node.style.top = (height <= below ? bottom : field.y - height) + 'px';
        node.style.height = height + 'px';

        //an open drop-down has its own popup window
        node.style.clipPath = '';

        node.classList.add('pmChoices');
        node.setAttribute('aria-expanded', 'true');
        node.focus({ preventScroll: true });

        if (node.selectedIndex >= 0) {
            node.scrollTop = Math.max(
                0,
                (node.selectedIndex + 1) * field.rowHeight - height + listBorder,
            );
        }

        removeBar = choiceScroll(node, field);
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

        clipField(node, field);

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
        if (!node.size && event.key === 'Escape') {
            return;
        }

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
            } else {
                open();
            }
        } else if (!node.size && ['ArrowDown', 'ArrowUp'].includes(event.key)) {
            event.preventDefault();
            open();
        }
    };
}

/**
 * Reads text and the directional selection as a single editor state.
 * @param {HTMLTextAreaElement|HTMLInputElement} input The active host editor.
 * @returns {{text:string,anchor:number,cursor:number}} Offsets in the current text.
 */
function readEditorDraft(input) {
    const backward = input.selectionDirection === 'backward';

    return {
        text: input.value,
        anchor: backward ? input.selectionEnd : input.selectionStart,
        cursor: backward ? input.selectionStart : input.selectionEnd,
    };
}

/**
 * Sends one complete user edit to WC_ENTRYFIELD. The owner can increase
 * the limit and request a retry in EN_OVERFLOW. A DOM length restriction
 * would discard the attempted character or part of a paste too early.
 * @param {HTMLInputElement} input The single-line text editor.
 * @param {object} field Current PM control description.
 */
function bindEntryChanges(input, field) {
    let pending;
    let composing = false;

    /** Save the original selection even when a paste replaces several characters. */
    function remember() {
        if (!composing) {
            pending = readEditorDraft(input);
        }
    }

    /** Submit a completed edit once, excluding temporary IME text. */
    function changed() {
        if (composing || input.readOnly || !input.isConnected) {
            return;
        }

        const before = pending ?? field;
        const after = readEditorDraft(input);

        pending = undefined;

        if (
            before.text === after.text &&
            before.anchor === after.anchor &&
            before.cursor === after.cursor
        ) {
            return;
        }

        if (after.text.length > field.limit && after.text.length >= before.text.length) {
            // Until the owner accepts the change, keep the whole old selection.
            input.value = before.text;

            input.setSelectionRange(
                Math.min(before.anchor, before.cursor),
                Math.max(before.anchor, before.cursor),
                before.cursor < before.anchor ? 'backward' : 'forward',
            );
        }

        send('entryEdit', field.handle, after, before);
    }

    input.addEventListener('beforeinput', remember);
    input.addEventListener('input', changed);
    input.addEventListener('compositionstart', () => {
        remember();

        composing = true;
    });
    input.addEventListener('compositionend', () => {
        composing = false;

        changed();
    });
}

/**
 * Sends the live selection before PM inspects an entry or multiline editor.
 * @param {HTMLTextAreaElement|HTMLInputElement} input Host editor with LF line breaks.
 * @param {object} field Snapshot from the last visible PM page.
 */
function commitEditor(input, field) {
    const { anchor, cursor } = readEditorDraft(input);

    if (
        input.value === field.text &&
        anchor === field.anchor &&
        cursor === field.cursor &&
        (guest?.canvas ?? guest?.browser)?.focus === field.handle
    ) {
        return;
    }

    send('field', field.handle, input.value, anchor, cursor);
}

/**
 * Preserve a pending edit when the PM scrollbar keeps keyboard focus.
 * @returns {object|null} The active editor to refocus after the repaint.
 */
function commitScrollingEditor() {
    const input = document.activeElement;

    if (!(input instanceof HTMLTextAreaElement) || input.dataset.viewTop === undefined) {
        return null;
    }

    const field = guest?.canvas?.fields?.find(
        (item) => item.handle === Number(input.dataset.handle),
    );

    if (field?.viewport && !field.readOnly) {
        const editor = editorTarget(input);

        commitEditor(input, field);

        return editor;
    }

    return null;
}

/**
 * Forwards a live widget's focus to PM after the current browser event.
 * An editor can be restored or removed while its previous owner is repainting.
 * @param {HTMLElement} node The control that just received focus.
 * @param {number} handle The original guest window.
 */
function queueFieldFocus(node, handle) {
    const frameID = guest?.frameID;
    const dialogID = guest?.dialogID;

    /** Let the old editor commit before entering another guest procedure. */
    function deliver() {
        if (
            running &&
            node.isConnected &&
            document.activeElement === node &&
            guest?.frameID === frameID &&
            guest?.dialogID === dialogID &&
            (guest?.canvas ?? guest?.browser)?.focus !== handle
        ) {
            send('focusField', handle);
        }
    }

    queueMicrotask(deliver);
}

// Keep the scrolling state of a connected list across unrelated paints.
const refreshEditor = new WeakMap();

/**
 * Leaves input, selection, composition and clipboard ownership on the
 * accessible browser widget. The PM interior uses the backing resolution
 * of the guest and the surrounding control retains its original frame.
 * @param {HTMLInputElement|HTMLTextAreaElement} input Native editing widget.
 * @param {object} field PM field with the guest's last committed value.
 */
function attachEditorSurface(input, field) {
    const primaryMask = 1; // MouseEvent.buttons bit while dragging with the primary button.
    const tripleClickCount = 3; // Select a whole visual row after a word.
    const surface = document.createElement('div');
    const canvas = document.createElement('canvas');
    const caret = document.createElement('span');
    const movement = {
        ArrowUp: 'up',
        ArrowDown: 'down',
        PageUp: 'pageUp',
        PageDown: 'pageDown',
        Home: 'home',
        End: 'end',
    };

    let composing = false;
    let previous;

    surface.className = 'pmEditorSurface';
    canvas.className = 'pmGlyphs';
    caret.className = 'pmCursor flash';

    surface.setAttribute('aria-hidden', 'true');
    surface.append(canvas, caret);

    /** Removes only the noninteractive surface, leaving native preedit visible. */
    function detach() {
        stopDrag();

        if (surface.isConnected && input.isConnected) {
            pmAction('editor', { action: 'close' });

            showEditorDraft(input.parentNode, surface, true);
        }

        input.classList.remove('pmInput');
        surface.remove();

        previous = undefined;
    }

    /**
     * Draws an updated run or moves the caret on the existing glyph layer.
     * @param {string} action PM navigation, pointer or draft operation.
     * @param {MouseEvent|KeyboardEvent} [event] Originating PM input.
     * @returns {boolean} True while the shared painter owns this field.
     */
    function update(action, event) {
        const focused = document.activeElement === input;

        if (composing || !input.isConnected || !focused) {
            return false;
        }

        const { anchor, cursor } = readEditorDraft(input);

        if (
            action === 'type' &&
            previous?.text === input.value &&
            previous.anchor === anchor &&
            previous.cursor === cursor
        ) {
            return true;
        }

        const rect = input.getBoundingClientRect();
        const pointer = event instanceof MouseEvent;
        const size = field.viewport ?? field;
        const inputWidth = size.width - (field.choices ? comboArrowWidth : 0);
        const state = pmAction('editor', {
            action,
            handle: field.handle,
            //the PM geometry rounds from the same pane origin as the inactive glyphs
            left: Math.round(rect.left),
            top: Math.round(rect.top),
            width: field.width,
            height: field.height,
            viewport: field.viewport,
            limit: field.limit,
            multiline: Boolean(field.multiline),
            text: input.value,
            committed: input.value === field.text,
            anchor,
            cursor,
            extend: Boolean(event?.shiftKey),
            x: pointer ? ((event.clientX - rect.left) * inputWidth) / rect.width : 0,
            y: pointer ? ((event.clientY - rect.top) * size.height) / rect.height : 0,
        });

        if (!state?.scale || (!surface.isConnected && !state.image)) {
            detach();

            return false;
        }

        const sharingChanged = previous?.shareText !== state.shareText;

        previous = {
            text: input.value,
            anchor: state.anchor,
            cursor: state.cursor,
            shareText: state.shareText,
        };

        if (focused && (state.anchor !== anchor || state.cursor !== cursor)) {
            input.setSelectionRange(
                Math.min(state.anchor, state.cursor),
                Math.max(state.anchor, state.cursor),
                state.cursor < state.anchor ? 'backward' : 'forward',
            );
        }

        const { scale } = state;

        if (state.image) {
            paint(canvas, state.image);

            canvas.style.width = canvas.width / scale + 'px';
            canvas.style.height = canvas.height / scale + 'px';

            surface.style.setProperty(
                '--pm-editor-paper',
                '#' + state.paper.toString(16).padStart(6, '0'),
            );
            Object.assign(surface.style, {
                left: textOrigin(field.x, scale, rect.left - field.x) + state.x / scale + 'px',
                top: textOrigin(field.y, scale, rect.top - field.y) + state.y / scale + 'px',
                width: state.width / scale + 'px',
                height: state.height / scale + 'px',
            });

            clipField(surface, field);

            if (!surface.isConnected) {
                input.after(surface);
                input.classList.add('pmInput');

                surface.dataset.editorHandle = String(field.handle);
            }
        }

        if (sharingChanged) {
            showEditorDraft(input.parentNode, surface, state.shareText);
        }

        const [x, y, width, height] = state.caret;

        caret.hidden = !focused || !width || !height;

        Object.assign(caret.style, {
            left: x / scale + 'px',
            top: y / scale + 'px',
            width: width / scale + 'px',
            height: height / scale + 'px',
            backgroundColor: '#' + state.ink.toString(16).padStart(6, '0'),
        });

        return true;
    }

    /** Stops capture on release, loss of focus or dismissal of the dialog. */
    function stopDrag() {
        window.removeEventListener('mousemove', drag, true);
        window.removeEventListener('mouseup', stopDrag, true);
    }

    /**
     * Extends a selection across lines with the original PM anchor.
     * @param {MouseEvent} event Captured pointer movement.
     */
    function drag(event) {
        if (!(event.buttons & primaryMask) || !update('drag', event)) {
            stopDrag();

            return;
        }

        event.preventDefault();
        event.stopPropagation();
    }

    /** Places the insertion point or selects an entire PM word or line. */
    input.addEventListener('mousedown', (event) => {
        if (event.button !== primaryButton || composing) {
            return;
        }

        input.focus({ preventScroll: true });

        const action =
            event.detail >= tripleClickCount
                ? 'line'
                : event.detail === doubleClickCount
                  ? 'word'
                  : 'pointer';

        if (!update(action, event)) {
            return;
        }

        event.preventDefault();

        if (action === 'pointer') {
            window.addEventListener('mousemove', drag, true);
            window.addEventListener('mouseup', stopDrag, true);
        }
    });

    /**
     * Keep horizontal motion on the PM line. A single-line entry gives
     * activation keys to PM. Combo boxes keep their own list navigation.
     */
    input.addEventListener('keydown', (event) => {
        if (event.defaultPrevented || composing || event.isComposing || event.metaKey) {
            return;
        }

        const action = movement[event.key];
        const vertical = action && action !== 'home' && action !== 'end';

        if (
            !field.multiline &&
            !field.inPlace &&
            ((!field.choices && vertical) || event.key === 'Enter' || event.key === 'Escape')
        ) {
            const key = event.code === 'NumpadEnter' ? pmKeypadEnter : pmVirtualKeys[event.key];

            event.preventDefault();
            event.stopPropagation();
            send('entryKey', field.handle, input.value, key, pointerFlags(event));

            return;
        }

        if (
            !action ||
            (!field.multiline && vertical) ||
            event.altKey ||
            event.ctrlKey ||
            !update(action, event)
        ) {
            return;
        }

        event.preventDefault();
        event.stopPropagation();
    });

    input.addEventListener('compositionstart', () => {
        composing = true;

        detach();
    });

    input.addEventListener('compositionend', () => {
        composing = false;

        update('focus');
    });

    /** Keep a focused but unchanged field visible to the guest's owner. */
    input.addEventListener('focus', () => {
        update('focus');
        queueFieldFocus(input, field.handle);
    });
    input.addEventListener('blur', detach);
    input.addEventListener('input', () => update('type'));
    input.addEventListener('selectionchange', () => update('type'));
    input.addEventListener('select', () => update('type'));
    input.addEventListener('keyup', () => update('type'));
}

/**
 * Applies the same logical bounds and partial clipping to every editor.
 * @param {HTMLInputElement|HTMLTextAreaElement} input Live PM field.
 * @param {object} field PM field data, including an optional MLE viewport.
 */
function positionEditor(input, field) {
    const size = field.viewport ?? field;
    const width = Math.max(1, size.width - (field.choices ? comboArrowWidth : 0));

    Object.assign(input.style, {
        left: field.x + 'px',
        top: field.y + 'px',
        width: width + 'px',
        height: size.height + 'px',
    });

    clipField(input, field);
}

// The guest supplies geometry, values, limits and list entries. The host
// supplies the editing surface only while the underlying control is active.
/**
 * Overlays an entry field that honors the guest's current read-only state.
 * The drop-down arrow retains its own hit target for editable combos.
 *
 * @param {HTMLElement} parent The guest client surface.
 * @param {object} field The current PM field snapshot.
 * @param {HTMLElement|null} before Next retained PM field or null at the end.
 * @returns {HTMLInputElement|HTMLTextAreaElement} The live editor.
 */
function addFieldEditor(parent, field, before) {
    const input = document.createElement(field.multiline ? 'textarea' : 'input');
    const size = field.viewport ?? field;
    const multiline = field.multiline && !field.inPlace;

    input.className = 'pmField';
    input.dataset.handle = field.handle;
    input.dataset.selectSerial = field.selectSerial ?? '';
    input.defaultValue = field.text;

    if (field.multiline || field.inPlace || field.choices) {
        input.maxLength = field.limit;
    } else {
        bindEntryChanges(input, field);
    }

    input.readOnly = Boolean(field.readOnly);
    input.autocomplete = 'off';
    input.spellcheck = false;

    /** Restores the PM selection direction in host characters with one LF per line break. */
    function selectGuestText() {
        input.setSelectionRange(
            Math.min(field.anchor, field.cursor),
            Math.max(field.anchor, field.cursor),
            field.cursor < field.anchor ? 'backward' : 'forward',
        );
    }

    positionEditor(input, field);

    /**
     * Handles combo expansion and multiline editing. A single-line entry
     * forwards Return, keypad Enter and Escape through its PM subclass.
     * @param {KeyboardEvent} event Key pressed in the active entry field.
     */
    input.onkeydown = (event) => {
        if (event.isComposing) {
            event.stopPropagation();

            return;
        }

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

        if (!multiline) {
            return;
        }

        if (event.key === 'Enter' && !event.ctrlKey) {
            event.stopPropagation();

            return;
        }

        if (event.key === 'Escape') {
            input.value = field.text;

            selectGuestText();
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
        if (!input.isConnected || input.readOnly) {
            return;
        }

        const next = editorTarget(event.relatedTarget);

        if (multiline || input.value !== input.defaultValue) {
            commitEditor(input, field);
        }

        if (next && !event.relatedTarget.isConnected) {
            restoreEditor(next, true);
        }
    };

    parent.insertBefore(input, before);

    attachEditorSurface(input, field);

    if (!field.inPlace) {
        selectGuestText();
    }

    if (multiline) {
        input.dataset.selection = field.anchor + ',' + field.cursor;
        input.wrap = field.wrap ? 'soft' : 'off';
        input.style.whiteSpace = field.wrap ? 'pre-wrap' : 'pre';

        if (field.viewport) {
            input.style.overflow = 'hidden';
            input.style.lineHeight = size.rowHeight + 'px';
            input.dataset.viewTop = size.top;
            input.dataset.viewLeft = size.left;
            input.scrollTop = size.top;
            input.scrollLeft = size.left;
        }
    }

    if (field.inPlace) {
        input.focus({ preventScroll: true });
        input.setSelectionRange(input.value.length, input.value.length);
    }

    return input;
}

/**
 * Routes visible list rows by PM cell geometry, including a last page with
 * fewer rows than fit in the host widget. The native select retains its
 * accessibility state and text search. PM handles selection and navigation.
 * @param {HTMLSelectElement} node Permanent list box or CBS_SIMPLE child.
 * @param {object} field Rows and cursor position from the visible PM client.
 */
function bindList(node, field) {
    const noVirtualKey = 0;
    const noModifiers = 0; // Direct selection without KC_* flags.
    const noRow = -1; // Keyboard actions use the PM list cursor.

    if (field.selectedRows) {
        node.multiple = true;
        node.selectedIndex = noRow;

        for (const row of field.selectedRows) {
            node.options[row].selected = true;
        }

        if (field.cursorRow >= 0) {
            node.options[field.cursorRow].dataset.cursor = 'true';
        }
    } else {
        node.selectedIndex = field.selected;
    }

    /**
     * A guest callback can replace the widget or move focus to another control.
     * @param {number} row The hit row or noRow for a keyboard gesture.
     * @param {number} key PM virtual key or noVirtualKey for a single press.
     * @param {number} flags PM modifier mask.
     */
    function selectRow(row, key, flags) {
        const saved = editorTarget(node);

        send('listRow', field.handle, row, key, flags);

        if ((guest?.canvas ?? guest?.browser)?.focus === field.handle) {
            restoreEditor(saved, true);
        }
    }

    /** Resolve the primary press before the browser starts its own selection. */
    node.onmousedown = (event) => {
        if (event.button !== primaryButton || node.disabled) {
            return;
        }

        event.preventDefault();
        event.stopPropagation();

        const box = node.getBoundingClientRect();
        const y = ((event.clientY - box.top) * field.rows.height) / box.height;
        const row = field.listTop + Math.floor(y / field.rowHeight);

        if (y < 0 || y >= field.rows.height || row >= node.options.length) {
            return;
        }

        // Moving focus first lets the previous entry commit its draft.
        node.focus({ preventScroll: true });

        if (node.isConnected) {
            const key = event.detail === doubleClickCount ? pmKeypadEnter : noVirtualKey;

            selectRow(row, key, pointerFlags(event));
        }
    };

    /** Leave dialog traversal and shortcuts to the enclosing PM window. */
    node.onkeydown = (event) => {
        if (
            event.isComposing ||
            ![' ', 'ArrowUp', 'ArrowDown', 'PageUp', 'PageDown', 'Home', 'End', 'Enter'].includes(
                event.key,
            )
        ) {
            return;
        }

        const key = event.code === 'NumpadEnter' ? pmKeypadEnter : pmVirtualKeys[event.key];

        event.preventDefault();
        event.stopPropagation();
        selectRow(noRow, key, pointerFlags(event));
    };

    /** A keyboard text match or assistive action can choose a row directly. */
    node.onchange = () => {
        if (node.selectedIndex >= 0) {
            selectRow(node.selectedIndex, noVirtualKey, noModifiers);
        }
    };
}

/**
 * Returns a shared CSS path for painting and pointer targeting in PM pels.
 * Omitted bounds show the entire control. Empty bounds keep its capture
 * target alive while opposite insets meet at the center of the face.
 * @param {number[][]} [clips] Disjoint left, top, right and bottom edges.
 * @param {number} [x] Offset of the element within the clipping space.
 * @param {number} [y] Vertical offset in the same space.
 * @returns {string} CSS clip path, or an empty string to remove it.
 */
function controlClip(clips, x = 0, y = 0) {
    if (!clips) {
        return '';
    }

    if (!clips.length) {
        return 'inset(50%)';
    }

    const regions = clips.map(
        ([left, top, right, bottom]) =>
            `M${left - x} ${top - y}H${right - x}V${bottom - y}H${left - x}Z`,
    );

    return `path('${regions.join(' ')}')`;
}

/**
 * Applies the exposed PM rectangles to both drawing and pointer targeting.
 * Entries, glyph overlays and list bars have different origins within one
 * field. The original width still determines wrapping and caret movement.
 * @param {HTMLElement} node Positioned element in the client coordinate space.
 * @param {object} field PM control with optional visible client rectangles.
 */
function clipField(node, field) {
    const x = parseFloat(node.style.left);
    const y = parseFloat(node.style.top);

    node.style.clipPath = controlClip(field.clips, x, y);
}

/**
 * Places editable controls at guest-provided bounds.
 *
 * @param {HTMLElement} parent The guest client surface.
 * @param {object[]} fields The visible controls on the current page.
 * @param {Map<string, HTMLElement>} [anchors] First connected widget of each unchanged field.
 */
function fieldLayer(parent, fields, anchors = new Map()) {
    const retained = anchors.values();

    let before = retained.next().value ?? null;

    for (const f of fields || []) {
        if (anchors.has(String(f.handle))) {
            if (f.list) {
                refreshEditor.get(anchors.get(String(f.handle)))?.();
            }

            before = retained.next().value ?? null;

            continue;
        }

        if (!f.choices) {
            addFieldEditor(parent, f, before);

            continue;
        }

        const node = document.createElement('select');

        node.className = 'pmField';
        node.dataset.handle = f.handle;

        node.addEventListener('focus', () => queueFieldFocus(node, f.handle));

        const area = f.list ? f.rows : f;

        Object.assign(node.style, {
            left: area.x + 'px',
            top: area.y + 'px',
            width: area.width + 'px',
            height: area.height + 'px',
        });

        clipField(node, f);
        node.style.setProperty('--pm-list-row', f.rowHeight + 'px');

        if (f.list) {
            node.classList.add('pmListInterior');

            node.size = Math.max(minListRows, Math.floor(area.height / f.rowHeight));
            node.disabled = f.disabled;
        }

        for (const choice of f.choices) {
            node.add(new Option(choice, choice));
        }

        if (f.list) {
            bindList(node, f);
        } else {
            node.selectedIndex = f.selected;

            /** A combo confirms its selection after the temporary list closes. */
            node.onchange = () => {
                if (!node.size) {
                    send('field', f.handle, node.value, node.selectedIndex);
                }
            };

            bindCombo(node, f);
        }

        parent.insertBefore(node, before);

        if (f.list) {
            /** Waits for the file pane to attach the list before measuring its rows. */
            function attachListBar() {
                if (node.isConnected) {
                    choiceScroll(node, f);
                }
            }

            queueMicrotask(attachListBar);
        }

        if (f.editable) {
            addFieldEditor(parent, f, before);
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

/**
 * Reconciles the tree, document pane and status line with the guest view.
 * @param {Set<string>|false} [keepFields] Editors retained during a repaint.
 */
function renderFileBrowser(keepFields = false) {
    const pane = el('filePane'),
        status = el('fileStatus');
    const view = guest.browser;

    updateImageCursor();

    if (!view) {
        return renderPopup(null);
    }

    status.replaceChildren(marksLayer(status, view.statusMarks));
    textLayer(status, view.statusText);

    const display = document.createDocumentFragment();

    display.append(controlLayer(pane, view));

    iconLayer(display, view.icons);
    textLayer(display, view.runs, undefined, pane);

    paintInversions(display, view);
    appendScrollbars(display, view);

    replaceClientDrawing(pane, display, keepFields, view.fields);

    renderTip(pane, view.tip);
    renderPopup(view.popup, view);
}

// Only the browser file chooser can provide a folder. Paths presented to
// the guest are relative to that root and never refer back to a host API.
/**
 * Offers available virtual drive letters for a folder snapshot.
 */
function drivePicker() {
    const { letters } = guest;
    const dialog = el('drives');
    const free = [...'DEFGHIJKLMNOPQRSTUVWXYZ'].filter((l) => !letters.includes(l));

    el('roots').textContent = [...letters].map((letter) => letter + ':\\').join('  ');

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
    module.exports = { folderEntries };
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

        if (!guest?.letters || instance !== session) {
            return;
        }

        const result = pmAction('mount', letter, rows);

        if (typeof result === 'string') {
            return message('PM Anywhere', result);
        }

        send('snapshot');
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
            restoreEditor(held.editor, true);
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

        const view = guest?.canvas ?? guest?.browser;

        if ((!view?.scrollWidth && !view?.scrollControls) || guest.busy || menu) {
            return;
        }

        const bounds = pane.getBoundingClientRect();
        const x = Math.floor(event.clientX - bounds.left);
        const y = Math.floor(event.clientY - bounds.top);
        const child = view.scrollControls?.find(
            (box) => x >= box.x && y >= box.y && x < box.x + box.width && y < box.y + box.height,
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

        held = { id: event.pointerId, session, x, y, editor: commitScrollingEditor() };
        suppressClick = true;

        send('beginDrag', x, y, pointerFlags(event));

        if (held) {
            restoreEditor(held.editor, true);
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

            if (event.type !== 'blur') {
                restoreEditor(active.editor, true);
            }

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
        if (pane.querySelector('select.pmChoices') || bar.querySelector('select.pmChoices')) {
            return false;
        }

        return (
            !(guest?.canvas ?? guest?.browser)?.popup &&
            (!!guest?.browser || guest?.canvas?.imageCursor !== undefined)
        );
    }

    /**
     * Coalesces changes within a surface and retains actual departure coordinates.
     * @param {number} x Logical position from the left.
     * @param {number} y Logical position from the top.
     * @param {string} phase Physical move or leave.
     */
    function queueMove(x, y, phase = 'move') {
        const key = [session, x, y, phase].join('/');

        if (key === lastPoint) {
            return;
        }

        lastPoint = key;
        point = [x, y, phase];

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

        if (event.currentTarget === bar) {
            const strip = bar.getBoundingClientRect();

            return [
                Math.round(event.clientX - strip.left),
                Math.round(event.clientY - strip.bottom),
            ];
        }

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
     * @param {PointerEvent} event Position at departure from the surface.
     */
    function leaveClient(event) {
        if (tracksClientMotion() && !press?.moving) {
            queueMove(...position(event), 'leave');
        }
    }

    /**
     * Checks whether the active guest surface can handle a captured drag.
     */
    function acceptsDrag(event) {
        return (
            (event.currentTarget === bar && guest?.strip) ||
            guest?.browser ||
            (event.currentTarget === pane &&
                guest?.canvas &&
                !guest.canvas.dialog &&
                !guest.canvas.textInput)
        );
    }

    /**
     * Delivers presses immediately to frame controls. PM decides whether
     * a caption captures the pointer or its parent opens a popup on press.
     */
    function begin(event) {
        clickPoint = undefined;
        canceled = false;

        if (
            !acceptsDrag(event) ||
            event.button !== primaryButton ||
            overClientButton(event) ||
            (event.pointerType === 'touch' && event.currentTarget === pane) ||
            event.target.closest('input,select,textarea,.pmToolbarButton') ||
            (guest.canvas ?? guest.browser)?.popup
        ) {
            return;
        }

        const [x, y] = position(event);

        cancelAnimationFrame(moveFrame);

        moveFrame = 0;
        lastPoint = '';

        const immediate = event.currentTarget === bar;

        if (immediate || event.target === pane) {
            event.currentTarget.setPointerCapture(event.pointerId);
        }

        press = {
            id: event.pointerId,
            x,
            y,
            flags: pointerFlags(event),
            moving: immediate,
            host: event.currentTarget,
            session,
            end: [x, y],
        };

        if (immediate) {
            const button = controlButton(guest.strip, x, y + guest.toolbarHeight);

            if (button) {
                prepareControlPress(event, button);
            }

            event.preventDefault();
            send('beginDrag', x, y, press.flags);
        }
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
        //painted buttons and dialogs start their own capture in pressClientButton
        if (
            !press &&
            event.type === 'pointerup' &&
            event.button === primaryButton &&
            event.target === pane &&
            pane.hasPointerCapture(event.pointerId)
        ) {
            clickPoint = clientPoint(event);
        }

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
        if (guest?.strip && !event.buttons) {
            queueMove(...position(event));
        }
    });
    bar.addEventListener('pointerleave', (event) => {
        if (guest?.strip && !press?.moving) {
            queueMove(...position(event), 'leave');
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

        const [x, y] = e.detail && clickPoint ? clickPoint : clientPoint(e);

        clickPoint = undefined;

        const action = guest?.canvas && e.detail === doubleClickCount ? 'doubleClick' : 'click';

        send(action, x, y, pointerFlags(e));
    }

    bar.oncontextmenu = (event) => {
        if (guest?.strip && !event.defaultPrevented) {
            fileContext(event);
        }
    };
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
            (guest?.canvas ?? guest?.browser)?.popup &&
            !event.target.closest('#pmPopup,.pmAncestor')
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
            // A client with no child scrollbars omits the array. Always send a boolean axis.
            const bars = (guest?.canvas ?? guest?.browser)?.scrollControls ?? [];
            const horizontal =
                bars.some((bar) => bar.width > bar.height) &&
                Math.abs(e.deltaX) > Math.abs(e.deltaY);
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
                    const editor = commitScrollingEditor();

                    send('scroll', delta > 0, false, horizontal);
                    restoreEditor(editor, true);
                }
            });
        },
        { passive: false },
    );
}
