program PMOrder;
{$PMTYPE PM}

{ PM Order Probe 1.0. Observe the caller's windows only. Keep the current
  page in memory and update its controls after the experiment completes. }

uses
    PMApp, Strings, OS2Def, OS2PMApi;

const
    { Help belongs to the probe, outside the measured control IDs. }
    IdPurpose = 975;
    HelpHandled = 0; { WM_HELP has no return data. }
    PurposeText = 'Trace sibling order, pointer hits and radio groups. ' +
        'Move B, enumerate again and check which radio button has focus.';

    AppTitle = 'PM Order Probe 1.0';
    NoHandle = 0;
    NoResource = 0;
    NoParameter = 0;
    RefreshMsg = wm_User + 1; { Observe final radio state after WM_CONTROL. }
    IdStaticPanel = 101;
    IdRadioPanel = 102;
    IdX = 111;
    IdY = 112;
    IdZ = 113;
    IdA = 121;
    IdB = 122;
    IdC = 123;
    IdEnum = 201;
    IdHit = 202;
    IdBottom = 203;
    IdTop = 204;
    IdMove = 205;
    IdRead = 206;
    IdClear = 207;
    IdClose = 208;
    IdStatus = 300;
    IdRows = 310;

    { Client dimensions in PM pels. Each panel owns just three children. }
    Origin = 0;
    FrameSides = 2;
    Edge = 8;
    Gap = 6;
    CountPerPanel = 3;
    MaxSteps = CountPerPanel + 1; { Allow a final NULL, bound a broken loop. }
    PageWidth = 594; { Preserve the measured client geometry, in PM pels. }
    ButtonHeight = 26;
    ActionCount = IdClose - IdEnum + 1;
    ButtonStep = (PageWidth + Gap) div (ActionCount + 1); { Include Help. }
    ButtonWidth = ButtonStep - Gap;
    ClientWidth = PageWidth + 2 * Edge;
    CellStep = PageWidth div CountPerPanel;
    CellWidth = CellStep - Gap;
    SampleHeight = 36;
    MaxCaption = 110;
    RowCount = 16;
    RowHeight = 18;
    StatusY = Edge + ButtonHeight + Gap;
    FirstY = StatusY + RowCount * RowHeight;
    RadioY = FirstY + RowHeight + Gap;
    StaticY = RadioY + ButtonHeight + Gap;
    ClientHeight = StaticY + SampleHeight + Edge;

type
    PLine = ^TLine;
    TLine = object(TStatic)
        procedure Display(Text: String);
    end;

    PSample = ^TSample;
    TSample = object(TStatic)
        constructor InitSample(Owner: PWindowsObject; Id: Long; Caption: PChar; Kind: Long);
        function Hits(X, Y: Long): String;
    end;

    PChoice = ^TChoice;
    TChoice = object(TRadioButton)
        constructor InitChoice(Owner: PWindowsObject; Id: Long; Caption: PChar);
    end;

    PAction = ^TAction;
    TAction = object(TButton)
        constructor InitAction(Owner: PWindowsObject; Id: Long; Caption: PChar);
    end;

    PPanel = ^TPanel;
    TPanel = object(TWindow)
        constructor InitPanel(Owner: PWindowsObject; Id, Y, H: Long);
        function GetClassName: PChar; virtual;
        procedure Paint(PS: HPS; var Rect: RectL); virtual;
        procedure WMControl(var Msg: TMessage); virtual wm_First + wm_Control;
    end;

    POrder = ^TOrder;
    TOrder = object(TWindow)
        Statics, Radios: PPanel;
        Sample: array[IdX..IdZ] of PSample;
        Choice: array[IdA..IdC] of PChoice;
        Status: PLine;
        Rows: array[1..RowCount] of PLine;
        Readings: array[1..RowCount] of String[MaxCaption];
        Count: Long;
        Ready: Boolean;

        procedure SetupWindow; virtual;
        procedure Paint(PS: HPS; var Rect: RectL); virtual;
        procedure Log(Text: String);
        procedure Flush;
        function Tag(W: HWnd): String;
        function Chain(Panel: PPanel): String;
        procedure Positions(When: String);
        function Pass(E: HEnum; First: HWnd): String;
        procedure Enumerate;
        procedure HitTests;
        function Selection: String;
        procedure RadioPage(Action: Long);
        procedure WMRefresh(var Msg: TMessage); virtual wm_First + RefreshMsg;
        procedure WMCommand(var Msg: TMessage); virtual wm_First + wm_Command;
        procedure WMPurpose(var Msg: TMessage); virtual wm_First + wm_Help;
    end;

    POrderFrame = ^TOrderFrame;
    TOrderFrame = object(TFrameWindow)
        constructor Init;
        procedure InitClientWindow; virtual;
    end;

    TOrderApp = object(TApplication)
        procedure InitMainWindow; virtual;
    end;

