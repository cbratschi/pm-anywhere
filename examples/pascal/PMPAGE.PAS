program PMPage;
{$PMTYPE PM}

{ PM Page Sizing 1.0. Compare two real page windows with the rectangle
  calculated by WC_NOTEBOOK. Only one page requests automatic sizing. }

uses
    PMApp, Strings, OS2Def, OS2PMApi, Warp4;

const
    { Help belongs to the probe, outside the measured control IDs. }
    IdPurpose = 975;
    HelpHandled = 0; { WM_HELP has no return data. }
    PurposeText = 'Compare automatic and manual notebook page sizes. ' +
        'Narrow the page, press Read and compare the target positions. ' +
        'Click each target and check the hit counts.';

    AppTitle = 'PM Page Sizing 1.0';
    NoResource = 0;
    NoPage = 0;
    NoHandle = 0;
    NoStyle = 0;
    NoCalls = 0;
    NoOffset = $FFFF; { No presentation parameters or control data. }
    ClassMask = $FFFF; { Numeric class in a packed DLGTITEM. }
    DialogCodePage = 850;
    TabbedDialog = $0800; { BKS_TABBEDDIALOG in PMSTDDLG.H. }
    AutoFlags = bka_Major or bka_AutoPageSize;
    TextLimit = 48;
    MaxLine = 96;
    MaxOrder = 24;

    IdBook = 101;
    IdAuto = 111;
    IdManual = 112;
    IdBody = 121;
    IdTarget = 122;
    IdWide = 201;
    IdEdge = 202;
    IdNarrow = 203;
    IdFit = 204;
    IdOffset = 205;
    IdRead = 206;
    IdClose = 207;
    IdLines = 301;

    { Window and control dimensions in PM pels. }
    Origin = 0;
    Margin = 8;
    Gap = 6;
    Sides = 2;
    OffsetX = -32; { Conversion test with a signed nonzero origin. }
    OffsetY = 17;
    BookW = 638; { Preserve the page measurements when the action row changes. }
    ButtonH = 26;
    Buttons = IdClose - IdWide + 1;
    ButtonW = (BookW + Gap) div (Buttons + 1) - Gap; { One more slot for Help. }
    BookH = 180;
    TabW = 110;
    TabH = 26;
    RowH = 20;
    BookRow = 1;
    PageRow = 2;
    AutoRow = 3;
    ManualRow = 4;
    NotifyRow = 5;
    OrderRow = 6;
    Rows = OrderRow;
    LineY = Margin + ButtonH + Margin;
    BookY = LineY + Rows * RowH + Margin;
    ClientW = BookW + Sides * Margin;
    ClientH = BookY + BookH + Margin;

    { Page contents in dialog units. The test reads the created Target
      button back from PM before deciding where to cut the page. }
    ChildCount = 2;
    DialogW = 230;
    DialogH = 32;
    BodyX = 6;
    BodyY = 10;
    BodyW = 108;
    BodyH = 10;
    TargetX = 148;
    TargetY = 8;
    TargetW = 48;
    TargetH = 14;

