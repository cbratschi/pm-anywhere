'use strict';

// A tap can drift a few CSS pixels before the browser reports a drag.
const tapSlop = 7;

// The same commands drive the selector row and its pressed state.
const keyboardLayouts = ['letters', 'numbers', 'symbols', 'functions'];
const keyboardModifiers = ['Shift', 'Control', 'Alt'];

/**
 * Supplies ordinary key events to a PM client or VIO terminal on touch devices.
 * It sits outside the guest display, so resizing or hiding it never changes
 * the guest's screen dimensions or inserts controls in the program.
 */
class PMKeyboard {
    /**
     * Installs a hidden keyboard in the current window or modal dialog.
     * @param {HTMLElement} host Overlay container in the active document.
     * @param {HTMLElement} target Guest surface receiving key events.
     */
    constructor(host, target) {
        this.target = target;
        this.panel = document.createElement('div');
        this.panel.className = 'pmKeyboard';
        this.panel.hidden = true;

        this.panel.setAttribute('role', 'group');

        //keep guest menus open and preserve the insertion point
        this.panel.onpointerdown = (event) => event.stopPropagation();
        this.panel.onmousedown = (event) => event.preventDefault();
        this.panel.onclick = this.activate.bind(this);

        host.append(this.panel);

        this.modifiers = new Set();
        this.page = 'letters';
    }

    /**
     * Activates the key under a tap, ignoring gaps between the buttons.
     * @param {MouseEvent} event Click on the keyboard panel.
     */
    activate(event) {
        const key = event.target.closest('button')?.dataset.pmKey;

        if (key) {
            this.press(key);
        }
    }

    /** Returns whether this window is showing its keyboard. */
    get visible() {
        return !this.panel.hidden;
    }

    /**
     * Opens or dismisses the keyboard and clears one-shot modifiers on close.
     * @param {boolean} [show] New visibility, toggled by default.
     */
    toggle(show = !this.visible) {
        if (this.visible === show) {
            return;
        }

        this.panel.hidden = !show;

        if (show) {
            this.render();
        } else {
            this.modifiers.clear();

            this.page = 'letters';
        }
    }

    /**
     * Reveals the keyboard on a short touch ending at its original cell.
     * VP retains the full mouse sequence, including drags and cancellation.
     */
    bindTerminal() {
        const keyboard = this;

        let tap;

        /** Records a single touch that could open the keyboard. */
        function startTap(event) {
            tap = event.isPrimary && event.pointerType === 'touch' ? event : undefined;
        }

        /** Leaves a drag to the guest as soon as it moves beyond tap tolerance. */
        function checkTap(event) {
            if (
                tap &&
                Math.hypot(event.clientX - tap.clientX, event.clientY - tap.clientY) >= tapSlop
            ) {
                tap = undefined;
            }
        }

        /** Opens the keyboard only for the finger that started the tap. */
        function finishTap(event) {
            if (tap?.pointerId === event.pointerId) {
                keyboard.toggle(true);
            }

            tap = undefined;
        }

        this.target.addEventListener('pointerdown', startTap);
        this.target.addEventListener('pointermove', checkTap);
        this.target.addEventListener('pointercancel', () => {
            tap = undefined;
        });
        this.target.addEventListener('pointerup', finishTap);
    }

    /**
     * Handles layout changes and forwards printable, editing and function keys.
     * @param {string} key DOM key name, literal character or local command.
     */
    press(key) {
        if (key === 'close') {
            this.toggle(false);

            return;
        }

        if (key === 'move') {
            this.panel.classList.toggle('atTop');

            this.render();

            return;
        }

        if (keyboardLayouts.includes(key)) {
            this.page = key;

            this.render();

            return;
        }

        if (keyboardModifiers.includes(key)) {
            if (this.modifiers.has(key)) {
                this.modifiers.delete(key);
            } else {
                this.modifiers.add(key);
            }

            this.render();

            return;
        }

        const event = new KeyboardEvent('keydown', {
            key,
            bubbles: true,
            cancelable: true,
            shiftKey: this.modifiers.has('Shift'),
            ctrlKey: this.modifiers.has('Control'),
            altKey: this.modifiers.has('Alt'),
        });

        if (this.modifiers.size) {
            this.modifiers.clear();
            this.render();
        }

        this.target.dispatchEvent(event);
    }