var
    App: TOrderApp;

function Num(Value: Long): String;
var
    S: String;
begin
    Str(Value, S);

    Num := S;
end;

function Flag(Value: Bool): String;
begin
    if Value then
        Flag := '1'
    else
        Flag := '0';
end;

function Pair(X, Y: Long): String;
begin
    Pair := Num(X) + ',' + Num(Y);
end;

{ SWP.fl is a 32-bit mask on OS/2. }
function Hex32(Value: ULong): String;
const
    Nibble = 4;
    Mask = $F;
    Width = 8;
    Digits: String[Mask + 1] = '0123456789ABCDEF';

var
    I: Long;
    S: String;
begin
    S := '';

    for I := 1 to Width do
    begin
        S := Digits[1 + (Value and Mask)] + S;
        Value := Value shr Nibble;
    end;

    Hex32 := S;
end;

procedure TLine.Display(Text: String);
var
    Buffer: array[0..MaxCaption] of Char;
begin
    SetText(StrPCopy(Buffer, Copy(Text, 1, MaxCaption)));
end;

constructor TSample.InitSample(Owner: PWindowsObject; Id: Long; Caption: PChar; Kind: Long);
begin
    inherited Init(Owner, Id, Caption, (Id - IdX) * CellStep, Origin, CellWidth, SampleHeight, MaxCaption);

    Attr.Style := ws_Visible or ws_SyncPaint or Kind;
end;

function TSample.Hits(X, Y: Long): String;
var
    Msg: TMessage;
    Sent, Saved: String;
begin
    Msg.Receiver := HWindow;
    Msg.Message := wm_HitTest;
    Msg.Param1 := mpFrom2Short(X, Y);
    Msg.Param2 := NoParameter;
    Sent := Num(WinSendMsg(HWindow, Msg.Message, Msg.Param1, Msg.Param2));

    { PMApp's TWindow.Create saves WinSubclassWindow's result in OldWndProc.
      DefWndProc calls that saved routine. DefSysWndProc calls WinDefWindowProc. }
    Saved := 'none';

    if OldWndProc <> nil then
    begin
        DefWndProc(Msg);

        Saved := Num(Msg.Result);
    end;

    DefSysWndProc(Msg);

    Hits := '   at ' + Pair(X, Y) + '   sent ' + Sent +
        '   saved ' + Saved + '   default ' + Num(Msg.Result);
end;

constructor TChoice.InitChoice(Owner: PWindowsObject; Id: Long; Caption: PChar);
begin
    inherited Init(Owner, Id, Caption, (Id - IdA) * CellStep, Origin, CellWidth, ButtonHeight, nil);

    { Keep keyboard processing in the stock WC_BUTTON procedure. }
    DisableSubclass;

    if Id = IdB then
        Attr.Style := Attr.Style and not ws_TabStop
    else
        Attr.Style := Attr.Style or ws_Group;
end;

constructor TAction.InitAction(Owner: PWindowsObject; Id: Long; Caption: PChar);
begin
    inherited Init(
        Owner,
        Id,
        Caption,
        Edge + (Id - IdEnum) * ButtonStep,
        Edge,
        ButtonWidth,
        ButtonHeight,
        False
    );

    { Mouse Read can sample the current keyboard focus without taking it. }
    Attr.Style := Attr.Style or bs_NoPointerFocus;
end;

constructor TPanel.InitPanel(Owner: PWindowsObject; Id, Y, H: Long);
begin
    inherited Init(Owner, nil);

    Attr.ID := Id;
    Attr.X := Edge;
    Attr.Y := Y;
    Attr.W := PageWidth;
    Attr.H := H;
    Attr.Style := Attr.Style or ws_ClipChildren;
end;

