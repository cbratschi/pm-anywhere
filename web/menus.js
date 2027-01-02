'use strict';

// PM separates a caption from its accelerator with a backspace or tab.
const menuSeparator = /[\b\t]/;

// Only a completely translated menu can change guest mnemonics.
let translateMenu = false;

// A retained snapshot can be displayed repeatedly while only video changes.
let currentMenuBar;
let menuLanguage, menuDensity;

// A PM callback can yield between a press and the release of the same button.
// Commands, keystrokes and gestures must resume in their original order.
let pendingInput = [];

/** Drops events that belonged to a closed document or a previous dialog. */
function discardInput() {
    pendingInput = [];
}

/**
 * Retains PM input while its owner is busy. Coalesce consecutive motion
 * samples only. A press, release, cancellation or key always keeps its place.
 * Video input has its own key and button release path in the runtime.
 * @param {Array} args Host operation and its arguments.
 * @returns {boolean} True when the event was retained for later dispatch.
 */
function deferInput(args) {
    if (!running || !guest?.busy || guest.starting || guest.fileRequest || guest.videoInput) {
        return false;
    }

    const [action, handle] = args;
    const previous = pendingInput.at(-1);

    switch (action) {
        case 'move':

        case 'trackButton':
            if (previous?.[0] === action) {
                pendingInput.pop();
            }

            break;

        case 'drag':
            if (!args.at(-1) && previous?.[0] === action && !previous.at(-1)) {
                pendingInput.pop();
            }

            break;

        case 'toolPointer':
            if (
                args.at(-1) === 'move' &&
                previous?.[0] === action &&
                previous[1] === handle &&
                previous.at(-1) === 'move'
            ) {
                pendingInput.pop();
            }

            break;

        case 'beginDrag':

        case 'key':

        case 'focusField':

        case 'entryEdit':

        case 'entryKey':

        case 'field':

        case 'editDone':

        case 'listRow':

        case 'press':

        case 'click':

        case 'doubleClick':

        case 'toolPress':

        case 'toolClick':

        case 'toolPlace':

        case 'toolClose':
            break;

        default:
            return false;
    }

    pendingInput.push(args);

    return true;
}

/**
 * Sends one event to the idle guest. Each event may start another worker,
 * open a dialog or close this document before the next delivery.
 */
function dispatchInput() {
    if (
        !running ||
        !guest ||
        guest.busy ||
        guest.starting ||
        guest.fileRequest ||
        !pendingInput.length
    ) {
        return;
    }

    const next = pendingInput.shift();

    if (typeof next === 'function') {
        next();
        resumeInput();
    } else {
        send(...next);
    }
}

/** Lets the current reply finish before another input can switch PM frames. */
function resumeInput() {
    if (pendingInput.length && !guest?.busy) {
        queueMicrotask(dispatchInput);
    }
}

/**
 * Dispatches menu actions by their original command IDs.
 * @param {number|'export'} id PM command ID or the desktop export action.
 */
function command(id) {
    if (!running || guest.starting || guest.fileRequest) {
        return;
    }

    if (id === 'export') {
        return showFilePicker(false, true);
    }

    pendingInput.push([desktop ? 'desktopCommand' : 'command', id]);
    dispatchInput();
}

/**
 * Preserves the target HWND and input source across a suspended PM callback.
 * Only the latest in-flight motion on the same captured button is needed.
 */
function toolbarCommand(handle, phase, x, y) {
    if (!running || guest.starting || guest.fileRequest) {
        return;
    }

    const pointer = desktop ? 'desktopToolbarPointer' : 'toolbarPointer';
    const previous = pendingInput.at(-1);

    if (
        phase === 'move' &&
        previous?.[0] === pointer &&
        previous[1] === handle &&
        previous[2] === phase
    ) {
        pendingInput.pop();
    }

    if (phase === 'key') {
        pendingInput.push([desktop ? 'desktopToolbarKey' : 'toolbarKey', handle]);
    } else {
        pendingInput.push([pointer, handle, phase, x, y]);
    }

    dispatchInput();
}

