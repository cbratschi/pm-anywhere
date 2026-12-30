package pm

import (
    "image"
    "slices"
    "strings"
)

// maxLoadedMenus bounds the number of menu windows owned by one presentation.
const maxLoadedMenus = 128

// ContextMenu is a PM popup posted by WinPopupMenu or a stock control. Coordinates are relative
// to the top-left of the client, including any frame controls on its left.
type ContextMenu struct {
    Handle, Owner, X, Y int
    Items               []Menu
    pageBook            *notebook // A control-owned page list sends notebook notifications instead of commands.
}

// bindActionBar attaches a WC_MENU with FID_MENU to the corresponding
// standard or embedded frame. WM_UPDATEFRAME handles its final placement.
func (p *Presentation) bindActionBar(parent, handle int) {
    if parent == p.frameHWND {
        p.attachMenu(handle)

        p.frameFlags |= fcfMenu
    } else if child := p.childFrame(parent); child != nil {
        child.flags |= fcfMenu
    }
}

// refreshActionBar follows FID_MENU after an ID, parent or lifetime
// change. A displaced bar can become active again if its successor leaves.
// A detached menu retains its own tree for subsequent reattachment.
func (p *Presentation) refreshActionBar(frame int) {
    bar := p.children[pair{frame, fidMenu}]

    if p.parents[bar] == frame && p.systemClasses[bar] == wcMenu &&
        p.values[pair{bar, qwlStyle}] & msActionBar != 0 && p.liveWindow(bar) {
        p.bindActionBar(frame, bar)

        return
    }

    if frame == p.frameHWND {
        *p.actionBar() = nil
        p.menuHWND = nullHandle
        p.frameFlags &^= fcfMenu
    } else if child := p.childFrame(frame); child != nil {
        child.flags &^= fcfMenu
    }
}

// loadMenu creates a private WC_MENU from a resource or caller-owned MT.
// PM2.INF topics 333 and 1426 assign FID_MENU and the same owner and parent.
// PMApp modifies the resource with MM_* messages before showing it,
// including a dynamic Back command.
func (m *Machine) loadMenu(parent int, resource []byte) int {
    view := m.messageFrame(parent)

    if !view.liveWindow(parent) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    if len(view.loadedMenus) >= maxLoadedMenus {
        return m.pmFailure(pmerrResourceDepletion)
    }

    items := parseMenu(&reader{data: resource}, 0)

    if items == nil {
        return nullHandle
    }

    if view != m.Presentation {
        defer m.enterFrame(view)()
    }

    handle := m.next()
    m.loadedMenus[handle] = items
    m.systemClasses[handle] = wcMenu
    m.parents[handle] = parent
    m.owners[handle] = parent
    m.values[pair{handle, qwsID}] = fidMenu
    key := pair{parent, fidMenu}

    //a replacement can be loaded while the previous menu still exists
    m.children[key] = handle

    if parent == m.frameHWND || m.childFrame(parent) != nil {
        m.values[pair{handle, qwlStyle}] = msActionBar | wsVisible

        m.bindActionBar(parent, handle)
    }

    return handle
}

// findMenuItem searches the addressed menu before visiting its submenus.
// It also returns the containing slice for MM_DELETEITEM.
func findMenuItem(items *[]Menu, id int, recursive bool) (*[]Menu, int) {
    for i := range *items {
        item := &(*items)[i]

        if item.ID == id {
            return items, i
        }
    }

    if recursive {
        for i := range *items {
            if sub, j := findMenuItem(&(*items)[i].Children, id, true); sub != nil {
                return sub, j
            }
        }
    }

    return nil, -1
}

// refreshMenuHandles updates open submenu views after recursive deletion
// shortens a child slice in the owning menu tree.
func (m *Machine) refreshMenuHandles(items []Menu) {
    for _, item := range items {
        if item.submenu != 0 {
            m.loadedMenus[item.submenu] = item.Children
        }

        m.refreshMenuHandles(item.Children)
    }
}

// actionBar returns the frame's menu tree while WinProcessDlg borrows its
// presentation. A nested program-built dialog can replace the owner's menu.
func (p *Presentation) actionBar() *[]Menu {
    for p.modal != nil && p.modal.owner != nil {
        p = p.modal.owner
    }

    return &p.Menu
}

// attachMenu binds a newly created FID_MENU to its frame, including the
// suspended owner restored when a nested WinProcessDlg returns.
func (p *Presentation) attachMenu(handle int) {
    p.menuHWND = handle
    p.children[pair{p.frameHWND, fidMenu}] = handle
    *p.actionBar() = p.loadedMenus[handle]
}

