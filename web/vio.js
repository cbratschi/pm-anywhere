'use strict';

// Text mode geometry is shared by rendering, hit testing and window fitting.
const vioColumns = 80;
const vioRows = 25;
const vioRowPercent = 100 / vioRows;

// The terminal accepts three mouse buttons and KBDINFO shift state bits.
// Bound queued input while the original compiler is busy.
const vioButtons = 7;
const vioShift = 1;
const vioCtrl = 4;
const vioAlt = 8;
const vioQueueLimit = 128;

/**
 * Allocates one opaque background pixel per VIO cell. A single scaled surface
 * avoids seams between separately rounded text spans at fractional zoom.
 * @returns {HTMLCanvasElement} The shared backdrop for one terminal.
 */
function vioBackdrop() {
    const canvas = document.createElement('canvas');

    canvas.width = vioColumns;
    canvas.height = vioRows;

    canvas.setAttribute('aria-hidden', 'true');
    Object.assign(canvas.style, {
        position: 'absolute',
        inset: '0',
        width: '100%',
        height: '100%',
        imageRendering: 'pixelated',
        pointerEvents: 'none',
    });

    return canvas;
}

// Draw VP2's VIO color runs identically on the desktop and in the playground.
/**
 * Positions colored text runs on an 80 by 25 character grid.
 * @param {HTMLElement} screen Terminal surface.
 * @param {Array<[string,string,string]>} runs Text, foreground and background in screen order.
 */
function paintVIO(screen, runs) {
    const backdrop = screen.querySelector('canvas') || vioBackdrop();
    const colors = backdrop.getContext('2d', { alpha: false });
    const fragment = document.createDocumentFragment();

    //position each run on the VGA grid even if a box glyph uses a fallback font
    let column = 0;
    let row = 0;

    for (const [value, fore, back] of runs) {
        const span = document.createElement('span');
        const newline = value.endsWith('\n');
        const length = value.length - Number(newline);

        colors.fillStyle = back;

        colors.fillRect(column, row, length, 1);

        span.textContent = value;
        span.style.color = fore;
        span.style.position = 'absolute';
        span.style.left = (column * 100) / vioColumns + '%';
        span.style.top = row * vioRowPercent + '%';
        span.style.width = (length * 100) / vioColumns + '%';
        span.style.height = vioRowPercent + '%';
        span.style.overflow = 'hidden';

        fragment.append(span);

        column += length;

        if (newline) {
            column = 0;

            row++;
        }
    }

    screen.replaceChildren(backdrop, fragment);
}

// Preserve host shortcuts and composition while passing OS/2 shift flags to VP2.
/**
 * Converts a browser key event to terminal input.
 */
function vioKey(event) {
    if (
        event.metaKey ||
        event.isComposing ||
        ['Shift', 'Control', 'Alt', 'AltGraph'].includes(event.key)
    ) {
        return;
    }

    event.preventDefault();
    event.stopPropagation();

    const mods =
        (event.shiftKey ? vioShift : 0) |
        (event.ctrlKey ? vioCtrl : 0) |
        (event.altKey ? vioAlt : 0);

    return { op: 'key', key: event.key, mods };
}

// Translate the visible 80 by 25 grid into OS/2 mouse cells, including
// releases outside the screen and movement while a button is held.
/**
 * Maps pointer events to the guest's character grid.
 * @param {HTMLElement} screen Terminal surface.
 * @param {Function} submit Consumer for guest mouse input.
 */
function bindVIOMouse(screen, submit) {
    let active, previous;

    /**
     * Sends a mouse position and button mask in terminal cell coordinates.
     */
    function sendCell(event, buttons) {
        const bounds = screen.getBoundingClientRect();
        const x = Math.max(
            0,
            Math.min(
                vioColumns - 1,
                Math.floor(((event.clientX - bounds.left) * vioColumns) / bounds.width),
            ),
        );
        const y = Math.max(
            0,
            Math.min(
                vioRows - 1,
                Math.floor(((event.clientY - bounds.top) * vioRows) / bounds.height),
            ),
        );

        if (previous?.x === x && previous.y === y && previous.buttons === buttons) {
            return;
        }

        previous = { op: 'mouse', x, y, buttons };

        submit(previous);
    }

    screen.oncontextmenu = (event) => event.preventDefault();
    screen.onpointerdown = (event) => {
        if (!event.isPrimary || !(event.buttons & vioButtons)) {
            return;
        }

        event.preventDefault();
        screen.focus({ preventScroll: true });
        screen.setPointerCapture(event.pointerId);

        active = event.pointerId;

        sendCell(event, event.buttons & vioButtons);
    };
    screen.onpointermove = (event) => {
        if (active === event.pointerId) {
            sendCell(event, event.buttons & vioButtons);
        }
    };
    screen.onpointerup =
        screen.onpointercancel =
        screen.onlostpointercapture =
            (event) => {
                if (active === event.pointerId) {
                    active = undefined;

                    sendCell(event, 0);
                }
            };
}

