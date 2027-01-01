program PMList;
{$PMTYPE PM}

{ PM List Probe 1.0. Read the three stock controls on command.
  Only the LS_OWNERDRAW list supplies its own item artwork. }

uses
    PMApp, Strings, OS2Def, OS2PMApi;

const
    { Help belongs to the probe, outside the measured control IDs. }
    IdPurpose = 975;
    HelpHandled = 0; { WM_HELP has no return data. }
    PurposeText = 'Compare a list, a combo box and a list drawn by the application. ' +
        'Scroll and press Read. Compare the top and selected rows, ' +
        'item tags and drawing counts.';

    AppTitle = 'PM List Probe 1.0';
    NoResource = 0;
    NoHandle = 0;
    DefaultDraw = 0;
    Drawn = 1;
    Unselected = 0;
    FirstIndex = 0;
    Seed = 1; { Kilo in the original input sequence. }
    ScrollIndex = 5;
    NullTerminated = -1;
    MaxCaption = 100;
    TextLimit = 72;
    Preview = 12;
    FirstTag = 700;
    RowCount = 18;

    { Deliberately unsorted, with distinct first letters for the PM sorter. }
    Names: array[1..RowCount] of String[9] = (
        'Kilo',
        'Baker',
        'Hotel',
        'Delta',
        'Oscar',
        'Echo',
        'India',
        'Charlie',
        'Romeo',
        'Foxtrot',
        'Golf',
        'Lima',
        'November',
        'Alpha',
        'Mike',
        'Papa',
        'June',
        'Quebec'
    );

    IdList = 101;
    IdCombo = 102;
    IdDraw = 103;
    IdTop = 201;
    IdHome = 202;
    IdUp = 203;
    IdDown = 204;
    IdNext = 205;
    IdHeight = 206;
    IdWidth = 207;
    IdComboOff = 208;
    IdEditOff = 209;
    IdListOff = 210;
    IdEnable = 211;
    IdDrawNext = 212;
    IdRead = 213;
    IdClose = 214;
    IdAfter = 215;
    IdAppend = 216;
    IdBatchUp = 217;
    IdBatchDown = 218;
    IdResetStock = 219;
    IdBlank = 220;
    IdResetPaint = 221;
    IdRows = 301;
    IdListTitle = 311;
    IdComboTitle = 312;
    IdDrawTitle = 313;

    { PM client pels. Both adjustable lists have LS_HORZSCROLL. }
    Origin = 0;
    Sides = 2;
    Edge = 8;
    Gap = 6;
    ButtonW = 84;
    ButtonH = 26;
    Columns = 7;
    ButtonRows = 3;
    PageW = Columns * (ButtonW + Gap) - Gap;
    ClientW = PageW + Sides * Edge;
    LineH = 19;
    ActionRow = 1;
    StockRow = 2;
    ComboRow = 3;
    OwnerRow = 4;
    CallRow = 5;
    RectRow = 6;
    CountRow = 7;
    FocusRow = 8;
    LineCount = FocusRow;
    StatusY = Edge + ButtonRows * (ButtonH + Gap) - Gap + Edge;
    BoxY = StatusY + LineCount * LineH + Edge;
    BoxH = 150;
    BoxW = 204;
    ComboX = Edge + BoxW + Gap;
    DrawX = ComboX + BoxW + Gap;
    TitleY = BoxY + BoxH + Gap;
    ClientH = TitleY + LineH + Edge;
    ItemH = 22;
    TallH = 32;
    ItemW = 272;
    WideW = 480;
    ShortW = 140;
    MarkSize = 8;
    MarkGap = 4;

