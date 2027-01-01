program Controls;
{$PMTYPE PM}

{ PM Controls 1.0. The original VP compiler builds a real OS/2 program.
  Every notification below comes from a PM control or a standard dialog.
  The file dialogs report a path only. They never overwrite a document. }

uses
    PMApp, Strings, OS2Def, OS2PMApi;

const
    { Help belongs to the probe, outside the measured control IDs. }
    IdPurpose = 975;
    HelpHandled = 0; { WM_HELP has no return data. }
    PurposeText = 'Compare OS/2 controls and standard dialogs. ' +
        'Tab through the fields, change a notebook style and try the menu tests. ' +
        'Open and dismiss a dialog, then check the status line.';

    AppTitle = 'PM Controls 1.0';
    NoHandle = 0;
    NoResource = 0; { Use the system miniature for the program-built frame. }
    PlainPopup = 0; { No additional WC_MENU styles. }
    PlainCascade = 0; { No extra menu item flags such as MIS_BUTTONSEPARATOR. }
    NoHelpID = 0; { Neither message box has a help panel. }
    NumericResult = 0; { SPBM_QUERYVALUE returns a LongInt instead of text. }
    AutoSpacing = 0; { Let PM space slider increments across the control. }
    NoExtraBytes = 0; { Container records contain only RECORDCORE. }
    NoPage = 0; { Page insertion at the end and queries relative to the top. }
    NoPageStyle = 0; { Do not filter the current page by its style. }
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

    { PMApp selects ES_MARGIN. Reserve half a cell horizontally and a
      quarter vertically around one line of text in the 8 by 16 grid. }
    EntryMargin = 4;
    EntryWidth = InnerWidth - 2 * EntryMargin;
    EntryHeight = LabelHeight;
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
    PMTrue = 1; { TRUE for the BOOL parameters of PM messages. }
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
    Swatches: array[1..ColorRows, 1..ColorColumns] of Long = (
        (clr_Red, clr_Green, clr_Blue, clr_Yellow),
        (clr_Cyan, clr_Pink, clr_White, clr_Black)
    );
    OneRecord = 1;
    MaxCaption = 255;
    EditorLimit = 4096; { Bytes available for editing the multiline sample. }

    { BKS_TABBEDDIALOG was added to PM after these VP headers. }
    TabbedDialog = $0800;
    StyleMask = bks_MajorTabRight or
        bks_MajorTabLeft or
        bks_MajorTabTop or
        bks_MajorTabBottom or
        bks_SpiralBind or
        TabbedDialog;
    RightTabs = 0;
    SpiralTabs = 4;
    BookStyles: array[RightTabs..SpiralTabs] of ULong = (
        bks_MajorTabRight,
        bks_MajorTabLeft,
        TabbedDialog or bks_MajorTabTop,
        TabbedDialog or bks_MajorTabBottom,
        bks_MajorTabRight or bks_SpiralBind
    );

