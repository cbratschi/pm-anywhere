program PMPipe;
{$PMTYPE PM}

{ PM Named Pipes 1.0. GP19 runs both ends in this process. UI100 checks
  the PMApp Help button. Use the same LX executable on each system. }

uses
    PMApp, Strings, OS2Def, OS2Base, OS2PMApi;

const
    AppTitle = 'PM Named Pipes 1.0';
    IdConnections = 101;
    IdMessages = 102;
    IdRepeat = 103;
    IdClose = 104;
    IdHeading = 111;
    IdDetail = 112;
    IdGuide = 113;
    IdTable = 120;
    IdPurpose = 975; { Shared comparison suite Help button. }
    HelpHandled = 0; { WM_HELP returns no data. }
    PurposeText = 'Compare both ends of a local named pipe. Connections shows ' +
        'setup and cleanup. Messages shows a short read and the reply. ' +
        'Save both tables, then choose Repeat to run the test again.';

    { Client dimensions in logical PM pels. Row zero contains the headings. }
    Origin = 0;
    NoResource = 0;
    Sides = 2;
    Edge = 10;
    Gap = 5;
    LineH = 18;
    ButtonW = 106;
    ButtonH = 26;
    ButtonStep = ButtonW + Gap;
    Header = 0;
    RowCount = 16; { Maximum calls recorded on either page of one run. }
    Columns = 6;
    StepW = 34;
    SideW = 58;
    CallW = 141;
    ReturnW = 57;
    CountW = 52;
    DataW = 230;
    Widths: array[1..Columns] of Long = (StepW, SideW, CallW, ReturnW, CountW, DataW);
    InnerW = StepW + SideW + CallW + ReturnW + CountW + DataW + (Columns - 1) * Gap;
    ClientW = InnerW + Sides * Edge;
    GuideY = Edge + ButtonH + Gap;
    HeaderY = GuideY + Gap + (RowCount + 1) * LineH;
    DetailY = HeaderY + LineH + Gap;
    HeadingY = DetailY + LineH;
    ClientH = HeadingY + LineH + Edge;
    CaptionLimit = 127; { Maximum static caption, plus a NUL in the buffer. }

    { One local instance. A process ID suffix keeps simultaneous probes apart.
      Never open a client unless the server confirms one exclusive instance. }
    NamePrefix = '\PIPE\PMA_GP19_';
    ServerSide = 'Server';
    ClientSide = 'Client';
    OneInstance = 1;
    ServerAccess = np_Access_Duplex or np_NoInherit;
    ClientAccess = open_access_ReadWrite or open_share_DenyNone or open_flags_NoInherit;
    OpenExisting = open_action_Open_If_Exists or open_action_Fail_If_New;
    NoFileSize = 0; { DosOpen must never create or resize a file. }
    ReadMode = np_NoWait or np_ReadMode_Message;
    PipeMode = ReadMode or np_Type_Message or OneInstance;
    InfoLevel = 1; { PIPEINFO, followed by the local ASCIIZ name. }
    WaitMS = 10; { Positive, bounded wait only after the server listens again. }

    { CP1 topic 252 orders the two sizes Out, In. BSEDOS.H and OS2BASE.PAS
      label the same arguments In, Out. Record both raw PIPEINFO fields. }
    SizeArg5 = 512;
    SizeArg6 = 2048;
    Request = 'REQUEST';
    Response = 'REPLY';
    Fragment = 3; { Read REQ first, leaving UEST for the next read. }
    PayloadBytes = 16; { Holds either complete test message. }
    MessageHeader = SizeOf(SmallWord); { OS/2 stores a length before the data. }
    CountMarker = $7FFFFFFF; { Distinguish an untouched count from a zero. }
    EmptyField = 0; { Initialize output fields before calling a DOS service. }
    FirstRun = 1;
    FirstPrintable = 32; { Printable ASCII. Skip the PM mnemonic marker. }
    LastPrintable = 126;
    Mnemonic = '~';

