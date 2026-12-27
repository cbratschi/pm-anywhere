program Controls;
{$PMTYPE PM}

{ PM Controls 1.0. The original VP compiler builds a real OS/2 program.
  Every notification below comes from a PM control or a standard dialog.
  The file dialogs report a path only. They never overwrite a document. }

uses
    Strings, OS2Def, OS2PMApi;

const
    AppClass = 'PMControlLab';
    AppTitle = 'PM Controls 1.0';
    NoHandle = 0;
    NoData = 0;
    NoFilter = 0;
    DefaultQueue = 0;
    Origin = 0;
    FrameSides = 2;
    StaticID = $FFFF;

    { Control and command IDs are stable so the example can be driven by
      WinWindowFromID, WM_CONTROL and WM_COMMAND in tests. }
    IdCheck = 101;
    IdThree = 102;
    IdRadioA = 103;
    IdRadioB = 104;
    IdPush = 105;
    IdDisabled = 106;
    IdEntry = 110;
    IdList = 111;
    IdCombo = 112;
    IdEditCombo = 113;
    IdSpin = 114;
    IdSlider = 120;
    IdPalette = 121;
    IdScroll = 122;
    IdBook = 130;
    IdEditor = 131;
    IdRecords = 132;
    IdBookStyle = 133;
    IdStatus = 140;
    IdOpen = 201;
    IdSave = 202;
    IdFont = 203;
    IdMessage = 204;
    IdClose = 205;

    { Menu windows and commands use a separate range from the controls. }
    IdFileMenu = 301;
    IdTestMenu = 302;
    IdHelpMenu = 303;
    IdSubMenu = 304;
    IdDefaultMenu = 305;
    IdToggle = 310;
    IdInactive = 311;
    IdFirst = 312;
    IdSecond = 313;
    IdHelp = 314;

    { Logical pixels, from the lower-left corner of the client. }
    Margin = 10;
    PanelWidth = 196;
    Column = PanelWidth + Margin;
    LeftPanel = Margin;
    MidPanel = LeftPanel + Column;
    RightPanel = MidPanel + Column;
    ClientWidth = RightPanel + Column;
    InnerWidth = PanelWidth - 2 * Margin;
    FirstX = LeftPanel + Margin;
    SecondX = MidPanel + Margin;
    ThirdX = RightPanel + Margin;
    RowHeight = 25;
    FieldHeight = 20;
    ButtonHeight = 24;
    LabelHeight = 16;
    ButtonGap = 8;
    ActionCount = 5;
    ButtonWidth = (ClientWidth - 2 * Margin - (ActionCount - 1) * ButtonGap) div ActionCount;
    ActionStep = ButtonWidth + ButtonGap;
    StatusY = Margin;
    ActionsY = StatusY + RowHeight;
    DetailY = ActionsY + ButtonHeight + Margin;
    DetailHeight = 118;
    DetailTop = DetailY + DetailHeight;
    PanelY = DetailTop + Margin;
    PanelHeight = 238;
    PanelTop = PanelY + PanelHeight;
    ClientHeight = PanelTop + Margin;
    FirstRow = PanelTop - Margin - RowHeight;
    DropHeight = 104;
    FieldStep = 42;
    ListHeight = FirstRow - 3 * FieldStep - PanelY - Margin;
    SpinY = FirstRow - FieldHeight;
    SliderHeight = 36;
    SliderY = SpinY - LabelHeight - SliderHeight - ButtonGap;
    PaletteHeight = 38;
    PaletteY = SliderY - LabelHeight - PaletteHeight - ButtonGap;
    ScrollHeight = 16;
    DetailInnerHeight = DetailHeight - 3 * Margin;
    TabWidth = 46;
    TabHeight = 24;

    { Control ranges and the two-dimensional color grid. }
    FirstIndex = 0;
    PMTrue = 1;  { TRUE for the BOOL parameters of PM messages. }
    Checked = 1;
    Mixed = 2;
    RangeMin = 0;
    RangeMax = 100;
    InitialValue = 25;
    ScrollPage = 10;
    SliderSteps = 11;
    MiddleStep = SliderSteps div 2;
    ColorRows = 2;
    ColorColumns = 4;
    Swatches: array[1..ColorRows, 1..ColorColumns] of Long =
        ((clr_Red, clr_Green, clr_Blue, clr_Yellow),
         (clr_Cyan, clr_Pink, clr_White, clr_Black));
    OneRecord = 1;
    FamilyBytes = 64;
    MaxCaption = 255;
    { BKS_TABBEDDIALOG was added to PM after these VP headers. }
    TabbedDialog = $0800;
    StyleMask = bks_MajorTabRight or bks_MajorTabLeft or bks_MajorTabTop or
        bks_MajorTabBottom or bks_SpiralBind or TabbedDialog;
    RightTabs = 0;
    SpiralTabs = 4;
    BookStyles: array[RightTabs..SpiralTabs] of ULong =
        (bks_MajorTabRight, bks_MajorTabLeft, TabbedDialog or bks_MajorTabTop,
         TabbedDialog or bks_MajorTabBottom, bks_MajorTabRight or bks_SpiralBind);