// MenuHandle identifies the installed action bar so a host can rebuild the
// headings after a replacement without disturbing ordinary caption changes.
func (p *Presentation) MenuHandle() int {
    return p.menuHWND
}

// replaceMenuItems publishes a changed slice header to both the MENUITEM
// tree and its HWND. A shorter submenu must not expose the cleared tail of
// its former backing array as extra separators on the next host snapshot.
func (m *Machine) replaceMenuItems(h int, items []Menu) {
    frameMenu := m.actionBar()

    if _, loaded := m.loadedMenus[h]; loaded || h != m.menuHWND {
        m.loadedMenus[h] = items
    }

    if h == m.menuHWND {
        *frameMenu = items
    }

    m.syncMenu(*frameMenu)
}

// mitError is the signed MIT_ERROR result of an unsuccessful MM_INSERTITEM.
const mitError = -1

// insertMenuItem decodes the 16-byte OS/2 MENUITEM at the guest boundary.
// Attach a program-built submenu by its existing HWND, preserving its checked
// and disabled commands. Return the new position or MIT_ERROR on failure.
func (m *Machine) insertMenuItem(h int, items []Menu, address, text int) int {
    const (
        itemFlags   = 4  // afAttribute and id share the second ULONG.
        childOffset = 8  // hwndSubMenu is a 32-bit OS/2 window handle.
        dataOffset  = 12 // hItem is the final ULONG.
        appendItem  = -1 // MIT_END in iPosition.
    )

    if address == nullPointer || len(items) >= maxMenuItems {
        return mitError
    }

    header := m.word(address)
    pos := int(int16(header))

    if pos == appendItem {
        pos = len(items)
    }

    if pos < 0 || pos > len(items) {
        return mitError
    }

    flags := m.word(address + itemFlags)
    item := Menu{
        ID:         flags >> wordBits,
        style:      header >> wordBits,
        attributes: flags & wordMask,
        data:       m.word(address + dataOffset),
    }

    if item.style & misSeparator == 0 {
        item.Label = m.text(text)
    }

    if item.style & misSubmenu != 0 {
        child := m.word(address + childOffset)

        if !m.canAttachMenu(h, child) {
            return mitError
        }

        item.submenu = child
        item.Children = m.loadedMenus[child]
        item.DefaultID = m.defaults[child]

        m.moveChildID(child, h)

        m.parents[child] = h
    }

    if h == m.menuHWND || m.isDescendant(h, m.menuHWND) {
        m.indexMenuAttributes(item)
    }

    m.replaceMenuItems(h, slices.Insert(items, pos, item))

    return pos
}

// canAttachMenu keeps menu handles in a tree. An ancestor or a second
// link to a live branch would make recursive updates or destruction unsafe.
func (m *Machine) canAttachMenu(parent, child int) bool {
    if _, ok := m.loadedMenus[child]; !ok ||
        child == m.menuHWND || child == parent || m.isDescendant(parent, child) {
        return false
    }

    //a menu chain can exceed the general window ancestry limit
    incoming := make(map[int]int)

    for owner, menu := range m.loadedMenus {
        for _, item := range menu {
            if item.submenu == child {
                return false
            }

            if item.submenu != nullHandle {
                incoming[item.submenu] = owner
            }
        }
    }

    for range maxLoadedMenus {
        parent = incoming[parent]

        if parent == nullHandle {
            return true
        }

        if parent == child {
            return false
        }
    }

    return false
}

// indexMenuAttributes publishes the initial state of a newly attached
// cascade for MenuState, including children built before the action bar.
func (p *Presentation) indexMenuAttributes(item Menu) {
    if item.style & misSeparator == 0 {
        p.attributes[item.ID] = item.attributes
    }

    for _, child := range item.Children {
        p.indexMenuAttributes(child)
    }
}