type
    { PMApp owns the child objects and creates their windows in tab order. }
    PDemoBook = ^TDemoBook;
    TDemoBook = object(TNotebook)
        procedure SetupWindow; virtual;
        function AddPage(Caption, Description: PChar): Long;
        procedure ChangeStyle(Index: SmallInt);
    end;

    PDemoContainer = ^TDemoContainer;
    TDemoContainer = object(TContainer)
        procedure SetupWindow; virtual;
        procedure AddRecord(Caption: PChar);
    end;

    PDemoScrollBar = ^TDemoScrollBar;
    TDemoScrollBar = object(TScrollBar)
        procedure SetupWindow; virtual;
        procedure SetPositionCall(ThumbPos: LongInt); virtual;
    end;

    TDemoMenu = object(TMenu)
        constructor InitPopup(Id, Style: ULong);
        procedure AddCascade(Id: SmallWord; Caption: PChar; var Sub: TMenu; ExtraStyle: SmallWord);
    end;

    PControlsView = ^TControlsView;
    TControlsView = object(TWindow)
        StatusLine: PStatic;
        Book: PDemoBook;
        BookStyle, Planets, Editable: PComboBox;
        List: PListBox;
        Entry: PEntryField;
        Spin: PSpinButton;
        Scale: PSlider;
        Palette: PValueSet;
        Records: PDemoContainer;
        Editor: PMLE;
        ThreeState: P3State;
        RadioA: PRadioButton;

        procedure SetupWindow; virtual;
        procedure Paint(PS: HPS; var Rect: RectL); virtual;
        procedure LabelAt(Caption: PChar; X, Y: Long);
        procedure Panel(Caption: PChar; X, Y, H: Long);
        procedure MakeButtons;
        procedure MakeFields;
        procedure MakeRanges;
        procedure MakeViews;
        procedure Action(Index: Long; Caption: PChar; Id: ULong);
        procedure Report(S: String);
        procedure ReportCheck(Button: PCheckBox);
        procedure ToggleMenu;
        procedure MenuHelp;
        procedure FileDialog(Save: Boolean);
        procedure FontDialog;
        procedure MessageDialog;
        procedure WMCommand(var Msg: TMessage); virtual wm_First + wm_Command;
        procedure WMControl(var Msg: TMessage); virtual wm_First + wm_Control;
        procedure WMPurpose(var Msg: TMessage); virtual wm_First + wm_Help;
    end;

    PControlsFrame = ^TControlsFrame;
    TControlsFrame = object(TFrameWindow)
        Tests: TDemoMenu;

        constructor Init;
        destructor Done; virtual;
        procedure InitClientWindow; virtual;
        procedure WMCommand(var Msg: TMessage); virtual wm_First + wm_Command;
        procedure SetupWindow; virtual;
    end;

    TControlsApp = object(TApplication)
        procedure InitMainWindow; virtual;
    end;

var
    App: TControlsApp;

function Number(Value: Long): String;
var
    S: String;
begin
    Str(Value, S);

    Number := S;
end;

procedure TControlsView.Paint(PS: HPS; var Rect: RectL);
begin
    { Use the same system face as the group captions and buttons. }
    WinFillRect(PS, Rect, sysclr_DialogBackground);
end;

procedure TControlsView.Report(S: String);
var
    Buffer: array[0..MaxCaption] of Char;
begin
    if (StatusLine <> nil) and (StatusLine^.HWindow <> NoHandle) then
        StatusLine^.SetText(StrPCopy(Buffer, S));
end;

procedure TControlsView.LabelAt(Caption: PChar; X, Y: Long);
var
    TextLabel: PStatic;
begin
    New(TextLabel, Init(@Self, StaticID, Caption, X, Y, InnerWidth, LabelHeight, MaxCaption));
end;

procedure TControlsView.Panel(Caption: PChar; X, Y, H: Long);
var
    Group: PGroupBox;
begin
    New(Group, Init(@Self, StaticID, Caption, X, Y, PanelWidth, H));
end;

procedure TControlsView.MakeButtons;
var
    CheckBox: PCheckBox;
    RadioB: PRadioButton;
    Button: PButton;
begin
    Panel('Buttons and notebook', LeftPanel, PanelY, PanelHeight);
    New(CheckBox, Init(@Self, IdCheck, '~Check box', FirstX, FirstRow, InnerWidth, FieldHeight, nil));

    ThreeState := New(
        P3State,
        Init(
            @Self,
            IdThree,
            '~Three-state check box',
            FirstX,
            FirstRow - RowHeight,
            InnerWidth,
            FieldHeight,
            nil
        )
    );
    RadioA := New(
        PRadioButton,
        Init(
            @Self,
            IdRadioA,
            'Radio button ~A',
            FirstX,
            FirstRow - 2 * RowHeight,
            InnerWidth,
            FieldHeight,
            nil
        )
    );
    RadioA^.Attr.Style := RadioA^.Attr.Style or ws_Group;
    RadioB := New(
        PRadioButton,
        Init(
            @Self,
            IdRadioB,
            'Radio button ~B',
            FirstX,
            FirstRow - 3 * RowHeight,
            InnerWidth,
            FieldHeight,
            nil
        )
    );
    RadioB^.Attr.Style := RadioB^.Attr.Style and not ws_TabStop;
    Button := New(
        PButton,
        Init(
            @Self,
            IdPush,
            '~Push button',
            FirstX,
            FirstRow - 4 * RowHeight,
            InnerWidth,
            ButtonHeight,
            True
        )
    );
    Button^.Attr.Style := Button^.Attr.Style or ws_Group;
    Button := New(
        PButton,
        Init(
            @Self,
            IdDisabled,
            'Disabled button',
            FirstX,
            FirstRow - 5 * RowHeight - ButtonGap,
            InnerWidth,
            ButtonHeight,
            False
        )
    );
    Button^.Attr.Style := (Button^.Attr.Style and not ws_TabStop) or ws_Disabled;

    LabelAt('Notebook style', FirstX, PanelY + Margin + FieldHeight);

    BookStyle := New(
        PComboBox,
        Init(
            @Self,
            IdBookStyle,
            FirstX,
            PanelY + Margin + FieldHeight - DropHeight,
            InnerWidth,
            DropHeight,
            cbs_DropDownList,
            MaxCaption
        )
    );