var
    Anchor: Hab;
    Queue: Hmq;
    Frame, Client, Status, Scroll, Tests: HWnd;
    Flags: ULong;
    Message: QMsg;
    Position: Long;

function Number(Value: Long): String;
var
    S: String;
begin
    Str(Value, S);
    Number := S;
end;

procedure Report(S: String);
var
    Buffer: array[0..MaxCaption] of Char;
begin
    if Status <> NoHandle then
        WinSetWindowText(Status, StrPCopy(Buffer, S));
end;

function Child(Kind, Caption: PChar; Style: ULong; X, Y, W, H: Long;
    Id: ULong; Data: Pointer): HWnd;
begin
    Child := WinCreateWindow(Client, Kind, Caption, ws_Visible or Style,
        X, Y, W, H, Client, hwnd_Top, Id, Data, nil);
end;

procedure LabelAt(Caption: PChar; X, Y: Long);
begin
    Child(wc_Static, Caption, ss_Text, X, Y, InnerWidth, LabelHeight, StaticID, nil);
end;

procedure Panel(Caption: PChar; X, Y, H: Long);
begin
    Child(wc_Static, Caption, ss_GroupBox, X, Y, PanelWidth, H, StaticID, nil);
end;

procedure MakeButtons;
var
    Button: HWnd;
begin
    Panel('Buttons and notebook', LeftPanel, PanelY, PanelHeight);
    Child(wc_Button, '~Check box', bs_AutoCheckBox or ws_TabStop,
        FirstX, FirstRow, InnerWidth, FieldHeight, IdCheck, nil);
    Button := Child(wc_Button, '~Three-state check box', bs_Auto3State or ws_TabStop,
        FirstX, FirstRow - RowHeight, InnerWidth, FieldHeight, IdThree, nil);
    WinSendMsg(Button, bm_SetCheck, Mixed, NoData);
    Button := Child(wc_Button, 'Radio button ~A', bs_AutoRadioButton or ws_Group or ws_TabStop,
        FirstX, FirstRow - 2 * RowHeight, InnerWidth, FieldHeight, IdRadioA, nil);
    WinSendMsg(Button, bm_SetCheck, Checked, NoData);
    Child(wc_Button, 'Radio button ~B', bs_AutoRadioButton,
        FirstX, FirstRow - 3 * RowHeight, InnerWidth, FieldHeight, IdRadioB, nil);
    Child(wc_Button, '~Push button', bs_PushButton or bs_Default or ws_Group or ws_TabStop,
        FirstX, FirstRow - 4 * RowHeight, InnerWidth, ButtonHeight, IdPush, nil);
    Child(wc_Button, 'Disabled button', bs_PushButton or ws_Disabled,
        FirstX, FirstRow - 5 * RowHeight - ButtonGap, InnerWidth, ButtonHeight, IdDisabled, nil);

    LabelAt('Notebook style', FirstX, PanelY + Margin + FieldHeight);
    Button := Child(wc_ComboBox, '', cbs_DropDownList or ws_TabStop,
        FirstX, PanelY + Margin + FieldHeight - DropHeight, InnerWidth, DropHeight, IdBookStyle, nil);
    WinInsertLBoxItem(Button, lit_End, 'Classic, right tabs');
    WinInsertLBoxItem(Button, lit_End, 'Classic, left tabs');
    WinInsertLBoxItem(Button, lit_End, 'Warp 4, top tabs');
    WinInsertLBoxItem(Button, lit_End, 'Warp 4, bottom tabs');
    WinInsertLBoxItem(Button, lit_End, 'Spiral binding');
    WinSendMsg(Button, lm_SelectItem, RightTabs, PMTrue);