/**
 * Attaches a PM scrollbar to a windowed VIO console. The IDE uses paintVIO
 * directly and retains ownership of all its rows and pointer events.
 * @param {HTMLElement} screen Visible terminal cells.
 * @param {HTMLCanvasElement} bar Separate, fixed-width scrollbar surface.
 * @param {Function} send Synchronous action on this private guest.
 * @returns {{refresh: Function, close: Function}} View and cleanup callbacks.
 */
function bindVIOHistory(screen, bar, send) {
    const events = new AbortController();
    const options = { signal: events.signal };
    const primaryButton = 0;
    const noRepeat = 0; // A zero PM delay disarms automatic repeat.
    const minLinePixels = 1; // Prevent division by zero during a resize.
    const gestureGap = 160; // Milliseconds between trackpad gestures, as on Tk.
    const context = bar.getContext('2d');

    let repeat;
    let active;
    let previous;
    let direction;
    let remainder = 0;

    /**
     * Updates the raster and visible text without injecting guest input.
     * @param {string} action PM scrollbar action.
     * @param {number} x Horizontal hit position or signed wheel rows.
     * @param {number} y Vertical hit position in logical pels.
     */
    function update(action, x = 0, y = 0) {
        const height = bar.clientHeight;

        if (!height) {
            return;
        }

        const view = send(height, action, x, y);

        if (typeof view === 'string') {
            throw new Error(view);
        }

        if (view.bar) {
            const { data, width, height } = view.bar;

            if (bar.width !== width || bar.height !== height) {
                bar.width = width;
                bar.height = height;
            }

            context.putImageData(new ImageData(data, width, height), 0, 0);
        }

        if (action !== 'paint') {
            paintVIO(screen, view.runs);
        }

        if (active !== undefined && view.delay > noRepeat && repeat === undefined) {
            repeat = setTimeout(repeatScroll, view.delay);
        }
    }

    /** Advances a held arrow or track with the PM repeat delay. */
    function repeatScroll() {
        repeat = undefined;

        update('repeat');
    }

    /**
     * Accumulates pixel deltas by the actual line height. A direction change
     * or a new gesture advances one row even on a fine trackpad.
     * @param {WheelEvent} event Host wheel or trackpad input.
     */
    function wheel(event) {
        if (!event.deltaY || event.ctrlKey) {
            return;
        }

        event.preventDefault();
        event.stopPropagation();

        const sign = Math.sign(event.deltaY);
        const distance = Math.abs(event.deltaY);

        let rows;

        if (event.deltaMode === WheelEvent.DOM_DELTA_PIXEL) {
            const line = Math.max(minLinePixels, screen.clientHeight / vioRows);
            const first = direction !== sign || event.timeStamp - previous > gestureGap;

            direction = sign;
            previous = event.timeStamp;
            remainder = (first ? 0 : remainder) + distance;
            rows = Math.max(Number(first), Math.floor(remainder / line));
            remainder %= line;
        } else {
            rows =
                Math.ceil(distance) * (event.deltaMode === WheelEvent.DOM_DELTA_PAGE ? vioRows : 1);
        }

        if (rows) {
            update('wheel', sign * rows);
        }
    }

    /**
     * Tracks drags outside the shaft until release or capture loss.
     * @param {PointerEvent} event Position relative to the browser viewport.
     */
    function pointer(event) {
        let action;

        if (event.type === 'pointerdown') {
            if (event.button !== primaryButton || active !== undefined) {
                return;
            }

            event.preventDefault();
            bar.setPointerCapture(event.pointerId);

            active = event.pointerId;
            action = 'press';
        } else if (active !== event.pointerId) {
            return;
        } else if (event.type === 'pointermove') {
            action = 'drag';
        } else {
            clearTimeout(repeat);

            repeat = undefined;
            active = undefined;
            action = 'release';
        }

        const bounds = bar.getBoundingClientRect();

        update(
            action,
            Math.floor(event.clientX - bounds.left),
            Math.floor(event.clientY - bounds.top),
        );
    }

    /** Repaints the thumb after a new screen or a change of size. */
    function refresh() {
        update('paint');
    }

    /** Ends repeat and detaches all listeners when the session exits. */
    function close() {
        clearTimeout(repeat);
        observer.disconnect();
        events.abort();
    }

    const observer = new ResizeObserver(refresh);

    observer.observe(bar);

    for (const target of [screen, bar]) {
        target.addEventListener('wheel', wheel, { ...options, passive: false });
    }

    for (const name of [
        'pointerdown',
        'pointermove',
        'pointerup',
        'pointercancel',
        'lostpointercapture',
    ]) {
        bar.addEventListener(name, pointer, options);
    }

    return { refresh, close };
}