end;

procedure FillChoices(Choices: PListBox);
begin
    Choices^.AddString('Mercury');
    Choices^.AddString('Venus');
    Choices^.AddString('Earth');
    Choices^.AddString('Mars');
    Choices^.SetSelIndex(FirstIndex);
end;

procedure TControlsView.MakeFields;
begin
    Panel('Text and lists', MidPanel, PanelY, PanelHeight);
    LabelAt('Entry field', SecondX, FirstRow);

    Entry := New(
        PEntryField,
        Init(
            @Self,
            IdEntry,
            'Edit this text',
            SecondX + EntryMargin,
            FirstRow - EntryHeight - EntryMargin,
            EntryWidth,
            EntryHeight,
            MaxCaption
        )
    );

    LabelAt('Drop-down list', SecondX, FirstRow - FieldStep);

    Planets := New(
        PComboBox,
        Init(
            @Self,
            IdCombo,
            SecondX,
            FirstRow - FieldStep - DropHeight,
            InnerWidth,
            DropHeight,
            cbs_DropDownList,
            MaxCaption
        )
    );

    LabelAt('Editable combo box', SecondX, FirstRow - 2 * FieldStep);

    Editable := New(
        PComboBox,
        Init(
            @Self,
            IdEditCombo,
            SecondX,
            FirstRow - 2 * FieldStep - DropHeight,
            InnerWidth,
            DropHeight,
            cbs_DropDown,
            MaxCaption
        )
    );

    LabelAt('List box', SecondX, FirstRow - 3 * FieldStep);

    List := New(PListBox, Init(@Self, IdList, SecondX, PanelY + Margin, InnerWidth, ListHeight));
end;

procedure TControlsView.MakeRanges;
var
    Scroll: PDemoScrollBar;
begin
    Panel('Values', RightPanel, PanelY, PanelHeight);
    LabelAt('Spin button', ThirdX, FirstRow);

    Spin := New(
        PSpinButton,
        Init(@Self, IdSpin, ThirdX, SpinY, InnerWidth, FieldHeight, spbs_NumericOnly or spbs_Master)
    );

    LabelAt('Slider', ThirdX, SliderY + SliderHeight);

    Scale := New(
        PSlider,
        Init(
            @Self,
            IdSlider,
            ThirdX,
            SliderY,
            InnerWidth,
            SliderHeight,
            SliderSteps,
            AutoSpacing,
            True,
            True
        )
    );
    Scale^.Attr.Style := Scale^.Attr.Style or sls_Bottom;

    LabelAt('Value set', ThirdX, PaletteY + PaletteHeight);

    Palette := New(
        PValueSet,
        Init(
            @Self,
            IdPalette,
            ThirdX,
            PaletteY,
            InnerWidth,
            PaletteHeight,
            ColorRows,
            ColorColumns,
            vs_ColorIndex or vs_ItemBorder
        )
    );

    LabelAt('Horizontal scroll bar', ThirdX, PanelY + Margin + ScrollHeight);
    New(Scroll, Init(@Self, IdScroll, ThirdX, PanelY + Margin, InnerWidth, ScrollHeight, True));
end;

procedure TDemoScrollBar.SetupWindow;
begin
    inherited SetupWindow;
    SetRange(RangeMin, RangeMax);
    SetPageMagnitude(ScrollPage);
    SetThumb(ScrollPage, RangeMax + ScrollPage);
    SetPosition(InitialValue);
