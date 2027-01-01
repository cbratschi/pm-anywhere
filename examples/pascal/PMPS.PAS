program PMPS;
{$PMTYPE PM}

{ PM PS Probe 1.0. Read PM and GPI results before updating the labels.
  The guest keeps no files and operates only on its own test windows. }

uses
    PMApp, Strings, OS2Def, OS2PMApi;

const
    { Help belongs to the probe, outside the measured control IDs. }
    IdPurpose = 975;
    PurposeText = 'Inspect the graphics state of overlapping windows. ' +
        'Reverse their order and compare clipping, colors, fonts and saved positions.';

    AppTitle = 'PM PS Probe 1.0';
    NoHandle = 0;
    NoResource = 0;
    NoFlags = 0;
    NoProperty = 0;
    StateHeading =
        'PS handle    C color    T table format, low, high, options    F font ID    P current point';
    BandHeading =
        'Bands from top    ref window    flags    PS handle    box code and corners    fill    release';
    NoLevel = 0;
    FontFailure = 0; { PMGPI.H GPI_ERROR for GpiCreateLogFont. }
    LastLevel = -1; { GpiRestorePS relative to the top. }
    Handled = 0;
    NoTable = 0;
    FirstIndex = 0;
    InitialFont = 0;
    FontID = 7; { Logical ID reserved by this probe on its test PS. }
    TestRGB = $345678;
    FirstPoint = 11;
    SecondPoint = 31;
    ThirdPoint = 51;
    PaintPoint = 71;
    DeltaY = 6;
    MaxCaption = 120;
    RowCount = 15;
    IdPanel = 101;
    IdLeft = 102;
    IdTarget = 103;
    IdMarker = 104;
    IdRight = 105;
    IdChild = 106;
    IdCache = 201;
    IdPrivate = 202;
    IdClip = 203;
    IdReverse = 204;
    IdClear = 205;
    IdClose = 206;
    IdHeading = 300;
    IdRows = 310;

    { PM pels. Each clip test draws a distinct stripe in target coordinates. }
    Origin = 0;
    FrameSides = 2;
    Edge = 8;
    Gap = 6;
    LineHeight = 17;
    PageWidth = 594; { Preserve the measured client geometry, in PM pels. }
    ButtonHeight = 26;
    ActionCount = IdClose - IdCache + 1;
    Step = (PageWidth + Gap) div (ActionCount + 1); { Include Help. }
    ButtonWidth = Step - Gap;
    ClientWidth = PageWidth + Edge * 2;
    HeadingY = Edge + ButtonHeight + Gap + RowCount * LineHeight;
    PanelY = HeadingY + LineHeight + Gap;
    BandCount = 8;
    BandHeight = 12;
    StripeHeight = 6;
    TargetX = 48;
    TargetW = PageWidth - TargetX * 2;
    TargetH = BandCount * BandHeight;
    PanelHeight = TargetH + 2 * Edge;
    ClientHeight = PanelY + PanelHeight + Edge;
    SideWidth = 120;
    MarkerX = 320;
    MarkerWidth = 62;
    ChildX = 153;
    ChildWidth = 60;
    SampleX = 106;
    SampleWidth = 34;
    SampleHeight = 24;
    SiblingCount = 4; { Bound the QW_NEXT walk even for unexpected results. }

type
    PProbe = ^TProbe;
    PSurface = ^TSurface;
    TSurface = object(TWindow)
        Host: PProbe;
        Face: Long;
        Measuring: Boolean;
        PrivatePS: HPS;

        constructor InitSurface(Owner: PWindowsObject; View: PProbe; Id, X, Y, W, H, Color: Long);
        function GetClassName: PChar; virtual;
        procedure WMPaint(var Msg: TMessage); virtual wm_First + wm_Paint;
        procedure Paint(PS: HPS; var Rect: RectL); virtual;
        procedure MeasurePaint(Space: HPS);
    end;

    PAction = ^TAction;
    TAction = object(TButton)
        constructor InitAction(Owner: PWindowsObject; Id: Long; Text: PChar);
    end;

    PLine = ^TLine;
    TLine = object(TStatic)
        procedure Display(Text: String);
    end;

    TProbe = object(TWindow)
        Panel, LeftBar, Target, Marker, RightBar, Child: PSurface;
        Heading: PLine;
        Rows: array[1..RowCount] of PLine;
        Readings: array[1..RowCount] of String[MaxCaption];
        Count: Long;

        procedure SetupWindow; virtual;
        procedure Paint(PS: HPS; var Rect: RectL); virtual;
        procedure Log(Text: String);
        procedure Flush;
        procedure State(LabelText: String; PS: HPS);
        procedure Cache;
        procedure PrivateSpace;
        procedure ClipRow(Name: String; Ref: HWnd; ClipFlags: Long);
        procedure Clipping(Reverse: Boolean);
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

