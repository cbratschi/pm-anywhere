'use strict';

// Duration in milliseconds before a stationary contact requests WM_CONTEXTMENU.
const contextHoldMS = 520;

// One PM scroll command per line of finger travel in CSS pixels.
// Limit work per event when a busy guest resumes after a long movement.
const swipeLineHeight = 16;
const maxSwipeLines = 3;

// Native controls keep their browser interactions. File labels are drawn by PM.
const touchField = 'input,select,textarea,button:not(.pmText)';

/**
 * Translates single-finger input into PM mouse and scroll operations. A plain
 * tap remains a regular click so guest controls keep their original behavior.
 * @param {PMKeyboard} keyboard Text input for the active guest window.
 */
function bindTouchClient(keyboard) {
    const pane = el('filePane');
    const status = el('fileStatus');

    let press;
    let suppressClick = false;

    /**
     * Converts a contact to a point relative to the visible guest area.
     * @param {PointerEvent} event Contact on the toolbar, client or status line.
     * @returns {{x:number,y:number}} Client coordinates in logical pixels.
     */
    function point(event) {
        const bounds = pane.getBoundingClientRect();

        return {
            x: Math.floor(event.clientX - bounds.left),
            y: Math.floor(event.clientY - bounds.top),
        };
    }

    /** Asks the guest for its own menu while the original contact is held. */
    function context() {
        if (!press || press.mode || press.session !== session || menu) {
            return;
        }

        press.mode = 'context';
        suppressClick = true;

        send('context', press.x, press.y);
    }

    /**
     * Records a candidate tap without interfering with host text fields.
     * @param {PointerEvent} event First contact on the guest.
     */
    function start(event) {
        if (
            event.pointerType !== 'touch' ||
            !event.isPrimary ||
            !guest ||
            menu ||
            (guest.canvas ?? guest.browser)?.popup ||
            event.target.closest(touchField) ||
            (!guest.browser &&
                (event.currentTarget !== pane || !guest.canvas || guest.canvas.dialog))
        ) {
            return;
        }

        const { x, y } = point(event);
        const canvas = guest.canvas;

        press = {
            id: event.pointerId,
            session,
            host: event.currentTarget,
            x,
            y,
            lastY: y,
            flags: pointerFlags(event),
            canScroll: event.currentTarget === pane && (guest.browser || canvas?.scrollWidth),
            canDrag: event.currentTarget !== status && !canvas?.textInput,
            edit: canvas?.textInput,
        };

        if (press.host !== status || guest.browser) {
            press.timer = setTimeout(context, contextHoldMS);
        }
    }

    /**
     * Locks the gesture to one operation until release. A scrollbar thumb
     * takes precedence over swiping the document beneath it.
     * @param {PointerEvent} event Movement of the active touch pointer.
     */
    function move(event) {
        if (
            !press ||
            event.pointerId !== press.id ||
            press.session !== session ||
            press.mode === 'context'
        ) {
            return;
        }

        const { x, y } = point(event);

        if (!press.mode) {
            const dx = Math.abs(x - press.x);
            const dy = Math.abs(y - press.y);

            if (Math.max(dx, dy) < tapSlop) {
                return;
            }

            clearTimeout(press.timer);

            suppressClick = true;

            if (press.canScroll && dy > dx) {
                press.mode = 'scroll';
            } else if (press.canDrag) {
                press.mode = 'drag';

                send('beginDrag', press.x, press.y, press.flags);
            } else {
                press.mode = 'ignore';
            }
        }

        if (press.mode === 'drag') {
            press.end = { x, y };

            send('drag', x, y, false);
        } else if (press.mode === 'scroll') {
            const delta = press.lastY - y;
            const lines = Math.min(maxSwipeLines, Math.floor(Math.abs(delta) / swipeLineHeight));

            for (let line = 0; line < lines; line++) {
                send('scroll', delta > 0, false);
            }

            press.lastY -= Math.trunc(delta / swipeLineHeight) * swipeLineHeight;
        }
    }

    /**
     * Ends guest capture at the last valid position even on cancellation.
     * @param {Event} event Pointer release, cancellation or lost window focus.
     */
    function finish(event) {
        if (!press || (event.type !== 'blur' && event.pointerId !== press.id)) {
            return;
        }

        const active = press;

        press = undefined;

        clearTimeout(active.timer);

        if (active.session !== session) {
            return;
        }

        const released = event.type === 'pointerup';

        if (active.mode === 'drag') {
            const end = released ? point(event) : active.end;

            send('drag', end.x, end.y, true);
        } else if (!active.mode && active.edit && released) {
            //let the original tap place the caret before covering the surface
            requestAnimationFrame(() => {
                if (session === active.session && guest?.canvas?.textInput) {
                    keyboard.toggle(true);
                }
            });
        }
    }

    /**
     * Resets click suppression or cancels a hold on a second finger.
     * @param {PointerEvent} event Initial contact anywhere in this window.
     */
    function prepareContact(event) {
        if (event.isPrimary) {
            suppressClick = false;
        } else if (event.pointerType === 'touch' && press) {
            clearTimeout(press.timer);
        }
    }

    /**
     * Discards the synthetic click following a swipe or long press.
     * @param {MouseEvent} event Browser click observed before guest handling.
     */
    function skipGestureClick(event) {
        if (
            suppressClick &&
            event.detail &&
            (!event.pointerType || event.pointerType === 'touch')
        ) {
            suppressClick = false;

            event.stopImmediatePropagation();
            event.preventDefault();
        }
    }

    /**
     * Keeps the browser's long-press menu off the guest drawing surface.
     * @param {MouseEvent} event Native request for a context menu.
     */
    function blockContext(event) {
        if ((press || event.pointerType === 'touch') && !event.target.closest(touchField)) {
            event.preventDefault();
            event.stopImmediatePropagation();
        }
    }

    document.addEventListener('pointerdown', prepareContact, true);
    document.addEventListener('click', skipGestureClick, true);

    for (const surface of [pane, el('toolbar'), status]) {
        surface.addEventListener('pointerdown', start);
        surface.addEventListener('pointermove', move);
        surface.addEventListener('pointerup', finish);
        surface.addEventListener('pointercancel', finish);
        surface.addEventListener('lostpointercapture', finish);
        surface.addEventListener('contextmenu', blockContext, true);
    }

    window.addEventListener('blur', finish);
}