end;

procedure TDemoScrollBar.SetPositionCall(ThumbPos: LongInt);
begin
    PControlsView(Parent)^.Report('Horizontal scroll bar: ' + Number(ThumbPos));
end;

function TDemoBook.AddPage(Caption, Description: PChar): Long;
var
    Page: Long;
begin
    Page := InsertPage(NoPage, bka_Major or bka_StatusTextOn, bka_Last);

    SetTabText(Page, Caption);
    SetStatusLineText(Page, Description);

    AddPage := Page;
end;

procedure TDemoBook.SetupWindow;
var
    FirstPage: Long;
begin
    inherited SetupWindow;
    SetDimensions(TabWidth, TabHeight, bka_MajorTab);

    FirstPage := AddPage('One', 'First page');

    AddPage('Two', 'Second page');
    AddPage('Three', 'Third page');
    TurnToPage(FirstPage);
end;

procedure TDemoBook.ChangeStyle(Index: SmallInt);
begin
    { PMApp has page methods but no setter for the live notebook style. }
    if (Index >= RightTabs) and (Index <= SpiralTabs) then
        WinSetWindowBits(HWindow, qwl_Style, BookStyles[Index], StyleMask);
end;

procedure TDemoContainer.AddRecord(Caption: PChar);
var
    Item: PRecordCore;
    Data: RecordInsert;
begin
    Item := AllocRecord(NoExtraBytes, OneRecord);

    if Item = nil then
        Exit;

    Item^.pszIcon := Caption;
    Item^.pszText := Caption;

    FillChar(Data, SizeOf(Data), 0);

    Data.cb := SizeOf(Data);
    Data.pRecordOrder := PRecordCore(cma_End);
    Data.zOrder := cma_Top;
    Data.cRecordsInsert := OneRecord;
    Data.fInvalidateRecord := PMTrue;

    InsertRecord(Item, @Data);
end;

procedure TDemoContainer.SetupWindow;
begin
    inherited SetupWindow;
    AddRecord('Folder');
    AddRecord('Document');
    AddRecord('Picture');
end;

procedure TControlsView.MakeViews;
begin
    Book := New(PDemoBook, Init(@Self, IdBook, LeftPanel, DetailY, PanelWidth, DetailHeight, bka_Major));
    Book^.Attr.Style := Book^.Attr.Style or BookStyles[RightTabs];

    Panel('Multiline entry', MidPanel, DetailY, DetailHeight);

    Editor := New(
        PMLE,
        Init(@Self, IdEditor, nil, SecondX, DetailY + Margin, InnerWidth, DetailInnerHeight, EditorLimit)
    );
    Editor^.Attr.Style := (Editor^.Attr.Style and not (mls_HScroll or mls_VScroll)) or mls_WordWrap;

    Panel('Container', RightPanel, DetailY, DetailHeight);

    Records := New(
        PDemoContainer,
        Init(@Self, IdRecords, nil, ThirdX, DetailY + Margin, InnerWidth, DetailInnerHeight)
    );
    Records^.Attr.Style := Records^.Attr.Style or ccs_SingleSel;
end;

procedure TControlsView.Action(Index: Long; Caption: PChar; Id: ULong);
var
    Button: PButton;
begin
    New(
        Button,
        Init(@Self, Id, Caption, Margin + Index * ActionStep, ActionsY, ButtonWidth, ButtonHeight, False)
    );
end;

procedure TControlsView.WMPurpose(var Msg: TMessage);
begin
    if Msg.Param1Lo <> IdPurpose then
    begin
        DefWndProc(Msg);

        Exit;
    end;

    ShowMessage(HWindow, PurposeText, AppTitle);

    Msg.Result := HelpHandled;
end;