end;

procedure FillChoices(Wnd: HWnd);
begin
    WinInsertLBoxItem(Wnd, lit_End, 'Mercury');
    WinInsertLBoxItem(Wnd, lit_End, 'Venus');
    WinInsertLBoxItem(Wnd, lit_End, 'Earth');
    WinInsertLBoxItem(Wnd, lit_End, 'Mars');
    WinSendMsg(Wnd, lm_SelectItem, FirstIndex, PMTrue);
end;

procedure MakeFields;
var
    Wnd: HWnd;
begin
    Panel('Text and lists', MidPanel, PanelY, PanelHeight);
    LabelAt('Entry field', SecondX, FirstRow);
    Child(wc_EntryField, 'Edit this text', es_Margin or ws_TabStop,
        SecondX, FirstRow - FieldHeight, InnerWidth, FieldHeight, IdEntry, nil);
    LabelAt('Drop-down list', SecondX, FirstRow - FieldStep);
    Wnd := Child(wc_ComboBox, '', cbs_DropDownList or ws_TabStop,
        SecondX, FirstRow - FieldStep - DropHeight,
        InnerWidth, DropHeight, IdCombo, nil);
    FillChoices(Wnd);
    LabelAt('Editable combo box', SecondX, FirstRow - 2 * FieldStep);
    Wnd := Child(wc_ComboBox, '', cbs_DropDown or ws_TabStop,
        SecondX, FirstRow - 2 * FieldStep - DropHeight,
        InnerWidth, DropHeight, IdEditCombo, nil);
    FillChoices(Wnd);
    LabelAt('List box', SecondX, FirstRow - 3 * FieldStep);
    Wnd := Child(wc_ListBox, '', ws_TabStop,
        SecondX, PanelY + Margin, InnerWidth, ListHeight, IdList, nil);
    FillChoices(Wnd);
end;

procedure MakeRanges;
var
    Scale: SldCData;
    Grid: VSCData;
    Wnd: HWnd;
    Row, Col: SmallWord;
begin
    Panel('Values', RightPanel, PanelY, PanelHeight);
    LabelAt('Spin button', ThirdX, FirstRow);
    Wnd := Child(wc_SpinButton, '', spbs_NumericOnly or spbs_Master or ws_TabStop,
        ThirdX, SpinY, InnerWidth, FieldHeight, IdSpin, nil);
    WinSendMsg(Wnd, spbm_SetLimits, RangeMax, RangeMin);
    WinSendMsg(Wnd, spbm_SetCurrentValue, InitialValue, NoData);

    LabelAt('Slider', ThirdX, SliderY + SliderHeight);
    FillChar(Scale, SizeOf(Scale), 0);
    Scale.cbSize := SizeOf(Scale);
    Scale.usScale1Increments := SliderSteps;
    Wnd := Child(wc_Slider, '', sls_Horizontal or sls_Bottom or ws_TabStop,
        ThirdX, SliderY, InnerWidth, SliderHeight, IdSlider, @Scale);
    WinSendMsg(Wnd, slm_SetSliderInfo,
        mpFrom2Short(sma_SliderArmPosition, sma_IncrementValue), MiddleStep);

    LabelAt('Value set', ThirdX, PaletteY + PaletteHeight);
    FillChar(Grid, SizeOf(Grid), 0);
    Grid.cbSize := SizeOf(Grid);
    Grid.usRowCount := ColorRows;
    Grid.usColumnCount := ColorColumns;
    Wnd := Child(wc_ValueSet, '', vs_ColorIndex or vs_ItemBorder or ws_TabStop,
        ThirdX, PaletteY, InnerWidth, PaletteHeight, IdPalette, @Grid);
    for Row := 1 to ColorRows do
        for Col := 1 to ColorColumns do
            WinSendMsg(Wnd, vm_SetItem, mpFrom2Short(Row, Col), Swatches[Row, Col]);

    LabelAt('Horizontal scroll bar', ThirdX, PanelY + Margin + ScrollHeight);
    Position := InitialValue;
    Scroll := Child(wc_ScrollBar, '', sbs_Horz, ThirdX, PanelY + Margin,
        InnerWidth, ScrollHeight, IdScroll, nil);
    WinSendMsg(Scroll, sbm_SetScrollBar, Position, mpFrom2Short(RangeMin, RangeMax));
    WinSendMsg(Scroll, sbm_SetThumbSize, mpFrom2Short(ScrollPage, RangeMax + ScrollPage), NoData);
