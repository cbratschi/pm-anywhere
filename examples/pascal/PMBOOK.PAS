program PMBook;
{$PMTYPE PM}

{ PM Notebook Probe 1.0. All notebook messages go through TNotebook.
  The two dynamic dialog templates remain valid for the whole test. }

uses
    PMApp, Strings, OS2Def, OS2PMApi, Warp4;

const
    { Help belongs to the probe, outside the measured control IDs. }
    IdPurpose = 975;
    HelpHandled = 0; { WM_HELP has no return data. }
    PurposeText = 'Compare when notebook pages are created. ' +
        'Select Now, press Right, then Enter. Repeat with the mouse. ' +
        'Try Veto once and compare the page order.';

    AppTitle = 'PM Notebook Probe 1.0';
    NoResource = 0;
    NoPage = 0;
    NoStyle = 0;
    NoHandle = 0;
    NoCalls = 0;
    NoOffset = $FFFF; { No presentation parameters or control data. }
    ClassMask = $FFFF; { Numeric class in a packed DLGTITEM. }
    DialogCodePage = 850;
    OneChild = 1;
    GuardBytes = 1; { Reserve a byte for recording a nonterminated short result. }
    FirstTag = 501;
    SecondTag = 502;
    SharedTag = 503;
    TabbedDialog = $0800; { BKS_TABBEDDIALOG in PMSTDDLG.H. }
    PageFlags = bka_Major or bka_StatusTextOn or bka_AutoPageSize;
    LabelFlags = bfa_MajorTabText or bfa_MinorTabText or bfa_StatusLine;
    SmallBuffer = 4; { Observe a short result and the next byte. }
    LengthOnly = 0;
    Limit = 48;
    MaxLine = 104;
    MaxEvents = 64;
    Guard = '#';
    Nul = #0;

    IdBook = 101;
    IdNow = 111;
    IdLater = 112;
    IdBody = 121;
    IdNext = 201;
    IdVeto = 202;
    IdPair = 203;
    IdScalar = 204;
    IdShort = 205;
    IdRead = 206;
    IdClose = 207;
    IdLines = 301;

    { Client and control dimensions in PM pels. }
    Origin = 0;
    Edge = 8;
    Gap = 6;
    Sides = 2;
    BookW = 638; { Preserve the page measurements when the action row changes. }
    ButtonH = 26;
    Buttons = IdClose - IdNext + 1;
    ButtonW = (BookW + Gap) div (Buttons + 1) - Gap; { One more slot for Help. }
    BookH = 158;
    TabW = 100;
    TabH = 26;
    RowH = 20;
    ActionRow = 1;
    HandleRow = 2;
    InitRow = 3;
    EventRow = 4;
    InfoRow = 5;
    ScalarRow = 6;
    Rows = ScalarRow;
    LineY = Edge + ButtonH + Edge;
    BookY = LineY + Rows * RowH + Edge;
    ClientW = BookW + Sides * Edge;
    ClientH = BookY + BookH + Edge;

    { DLGTITEM geometry in dialog units, before PM scales by the font. }
    DialogW = 224;
    DialogH = 32;
    LabelX = 6;
    LabelY = 10;
    LabelH = 10;

type
    TBuffer = array[0..Limit] of Char;

    TPageTemplate = packed record
        Layout: DlgTemplate;
        Body: DlgTItem;
        Caption: TBuffer;
    end;

    PLine = ^TLine;
    TLine = object(TStatic)
        procedure Display(Text: String);
    end;

    PAction = ^TAction;
    TAction = object(TButton)
        constructor InitAction(Owner: PWindowsObject; Id: Long; Caption: PChar);
    end;

    PProbePage = ^TProbePage;
    TProbePage = object(TDialog)
        Data: TPageTemplate;
        PageId, Loads: Long;
        Seen: HWnd;

        constructor InitPage(Owner: PWindowsObject; Id: Long; Caption: PChar);
        procedure SetupWindow; virtual;
    end;

    PProbeBook = ^TProbeBook;
    TProbeBook = object(TNotebook)
        Immediate, Deferred: PProbePage;
        Shared: Long;
        Veto: Boolean;
        Events: String[MaxEvents];
        Action: String[MaxLine];

        procedure SetupWindow; virtual;
        function AddDialog(Page: PProbePage; Tag: Long; Caption: PChar; LoadNow: Bool): Bool;
        function PairLabels(MajorLabel, MinorLabel, Status: PChar): Bool;
        function PageReading: String;
        function ScalarReading: String;
        procedure ShortQuery;
        procedure NextPage;
        procedure Pending(var Msg: TMessage); virtual nf_First + bkn_PageSelectedPending;
        procedure Selected(var Msg: TMessage); virtual nf_First + bkn_PageSelected;
    end;

    PProbeView = ^TProbeView;
    TProbeView = object(TWindow)
        Book: PProbeBook;
        Lines: array[1..Rows] of PLine;
        Ready: Boolean;

        procedure SetupWindow; virtual;
        procedure Paint(PS: HPS; var Rect: RectL); virtual;
        procedure Report;
        procedure WMCommand(var Msg: TMessage); virtual wm_First + wm_Command;
        procedure WMPurpose(var Msg: TMessage); virtual wm_First + wm_Help;
    end;

    PProbeFrame = ^TProbeFrame;
    TProbeFrame = object(TFrameWindow)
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