type
    PStock = ^TStock;
    TStock = object(TListBox)
        constructor InitList(Owner: PWindowsObject);
        procedure SetupWindow; virtual;
        function Fill(Position: Long): String;
    end;

    PSimple = ^TSimple;
    TSimple = object(TComboBox)
        constructor InitSimple(Owner: PWindowsObject);
        procedure SetupWindow; virtual;
        function ChildState(Id: Long): String;
        function SetChild(Id: Long; OnOff: Bool): String;
        function Reading: String;
    end;

    PPaintList = ^TPaintList;
    TPaintList = object(TListBox)
        Measures, Draws, Changes, LastMeasure: Long;
        LastDraw: String[MaxCaption];

        constructor InitPaint(Owner: PWindowsObject);
        procedure AddRows;
        procedure SetupWindow; virtual;
        procedure WMMeasureItem(var Msg: TMessage); virtual wm_First + wm_MeasureItem;
        procedure WMDrawItem(var Msg: TMessage); virtual wm_First + wm_DrawItem;
    end;

    PAction = ^TAction;
    TAction = object(TButton)
        constructor InitAction(Owner: PWindowsObject; Id: Long; Caption: PChar);
    end;

    PLine = ^TLine;
    TLine = object(TStatic)
        procedure Display(Text: String);
    end;

    PListView = ^TListView;
    TListView = object(TWindow)
        Stock: PStock;
        Combo: PSimple;
        Painted: PPaintList;
        Lines: array[1..LineCount] of PLine;
        Last: String[MaxCaption];
        Selects, Scrolls: array[IdList..IdDraw] of Long;
        Edits, LastId, LastCode: Long;
        Tall, Wide: Boolean;

        procedure SetupWindow; virtual;
        procedure Paint(PS: HPS; var Rect: RectL); virtual;
        procedure Report;
        procedure SetTop(Index: Long);
        procedure ResizeItems(Height: Boolean);
        procedure InsertBatch(Box: PListBox; Position: Long);
        procedure WMControl(var Msg: TMessage); virtual wm_First + wm_Control;
        procedure WMCommand(var Msg: TMessage); virtual wm_First + wm_Command;
        procedure WMPurpose(var Msg: TMessage); virtual wm_First + wm_Help;
    end;

    PListFrame = ^TListFrame;
    TListFrame = object(TFrameWindow)
        constructor Init;
        procedure InitClientWindow; virtual;
    end;

    TListApp = object(TApplication)
        procedure InitMainWindow; virtual;
    end;

var
    App: TListApp;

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

{ Use the first word returned by PM to keep the selected and endpoint
  names legible even when the list is horizontally scrolled. }
function ItemText(Box: PListBox; Index: Long): String;
var
    Buffer: array[0..MaxCaption] of Char;
    Text: String;
begin
    Buffer[0] := #0;

    if (Index >= FirstIndex) and (Index < Box^.GetCount) then
        Box^.GetString(Buffer, Index, SizeOf(Buffer));

    Text := StrPas(Buffer);
    ItemText := Copy(Text, 1, Pos(' ', Text + ' ') - 1);
end;

function ListReading(Box: PListBox): String;
var
    Index: Long;
    S: String;
begin
    Index := Box^.GetSelIndex;
    S := 'top ' + Num(Box^.GetTopIndex) + '   sel ' + Num(Index);

    if Index >= FirstIndex then
        S := S + '   tag ' + Num(Box^.GetHandle(Index)) + '   ' + ItemText(Box, Index);

    ListReading := S;
end;

function SelectNext(Box: PListBox): String;
var
    Index: Long;
begin
    Index := Box^.GetSelIndex + 1;

    if Index >= Box^.GetCount then
        Index := FirstIndex;

    SelectNext := 'Select ' + Num(Box^.GetID) +
        ' row ' + Num(Index) + '   rc ' + Flag(Box^.SetSelIndex(Index));
end;

constructor TStock.InitList(Owner: PWindowsObject);
begin
    inherited Init(Owner, IdList, Edge, BoxY, BoxW, BoxH);

    Attr.Style := Attr.Style or ls_NoAdjustPos or ls_HorzScroll;
end;

procedure TStock.SetupWindow;
begin
    inherited SetupWindow;
    Fill(lit_End);
end;

function TStock.Fill(Position: Long): String;
var
    I, Index, Failed: Long;
    Text: array[0..MaxCaption] of Char;
begin
    ClearList;
    SetAddPos(Position);

    Failed := 0;

    for I := 1 to RowCount do
    begin
        Index := SmallInt(
            AddString(
                StrPCopy(
                    Text,
                    Names[I] + '   | 0123456789   | ABCDEFGHIJ   | KLMNOPQRST   | UVWXYZ   | end'
                )
            )
        );

        if Index < FirstIndex then
            Inc(Failed)
        else
        begin
            SetHandle(FirstTag + I, Index);

            { Later sorted inserts can move this selected row. }
            if I = Seed then
                SetSelIndex(Index);
        end;
    end;

    Fill := 'LM_INSERTITEM ' + Num(Position) +
        '   items ' + Num(GetCount) + '   failures ' + Num(Failed) +
        '   last index ' + Num(Index);