end;

function AddPage(Book: HWnd; Caption, Description: PChar): ULong;
var
    Page: ULong;
begin
    Page := WinSendMsg(Book, bkm_InsertPage, NoData,
        mpFrom2Short(bka_Major or bka_StatusTextOn, bka_Last));
    WinSendMsg(Book, bkm_SetTabText, Page, Long(Caption));
    WinSendMsg(Book, bkm_SetStatusLineText, Page, Long(Description));
    AddPage := Page;
end;

procedure AddRecord(Wnd: HWnd; Caption: PChar);
var
    Item: PRecordCore;
    Insert: RecordInsert;
begin
    Item := PRecordCore(WinSendMsg(Wnd, cm_AllocRecord, NoData, OneRecord));
    if Item = nil then
        Exit;
    Item^.pszIcon := Caption;
    Item^.pszText := Caption;
    FillChar(Insert, SizeOf(Insert), 0);
    Insert.cb := SizeOf(Insert);
    Insert.pRecordOrder := PRecordCore(cma_End);
    Insert.zOrder := cma_Top;
    Insert.cRecordsInsert := OneRecord;
    Insert.fInvalidateRecord := PMTrue;
    WinSendMsg(Wnd, cm_InsertRecord, Long(Item), Long(@Insert));
end;

procedure MakeViews;
var
    Wnd: HWnd;
    FirstPage: ULong;
    At: Long;
    Sample: PChar;
begin
    Wnd := Child(wc_Notebook, '', bks_MajorTabRight or ws_TabStop,
        LeftPanel, DetailY, PanelWidth, DetailHeight, IdBook, nil);
    WinSendMsg(Wnd, bkm_SetDimensions, mpFrom2Short(TabWidth, TabHeight), bka_MajorTab);
    FirstPage := AddPage(Wnd, 'One', 'First page');
    AddPage(Wnd, 'Two', 'Second page');
    AddPage(Wnd, 'Three', 'Third page');
    WinSendMsg(Wnd, bkm_TurnToPage, FirstPage, NoData);

    Panel('Multiline entry', MidPanel, DetailY, DetailHeight);
    Wnd := Child(wc_MLE, '', mls_Border or mls_WordWrap or ws_TabStop,
        SecondX, DetailY + Margin, InnerWidth, DetailInnerHeight, IdEditor, nil);
    Sample := 'First line'#13#10'Second line';
    At := FirstIndex;
    WinSendMsg(Wnd, mlm_SetImportExport, Long(Sample), StrLen(Sample));
    WinSendMsg(Wnd, mlm_Import, Long(@At), StrLen(Sample));

    Panel('Container', RightPanel, DetailY, DetailHeight);
    Wnd := Child(wc_Container, '', ccs_SingleSel or ws_TabStop,
        ThirdX, DetailY + Margin, InnerWidth, DetailInnerHeight, IdRecords, nil);
    AddRecord(Wnd, 'Folder');
    AddRecord(Wnd, 'Document');
    AddRecord(Wnd, 'Picture');
end;

procedure Action(Index: Long; Caption: PChar; Id: ULong);
begin
    Child(wc_Button, Caption, bs_PushButton or ws_TabStop, Margin + Index * ActionStep,
        ActionsY, ButtonWidth, ButtonHeight, Id, nil);
end;

procedure MakeControls;
begin
    MakeButtons;
    MakeFields;
    MakeRanges;
    MakeViews;
    Action(0, '~Open...', IdOpen);
    Action(1, '~Save as...', IdSave);
    Action(2, '~Font...', IdFont);
    Action(3, '~Message...', IdMessage);
    Action(4, 'Close', IdClose);
    Status := Child(wc_Static, 'Ready. Choose a control to see its notification.', ss_Text,
        Margin, StatusY, ClientWidth - 2 * Margin, LabelHeight, IdStatus, nil);
end;

{ Build WC_MENU windows in the guest so the playground needs no external
  resource compiler. PM sizes each popup when its cascade opens. }