type
    TBuffer = array[0..TextLimit] of Char;

    TPageTemplate = packed record
        Layout: DlgTemplate;
        Body, Target: DlgTItem;
        LabelText, ButtonText: TBuffer;
    end;

    PLine = ^TLine;
    TLine = object(TStatic)
        procedure Display(Text: String);
    end;

    PAction = ^TAction;
    TAction = object(TButton)
        constructor InitAction(Owner: PWindowsObject; Id: Long; Caption: PChar);
    end;

    PPageWindow = ^TPageWindow;
    TPageWindow = object(TDialog)
        Data: TPageTemplate;
        Target: PAction;
        PageId, Sizes, Hits: Long;
        Mark: Char;

        constructor InitPage(Owner: PWindowsObject; Id: Long; Caption: PChar; Code: Char);
        function Reading: String;
        procedure WMSize(var Msg: TMessage); virtual wm_First + wm_Size;
        procedure WMCommand(var Msg: TMessage); virtual wm_First + wm_Command;
    end;

    PSizeBook = ^TSizeBook;
    TSizeBook = object(TNotebook)
        Automatic, Manual: PPageWindow;
        Notices, LastId, LastCode: Long;
        LastWindow: HWnd;
        Events: String[MaxOrder];

        procedure SetupWindow; virtual;
        function Attach(Page: PPageWindow; Styles: SmallWord; Caption: PChar): Bool;
        function PageArea(var Area: RectL; Offset: Boolean): Bool;
        function FitManual: Bool;
        function ResizeBook(Action: Long): Bool;
        procedure Changed(var Msg: TMessage); virtual nf_First + bkn_NewPageSize;
        procedure Selected(var Msg: TMessage); virtual nf_First + bkn_PageSelected;
    end;

    PSizeView = ^TSizeView;
    TSizeView = object(TWindow)
        Book: PSizeBook;
        Lines: array[1..Rows] of PLine;
        Ready: Boolean;

        procedure SetupWindow; virtual;
        procedure Paint(PS: HPS; var Rect: RectL); virtual;
        procedure Report(Offset: Boolean);
        procedure WMCommand(var Msg: TMessage); virtual wm_First + wm_Command;
        procedure WMPurpose(var Msg: TMessage); virtual wm_First + wm_Help;
    end;

    PSizeFrame = ^TSizeFrame;
    TSizeFrame = object(TFrameWindow)
        constructor Init;
        procedure InitClientWindow; virtual;
    end;

    TSizeApp = object(TApplication)
        procedure InitMainWindow; virtual;
    end;

var
    App: TSizeApp;

function Num(Value: Long): String;
var
    S: String;
begin
    Str(Value, S);

    Num := S;
end;

function Bounds(X, Y, W, H: Long): String;
begin
    Bounds := '(' + Num(X) + ',' + Num(Y) + ')   ' + Num(W) + ' x ' + Num(H);
end;

function Extent(R: RectL): String;
begin
    Extent := Bounds(R.xLeft, R.yBottom, R.xRight - R.xLeft, R.yTop - R.yBottom);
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
        Margin + (Id - IdWide) * (ButtonW + Gap),
        Margin,
        ButtonW,
        ButtonH,
        False
    );
end;

constructor TPageWindow.InitPage(Owner: PWindowsObject; Id: Long; Caption: PChar; Code: Char);
var
    LabelLine: PLine;
begin
    inherited Init(Owner, Id);
    DisableAutoCreate;
    DisableCenterDialog;

    Mark := Code;
    Sizes := NoCalls;
    Hits := NoCalls;

    New(LabelLine, InitResource(@Self, IdBody, TextLimit));

    Target := New(PAction, InitResource(@Self, IdTarget));

    { Keep the packed header, both children and both strings together for PM. }
    FillChar(Data, SizeOf(Data), 0);
    StrPCopy(Data.LabelText, StrPas(Caption));
    StrPCopy(Data.ButtonText, 'Target');

    with Data.Layout do
    begin
        cbTemplate := SizeOf(Data);
        codepage := DialogCodePage;
        offadlgti := SizeOf(DlgTemplate) - SizeOf(DlgTItem);
        adlgti.cChildren := ChildCount;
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
        cchText := StrLen(Data.LabelText);
        offText := SizeOf(DlgTemplate) + ChildCount * SizeOf(DlgTItem);
        flStyle := ws_Visible or ss_Text or dt_Left;
        X := BodyX;
        Y := BodyY;
        cx := BodyW;
        cy := BodyH;
        id := IdBody;
        offPresParams := NoOffset;
        offCtlData := NoOffset;
    end;

    with Data.Target do
    begin
        offClassName := ULong(wc_Button) and ClassMask;
        cchText := StrLen(Data.ButtonText);
        offText := Data.Body.offText + SizeOf(TBuffer);
        flStyle := ws_Visible or ws_TabStop or bs_PushButton;
        X := TargetX;
        Y := TargetY;
        cx := TargetW;
        cy := TargetH;
        id := IdTarget;
        offPresParams := NoOffset;
        offCtlData := NoOffset;
    end;
end;

function TPageWindow.Reading: String;
var
    Pos: Swp;
begin
    if (HWindow <> NoHandle) and WinQueryWindowPos(HWindow, Pos) then
        Reading := Bounds(Pos.X, Pos.Y, Pos.cx, Pos.cy) +
            '   WM_SIZE ' + Num(Sizes) + '   Hits ' + Num(Hits)
    else
        Reading := 'No window';
end;