// menuMessage implements PM menu queries and updates for frame menus and popups.
// Queries return the same cascade handle used by the native and browser hosts.
func (m *Machine) menuMessage(h, msg, a, b int) int {
    items := m.loadedMenus[h]

    if h == m.menuHWND {
        items = *m.actionBar()
    }

    switch msg {
        case mmQueryDefaultItemID:
            return m.defaults[h]

        case mmSetDefaultItemID:
            m.defaults[h] = a & wordMask

            m.syncMenu(*m.actionBar())

            return pmTrue

        case mmSetItem:
            const (
                itemFlags = dwordBytes     // Packed afAttribute and id.
                itemData  = 3 * dwordBytes // hItem follows hwndSubMenu.
                itemBytes = itemData + dwordBytes
            )

            if !m.guestBuffer(b, itemBytes, readAccess) {
                return pmFalse
            }

            //MM_SETITEM identifies its target by MENUITEM.id and ignores iPosition
            flags := m.word(b + itemFlags)
            sub, index := findMenuItem(&items, flags >> wordBits, a >> wordBits != pmFalse)

            if index < 0 {
                return pmFalse
            }

            item := &(*sub)[index]
            item.style = m.word(b) >> wordBits
            item.attributes = flags & wordMask
            item.data = m.word(b + itemData)

            if h == m.menuHWND || m.isDescendant(h, m.menuHWND) {
                m.attributes[item.ID] = item.attributes
            }

            return pmTrue

        case mmQueryItemCount:
            return len(items)

        case mmInsertItem:
            return m.insertMenuItem(h, items, a, b)

        case mmItemIDFromPosition:
            if i := a & wordMask; i < len(items) {
                return items[i].ID
            }

            return -1
    }

    //text messages identify an item anywhere in the menu tree. The high
    //word of MM_QUERYITEMTEXT holds a buffer length, not a search flag
    recursive := a >> wordBits != 0 || msg == mmQueryItemText ||
        msg == mmQueryItemTextLength || msg == mmSetItemText

    sub, i := findMenuItem(&items, a & wordMask, recursive)

    if i < 0 {
        return 0
    }

    item := &(*sub)[i]

    switch msg {
        case mmDeleteItem, mmRemoveItem:
            if msg == mmDeleteItem {
                m.releaseMenu(item.submenu)
            }

            *sub = slices.Delete(*sub, i, i + 1)

            if sub != &items {
                m.refreshMenuHandles(items)
            }

            m.replaceMenuItems(h, items)

        case mmQueryItem: // MM_QUERYITEM
            if b == 0 {
                return 0
            }

            if item.style & misSubmenu != 0 && m.submenuHandle(h, item) == 0 {
                return 0
            }

            m.words(
                b,
                i | item.style << wordBits,
                item.attributes | item.ID << wordBits,
                item.submenu,
                item.data,
            )

        case mmQueryItemText:
            return m.putText(b, item.Label, a >> wordBits)

        case mmQueryItemTextLength:
            return len([]rune(item.Label))

        case mmSetItemHandle:
            item.data = b

        case mmSetItemText:
            label := m.text(b)

            if label != item.Label && (h == m.menuHWND || m.isDescendant(h, m.menuHWND)) {
                m.MenuRevision++
            }

            item.Label = label

        case mmItemPositionFromID:
            return i

        case mmQueryItemAttr:
            return item.attributes & b

        case mmSetItemAttr:
            item.attributes = item.attributes &^ (b & wordMask) | b >> wordBits

            if h == m.menuHWND || m.isDescendant(h, m.menuHWND) {
                m.attributes[item.ID] = item.attributes
            }

        case mmIsItemValid:
            return 1

        default:
            return 0
    }

    return 1
}

// submenuPath finds a cascade by PM menu ID. It returns the requested
// item first, followed by its ancestors up to the menu bar.
func submenuPath(items []Menu, id int) []*Menu {
    for i := range items {
        item := &items[i]

        if len(item.Children) == 0 {
            continue
        }

        if item.ID == id {
            return []*Menu{item}
        }

        if path := submenuPath(item.Children, id); path != nil {
            return append(path, item)
        }
    }

    return nil
}

// submenuHandle gives an existing menu branch a stable PM window handle.
// A failed allocation leaves the resource intact and returns zero.
func (m *Machine) submenuHandle(parent int, item *Menu) int {
    if item.submenu == 0 && len(m.loadedMenus) < maxLoadedMenus {
        item.submenu = m.next()
        m.loadedMenus[item.submenu] = item.Children
        m.parents[item.submenu] = parent
    }

    return item.submenu
}

// actionBarOwner returns the owner of a real WC_MENU, including an explicit
// disown. A presentation without a menu window notifies its client directly.
func (p *Presentation) actionBarOwner() int {
    if p.systemClasses[p.menuHWND] == wcMenu {
        return p.controlOwner(p.menuHWND)
    }

    return p.clientHWND
}