function Popup(Id: ULong; Style: ULong): HWnd;
begin
    Popup := WinCreateWindow(hwnd_Object, wc_Menu, nil, Style,
        Origin, Origin, ClientWidth, ClientHeight, NoHandle, hwnd_Top, Id, nil, nil);
end;

procedure AddItem(Menu: HWnd; Id, Style, Attributes: SmallWord;
    Caption: PChar; SubMenu: HWnd);
var
    Item: MenuItem;
begin
    Item.iPosition := mit_End;
    Item.afStyle := Style;
    Item.afAttribute := Attributes;
    Item.id := Id;
    Item.HWndSubMenu := SubMenu;
    Item.hItem := NoData;
    if WinSendMsg(Menu, mm_InsertItem, Long(@Item), Long(Caption)) = mit_Error then
        Report('Could not insert menu item ' + Number(Id));
end;

procedure MenuCommand(Menu: HWnd; Id: SmallWord; Caption: PChar);
begin
    AddItem(Menu, Id, mis_Text, NoData, Caption, NoHandle);
end;

procedure MenuSeparator(Menu: HWnd);
begin
    AddItem(Menu, StaticID, mis_Separator, NoData, nil, NoHandle);
end;

procedure MakeMenus;
var
    Bar, Files, Sub, Defaults, Help: HWnd;
begin
    Bar := WinCreateWindow(Frame, wc_Menu, nil, ws_Visible or ms_ActionBar,
        Origin, Origin, ClientWidth, WinQuerySysValue(hwnd_Desktop, sv_CyMenu),
        Frame, hwnd_Top, fid_Menu, nil, nil);
    Files := Popup(IdFileMenu, NoData);
    MenuCommand(Files, IdOpen, '~Open...');
    MenuCommand(Files, IdSave, '~Save as...');
    MenuSeparator(Files);
    MenuCommand(Files, IdClose, '~Close');
    AddItem(Bar, IdFileMenu, mis_Text or mis_SubMenu, NoData, '~File', Files);

    Sub := Popup(IdSubMenu, NoData);
    MenuCommand(Sub, IdFont, '~Font...');
    MenuCommand(Sub, IdMessage, '~Message...');

    Defaults := Popup(IdDefaultMenu, ms_ConditionalCascade);
    MenuCommand(Defaults, IdFirst, '~First command');
    MenuCommand(Defaults, IdSecond, '~Second command');
    WinSendMsg(Defaults, mm_SetDefaultItemId, IdFirst, NoData);

    Tests := Popup(IdTestMenu, NoData);
    AddItem(Tests, IdToggle, mis_Text, mia_Checked, '~Check mark', NoHandle);
    AddItem(Tests, IdInactive, mis_Text, mia_Disabled, 'Disabled item', NoHandle);
    MenuSeparator(Tests);
    AddItem(Tests, IdSubMenu, mis_Text or mis_SubMenu, NoData, '~Submenu', Sub);
    AddItem(Tests, IdDefaultMenu, mis_Text or mis_SubMenu, NoData, '~Default action', Defaults);
    AddItem(Bar, IdTestMenu, mis_Text or mis_SubMenu, NoData, '~Menu tests', Tests);

    Help := Popup(IdHelpMenu, NoData);
    MenuCommand(Help, IdHelp, '~How to test menus');
    AddItem(Bar, IdHelpMenu, mis_Text or mis_SubMenu or mis_ButtonSeparator,
        NoData, '~Help', Help);
    WinSendMsg(Frame, wm_UpdateFrame, fcf_Menu, NoData);
end;

procedure ToggleMenu;
var
    State: SmallWord;
begin
    State := WinSendMsg(Tests, mm_QueryItemAttr, IdToggle, mia_Checked) xor mia_Checked;
    WinSendMsg(Tests, mm_SetItemAttr, IdToggle, mpFrom2Short(mia_Checked, State));
    if State = mia_Checked then
        Report('Menu check mark: on')
    else
        Report('Menu check mark: off');
end;

procedure MenuHelp;
begin
    WinMessageBox(hwnd_Desktop, Client,
        'Choose Menu tests. Click Default action to run the first command. ' +
        'Click its framed arrow to choose either command. Press Esc to cancel.',
        AppTitle, NoData, mb_Ok or mb_Information);
end;

procedure FileDialog(Save: Boolean);
var
    Data: FileDlg;