procedure TControlsView.SetupWindow;
var
    Row, Col: SmallWord;
    ImportAt: IPT;
    Sample: PChar;
    Purpose: PHelpButton;

    { PMApp creates each child at HWND_TOP. Restore declaration order so the
      WS_GROUP marker on Radio A precedes Radio B and ends at Push button. }
    procedure OrderChild(Child: PWindowsObject);
    begin
        Child^.SetZOrderBottom;
    end;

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

    StatusLine := New(
        PStatic,
        Init(
            @Self,
            IdStatus,
            nil,
            Margin,
            StatusY,
            ClientWidth - 2 * Margin - ActionStep,
            LabelHeight,
            MaxCaption
        )
    );

    New(
        Purpose,
        Init(
            @Self,
            IdPurpose,
            '~Help',
            ClientWidth - Margin - ButtonWidth,
            StatusY - (ButtonHeight - LabelHeight) div 2,
            ButtonWidth,
            ButtonHeight
        )
    );

    { Create all child handles before selecting an item or sending notifications. }
    inherited SetupWindow;
    ForEach(@OrderChild);

    ThreeState^.Gray;
    RadioA^.Check;
    BookStyle^.AddString('Classic, right tabs');
    BookStyle^.AddString('Classic, left tabs');
    BookStyle^.AddString('Warp 4, top tabs');
    BookStyle^.AddString('Warp 4, bottom tabs');
    BookStyle^.AddString('Spiral binding');
    BookStyle^.SetSelIndex(RightTabs);
    FillChoices(Planets);
    FillChoices(Editable);
    FillChoices(List);

    Spin^.SetLimits(RangeMax, RangeMin);
    Spin^.SetCurrentValue(InitialValue);
    Scale^.SetSliderInfo(sma_SliderArmPosition, sma_IncrementValue, MiddleStep);

    for Row := 1 to ColorRows do
        for Col := 1 to ColorColumns do
            Palette^.SetItem(Row, Col, Swatches[Row, Col]);

    Sample := 'First line'#13#10'Second line';
    ImportAt := FirstIndex;

    Editor^.SetImportExport(Sample, StrLen(Sample));
    Editor^.Import(@ImportAt, StrLen(Sample));
    Report('Ready. Choose a control to see its notification.');
end;

{ Build WC_MENU windows in the guest so the playground needs no external
  resource compiler. PM sizes each popup when its cascade opens. }
constructor TDemoMenu.InitPopup(Id, Style: ULong);
begin
    inherited InitHandle(
        WinCreateWindow(
            hwnd_Object,
            wc_Menu,
            nil,
            Style,
            Origin,
            Origin,
            ClientWidth,
            ClientHeight,
            NoHandle,
            hwnd_Top,
            Id,
            nil,
            nil
        )
    );
end;

procedure TDemoMenu.AddCascade(Id: SmallWord; Caption: PChar; var Sub: TMenu; ExtraStyle: SmallWord);
var
    Item: MenuItem;
begin
    FillChar(Item, SizeOf(Item), 0);

    Item.iPosition := mit_End;
    Item.afStyle := mis_Text or mis_SubMenu or ExtraStyle;
    Item.id := Id;
    Item.HWndSubMenu := Sub.HMenu;

    Insert(@Item, Caption);
end;

constructor TControlsFrame.Init;
begin
    inherited Init(nil, AppTitle);

    Attr.ID := NoResource;
    flCreate := fcf_TitleBar or fcf_SysMenu or fcf_DlgBorder;
    Attr.X := Origin;
    Attr.Y := Origin;
    Attr.W := ClientWidth + FrameSides * WinQuerySysValue(hwnd_Desktop, sv_CxDlgFrame);
    Attr.H := ClientHeight + FrameSides * WinQuerySysValue(hwnd_Desktop, sv_CyDlgFrame) +
        WinQuerySysValue(hwnd_Desktop, sv_CyTitleBar) + WinQuerySysValue(hwnd_Desktop, sv_CyMenu) +
        WinQuerySysValue(hwnd_Desktop, sv_CyBorder);

    Tests.InitPopup(IdTestMenu, PlainPopup);
end;

destructor TControlsFrame.Done;
begin
    Tests.Done;
    inherited Done;
end;

procedure TControlsFrame.InitClientWindow;
begin
    ClientWnd := New(PControlsView, Init(@Self, nil));
end;

procedure TControlsFrame.SetupWindow;
var
    Bar, Files, Sub, Defaults, Help: TDemoMenu;