procedure TPageWindow.WMSize(var Msg: TMessage);
begin
    Inc(Sizes);

    with PSizeBook(Parent)^ do
        Events := Events + Mark;

    inherited WMSize(Msg);
end;

procedure TPageWindow.WMCommand(var Msg: TMessage);
begin
    if Msg.Param1Lo = IdTarget then
    begin
        Inc(Hits);
        PSizeView(Parent^.Parent)^.Report(False);
    end
    else
        inherited WMCommand(Msg);
end;

function TSizeBook.Attach(Page: PPageWindow; Styles: SmallWord; Caption: PChar): Bool;
var
    Info: BookPageInfo;
begin
    Page^.PageId := InsertPage(NoPage, Styles, bka_Last);

    SetTabText(Page^.PageId, Caption);
    FillChar(Info, SizeOf(Info), 0);

    Info.cb := SizeOf(Info);
    Info.fl := bfa_PageFromDlgTemplate;
    Info.bLoadDlg := True;
    Info.pfnPageDlgProc := @PMAppDlgProc;
    Info.pPageDlgCreateParams := Page^.Attr.Params;
    Info.pdlgtPage := @Page^.Data.Layout;
    Attach := SetPageInfo(Page^.PageId, @Info);
end;

procedure TSizeBook.SetupWindow;
begin
    inherited SetupWindow;

    Events := '';
    Notices := NoCalls;
    LastId := NoResource;
    LastCode := NoCalls;
    LastWindow := NoHandle;

    SetDimensions(TabW, TabH, bka_MajorTab);

    Automatic := New(PPageWindow, InitPage(@Self, IdAuto, 'Automatic sizing', 'A'));
    Manual := New(PPageWindow, InitPage(@Self, IdManual, 'Use Fit manual to resize', 'M'));

    if not Attach(Automatic, AutoFlags, 'Automatic') then
        Events := 'Auto failed';

    if not Attach(Manual, bka_Major, 'Manual') then
        Events := 'Manual failed';

    if not FitManual then
        Events := Events + ' Fit failed';

    TurnToPage(Automatic^.PageId);
end;

function TSizeBook.PageArea(var Area: RectL; Offset: Boolean): Bool;
begin
    UpdateWindowRect;

    Area.xLeft := Origin;
    Area.yBottom := Origin;

    if Offset then
    begin
        Area.xLeft := OffsetX;
        Area.yBottom := OffsetY;
    end;

    Area.xRight := Area.xLeft + Attr.W;
    Area.yTop := Area.yBottom + Attr.H;
    PageArea := CalcPageSize(@Area, True);
end;

function TSizeBook.FitManual: Bool;
var
    R: RectL;
begin
    FitManual := False;

    if Manual^.HWindow = NoHandle then
        Exit;

    if not PageArea(R, False) then
        Exit;

    FitManual := WinSetWindowPos(
        Manual^.HWindow,
        NoHandle,
        R.xLeft,
        R.yBottom,
        R.xRight - R.xLeft,
        R.yTop - R.yBottom,
        swp_Move or swp_Size
    );
end;

function TSizeBook.ResizeBook(Action: Long): Bool;
var
    R: RectL;
    NextW, NextH: Long;
begin
    ResizeBook := False;
    NextW := BookW;
    NextH := BookH;

    if Action <> IdWide then
    begin
        if Automatic^.Target^.HWindow = NoHandle then
            Exit;

        if not PageArea(R, False) then
            Exit;

        Automatic^.Target^.UpdateWindowRect;

        with Automatic^.Target^.Attr do
            if Action = IdEdge then
                R.xRight := R.xLeft + X + W div Sides
            else
            begin
                R.xRight := R.xLeft + X - Margin;
                R.yTop := R.yBottom + Y + H + Margin;
            end;

        if not CalcPageSize(@R, False) then
            Exit;

        NextW := R.xRight - R.xLeft;

        if Action = IdNarrow then
            NextH := R.yTop - R.yBottom;
    end;

    ResizeBook := WinSetWindowPos(HWindow, NoHandle, Origin, Origin, NextW, NextH, swp_Size);
end;

procedure TSizeBook.Changed(var Msg: TMessage);
begin
    Inc(Notices);

    LastId := Msg.Param1Lo;
    LastCode := Msg.Param1Hi;
    LastWindow := Msg.Param2;
    Events := Events + 'N';
