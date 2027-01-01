program PMHTTP;
{$PMTYPE PM}
{$H-} { Bound URL and line processing to Pascal short strings. }

{ PM HTTP 1.0. Use the original OS/2 TCPIP32 ABI. Only the PM thread
  touches controls. One worker owns the request until it posts Finished. }

uses
    PMApp, Strings, OS2Def, OS2Base, OS2PMApi;

const
    AppTitle = 'PM HTTP 1.0';
    ExampleURL = 'http://info.cern.ch/';
    PurposeText = 'Read public HTTP pages through OS/2 TCP/IP. Double-click a > link to open it. ' +
        'Leave Proxy empty for a direct connection or enter host:port. ' +
        'HTTP is unencrypted. Never enter private data.';
    Hint = 'Enter an HTTP address and choose Go. Double-click a > link to follow it.';
    HttpPrefix = 'http://';
    CRLF = #13#10;
    NoResource = 0;
    NoParameter = 0;
    Handled = 0;
    Finished = wm_User + 1;
    IdAddress = 101;
    IdProxy = 102;
    IdPage = 103;
    IdStatus = 104;
    IdAddressLabel = 105;
    IdProxyLabel = 106;
    IdGo = 201;
    IdBack = 202;
    IdHelp = 203;

    { PM pels, measured from the lower left of the client. }
    Origin = 0;
    Sides = 2;
    Edge = 10;
    Gap = 6;
    LabelWidth = 56;
    ButtonWidth = 72;
    ButtonHeight = 26;
    EditHeight = 22;
    StatusHeight = 18;
    PageWidth = 580;
    PageHeight = 296;
    PageY = Edge + StatusHeight + Gap;
    ProxyY = PageY + PageHeight + Gap;
    AddressY = ProxyY + ButtonHeight + Gap;
    EditX = Edge + LabelWidth + Gap;
    EditInset = (ButtonHeight - EditHeight) div Sides;
    ActionX = Edge + PageWidth - ButtonWidth;
    ClientWidth = Sides * Edge + PageWidth;
    ClientHeight = AddressY + ButtonHeight + Edge;

    { Network-order fields from the OS/2 Toolkit's netinet/in.h. }
    AFInet = 2;
    SockStream = 1;
    DefaultProtocol = 0;
    NoFlags = 0;
    SockError = -1;
    SockDenied = 10013; { SOCEACCES }
    DefaultPort = 80;
    LastPort = 65535;
    AddressBytes = 4;
    ReservedBytes = 8;
    StackBytes = 64 * 1024; { Worker stack. The response lives in static storage. }
    ResponseLimit = 32 * 1024; { Includes headers. }
    URLLimit = 208; { Leave room for GET and the HTTP version in one short string. }
    TextLimit = 254;
    LineLimit = 84;
    RowLimit = 256;
    HistoryLimit = 16; { Previous addresses in this session only. }
    FirstRow = 0;
    NoLink = 0; { List item handles index the link table from one. }

type
    TBuffer = array[0..TextLimit] of Char;
    TEndpoint = record
        Host, Authority, Path: String;
        Port: Word;
    end;

    TSocketAddress = packed record
        Size, Family: Byte;
        Port: Word;
        Address: LongInt;
        Reserved: array[1..ReservedBytes] of Byte;
    end;

    PAddress = ^LongInt;
    PAddressList = ^PAddress;
    PHost = ^THost;
    THost = packed record
        Name: PChar;
        Aliases: Pointer;
        Family, AddressSize: LongInt;
        Addresses: PAddressList;
    end;

    TRequest = record
        Window: HWnd;
        URL, Proxy, Error: String;
        Size: LongInt;
        Data: array[1..ResponseLimit] of Char;
    end;

    PRequest = ^TRequest;

    PAddressField = ^TAddressField;
    TAddressField = object(TEntryField)
        function Value: String;
        procedure Display(Text: String);
    end;

    PAction = ^TAction;
    TAction = object(TButton)
        constructor InitAction(Owner: PWindowsObject; Id, Y: LongInt; Caption: PChar);
    end;

    PLine = ^TLine;
    TLine = object(TStatic)
        procedure Display(Text: String);
    end;

    PPage = ^TPage;
    TPage = object(TListBox)
        constructor InitPage(Owner: PWindowsObject);
        procedure AddRow(Text, Link: String);
        procedure Render;
        function Target: String;
    end;

    PBrowser = ^TBrowser;
    TBrowser = object(TWindow)
        Address, Proxy: PAddressField;
        Go, Back: PAction;
        Page: PPage;
        StatusLine: PLine;
        CurrentURL, Summary: String;
        History: array[1..HistoryLimit] of String[URLLimit];
        HistoryCount: LongInt;
        Busy, Returning: Boolean;

        procedure SetupWindow; virtual;
        procedure Paint(PS: HPS; var R: RectL); virtual;
        procedure Navigate(URL: String; GoingBack: Boolean);
        procedure Remember;
        procedure WMCommand(var Msg: TMessage); virtual wm_First + wm_Command;
        procedure WMControl(var Msg: TMessage); virtual wm_First + wm_Control;
        procedure WMDone(var Msg: TMessage); virtual wm_First + Finished;
        procedure WMHelp(var Msg: TMessage); virtual wm_First + wm_Help;
    end;

    PBrowserFrame = ^TBrowserFrame;
    TBrowserFrame = object(TFrameWindow)
        constructor Init;
        procedure InitClientWindow; virtual;
    end;

    TBrowserApp = object(TApplication)
        procedure InitMainWindow; virtual;
    end;

var
    App: TBrowserApp;
    Job: TRequest;
    Links: array[1..RowLimit] of String[URLLimit];
    LinkCount: LongInt;

{ Flat 32-bit IBM TCPIP32 exports. Addresses and socket lengths are
  passed as 32-bit arguments. An IPv4 port is a network-order USHORT. }
function SockInit: LongInt; cdecl; external 'TCPIP32' index 26;
function SockErrno: LongInt; cdecl; external 'TCPIP32' index 20;
function SockCreate(Family, Kind, Protocol: LongInt): LongInt; cdecl; external 'TCPIP32' index 16;
function SockClose(FD: LongInt): LongInt; cdecl; external 'TCPIP32' index 17;
function SockConnect(FD: LongInt; Addr: Pointer; Size: LongInt): LongInt; cdecl; external 'TCPIP32' index 3;
function SockSend(
    FD: LongInt;
    Data: Pointer;
    Size, Flags: LongInt
): LongInt; cdecl; external 'TCPIP32' index 13;
function SockRead(
    FD: LongInt;
    Data: Pointer;
    Size, Flags: LongInt
): LongInt; cdecl; external 'TCPIP32' index 10;
function HostByName(Name: PChar): PHost; cdecl; external 'TCPIP32' index 111;
function NetworkPort(Port: LongInt): Word; cdecl; external 'TCPIP32' index 205;

function Number(Value: LongInt): String;
var
    S: String;
begin
    Str(Value, S);

    Number := S;
end;

function Lower(S: String): String;
var
    I: LongInt;
begin
    for I := 1 to Length(S) do
        if S[I] in ['A'..'Z'] then
            S[I] := Chr(Ord(S[I]) + Ord('a') - Ord('A'));

    Lower := S;
end;

{ Reject credentials, control characters and malformed ports before
  building the request line. A proxy is a host:port, never a URL. }
function ParseEndpoint(S: String; IsProxy: Boolean; var Endpoint: TEndpoint): Boolean;
var
    I, Split, PortNumber, Code: LongInt;
    PortText: String;
begin
    ParseEndpoint := False;

    if (S = '') or (Length(S) > URLLimit) then
        Exit;

    for I := 1 to Length(S) do
        if (S[I] <= ' ') or (S[I] > '~') or (S[I] = '\') then
            Exit;

    Endpoint.Path := '/';

    if not IsProxy then
    begin
        if Lower(Copy(S, 1, Length(HttpPrefix))) <> HttpPrefix then
            Exit;

        Delete(S, 1, Length(HttpPrefix));

        I := 1;

        while (I <= Length(S)) and not (S[I] in ['/', '?']) do
            Inc(I);

        if I <= Length(S) then
        begin
            Endpoint.Path := Copy(S, I, URLLimit);

            if S[I] = '?' then
                Endpoint.Path := '/' + Endpoint.Path;

            Delete(S, I, URLLimit);
        end;
    end;

    Endpoint.Authority := S;
    Endpoint.Port := DefaultPort;
    Split := Pos(':', S);

    if Split <> 0 then
    begin
        PortText := Copy(S, Split + 1, URLLimit);

        if PortText = '' then
            Exit;

        for I := 1 to Length(PortText) do
            if not (PortText[I] in ['0'..'9']) then
                Exit;

        Val(PortText, PortNumber, Code);

        if (Code <> 0) or (PortNumber < 1) or (PortNumber > LastPort) then
            Exit;

        Endpoint.Port := PortNumber;

        Delete(S, Split, URLLimit);
    end
    else if IsProxy then
        Exit;

    if S = '' then
        Exit;

    for I := 1 to Length(S) do
        if not (S[I] in ['a'..'z', 'A'..'Z', '0'..'9', '.', '-']) then
            Exit;

    Endpoint.Host := S;
    ParseEndpoint := True;
end;

function SocketMessage(Action: String): String;
var
    Code: LongInt;
begin
    Code := SockErrno;

    if Code = SockDenied then
        SocketMessage := 'Access denied. Public sites require a native launch with -internet.'
    else
        SocketMessage := Action + ' failed (OS/2 socket error ' + Number(Code) + ').';
end;

function SendText(FD: LongInt; S: String): Boolean;
var
    I, Count: LongInt;
begin
    SendText := False;
    I := 1;

    while I <= Length(S) do
    begin
        Count := SockSend(FD, @S[I], Length(S) - I + 1, NoFlags);

        if Count <= 0 then
            Exit;

        Inc(I, Count);
    end;

    SendText := True;
end;

procedure Exchange(var Request: TRequest; FD: LongInt; var Peer: TSocketAddress; Target, Authority: String);
var
    Count: LongInt;
begin
    if SockConnect(FD, @Peer, SizeOf(Peer)) = SockError then
    begin
        Request.Error := SocketMessage('Connect');

        Exit;
    end;

    if not SendText(FD, 'GET ' + Target + ' HTTP/1.0' + CRLF) or
        not SendText(FD, 'Host: ' + Authority + CRLF) or
        not SendText(
            FD,
            'User-Agent: PMHTTP/1.0 (OS/2)' + CRLF + 'Accept: text/html, text/plain' + CRLF +
                'Connection: close' + CRLF + CRLF
        ) then
    begin
        Request.Error := SocketMessage('Send');

        Exit;
    end;

    while Request.Size < ResponseLimit do
    begin
        Count := SockRead(FD, @Request.Data[Request.Size + 1], ResponseLimit - Request.Size, NoFlags);

        if Count = SockError then
        begin
            Request.Error := SocketMessage('Read');

            Exit;
        end;

        if Count = 0 then
            Break;

        Inc(Request.Size, Count);
    end;

    if Request.Size = 0 then
        Request.Error := 'No response from the HTTP server.';
end;

procedure Fetch(var Request: TRequest);
var
    Site, Server: TEndpoint;
    Peer: TSocketAddress;
    Target: String;
    Host: PHost;
    Buffer: TBuffer;
    FD: LongInt;
begin
    if not ParseEndpoint(Request.URL, False, Site) then
    begin
        Request.Error := 'Enter an http:// address. HTTPS requires TLS and is not supported.';

        Exit;
    end;

    Server := Site;
    Target := Site.Path;

    if Request.Proxy <> '' then
    begin
        if not ParseEndpoint(Request.Proxy, True, Server) then
        begin
            Request.Error := 'For a proxy, enter host:port or leave the field blank.';

            Exit;
        end;

        Target := Request.URL;
    end;

    if SockInit <> no_Error then
    begin
        Request.Error := SocketMessage('TCP/IP initialization');

        Exit;
    end;

    Host := HostByName(StrPCopy(Buffer, Server.Host));

    if Host = nil then
    begin
        Request.Error := SocketMessage('Name lookup');

        Exit;
    end;

    if (Host^.Family <> AFInet) or
        (Host^.AddressSize <> AddressBytes) or
        (Host^.Addresses = nil) or
        (Host^.Addresses^ = nil) then
    begin
        Request.Error := 'The server has no IPv4 address.';

        Exit;
    end;

    FillChar(Peer, SizeOf(Peer), 0);

    Peer.Size := SizeOf(Peer);
    Peer.Family := AFInet;
    Peer.Port := NetworkPort(Server.Port);
    Peer.Address := Host^.Addresses^^;
    FD := SockCreate(AFInet, SockStream, DefaultProtocol);

    if FD = SockError then
    begin
        Request.Error := SocketMessage('Socket');

        Exit;
    end;

    Exchange(Request, FD, Peer, Target, Site.Authority);
    SockClose(FD);
end;

function ReceivePage(Argument: Pointer): LongInt;
var
    Request: PRequest;
begin
    Request := PRequest(Argument);

    Fetch(Request^);
    WinPostMsg(Request^.Window, Finished, NoParameter, NoParameter);

    ReceivePage := no_Error;
end;

{ Resolve a link against the displayed page. Never substitute HTTP for
  another scheme. Drop fragments because the reader has no anchor index. }
function Resolve(URL, Reference: String): String;
var
    Site: TEndpoint;
    Root, Path: String;
    I: LongInt;
begin
    Resolve := '';
    I := Pos('#', Reference);

    if I <> 0 then
        Delete(Reference, I, TextLimit);

    if (Reference = '') or (Length(Reference) > URLLimit) then
        Exit;

    if Pos('://', Reference) <> 0 then
    begin
        Resolve := Reference;

        Exit;
    end;

    if Copy(Reference, 1, Length('//')) = '//' then
    begin
        if Length(Reference) + Length('http:') <= URLLimit then
            Resolve := 'http:' + Reference;

        Exit;
    end;

    if not ParseEndpoint(URL, False, Site) then
        Exit;

    Root := HttpPrefix + Site.Authority;
    Path := Site.Path;
    I := Pos('?', Path);

    if I <> 0 then
        Delete(Path, I, TextLimit);

    if Reference[1] = '/' then
        Path := ''
    else if Reference[1] <> '?' then
    begin
        if Pos(':', Reference) <> 0 then
            Exit;

        while Path[Length(Path)] <> '/' do
            Delete(Path, Length(Path), 1);

        while Copy(Reference, 1, Length('../')) = '../' do
        begin
            Delete(Reference, 1, Length('../'));

            if Length(Path) > 1 then
                Delete(Path, Length(Path), 1);

            while Path[Length(Path)] <> '/' do
                Delete(Path, Length(Path), 1);
        end;

        if Copy(Reference, 1, Length('./')) = './' then
            Delete(Reference, 1, Length('./'));
    end;

    if Length(Root) + Length(Path) + Length(Reference) <= URLLimit then
        Resolve := Root + Path + Reference;
end;

{ Recognize quoted and unquoted HREF values. Skip other attributes in full. }
function Anchor(Tag: String): String;
var
    I, Start: LongInt;
    Name, Value: String;
    Quote: Char;
begin
    Anchor := '';
    I := 1;

    while I <= Length(Tag) do
    begin
        while (I <= Length(Tag)) and (Tag[I] <= ' ') do
            Inc(I);

        Start := I;

        while (I <= Length(Tag)) and (Tag[I] > ' ') and (Tag[I] <> '=') do
            Inc(I);

        Name := Lower(Copy(Tag, Start, I - Start));

        while (I <= Length(Tag)) and (Tag[I] <= ' ') do
            Inc(I);

        if (I <= Length(Tag)) and (Tag[I] = '=') then
        begin
            Inc(I);

            while (I <= Length(Tag)) and (Tag[I] <= ' ') do
                Inc(I);

            if I > Length(Tag) then
                Exit;

            Quote := #0;

            if Tag[I] in ['"', ''''] then
            begin
                Quote := Tag[I];

                Inc(I);
            end;

            Start := I;

            while (I <= Length(Tag)) and (Tag[I] <> Quote) and ((Quote <> #0) or (Tag[I] > ' ')) do
                Inc(I);

            Value := Copy(Tag, Start, I - Start);

            if (Quote <> #0) and (I > Length(Tag)) then
                Exit;

            Inc(I);

            if Name = 'href' then
            begin
                while Pos('&amp;', Value) <> 0 do
                    Delete(Value, Pos('&amp;', Value) + 1, Length('amp;'));

                Anchor := Resolve(Job.URL, Value);

                Exit;
            end;
        end;
    end;
end;

function TAddressField.Value: String;
var
    Buffer: TBuffer;
begin
    GetText(Buffer, SizeOf(Buffer));

    Value := StrPas(Buffer);
end;

procedure TAddressField.Display(Text: String);
var
    Buffer: TBuffer;
begin
    SetText(StrPCopy(Buffer, Text));
end;

constructor TAction.InitAction(Owner: PWindowsObject; Id, Y: LongInt; Caption: PChar);
begin
    inherited Init(Owner, Id, Caption, ActionX, Y, ButtonWidth, ButtonHeight, Id = IdGo);
end;

procedure TLine.Display(Text: String);
var
    Buffer: TBuffer;
begin
    SetText(StrPCopy(Buffer, Copy(Text, 1, TextLimit)));
end;

constructor TPage.InitPage(Owner: PWindowsObject);
begin
    inherited Init(Owner, IdPage, Edge, PageY, PageWidth, PageHeight);

    Attr.Style := Attr.Style or ls_NoAdjustPos or ls_HorzScroll;
end;

procedure TPage.AddRow(Text, Link: String);
var
    Buffer: TBuffer;
    Index: LongInt;
begin
    if GetCount >= RowLimit then
        Exit;

    if Link <> '' then
        Text := '> ' + Copy(Text, 1, TextLimit - Length('> '));

    Index := SmallInt(AddString(StrPCopy(Buffer, Text)));

    if (Index >= FirstRow) and (Link <> '') and (LinkCount < RowLimit) then
    begin
        Inc(LinkCount);

        Links[LinkCount] := Link;

        SetHandle(LinkCount, Index);
    end;
end;

function TPage.Target: String;
var
    Index, Link: LongInt;
begin
    Target := '';
    Index := GetSelIndex;

    if Index < FirstRow then
        Exit;

    Link := GetHandle(Index);

    if (Link > NoLink) and (Link <= LinkCount) then
        Target := Links[Link];
end;

{ Read one bounded HTTP/1.x response. No page can execute code, load
  subresources, submit a form or start a new connection automatically. }
procedure TPage.Render;
var
    I, Start: LongInt;
    Text, Link, Tag, Name, Hidden, Location: String;
    C: Char;
    Plain, InHeader, Unsupported, Space, AfterLink: Boolean;

    procedure Flush;
    begin
        if Text <> '' then
            AddRow(Text, Link);

        Text := '';
        Space := False;

        if AfterLink then
            Link := '';

        AfterLink := False;
    end;

    { Keep words together. Split only words that exceed a full row. }
    procedure WrapLine;
    var
        Split: LongInt;
    begin
        Split := Length(Text);

        while (Split > 0) and (Text[Split] <> ' ') do
            Dec(Split);

        if Split = 0 then
            Flush
        else
        begin
            AddRow(Copy(Text, 1, Split - 1), Link);
            Delete(Text, 1, Split);
        end;
    end;

    procedure Emit(Value: Char);
    begin
        { Keep punctuation after an anchor on the same clickable row. }
        if AfterLink then
        begin
            if Value <= ' ' then
                Exit;

            if Value in [',', '.', ':', ';', '!', '?', ')', ']'] then
            begin
                if Length(Text) < TextLimit then
                    Text := Text + Value;

                Exit;
            end;

            Flush;
        end;

        if Value <= ' ' then
        begin
            Space := Text <> '';

            Exit;
        end;

        if Space and (Length(Text) + 1 >= LineLimit) then
            Flush;

        if Length(Text) >= LineLimit then
            WrapLine;

        if Space then
            Text := Text + ' ';

        Space := False;
        Text := Text + Value;
    end;

    procedure ReadTag;
    var
        Split: LongInt;
        Truncated: Boolean;
    begin
        Tag := '';
        Truncated := False;

        while (I <= Job.Size) and (Job.Data[I] <> '>') do
        begin
            if Length(Tag) < TextLimit then
                Tag := Tag + Job.Data[I]
            else
                Truncated := True;

            Inc(I);
        end;

        if I > Job.Size then
            Exit;

        Inc(I);

        Split := 1;

        while (Split <= Length(Tag)) and (Tag[Split] > ' ') do
            Inc(Split);

        Name := Lower(Copy(Tag, 1, Split - 1));

        if Hidden <> '' then
        begin
            if (Name = '/' + Hidden) or ((Hidden = 'head') and (Name = 'body')) then
                Hidden := '';

            Exit;
        end;

        if (Name = 'script') or (Name = 'style') or (Name = 'head') then
            Hidden := Name
        else if Name = 'a' then
        begin
            Flush;

            Link := '';

            if not Truncated then
                Link := Anchor(Tag);
        end
        else if Name = '/a' then
        begin
            if Text = '' then
                Link := '';

            AfterLink := Link <> '';
        end
        else if (Name = 'p') or
            (Name = '/p') or
            (Name = 'br') or
            (Name = 'br/') or
            (Name = 'li') or
            (Name = 'div') or
            (Name = '/div') or
            (Name = 'tr') or
            (Pos('h', Name) = 1) or
            (Pos('/h', Name) = 1) then
            Flush;
    end;

    procedure ReadEntity;
    const
        EntityLimit = 6; { Bound the name scan. The semicolon is checked separately. }

    var
        J: LongInt;
        Entity: String;
    begin
        J := I;
        Entity := '';

        while (J <= Job.Size) and (Length(Entity) < EntityLimit) and (Job.Data[J] <> ';') do
        begin
            Entity := Entity + Job.Data[J];

            Inc(J);
        end;

        if (J > Job.Size) or (Job.Data[J] <> ';') then
        begin
            Emit('&');

            Exit;
        end;

        if Entity = 'amp' then
            Emit('&')
        else if Entity = 'lt' then
            Emit('<')
        else if Entity = 'gt' then
            Emit('>')
        else if Entity = 'quot' then
            Emit('"')
        else if Entity = 'nbsp' then
            Emit(' ')
        else if (Entity = '#39') or (Entity = 'apos') then
            Emit('''')
        else
        begin
            Emit('&');

            Exit;
        end;

        I := J + 1;
    end;

begin
    ClearList;
    SetAddPos(lit_End);

    LinkCount := NoLink;
    Plain := False;
    Unsupported := False;
    Location := '';
    InHeader := True;
    I := 1;

    while (I <= Job.Size) and InHeader do
    begin
        Text := '';
        Start := I;

        while (I <= Job.Size) and (Job.Data[I] <> #10) do
        begin
            if (Job.Data[I] >= ' ') and (Length(Text) < TextLimit) then
                Text := Text + Job.Data[I];

            Inc(I);
        end;

        Inc(I);

        Name := Lower(Text);

        if Start = 1 then
        begin
            if Pos('http/', Name) <> 1 then
            begin
                AddRow('Invalid HTTP response.', '');

                Exit;
            end;

            AddRow(Text, '');
        end
        else if Text = '' then
            InHeader := False
        else if Pos('location:', Name) = 1 then
        begin
            Delete(Text, 1, Length('location:'));

            while (Text <> '') and (Text[1] = ' ') do
                Delete(Text, 1, 1);

            Location := Resolve(Job.URL, Text);
        end
        else if Pos('content-type:', Name) = 1 then
        begin
            Plain := Pos('text/plain', Name) <> 0;

            if not Plain and (Pos('text/html', Name) = 0) then
                Unsupported := True;
        end
        else if (Pos('transfer-encoding:', Name) = 1) or (Pos('content-encoding:', Name) = 1) then
            Unsupported := True;
    end;

    if Location <> '' then
        AddRow(Location, Location);

    if InHeader or Unsupported then
    begin
        AddRow('Only uncompressed HTTP/1.0 text and HTML are supported.', '');

        Exit;
    end;

    Text := '';
    Hidden := '';
    Link := '';
    Space := False;
    AfterLink := False;

    while I <= Job.Size do
    begin
        C := Job.Data[I];

        Inc(I);

        if Plain and (C = #10) then
            Flush
        else if not Plain and (C = '<') then
            ReadTag
        else if Hidden = '' then
        begin
            if not Plain and (C = '&') then
                ReadEntity
            else
                Emit(C);
        end;
    end;

    Flush;
end;

procedure TBrowser.SetupWindow;
var
    Caption: PLine;
    Help: PHelpButton;
begin
    New(
        Caption,
        Init(
            @Self,
            IdAddressLabel,
            'Address',
            Edge,
            AddressY + EditInset,
            LabelWidth,
            EditHeight,
            TextLimit
        )
    );

    Address := New(
        PAddressField,
        Init(
            @Self,
            IdAddress,
            ExampleURL,
            EditX,
            AddressY + EditInset,
            ActionX - EditX - Gap,
            EditHeight,
            URLLimit
        )
    );
    Go := New(PAction, InitAction(@Self, IdGo, AddressY, '~Go'));

    New(
        Caption,
        Init(@Self, IdProxyLabel, 'Proxy', Edge, ProxyY + EditInset, LabelWidth, EditHeight, TextLimit)
    );

    Proxy := New(
        PAddressField,
        Init(@Self, IdProxy, nil, EditX, ProxyY + EditInset, ActionX - EditX - Gap, EditHeight, URLLimit)
    );
    Back := New(PAction, InitAction(@Self, IdBack, ProxyY, '~Back'));
    Page := New(PPage, InitPage(@Self));
    StatusLine := New(
        PLine,
        Init(@Self, IdStatus, nil, Edge, Edge, ActionX - Edge - Gap, StatusHeight, TextLimit)
    );

    New(Help, Init(@Self, IdHelp, '~Help', ActionX, Edge - EditInset, ButtonWidth, ButtonHeight));
    inherited SetupWindow;

    Busy := False;
    CurrentURL := '';
    HistoryCount := 0;

    Back^.Disable;

    Summary := 'Ready. No network request has been sent.';

    StatusLine^.Display(Summary);
    Page^.AddRow(Hint, '');
    Page^.AddRow('For direct access, leave Proxy empty. For an HTTP proxy, use host:port.', '');
    Page^.AddRow('Public pages only. HTTP sends requests and responses in clear text.', '');
end;

procedure TBrowser.Paint(PS: HPS; var R: RectL);
begin
    WinFillRect(PS, R, sysclr_DialogBackground);
end;

procedure TBrowser.Navigate(URL: String; GoingBack: Boolean);
var
    Id: TID;
    Fragment: LongInt;
begin
    if Busy then
        Exit;

    Fragment := Pos('#', URL);

    if Fragment <> 0 then
        Delete(URL, Fragment, TextLimit);

    Job.URL := URL;
    Job.Proxy := Proxy^.Value;
    Job.Window := HWindow;
    Job.Error := '';
    Job.Size := 0;
    Returning := GoingBack;
    Busy := True;

    if BeginThread(nil, StackBytes, ReceivePage, @Job, create_Ready, Id) <> no_Error then
    begin
        Busy := False;

        StatusLine^.Display('Could not start the network thread.');

        Exit;
    end;

    Address^.Display(URL);
    Address^.Disable;
    Proxy^.Disable;
    Go^.Disable;
    Back^.Disable;
    StatusLine^.Display('Loading...');
end;

{ Commit history only after a response. Back never pushes its origin. }
procedure TBrowser.Remember;
var
    I: LongInt;
begin
    if Returning then
        Dec(HistoryCount)
    else if (CurrentURL <> '') and (CurrentURL <> Job.URL) then
    begin
        if HistoryCount = HistoryLimit then
        begin
            for I := 2 to HistoryLimit do
                History[I - 1] := History[I];

            Dec(HistoryCount);
        end;

        Inc(HistoryCount);

        History[HistoryCount] := CurrentURL;
    end;

    CurrentURL := Job.URL;
end;

procedure TBrowser.WMDone(var Msg: TMessage);
begin
    if not Busy then
        Exit;

    if Job.Error = '' then
    begin
        Remember;
        Page^.DisableUpdate;
        Page^.Render;
        Page^.EnableUpdate;
        Page^.RedrawAll;

        Summary := Number(Job.Size) + ' bytes, ' + Number(LinkCount) + ' link';

        if LinkCount <> 1 then
            Summary := Summary + 's';

        if (Job.Size = ResponseLimit) or (Page^.GetCount >= RowLimit) then
            Summary := Summary + '  (preview limit reached)';
    end
    else
        Summary := Job.Error;

    StatusLine^.Display(Summary);

    Busy := False;

    Address^.Enable;
    Proxy^.Enable;
    Go^.Enable;

    if HistoryCount > 0 then
        Back^.Enable;

    Msg.Result := Handled;
end;

procedure TBrowser.WMCommand(var Msg: TMessage);
begin
    case Msg.Param1Lo of
        IdGo:
            Navigate(Address^.Value, False);

        IdBack:
            if HistoryCount > 0 then
                Navigate(History[HistoryCount], True);
            else
                inherited WMCommand(Msg);
    end;
end;

procedure TBrowser.WMControl(var Msg: TMessage);
var
    Link: String;
begin
    if (Msg.Param1Lo = IdPage) and not Busy and (Msg.Param1Hi in [ln_Select, ln_Enter]) then
    begin
        Link := Page^.Target;

        if Link = '' then
            StatusLine^.Display(Summary)
        else if Msg.Param1Hi = ln_Enter then
            Navigate(Link, False)
        else
            StatusLine^.Display(Link);
    end
    else
        inherited WMControl(Msg);
end;

procedure TBrowser.WMHelp(var Msg: TMessage);
begin
    ShowMessage(HWindow, PurposeText, AppTitle);

    Msg.Result := Handled;
end;

constructor TBrowserFrame.Init;
begin
    inherited Init(nil, AppTitle);

    Attr.ID := NoResource;
    flCreate := fcf_TitleBar or fcf_SysMenu or fcf_DlgBorder;
    Attr.X := Origin;
    Attr.Y := Origin;
    Attr.W := ClientWidth + Sides * WinQuerySysValue(hwnd_Desktop, sv_CxDlgFrame);
    Attr.H := ClientHeight + Sides * WinQuerySysValue(hwnd_Desktop, sv_CyDlgFrame) +
        WinQuerySysValue(hwnd_Desktop, sv_CyTitleBar);
end;

procedure TBrowserFrame.InitClientWindow;
begin
    ClientWnd := New(PBrowser, Init(@Self, nil));
end;

procedure TBrowserApp.InitMainWindow;
begin
    MainWindow := New(PBrowserFrame, Init);
end;

begin
    App.Init(AppTitle);
    App.Run;
    App.Done;
end.