/**
 * Connects a real toolbar control to the guest. Pointer capture keeps
 * coordinates local to the same button until release, including drag-out.
 * The guest receives enter and leave events and owns any long-press timer.
 */
function bindToolbarButton(b, handle) {
    /** Maps CSS pixels into the control's unscaled top-left coordinates. */
    function point(phase, event) {
        const rect = b.getBoundingClientRect();

        if (rect.width && rect.height) {
            toolbarCommand(
                handle,
                phase,
                Math.floor(((event.clientX - rect.left) * b.offsetWidth) / rect.width),
                Math.floor(((event.clientY - rect.top) * b.offsetHeight) / rect.height),
            );
        }
    }

    b.onpointerenter = (event) => point('enter', event);
    b.onpointerleave = (event) => point('leave', event);
    b.onpointerdown = (event) => {
        if (event.isPrimary && event.button === primaryButton && !b.disabled) {
            b.setPointerCapture(event.pointerId);
            prepareControlPress(
                event,
                guest.buttons.find((button) => button.handle === handle),
            );
            point('down', event);
        }
    };
    b.onpointermove = (event) => {
        if (b.hasPointerCapture(event.pointerId)) {
            point('move', event);
        }
    };
    b.onpointerup = (event) => {
        if (b.hasPointerCapture(event.pointerId)) {
            b.releasePointerCapture(event.pointerId);
            point('up', event);
        }
    };
    b.onpointercancel = (event) => {
        const outside = -1; // A canceled gesture releases outside the control.

        if (b.hasPointerCapture(event.pointerId)) {
            toolbarCommand(handle, 'up', outside, outside);
        }
    };
    b.oncontextmenu = (event) => {
        event.preventDefault();
        point('context', event);
    };
    b.onclick = (event) => {
        if (!event.detail) {
            toolbarCommand(handle, 'key');
        }
    };
}

/**
 * Checks the entire menu before translating any of its mnemonics.
 * @param {Array} items Current PM menu entries.
 * @returns {boolean} Whether the host can translate every caption.
 */
function hasMenuCaptions(items) {
    for (const item of items) {
        const [name] = (item.label || '').split(menuSeparator);

        if (name && !Object.hasOwn(words, name)) {
            return false;
        }

        if (item.children?.length && !hasMenuCaptions(item.children)) {
            return false;
        }
    }

    return true;
}

/**
 * Measures the current guest menu with the PM painter. Translate before
 * measuring so the selected shortcut follows its actual character.
 * @param {object[]} items The current heading or popup entries.
 * @param {boolean} translate Whether every guest label has a translation.
 * @param {boolean} heading Whether to use the action-bar face.
 * @returns {object[]} Measured captions with optional accelerator images.
 */
function menuLabels(items, translate, heading) {
    if (!items.length) {
        return [];
    }

    /** Keep the accelerator column literal, including the PM separator. */
    const names = items.map(({ label = '' }) => {
        const [name] = label.split(menuSeparator);

        return translate && Object.hasOwn(words, name)
            ? words[name] + label.slice(name.length)
            : label;
    });

    return pmAction('menuCaptions', names, heading);
}

/**
 * Adds a PM glyph layer without hiding the decoded caption from assistive
 * technology, menu automation or the mnemonic navigation handler.
 * @param {HTMLSpanElement} line Accessible menu label or shortcut.
 * @param {object} art Transparent PM glyph strip in backing pixels.
 */
function menuInk(line, art) {
    const canvas = glyphCanvas(art, '');

    canvas.setAttribute('aria-hidden', 'true');
    line.classList.add('pmMenuInk');
    line.append(canvas);
}

/**
 * Retains a text-only fallback for host commands and over-budget guest rows.
 * @param {HTMLButtonElement} b Menu button receiving the visible caption.
 * @param {string} raw Literal label with optional mnemonic and shortcut.
 * @param {object} [label] Guest caption measured at the current density.
 */