type
    TPayload = array[1..PayloadBytes] of Char;
    TPipeBuffer = record
        Info: PipeInfo;
        NameTail: array[1..cchMaxPath] of Char;
    end;

    { Retain both pages. Looking at another table never starts a new test. }
    TReportRow = record
        Step: Long;
        Side, Operation, Code, Count, Data: String[CaptionLimit];
    end;

    TReport = record
        Used: Long;
        Rows: array[1..RowCount] of TReportRow;
    end;

    PAction = ^TAction;
    TAction = object(TButton)
        constructor InitAction(Owner: PWindowsObject; Id: Long; Caption: PChar);
    end;

    PPurpose = ^TPurpose;
    TPurpose = object(THelpButton)
        constructor InitPurpose(Owner: PWindowsObject);
    end;

    PLine = ^TLine;
    TLine = object(TStatic)
        procedure Display(Text: String);
    end;

    PView = ^TView;
    TView = object(TWindow)
        Heading, Detail, Guide: PLine;
        Cells: array[Header..RowCount, 1..Columns] of PLine;
        Reports: array[IdConnections..IdMessages] of TReport;
        CurrentPage: Long;
        RunNumber: ULong;
        PipeName, Outcome: String;

        procedure SetupWindow; virtual;
        procedure Paint(PS: HPS; var Rect: RectL); virtual;
        procedure Log(Page: Long; Side, Operation: String; Code: ULong; Count, Data: String);
        procedure ShowPage(Id: Long);
        procedure RunProbe;
        procedure WMCommand(var Msg: TMessage); virtual wm_First + wm_Command;
        procedure WMPurpose(var Msg: TMessage); virtual wm_First + wm_Help;
    end;

    PViewFrame = ^TViewFrame;
    TViewFrame = object(TFrameWindow)
        constructor Init;
        procedure InitClientWindow; virtual;
    end;

    TPipeApp = object(TApplication)
        procedure InitMainWindow; virtual;
    end;

var
    App: TPipeApp;

function Number(Value: ULong): String;
var
    Text: String;
begin
    Str(Value, Text);

    Number := Text;
end;

function Hex32(Value: ULong): String;
const
    Digits = 2 * SizeOf(ULong); { Two digits per byte. }

var
    Text: array[0..Digits] of Char;
begin
    Hex32 := StrPas(Long2Hex(LongInt(Value), Text));
end;

function CountText(Actual: ULong): String;
begin
    if Actual = CountMarker then
        CountText := '-'
    else
        CountText := Number(Actual);
end;

function PayloadText(var Buf: TPayload; Actual, Capacity: ULong): String;
var
    I: Long;
    Text: String;
    C: Char;
begin
    Text := '';

    if (Actual <= Capacity) and (Actual <= SizeOf(Buf)) then
        for I := 1 to Actual do
        begin
            C := Buf[I];

            if (Ord(C) < FirstPrintable) or (Ord(C) > LastPrintable) or (C = Mnemonic) then
                C := '.';

            Text := Text + C;
        end;

    PayloadText := Text;
end;

constructor TAction.InitAction(Owner: PWindowsObject; Id: Long; Caption: PChar);
begin
    inherited Init(
        Owner,
        Id,
        Caption,
        Edge + (Id - IdConnections) * ButtonStep,
        Edge,
        ButtonW,
        ButtonH,
        False
    );

    Attr.Style := Attr.Style or bs_NoPointerFocus;
end;

constructor TPurpose.InitPurpose(Owner: PWindowsObject);
begin
    inherited Init(Owner, IdPurpose, '~Help', ClientW - Edge - ButtonW, Edge, ButtonW, ButtonH);
end;

procedure TLine.Display(Text: String);
var
    Buffer: array[0..CaptionLimit] of Char;