    /** Rebuilds the selected layout in the active session language. */
    render() {
        if (!this.visible) {
            return;
        }

        const de = document.documentElement.lang === 'de';
        const swiss = /-CH\b/i.test(navigator.language);
        const spoken = {
            letters: de ? 'Buchstaben' : 'Letters',
            numbers: de ? 'Zahlen' : 'Numbers',
            symbols: de ? 'Sonderzeichen' : 'Symbols',
            functions: de ? 'Funktionstasten' : 'Function keys',
            Escape: 'Escape',
            Shift: de ? 'Umschalttaste' : 'Shift',
            Control: de ? 'Steuerung' : 'Control',
            Backspace: de ? 'Rücktaste' : 'Backspace',
            Enter: de ? 'Eingabetaste' : 'Enter',
            ArrowLeft: de ? 'Pfeil nach links' : 'Left arrow',
            ArrowUp: de ? 'Pfeil nach oben' : 'Up arrow',
            ArrowDown: de ? 'Pfeil nach unten' : 'Down arrow',
            ArrowRight: de ? 'Pfeil nach rechts' : 'Right arrow',
            Insert: de ? 'Einfügen' : 'Insert',
            Delete: de ? 'Entfernen' : 'Delete',
            Home: de ? 'Pos 1' : 'Home',
            End: de ? 'Ende' : 'End',
            PageUp: de ? 'Bild auf' : 'Page up',
            PageDown: de ? 'Bild ab' : 'Page down',
            ' ': de ? 'Leertaste' : 'Space',
        };
        const labels = {
            letters: 'ABC',
            numbers: '123',
            symbols: '#@!',
            functions: 'F1–F12',
            move: this.panel.classList.contains('atTop')
                ? de
                    ? 'Unten'
                    : 'Bottom'
                : de
                  ? 'Oben'
                  : 'Top',
            close: de ? 'Schliessen' : 'Hide',
            Escape: 'Esc',
            Control: de && !swiss ? 'Strg' : 'Ctrl',
            Shift: '⇧',
            Backspace: '⌫',
            Enter: '↵',
            ' ': de ? 'Leer' : 'Space',
            ArrowLeft: '←',
            ArrowUp: '↑',
            ArrowDown: '↓',
            ArrowRight: '→',
            Insert: de ? 'Einfg' : 'Ins',
            Delete: de ? 'Entf' : 'Del',
            Home: de ? 'Pos1' : 'Home',
            End: de ? 'Ende' : 'End',
            PageUp: de ? 'Bild ↑' : 'PgUp',
            PageDown: de ? 'Bild ↓' : 'PgDn',
        };
        const letters = de
            ? ['qwertzuiopü', 'asdfghjklöä', swiss ? 'yxcvbnm,.-' : 'yxcvbnmß,.']
            : ['qwertyuiop', 'asdfghjkl', 'zxcvbnm,.'];
        const rows = [[...keyboardLayouts, 'move', 'close']];

        switch (this.page) {
            case 'functions':
                rows.push(
                    ['F1', 'F2', 'F3', 'F4', 'F5', 'F6'],
                    ['F7', 'F8', 'F9', 'F10', 'F11', 'F12'],
                    ['Home', 'End', 'PageUp', 'PageDown', 'Insert', 'Delete'],
                );

                break;

            case 'numbers':
                rows.push([...'1234567890'], [...'+-*/=<>:;.,'], [...'()[]{}_\'"']);

                break;

            case 'symbols':
                rows.push([...'!@#$%^&*'], [...'|\\/`~?'], [...':;=+-_.,']);

                break;

            default:
                for (const row of letters) {
                    rows.push(
                        [...row].map((key) =>
                            this.modifiers.has('Shift') && key !== 'ß' ? key.toUpperCase() : key,
                        ),
                    );
                }
        }

        rows.push(
            ['Escape', 'Tab', 'Shift', 'Control', 'Alt', 'Backspace', 'Enter'],
            ['ArrowLeft', 'ArrowUp', ' ', 'ArrowDown', 'ArrowRight'],
        );

        this.panel.setAttribute('aria-label', de ? 'Bildschirmtastatur' : 'On-screen keyboard');
        this.panel.replaceChildren();

        for (const keys of rows) {
            const row = document.createElement('div');

            for (const key of keys) {
                const button = document.createElement('button');

                button.type = 'button';
                button.tabIndex = -1;
                button.dataset.pmKey = key;
                button.textContent = labels[key] || key;

                button.setAttribute('aria-label', spoken[key] || button.textContent);

                if (keyboardModifiers.includes(key) || keyboardLayouts.includes(key)) {
                    button.setAttribute(
                        'aria-pressed',
                        String(key === this.page || this.modifiers.has(key)),
                    );
                }

                row.append(button);
            }

            this.panel.append(row);
        }
    }
}
