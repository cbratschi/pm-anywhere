program PMSize;
{$PMTYPE PM}

{ Compare the frame and client immediately after each PM sizing request.
  The original size is kept in memory. No desktop profile entry is used. }

uses
    PMApp, Strings, OS2Def, OS2PMApi;

const
    AppTitle = 'PM Frame Size 1.0';
    PurposeText = 'Compare the frame and client in PM pels. First request a ' +
        '300 by 300 frame, then a 300 by 300 client using the observed trim. ' +
        'Repeat that request and restore the original size. Compare WM_SIZE ' +
        'and focus on each row.';

    IdRepeat = 101;
    IdClose = 102;
    IdHeading = 110;
    IdNote = 111;
    IdTable = 120;
    IdPurpose = 975;
    NoResource = 0;
    NoHandle = 0;
    NoHelpId = 0;
    HelpHandled = 0; { WM_HELP returns no data. }
    KeyHandled = 1; { TRUE consumes the WM_CHAR. }
    NoRun = 0;
    Origin = 0;
    Ignored = 0; { WinSetWindowPos ignores x and y without SWP_MOVE. }
    EmptyByte = 0;
    TargetSide = 300; { Requested width and height in PM pels. }
    FrameSides = 2;
    BeforeStep = 0;
    OuterStep = 1;
    ClientStep = 2;
    SameStep = 3;
    RestoreStep = 4;
    StepLimit = 10; { Length of the longest label, Fit client. }
    StepNames: array[BeforeStep..RestoreStep] of String[StepLimit] = (
        'Before',
        'Outer',
        'Fit client',
        'Same',
        'Restore'
    );
    FirstFlags = swp_Size or swp_Activate;
    FitFlags = swp_Size or swp_Show or swp_Activate;

    { The first table reports API queries, the second synchronous messages. }
    TopHeader = 0;
    FirstData = TopHeader + 1;
    EventHeader = FirstData + RestoreStep + 1;
    FirstEvent = EventHeader + 1;
    LastRow = FirstEvent + RestoreStep;
    Columns = 7;
    StepCol = 1;
    RequestCol = 2;
    FrameCol = 3;
    FrameRectCol = 4;
    ClientCol = 5;
    ClientRectCol = 6;
    ReturnCol = 7;
    CountCol = 2;
    OldCol = 3;
    NewCol = 4;
    InsideCol = 5;
    ActiveCol = 6;
    FocusCol = 7;

    { All control locations and dimensions are logical PM pels. }
    Edge = 10;
    ColumnW = 88;
    Gap = 7;
    LineH = 18;
    RowStep = 21;
    TableGap = 9;
    ButtonW = 96;
    ButtonH = 27;
    ButtonStep = ButtonW + Gap;
    CaptionLimit = 112;
    BodyW = Columns * ColumnW + (Columns - 1) * Gap;
    ClientW = Edge + BodyW + Edge;
    NoteY = Edge + ButtonH + Gap;
    LastY = NoteY + LineH + Gap;
    FirstY = LastY + LastRow * RowStep + TableGap;
    TitleY = FirstY + RowStep + Gap;
    ClientH = TitleY + LineH + Edge;