function Pair(X, Y: Long): String;
begin
    Pair := Num(X) + ',' + Num(Y);
end;

function Change(PS: HPS; Color, X: Long): String;
var
    P: PointL;
    C, M: Bool;
begin
    P.x := X;
    P.y := X + DeltaY;
    C := GpiSetColor(PS, Color);
    M := GpiSetCurrentPosition(PS, P);
    Change := ' set=' + Flag(C) + '/' + Flag(M);
end;

constructor TSurface.InitSurface(Owner: PWindowsObject; View: PProbe; Id, X, Y, W, H, Color: Long);
begin
    inherited Init(Owner, nil);

    Host := View;
    Face := Color;
    PrivatePS := NoHandle;
    Measuring := False;
    Attr.ID := Id;
    Attr.X := X;
    Attr.Y := Y;
    Attr.W := W;
    Attr.H := H;

    { Keep the explicit PSF cases separate from window style exclusions. }
    Attr.Style := Attr.Style and not (ws_ClipSiblings or ws_ClipChildren);
end;

function TSurface.GetClassName: PChar;
begin
    GetClassName := 'PM PS Probe surface';
end;

procedure TSurface.WMPaint(var Msg: TMessage);
var
    PS: HPS;
    R: RectL;
begin
    { PMApp supplies the normal NULLHANDLE paint path. Only a caller-owned
      PS requires the alternate WinBeginPaint signature. }
    if PrivatePS = NoHandle then
        inherited WMPaint(Msg)
    else
    begin
        PS := WinBeginPaint(HWindow, PrivatePS, @R);

        if PS = NoHandle then
            Host^.Log('WinBeginPaint returned NULLHANDLE')
        else
        begin
            Paint(PS, R);
            Host^.Log('WinEndPaint=' + Flag(WinEndPaint(PS)));
        end;

        Msg.Result := Handled;
    end;
end;

procedure TSurface.Paint(PS: HPS; var Rect: RectL);
var
    Patch: RectL;
    Save: Long;
    Status: String;
begin
    if Measuring then
    begin
        if PrivatePS = NoHandle then
            Host^.State('Paint null', PS)
        else
        begin
            Host^.State('Paint supplied', PS);

            Save := GpiSavePS(PS);
            Status := 'Inside save=' + Num(Save);

            if Save > NoLevel then
                Status := Status + ' restore=' + Flag(GpiRestorePS(PS, Save));

            Host^.Log(Status);
        end;

        Status := Change(PS, clr_Yellow, PaintPoint);

        Host^.State('Inside' + Status, PS);
    end;

    WinFillRect(PS, Rect, Face);

    if Attr.ID = IdTarget then
    begin
        Patch.xLeft := SampleX;
        Patch.yBottom := Edge;
        Patch.xRight := SampleX + SampleWidth;
        Patch.yTop := Edge + SampleHeight;

        WinFillRect(PS, Patch, clr_PaleGray);
    end;
end;

procedure TSurface.MeasurePaint(Space: HPS);
var
    Damage, Sent: Bool;
begin
    PrivatePS := Space;
    Measuring := True;
    Damage := Redraw;
    Sent := Update;
    Measuring := False;
    PrivatePS := NoHandle;

    Host^.Log('Redraw=' + Flag(Damage) + '   Update=' + Flag(Sent));
end;

constructor TAction.InitAction(Owner: PWindowsObject; Id: Long; Text: PChar);
begin
    inherited Init(Owner, Id, Text, Edge + (Id - IdCache) * Step, Edge, ButtonWidth, ButtonHeight, False);
end;

procedure TLine.Display(Text: String);
var
    Buffer: array[0..MaxCaption] of Char;
begin
    SetText(StrPCopy(Buffer, Copy(Text, 1, MaxCaption)));
end;

procedure TProbe.Log(Text: String);
begin
    if Count < RowCount then
    begin
        Inc(Count);

        Readings[Count] := Text;
    end
    else
        Readings[RowCount] := 'Additional readings exceed this page.';