function caption(b, raw, label) {
    const [name, fallback] = raw.split(menuSeparator);
    const text = label?.text ?? name.replace('~', '');
    const shortcut = label?.shortcut ?? fallback;
    const index = label?.index ?? name.indexOf('~');
    const chars = Array.from(text);
    const line = document.createElement('span');

    b.textContent = '';

    b.setAttribute('aria-label', text);

    if (index < 0 || index >= chars.length) {
        line.textContent = text;
    } else {
        const key = document.createElement('u');

        key.textContent = chars[index];
        b.dataset.key = key.textContent.toLowerCase();

        line.append(chars.slice(0, index).join(''), key, chars.slice(index + 1).join(''));
    }

    if (label?.title) {
        b.classList.add('pmMenuRow');
        menuInk(line, label.title);
    }

    b.append(line);

    if (shortcut) {
        const key = document.createElement('span');

        key.className = 'shortcut';
        key.textContent = shortcut;

        if (label?.accelerator) {
            menuInk(key, label.accelerator);
        }

        b.append(key);
    }
}

/**
 * Closes the active menu and optionally cancels guest menu tracking.
 */
function dismiss(cancel = true) {
    if (!menu) {
        return;
    }

    const context = menu.context;

    menu.anchor.setAttribute('aria-expanded', 'false');

    while (menu.layers.length > 1) {
        closeSubmenu(menu);
    }

    const root = menu;

    root.remove();

    menu = null;

    endTrackedLayer(root, root);

    if (cancel && context && context === guest?.context?.handle) {
        send('dismissContext');
    }
}

/**
 * Creates a menu button and binds its command.
 */
function button(text, click) {
    const b = document.createElement('button');

    b.textContent = text;
    b.onclick = click;

    return b;
}

/**
 * Anchors a popup to its invoking control.
 */
function popup(anchor, items, context) {
    dismiss();

    menu = document.createElement('div');
    menu.anchor = anchor;
    menu.layers = [menu];
    menu.context = context?.handle;
    menu.frameID = guest?.frameID;
    menu.dialogID = guest?.dialogID;

    anchor.setAttribute('aria-expanded', 'true');

    if (anchor.parentElement === el('menus')) {
        menu.submenuID = anchor.submenuID;

        requestMenuLayer(menu, items);

        return;
    }

    const box = anchor.getBoundingClientRect();

    menuLayer(
        menu,
        items,
        context ? box.left + context.x : box.left,
        context ? box.top + context.y : box.bottom,
    );
}

/**
 * Waits for a busy owner before asking it to initialize a PM menu. Escape,
 * switching headings or a new popup can cancel the request while it waits.
 * @param {HTMLElement} layer Menu or submenu still tracked by the host.
 * @param {Array} items Last menu snapshot for controls without WM_INITMENU.
 */
function requestMenuLayer(layer, items) {
    const root = menu;
    const anchor = layer.parentButton || root.anchor;

    /** Checks the live branch again after any suspended PM command. */
    function open() {
        if (
            menu !== root ||
            !root.layers.includes(layer) ||
            !anchor.isConnected ||
            anchor.disabled ||
            (root.context && root.context !== guest?.context?.handle)
        ) {
            if (menu === root && root.layers.at(-1) === layer) {
                if (layer.parentButton) {
                    closeSubmenu(root);
                } else {
                    dismiss(false);
                }
            }

            return;
        }

        layer.pending = false;

        const box = anchor.getBoundingClientRect();
        const branch = trackSubmenu(layer.submenuID, true);
        const entries = branch ?? anchor.menuItems ?? items;

        layer.tracking = branch !== undefined;

        if (layer.parentButton) {
            menuLayer(layer, entries, box.right, box.top);
        } else {
            menuLayer(layer, entries, box.left, box.bottom);
        }

        if (layer.focusOnOpen) {
            focusMenu();
        }
    }

    if (guest?.busy && (layer.submenuID != null || anchor.menuItems)) {
        layer.pending = true;

        pendingInput.push(open);
    } else {
        open();
    }
}

/**
 * Asks PM for a cascade's current state without rebuilding its parent menu.
 * @param {number} id Guest submenu identifier.
 * @param {boolean} opening True before display, false on dismissal.
 * @returns {object[]|undefined} Updated entries when the guest supplies them.
 */