type
    TExtent = record
        W, H: Long;
        Valid: Boolean;
    end;

    PPosition = ^Swp;
    PReading = ^TReading;
    TReading = record
        Request, FramePos, FrameRect, ClientPos, ClientRect: TExtent;
        OldSize, NewSize, InCall: TExtent;
        Active, Focused: HWnd;
        Adjustments, Changes, Events: Long;
        Applied: Bool;
    end;

    PLine = ^TLine;
    TLine = object(TStatic)
        procedure Display(Text: String);
    end;

    PAction = ^TAction;
    TAction = object(TButton)
        constructor InitAction(Owner: PWindowsObject; Id: Long; Text: PChar; Left: Long);
        procedure WMChar(var Msg: TMessage); virtual wm_First + wm_Char;
    end;

    PPurpose = ^TPurpose;
    TPurpose = object(THelpButton)
        procedure WMChar(var Msg: TMessage); virtual wm_First + wm_Char;
    end;

    PSizeView = ^TSizeView;
    TSizeView = object(TWindow)
        Cells: array[TopHeader..LastRow, 1..Columns] of PLine;
        Heading, Note: PLine;
        Again, CloseButton: PAction;
        Purpose: PPurpose;
        Readings: array[BeforeStep..RestoreStep] of TReading;
        Serial: Long;
        Running: Boolean;

        constructor InitView(Owner: PWindowsObject);
        procedure SetupWindow; virtual;
        procedure Paint(PS: HPS; var Rect: RectL); virtual;
        procedure WMCommand(var Msg: TMessage); virtual wm_First + wm_Command;
        procedure WMPurpose(var Msg: TMessage); virtual wm_First + wm_Help;
        procedure WMChar(var Msg: TMessage); virtual wm_First + wm_Char;
        procedure WMSize(var Msg: TMessage); virtual wm_First + wm_Size;
        procedure Capture(Step: Long);
        procedure RequestSize(Step, W, H, RequestFlags: Long);
        procedure Measure;
        function WindowName(W: HWnd): String;
        procedure ShowRow(Step: Long);
    end;

    PSizeFrame = ^TSizeFrame;
    TSizeFrame = object(TFrameWindow)
        constructor Init;
        procedure InitClientWindow; virtual;
        procedure WMAdjustWindowPos(var Msg: TMessage); virtual wm_First + wm_AdjustWindowPos;
        procedure WMWindowPosChanged(var Msg: TMessage); virtual wm_First + wm_WindowPosChanged;
    end;

    TSizeApp = object(TApplication)
        procedure InitMainWindow; virtual;
    end;

var
    App: TSizeApp;
    Panel: PSizeView;
    InRequest: PReading; { Shared by the frame and its only client during one call. }

function Num(Value: Long): String;
var
    S: String;
begin
    Str(Value, S);

    Num := S;
end;

function Extent(W, H: Long): TExtent;
var
    E: TExtent;
begin
    E.W := W;
    E.H := H;
    E.Valid := True;
    Extent := E;
end;

function Dimensions(E: TExtent): String;
begin
    if E.Valid then
        Dimensions := Num(E.W) + 'x' + Num(E.H)
    else
        Dimensions := '-';
end;

{ These are the calls under test. PMApp's UpdateWindowRect copies SWP
  into Attr and does not expose success. Measure SWP and RECTL separately,
  including a fresh SWP inside WM_SIZE, without changing the cached Attr. }
function QueryPosition(W: HWnd): TExtent;
var
    Position: Swp;
    E: TExtent;
begin
    FillChar(E, SizeOf(E), EmptyByte);

    if WinQueryWindowPos(W, Position) then
        E := Extent(Position.cx, Position.cy);

    QueryPosition := E;
end;

function QueryRectangle(W: HWnd): TExtent;
var
    Bounds: RectL;
    E: TExtent;
begin
    FillChar(E, SizeOf(E), EmptyByte);

    if WinQueryWindowRect(W, Bounds) then
        E := Extent(Bounds.xRight - Bounds.xLeft, Bounds.yTop - Bounds.yBottom);

    QueryRectangle := E;
end;

function HelpKey(Owner: HWnd; var Msg: TMessage): Boolean;
begin
    HelpKey := False;

    if ((Msg.Param1Lo and (kc_VirtualKey or kc_KeyUp)) = kc_VirtualKey) and (Msg.Param2Hi = vk_F1) then
    begin
        ShowMessage(Owner, PurposeText, AppTitle);

        Msg.Result := KeyHandled;
        HelpKey := True;
    end;
end;

procedure TLine.Display(Text: String);
var
    Buffer: array[0..CaptionLimit] of Char;