end;

procedure TProbe.Flush;
var
    I: Long;
begin
    for I := 1 to RowCount do
        if I <= Count then
            Rows[I]^.Display(Readings[I])
        else
            Rows[I]^.Display('');

    Count := 0;
end;

procedure TProbe.State(LabelText: String; PS: HPS);
var
    Data: array[0..qcd_Lct_Options] of Long;
    P: PointL;
    Table, Pos: String;
begin
    if PS = NoHandle then
    begin
        Log(LabelText + '   NULLHANDLE');

        Exit;
    end;

    Table := '?';
    Pos := '?';

    if GpiQueryColorData(PS, High(Data) + 1, Data[0]) then
        Table := Pair(Data[qcd_Lct_Format], Data[qcd_Lct_LoIndex]) +
            ',' + Pair(Data[qcd_Lct_HiIndex], Data[qcd_Lct_Options]);

    if GpiQueryCurrentPosition(PS, P) then
        Pos := Pair(P.x, P.y);

    Log(
        LabelText + '   PS ' + Num(PS) + '   C ' + Num(GpiQueryColor(PS)) +
            '   T ' + Table + '   F ' + Num(GpiQueryCharSet(PS)) +
            '   P ' + Pos
    );
end;

procedure TProbe.Cache;
var
    A, B: HPS;
    Font: FAttrs;
    Match, Original, Direct, InheritedSize: Long;
    FontName: array[0..MaxCaption] of Char;
    Status: String;
begin
    Direct := Target^.GetPresParam(pp_FontNameSize, NoProperty, nil, MaxCaption, @FontName, qpf_NoInherit);

    FillChar(FontName, SizeOf(FontName), 0);

    InheritedSize := Target^.GetPresParam(pp_FontNameSize, NoProperty, nil, MaxCaption, @FontName, NoFlags);

    Log(
        'PP_FONTNAMESIZE local/inheritable bytes=' + Num(Direct) +
            '/' + Num(InheritedSize) + '   ' + StrPas(FontName)
    );

    A := WinGetPS(Target^.HWindow);

    State('Get A', A);

    if A = NoHandle then
        Exit;

    Original := GpiQueryCharSet(A);
    Status := 'LCOLF_RGB=' + Flag(GpiCreateLogColorTable(A, NoFlags, lcolf_RGB, FirstIndex, NoTable, nil));

    FillChar(Font, SizeOf(Font), 0);

    Font.usRecordLength := SizeOf(Font);

    StrCopy(Font.szFaceName, 'Helv');

    Match := GpiCreateLogFont(A, nil, FontID, Font);
    Status := Status + '   Helv=' + Num(Match);

    if Match <> FontFailure then
        Status := Status + '   Select=' + Flag(GpiSetCharSet(A, FontID));

    Log(Status);

    Status := Change(A, TestRGB, FirstPoint);

    State('A' + Status, A);

    B := WinGetPS(Target^.HWindow);

    State('Get B', B);

    if B <> NoHandle then
    begin
        Status := Change(B, clr_Red, SecondPoint);

        State('B' + Status, B);
        State('A with B', A);
        Log('Release B=' + Flag(WinReleasePS(B)));
    end;

    State('A again', A);

    Status := '';

    if Match <> FontFailure then
    begin
        if Original < InitialFont then
            Original := InitialFont;

        Status := 'Select old=' + Flag(GpiSetCharSet(A, Original));
        Status := Status + '   Delete font=' + Flag(GpiDeleteSetID(A, FontID));
    end;

    Log(Status + '   Release A=' + Flag(WinReleasePS(A)));
    Target^.MeasurePaint(NoHandle);

    A := WinGetPS(Target^.HWindow);

    State('Get C', A);

    if A <> NoHandle then
        Log('Release C=' + Flag(WinReleasePS(A)));
end;

procedure TProbe.PrivateSpace;
var
    DC: HDC;
    PS: HPS;
    Size: SizeL;
    A, B: Long;
    Status: String;