// TrackSubmenu notifies the guest when a frame or popup cascade opens or closes.
// It returns the current entries after WM_INITMENU, or nil on dismissal
// or a stale request. Any guest execution error is returned to the host.
func (m *Machine) TrackSubmenu(id int, opening bool) ([]Menu, error) {
    if m.Busy() || m.Stopped() {
        return nil, nil
    }

    root, owner, items := m.menuHWND, m.actionBarOwner(), m.Menu
    popup := m.Context

    if popup != nil {
        root, owner, items = popup.Handle, popup.Owner, popup.Items
    } else if m.Modal() || root == nullHandle {
        return nil, nil
    }

    path := submenuPath(items, id)

    if len(path) == 0 || !opening && path[0].submenu == 0 {
        return nil, nil
    }

    handle := root

    for _, item := range slices.Backward(path) {
        handle = m.submenuHandle(handle, item)

        if handle == 0 {
            return nil, nil
        }
    }

    message := wmMenuEnd

    if opening {
        message = wmInitMenu
    }

    m.postControl(event{owner, message, id, handle})

    //submenu requests return the final branch synchronously, without a frame message
    for {
        if err := m.Run(); err != nil {
            return nil, err
        }

        if !m.FramePending() {
            break
        }
    }

    if m.Context != popup || m.Stopped() {
        return nil, nil
    }

    if popup != nil {
        popup.Items = m.loadedMenus[root]

        m.syncMenu(popup.Items)
    }

    if !opening {
        return nil, nil
    }

    return m.loadedMenus[handle], nil
}

// prepareMenuLabels requests dynamic captions before the hosts take their menu
// snapshot. A shortcut-only label asks the guest to supply a new caption.
// Pair WM_INITMENU with WM_MENUEND so the next command can invalidate it.
// Nested checkmarks are queried separately when the host opens a cascade.
func (m *Machine) prepareMenuLabels() {
    owner := m.actionBarOwner()

    if !m.manualFrame || m.modal != nil || owner == nullHandle {
        return
    }

    for i := range m.Menu {
        menu := &m.Menu[i]

        for _, item := range menu.Children {
            if !strings.HasPrefix(item.Label, "\t") {
                continue
            }

            if m.submenuHandle(m.menuHWND, menu) == 0 {
                break
            }

            m.sendWindowMessage(params{owner, wmInitMenu, menu.ID, menu.submenu})
            m.sendWindowMessage(params{owner, wmMenuEnd, menu.ID, menu.submenu})

            break
        }
    }
}

// releaseMenu frees the handles of a loaded resource and its queried submenus.
func (m *Machine) releaseMenu(h int) {
    if h == 0 {
        return
    }

    for _, item := range m.loadedMenus[h] {
        m.releaseMenu(item.submenu)
    }

    parent := m.parents[h]
    wasBar := h == m.menuHWND ||
        m.systemClasses[h] == wcMenu && m.values[pair{h, qwlStyle}] & msActionBar != 0

    //MM_DELETEITEM can discard a loaded branch without WinDestroyWindow
    if id, found := m.storedWindowID(h); found {
        m.releaseChildID(pair{m.parents[h], id}, h)
        delete(m.values, pair{h, qwsID})
    }

    delete(m.parents, h)
    delete(m.owners, h)
    delete(m.systemClasses, h)
    delete(m.loadedMenus, h)
    delete(m.defaults, h)

    if wasBar {
        m.refreshActionBar(parent)
    }
}

// syncMenu reconnects resized branches and their default commands through submenu handles.
func (m *Machine) syncMenu(items []Menu) {
    for i := range items {
        item := &items[i]

        if item.submenu != 0 {
            item.Children = m.loadedMenus[item.submenu]
            item.DefaultID = m.defaults[item.submenu]
        }

        m.syncMenu(item.Children)
    }
}

// contextTarget resolves the child and mouse position for WM_CONTEXTMENU.
// It propagates guest errors before the menu notification can be posted.
// Pointer coordinates are in desktop space, message coordinates in child space.
// Physical button events also need the low word returned by WM_HITTEST.
func (m *Machine) contextTarget(x, y int) (int, int, int, error) {
    if m.InBrowser() || m.overStrip(y) {
        return m.framePointer(x, y)
    }

    if !m.usesCanvas() || m.modal != nil && m.modal.system != nil {
        return nullHandle, unusedParam, htNormal, nil
    }

    client := m.clientHWND
    point := image.Pt(x, m.sizes[client][1] - 1 - y)

    m.surfacePoint(client, x, y)

    h, hit, err := m.surfaceHit(client, point)

    if err != nil || h == nullHandle {
        return nullHandle, unusedParam, htNormal, err
    }

    return h, m.localPointer(h), hit, nil
}