begin
    FillChar(Data, SizeOf(Data), 0);
    Data.cbSize := SizeOf(Data);
    if Save then
    begin
        Data.fl := fds_Center or fds_SaveAs_Dialog;
        StrCopy(Data.szFullFile, 'SAMPLE.TXT');
    end else
    begin
        Data.fl := fds_Center or fds_Open_Dialog;
        StrCopy(Data.szFullFile, '*.*');
    end;
    if (WinFileDlg(hwnd_Desktop, Client, Data) <> NoHandle) and (Data.lReturn = did_Ok) then
        Report('Selected path: ' + StrPas(Data.szFullFile))
    else
        Report('File dialog canceled.');
end;

procedure FontDialog;
var
    Data: FontDlg;
    Family: array[0..FamilyBytes - 1] of Char;
begin
    FillChar(Data, SizeOf(Data), 0);
    Data.cbSize := SizeOf(Data);
    Data.fl := fnts_Center or fnts_InitFromFAttrs;
    Data.hpsScreen := WinGetPS(Client);
    Data.pszFamilyName := StrCopy(Family, 'WarpSans');
    Data.usFamilyBufLen := SizeOf(Family);
    StrCopy(Data.fAttrs.szFaceName, Family);
    Data.clrFore := clr_Black;
    Data.clrBack := sysclr_Window;
    if (WinFontDlg(hwnd_Desktop, Client, Data) <> NoHandle) and (Data.lReturn = did_Ok) then
        Report('Font: ' + StrPas(Family))
    else
        Report('Font dialog canceled.');
    WinReleasePS(Data.hpsScreen);
end;

procedure MessageDialog;
var
    Answer: ULong;
begin
    Answer := WinMessageBox(hwnd_Desktop, Client, 'Do the controls look right?',
        'PM Controls', NoData, mb_YesNoCancel or mb_IconQuestion or mb_DefButton2);
    case Answer of
        mbid_Yes: Report('Message box: Yes');
        mbid_No: Report('Message box: No');
    else
        Report('Message box: Cancel');
    end;
end;

procedure ScrollValue(Data: MParam);
begin
    case Short2FromMP(Data) of
        sb_LineLeft: Dec(Position);
        sb_LineRight: Inc(Position);
        sb_PageLeft: Dec(Position, ScrollPage);
        sb_PageRight: Inc(Position, ScrollPage);
        sb_SliderTrack, sb_SliderPosition: Position := Short1FromMP(Data);
    else
        Exit;
    end;
    if Position < RangeMin then
        Position := RangeMin;
    if Position > RangeMax then
        Position := RangeMax;
    WinSendMsg(Scroll, sbm_SetPos, Position, NoData);
    Report('Horizontal scroll bar: ' + Number(Position));
end;

procedure Notification(Id, Code: UShort);
var
    Wnd: HWnd;
    Text: array[0..MaxCaption] of Char;
    Caption: String;
    Selected: PRecordCore;
    Value: Long;