procedure BeginInfo(var Info: BookPageInfo; Flags: ULong);
begin
    FillChar(Info, SizeOf(Info), 0);

    Info.cb := SizeOf(Info);
    Info.fl := Flags;
end;

procedure TLine.Display(Text: String);
var
    Buffer: array[0..MaxLine] of Char;
begin
    SetText(StrPCopy(Buffer, Copy(Text, 1, MaxLine)));
end;

constructor TAction.InitAction(Owner: PWindowsObject; Id: Long; Caption: PChar);
begin
    inherited Init(
        Owner,
        Id,
        Caption,
        Edge + (Id - IdNext) * (ButtonW + Gap),
        Edge,
        ButtonW,
        ButtonH,
        False
    );

    if Id = IdRead then
        Attr.Style := Attr.Style or bs_NoPointerFocus;
end;

constructor TProbePage.InitPage(Owner: PWindowsObject; Id: Long; Caption: PChar);
var
    LabelLine: PLine;
begin
    inherited Init(Owner, Id);
    DisableAutoCreate;
    DisableCenterDialog;

    Loads := NoCalls;
    Seen := NoHandle;

    New(LabelLine, InitResource(@Self, IdBody, Limit));

    { PM receives a binary DLGTEMPLATE with one WC_STATIC child.
      PMApp attaches the TLine object to that child in WM_INITDLG. }
    FillChar(Data, SizeOf(Data), 0);
    StrPCopy(Data.Caption, StrPas(Caption));

    with Data.Layout do
    begin
        cbTemplate := SizeOf(Data);
        codepage := DialogCodePage;
        offadlgti := SizeOf(DlgTemplate) - SizeOf(DlgTItem);
        adlgti.cChildren := OneChild;
        adlgti.offClassName := ULong(wc_Frame) and ClassMask;
        adlgti.flStyle := ws_Visible;
        adlgti.cx := DialogW;
        adlgti.cy := DialogH;
        adlgti.id := Id;
        adlgti.offPresParams := NoOffset;
        adlgti.offCtlData := NoOffset;
    end;

    with Data.Body do
    begin
        offClassName := ULong(wc_Static) and ClassMask;
        cchText := StrLen(Data.Caption);
        offText := SizeOf(DlgTemplate) + SizeOf(DlgTItem);
        flStyle := ws_Visible or ss_Text or dt_Left;
        X := LabelX;
        Y := LabelY;
        cx := DialogW - Sides * LabelX;
        cy := LabelH;
        id := IdBody;
        offPresParams := NoOffset;
        offCtlData := NoOffset;
    end;
end;

procedure TProbePage.SetupWindow;
var
    Book: PProbeBook;
begin
    Book := PProbeBook(Parent);

    Inc(Loads);

    Seen := Book^.GetPageWindow(PageId);
    Book^.Events := Book^.Events + ' Init ' + Num(PageId);

    inherited SetupWindow;
end;

function TProbeBook.AddDialog(Page: PProbePage; Tag: Long; Caption: PChar; LoadNow: Bool): Bool;
var
    Info: BookPageInfo;
begin
    Page^.PageId := InsertPage(NoPage, PageFlags, bka_Last);

    SetTabText(Page^.PageId, Caption);
    SetStatusLineText(Page^.PageId, Caption);
    BeginInfo(Info, bfa_PageData or bfa_PageFromDlgTemplate);

    Info.ulPageData := Tag;
    Info.bLoadDlg := LoadNow;
    Info.pfnPageDlgProc := @PMAppDlgProc;
    Info.pPageDlgCreateParams := Page^.Attr.Params;
    Info.pdlgtPage := @Page^.Data.Layout;
    AddDialog := SetPageInfo(Page^.PageId, @Info);
end;

function TProbeBook.PairLabels(MajorLabel, MinorLabel, Status: PChar): Bool;
var
    Info: BookPageInfo;
