program PMDlg;
{$PMTYPE PM}

{ PM Dialog Template 1.0. Build a packed DLGTEMPLATE in guest memory,
  process the dialog and inspect its handle before explicit destruction. }

uses
    PMApp, Strings, OS2Def, OS2PMApi;

const
    { Help belongs to the probe, outside the measured control IDs. }
    IdPurpose = 975;
    HelpHandled = 0; { WM_HELP has no return data. }
    PurposeText = 'Compare focus, owner and entry sizes in an OS/2 dialog template. ' +
        'Open it, edit a field and dismiss it. Try Reuse and Edit hidden ' +
        'to see which values the dialog keeps.';

    AppTitle = 'PM Dialog Template 1.0';
    DialogTitle = 'Entry sizes';
    InitialText = 'projects.xls';
    NoHandle = 0;
    NoResource = 0;
    NoCalls = 0;
    NoStyle = 0;
    NoFlags = 0;
    NoData = $FFFF; { DLGTITEM has no control or presentation data. }
    ClassMask = $FFFF; { Low word of a predefined WC_* class. }
    DialogCodePage = 850;
    Measure = -1; { Signed DLGTITEM dimension for ES_AUTOSIZE. }
    EntryLimit = 12; { Same text limit as PMBOUND. }
    TextLimit = 48;
    ResultLimit = 90;

    IdDialog = 470;
    IdEntry = 100;
    IdLabel = 200;
    IdReport = 300;
    IdCell = 320;
    IdOpen = 401;
    IdClose = 402;
    IdReuse = 403;
    IdEarly = 404;
    IdEdit = 405;
    IdOwner = 406;
    IdHelper = 471;
    HelperExtent = 1; { A hidden desktop sibling needs no client area beyond one pel. }
    OwnerResult = 74; { Dismiss the hidden dialog before dropping its owner. }
    EarlyResult = 73; { Distinguish a reply from WM_INITDLG from OK and Cancel. }
    EditedText = 'hidden.xls';

    { Child order in the template. The dialog occupies item zero. }
    FirstItem = 1;
    ColumnCount = 2;
    FixedRow = 1;
    WidthRow = 2;
    HeightRow = 3;
    BothRow = 4;
    FieldCount = BothRow * ColumnCount;
    FirstWait = 1;
    SecondWait = 2;
    WaitRow = 1;
    BackRow = 2;
    TextRow = 3;
    InitRow = 4;
    FocusItem = WidthRow * ColumnCount; { Automatic width with ES_MARGIN. }
    PlainHeader = FieldCount + 1;
    MarginHeader = PlainHeader + 1;
    FirstLabel = MarginHeader + 1;
    ConfirmItem = FirstLabel + BothRow;
    CancelItem = ConfirmItem + 1;
    ChildCount = CancelItem;

    { Signed lower-left dialog units. Leave space for PM's frame and title. }
    DialogX = 32;
    DialogY = 42;
    DialogW = 238;
    DialogH = 148;
    LabelX = 9;
    PlainX = 68;
    MarginX = 149;
    LabelW = 56;
    HeaderW = 76;
    TextH = 10;
    HeaderY = 118;
    RowStep = 20;
    FieldW = 50;
    FieldH = 8;
    ActionY = 10;
    ActionW = 44;
    ActionH = 14;

    { Main client layout in PM pels. }
    Origin = 0;
    Sides = 2;
    Edge = 12;
    InnerW = 544;
    ClientW = InnerW + Sides * Edge;
    Actions = IdOwner - IdOpen + 1;
    ButtonStep = (InnerW + Edge) div (Actions + 1); { Include Help after the commands. }
    ButtonW = ButtonStep - Edge;
    ButtonH = 26;
    CloseX = Edge + ButtonStep;
    ReuseX = CloseX + ButtonStep;
    EarlyX = ReuseX + ButtonStep;
    EditX = EarlyX + ButtonStep;
    OwnerX = EditX + ButtonStep;
    LineH = 20;
    TitleLine = 1;
    InitLine = 2;
    BeforeLine = 3;
    AfterLine = 4;
    DestroyLine = 5;
    HeaderLine = 6;
    LineCount = HeaderLine + BothRow;
    NameW = 92;
    CellW = (InnerW - NameW) div ColumnCount;
    LeftCell = Edge + NameW;
    RightCell = LeftCell + CellW;
    LastY = Edge + ButtonH + Edge;
    ClientH = LastY + LineCount * LineH + Edge;

type
    TCaption = array[0..TextLimit] of Char;
    THeadings = array[FixedRow..BothRow] of PChar;
    TTemplate = packed record
        Layout: DlgTemplate;
        Items: array[FirstItem..ChildCount] of DlgTItem;
        Frame: FrameCData;
        Title: TCaption;
        Captions: array[FirstItem..ChildCount] of TCaption;
    end;

    PLine = ^TLine;
    TLine = object(TStatic)
        procedure Display(Text: String);
    end;

    PAction = ^TAction;
    TAction = object(TButton)
        constructor InitAction(Owner: PWindowsObject; Id, X: Long; Caption: PChar);
    end;

    PField = ^TField;
    TField = object(TEntryField)
        function Reading: String;
        function Value: String;
    end;

    PHelper = ^THelper;
    THelper = object(TWindow)
        constructor InitHelper;
    end;

    PProbe = ^TProbe;
    TProbe = object(TDialog)
        Data: TTemplate;
        Fields: array[FirstItem..FieldCount] of PField;
        FirstFocus, InitCalls, Action: Long;
        AtDismiss: String;
        HelperWindow: HWnd;
        SamePointer: Bool;

        constructor InitProbe(Owner: PWindowsObject);
        procedure Add(Item, Id: Long; ClassName, Caption: PChar; Style, X, Y, W, H: Long);
        procedure AddPair(Row, W, H, Style: Long; Caption: PChar);
        function Create: Bool; virtual;
        procedure WMInitDlg(var Msg: TMessage); virtual wm_First + wm_InitDlg;
        procedure SetupWindow; virtual;
        procedure WMCommand(var Msg: TMessage); virtual wm_First + wm_Command;
        procedure EndDlg(aRetValue: Long); virtual;
        function Snapshot: String;
        function Identity: String;
        function Relations: String;
    end;

    PView = ^TView;
    TView = object(TWindow)
        Lines: array[TitleLine..DestroyLine] of PLine;
        Cells: array[FirstItem..FieldCount] of PLine;
        Head, LeftHead, RightHead: PLine;
        Labels: array[FixedRow..BothRow] of PLine;
        Serial: Long;

        procedure Headings(Trace: Bool);
        procedure ReuseProbe(Probe: PProbe);
        procedure OpenProbe(Action: Long);
        procedure SetupWindow; virtual;
        procedure Paint(PS: HPS; var Rect: RectL); virtual;
        procedure WMCommand(var Msg: TMessage); virtual wm_First + wm_Command;
        procedure WMPurpose(var Msg: TMessage); virtual wm_First + wm_Help;
    end;

    PViewFrame = ^TViewFrame;
    TViewFrame = object(TFrameWindow)
        constructor Init;
        procedure InitClientWindow; virtual;
    end;

    TProbeApp = object(TApplication)
        procedure InitMainWindow; virtual;
    end;

var
    App: TProbeApp;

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

function Geometry(X, Y, W, H: Long): String;
begin
    Geometry := Num(X) + ',' + Num(Y) + ' ' + Num(W) + 'x' + Num(H);
end;

procedure TLine.Display(Text: String);
var
    Buffer: array[0..ResultLimit] of Char;
begin
    SetText(StrPCopy(Buffer, Copy(Text, 1, ResultLimit)));
end;

constructor TAction.InitAction(Owner: PWindowsObject; Id, X: Long; Caption: PChar);
begin
    inherited Init(Owner, Id, Caption, X, Edge, ButtonW, ButtonH, False);
end;

function TField.Reading: String;
begin
    UpdateWindowRect;

    Reading := Num(WinQueryWindowUShort(HWindow, qws_Id)) +
        '   ' + Geometry(Attr.X, Attr.Y, Attr.W, Attr.H);
end;

function TField.Value: String;
var
    Buffer: TCaption;
begin
    Buffer[0] := #0;

    GetText(Buffer, SizeOf(Buffer));

    Value := '[' + StrPas(Buffer) + ']';
end;

constructor THelper.InitHelper;
begin
    { A hidden desktop sibling. PMApp has no children to close on its behalf. }
    inherited Init(nil, 'PMDLG owner');
    DisableAutoCreate;

    Attr.ID := IdHelper;
    Attr.Style := NoStyle;
    Attr.X := Origin;
    Attr.Y := Origin;
    Attr.W := HelperExtent;
    Attr.H := HelperExtent;
end;

procedure TProbe.Add(Item, Id: Long; ClassName, Caption: PChar; Style, X, Y, W, H: Long);
var
    Child: PDlgTItem;
begin
    Child := @Data.Items[Item];

    StrPCopy(Data.Captions[Item], StrPas(Caption));

    Child^.offClassName := ULong(ClassName) and ClassMask;
    Child^.cchText := StrLen(Data.Captions[Item]);
    Child^.offText := ULong(@Data.Captions[Item]) - ULong(@Data);
    Child^.flStyle := ws_Visible or Style;
    Child^.X := X;
    Child^.Y := Y;
    Child^.cx := W;
    Child^.cy := H;
    Child^.id := Id;
    Child^.offPresParams := NoData;
    Child^.offCtlData := NoData;
end;

procedure TProbe.AddPair(Row, W, H, Style: Long; Caption: PChar);
var
    Plain, Margin, LabelItem, Y: Long;
begin
    Margin := Row * ColumnCount;
    Plain := Margin - 1;
    LabelItem := FirstLabel + Row - FixedRow;
    Y := HeaderY - Row * RowStep;
    Style := Style or ws_TabStop or es_AutoScroll;

    Add(Plain, IdEntry + Plain, wc_EntryField, InitialText, Style, PlainX, Y, W, H);
    Add(Margin, IdEntry + Margin, wc_EntryField, InitialText, Style or es_Margin, MarginX, Y, W, H);
    Add(LabelItem, IdLabel + LabelItem, wc_Static, Caption, ss_Text, LabelX, Y, LabelW, TextH);
end;

constructor TProbe.InitProbe(Owner: PWindowsObject);
begin
    inherited Init(Owner, IdDialog);
    DisableAutoCreate;
    DisableCenterDialog;

    InitCalls := NoCalls;
    FirstFocus := NoHandle;
    SamePointer := False;
    HelperWindow := NoHandle;

    { FRAMECDATA and all caption offsets are relative to the packed header. }
    FillChar(Data, SizeOf(Data), 0);

    Data.Frame.cb := SizeOf(Data.Frame);
    Data.Frame.flCreateFlags := fcf_TitleBar or fcf_SysMenu or fcf_DlgBorder;

    StrPCopy(Data.Title, DialogTitle);

    with Data.Layout do
    begin
        cbTemplate := SizeOf(Data);
        codepage := DialogCodePage;
        offadlgti := SizeOf(DlgTemplate) - SizeOf(DlgTItem);
        iItemFocus := FocusItem;
        adlgti.cChildren := ChildCount;
        adlgti.offClassName := ULong(wc_Frame) and ClassMask;
        adlgti.cchText := StrLen(Data.Title);
        adlgti.offText := ULong(@Data.Title) - ULong(@Data);
        adlgti.flStyle := fs_DlgBorder;
        adlgti.X := DialogX;
        adlgti.Y := DialogY;
        adlgti.cx := DialogW;
        adlgti.cy := DialogH;
        adlgti.id := IdDialog;
        adlgti.offPresParams := NoData;
        adlgti.offCtlData := ULong(@Data.Frame) - ULong(@Data);
    end;

    AddPair(FixedRow, FieldW, FieldH, NoStyle, 'Fixed');
    AddPair(WidthRow, Measure, FieldH, es_AutoSize, 'Width');
    AddPair(HeightRow, FieldW, Measure, es_AutoSize, 'Height');
    AddPair(BothRow, Measure, Measure, es_AutoSize, 'Both');
    Add(PlainHeader, IdLabel + PlainHeader, wc_Static, 'Plain', ss_Text, PlainX, HeaderY, HeaderW, TextH);
    Add(
        MarginHeader,
        IdLabel + MarginHeader,
        wc_Static,
        'ES_MARGIN',
        ss_Text,
        MarginX,
        HeaderY,
        HeaderW,
        TextH
    );
    Add(ConfirmItem, id_Ok, wc_Button, '~OK', ws_TabStop or bs_Default, PlainX, ActionY, ActionW, ActionH);
    Add(
        CancelItem,
        id_Cancel,
        wc_Button,
        '~Cancel',
        ws_TabStop or bs_PushButton,
        MarginX,
        ActionY,
        ActionW,
        ActionH
    );
end;

function TProbe.Create: Bool;
var
    RequestedOwner: HWnd;
begin
    { TDialog.Init supplies PMAppDlgProc and @Self. WinCreateDlg takes
      an in-memory template in place of the module and resource ID. }
    IsModal := True;

    if HelperWindow = NoHandle then
        RequestedOwner := GetHOwner
    else
        RequestedOwner := HelperWindow;

    HWindow := WinCreateDlg(hwnd_Desktop, RequestedOwner, WndProc, Data.Layout, Attr.Params);
    Create := HWindow <> NoHandle;
end;

procedure TProbe.WMInitDlg(var Msg: TMessage);
begin
    Inc(InitCalls);

    if Msg.Param1 <> NoHandle then
        FirstFocus := WinQueryWindowUShort(Msg.Param1, qws_Id);

    SamePointer := Pointer(Msg.Param2) = @Self;

    inherited WMInitDlg(Msg);

    if Action = IdEarly then
        EndDlg(EarlyResult);

    Msg.Result := Long(False); { Leave PM's initial focus unchanged. }
end;

procedure TProbe.SetupWindow;
var
    Item: Long;
    LabelLine: PLine;
    Button: PAction;
begin
    for Item := FirstItem to FieldCount do
        Fields[Item] := New(PField, InitResource(@Self, IdEntry + Item, EntryLimit));

    for Item := PlainHeader to ConfirmItem - 1 do
        New(LabelLine, InitResource(@Self, IdLabel + Item, TextLimit));

    New(Button, InitResource(@Self, id_Ok));
    New(Button, InitResource(@Self, id_Cancel));
    inherited SetupWindow;
end;

procedure TProbe.WMCommand(var Msg: TMessage);
begin
    case Msg.Param1Lo of
        id_Ok, id_Cancel:
            EndDlg(Msg.Param1Lo);

        else
            inherited WMCommand(Msg);
    end;
end;

procedure TProbe.EndDlg(aRetValue: Long);
begin
    { TDialog.EndDlg also destroys the window. Preserve the live handle
      until the caller has recorded the result of WinProcessDlg. }
    if (Action = IdReuse) or (Action = IdEdit) then
        AtDismiss := Snapshot;

    WinDismissDlg(HWindow, aRetValue);
end;

function CurrentFocus: String;
var
    Handle: HWnd;
begin
    Handle := WinQueryFocus(hwnd_Desktop);

    if Handle = NoHandle then
        CurrentFocus := 'none'
    else
        CurrentFocus := Num(WinQueryWindowUShort(Handle, qws_Id));
end;

function TProbe.Snapshot: String;
begin
    Snapshot := 'Focus ' + CurrentFocus + '   F' + Flag(WinIsWindowEnabled(GetFrame^.HWindow)) +
        ' C' + Flag(WinIsWindowEnabled(GetHOwner)) +
        ' D' + Flag(WinIsWindowEnabled(HWindow)) +
        ' V' + Flag(WinIsWindowVisible(HWindow));
end;

function TProbe.Identity: String;
var
    Buffer: TCaption;
    Position: Swp;
    Caption: String;
begin
    Buffer[0] := #0;

    WinQueryWindowText(HWindow, SizeOf(Buffer), Buffer);

    Caption := StrPas(Buffer) + '   ID ' + Num(WinQueryWindowUShort(HWindow, qws_Id));

    if WinQueryWindowPos(HWindow, Position) then
        Caption := Caption + '   ' + Geometry(Position.X, Position.Y, Position.cx, Position.cy);

    Identity := Caption;
end;

function TProbe.Relations: String;
var
    Owner: HWnd;
    Description: String;
begin
    Owner := WinQueryWindow(HWindow, qw_Owner);

    if Owner = NoHandle then
        Description := 'none'
    else if Owner = HelperWindow then
        Description := 'helper'
    else if Owner = GetFrame^.HWindow then
        Description := 'frame'
    else if Owner = GetHOwner then
        Description := 'client'
    else
        Description := Num(Owner);

    Relations := 'Init ' + Num(InitCalls) + '   Focus ' + Num(FirstFocus) +
        '   Self ' + Flag(SamePointer) + '   Desktop ' +
        Flag(WinQueryWindow(HWindow, qw_Parent) = hwnd_Desktop) +
        '   Owner ' + Description;
end;

function State(Handle: HWnd): String;
var
    FrameFlags: SmallWord;
begin
    if not WinIsWindow(HAnchor, Handle) then
        State := 'Live 0'
    else
    begin
        FrameFlags := WinQueryWindowUShort(Handle, qws_Flags);
        State := 'Live 1   Visible ' + Flag(WinIsWindowVisible(Handle)) +
            '   Dismissed ' + Flag((FrameFlags and ff_DlgDismissed) <> NoFlags) +
            '   Result ' + Num(WinQueryWindowUShort(Handle, qws_Result));
    end;
end;

procedure TView.Headings(Trace: Bool);
const
    Sizes: THeadings = ('Fixed', 'Width', 'Height', 'Both');
    Stages: THeadings = ('Dismiss', 'Return', 'Field 104', 'Init');

var
    Row, Item: Long;
begin
    if Trace then
    begin
        Head^.Display('Trace');
        LeftHead^.Display('First wait');
        RightHead^.Display('Second wait');

        for Row := FixedRow to BothRow do
            Labels[Row]^.Display(StrPas(Stages[Row]));
    end
    else
    begin
        Head^.Display('Sizing');
        LeftHead^.Display('Plain   ID   x,y w x h');
        RightHead^.Display('ES_MARGIN   ID   x,y w x h');

        for Row := FixedRow to BothRow do
            Labels[Row]^.Display(StrPas(Sizes[Row]));
    end;

    for Item := FirstItem to FieldCount do
        Cells[Item]^.Display('');
end;

function TraceCell(Row, Pass: Long): Long;
begin
    TraceCell := (Row - 1) * ColumnCount + Pass;
end;

procedure TView.ReuseProbe(Probe: PProbe);
var
    Handle, Field: HWnd;
    Pass, Line: Long;
    FrameFlags: SmallWord;
    Code: ULong;
    Back: String;
begin
    Handle := Probe^.HWindow;
    Field := Probe^.GetItemHandle(IdEntry + FocusItem);

    Lines[TitleLine]^.Display('Reuse ' + Num(Serial) + '   ' + Probe^.Identity);
    Lines[AfterLine]^.Display('');

    for Pass := FirstWait to SecondWait do
    begin
        Probe^.AtDismiss := 'No dismissal';
        Code := WinProcessDlg(Handle);

        if Pass = FirstWait then
            Line := InitLine
        else
            Line := AfterLine;

        if not WinIsWindow(HAnchor, Handle) then
        begin
            Lines[Line]^.Display('Return ' + Num(Code) + '   Live 0');

            Exit;
        end;

        Back := Probe^.Snapshot;

        Lines[Line]^.Display('Return ' + Num(Code) + '   ' + State(Handle));
        Cells[TraceCell(WaitRow, Pass)]^.Display(Probe^.AtDismiss);
        Cells[TraceCell(BackRow, Pass)]^.Display(Back);
        Cells[TraceCell(TextRow, Pass)]^.Display(Probe^.Fields[FocusItem]^.Value);
        Cells[TraceCell(InitRow, Pass)]^.Display(
            Num(Probe^.InitCalls) + '   Focus ' + Num(Probe^.FirstFocus)
        );

        if Pass = FirstWait then
        begin
            if Probe^.Action = IdEdit then
                Probe^.Fields[FocusItem]^.SetText(EditedText);

            { Keep the other frame flags and the adjacent QWS_RESULT intact. }
            FrameFlags := WinQueryWindowUShort(Handle, qws_Flags);

            WinSetWindowUShort(Handle, qws_Flags, FrameFlags and not ff_DlgDismissed);
            Lines[BeforeLine]^.Display(
                'After clear   ' + State(Handle) + '   ' + Probe^.Fields[FocusItem]^.Value
            );
        end;
    end;

    Lines[TitleLine]^.Display(
        'Reuse ' + Num(Serial) + '   Same dialog ' + Flag(Probe^.HWindow = Handle) +
            '   Same field ' +
            Flag((Field <> NoHandle) and (Probe^.GetItemHandle(IdEntry + FocusItem) = Field))
    );
end;

procedure TView.OpenProbe(Action: Long);
var
    Probe: PProbe;
    Item: Long;
    Handle: HWnd;
    Code: ULong;
    Trace: Bool;
    Helper: PHelper;
    OwnerHandle, FieldHandle: HWnd;
    Cleanup: String;
begin
    Inc(Serial);

    Trace := (Action = IdReuse) or (Action = IdEdit);

    Headings(Trace);

    Helper := nil;

    if Action = IdOwner then
    begin
        Helper := New(PHelper, InitHelper);

        if not Helper^.Create then
        begin
            Lines[TitleLine]^.Display('Could not create the temporary owner.');
            Dispose(Helper, Done);

            Exit;
        end;
    end;

    Probe := New(PProbe, InitProbe(@Self));
    Probe^.Action := Action;

    if Helper <> nil then
        Probe^.HelperWindow := Helper^.HWindow;

    if not Probe^.Create then
    begin
        Lines[TitleLine]^.Display('WinCreateDlg failed on run ' + Num(Serial));
        Dispose(Probe, Done);

        if Helper <> nil then
            Helper^.CloseWindow;

        Exit;
    end;

    Handle := Probe^.HWindow;

    if Trace then
        ReuseProbe(Probe)
    else
    begin
        Lines[TitleLine]^.Display('Run ' + Num(Serial) + '   ' + Probe^.Identity);
        Lines[InitLine]^.Display(Probe^.Relations);
        Lines[BeforeLine]^.Display('Before   ' + State(Handle));

        for Item := FirstItem to FieldCount do
            Cells[Item]^.Display(Probe^.Fields[Item]^.Reading);

        if Helper <> nil then
        begin
            FieldHandle := Probe^.GetItemHandle(IdEntry + FocusItem);

            Probe^.EndDlg(OwnerResult);
        end;

        Code := WinProcessDlg(Handle);

        Lines[AfterLine]^.Display('Return ' + Num(Code) + '   ' + State(Handle));
    end;

    Cleanup := 'After cleanup   ';

    if Helper <> nil then
    begin
        OwnerHandle := Helper^.HWindow;

        { Only PM owns the relationship between the helper and the dialog. }
        Helper^.CloseWindow;

        Cleanup := 'After owner   Owner ' + Flag(WinIsWindow(HAnchor, OwnerHandle)) +
            '   Dialog ' + Flag(WinIsWindow(HAnchor, Handle)) +
            '   Field ' + Flag(WinIsWindow(HAnchor, FieldHandle)) +
            '   Final ';
    end;

    if WinIsWindow(HAnchor, Handle) then
    begin
        Probe^.IsModal := False;

        Probe^.CloseWindow;
    end;

    Lines[DestroyLine]^.Display(Cleanup + State(Handle));
end;

procedure TView.WMCommand(var Msg: TMessage);
begin
    case Msg.Param1Lo of
        IdOpen, IdReuse, IdEarly, IdEdit, IdOwner:
            OpenProbe(Msg.Param1Lo);

        IdClose:
            Application^.Quit(True);

        else
            inherited WMCommand(Msg);
    end;
end;

procedure TView.Paint(PS: HPS; var Rect: RectL);
begin
    WinFillRect(PS, Rect, sysclr_DialogBackground);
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

procedure TView.SetupWindow;
var
    Row, Y, Right: Long;
    Button: PAction;
    Purpose: PHelpButton;
begin
    Serial := NoCalls;

    for Row := TitleLine to DestroyLine do
        Lines[Row] := New(
            PLine,
            Init(
                @Self,
                IdReport + Row,
                nil,
                Edge,
                LastY + (LineCount - Row) * LineH,
                InnerW,
                LineH,
                ResultLimit
            )
        );

    Y := LastY + BothRow * LineH;
    Head := New(PLine, Init(@Self, IdReport + HeaderLine, nil, Edge, Y, NameW, LineH, TextLimit));
    LeftHead := New(PLine, Init(@Self, IdCell + PlainHeader, nil, LeftCell, Y, CellW, LineH, TextLimit));
    RightHead := New(PLine, Init(@Self, IdCell + MarginHeader, nil, RightCell, Y, CellW, LineH, TextLimit));

    for Row := FixedRow to BothRow do
    begin
        Dec(Y, LineH);

        Right := Row * ColumnCount;
        Labels[Row] := New(
            PLine,
            Init(@Self, IdReport + HeaderLine + Row, nil, Edge, Y, NameW, LineH, TextLimit)
        );
        Cells[Right - 1] := New(
            PLine,
            Init(@Self, IdCell + Right - 1, nil, LeftCell, Y, CellW, LineH, TextLimit)
        );
        Cells[Right] := New(PLine, Init(@Self, IdCell + Right, nil, RightCell, Y, CellW, LineH, TextLimit));
    end;

    New(Button, InitAction(@Self, IdOpen, Edge, '~Open'));
    New(Button, InitAction(@Self, IdClose, CloseX, 'Close'));
    New(Button, InitAction(@Self, IdReuse, ReuseX, '~Reuse'));
    New(Button, InitAction(@Self, IdEarly, EarlyX, '~Early'));
    New(Button, InitAction(@Self, IdEdit, EditX, 'Edit ~hidden'));
    New(Button, InitAction(@Self, IdOwner, OwnerX, 'O~wner'));
    New(Purpose, Init(@Self, IdPurpose, '~Help', OwnerX + ButtonStep, Edge, ButtonW, ButtonH));
    inherited SetupWindow;
    Headings(False);
    Lines[TitleLine]^.Display('Open the dialog. Compare the eight fields. Choose OK or Cancel.');
    Lines[InitLine]^.Display('Open it again to repeat with the other button.');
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

procedure TProbeApp.InitMainWindow;
begin
    MainWindow := New(PViewFrame, Init);
end;

begin
    App.Init(AppTitle);
    App.Run;
    App.Done;
end.