begin
    SetText(StrPCopy(Buffer, Copy(Text, 1, CaptionLimit)));
end;

constructor TAction.InitAction(Owner: PWindowsObject; Id: Long; Text: PChar; Left: Long);
begin
    inherited Init(Owner, Id, Text, Left, Edge, ButtonW, ButtonH, False);

    Attr.Style := Attr.Style or bs_NoPointerFocus;
end;

procedure TAction.WMChar(var Msg: TMessage);
begin
    if not HelpKey(Parent^.HWindow, Msg) then
        DefWndProc(Msg);
end;

procedure TPurpose.WMChar(var Msg: TMessage);
begin
    if not HelpKey(Parent^.HWindow, Msg) then
        DefWndProc(Msg);
end;

constructor TSizeView.InitView(Owner: PWindowsObject);
begin
    inherited Init(Owner, nil);

    Serial := NoRun;
    Running := False;
end;

procedure TSizeView.WMSize(var Msg: TMessage);
begin
    if InRequest <> nil then
        with InRequest^ do
        begin
            Inc(Events);

            OldSize := Extent(SmallInt(Msg.Param1Lo), SmallInt(Msg.Param1Hi));
            NewSize := Extent(SmallInt(Msg.Param2Lo), SmallInt(Msg.Param2Hi));
            InCall := QueryPosition(HWindow);
        end;

    inherited WMSize(Msg);
end;

procedure TSizeView.Capture(Step: Long);
begin
    with Readings[Step] do
    begin
        FramePos := QueryPosition(Parent^.HWindow);
        FrameRect := QueryRectangle(Parent^.HWindow);
        ClientPos := QueryPosition(HWindow);
        ClientRect := QueryRectangle(HWindow);
        Active := WinQueryActiveWindow(hwnd_Desktop);
        Focused := WinQueryFocus(hwnd_Desktop);
    end;
end;

procedure TSizeView.RequestSize(Step, W, H, RequestFlags: Long);
begin
    { PMApp's regular positioning includes SWP_MOVE. Here the exact flags,
      return value and notifications before this call returns are the test. }
    Readings[Step].Request := Extent(W, H);
    InRequest := @Readings[Step];
    Readings[Step].Applied := WinSetWindowPos(
        Parent^.HWindow,
        hwnd_Top,
        Ignored,
        Ignored,
        W,
        H,
        RequestFlags
    );
    InRequest := nil;

    Capture(Step);
end;

function TSizeView.WindowName(W: HWnd): String;
begin
    if W = NoHandle then
        WindowName := 'None'
    else if W = Parent^.HWindow then
        WindowName := 'Frame'
    else if W = HWindow then
        WindowName := 'Client'
    else if W = Again^.HWindow then
        WindowName := 'Repeat'
    else if W = CloseButton^.HWindow then
        WindowName := 'Close'
    else if W = Purpose^.HWindow then
        WindowName := 'Help'
    else
        WindowName := Num(W);
end;

procedure TSizeView.ShowRow(Step: Long);
var
    Top, Bottom: Long;
    ResultText: String;
begin
    Top := FirstData + Step;
    Bottom := FirstEvent + Step;

    with Readings[Step] do
    begin
        if not Request.Valid then
            ResultText := '-'
        else if Applied then
            ResultText := 'Yes'
        else
            ResultText := 'No';

        if Request.Valid then
            ResultText := ResultText + ' ' + Num(Adjustments) + '/' + Num(Changes);

        Cells[Top, StepCol]^.Display(StepNames[Step]);
        Cells[Top, RequestCol]^.Display(Dimensions(Request));
        Cells[Top, FrameCol]^.Display(Dimensions(FramePos));
        Cells[Top, FrameRectCol]^.Display(Dimensions(FrameRect));
        Cells[Top, ClientCol]^.Display(Dimensions(ClientPos));
        Cells[Top, ClientRectCol]^.Display(Dimensions(ClientRect));
        Cells[Top, ReturnCol]^.Display(ResultText);
        Cells[Bottom, StepCol]^.Display(StepNames[Step]);
        Cells[Bottom, CountCol]^.Display(Num(Events));
        Cells[Bottom, OldCol]^.Display(Dimensions(OldSize));
        Cells[Bottom, NewCol]^.Display(Dimensions(NewSize));
        Cells[Bottom, InsideCol]^.Display(Dimensions(InCall));
        Cells[Bottom, ActiveCol]^.Display(WindowName(Active));
        Cells[Bottom, FocusCol]^.Display(WindowName(Focused));
    end;