begin
    SetText(StrPCopy(Buffer, Copy(Text, 1, CaptionLimit)));
end;

procedure TView.Log(Page: Long; Side, Operation: String; Code: ULong; Count, Data: String);
var
    Index: Long;
begin
    if Reports[Page].Used >= RowCount then
    begin
        Outcome := 'Report full. Save this screen and close the probe.';

        Exit;
    end;

    Inc(Reports[Page].Used);

    Index := Reports[Page].Used;
    Reports[Page].Rows[Index].Step := Reports[IdConnections].Used + Reports[IdMessages].Used;
    Reports[Page].Rows[Index].Side := Side;
    Reports[Page].Rows[Index].Operation := Operation;
    Reports[Page].Rows[Index].Code := Number(Code);
    Reports[Page].Rows[Index].Count := Count;
    Reports[Page].Rows[Index].Data := Data;
end;

procedure TView.ShowPage(Id: Long);
var
    I, J: Long;
begin
    CurrentPage := Id;

    Heading^.Display('GP19   Run ' + Number(RunNumber) + '   ' + PipeName + '   ' + Outcome);

    if Id = IdConnections then
    begin
        Detail^.Display(
            'Connections   Compare arguments 5 and 6 with cbOut and cbIn. Modes are hexadecimal.'
        );
        Guide^.Display('Step counts calls across both tables. The second open tests a busy pipe.');
    end
    else
    begin
        Detail^.Display('Messages   REQUEST goes to the server. REPLY goes to the client.');
        Guide^.Display(
            'Peek shows state, available pipe bytes and first message bytes. A dash means untouched.'
        );
    end;

    Cells[Header, 1]^.Display('Step');
    Cells[Header, 2]^.Display('End');
    Cells[Header, 3]^.Display('Operation');
    Cells[Header, 4]^.Display('Return');

    if Id = IdMessages then
        Cells[Header, 5]^.Display('Bytes')
    else
        Cells[Header, 5]^.Display('');

    Cells[Header, 6]^.Display('Details');

    for I := 1 to RowCount do
        if I <= Reports[Id].Used then
        begin
            Cells[I, 1]^.Display(Number(Reports[Id].Rows[I].Step));
            Cells[I, 2]^.Display(Reports[Id].Rows[I].Side);
            Cells[I, 3]^.Display(Reports[Id].Rows[I].Operation);
            Cells[I, 4]^.Display(Reports[Id].Rows[I].Code);
            Cells[I, 5]^.Display(Reports[Id].Rows[I].Count);
            Cells[I, 6]^.Display(Reports[Id].Rows[I].Data);
        end
        else
            for J := 1 to Columns do
                Cells[I, J]^.Display('');
end;