function TPanel.GetClassName: PChar;
begin
    GetClassName := 'PM Order Probe panel';
end;

procedure TPanel.Paint(PS: HPS; var Rect: RectL);
begin
    WinFillRect(PS, Rect, sysclr_DialogBackground);
end;

procedure TPanel.WMControl(var Msg: TMessage);
begin
    if (Attr.ID = IdRadioPanel) and (Msg.Param1Lo >= IdA) and (Msg.Param1Lo <= IdC) then
    begin
        WinPostMsg(GetHParent, RefreshMsg, NoParameter, NoParameter);

        Msg.Result := NoParameter;
    end
    else
        inherited WMControl(Msg);
end;

procedure TOrder.Log(Text: String);
begin
    if Count < RowCount then
    begin
        Inc(Count);

        Readings[Count] := Text;
    end
    else
        Readings[RowCount] := 'Additional readings exceed this page.';
end;

procedure TOrder.Flush;
var
    I: Long;
begin
    for I := 1 to RowCount do
        if I <= Count then
            Rows[I]^.Display(Readings[I])
        else
            Rows[I]^.Display('');

    Count := 0;

    Status^.Display('Latest   ' + Selection);
end;

function TOrder.Tag(W: HWnd): String;
var
    Id: Long;
begin
    if W = NoHandle then
        Tag := 'NULL'
    else if W = hwnd_Top then
        Tag := 'TOP'
    else if W = hwnd_Bottom then
        Tag := 'BOTTOM'
    else
    begin
        for Id := IdX to IdZ do
            if W = Sample[Id]^.HWindow then
            begin
                Tag := Chr(Ord('X') + Id - IdX);

                Exit;
            end;

        for Id := IdA to IdC do
            if W = Choice[Id]^.HWindow then
            begin
                Tag := Chr(Ord('A') + Id - IdA);

                Exit;
            end;

        Tag := Num(W);
    end;
end;

function TOrder.Chain(Panel: PPanel): String;
var
    W: HWnd;
    I: Long;
    S: String;
begin
    S := '';
    W := WinQueryWindow(Panel^.HWindow, qw_Top);

    for I := 1 to MaxSteps do
    begin
        S := S + ' ' + Tag(W);

        if W = NoHandle then
            Break;

        if I < MaxSteps then
            W := WinQueryWindow(W, qw_Next);
    end;

    Chain := S;
end;

procedure TOrder.Positions(When: String);
var
    Id: Long;
    Pos: Swp;
    W: HWnd;
    S: String;
begin
    Log(When + '   QW_TOP / QW_NEXT' + Chain(Statics));

    for Id := IdX to IdZ do
    begin
        W := Sample[Id]^.HWindow;
        S := 'SWP ' + Tag(W) + '   hwnd ' + Num(W);

        if WinQueryWindowPos(W, Pos) then
            S := S + '   fl ' + Hex32(Pos.fl) + '   behind ' + Tag(Pos.HWndInsertBehind) +
                '   xy ' + Pair(Pos.X, Pos.Y) + '   size ' + Pair(Pos.cX, Pos.cY)
        else
            S := S + '   query failed';

        Log(S);
    end;
end;

function TOrder.Pass(E: HEnum; First: HWnd): String;
var
    I: Long;
    W: HWnd;
    S: String;
begin
    S := '';
    W := First;

    for I := 1 to MaxSteps do
    begin
        S := S + ' ' + Tag(W);

        if W = NoHandle then
            Break;

        if I < MaxSteps then
            W := WinGetNextWindow(E);
    end;

    Pass := S;
end;

procedure TOrder.Enumerate;
var
    E: HEnum;
    First: HWnd;
    Front, Back: PSample;
    Moved: String;