end;

procedure TSizeView.Measure;
var
    Saved, Trim: TExtent;
    Step: Long;
begin
    if Running then
        Exit;

    if IsMaximized(Parent^.HWindow) or IsMinimized(Parent^.HWindow) then
    begin
        Note^.Display('Restore the normal window before selecting Repeat.');

        Exit;
    end;

    Running := True;

    Inc(Serial);
    FillChar(Readings, SizeOf(Readings), EmptyByte);
    Capture(BeforeStep);

    Saved := Readings[BeforeStep].FramePos;

    Heading^.Display(
        'Run ' + Num(Serial) + '    Target client ' + Num(TargetSide) +
            'x' + Num(TargetSide) + '    All dimensions in PM pels'
    );

    if Saved.Valid and (Saved.W > Origin) and (Saved.H > Origin) then
    begin
        RequestSize(OuterStep, TargetSide, TargetSide, FirstFlags);

        with Readings[OuterStep] do
        begin
            Trim := Extent(FramePos.W - ClientPos.W, FramePos.H - ClientPos.H);
            Trim.Valid := Applied and
                FramePos.Valid and
                ClientPos.Valid and
                (Trim.W >= Origin) and
                (Trim.H >= Origin);
        end;

        if Trim.Valid then
        begin
            RequestSize(ClientStep, TargetSide + Trim.W, TargetSide + Trim.H, FitFlags);
            RequestSize(SameStep, TargetSide + Trim.W, TargetSide + Trim.H, FitFlags);
            Note^.Display(
                'Measured trim ' + Dimensions(Trim) +
                    '    A/P counts frame adjust and change messages.    F1 opens Help.'
            );
        end
        else
            Note^.Display('Could not measure the trim. The Fit client and Same steps were skipped.');

        RequestSize(RestoreStep, Saved.W, Saved.H, swp_Size);
    end
    else
        Note^.Display('Cannot save the initial size. No changes requested.');

    for Step := BeforeStep to RestoreStep do
        ShowRow(Step);

    Running := False;
end;

procedure TSizeView.WMCommand(var Msg: TMessage);
begin
    case Msg.Param1Lo of
        IdRepeat:
            Measure;

        IdClose:
            Application^.Quit(True);

        else
            inherited WMCommand(Msg);
    end;
end;

procedure TSizeView.WMPurpose(var Msg: TMessage);
begin
    if (Msg.Param1Lo <> IdPurpose) and (Msg.Param1Lo <> NoHelpId) then
    begin
        DefWndProc(Msg);

        Exit;
    end;

    ShowMessage(HWindow, PurposeText, AppTitle);

    Msg.Result := HelpHandled;
end;

procedure TSizeView.WMChar(var Msg: TMessage);
begin
    if not HelpKey(HWindow, Msg) then
        DefWndProc(Msg);
end;

procedure TSizeView.Paint(PS: HPS; var Rect: RectL);
begin
    WinFillRect(PS, Rect, sysclr_DialogBackground);
end;

procedure TSizeView.SetupWindow;
var
    Row, Col, Id, X, Y: Long;