procedure TView.RunProbe;
var
    Name: array[0..cchMaxPath - 1] of Char;
    Server, Client: HPipe;
    HaveServer, HaveClient, Connected, ProbeBusy: Boolean;
    Code: ApiRet;

    procedure Connection(Side, Operation: String; RC: ULong; Data: String);
    begin
        Log(IdConnections, Side, Operation, RC, '', Data);
    end;

    function QueryInfo(Handle: HPipe; Side: String): Boolean;
    var
        Buf: TPipeBuffer;
        RC: ApiRet;
        Text: String;
    begin
        FillChar(Buf, SizeOf(Buf), EmptyField);

        RC := DosQueryNPipeInfo(Handle, InfoLevel, Buf, SizeOf(Buf));
        Text := '';

        if RC = no_Error then
            Text := 'Out ' + Number(Buf.Info.cbOut) + '   In ' + Number(Buf.Info.cbIn) +
                '   Name ' + Number(Buf.Info.cbName) + '   Inst ' + Number(Buf.Info.cbCurInst) +
                '/' + Number(Buf.Info.cbMaxInst);

        Connection(Side, 'DosQueryNPipeInfo', RC, Text);

        { Refuse an existing multi-instance pipe. Both directions must fit
          a complete test message without waiting for another thread. }
        QueryInfo := (RC = no_Error) and
            (Buf.Info.cbCurInst = OneInstance) and
            (Buf.Info.cbMaxInst = OneInstance) and
            (Buf.Info.cbOut >= PayloadBytes + MessageHeader) and
            (Buf.Info.cbIn >= PayloadBytes + MessageHeader);
    end;

    function QueryMode(Handle: HPipe; Side, Stage: String; Ready: Boolean): Boolean;
    var
        Mode: ULong;
        RC: ApiRet;
        Text: String;
    begin
        Mode := EmptyField;
        RC := DosQueryNPHState(Handle, Mode);
        Text := Stage;

        if RC = no_Error then
            Text := Text + ' ' + Hex32(Mode);

        Connection(Side, 'DosQueryNPHState', RC, Text);

        QueryMode := (RC = no_Error) and
            ((Mode and np_Type_Message) <> 0) and
            (not Ready or ((Mode and ReadMode) = ReadMode));
    end;

    function OpenClient(var Handle: HPipe; Stage: String): ApiRet;
    var
        Action: ULong;
        RC: ApiRet;
    begin
        Action := CountMarker;
        RC := DosOpen(Name, Handle, Action, NoFileSize, file_Normal, OpenExisting, ClientAccess, nil);

        if RC = no_Error then
            Stage := Stage + '   Action ' + CountText(Action);

        Connection(ClientSide, 'DosOpen', RC, Stage);

        OpenClient := RC;
    end;

    procedure Peek(Handle: HPipe; Side: String);
    var
        Buf: TPayload;
        Available: AvailData;
        Actual, State: ULong;
        RC: ApiRet;
        Text: String;
    begin
        FillChar(Buf, SizeOf(Buf), EmptyField);
        FillChar(Available, SizeOf(Available), EmptyField);

        Actual := CountMarker;
        State := EmptyField;
        RC := DosPeekNPipe(Handle, Buf, SizeOf(Buf), Actual, Available, State);
        Text := '';

        if RC = no_Error then
            Text := 'State ' + Number(State) + '   Pipe ' + Number(Available.cbpipe) +
                '   Msg ' + Number(Available.cbmessage) + '   ' + PayloadText(Buf, Actual, SizeOf(Buf));

        Log(IdMessages, Side, 'DosPeekNPipe', RC, CountText(Actual), Text);
    end;

    function Send(Handle: HPipe; Side, Text: String): Boolean;
    var
        Actual: ULong;
        RC: ApiRet;
    begin
        Send := False;

        if (Length(Text) = 0) or (Length(Text) > PayloadBytes) then
            Exit;

        Actual := CountMarker;
        RC := DosWrite(Handle, Text[1], Length(Text), Actual);

        Log(IdMessages, Side, 'DosWrite', RC, CountText(Actual), Text);

        Send := (RC = no_Error) and (Actual = Length(Text));
    end;

    procedure Receive(Handle: HPipe; Side: String; Capacity: ULong);
    var
        Buf: TPayload;
        Actual: ULong;
        RC: ApiRet;
        Text: String;
    begin
        if Capacity > SizeOf(Buf) then
            Exit;

        FillChar(Buf, SizeOf(Buf), EmptyField);

        Actual := CountMarker;
        RC := DosRead(Handle, Buf, Capacity, Actual);
        Text := 'Limit ' + Number(Capacity);

        if (RC = no_Error) or (RC = error_More_Data) then
            Text := Text + '   ' + PayloadText(Buf, Actual, Capacity);

        Log(IdMessages, Side, 'DosRead', RC, CountText(Actual), Text);
    end;

    procedure Exchange;
    var
        Thread: PTib;
        Process: PPib;
        Second: HPipe;
        RC: ApiRet;
    begin
        Thread := nil;
        Process := nil;
        RC := DosGetInfoBlocks(Thread, Process);

        if (RC <> no_Error) or (Process = nil) then
        begin
            Connection(ServerSide, 'DosGetInfoBlocks', RC, 'No process ID');

            Exit;
        end;

        PipeName := NamePrefix + Hex32(Process^.Pib_ulPid);

        StrPCopy(Name, PipeName);

        RC := DosCreateNPipe(Name, Server, ServerAccess, PipeMode, SizeArg5, SizeArg6, WaitMS);

        Connection(
            ServerSide,
            'DosCreateNPipe',
            RC,
            'Arg 5 ' + Number(SizeArg5) + '   Arg 6 ' + Number(SizeArg6)
        );

        if RC <> no_Error then
            Exit;

        HaveServer := True;

        if not QueryInfo(Server, ServerSide) then
            Exit;

        if not QueryMode(Server, ServerSide, 'Ready', True) then
            Exit;

        RC := DosConnectNPipe(Server);

        Connection(ServerSide, 'DosConnectNPipe', RC, 'Listen');

        if RC <> error_Pipe_Not_Connected then
            Exit;

        if OpenClient(Client, 'First') <> no_Error then
            Exit;

        HaveClient := True;

        if not QueryInfo(Client, ClientSide) then
            Exit;

        if not QueryMode(Client, ClientSide, 'Initial', False) then
            Exit;

        RC := DosSetNPHState(Client, ReadMode);

        Connection(ClientSide, 'DosSetNPHState', RC, 'Set ' + Hex32(ReadMode));

        if RC <> no_Error then
            Exit;

        if not QueryMode(Client, ClientSide, 'Ready', True) then
            Exit;

        Connected := True;

        { Only the first client should have a handle to this instance. }
        RC := OpenClient(Second, 'Second');
        ProbeBusy := RC = error_Pipe_Busy;

        if RC = no_Error then
        begin
            RC := DosClose(Second);

            Connection(ClientSide, 'DosClose', RC, 'Second');

            Exit;
        end;

        Peek(Server, ServerSide);

        if not Send(Client, ClientSide, Request) then
            Exit;

        Receive(Client, ClientSide, PayloadBytes);
        Peek(Server, ServerSide);
        Receive(Server, ServerSide, Fragment);
        Peek(Server, ServerSide);
        Receive(Server, ServerSide, PayloadBytes);
        Peek(Server, ServerSide);

        if not Send(Server, ServerSide, Response) then
            Exit;

        Receive(Server, ServerSide, PayloadBytes);
        Peek(Client, ClientSide);
        Receive(Client, ClientSide, PayloadBytes);
        Peek(Client, ClientSide);

        Outcome := 'Exchange recorded';
    end;