// ContextAt delivers WM_CONTEXTMENU to the PM child under the pointer. The
// owner uses WinQueryPointerPos and WinMapWindowPoints to place the menu.
func (m *Machine) ContextAt(x, y int) error {
    m.clientPress = clientPress{}

    if m.windows.inputDisabled || m.dragTarget != 0 || m.thumbDrag != nil {
        return nil
    }

    if m.Context != nil {
        if err := m.DismissContext(); err != nil {
            return err
        }
    }

    h, pt, _, err := m.contextTarget(x, y)

    if err != nil || h == nullHandle {
        return err
    }

    if _, err := m.MovePointer(x, y); err != nil {
        return err
    }

    m.post(event{h, wmContextMenu, pt, pmTrue})

    return m.Run()
}

// postMenu exposes only resource-backed menus owned by the running guest.
func (m *Machine) postMenu(p params) int {
    items := m.loadedMenus[p[2]]

    if len(items) == 0 {
        return 0
    }

    m.send(p[1], wmInitMenu, m.windowID(p[2]), p[2])

    items = m.loadedMenus[p[2]]

    if len(items) == 0 {
        return pmFalse
    }

    m.syncMenu(items)

    at := m.menuSurfacePoint(p[0], int(int32(p[3])), int(int32(p[4])))

    m.Context = &ContextMenu{Handle: p[2], Owner: p[1], X: at.X, Y: at.Y, Items: items}

    return pmTrue
}

// menuSurfacePoint converts a PM window-relative position to the host client surface.
func (m *Machine) menuSurfacePoint(window, relativeX, relativeY int) image.Point {
    pos, base := m.origin(window), m.origin(m.clientHWND)
    x := pos[0] + relativeX - base[0]
    y := m.sizes[m.clientHWND][1] - 1 - (pos[1] + relativeY - base[1])

    //the browser canvas includes the tree to the left of FID_CLIENT
    if m.InBrowser() {
        x += m.origins[m.clientHWND][0]
    }

    return image.Pt(x, y)
}

// bookContext opens the PM notebook page list on a tab or border. The
// page contents handle their own context requests. Untabbed pages use
// their status text as described in the OS/2 PM Guide, Notebook Controls.
func (m *Machine) bookContext(book *notebook, position int) int {
    x, y := int(int16(position)), int(int16(position >> wordBits))

    if len(book.pages) == 0 || image.Pt(x, y).In(m.pageArea(book)) {
        return unhandledMessage
    }

    items := make([]Menu, len(book.pages))

    for index, page := range book.pages {
        label := page.tab

        if label == "" {
            label = page.status
        }

        id := index + firstBookPage
        items[index] = Menu{ID: id, Label: label}

        if id == book.active {
            items[index].attributes = miaChecked
        }
    }

    at := m.menuSurfacePoint(book.handle, x, y)
    m.Context = &ContextMenu{
        Handle:   book.handle,
        Owner:    book.handle,
        X:        at.X,
        Y:        at.Y,
        Items:    items,
        pageBook: book,
    }

    return pmTrue
}

// endContext retires the active menu and queues its owner's notification
// before any selected command can replace the view that opened it.
func (m *Machine) endContext() *ContextMenu {
    c := m.Context

    if c != nil {
        m.Context = nil

        if c.pageBook == nil {
            m.post(event{c.Owner, wmMenuEnd, m.windowID(c.Handle), c.Handle})
        }
    }

    return c
}

// DismissContext lets PMApp release the popup and remove its highlighting.
// It returns any guest error during menu teardown.
func (m *Machine) DismissContext() error {
    if m.endContext() != nil {
        return m.Run()
    }

    return nil
}

// contextCommand resolves a leaf or cascade default while the menu is
// still loaded. PM finishes tracking before dispatching WM_COMMAND.
// It returns any guest error while closing the menu or processing the command.
func (m *Machine) contextCommand(id int) error {
    c := m.endContext()

    if c == nil {
        return nil
    }

    if sub, i := findMenuItem(&c.Items, id, true); i >= 0 {
        item := (*sub)[i]

        if item.DefaultID != 0 && item.attributes & miaDisabled == 0 {
            if sub, i := findMenuItem(&item.Children, item.DefaultID, false); i >= 0 {
                item = (*sub)[i]
                id = item.ID
            }
        }

        if len(item.Children) == 0 && item.Label != "" && item.attributes & miaDisabled == 0 {
            if c.pageBook == nil {
                m.post(event{c.Owner, item.message(), id, cmdSrcMenu})
            } else if m.books[c.Owner] == c.pageBook {
                m.bookMessage(c.pageBook, bkmTurnToPage, id, unusedParam)
            }
        }
    }

    return m.Run()
}