end;

constructor TSimple.InitSimple(Owner: PWindowsObject);
begin
    inherited Init(Owner, IdCombo, ComboX, BoxY, BoxW, BoxH, cbs_Simple, TextLimit);
end;

procedure TSimple.SetupWindow;
var
    I: Long;
    Buffer: array[0..MaxCaption] of Char;
begin
    inherited SetupWindow;

    for I := 1 to RowCount do
        AddString(StrPCopy(Buffer, Names[I]));

    SetSelIndex(FirstIndex);
end;

{ WC_COMBOBOX creates the CBID_EDIT and CBID_LIST windows itself.
  PMApp has no TWindowsObject for these two handles. }
function TSimple.ChildState(Id: Long): String;
var
    W: HWnd;
begin
    W := WinWindowFromID(HWindow, Id);

    if W = NoHandle then
        ChildState := '-'
    else
        ChildState := Flag(WinIsWindowEnabled(W));
end;

function TSimple.SetChild(Id: Long; OnOff: Bool): String;
var
    W: HWnd;
begin
    W := WinWindowFromID(HWindow, Id);

    if W = NoHandle then
        SetChild := '-'
    else
        SetChild := Flag(WinEnableWindow(W, OnOff));
end;

function TSimple.Reading: String;
var
    Text: array[0..TextLimit] of Char;
begin
    Text[0] := #0;

    GetText(Text, SizeOf(Text));

    Reading := '102   top ' + Num(GetTopIndex) +
        '   sel ' + Num(GetSelIndex) + '   enabled combo/edit/list   ' + Flag(WinIsWindowEnabled(HWindow)) +
        ' ' + ChildState(cbid_Edit) + ' ' + ChildState(cbid_List) +
        '    ' + System.Copy(StrPas(Text), 1, Preview);
end;

constructor TPaintList.InitPaint(Owner: PWindowsObject);
begin
    inherited Init(Owner, IdDraw, DrawX, BoxY, BoxW, BoxH);

    Attr.Style := Attr.Style or ls_NoAdjustPos or ls_HorzScroll or ls_OwnerDraw;
    Measures := 0;
    Draws := 0;
    Changes := 0;
    LastMeasure := lit_None;
    LastDraw := 'No WM_DRAWITEM yet';
end;

procedure TPaintList.SetupWindow;
begin
    inherited SetupWindow;
    AddRows;
end;

procedure TPaintList.AddRows;
var
    I, Index: Long;
    Buffer: array[0..MaxCaption] of Char;
begin
    for I := 1 to RowCount do
    begin
        Index := SmallInt(AddString(StrPCopy(Buffer, Names[I] + '   /   lane ' + Num(I))));

        if Index >= FirstIndex then
            SetHandle(FirstTag + I, Index);
    end;

    SetSelIndex(FirstIndex);
end;

{ PMApp routes the owner's WM_MEASUREITEM and WM_DRAWITEM to this child.
  PM3 returns height in the low SHORT and horizontal width in the high SHORT. }
procedure TPaintList.WMMeasureItem(var Msg: TMessage);
begin
    Inc(Measures);

    LastMeasure := SmallInt(Msg.Param2Lo);
    Msg.Result := mpFrom2Short(ItemH, ItemW);
end;

procedure TPaintList.WMDrawItem(var Msg: TMessage);
var
    Item: POwnerItem;
    R, Mark: RectL;
    Ink, Paper: Long;
    Text: array[0..MaxCaption] of Char;