begin
    Reports[IdConnections].Used := EmptyField;
    Reports[IdMessages].Used := EmptyField;
    PipeName := '';
    Outcome := 'Stopped early. Check the return codes.';
    HaveServer := False;
    HaveClient := False;
    Connected := False;
    ProbeBusy := False;

    { Return here even on a setup failure. Close exactly the handles opened
      by this run. Recheck only endpoints known to be nonblocking. }
    Exchange;

    if HaveClient then
    begin
        Code := DosClose(Client);

        Connection(ClientSide, 'DosClose', Code, 'First');

        if Connected and (Code = no_Error) then
        begin
            Peek(Server, ServerSide);
            Receive(Server, ServerSide, PayloadBytes);

            Code := DosConnectNPipe(Server);

            Connection(ServerSide, 'DosConnectNPipe', Code, 'Peer closed');
        end;

        Code := DosDisConnectNPipe(Server);

        Connection(ServerSide, 'DosDisConnectNPipe', Code, 'Acknowledge');

        if Connected and (Code = no_Error) then
        begin
            Peek(Server, ServerSide);

            { CP1 topic 1980 recommends DosWaitNPipe after ERROR_PIPE_BUSY.
              The server listens first. Never wait indefinitely or retry. }
            if ProbeBusy then
            begin
                Code := DosConnectNPipe(Server);

                Connection(ServerSide, 'DosConnectNPipe', Code, 'Listen again');

                if Code = error_Pipe_Not_Connected then
                begin
                    Code := DosWaitNPipe(Name, WaitMS);

                    Connection(ClientSide, 'DosWaitNPipe', Code, 'Limit ' + Number(WaitMS) + ' ms');
                end;
            end;
        end;
    end;

    if HaveServer then
    begin
        Code := DosClose(Server);

        Connection(ServerSide, 'DosClose', Code, 'Server');
    end;

    ShowPage(CurrentPage);