begin
    DC := WinOpenWindowDC(Target^.HWindow);

    Log('WinOpenWindowDC=' + Num(DC));

    if DC = NoHandle then
        Exit;

    Size.cx := TargetW;
    Size.cy := TargetH;
    PS := GpiCreatePS(HAnchor, DC, Size, pu_Pels or gpit_Normal or gpia_Assoc);

    State('Created', PS);

    if PS = NoHandle then
        Exit;

    Status := Change(PS, clr_Red, FirstPoint);
    A := GpiSavePS(PS);

    State('A' + Status + ' save=' + Num(A), PS);

    Status := Change(PS, clr_Blue, SecondPoint);
    B := GpiSavePS(PS);

    State('B' + Status + ' save=' + Num(B), PS);

    Status := Change(PS, clr_Green, ThirdPoint);

    State('C' + Status, PS);
    Target^.MeasurePaint(PS);
    State('After paint', PS);

    if B > NoLevel then
    begin
        Status := Flag(GpiRestorePS(PS, LastLevel));

        State('Restore -1=' + Status, PS);
    end;

    if A > NoLevel then
    begin
        Status := Flag(GpiRestorePS(PS, A));

        State('Restore ' + Num(A) + '=' + Status, PS);
    end;

    { The window owns its DC until destruction. }
    Status := 'Detach=' + Flag(GpiAssociate(PS, NoHandle));

    Log(Status + '   Destroy=' + Flag(GpiDestroyPS(PS)));
end;

procedure TProbe.ClipRow(Name: String; Ref: HWnd; ClipFlags: Long);
var
    PS: HPS;
    R, Box: RectL;
    Code, Color: Long;
    Status: String;
begin
    Status := Num(Count + 1) + ' ' + Name + '   ref ' + Num(Ref) + '   flags ' + Num(ClipFlags);
    PS := WinGetClipPS(Target^.HWindow, Ref, ClipFlags);

    if PS = NoHandle then
    begin
        Log(Status + '   NULLHANDLE');

        Exit;
    end;

    FillChar(Box, SizeOf(Box), 0);

    Code := GpiQueryClipBox(PS, Box);
    Status := Status + '   PS ' + Num(PS) + '   box ' + Num(Code);

    if Code <> rgn_Error then
        Status := Status + '   ' + Pair(Box.xLeft, Box.yBottom) + ' to ' + Pair(Box.xRight, Box.yTop);

    R.xLeft := Edge - TargetX;
    R.xRight := TargetW + TargetX - Edge;
    R.yTop := TargetH - Count * BandHeight;
    R.yBottom := R.yTop - StripeHeight;

    if Odd(Count) then
        Color := clr_Pink
    else
        Color := clr_Yellow;

    Status := Status + '   fill ' + Flag(WinFillRect(PS, R, Color));

    Log(Status + '   rel ' + Flag(WinReleasePS(PS)));
end;

procedure TProbe.Clipping(Reverse: Boolean);
var
    First, Last: PSurface;
    W: HWnd;
    I: Long;
    Order, Changes: String;
begin
    Changes := '';

    if Reverse then
    begin
        if WinQueryWindow(Panel^.HWindow, qw_Top) = RightBar^.HWindow then
        begin
            First := LeftBar;
            Last := RightBar;
        end
        else
        begin
            First := RightBar;
            Last := LeftBar;
        end;

        Changes := '   Bottom=' + Flag(Last^.SetZOrderBottom);
        Changes := Changes + '   Top=' + Flag(First^.SetZOrderTop);
    end;

    Panel^.RedrawAll;
    Panel^.Update;
    LeftBar^.Update;
    Target^.Update;
    Child^.Update;
    Marker^.Update;
    RightBar^.Update;
    ClipRow('Plain', NoHandle, NoFlags);
    ClipRow('All', NoHandle, psf_ClipSiblings);
    ClipRow('Top', hwnd_Top, psf_ClipSiblings);
    ClipRow('Bottom', hwnd_Bottom, psf_ClipSiblings);
    ClipRow('Up', Marker^.HWindow, psf_ClipUpwards);
    ClipRow('Down', Marker^.HWindow, psf_ClipDownwards);
    ClipRow('Child', NoHandle, psf_ClipChildren);
    ClipRow('Parent', NoHandle, psf_ParentClip);

    Order := 'Top to bottom';
    W := WinQueryWindow(Panel^.HWindow, qw_Top);

    for I := 1 to SiblingCount do
    begin
        if W = NoHandle then
            Break;

        Order := Order + '  ' + Num(W);
        W := WinQueryWindow(W, qw_Next);
    end;

    Log(Order + Changes);
    Log(
        'Left ' + Num(LeftBar^.HWindow) + '   target ' + Num(Target^.HWindow) +
            '   marker ' + Num(Marker^.HWindow) + '   right ' + Num(RightBar^.HWindow)
    );
    Log('Target child ' + Num(Child^.HWindow) + '   panel ' + Num(Panel^.HWindow));