begin
    Positions('Before');

    E := WinBeginEnumWindows(Statics^.HWindow);

    Log('WinBeginEnumWindows   ' + Num(E));

    if E = NoHandle then
        Exit;

    First := WinGetNextWindow(E);

    if First = Sample[IdX]^.HWindow then
    begin
        Front := Sample[IdX];
        Back := Sample[IdZ];
    end
    else
    begin
        Front := Sample[IdZ];
        Back := Sample[IdX];
    end;

    Moved := 'First returned ' + Tag(First) + '   move ' + Tag(Front^.HWindow) +
        ' to bottom=' + Flag(Front^.SetZOrderBottom);

    Log(Moved + '   ' + Tag(Back^.HWindow) + ' to top=' + Flag(Back^.SetZOrderTop));
    Positions('After');
    Log('Pass one' + Pass(E, First));
    Log('Pass two' + Pass(E, WinGetNextWindow(E)));
    Log('WinEndEnumWindows=' + Flag(WinEndEnumWindows(E)));

    E := WinBeginEnumWindows(Statics^.HWindow);

    Log('Fresh handle   ' + Num(E));

    if E <> NoHandle then
    begin
        Log('Fresh pass' + Pass(E, WinGetNextWindow(E)));
        Log('Fresh end=' + Flag(WinEndEnumWindows(E)));
    end;
end;

procedure TOrder.HitTests;
var
    Id: Long;
    S: String;
begin
    Log('WM_HITTEST   local x,y   WinSendMsg   saved WC_STATIC   WinDefWindowProc');
    Log('X SS_TEXT    Y SS_FGNDFRAME    Z SS_GROUPBOX');

    for Id := IdX to IdZ do
    begin
        S := Tag(Sample[Id]^.HWindow);

        Log(S + Sample[Id]^.Hits(Origin, Origin));
        Log(S + Sample[Id]^.Hits(CellWidth div 2, SampleHeight div 2));
    end;
end;

function TOrder.Selection: String;
var
    I: Long;
    Checks, Indices: String;
begin
    Checks := '';
    Indices := '';

    for I := IdA to IdC do
    begin
        Checks := Checks + ' ' + Num(Choice[I]^.GetCheck);
        Indices := Indices + ' ' + Num(Choice[I]^.GetCheckIndex);
    end;

    Selection := 'Focus ' + Tag(WinQueryFocus(hwnd_Desktop)) +
        '    checks A/B/C' + Checks + '    group indices A/B/C' + Indices;
end;

procedure TOrder.RadioPage(Action: Long);
var
    Id: Long;
    S: String;
    W: HWnd;

    function Item(Code: Long): String;
    begin
        Item := Tag(WinEnumDlgItem(Radios^.HWindow, W, Code));
    end;

begin
    Log('Before   QW_TOP / QW_NEXT' + Chain(Radios));
    Log('Before   ' + Selection);

    if (Action = IdBottom) or (Action = IdTop) then
    begin
        if Action = IdBottom then
            S := 'HWND_BOTTOM'
        else
            S := 'HWND_TOP';

        for Id := IdA to IdC do
        begin
            W := Choice[Id]^.HWindow;
            S := S + '   ' + Tag(W) + '=';

            if Action = IdBottom then
                S := S + Flag(Choice[Id]^.SetZOrderBottom)
            else
                S := S + Flag(Choice[Id]^.SetZOrderTop);
        end;

        Log(S);
    end;

    if Action = IdMove then
        Log('B behind C=' + Flag(Choice[IdB]^.SetZOrder(Choice[IdC])));

    Log('Current   QW_TOP / QW_NEXT' + Chain(Radios));
    Log('WinEnumDlgItem   first, next and last in group    previous and next tab');
    Log('Style is QWL_STYLE in hex. A and C start with WS_GROUP and WS_TABSTOP.');

    for Id := IdA to IdC do
    begin
        W := Choice[Id]^.HWindow;
        S := Tag(W) + '   group ' + Item(edi_FirstGroupItem) +
            ' ' + Item(edi_NextGroupItem) + ' ' + Item(edi_LastGroupItem);

        Log(
            S + '    tab ' + Item(edi_PrevTabItem) + ' ' + Item(edi_NextTabItem) +
                '    style ' + Hex32(WinQueryWindowULong(W, qwl_Style))
        );
    end;

    Log('Click a radio. After each arrow key or Tab, click Read for a fresh sample.');
end;

procedure TOrder.WMRefresh(var Msg: TMessage);
begin
    if Ready then
        Status^.Display('Latest   ' + Selection);

    Msg.Result := NoParameter;
end;

procedure TOrder.WMCommand(var Msg: TMessage);
begin
    case Msg.Param1Lo of
        IdEnum:
            Enumerate;

        IdHit:
            HitTests;

        IdBottom, IdTop, IdMove, IdRead:
            RadioPage(Msg.Param1Lo);

        IdClear:
            Count := 0;

        IdClose:
            begin
                Application^.Quit(True);

                Exit;
            end;

        else
            inherited WMCommand(Msg);

            Exit;
    end;

    Flush;