begin
    Wnd := WinWindowFromID(Client, Id);
    case Id of
        IdCheck, IdThree, IdRadioA, IdRadioB:
        begin
            WinQueryWindowText(Wnd, SizeOf(Text), Text);
            Caption := StrPas(Text);
            if Pos('~', Caption) > 0 then
                Delete(Caption, Pos('~', Caption), 1);
            case WinSendMsg(Wnd, bm_QueryCheck, NoData, NoData) of
                Checked: Report(Caption + ': checked');
                Mixed: Report(Caption + ': mixed');
            else
                Report(Caption + ': unchecked');
            end;
        end;
        IdList:
        begin
            Value := WinQueryLBoxSelectedItem(Wnd);
            if Value >= FirstIndex then
            begin
                WinSendMsg(Wnd, lm_QueryItemText, mpFrom2Short(Value, SizeOf(Text)), Long(@Text));
                Report('List box: ' + StrPas(Text));
            end;
        end;
        IdCombo, IdEditCombo, IdEntry:
        begin
            WinQueryWindowText(Wnd, SizeOf(Text), Text);
            case Id of
                IdCombo: Report('Drop-down list: ' + StrPas(Text));
                IdEditCombo: Report('Editable combo box: ' + StrPas(Text));
                IdEntry: Report('Entry field: ' + StrPas(Text));
            end;
        end;
        IdSpin:
        begin
            WinSendMsg(Wnd, spbm_QueryValue, Long(@Value), NoData);
            Report('Spin button: ' + Number(Value));
        end;
        IdSlider:
            Report('Slider step: ' + Number(WinSendMsg(Wnd, slm_QuerySliderInfo,
                mpFrom2Short(sma_SliderArmPosition, sma_IncrementValue), NoData)));
        IdPalette:
        begin
            Value := WinSendMsg(Wnd, vm_QuerySelectedItem, NoData, NoData);
            Report('Value set: row ' + Number(Short1FromMP(Value)) +
                ', column ' + Number(Short2FromMP(Value)));
        end;
        IdBookStyle:
            if Code = cbn_LbSelect then
            begin
                Value := WinQueryLBoxSelectedItem(Wnd);
                if (Value >= RightTabs) and (Value <= SpiralTabs) then
                begin
                    WinSetWindowBits(WinWindowFromID(Client, IdBook), qwl_Style, BookStyles[Value], StyleMask);
                    WinQueryWindowText(Wnd, SizeOf(Text), Text);
                    Report('Notebook style: ' + StrPas(Text));
                end;
            end;
        IdBook:
            if Code = bkn_PageSelected then
                Report('Notebook page: ' + Number(WinSendMsg(Wnd, bkm_QueryPageId, NoData, bka_Top)));
        IdRecords:
            if Code = cn_Emphasis then
            begin
                Selected := PRecordCore(WinSendMsg(Wnd, cm_QueryRecordEmphasis, cma_First, cra_Selected));
                if Selected <> nil then
                    Report('Container selection: ' + StrPas(Selected^.pszIcon));
            end;
        IdEditor:
            if Code = mln_Change then
                Report('Multiline entry: ' +
                    Number(WinSendMsg(Wnd, mlm_QueryLineCount, NoData, NoData)) + ' lines');
    end;
end;

function ClientProc(Wnd: HWnd; Msg: ULong; MP1, MP2: MParam): MResult; cdecl; export;
begin
    ClientProc := NoData;
    case Msg of
        wm_Command:
            case Short1FromMP(MP1) of
                IdPush: Report('Push button: default action');
                IdOpen: FileDialog(False);
                IdSave: FileDialog(True);
                IdFont: FontDialog;
                IdMessage: MessageDialog;
                IdToggle: ToggleMenu;
                IdFirst: Report('Menu: first command (default)');
                IdSecond: Report('Menu: second command');
                IdHelp: MenuHelp;
                IdClose: WinPostMsg(Wnd, wm_Close, NoData, NoData);
            end;
        wm_Control: Notification(Short1FromMP(MP1), Short2FromMP(MP1));
        wm_HScroll: ScrollValue(MP2);
        wm_Close: WinPostMsg(Wnd, wm_Quit, NoData, NoData);
    else
        ClientProc := WinDefWindowProc(Wnd, Msg, MP1, MP2);
    end;
end;

begin
    Anchor := WinInitialize(NoData);
    Queue := WinCreateMsgQueue(Anchor, DefaultQueue);
    WinRegisterClass(Anchor, AppClass, ClientProc, cs_SizeRedraw, NoData);
    Flags := fcf_TitleBar or fcf_SysMenu or fcf_DlgBorder;
    Frame := WinCreateStdWindow(hwnd_Desktop, ws_Visible, Flags, AppClass, AppTitle,
        ws_Visible, NoHandle, NoData, @Client);
    MakeMenus;
    WinSetWindowPos(Frame, hwnd_Top, Origin, Origin,
        ClientWidth + FrameSides * WinQuerySysValue(hwnd_Desktop, sv_CxDlgFrame),
        ClientHeight + FrameSides * WinQuerySysValue(hwnd_Desktop, sv_CyDlgFrame) +
        WinQuerySysValue(hwnd_Desktop, sv_CyTitleBar) +
        WinQuerySysValue(hwnd_Desktop, sv_CyMenu) +
        WinQuerySysValue(hwnd_Desktop, sv_CyBorder), swp_Size or swp_Show);
    MakeControls;
    while WinGetMsg(Anchor, Message, NoHandle, NoFilter, NoFilter) do
        WinDispatchMsg(Anchor, Message);
    WinDestroyWindow(Frame);
    WinDestroyMsgQueue(Queue);
    WinTerminate(Anchor);
end.