end;

procedure TProbe.WMCommand(var Msg: TMessage);
begin
    case Msg.Param1Lo of
        IdCache:
            Cache;

        IdPrivate:
            PrivateSpace;

        IdClip:
            Clipping(False);

        IdReverse:
            Clipping(True);

        IdClear:
            Panel^.RedrawAll;

        IdClose:
            begin
                Application^.Quit(True);

                Exit;
            end;

        else
            inherited WMCommand(Msg);

            Exit;
    end;

    if (Msg.Param1Lo = IdClip) or (Msg.Param1Lo = IdReverse) then
        Heading^.Display(BandHeading)
    else
        Heading^.Display(StateHeading);

    Flush;
end;

procedure TProbe.WMPurpose(var Msg: TMessage);
begin
    if Msg.Param1Lo <> IdPurpose then
    begin
        DefWndProc(Msg);

        Exit;
    end;

    ShowMessage(HWindow, PurposeText, AppTitle);

    Msg.Result := Handled;
end;

procedure TProbe.SetupWindow;
var
    Button: PAction;
    I: Long;
    Purpose: PHelpButton;
begin
    Count := 0;
    Panel := New(
        PSurface,
        InitSurface(@Self, @Self, IdPanel, Edge, PanelY, PageWidth, PanelHeight, clr_DarkBlue)
    );
    LeftBar := New(
        PSurface,
        InitSurface(Panel, @Self, IdLeft, Edge, Edge, SideWidth, TargetH, clr_DarkGreen)
    );
    Target := New(
        PSurface,
        InitSurface(Panel, @Self, IdTarget, TargetX, Edge, TargetW, TargetH, clr_DarkCyan)
    );
    Child := New(
        PSurface,
        InitSurface(Target, @Self, IdChild, ChildX, Origin, ChildWidth, TargetH, clr_DarkPink)
    );
    Marker := New(
        PSurface,
        InitSurface(Panel, @Self, IdMarker, MarkerX, Edge, MarkerWidth, TargetH, clr_DarkGray)
    );
    RightBar := New(
        PSurface,
        InitSurface(
            Panel,
            @Self,
            IdRight,
            PageWidth - Edge - SideWidth,
            Edge,
            SideWidth,
            TargetH,
            clr_DarkRed
        )
    );

    New(Heading, Init(@Self, IdHeading, StateHeading, Edge, HeadingY, PageWidth, LineHeight, MaxCaption));

    for I := 1 to RowCount do
        Rows[I] := New(
            PLine,
            Init(
                @Self,
                IdRows + I - 1,
                nil,
                Edge,
                HeadingY - I * LineHeight,
                PageWidth,
                LineHeight,
                MaxCaption
            )
        );

    New(Button, InitAction(@Self, IdCache, '~Cache'));
    New(Button, InitAction(@Self, IdPrivate, '~Private'));
    New(Button, InitAction(@Self, IdClip, 'C~lip'));
    New(Button, InitAction(@Self, IdReverse, '~Reverse'));
    New(Button, InitAction(@Self, IdClear, 'Cl~ear'));
    New(Button, InitAction(@Self, IdClose, 'Close'));
    New(
        Purpose,
        Init(@Self, IdPurpose, '~Help', Edge + ActionCount * Step, Edge, ButtonWidth, ButtonHeight)
    );
    inherited SetupWindow;
    Log('Cache compares two simultaneous WinGetPS handles and a fresh paint.');
    Log('Private records GpiSavePS levels before, inside and after WM_PAINT.');
    Log('Clip draws eight bands. Reverse requests a swap of the outer siblings.');
    Log('Left green    target teal    child purple    marker gray    right red');
    Flush;
end;

procedure TProbe.Paint(PS: HPS; var Rect: RectL);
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
    Attr.W := ClientWidth + FrameSides * WinQuerySysValue(hwnd_Desktop, sv_CxDlgFrame);
    Attr.H := ClientHeight + FrameSides * WinQuerySysValue(hwnd_Desktop, sv_CyDlgFrame) +
        WinQuerySysValue(hwnd_Desktop, sv_CyTitleBar);
end;

procedure TProbeFrame.InitClientWindow;
begin
    ClientWnd := New(PProbe, Init(@Self, nil));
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