begin
    Inc(Draws);

    Msg.Result := DefaultDraw;
    Item := POwnerItem(Msg.Param2);

    if Item = nil then
        Exit;

    R := Item^.rclItem;
    LastDraw := 'row ' + Num(Item^.idItem) + '   tag ' + Num(Item^.hItem) +
        '   rect ' + Num(R.xLeft) + ',' + Num(R.yBottom) +
        ' to ' + Num(R.xRight) + ',' + Num(R.yTop) +
        '   state ' + Num(Item^.fsStateOld) + ' to ' + Num(Item^.fsState);

    if (Item^.hps = NoHandle) or (Item^.idItem < FirstIndex) then
        Exit;

    Text[0] := #0;

    if GetString(Text, Item^.idItem, SizeOf(Text)) <= 0 then
        Exit;

    if Item^.fsState <> Unselected then
    begin
        Paper := clr_DarkBlue;
        Ink := clr_White;
    end
    else
    begin
        Paper := clr_White;
        Ink := clr_Black;
    end;

    WinFillRect(Item^.hps, R, Paper);

    Mark.xLeft := R.xLeft + MarkGap;
    Mark.yBottom := R.yBottom + (R.yTop - R.yBottom - MarkSize) div 2;
    Mark.xRight := Mark.xLeft + MarkSize;
    Mark.yTop := Mark.yBottom + MarkSize;

    WinFillRect(Item^.hps, Mark, clr_DarkCyan);

    R.xLeft := Mark.xRight + MarkGap;

    WinDrawText(Item^.hps, NullTerminated, Text, R, Ink, Paper, dt_Left or dt_VCenter);

    { PM4 topic 1600. Suppress default inversion after painting a change. }
    if Item^.fsState <> Item^.fsStateOld then
    begin
        Inc(Changes);

        Item^.fsState := Unselected;
        Item^.fsStateOld := Unselected;
    end;

    Msg.Result := Drawn;
end;

constructor TAction.InitAction(Owner: PWindowsObject; Id: Long; Caption: PChar);
var
    Slot: Long;
begin
    Slot := Id - IdTop;

    inherited Init(
        Owner,
        Id,
        Caption,
        Edge + (Slot mod Columns) * (ButtonW + Gap),
        Edge + (ButtonRows - 1 - Slot div Columns) * (ButtonH + Gap),
        ButtonW,
        ButtonH,
        False
    );

    if Id = IdRead then
        Attr.Style := Attr.Style or bs_NoPointerFocus;
end;

procedure TLine.Display(Text: String);
var
    Buffer: array[0..MaxCaption] of Char;
begin
    SetText(StrPCopy(Buffer, Copy(Text, 1, MaxCaption)));
end;

procedure TListView.Report;
var
    Current: HWnd;
    FocusName: String;
begin
    Current := WinQueryFocus(hwnd_Desktop);

    if Current = NoHandle then
        FocusName := 'none'
    else if Current = Stock^.HWindow then
        FocusName := '101'
    else if Current = Combo^.HWindow then
        FocusName := '102'
    else if Current = Painted^.HWindow then
        FocusName := '103'
    else if Current = WinWindowFromID(Combo^.HWindow, cbid_Edit) then
        FocusName := 'edit'
    else if Current = WinWindowFromID(Combo^.HWindow, cbid_List) then
        FocusName := 'list'
    else
        FocusName := Num(Current);

    Lines[ActionRow]^.Display(Last);
    Lines[StockRow]^.Display(
        '101   ' + ListReading(Stock) + '   first ' + ItemText(Stock, FirstIndex) +
            '   last ' + ItemText(Stock, Stock^.GetCount - 1)
    );
    Lines[ComboRow]^.Display(Combo^.Reading);
    Lines[OwnerRow]^.Display('103   ' + ListReading(Painted));
    Lines[CallRow]^.Display(
        'WM_MEASUREITEM ' + Num(Painted^.Measures) +
            '   index ' + Num(Painted^.LastMeasure) + '    WM_DRAWITEM ' + Num(Painted^.Draws) +
            '   changes ' + Num(Painted^.Changes)
    );
    Lines[RectRow]^.Display(Painted^.LastDraw);
    Lines[CountRow]^.Display(
        'Select 101/102/103   ' + Num(Selects[IdList]) +
            ' ' + Num(Selects[IdCombo]) + ' ' + Num(Selects[IdDraw]) +
            '    Scroll   ' + Num(Scrolls[IdList]) + ' ' + Num(Scrolls[IdCombo]) +
            ' ' + Num(Scrolls[IdDraw]) + '    CBN_EFCHANGE ' + Num(Edits)
    );
    Lines[FocusRow]^.Display(
        'WM_CONTROL   id ' + Num(LastId) + '   code ' + Num(LastCode) +
            '    Focus ' + FocusName + '    Read updates counters'
    );
