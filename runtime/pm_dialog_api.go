package pm

// didOK and didCancel are the standard dialog command identifiers.
// A pushbutton can also complete a modal dialog with a custom command.
const (
    didOK       = 1      // DID_OK
    didCancel   = 2      // DID_CANCEL
    dialogError = 0xffff // DID_ERROR
)
