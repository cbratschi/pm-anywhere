package pm

import "testing"

// socketBindings records the ABI independently of the runtime catalog.
// C spellings differ from Go names, send is also an internal PM method,
// and three SO32DLL calls use a different sockaddr layout. Check both
// the exact IBM import-library symbol and the selected Go method.
var socketBindings = map[string]struct {
    symbol string
    method string
}{
    "SO32DLL.3":  {"connect", "legacyConnect"},
    "SO32DLL.10": {"recv", "socketReceive"},
    "SO32DLL.11": {"recvfrom", "legacyRecvFrom"},
    "SO32DLL.13": {"send", "socketSend"},
    "SO32DLL.14": {"sendto", "legacySendTo"},
    "SO32DLL.16": {"socket", "openSocket"},
    "SO32DLL.17": {"soclose", "closeSocket"},
    "SO32DLL.20": {"sock_errno", "socketErrno"},
    "SO32DLL.26": {"sock_init", "socketInit"},
    "SO32DLL.30": {"psock_errno", "printSocketError"},

    "TCP32DLL.2":  {"gettimeofday", "gettimeofday"},
    "TCP32DLL.3":  {"lswap", "swapNetworkLong"},
    "TCP32DLL.4":  {"bswap", "swapNetworkShort"},
    "TCP32DLL.5":  {"inet_addr", "inetAddr"},
    "TCP32DLL.10": {"inet_ntoa", "inetNtoa"},
    "TCP32DLL.11": {"gethostbyname", "getHostByName"},
    "TCP32DLL.23": {"getservbyport", "getServByPort"},
    "TCP32DLL.24": {"getservbyname", "getServByName"},

    "TCPIP32.3":   {"connect", "connect"},
    "TCPIP32.10":  {"recv", "socketReceive"},
    "TCPIP32.11":  {"recvfrom", "recvfrom"},
    "TCPIP32.13":  {"send", "socketSend"},
    "TCPIP32.14":  {"sendto", "sendto"},
    "TCPIP32.16":  {"socket", "openSocket"},
    "TCPIP32.17":  {"soclose", "closeSocket"},
    "TCPIP32.20":  {"sock_errno", "socketErrno"},
    "TCPIP32.26":  {"sock_init", "socketInit"},
    "TCPIP32.30":  {"psock_errno", "printSocketError"},
    "TCPIP32.102": {"gettimeofday", "gettimeofday"},
    "TCPIP32.105": {"inet_addr", "inetAddr"},
    "TCPIP32.110": {"inet_ntoa", "inetNtoa"},
    "TCPIP32.111": {"gethostbyname", "getHostByName"},
    "TCPIP32.123": {"getservbyport", "getServByPort"},
    "TCPIP32.124": {"getservbyname", "getServByName"},
    "TCPIP32.203": {"htonl", "swapNetworkLong"},
    "TCPIP32.204": {"ntohl", "swapNetworkLong"},
    "TCPIP32.205": {"htons", "swapNetworkShort"},
    "TCPIP32.206": {"ntohs", "swapNetworkShort"},
}

// TestSocketBindings catches missing exports before TestOrdinalDispatch
// compares each registered symbol and method with its expected binding.
func TestSocketBindings(t *testing.T) {
    for key := range socketBindings {
        if exports.byOrdinal[key] == nil {
            t.Errorf("missing socket binding %s", key)
        }
    }
}