end;

procedure TSizeBook.Selected(var Msg: TMessage);
begin
    PSizeView(Parent)^.Report(False);
end;

procedure TSizeView.Report(Offset: Boolean);
var
    R: RectL;
    Page, Outer, Top: String;
    Current: Long;
begin
    if not Ready then
        Exit;

    with Book^ do
    begin
        Current := GetPageID(NoPage, bka_Top, NoStyle);

        if Current = NoPage then
            Top := 'None'
        else if Current = Automatic^.PageId then
            Top := 'Automatic'
        else
            Top := 'Manual';

        Page := 'Failed';
        Outer := 'Failed';

        if PageArea(R, Offset) then
        begin
            Page := Extent(R);

            if CalcPageSize(@R, False) then
                Outer := Extent(R);
        end;

        Lines[BookRow]^.Display(
            'Top ' + Top + '   Book ' + Num(Attr.W) + ' x ' + Num(Attr.H) + '   HWND ' + Num(HWindow)
        );
        Lines[PageRow]^.Display('Page ' + Page + '   Back ' + Outer);
        Lines[AutoRow]^.Display('Automatic ' + Automatic^.Reading);
        Lines[ManualRow]^.Display('Manual ' + Manual^.Reading);
        Lines[NotifyRow]^.Display(
            'BKN_NEWPAGESIZE ' + Num(Notices) + '   ID ' + Num(LastId) +
                '   Code ' + Num(LastCode) + '   mp2 ' + Num(LastWindow)
        );
        Lines[OrderRow]^.Display('Order [' + Events + ']   N notice   A auto size   M manual size');
    end;
end;

procedure TSizeView.WMCommand(var Msg: TMessage);
var
    Action: Long;
    OK: Bool;
begin
    Action := Msg.Param1Lo;

    with Book^ do
        case Action of
            IdWide, IdEdge, IdNarrow, IdFit:
                begin
                    Events := '';

                    if Action = IdFit then
                        OK := FitManual
                    else
                        OK := ResizeBook(Action);

                    if not OK then
                        Events := Events + ' Failed';
                end;

            IdOffset, IdRead:;

            IdClose:
                begin
                    Application^.Quit(True);

                    Exit;
                end;

            else
                inherited WMCommand(Msg);

                Exit;
        end;

    Report(Action = IdOffset);
end;

procedure TSizeView.WMPurpose(var Msg: TMessage);
begin
    if Msg.Param1Lo <> IdPurpose then
    begin
        DefWndProc(Msg);

        Exit;
    end;

    ShowMessage(HWindow, PurposeText, AppTitle);

    Msg.Result := HelpHandled;
end;

procedure TSizeView.SetupWindow;
const
    Captions: array[IdWide..IdClose] of String[10] = (
        'Wide',
        'Edge',
        'Narrow',
        'Fit manual',
        'Offset',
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
    Book := New(PSizeBook, Init(@Self, IdBook, Margin, BookY, BookW, BookH, AutoFlags));
    Book^.Attr.Style := Book^.Attr.Style or TabbedDialog or bks_MajorTabTop;

    for I := 1 to Rows do
        Lines[I] := New(
            PLine,
            Init(@Self, IdLines + I - 1, nil, Margin, LineY + (Rows - I) * RowH, BookW, RowH, MaxLine)
        );

    for I := IdWide to IdClose do
        New(Action, InitAction(@Self, I, StrPCopy(Buffer, Captions[I])));

    New(
        Purpose,
        Init(@Self, IdPurpose, '~Help', Margin + Buttons * (ButtonW + Gap), Margin, ButtonW, ButtonH)
    );
    inherited SetupWindow;

    Ready := True;

    Report(False);
end;

procedure TSizeView.Paint(PS: HPS; var Rect: RectL);
begin
    WinFillRect(PS, Rect, sysclr_DialogBackground);
end;

constructor TSizeFrame.Init;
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

procedure TSizeFrame.InitClientWindow;
begin
    ClientWnd := New(PSizeView, Init(@Self, nil));
end;

procedure TSizeApp.InitMainWindow;
begin
    MainWindow := New(PSizeFrame, Init);
end;

begin
    App.Init(AppTitle);
    App.Run;
    App.Done;
end.