end;

procedure TListView.SetTop(Index: Long);
var
    A, B, C: Bool;
begin
    A := Stock^.SetTopIndex(Index);
    B := Combo^.SetTopIndex(Index);
    C := Painted^.SetTopIndex(Index);
    Last := 'LM_SETTOPINDEX ' + Num(Index) + '   rc 101/102/103   ' + Flag(A) +
        ' ' + Flag(B) + ' ' + Flag(C);
end;

procedure TListView.ResizeItems(Height: Boolean);
var
    A, B: Bool;
    Size: Long;
begin
    if Height then
    begin
        Tall := not Tall;

        if Tall then
            Size := TallH
        else
            Size := ItemH;

        A := Stock^.SetHeight(Size);
        B := Painted^.SetHeight(Size);
        Last := 'LM_SETITEMHEIGHT ';
    end
    else
    begin
        Wide := not Wide;

        if Wide then
            Size := WideW
        else
            Size := ShortW;

        A := Stock^.SetWidth(Size);
        B := Painted^.SetWidth(Size);
        Last := 'LM_SETITEMWIDTH ';
    end;

    Last := Last + Num(Size) + '   rc 101/103   ' + Flag(A) + ' ' + Flag(B);
end;

{ PM3 topic 2232. Keep the existing rows and compare a numeric index,
  append, either full sort and a null array for an owner-drawn list. }
procedure TListView.InsertBatch(Box: PListBox; Position: Long);
const
    BatchSize = 3;
    Labels: array[1..BatchSize] of String[6] = ('Zulu', 'Able', 'Sierra');

var
    Text: array[1..BatchSize, 0..MaxCaption] of Char;
    Pointers: array[1..BatchSize] of PChar;
    I, Inserted: Long;
begin
    if Box^.GetID = IdDraw then
        Inserted := Box^.InsertMulti(nil, BatchSize, Position)
    else
    begin
        for I := 1 to BatchSize do
            Pointers[I] := StrPCopy(Text[I], Labels[I]);

        Inserted := Box^.InsertMulti(@Pointers, BatchSize, Position);
    end;

    Last := 'LM_INSERTMULTITEMS ' + Num(Box^.GetID) +
        '   index ' + Num(Position) + '   added ' + Num(Inserted) +
        '   total ' + Num(Box^.GetCount);

    if Box^.GetID = IdList then
        Last := Last + '   row 1 ' + ItemText(Box, FirstIndex + 1);
end;

procedure TListView.WMControl(var Msg: TMessage);
var
    Id, Code: Long;
begin
    Id := Msg.Param1Lo;
    Code := Msg.Param1Hi;

    case Id of
        IdList, IdDraw:
            case Code of
                ln_Select:
                    Inc(Selects[Id]);

                ln_Scroll:
                    Inc(Scrolls[Id]);
            end;

        IdCombo:
            case Code of
                cbn_LBSelect:
                    Inc(Selects[Id]);

                cbn_LBScroll:
                    Inc(Scrolls[Id]);

                cbn_EFChange:
                    Inc(Edits);
            end;
    end;

    LastId := Id;
    LastCode := Code;

    inherited WMControl(Msg);
end;

procedure TListView.WMCommand(var Msg: TMessage);
begin
    case Msg.Param1Lo of
        IdTop:
            SetTop(ScrollIndex);

        IdHome:
            SetTop(FirstIndex);

        IdUp:
            Last := Stock^.Fill(lit_SortAscending);

        IdDown:
            Last := Stock^.Fill(lit_SortDescending);

        IdNext:
            Last := SelectNext(Stock);

        IdHeight:
            ResizeItems(True);

        IdWidth:
            ResizeItems(False);

        IdComboOff:
            Last := 'Disable combo   rc ' + Flag(Combo^.Disable);

        IdEditOff:
            Last := 'Disable CBID_EDIT   rc ' + Combo^.SetChild(cbid_Edit, False);

        IdListOff:
            Last := 'Disable CBID_LIST   rc ' + Combo^.SetChild(cbid_List, False);

        IdEnable:
            begin
                Last := 'Enable combo/edit/list   rc ' + Flag(Combo^.Enable);
                Last := Last + ' ' + Combo^.SetChild(cbid_Edit, True);
                Last := Last + ' ' + Combo^.SetChild(cbid_List, True);
            end;

        IdDrawNext:
            Last := SelectNext(Painted);

        IdAfter:
            InsertBatch(Stock, FirstIndex);

        IdAppend:
            InsertBatch(Stock, lit_End);

        IdBatchUp:
            InsertBatch(Stock, lit_SortAscending);

        IdBatchDown:
            InsertBatch(Stock, lit_SortDescending);

        IdResetStock:
            Last := Stock^.Fill(lit_End);

        IdBlank:
            InsertBatch(Painted, FirstIndex);

        IdResetPaint:
            begin
                Painted^.ClearList;
                Painted^.AddRows;

                Last := 'Reset 103   items ' + Num(Painted^.GetCount);
            end;

        IdRead:;

        IdClose:
            begin
                Application^.Quit(True);

                Exit;
            end;

        else
            inherited WMCommand(Msg);

            Exit;
    end;

    Report;