begin
    BeginInfo(Info, LabelFlags);

    Info.pszMajorTab := MajorLabel;
    Info.cbMajorTab := StrLen(MajorLabel);
    Info.pszMinorTab := MinorLabel;
    Info.cbMinorTab := StrLen(MinorLabel);
    Info.pszStatusLine := Status;
    Info.cbStatusLine := StrLen(Status);
    PairLabels := SetPageInfo(Shared, @Info);
end;

procedure TProbeBook.SetupWindow;
var
    Info: BookPageInfo;
begin
    inherited SetupWindow;

    Veto := False;
    Events := 'Start';

    SetDimensions(TabW, TabH, bka_MajorTab);

    Immediate := New(PProbePage, InitPage(@Self, IdNow, 'Immediate dialog'));
    Deferred := New(PProbePage, InitPage(@Self, IdLater, 'Deferred dialog'));
    Action := 'Set dialog   Now ' + Flag(AddDialog(Immediate, FirstTag, 'Now', True));
    Action := Action + '   Later ' + Flag(AddDialog(Deferred, SecondTag, 'Later', False));
    Shared := InsertPage(NoPage, PageFlags or bka_Minor, bka_Last);

    BeginInfo(Info, bfa_PageFromHWnd or bfa_PageData);

    Info.hwndPage := GetPageWindow(Immediate^.PageId);
    Info.ulPageData := SharedTag;
    Action := Action + '   Share ' + Flag(SetPageInfo(Shared, @Info));
    Action := Action + '   Labels ' + Flag(PairLabels('Shared', 'Minor', 'Shared window'));

    TurnToPage(Immediate^.PageId);
end;

function TProbeBook.PageReading: String;
var
    Info: BookPageInfo;
    Major, Minor, Status: TBuffer;
    OK: Bool;
begin
    FillChar(Major, SizeOf(Major), 0);
    FillChar(Minor, SizeOf(Minor), 0);
    FillChar(Status, SizeOf(Status), 0);

    { Keep the last byte of each real buffer outside the query. }
    BeginInfo(Info, LabelFlags or bfa_PageData or bfa_PageFromHWnd);

    Info.pszMajorTab := @Major;
    Info.cbMajorTab := Limit;
    Info.pszMinorTab := @Minor;
    Info.cbMinorTab := Limit;
    Info.pszStatusLine := @Status;
    Info.cbStatusLine := Limit;
    OK := GetPageInfo(Shared, @Info);
    PageReading := 'PageInfo ' + Flag(OK) + '   ' + StrPas(Major) +
        ' / ' + StrPas(Minor) + '   status ' + StrPas(Status) +
        '   tag ' + Num(Info.ulPageData) + '   HWND ' + Num(Info.hwndPage);
end;

function TProbeBook.ScalarReading: String;
var
    Text: BookText;
    Tab, Status: TBuffer;
    Length: Long;
begin
    FillChar(Tab, SizeOf(Tab), 0);
    FillChar(Status, SizeOf(Status), 0);

    Text.pString := @Tab;
    Text.textLen := Limit;
    Length := GetTabText(Shared, @Text);
    Text.pString := @Status;
    Text.textLen := Limit;

    GetStatusLineText(Shared, @Text);

    ScalarReading := 'Scalar   tab ' + StrPas(Tab) +
        ' (' + Num(Length) + ')   status ' + StrPas(Status) +
        '   tag ' + Num(GetPageData(Shared));
end;

procedure TProbeBook.ShortQuery;
var
    Info: BookPageInfo;
    Text: BookText;
    Short: TBuffer;
    Required: Long;
    OK: Bool;
begin
    FillChar(Short, SizeOf(Short), Guard);

    { Always bound the display, even if the platform fills the whole request. }
    Short[SmallBuffer + GuardBytes] := Nul;
    Short[Limit] := Nul;
    Text.pString := nil;
    Text.textLen := LengthOnly;
    Required := GetTabText(Shared, @Text);

    BeginInfo(Info, bfa_MajorTabText);

    Info.pszMajorTab := @Short;
    Info.cbMajorTab := SmallBuffer;
    OK := GetPageInfo(Shared, @Info);
    Action := 'Short ' + Flag(OK) + '   text ' + StrPas(Short) +
        '   cb ' + Num(Info.cbMajorTab) + '   next byte ' + Num(Ord(Short[SmallBuffer])) +
        '   size only ' + Num(Required);
end;

procedure TProbeBook.NextPage;
var
    Current, Target: Long;
