package pm

import (
    "fmt"
    "iter"
    "slices"
)

// liveDesktop owns one installed system's running PM processes. The host
// dispatches one guest at a time, just as it does for multiple PM frames.
// No global registry or host path identifies a desktop.
type liveDesktop struct {
    volume    *Drive
    members   []*Machine // Back to front, including suspended programs.
    lastPID   int
    clipboard desktopClipboard
    pending   desktopSwitch // The host accepts a switch only between guest calls.
}

// firstDesktopPID leaves the low IDs to the root and its command tools.
// PIDs are never reused while another member can hold a reference to them.
const firstDesktopPID = 16

// StartDesktopProgram starts a registered object on a live desktop owned
// by d. The host serializes calls to its machines and keeps the drive open
// until the last member exits. Ordinary Workplace launches stay separate.
func (d *Drive) StartDesktopProgram(key, document string) (*Machine, WorkplaceProgram, error) {
    m, row, err := d.StartWorkplaceProgram(key, document)

    if err != nil {
        return nil, row, err
    }

    if err := d.joinDesktop(m, nullHandle); err != nil {
        m.Close()

        return nil, row, err
    }

    return m, row, nil
}

// joinDesktop attaches a freshly loaded process to its own boot volume
// before executing guest code. The caller must close the machine on failure.
func (d *Drive) joinDesktop(m *Machine, parent int) error {
    if d.desktop == nil {
        d.desktop = &liveDesktop{volume: d, lastPID: firstDesktopPID - 1}
    }

    desk := d.desktop

    if len(desk.members) >= MaxSessions {
        return fmt.Errorf("the shared desktop has reached its limit of %d programs", MaxSessions)
    }

    if desk.lastPID >= maxDesktopPID {
        return fmt.Errorf("the shared desktop exhausted its process identifiers")
    }

    if d.placements == nil {
        d.placements = make(map[placementKey]windowPlacement)
    }

    desk.lastPID++

    pid := desk.lastPID
    m.Drive.placements = d.placements
    m.Drive.borrowed = true
    m.Drive.desktop = desk
    m.desktop = desk
    m.desktopPID = pid

    m.words(pib, pid, parent)
    m.refreshLocalInfo()

    desk.members = append(desk.members, m)

    return nil
}

// DesktopPID identifies a process inside its own live desktop. A private
// guest or departed process has no desktop identifier.
func (m *Machine) DesktopPID() int {
    return m.desktopPID
}

// DesktopDrive returns the shared volume for a running Workplace guest.
// Private launches have no route to the volume. The host owns its lifetime.
func (m *Machine) DesktopDrive() *Drive {
    if m.desktop == nil {
        return nil
    }

    return m.desktop.volume
}

// LeaveDesktop removes a closed program from discovery even if its host
// keeps the root machine until the last child closes. Release private file
// sharing locks at the same point. Both operations are safe to repeat.
func (m *Machine) LeaveDesktop() {
    if m.Drive != nil {
        delete(m.Drive.peers, m.Drive)
    }

    desk := m.desktop

    if desk == nil {
        return
    }

    for len(m.observer.frames) > 0 {
        m.observeFrame(m.observer.frames[0], destroy)
    }

    m.observer = desktopObserver{}

    m.detachClipboard()
    m.detachDesktopIcons()

    if desk.pending.target == m {
        desk.pending = desktopSwitch{}
    }

    if index := slices.Index(desk.members, m); index >= 0 {
        desk.members = slices.Delete(desk.members, index, index + 1)
    }

    m.desktop = nil
    m.desktopPID = nullHandle
    m.Drive.desktop = nil

    if len(desk.members) == 0 {
        desk.volume.desktop = nil
    }
}

// processViews visits each active view of this volume once. All views
// share file contents and host-selected mount access, never a handle table.
func (d *Drive) processViews() iter.Seq[*Drive] {
    return func(yield func(*Drive) bool) {
        if !yield(d) {
            return
        }

        for peer := range d.peers {
            if peer != d && !yield(peer) {
                return
            }
        }

        if d.desktop == nil {
            return
        }

        if volume := d.desktop.volume; volume != d && !yield(volume) {
            return
        }

        for _, peer := range d.desktop.members {
            if peer.Drive != d && !peer.Stopped() && !yield(peer.Drive) {
                return
            }
        }
    }
}

// openFiles visits open descriptions on every process sharing this volume.
// The actual handles, positions and working directories stay process-local.
func (d *Drive) openFiles() iter.Seq[*file] {
    return func(yield func(*file) bool) {
        for view := range d.processViews() {
            for _, f := range view.handles {
                if !yield(f) {
                    return
                }
            }
        }
    }
}

// deniesAccess compares OPEN_SHARE_* with the other open's requested
// access. Internal file readers without a sharing mode do not deny access.
func deniesAccess(mode, other int) bool {
    switch mode & openShareMask {
        case openShareDenyReadWrite:
            return true

        case openShareDenyWrite:
            return other & openAccessMask != openAccessReadOnly

        case openShareDenyRead:
            return other & openAccessMask != openAccessWriteOnly
    }

    return false
}