function trackSubmenu(id, opening) {
    if (id == null || !running || guest?.busy || guest?.fileRequest) {
        return;
    }

    try {
        const entries = pmAction('submenu', id, opening);

        if (typeof entries === 'string') {
            throw new Error(entries);
        }

        //a closed or blocked frame returns status flags instead of a menu
        return Array.isArray(entries) ? entries : undefined;
    } catch (error) {
        queueMicrotask(() => failed(error));
    }
}

/**
 * Removes the deepest submenu and returns its invoking button.
 * @param {HTMLElement} root Root popup with an open submenu.
 */
function closeSubmenu(root) {
    const child = root.layers.pop();
    const parent = child.parentButton;

    parent.setAttribute('aria-expanded', 'false');
    child.remove();

    endTrackedLayer(root, child);

    return parent;
}

/**
 * Pairs each successful WM_INITMENU with WM_MENUEND for the same owner.
 * A busy guest must finish before it can process the notification.
 * @param {HTMLElement} root Original tracked menu.
 * @param {HTMLElement} layer Dismissed heading or nested cascade.
 */
function endTrackedLayer(root, layer) {
    if (!layer.tracking) {
        return;
    }

    layer.tracking = false;

    /** Avoid delivering a delayed notification to a replacement frame. */
    function end() {
        if (
            root.context === guest?.context?.handle &&
            root.frameID === guest?.frameID &&
            root.dialogID === guest?.dialogID
        ) {
            trackSubmenu(layer.submenuID, false);
        }
    }

    if (guest?.busy) {
        pendingInput.push(end);
    } else {
        end();
    }
}

/**
 * Moves keyboard focus to the first available command in the current popup.
 */
function focusMenu() {
    const layer = menu?.layers.at(-1);

    if (layer?.pending) {
        layer.focusOnOpen = true;
    } else {
        layer?.querySelector('button:enabled')?.focus();
    }
}

// Each submenu stays adjacent to its parent. A selection returns the
// original command ID to the owner of the active PM menu.
/**
 * Renders one level of the menu hierarchy within the viewport.
 */
function menuLayer(layer, items, x, y) {
    const root = menu,
        depth = root.layers.indexOf(layer);

    layer.className = 'popup ' + el('stylePicker').value;

    layer.setAttribute('role', 'menu');

    /**
     * Discards the previous branch when the pointer changes rows.
     */
    function closeChildren() {
        while (root.layers.length > depth + 1) {
            closeSubmenu(root);
        }
    }

    const onBar = root.anchor.parentElement === el('menus');
    const labels = root.context || onBar ? menuLabels(items, translateMenu && onBar, false) : [];

    for (const [index, item] of items.entries()) {
        if (!item.label) {
            layer.append(document.createElement('hr'));
            continue;
        }

        /**
         * Opens one submenu and discards stale descendants.
         */
        const expand = () => {
            if (root.layers[depth + 1]?.parentButton === b) {
                return;
            }

            closeChildren();

            if (b.disabled || !item.children?.length) {
                return;
            }

            b.setAttribute('aria-expanded', 'true');

            const child = document.createElement('div');

            child.parentButton = b;
            child.defaultID = item.defaultID;

            if (root.context || root.anchor.parentElement === el('menus')) {
                child.submenuID = item.id;
            }

            root.layers.push(child);
            requestMenuLayer(child, item.children);
        };
        /**
         * Distinguishes a submenu arrow press from a command selection.
         */
        const b = button('', (event) => {
            const glyph = b.querySelector('.cascadeArrow');
            const arrow =
                event.detail && glyph && event.clientX >= glyph.getBoundingClientRect().left;

            if (item.children?.length && (!item.defaultID || arrow)) {
                expand();

                if (!event.detail) {
                    focusMenu();
                }

                return;
            }

            dismiss(false);

            if (item.action) {
                item.action();
            } else {
                command(item.defaultID || item.id);
            }
        });

        caption(b, item.label, labels[index]);

        if (item.defaultID) {
            b.classList.add('conditional');
        }

        if (layer.defaultID && layer.defaultID === item.id) {
            b.classList.add('defaultItem');
        }

        b.setAttribute('role', item.checked ? 'menuitemcheckbox' : 'menuitem');

        if (item.checked) {
            b.setAttribute('aria-checked', 'true');
        }

        if (item.children?.length) {
            const glyph = document.createElement('canvas');

            glyph.className = 'cascadeArrow';

            glyph.setAttribute('aria-hidden', 'true');
            paint(glyph, item.defaultID ? artwork.conditional : artwork.cascade);
            b.append(glyph);

            b.openSubmenu = expand;

            b.setAttribute('aria-haspopup', 'menu');
        }

        b.disabled = item.enabled === false;
        b.onpointerenter = (e) => {
            if (e.pointerType === 'touch') {
                return;
            }

            if (document.activeElement.closest('.popup')) {
                document.activeElement.blur();
            }

            expand();
        };

        layer.append(b);
    }

    document.body.append(layer);

    if (depth && x + layer.offsetWidth > innerWidth) {
        x = layer.parentButton.getBoundingClientRect().left - layer.offsetWidth;
    }

    layer.style.left = Math.max(0, Math.min(x, innerWidth - layer.offsetWidth)) + 'px';
    layer.style.top = Math.max(0, Math.min(y, innerHeight - layer.offsetHeight)) + 'px';
}