end;

procedure TView.WMCommand(var Msg: TMessage);
begin
    case Msg.Param1Lo of
        IdConnections, IdMessages:
            ShowPage(Msg.Param1Lo);

        IdRepeat:
            begin
                Inc(RunNumber);
                RunProbe;
            end;

        IdClose:
            Application^.Quit(True);

        else
            inherited WMCommand(Msg);
    end;
end;

procedure TView.WMPurpose(var Msg: TMessage);
begin
    if Msg.Param1Lo <> IdPurpose then
    begin
        DefWndProc(Msg);

        Exit;
    end;

    ShowMessage(HWindow, PurposeText, AppTitle);

    Msg.Result := HelpHandled;
end;

procedure TView.Paint(PS: HPS; var Rect: RectL);
begin
    WinFillRect(PS, Rect, sysclr_DialogBackground);
end;

procedure TView.SetupWindow;
const
    Captions: array[IdConnections..IdClose] of PChar = ('~Connections', '~Messages', '~Repeat', 'C~lose');

var
    Action: PAction;
    Purpose: PPurpose;
    I, J, X, Id: Long;
begin
    Heading := New(PLine, Init(@Self, IdHeading, nil, Edge, HeadingY, InnerW, LineH, CaptionLimit));
    Detail := New(PLine, Init(@Self, IdDetail, nil, Edge, DetailY, InnerW, LineH, CaptionLimit));
    Guide := New(PLine, Init(@Self, IdGuide, nil, Edge, GuideY, InnerW, LineH, CaptionLimit));

    Id := IdTable;

    for I := Header to RowCount do
    begin
        X := Edge;

        for J := 1 to Columns do
        begin
            Cells[I, J] := New(
                PLine,
                Init(@Self, Id, nil, X, HeaderY - I * LineH, Widths[J], LineH, CaptionLimit)
            );

            Inc(X, Widths[J] + Gap);
            Inc(Id);
        end;
    end;

    for I := IdConnections to IdClose do
        New(Action, InitAction(@Self, I, Captions[I]));

    New(Purpose, InitPurpose(@Self));
    inherited SetupWindow;

    CurrentPage := IdConnections;
    RunNumber := FirstRun;

    RunProbe;
end;

constructor TViewFrame.Init;
begin
    inherited Init(nil, AppTitle);

    Attr.ID := NoResource;
    flCreate := fcf_TitleBar or fcf_SysMenu or fcf_DlgBorder;
    Attr.X := Origin;
    Attr.Y := Origin;
    Attr.W := ClientW + Sides * WinQuerySysValue(hwnd_Desktop, sv_CxDlgFrame);
    Attr.H := ClientH + Sides * WinQuerySysValue(hwnd_Desktop, sv_CyDlgFrame) +
        WinQuerySysValue(hwnd_Desktop, sv_CyTitleBar);
end;

procedure TViewFrame.InitClientWindow;
begin
    ClientWnd := New(PView, Init(@Self, nil));
end;

procedure TPipeApp.InitMainWindow;
begin
    MainWindow := New(PViewFrame, Init);
end;

begin
    App.Init(AppTitle);
    App.Run;
    App.Done;
end.
