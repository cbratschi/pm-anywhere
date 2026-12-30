package pm

import "testing"

// socketBindings records the ABI independently of the runtime catalog.
// C spellings differ from Go names, send is also an internal PM method,
// and several SO32DLL calls use a different sockaddr layout. Check both
// the exact IBM import-library symbol and the selected Go method.
var socketBindings = map[string]struct {
    symbol string
    method string
}{
    "SO32DLL.1":  {"accept", "denyInbound"},
    "SO32DLL.2":  {"bind", "denyInbound"},
    "SO32DLL.3":  {"connect", "legacyConnect"},
    "SO32DLL.4":  {"gethostid", "getHostID"},
    "SO32DLL.5":  {"getpeername", "legacyPeerName"},
    "SO32DLL.6":  {"getsockname", "legacySocketName"},
    "SO32DLL.7":  {"getsockopt", "getSocketOption"},
    "SO32DLL.8":  {"ioctl", "socketIOCtl"},
    "SO32DLL.9":  {"listen", "denyInbound"},
    "SO32DLL.10": {"recv", "socketReceive"},
    "SO32DLL.11": {"recvfrom", "legacyRecvFrom"},
    "SO32DLL.12": {"select", "arraySelect"},
    "SO32DLL.13": {"send", "socketSend"},
    "SO32DLL.14": {"sendto", "legacySendTo"},
    "SO32DLL.15": {"setsockopt", "setSocketOption"},
    "SO32DLL.16": {"socket", "openSocket"},
    "SO32DLL.17": {"soclose", "closeSocket"},
    "SO32DLL.20": {"sock_errno", "socketErrno"},
    "SO32DLL.25": {"shutdown", "shutdownSocket"},
    "SO32DLL.26": {"sock_init", "socketInit"},
    "SO32DLL.27": {"addsockettolist", "addSocketToList"},
    "SO32DLL.28": {"removesocketfromlist", "removeSocketFromList"},
    "SO32DLL.30": {"psock_errno", "printSocketError"},

    "TCP32DLL.2":  {"gettimeofday", "gettimeofday"},
    "TCP32DLL.3":  {"lswap", "swapNetworkLong"},
    "TCP32DLL.4":  {"bswap", "swapNetworkShort"},
    "TCP32DLL.5":  {"inet_addr", "inetAddr"},
    "TCP32DLL.10": {"inet_ntoa", "inetNtoa"},
    "TCP32DLL.11": {"gethostbyname", "getHostByName"},
    "TCP32DLL.12": {"gethostbyaddr", "getHostByAddr"},
    "TCP32DLL.13": {"getnetbyname", "getNetByName"},
    "TCP32DLL.14": {"getnetbyaddr", "getNetByAddr"},
    "TCP32DLL.21": {"getprotobyname", "getProtoByName"},
    "TCP32DLL.22": {"getprotobynumber", "getProtoByNumber"},
    "TCP32DLL.23": {"getservbyport", "getServByPort"},
    "TCP32DLL.24": {"getservbyname", "getServByName"},
    "TCP32DLL.42": {"h_errno", "hostErrnoAddress"},
    "TCP32DLL.44": {"gethostname", "getHostName"},
    "TCP32DLL.51": {"tcp_h_errno", "hostErrno"},

    "TCPIP32.1":   {"accept", "denyInbound"},
    "TCPIP32.2":   {"bind", "denyInbound"},
    "TCPIP32.3":   {"connect", "connect"},
    "TCPIP32.4":   {"gethostid", "getHostID"},
    "TCPIP32.5":   {"getpeername", "peerName"},
    "TCPIP32.6":   {"getsockname", "socketName"},
    "TCPIP32.7":   {"getsockopt", "getSocketOption"},
    "TCPIP32.8":   {"ioctl", "socketIOCtl"},
    "TCPIP32.9":   {"listen", "denyInbound"},
    "TCPIP32.10":  {"recv", "socketReceive"},
    "TCPIP32.11":  {"recvfrom", "recvfrom"},
    "TCPIP32.12":  {"os2_select", "arraySelect"},
    "TCPIP32.13":  {"send", "socketSend"},
    "TCPIP32.14":  {"sendto", "sendto"},
    "TCPIP32.15":  {"setsockopt", "setSocketOption"},
    "TCPIP32.16":  {"socket", "openSocket"},
    "TCPIP32.17":  {"soclose", "closeSocket"},
    "TCPIP32.20":  {"sock_errno", "socketErrno"},
    "TCPIP32.25":  {"shutdown", "shutdownSocket"},
    "TCPIP32.26":  {"sock_init", "socketInit"},
    "TCPIP32.27":  {"addsockettolist", "addSocketToList"},
    "TCPIP32.28":  {"removesocketfromlist", "removeSocketFromList"},
    "TCPIP32.30":  {"psock_errno", "printSocketError"},
    "TCPIP32.102": {"gettimeofday", "gettimeofday"},
    "TCPIP32.105": {"inet_addr", "inetAddr"},
    "TCPIP32.110": {"inet_ntoa", "inetNtoa"},
    "TCPIP32.111": {"gethostbyname", "getHostByName"},
    "TCPIP32.112": {"gethostbyaddr", "getHostByAddr"},
    "TCPIP32.113": {"getnetbyname", "getNetByName"},
    "TCPIP32.114": {"getnetbyaddr", "getNetByAddr"},
    "TCPIP32.121": {"getprotobyname", "getProtoByName"},
    "TCPIP32.122": {"getprotobynumber", "getProtoByNumber"},
    "TCPIP32.123": {"getservbyport", "getServByPort"},
    "TCPIP32.124": {"getservbyname", "getServByName"},
    "TCPIP32.144": {"gethostname", "getHostName"},
    "TCPIP32.151": {"tcp_h_errno1", "hostErrno"},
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