end;

procedure TListView.WMPurpose(var Msg: TMessage);
begin
    if Msg.Param1Lo <> IdPurpose then
    begin
        DefWndProc(Msg);

        Exit;
    end;

    ShowMessage(HWindow, PurposeText, AppTitle);

    Msg.Result := HelpHandled;
end;

procedure TListView.SetupWindow;
const
    Captions: array[IdTop..IdResetPaint] of String[10] = (
        'Top 5',
        'Top 0',
        'Sort A-Z',
        'Sort Z-A',
        'Select +',
        'Height',
        'Width',
        'Combo off',
        'Edit off',
        'List off',
        'Enable',
        'Draw +',
        'Read',
        'Close',
        'After 0',
        'Append',
        'Batch A-Z',
        'Batch Z-A',
        'Reset 101',
        'Blank 103',
        'Reset 103'
    );

var
    I: Long;
    LabelLine: PLine;
    Action: PAction;
    Buffer: array[0..MaxCaption] of Char;
    Purpose: PHelpButton;
begin
    for I := IdList to IdDraw do
    begin
        Selects[I] := 0;
        Scrolls[I] := 0;
    end;

    Edits := 0;
    LastId := NoHandle;
    LastCode := 0;
    Tall := False;
    Wide := False;
    Last := 'Ready   /   Top and selection are zero based';
    Stock := New(PStock, InitList(@Self));
    Combo := New(PSimple, InitSimple(@Self));
    Painted := New(PPaintList, InitPaint(@Self));

    New(LabelLine, Init(@Self, IdListTitle, '101   LS_HORZSCROLL', Edge, TitleY, BoxW, LineH, MaxCaption));
    New(LabelLine, Init(@Self, IdComboTitle, '102   CBS_SIMPLE', ComboX, TitleY, BoxW, LineH, MaxCaption));
    New(
        LabelLine,
        Init(
            @Self,
            IdDrawTitle,
            '103   LS_OWNERDRAW',
            DrawX,
            TitleY,
            BoxW - ButtonW - Gap,
            LineH,
            MaxCaption
        )
    );

    for I := 1 to LineCount do
        Lines[I] := New(
            PLine,
            Init(
                @Self,
                IdRows + I - 1,
                nil,
                Edge,
                StatusY + (LineCount - I) * LineH,
                PageW,
                LineH,
                MaxCaption
            )
        );

    for I := IdTop to IdResetPaint do
        New(Action, InitAction(@Self, I, StrPCopy(Buffer, Captions[I])));

    New(
        Purpose,
        Init(
            @Self,
            IdPurpose,
            '~Help',
            ClientW - Edge - ButtonW,
            TitleY - (ButtonH - LineH) div Sides,
            ButtonW,
            ButtonH
        )
    );
    inherited SetupWindow;
    Report;
end;

procedure TListView.Paint(PS: HPS; var Rect: RectL);
begin
    WinFillRect(PS, Rect, sysclr_DialogBackground);
end;

constructor TListFrame.Init;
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

procedure TListFrame.InitClientWindow;
begin
    ClientWnd := New(PListView, Init(@Self, nil));
end;

procedure TListApp.InitMainWindow;
begin
    MainWindow := New(PListFrame, Init);
end;

begin
    App.Init(AppTitle);
    App.Run;
    App.Done;
end.