/**
 * Builds the frame menu with host integration commands.
 */
function systemMenu() {
    const picker = el('stylePicker');
    const full = frame.classList.contains('full');
    const engine = desktop && frameElement.engine;
    const live = engine?.live || engine?.command?.root.live;
    const shared = engine?.revision !== undefined || engine?.command?.root.revision !== undefined;
    const items = [
        { label: local('~Restore', '~Wiederherstellen'), enabled: canZoom() && full, action: zoom },
        { label: local('Mi~nimize', 'Mi~nimieren'), action: () => el('minimize').click() },
        { label: local('Ma~ximize', 'Ma~ximieren'), enabled: canZoom() && !full, action: zoom },
        {},
        ...(terminalWindow?.actions?.() || []),
        ...(terminalWindow || guest?.canvas?.textInput
            ? [
                  {
                      label: local('On-screen ~keyboard', 'Bildschirm~tastatur'),
                      checked: touchKeyboard.visible,
                      action: () => touchKeyboard.toggle(),
                  },
                  {},
              ]
            : []),
        ...(guest?.letters
            ? [
                  { label: local('~Drives…', '~Laufwerke…'), action: drivePicker },
                  {
                      label: local('~Import…', '~Importieren…'),
                      action: () => el('addDocument').click(),
                  },
                  {
                      label: local('Import ~ZIP as folder…', '~ZIP als Ordner importieren…'),
                      action: () => el('addArchive').click(),
                  },
                  {},
              ]
            : []),
        ...(guest?.files?.some(exportableFile)
            ? [
                  {
                      label: local('~Export…', '~Exportieren…'),
                      action: () => command('export'),
                  },
                  {},
              ]
            : []),
        ...Array.from(picker.options, (option) => ({
            label: option.text,
            checked: option.selected,
            action: () => {
                picker.value = option.value;

                picker.dispatchEvent(new Event('change'));
            },
        })),
        {},
        {
            label: live
                ? local('Live desktop · Shared C:', 'Gemeinsamer Desktop · C:')
                : shared
                  ? local('Shared C:', 'Gemeinsames C:')
                  : local('Temporary C:', 'Temporäres C:'),
            enabled: false,
        },
        ...(engine && !ideFrame && (terminalWindow || guest?.letters)
            ? [
                  {
                      label: local('Command prompt…', 'Befehlszeile…'),
                      action: () => notifyDesktop('workspacePrompt'),
                  },
              ]
            : []),
        {
            label: local('End session…', 'Sitzung beenden…'),
            action: confirmSessionEnd,
        },
        {},
        { label: local('~Close', '~Schliessen'), action: quit },
    ];

    popup(el('system'), items);
}

/**
 * Refreshes the application's menu bar.
 */
