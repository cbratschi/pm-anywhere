package workspace

import (
    "strings"
    "syscall"
)

// checkHostAccess leaves Linux ACL and capability checks to the attribute
// namespace filter. Both are represented by extended attributes.
func checkHostAccess(_ int, _ *syscall.Stat_t) error {
    return nil
}

// copyableAttribute permits ordinary Linux user attributes. ACLs, security
// labels and file capabilities require dedicated host handling.
func copyableAttribute(name string) bool {
    return strings.HasPrefix(name, "user.")
}