begin
    Bar.InitHandle(
        WinCreateWindow(
            HWindow,
            wc_Menu,
            nil,
            ws_Visible or ms_ActionBar,
            Origin,
            Origin,
            ClientWidth,
            WinQuerySysValue(hwnd_Desktop, sv_CyMenu),
            HWindow,
            hwnd_Top,
            fid_Menu,
            nil,
            nil
        )
    );
    Files.InitPopup(IdFileMenu, PlainPopup);
    Files.AddText(IdOpen, '~Open...');
    Files.AddText(IdSave, '~Save as...');
    Files.AddSeparator(StaticID);
    Files.AddText(IdClose, '~Close');
    Bar.AddCascade(IdFileMenu, '~File', Files, PlainCascade);

    Sub.InitPopup(IdSubMenu, PlainPopup);
    Sub.AddText(IdFont, '~Font...');
    Sub.AddText(IdMessage, '~Message...');

    Defaults.InitPopup(IdDefaultMenu, ms_ConditionalCascade);
    Defaults.AddText(IdFirst, '~First command');
    Defaults.AddText(IdSecond, '~Second command');
    Defaults.SetDefaultID(IdFirst);

    Tests.AddText(IdToggle, '~Check mark');
    Tests.Check(IdToggle);
    Tests.AddText(IdInactive, 'Disabled item');
    Tests.Disable(IdInactive);
    Tests.AddSeparator(StaticID);
    Tests.AddCascade(IdSubMenu, '~Submenu', Sub, PlainCascade);
    Tests.AddCascade(IdDefaultMenu, '~Default action', Defaults, PlainCascade);
    Bar.AddCascade(IdTestMenu, '~Menu tests', Tests, PlainCascade);

    Help.InitPopup(IdHelpMenu, PlainPopup);
    Help.AddText(IdPurpose, '~About this test');
    Help.AddText(IdHelp, '~How to test menus');
    Bar.AddCascade(IdHelpMenu, '~Help', Help, mis_ButtonSeparator);
    UpdateFrame(fcf_Menu);

    { The frame retains the PM handles after the local menu objects are done. }
    Help.Done;
    Defaults.Done;
    Sub.Done;
    Files.Done;
    Bar.Done;
    inherited SetupWindow;
end;

procedure TControlsView.ToggleMenu;
begin
    with PControlsFrame(Parent)^.Tests do
        if GetAttribute(IdToggle, False, mia_Checked) = mia_Checked then
        begin
            UnCheck(IdToggle);
            Report('Menu check mark: off');
        end
        else
        begin
            Check(IdToggle);
            Report('Menu check mark: on');
        end;
end;

procedure TControlsView.MenuHelp;
begin
    WinMessageBox(
        hwnd_Desktop,
        HWindow,
        'Choose Menu tests. Click Default action to run the first command. ' +
            'Click its framed arrow to choose either command. Press Esc to cancel.',
        AppTitle,
        NoHelpID,
        mb_Ok or mb_Information
    );
end;

procedure TControlsView.FileDialog(Save: Boolean);
var
    Path: array[0..cchMaxPath - 1] of Char;
begin
    if Save then
        StrCopy(Path, 'SAMPLE.TXT')
    else
        StrCopy(Path, '*.*');

    if PMApp.GetFileName(HWindow, Path, not Save) then
        Report('Selected path: ' + StrPas(Path))
    else
        Report('File dialog canceled.');
end;

procedure TControlsView.FontDialog;
var
    Font: FAttrs;
begin
    FillChar(Font, SizeOf(Font), 0);
    StrCopy(Font.szFaceName, 'WarpSans');

    if PMApp.GetFontName(HWindow, Font) then
        Report('Font: ' + StrPas(Font.szFaceName))
    else
        Report('Font dialog canceled.');
end;

procedure TControlsView.MessageDialog;
var
    Answer: ULong;
begin
    Answer := WinMessageBox(
        hwnd_Desktop,
        HWindow,
        'Do the controls look right?',
        'PM Controls',
        NoHelpID,
        mb_YesNoCancel or mb_IconQuestion or mb_DefButton2
    );

    case Answer of
        mbid_Yes:
            Report('Message box: Yes');

        mbid_No:
            Report('Message box: No');

        else
            Report('Message box: Cancel');
    end;
