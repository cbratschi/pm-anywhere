package desktop

// renderTool mirrors the guest's modeless frame on a nonmodal host window.
// Reuse its image and position while the document owns mouse capture.
func (w *window) renderTool() {
    if tool := w.guest.FloatingWindow(); tool != nil {
        if screen := tool.Image(w.dpi); screen != nil {
            wrapper := call("showTool", num(tool.Handle), tool.Title, photo(screen))

            if wrapper != "" {
                attachTool(wrapper)
            }

            return
        }
    }

    call("hideTool")
}
