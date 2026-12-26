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

// Draw VP2's VIO color runs identically on the desktop and in the playground.
/**
 * Positions colored text runs on an 80 by 25 character grid.
 * @param {HTMLElement} screen Terminal surface.
 * @param {Array<[string,string,string]>} runs Text, foreground and background in screen order.
 */
function paintVIO(screen, runs) {
    const fragment = document.createDocumentFragment();

    //position each run on the VGA grid even if a box glyph uses a fallback font
    let column = 0;
    let row = 0;

    for (const [value, fore, back] of runs) {
        const span = document.createElement('span');
        const newline = value.endsWith('\n');
        const length = value.length - Number(newline);

        span.textContent = value;
        span.style.color = fore;
        span.style.backgroundColor = back;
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

    screen.replaceChildren(fragment);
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