begin
    Current := GetPageID(NoPage, bka_Top, NoStyle);
    Target := GetPageID(Current, bka_Next, NoStyle);

    if Target = NoPage then
        Target := Immediate^.PageId;

    Action := 'Turn to page ' + Num(Target);

    TurnToPage(Target);
end;

procedure TProbeBook.Pending(var Msg: TMessage);
var
    Change: PPageSelectNotify;
begin
    Change := PPageSelectNotify(Msg.Param2);
    Events := 'Pending ' + Num(Change^.ulPageIdNew);

    if Veto then
    begin
        Change^.ulPageIdNew := NoPage;
        Veto := False;
        Events := Events + '   veto';

        PProbeView(Parent)^.Report;
    end;
end;

procedure TProbeBook.Selected(var Msg: TMessage);
begin
    Events := Events + '   Selected ' + Num(PPageSelectNotify(Msg.Param2)^.ulPageIdNew);

    PProbeView(Parent)^.Report;
end;

procedure TProbeView.Report;
begin
    if not Ready then
        Exit;

    with Book^ do
    begin
        Lines[ActionRow]^.Display(Action);
        Lines[HandleRow]^.Display(
            'Top ' + Num(GetPageID(NoPage, bka_Top, NoStyle)) +
                '   HWND   Now ' + Num(GetPageWindow(Immediate^.PageId)) +
                '   Later ' + Num(GetPageWindow(Deferred^.PageId)) +
                '   Shared ' + Num(GetPageWindow(Shared))
        );
        Lines[InitRow]^.Display(
            'WM_INITDLG   Now ' + Num(Immediate^.Loads) +
                '   Later ' + Num(Deferred^.Loads) + '   HWND at init ' + Num(Immediate^.Seen) +
                ' / ' + Num(Deferred^.Seen)
        );
        Lines[EventRow]^.Display(Events);
        Lines[InfoRow]^.Display(PageReading);
        Lines[ScalarRow]^.Display(ScalarReading);
    end;
end;

procedure TProbeView.WMCommand(var Msg: TMessage);
begin
    with Book^ do
        case Msg.Param1Lo of
            IdNext:
                NextPage;

            IdVeto:
                begin
                    Veto := not Veto;
                    Action := 'Veto next turn   ' + Flag(Veto);
                end;

            IdPair:
                Action := 'Set two labels   ' + Flag(PairLabels('Major', 'Minor', 'Two labels'));

            IdScalar:
                begin
                    Action := 'Set scalar tab   ' + Flag(SetTabText(Shared, 'Copy'));
                    Action := Action + '   status ' + Flag(SetStatusLineText(Shared, 'One label'));
                end;

            IdShort:
                ShortQuery;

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

procedure TProbeView.WMPurpose(var Msg: TMessage);
begin
    if Msg.Param1Lo <> IdPurpose then
    begin
        DefWndProc(Msg);

        Exit;
    end;

    ShowMessage(HWindow, PurposeText, AppTitle);

    Msg.Result := HelpHandled;
end;

procedure TProbeView.SetupWindow;
const
    Captions: array[IdNext..IdClose] of String[10] = (
        'Next',
        'Veto once',
        'Two labels',
        'One label',
        'Short',
        'Read',
        'Close'
    );

var
    I: Long;
    Action: PAction;
    Buffer: TBuffer;
    Purpose: PHelpButton;
begin
    Ready := False;
    Book := New(PProbeBook, Init(@Self, IdBook, Edge, BookY, BookW, BookH, PageFlags));
    Book^.Attr.Style := Book^.Attr.Style or TabbedDialog or bks_MajorTabTop;

    for I := 1 to Rows do
        Lines[I] := New(
            PLine,
            Init(@Self, IdLines + I - 1, nil, Edge, LineY + (Rows - I) * RowH, BookW, RowH, MaxLine)
        );

    for I := IdNext to IdClose do
        New(Action, InitAction(@Self, I, StrPCopy(Buffer, Captions[I])));

    New(Purpose, Init(@Self, IdPurpose, '~Help', Edge + Buttons * (ButtonW + Gap), Edge, ButtonW, ButtonH));
    inherited SetupWindow;

    Ready := True;

    Report;
end;

procedure TProbeView.Paint(PS: HPS; var Rect: RectL);
begin
    WinFillRect(PS, Rect, sysclr_DialogBackground);
end;

constructor TProbeFrame.Init;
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

procedure TProbeFrame.InitClientWindow;
begin
    ClientWnd := New(PProbeView, Init(@Self, nil));
end;

procedure TProbeApp.InitMainWindow;
begin
    MainWindow := New(PProbeFrame, Init);
end;

begin
    App.Init(AppTitle);
    App.Run;
    App.Done;
end.