begin
    Heading := New(PLine, Init(@Self, IdHeading, nil, Edge, TitleY, BodyW, LineH, CaptionLimit));
    Note := New(PLine, Init(@Self, IdNote, nil, Edge, NoteY, BodyW, LineH, CaptionLimit));
    Id := IdTable;

    for Row := TopHeader to LastRow do
    begin
        X := Edge;
        Y := FirstY - Row * RowStep;

        if Row >= EventHeader then
            Dec(Y, TableGap);

        for Col := 1 to Columns do
        begin
            Cells[Row, Col] := New(PLine, Init(@Self, Id, nil, X, Y, ColumnW, LineH, CaptionLimit));

            Inc(Id);
            Inc(X, ColumnW + Gap);
        end;
    end;

    Again := New(PAction, InitAction(@Self, IdRepeat, '~Repeat', Edge));
    CloseButton := New(PAction, InitAction(@Self, IdClose, '~Close', Edge + ButtonStep));
    Purpose := New(
        PPurpose,
        Init(@Self, IdPurpose, '~Help', Edge + 2 * ButtonStep, Edge, ButtonW, ButtonH)
    );

    inherited SetupWindow;
    Cells[TopHeader, StepCol]^.Display('Step');
    Cells[TopHeader, RequestCol]^.Display('Request');
    Cells[TopHeader, FrameCol]^.Display('Frame SWP');
    Cells[TopHeader, FrameRectCol]^.Display('Frame rect');
    Cells[TopHeader, ClientCol]^.Display('Client SWP');
    Cells[TopHeader, ClientRectCol]^.Display('Client rect');
    Cells[TopHeader, ReturnCol]^.Display('Set  A/P');
    Cells[EventHeader, StepCol]^.Display('Step');
    Cells[EventHeader, CountCol]^.Display('WM_SIZE');
    Cells[EventHeader, OldCol]^.Display('Old');
    Cells[EventHeader, NewCol]^.Display('New');
    Cells[EventHeader, InsideCol]^.Display('In call');
    Cells[EventHeader, ActiveCol]^.Display('Active');
    Cells[EventHeader, FocusCol]^.Display('Focus');
end;

constructor TSizeFrame.Init;
begin
    inherited Init(nil, AppTitle);

    Attr.ID := NoResource;
    flCreate := fcf_TitleBar or fcf_SysMenu or fcf_SizeBorder or fcf_MinMax or fcf_TaskList;
    Attr.X := Origin;
    Attr.Y := Origin;
    Attr.W := ClientW + FrameSides * WinQuerySysValue(hwnd_Desktop, sv_CxSizeBorder);
    Attr.H := ClientH + FrameSides * WinQuerySysValue(hwnd_Desktop, sv_CySizeBorder) +
        WinQuerySysValue(hwnd_Desktop, sv_CyTitleBar);
end;

{ PM3 gives each notification a pointer to the proposed or actual SWP.
  Count only frame size requests, excluding activation-only changes. }
function SizeMessage(var Msg: TMessage): Boolean;
begin
    SizeMessage := False;

    if Msg.Param1 <> NoHandle then
        SizeMessage := (PPosition(Msg.Param1)^.fl and swp_Size) <> 0;
end;

procedure TSizeFrame.WMAdjustWindowPos(var Msg: TMessage);
begin
    if (InRequest <> nil) and SizeMessage(Msg) then
        Inc(InRequest^.Adjustments);

    DefWndProc(Msg);
end;

procedure TSizeFrame.WMWindowPosChanged(var Msg: TMessage);
begin
    if (InRequest <> nil) and SizeMessage(Msg) then
        Inc(InRequest^.Changes);

    inherited WMWindowPosChanged(Msg);
end;

procedure TSizeFrame.InitClientWindow;
begin
    Panel := New(PSizeView, InitView(@Self));
    ClientWnd := Panel;
end;

procedure TSizeApp.InitMainWindow;
begin
    MainWindow := New(PSizeFrame, Init);
end;

begin
    InRequest := nil;

    App.Init(AppTitle);
    Panel^.Measure;
    App.Run;
    App.Done;
end.
