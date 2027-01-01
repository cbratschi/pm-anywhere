program NetCheck;
{$H-}

{ NetCheck 1.0. Check the OS/2 TCP/IP import libraries without DNS or
  an Internet connection. Run the same program in a VIO session on OS/2. }

uses
    Strings;

const
    AFInet = 2;
    SockDatagram = 2;
    DefaultProtocol = 0;
    Success = 0;
    Failure = -1;
    CheckFailed = 1; { Process exit status for an unsuccessful check. }
    NotSocket = 10038; { SOCENOTSOCK }
    EchoPort = 7; { RFC 862 }
    ExampleIP = '192.0.2.19'; { TEST-NET-1 }
    NetworkIP = $130200C0; { First address byte in the low guest byte. }
    HighBits = LongInt($FEFFFFFF);
    ReversedBits = LongInt($FFFFFFFE); { All but the low bit set. }

type
    PService = ^TService;
    TService = packed record
        Name: PChar;
        Aliases: Pointer;
        Port: LongInt;
        Protocol: PChar;
    end;

{ The old socket and network database DLLs coexist with TCPIP32. }
function SockInit: LongInt; cdecl; external 'SO32DLL' index 26;
function SockCreate(Family, Kind, Protocol: LongInt): LongInt; cdecl; external 'SO32DLL' index 16;
function SockClose(FD: LongInt): LongInt; cdecl; external 'SO32DLL' index 17;
function SockErrno: LongInt; cdecl; external 'SO32DLL' index 20;
function ParseIP(Text: PChar): LongInt; cdecl; external 'TCP32DLL' index 5;
function ServiceByName(Name, Protocol: PChar): PService; cdecl; external 'TCP32DLL' index 24;
function FormatIP(Address: LongInt): PChar; cdecl; external 'TCPIP32' index 110;
function NetworkLong(Value: LongInt): LongInt; cdecl; external 'TCPIP32' index 203;
function HostPort(Value: LongInt): Word; cdecl; external 'TCPIP32' index 206;

{ Fail immediately so a missing function or a bad field cannot go unnoticed. }
procedure Check(Passed: Boolean; TestName: String);
begin
    if not Passed then
    begin
        WriteLn('Failed: ', TestName);

        Halt(CheckFailed);
    end;
end;

var
    Address, FD: LongInt;
    TextIP: PChar;
    Service: PService;

begin
    WriteLn('NetCheck 1.0');
    Check(SockInit = Success, 'sock_init');

    Address := ParseIP(ExampleIP);

    Check(Address = NetworkIP, 'inet_addr');

    TextIP := FormatIP(Address);

    Check(TextIP <> nil, 'inet_ntoa');
    Check(StrPas(TextIP) = ExampleIP, 'IPv4 round trip');
    Check(NetworkLong(HighBits) = ReversedBits, '32-bit network byte order');
    WriteLn('IPv4 and byte order OK');

    Service := ServiceByName('echo', 'udp');

    Check(Service <> nil, 'getservbyname');
    Check(HostPort(Service^.Port) = EchoPort, 'UDP echo service port');
    Check(Service^.Protocol <> nil, 'service protocol pointer');
    Check(StrPas(Service^.Protocol) = 'udp', 'UDP echo protocol');
    WriteLn('Service lookup OK');

    FD := SockCreate(AFInet, SockDatagram, DefaultProtocol);

    Check(FD <> Failure, 'socket');
    Check(SockClose(FD) = Success, 'soclose');
    Check(SockClose(FD) = Failure, 'duplicate close');
    Check(SockErrno = NotSocket, 'sock_errno');
    WriteLn('Socket lifetime OK');
end.
