package desktop

// renderTool mirrors the guest's modeless frame on a nonmodal host window.
// Reuse its image and position while the document owns mouse capture.
func (w *window) renderTool() {
    if tool := w.guest.FloatingWindow(); tool != nil {
        if screen := tool.Image(w.dpi); screen != nil {
            if w.Theme == "native" {
                //modeless tools still own a PM caption when the document uses host chrome
                prepareCaption(w.Theme, w.dpi)
            }

            wrapper := call("showTool", num(tool.Handle), tool.Title, photo(screen), num(tool.Left), num(tool.Top))

            if wrapper != "" {
                attachTool(wrapper)
            }

            return
        }
    }

    call("hideTool")
}