end;

procedure TOrder.WMPurpose(var Msg: TMessage);
begin
    if Msg.Param1Lo <> IdPurpose then
    begin
        DefWndProc(Msg);

        Exit;
    end;

    ShowMessage(HWindow, PurposeText, AppTitle);

    Msg.Result := HelpHandled;
end;

procedure TOrder.SetupWindow;
var
    Button: PAction;
    I: Long;
    Purpose: PHelpButton;
begin
    Count := 0;
    Ready := False;
    Statics := New(PPanel, InitPanel(@Self, IdStaticPanel, StaticY, SampleHeight));
    Sample[IdX] := New(PSample, InitSample(Statics, IdX, 'X text', ss_Text));
    Sample[IdY] := New(PSample, InitSample(Statics, IdY, nil, ss_FgndFrame));
    Sample[IdZ] := New(PSample, InitSample(Statics, IdZ, 'Z group', ss_GroupBox));
    Radios := New(PPanel, InitPanel(@Self, IdRadioPanel, RadioY, ButtonHeight));
    Choice[IdA] := New(PChoice, InitChoice(Radios, IdA, 'Radio A'));
    Choice[IdB] := New(PChoice, InitChoice(Radios, IdB, 'Radio B'));
    Choice[IdC] := New(PChoice, InitChoice(Radios, IdC, 'Radio C'));
    Status := New(PLine, Init(@Self, IdStatus, nil, Edge, StatusY, PageWidth, RowHeight, MaxCaption));

    for I := 1 to RowCount do
        Rows[I] := New(
            PLine,
            Init(
                @Self,
                IdRows + I - 1,
                nil,
                Edge,
                FirstY - (I - 1) * RowHeight,
                PageWidth,
                RowHeight,
                MaxCaption
            )
        );

    New(Button, InitAction(@Self, IdEnum, '~Enum'));
    New(Button, InitAction(@Self, IdHit, '~Hit'));
    New(Button, InitAction(@Self, IdBottom, '~Bottom'));
    New(Button, InitAction(@Self, IdTop, '~Top'));
    New(Button, InitAction(@Self, IdMove, '~Move B'));
    New(Button, InitAction(@Self, IdRead, '~Read'));
    New(Button, InitAction(@Self, IdClear, 'C~lear'));
    New(Button, InitAction(@Self, IdClose, 'Close'));
    New(
        Purpose,
        Init(@Self, IdPurpose, '~Help', Edge + ActionCount * ButtonStep, Edge, ButtonWidth, ButtonHeight)
    );
    inherited SetupWindow;

    Ready := True;

    Log('Enum compares two passes across NULL with a fresh enumeration.');
    Log('Hit queries X text, Y frame and Z group at the corner and center.');
    Log('Bottom and Top reorder A, B and C in that sequence. Move B places B behind C.');
    Log('Read shows the current radio groups, tab order, focus and checks.');
    Log('Clear leaves all controls, checks and orders untouched.');
    Flush;
end;

procedure TOrder.Paint(PS: HPS; var Rect: RectL);
begin
    WinFillRect(PS, Rect, sysclr_DialogBackground);
end;

constructor TOrderFrame.Init;
begin
    inherited Init(nil, AppTitle);

    Attr.ID := NoResource;
    flCreate := fcf_TitleBar or fcf_SysMenu or fcf_DlgBorder;
    Attr.X := Origin;
    Attr.Y := Origin;
    Attr.W := ClientWidth + FrameSides * WinQuerySysValue(hwnd_Desktop, sv_CxDlgFrame);
    Attr.H := ClientHeight + FrameSides * WinQuerySysValue(hwnd_Desktop, sv_CyDlgFrame) +
        WinQuerySysValue(hwnd_Desktop, sv_CyTitleBar);
end;

procedure TOrderFrame.InitClientWindow;
begin
    ClientWnd := New(POrder, Init(@Self, nil));
end;

procedure TOrderApp.InitMainWindow;
begin
    MainWindow := New(POrderFrame, Init);
end;

begin
    App.Init(AppTitle);
    App.Run;
    App.Done;
end.
