'use strict';

// PM separates a caption from its accelerator with a backspace or tab.
const menuSeparator = /[\b\t]/;

// Only a completely translated menu can change guest mnemonics.
let translateMenu = false;

// A retained snapshot can be displayed repeatedly while only video changes.
let currentMenuBar;
let menuLanguage;

// Each session frame owns the commands selected during its current PM callback.
let pendingMenuCommands = [];

/** Drops commands that belonged to a closed document or a previous dialog. */
function discardMenuCommands() {
    pendingMenuCommands = [];
}

/**
 * Sends one command to an idle guest. A resumed command may start another
 * worker, open a dialog or close this document before the next delivery.
 */
function dispatchMenuCommand() {
    if (!running || guest.busy || !pendingMenuCommands.length) {
        return;
    }

    send(desktop ? 'desktopCommand' : 'command', pendingMenuCommands.shift());
}

/**
 * Dispatches menu and toolbar actions by their original command IDs.
 * @param {number|'export'} id PM command ID or the desktop export action.
 */
function command(id) {
    if (!running || guest.starting || guest.fileRequest) {
        return;
    }

    if (id === 'export') {
        return showFilePicker(false, true);
    }

    pendingMenuCommands.push(id);
    dispatchMenuCommand();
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

// PM uses ~ before a mnemonic. Keep the text literal, including guest-provided
// characters that would otherwise be interpreted as markup.
/**
 * Decodes a PM mnemonic and underlines the corresponding character.
 * Retains a newly supplied guest label when it has no translation.
 * @param {HTMLButtonElement} b Menu button receiving the visible caption.
 * @param {string} raw Guest label with optional mnemonic and shortcut.
 * @param {boolean} translate Whether the complete menu has a translation.
 */
function caption(b, raw, translate) {
    const [name, shortcut] = raw.split(menuSeparator);
    const text = translate && Object.hasOwn(words, name) ? words[name] : name;
    const index = text.indexOf('~');

    b.textContent = '';

    b.setAttribute('aria-label', text.replace('~', ''));

    const line = document.createElement('span');

    if (index < 0 || index === text.length - 1) {
        line.textContent = text;
    } else {
        const key = document.createElement('u');

        key.textContent = text[index + 1];
        b.dataset.key = key.textContent.toLowerCase();

        line.append(text.slice(0, index), key, text.slice(index + 2));
    }

    b.append(line);

    if (shortcut) {
        const key = document.createElement('span');

        key.className = 'shortcut';
        key.textContent = shortcut;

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

    menu.remove();

    menu = null;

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

    anchor.setAttribute('aria-expanded', 'true');

    const box = anchor.getBoundingClientRect();

    menuLayer(
        menu,
        items,
        context ? box.left + context.x : box.left,
        context ? box.top + context.y : box.bottom,
    );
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
    trackSubmenu(child.submenuID, false);

    return parent;
}

/**
 * Moves keyboard focus to the first available command in the current popup.
 */
function focusMenu() {
    menu?.layers.at(-1).querySelector('button:enabled')?.focus();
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

    for (const item of items) {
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

            const box = b.getBoundingClientRect();
            const child = document.createElement('div');

            child.parentButton = b;
            child.defaultID = item.defaultID;

            if (root.context || root.anchor.parentElement === el('menus')) {
                child.submenuID = item.id;
            }

            const entries = trackSubmenu(child.submenuID, true) ?? item.children;

            root.layers.push(child);
            menuLayer(child, entries, box.right, box.top);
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

        caption(b, item.label, translateMenu && root.anchor.parentElement === el('menus'));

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
    const items = [
        { label: local('~Restore', '~Wiederherstellen'), enabled: canZoom() && full, action: zoom },
        { label: local('Mi~nimize', 'Mi~nimieren'), action: () => el('minimize').click() },
        { label: local('Ma~ximize', 'Ma~ximieren'), enabled: canZoom() && !full, action: zoom },
        {},
        ...(vpWindow?.actions() || []),
        ...(vpWindow || guest?.canvas?.textInput
            ? [
                  {
                      label: local('On-screen ~keyboard', 'Bildschirm~tastatur'),
                      checked: touchKeyboard.visible,
                      action: () => touchKeyboard.toggle(),
                  },
                  {},
              ]
            : []),
        ...(guest?.browser
            ? [
                  { label: local('~Drives…', '~Laufwerke…'), action: drivePicker },
                  {
                      label: local('~Import…', '~Importieren…'),
                      action: () => el('addDocument').click(),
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
        { label: local('~Close', '~Schliessen'), action: quit },
    ];

    popup(el('system'), items);
}

/**
 * Refreshes the application's menu bar.
 */
function menus() {
    const language = el('language').value;

    if (guest.menus === currentMenuBar && language === menuLanguage) {
        return;
    }

    currentMenuBar = guest.menus;
    menuLanguage = language;

    const signature = JSON.stringify(guest.menus) + language;

    if (signature === menuSignature) {
        return;
    }

    dismiss();

    menuSignature = signature;
    translateMenu = language === 'de' && hasMenuCaptions(guest.menus);

    el('menus').replaceChildren();

    for (const item of guest.menus) {
        const b = button('', () => (menu?.anchor === b ? dismiss() : popup(b, item.children)));

        caption(b, item.label, translateMenu);
        b.setAttribute('role', 'menuitem');
        b.setAttribute('aria-haspopup', 'menu');
        b.setAttribute('aria-expanded', 'false');

        b.disabled = !item.enabled;

        if (item.rightAligned) {
            b.className = 'separate';
        }

        b.onpointerenter = () => {
            if (
                menu &&
                menu.anchor.parentElement === el('menus') &&
                menu.anchor !== b &&
                !b.disabled
            ) {
                popup(b, item.children);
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
