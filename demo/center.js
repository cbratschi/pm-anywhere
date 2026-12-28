'use strict';

// Start, the task switcher and the two settings buttons share one open menu.
let openMenu;

/** Dismisses the current desktop menu and releases its pressed button. */
function closeMenus() {
    if (!openMenu) {
        return;
    }

    openMenu.button.setAttribute('aria-expanded', 'false');

    openMenu.panel.hidden = true;
    openMenu = null;
}

/**
 * Toggles a panel at its button, above it on the bottom Warp 3 bar.
 * @param {HTMLButtonElement} button Button in the desktop or session header.
 * @param {HTMLElement} panel Menu containing the available commands.
 */
function toggleMenu(button, panel) {
    const current = openMenu?.panel;

    closeMenus();

    if (current === panel) {
        return;
    }

    openMenu = { button, panel };
    panel.hidden = false;

    button.setAttribute('aria-expanded', 'true');

    const bounds = button.getBoundingClientRect();
    const bottomBar = document.body.classList.contains('warp3');

    if (button.classList.contains('setting')) {
        panel.style.minWidth = bounds.width + 'px';
    }

    const width = panel.getBoundingClientRect().width;

    panel.style.left = Math.max(0, Math.min(bounds.left, innerWidth - width)) + 'px';
    panel.style.top = bottomBar ? 'auto' : bounds.bottom + 'px';
    panel.style.bottom = bottomBar ? `calc(100% - ${bounds.top}px)` : 'auto';

    const checked = panel.querySelector('[aria-checked=true]');

    (checked || panel.querySelector('button'))?.focus({ preventScroll: true });
}

/**
 * Turns the existing setting into a Start-style button. Keep the select as
 * the value and option source for guest shortcuts and desktop messages.
 * @param {HTMLSelectElement} select Theme or language setting.
 */
function addSettingMenu(select) {
    const button = document.createElement('button');
    const panel = document.createElement('nav');
    const label = select.getAttribute('aria-label');

    button.type = 'button';
    button.id = select.id + 'Button';
    button.className = 'setting';
    panel.id = select.id + 'List';
    panel.className = 'menu';
    panel.hidden = true;

    button.setAttribute('aria-haspopup', 'menu');
    button.setAttribute('aria-controls', panel.id);
    button.setAttribute('aria-expanded', 'false');
    panel.setAttribute('role', 'menu');
    panel.setAttribute('aria-label', label);

    /** Refreshes the label and the same check mark used by PM system menus. */
    function refresh() {
        button.textContent = select.selectedOptions[0].text;

        button.setAttribute('aria-label', label + ' · ' + button.textContent);

        for (const item of panel.children) {
            item.setAttribute('aria-checked', String(select.value === item.value));
        }
    }

    for (const option of select.options) {
        const item = document.createElement('button');

        item.type = 'button';
        item.id = panel.id + '-' + option.value;
        item.value = option.value;
        item.textContent = option.text;

        item.setAttribute('role', 'menuitemradio');

        /** Apply the choice only after activation, never on hover or focus. */
        item.onclick = function chooseSetting() {
            closeMenus();
            button.focus({ preventScroll: true });

            if (select.value !== item.value) {
                select.value = item.value;

                select.dispatchEvent(new Event('change', { bubbles: true }));
            }
        };

        panel.append(item);
    }

    select.hidden = true;
    button.onclick = () => toggleMenu(button, panel);

    /** Keyboard access works even when the PM desktop has no active guest. */
    button.onkeydown = function openSetting(event) {
        if (['F4', 'ArrowDown', 'ArrowUp'].includes(event.key)) {
            event.preventDefault();
            event.stopPropagation();
            toggleMenu(button, panel);
        }
    };

    select.after(button);
    document.body.append(panel);
    select.addEventListener('change', refresh);
    refresh();
}

/**
 * Moves among commands without letting an open menu drive the guest.
 * @param {KeyboardEvent} event Key pressed on a desktop menu.
 */
function navigateCenter(event) {
    if (!openMenu || event.ctrlKey || !openMenu.panel.contains(event.target)) {
        return;
    }

    const { button, panel } = openMenu;

    if (event.key === 'Escape' && !button.classList.contains('setting')) {
        return;
    }

    event.stopPropagation();

    if (event.key === 'Escape' || event.key === 'Tab' || event.key === 'F4') {
        closeMenus();
        button.focus({ preventScroll: true });

        return;
    }

    if (!['Home', 'End', 'ArrowUp', 'ArrowDown'].includes(event.key)) {
        return;
    }

    event.preventDefault();

    const buttons = [...panel.querySelectorAll('button:enabled')];
    const step = event.key === 'ArrowDown' ? 1 : -1;
    const index = buttons.indexOf(document.activeElement);

    if (event.key === 'Home') {
        buttons[0]?.focus();
    } else if (event.key === 'End') {
        buttons.at(-1)?.focus();
    } else {
        buttons.at((index + step) % buttons.length)?.focus();
    }
}

/** Dismiss a panel before another header button or desktop surface handles the press. */
window.addEventListener('pointerdown', (event) => {
    if (
        openMenu &&
        !openMenu.panel.contains(event.target) &&
        !openMenu.button.contains(event.target)
    ) {
        closeMenus();
    }
});

window.addEventListener('keydown', navigateCenter, true);
window.addEventListener('resize', closeMenus);

for (const setting of document.querySelectorAll('header select')) {
    addSettingMenu(setting);
}