function menus() {
    const language = el('language').value;

    if (
        guest.menus === currentMenuBar &&
        language === menuLanguage &&
        menuDensity === devicePixelRatio
    ) {
        return;
    }

    currentMenuBar = guest.menus;
    menuLanguage = language;
    menuDensity = devicePixelRatio;

    // A changed submenu checkmark must not destroy an active heading.
    const translated = language === 'de' && hasMenuCaptions(guest.menus);
    const headings = guest.menus.map(({ id, label, enabled, rightAligned }) => [
        id,
        label,
        enabled,
        rightAligned,
    ]);
    const signature = JSON.stringify([
        guest.frameID,
        guest.dialogID,
        headings,
        language,
        translated,
        menuDensity,
    ]);

    if (signature === menuSignature) {
        for (const [index, heading] of guest.menus.entries()) {
            el('menus').children[index].menuItems = heading.children;
        }

        return;
    }

    dismiss();

    menuSignature = signature;
    translateMenu = translated;

    el('menus').replaceChildren();

    const labels = menuLabels(guest.menus, translateMenu, true);

    for (const [index, item] of guest.menus.entries()) {
        const b = button('', () => (menu?.anchor === b ? dismiss() : popup(b, b.menuItems)));

        b.menuItems = item.children;
        b.submenuID = item.id;

        caption(b, item.label, labels[index]);
        b.setAttribute('role', 'menuitem');
        b.setAttribute('aria-haspopup', 'menu');
        b.setAttribute('aria-expanded', 'false');

        b.disabled = !item.enabled;

        if (item.rightAligned) {
            b.classList.add('separate');
        }

        b.onpointerenter = () => {
            if (
                menu &&
                menu.anchor.parentElement === el('menus') &&
                menu.anchor !== b &&
                !b.disabled
            ) {
                popup(b, b.menuItems);
            }
        };

        el('menus').append(b);
    }
}

// Keyboard navigation follows the original menu mnemonics in either language.
/**
 * Handles keyboard navigation and mnemonics in open menus.
 */
function menuKey(e) {
    if (frame.hidden || document.querySelector('dialog[open]')) {
        return;
    }

    const key = e.key.toLowerCase();
    const tops = Array.from(el('menus').querySelectorAll('button:enabled'));
    const rows = menu ? Array.from(menu.layers.at(-1).querySelectorAll('button:enabled')) : [];
    const active = rows.includes(document.activeElement) ? document.activeElement : null;

    if (menu?.layers.length > 1 && (key === 'arrowleft' || key === 'escape')) {
        closeSubmenu(menu).focus();
    } else if (key === 'arrowright' && active?.openSubmenu) {
        active.openSubmenu();
        focusMenu();
    } else if (key === 'escape' && menu) {
        menu.anchor.focus();
        dismiss();
    } else if ((key === 'f10' || e.altKey) && tops.length) {
        const b = key === 'f10' ? tops[0] : tops.find((b) => b.dataset.key === key);

        if (!b) {
            return;
        }

        b.click();
        focusMenu();
    } else if (menu && ['arrowleft', 'arrowright'].includes(key) && tops.includes(menu.anchor)) {
        const offset = key === 'arrowleft' ? -1 : 1;

        tops[(tops.indexOf(menu.anchor) + offset + tops.length) % tops.length].click();
        focusMenu();
    } else if (menu && rows.length && (key === 'home' || key === 'end')) {
        rows.at(key === 'home' ? 0 : -1).focus();
    } else if (menu && ['arrowdown', 'arrowup'].includes(key) && rows.length) {
        const i = rows.indexOf(document.activeElement);
        const j = key === 'arrowup' ? (i < 0 ? rows.length - 1 : i - 1) : i + 1;

        rows[(j + rows.length) % rows.length].focus();
    } else if (menu && key === 'tab') {
        dismiss();

        return;
    } else if (menu && key.length === 1 && !e.ctrlKey && !e.metaKey) {
        const item = rows.find((b) => b.dataset.key === key);

        if (!item) {
            return;
        }

        item.click();
    } else {
        return;
    }

    e.preventDefault();
}