end;

procedure TControlsView.ReportCheck(Button: PCheckBox);
var
    Caption: String;
begin
    Caption := StrPas(Button^.Attr.Title);

    if Pos('~', Caption) > 0 then
        Delete(Caption, Pos('~', Caption), 1);

    case Button^.GetCheck of
        Checked:
            Report(Caption + ': checked');

        Mixed:
            Report(Caption + ': mixed');

        else
            Report(Caption + ': unchecked');
    end;
end;

procedure TControlsView.WMControl(var Msg: TMessage);
var
    Text: array[0..MaxCaption] of Char;
    Selected: PRecordCore;
    Value: Long;
    Row, Col: SmallWord;
begin
    case Msg.Param1Lo of
        IdCheck, IdThree, IdRadioA, IdRadioB:
            ReportCheck(PCheckBox(ChildWithID(Msg.Param1Lo)));

        IdList:
            if List^.GetSelIndex >= FirstIndex then
            begin
                List^.GetSelString(Text, SizeOf(Text));
                Report('List box: ' + StrPas(Text));
            end;

        IdCombo:
            begin
                Planets^.GetText(Text, SizeOf(Text));
                Report('Drop-down list: ' + StrPas(Text));
            end;

        IdEditCombo:
            begin
                Editable^.GetText(Text, SizeOf(Text));
                Report('Editable combo box: ' + StrPas(Text));
            end;

        IdEntry:
            begin
                Entry^.GetText(Text, SizeOf(Text));
                Report('Entry field: ' + StrPas(Text));
            end;

        IdSpin:
            begin
                Spin^.GetValue(PChar(@Value), NumericResult, spbq_UpdateIfValid);
                Report('Spin button: ' + Number(Value));
            end;

        IdSlider:
            Report(
                'Slider step: ' + Number(Scale^.GetSliderInfo(sma_SliderArmPosition, sma_IncrementValue))
            );

        IdPalette:
            if Palette^.GetSelIndex(Row, Col) then
                Report('Value set: row ' + Number(Row) + ', column ' + Number(Col));

        IdBookStyle:
            if Msg.Param1Hi = cbn_LbSelect then
            begin
                Book^.ChangeStyle(BookStyle^.GetSelIndex);
                BookStyle^.GetText(Text, SizeOf(Text));
                Report('Notebook style: ' + StrPas(Text));
            end;

        IdBook:
            if Msg.Param1Hi = bkn_PageSelected then
                Report('Notebook page: ' + Number(Book^.GetPageID(NoPage, bka_Top, NoPageStyle)));

        IdRecords:
            if Msg.Param1Hi = cn_Emphasis then
            begin
                Selected := Records^.GetRecordEmphasis(PRecordCore(cma_First), cra_Selected);

                if Selected <> nil then
                    Report('Container selection: ' + StrPas(Selected^.pszIcon));
            end;

        IdEditor:
            if Msg.Param1Hi = mln_Change then
                Report('Multiline entry: ' + Number(Editor^.GetNumLines) + ' lines');
            else
                inherited WMControl(Msg);
    end;
end;

procedure TControlsFrame.WMCommand(var Msg: TMessage);
begin
    { The action bar belongs to the frame. Buttons notify the client directly. }
    ClientWnd^.WMCommand(Msg);
end;

procedure TControlsView.WMCommand(var Msg: TMessage);
begin
    case Msg.Param1Lo of
        IdPush:
            Report('Push button: default action');

        IdOpen:
            FileDialog(False);

        IdSave:
            FileDialog(True);

        IdFont:
            FontDialog;

        IdMessage:
            MessageDialog;

        IdToggle:
            ToggleMenu;

        IdFirst:
            Report('Menu: first command (default)');

        IdSecond:
            Report('Menu: second command');

        IdHelp:
            MenuHelp;

        IdPurpose:
            ShowMessage(HWindow, PurposeText, AppTitle);

        IdClose:
            Application^.Quit(True);

        else
            inherited WMCommand(Msg);
    end;
end;

procedure TControlsApp.InitMainWindow;
begin
    MainWindow := New(PControlsFrame, Init);
end;

begin
    App.Init(AppTitle);
    App.Run;
    App.Done;
end.
