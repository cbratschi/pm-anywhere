program PMRgn;
{$PMTYPE PM}

{ PM Regions 1.0. GP42 to GP44 use a fresh memory PS on each run.
  Device regions have open top and right edges. The world rectangles
  passed to the clipping and visibility calls include their borders. }

uses
    PMApp, Strings, OS2Def, OS2PMApi;

const
    AppTitle = 'PM Regions 1.0';
    IdSolid = 101;
    IdExclude = 102;
    IdOffset = 103;
    IdRepeat = 104;
    IdClose = 105;
    IdPlot = 110;
    IdHeading = 111;
    IdBox = 112;
    IdEdges = 113;
    IdAreas = 114;
    IdEmpty = 115;
    IdStage = 116;
    IdCalls = 117;
    IdBounds = 118;
    IdPoints = 119;
    IdRects = 120;
    IdDetached = 121;
    IdGuide = 122;
    IdScan = 123;
    IdLegend = 124;
    IdPurpose = 975; { Shared Help ID outside the test controls. }
    HelpHandled = 0; { WM_HELP returns no data. }
    PurposeText = 'Compare device regions and world clipping. Solid selects a rectangle. ' +
        'Exclude cuts a hole. Offset also moves the clip right and down. ' +
        'Each button starts with a fresh bitmap. Compare the numbers and the blue shape.';

    { Report layout and test bitmap in logical pels. }
    Origin = 0;
    Edge = 12;
    Gap = 6;
    Sides = 2;
    LineH = 18;
    ButtonW = 86;
    ButtonH = 26;
    Step = ButtonW + Gap;
    PictureW = 216;
    PictureH = 144;
    InnerW = 600;
    ClientW = InnerW + Sides * Edge;
    ReadoutX = Edge + PictureW + Edge;
    ReadoutW = ClientW - Edge - ReadoutX;
    GuideY = Edge + ButtonH + Gap;
    DetachedY = GuideY + LineH;
    PlotY = DetachedY + LineH + Gap;
    StageY = PlotY + PictureH - LineH;
    CallsY = StageY - LineH;
    ClipY = CallsY - LineH;
    RectanglesY = PlotY + LineH;
    PointsY = RectanglesY + LineH;
    SamplesY = PointsY + LineH;
    EmptyY = PlotY + PictureH + Gap;
    AreasY = EmptyY + LineH;
    EdgesY = AreasY + LineH;
    BoxY = EdgesY + LineH;
    HeadingY = BoxY + LineH;
    ClientH = HeadingY + LineH + Edge;
    CaptionLimit = 127; { One complete result plus a trailing NUL. }

    { Device rectangle edges. The hole fits strictly inside the outer box. }
    LeftX = 16;
    BottomY = 32;
    RightX = 144;
    TopY = 128;
    HoleL = 48;
    HoleB = 56;
    HoleR = 112;
    HoleT = 104;
    Pel = 1; { Reduce a half-open endpoint to its last included pel. }
    ShiftX = 48;
    ShiftY = -16;
    MiddleX = (HoleL + HoleR) div 2;
    ScanY = (HoleB + HoleT) div 2;
    Samples = 6;
    ScanX: array[1..Samples] of Long = (LeftX, HoleL, MiddleX, HoleR - Pel, HoleR, HoleR + ShiftX);
    Bands = 4; { Two different decompositions of the same ring. }
    SolidCount = 1; { A single rectangle supplies the initial clip. }
    EmptyCount = 0; { No rectangle array for an empty region. }
    Untouched = -1; { Marker in each output coordinate before a box query. }

    { A normal, associated presentation space and a 24-bit memory bitmap. }
    NoResource = 0;
    NoHandle = 0;
    FailedDC = -1; { DEV_ERROR from DevOpenDC. }
    NoInit = 0; { GpiCreateBitmap receives no initial pels. }
    ClearByte = 0;
    ColorPlanes = 1;
    ColorBits = 24;
    DeviceFields = 2; { DEVOPENSTRUC through pszDriverName. }
    DisplayDevice: DevOpenStruc = (
        pszLogAddress: nil;
        pszDriverName: 'DISPLAY';
        pDriv: nil;
        pszDataType: nil;
        pszComment: nil;
        pszQueueProcName: nil;
        pszQueueProcParams: nil;
        pszSpoolerParams: nil;
        pszNetworkParams: nil
    );

type
    TStrips = array[1..Bands] of RectL;

    TTrial = object
        DC: HDC;
        PS: HPS;
        Picture, Previous: HBitmap;
        Solid, Ring, Other, Empty, OldClip: HRgn;
        Selected, Clipped: Boolean;
        Stage, Failure, Bounds, Edges, Areas, EmptyBox: String;
        Calls, ClipBox, Points, Rectangles, Detached: String;

        function Prepare: Boolean;
        function MakeRegions: Boolean;
        function RegionBox(Region: HRgn): String;
        function InRing(X, Y: Long): String;
        function Rectangle(L, B, R, T: Long; World: Boolean): String;
        procedure QueryRegions;
        procedure QueryVisibility;
        function Run(Mode: Long): Boolean;
        procedure Measure(Mode: Long);
    end;

    PPlot = ^TPlot;
    TPlot = object(TWindow)
        Report: TTrial;

        constructor InitPlot(Owner: PWindowsObject);
        destructor Done; virtual;
        function GetClassName: PChar; virtual;
        procedure Paint(PS: HPS; var Rect: RectL); virtual;
        procedure Capture(Mode: Long);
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
        Plot: PPlot;
        Lines: array[IdHeading..IdGuide] of PLine;
        LastMode, Count: Long;

        procedure SetupWindow; virtual;
        procedure Paint(PS: HPS; var Rect: RectL); virtual;
        procedure ShowTrial(Mode: Long);
        procedure WMCommand(var Msg: TMessage); virtual wm_First + wm_Command;
        procedure WMPurpose(var Msg: TMessage); virtual wm_First + wm_Help;
    end;

    PViewFrame = ^TViewFrame;
    TViewFrame = object(TFrameWindow)
        constructor Init;
        procedure InitClientWindow; virtual;
    end;

    TRegionApp = object(TApplication)
        procedure InitMainWindow; virtual;
    end;

var
    App: TRegionApp;

function Num(Value: Long): String;
var
    Text: String;
begin
    Str(Value, Text);

    Num := Text;
end;

function Hex32(Value: ULong): String;
const
    Digits = 2 * SizeOf(ULong); { Two hex digits per byte. }

var
    Text: array[0..Digits] of Char;
begin
    Hex32 := StrPas(Long2Hex(LongInt(Value), Text));
end;

procedure Box(var R: RectL; X1, Y1, X2, Y2: Long);
begin
    R.xLeft := X1;
    R.yBottom := Y1;
    R.xRight := X2;
    R.yTop := Y2;
end;

function Extent(var R: RectL): String;
begin
    Extent := Num(R.xLeft) + ',' + Num(R.yBottom) + ' to ' + Num(R.xRight) + ',' + Num(R.yTop);
end;

function ValidRegion(Region: HRgn): Boolean;
begin
    ValidRegion := (Region <> NoHandle) and (Region <> hrgn_Error);
end;

function TTrial.Prepare: Boolean;
var
    Size: SizeL;
    Header: BitmapInfoHeader2;
    Info: BitmapInfo2;
    Unused: ULong; { Unused bitmap data pointer, aligned to a DWORD. }
    R: RectL;
begin
    Prepare := False;
    Stage := 'DevOpenDC';
    DC := DevOpenDC(HAnchor, od_Memory, '*', DeviceFields, @DisplayDevice, NoHandle);

    if (DC = NoHandle) or (Long(DC) = FailedDC) then
        Exit;

    Stage := 'GpiCreatePS';
    Size.cx := PictureW;
    Size.cy := PictureH;
    PS := GpiCreatePS(HAnchor, DC, Size, pu_Pels or gpif_Long or gpit_Normal or gpia_Assoc);

    if PS = NoHandle then
        Exit;

    Stage := 'GpiCreateBitmap';

    FillChar(Header, SizeOf(Header), ClearByte);

    Header.cbFix := SizeOf(Header);
    Header.cx := PictureW;
    Header.cy := PictureH;
    Header.cPlanes := ColorPlanes;
    Header.cBitCount := ColorBits;

    FillChar(Info, SizeOf(Info), ClearByte);

    Unused := ClearByte;
    Picture := GpiCreateBitmap(PS, Header, NoInit, Unused, Info);

    if (Picture = NoHandle) or (Picture = hbm_Error) then
        Exit;

    Stage := 'GpiSetBitmap';
    Previous := GpiSetBitmap(PS, Picture);
    Selected := Previous <> hbm_Error;

    if not Selected then
        Exit;

    Stage := 'White background';

    Box(R, Origin, Origin, PictureW, PictureH);

    Prepare := WinFillRect(PS, R, clr_White);
end;

function TTrial.MakeRegions: Boolean;
var
    Outer: RectL;
    Horizontal, Vertical: TStrips;
begin
    MakeRegions := False;
    Stage := 'GpiCreateRegion';

    Box(Outer, LeftX, BottomY, RightX, TopY);

    Solid := GpiCreateRegion(PS, SolidCount, @Outer);

    if not ValidRegion(Solid) then
        Exit;

    { In the first ring the top and bottom bands span the full width.
      In the second the left and right bands span the full height. }
    Box(Horizontal[1], LeftX, BottomY, RightX, HoleB);
    Box(Horizontal[2], LeftX, HoleB, HoleL, HoleT);
    Box(Horizontal[3], HoleR, HoleB, RightX, HoleT);
    Box(Horizontal[4], LeftX, HoleT, RightX, TopY);

    Ring := GpiCreateRegion(PS, Bands, @Horizontal[1]);

    if not ValidRegion(Ring) then
        Exit;

    Box(Vertical[1], LeftX, BottomY, HoleL, TopY);
    Box(Vertical[2], HoleL, BottomY, HoleR, HoleB);
    Box(Vertical[3], HoleL, HoleT, HoleR, TopY);
    Box(Vertical[4], HoleR, BottomY, RightX, TopY);

    Other := GpiCreateRegion(PS, Bands, @Vertical[1]);

    if not ValidRegion(Other) then
        Exit;

    Empty := GpiCreateRegion(PS, EmptyCount, nil);
    MakeRegions := ValidRegion(Empty);
end;

function TTrial.RegionBox(Region: HRgn): String;
var
    R: RectL;
    Code: Long;
begin
    Box(R, Untouched, Untouched, Untouched, Untouched);

    Code := GpiQueryRegionBox(PS, Region, R);
    RegionBox := Num(Code) + '   ' + Extent(R);
end;

function TTrial.InRing(X, Y: Long): String;
var
    P: PointL;
begin
    P.x := X;
    P.y := Y;
    InRing := Num(GpiPtInRegion(PS, Ring, P));
end;

function TTrial.Rectangle(L, B, R, T: Long; World: Boolean): String;
var
    Area: RectL;
begin
    Box(Area, L, B, R, T);

    if World then
        Rectangle := Num(GpiRectVisible(PS, Area))
    else
        Rectangle := Num(GpiRectInRegion(PS, Ring, Area));
end;

procedure TTrial.QueryRegions;
begin
    Bounds := 'Ring box ' + RegionBox(Ring) + '    Equal to strips ' +
        Num(GpiEqualRegion(PS, Ring, Other)) + '    Equal to solid ' + Num(GpiEqualRegion(PS, Ring, Solid));
    Edges := 'PtInRegion   Lower left ' + InRing(LeftX, BottomY) +
        '    Right ' + InRing(RightX, BottomY) + '    Top ' + InRing(LeftX, TopY) +
        '    Hole ' + InRing(HoleL, HoleB) + '    Above hole ' + InRing(HoleL, HoleT);
    Areas := 'RectInRegion   Left strip ' + Rectangle(LeftX, BottomY, HoleL, TopY, False) +
        '    Across hole edge ' + Rectangle(HoleL - Pel, HoleB, HoleL + Pel, HoleT, False) +
        '    Hole ' + Rectangle(HoleL, HoleB, HoleR, HoleT, False);
    EmptyBox := 'Empty box ' + RegionBox(Empty);
    EmptyBox := EmptyBox + '    PM error ' + Hex32(WinGetLastError(HAnchor));
end;

procedure TTrial.QueryVisibility;
var
    R: RectL;
    Code, I: Long;
    P: PointL;
begin
    Box(R, Untouched, Untouched, Untouched, Untouched);

    Code := GpiQueryClipBox(PS, R);
    ClipBox := 'Clip box ' + Num(Code) + '   ' + Extent(R);
    Points := 'PtVisible';

    for I := 1 to Samples do
    begin
        P.x := ScanX[I];
        P.y := ScanY;
        Points := Points + '    ' + Num(GpiPtVisible(PS, P));
    end;

    Rectangles := 'RectVisible   Hole ' + Rectangle(HoleL, HoleB, HoleR - Pel, HoleT - Pel, True) +
        '    Edge ' + Rectangle(HoleL - Pel, HoleB, HoleL, HoleT - Pel, True) +
        '    Right ' + Rectangle(HoleR, HoleB, RightX - Pel, HoleT - Pel, True);
end;

function TTrial.Run(Mode: Long): Boolean;
var
    Delta: PointL;
    R: RectL;
    Code: Long;
    Released: HRgn;
begin
    Run := False;

    if not Prepare then
        Exit;

    if not MakeRegions then
        Exit;

    QueryRegions;

    Stage := 'GpiSetClipRegion';
    Code := GpiSetClipRegion(PS, Solid, OldClip);

    if Code = rgn_Error then
        Exit;

    Clipped := True;
    Calls := 'Set clip ' + Num(Code);

    if Mode in [IdExclude, IdOffset] then
    begin
        Stage := 'GpiExcludeClipRectangle';

        Box(R, HoleL, HoleB, HoleR - Pel, HoleT - Pel);

        Code := GpiExcludeClipRectangle(PS, R);

        if Code = rgn_Error then
            Exit;

        Calls := Calls + '    Exclude ' + Num(Code);
    end;

    if Mode = IdOffset then
    begin
        Stage := 'GpiOffsetClipRegion';
        Delta.x := ShiftX;
        Delta.y := ShiftY;
        Code := GpiOffsetClipRegion(PS, Delta);

        if Code = rgn_Error then
            Exit;

        Calls := Calls + '    Offset ' + Num(Code);
    end;

    QueryVisibility;

    Stage := 'Clipped fill';

    Box(R, Origin, Origin, PictureW, PictureH);

    if not WinFillRect(PS, R, clr_DarkBlue) then
        Exit;

    { Ask region questions only after releasing the selected clip. }
    Stage := 'Restore clip';

    if GpiSetClipRegion(PS, OldClip, Released) = rgn_Error then
        Exit;

    Clipped := False;
    Solid := Released;
    Detached := 'GP44   Released box ' + RegionBox(Released) +
        '    Equal to ring ' + Num(GpiEqualRegion(PS, Released, Ring));
    Detached := Detached + '    PM error ' + Hex32(WinGetLastError(HAnchor));
    Run := True;
end;

procedure TTrial.Measure(Mode: Long);
var
    OK: Boolean;
    Error: ULong;
    Released: HRgn;
begin
    { TTrial owns only plain fields and short strings. The previous image
      is deleted by TPlot before beginning another independent trial. }
    FillChar(Self, SizeOf(Self), ClearByte);
    WinGetLastError(HAnchor);

    OK := Run(Mode);
    Error := WinGetLastError(HAnchor);

    if Clipped then
        if GpiSetClipRegion(PS, OldClip, Released) <> rgn_Error then
        begin
            Solid := Released;
            Clipped := False;
        end;

    if not Clipped and ValidRegion(Solid) then
        GpiDestroyRegion(PS, Solid);

    if ValidRegion(Ring) then
        GpiDestroyRegion(PS, Ring);

    if ValidRegion(Other) then
        GpiDestroyRegion(PS, Other);

    if ValidRegion(Empty) then
        GpiDestroyRegion(PS, Empty);

    if Selected then
        if GpiSetBitmap(PS, Previous) = hbm_Error then
        begin
            Stage := 'Deselect bitmap';
            Error := WinGetLastError(HAnchor);
            OK := False;
        end;

    if PS <> NoHandle then
    begin
        GpiAssociate(PS, NoHandle);
        GpiDestroyPS(PS);
    end;

    if (DC <> NoHandle) and (Long(DC) <> FailedDC) then
        DevCloseDC(DC);

    if not OK then
    begin
        if (Picture <> NoHandle) and (Picture <> hbm_Error) then
            GpiDeleteBitmap(Picture);

        Picture := NoHandle;
        Failure := Stage + ' failed    PM error ' + Hex32(Error);
    end;
end;

constructor TPlot.InitPlot(Owner: PWindowsObject);
begin
    inherited Init(Owner, nil);

    Report.Picture := NoHandle;
    Attr.ID := IdPlot;
    Attr.X := Edge;
    Attr.Y := PlotY;
    Attr.W := PictureW;
    Attr.H := PictureH;
end;

destructor TPlot.Done;
begin
    if Report.Picture <> NoHandle then
        GpiDeleteBitmap(Report.Picture);

    inherited Done;
end;

function TPlot.GetClassName: PChar;
begin
    GetClassName := 'PM Regions bitmap';
end;

procedure TPlot.Paint(PS: HPS; var Rect: RectL);
var
    Position: PointL;
begin
    Position.x := Origin;
    Position.y := Origin;

    if Report.Picture <> NoHandle then
        if WinDrawBitmap(PS, Report.Picture, nil, @Position, clr_Black, clr_White, dbm_Normal) then
            Exit;

    WinFillRect(PS, Rect, sysclr_DialogBackground);
end;

procedure TPlot.Capture(Mode: Long);
begin
    if Report.Picture <> NoHandle then
        GpiDeleteBitmap(Report.Picture);

    Report.Measure(Mode);
    Redraw;
end;

constructor TAction.InitAction(Owner: PWindowsObject; Id: Long; Caption: PChar);
begin
    inherited Init(Owner, Id, Caption, Edge + (Id - IdSolid) * Step, Edge, ButtonW, ButtonH, False);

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

procedure TView.ShowTrial(Mode: Long);
var
    Name: String;
begin
    LastMode := Mode;

    Inc(Count);
    Plot^.Capture(Mode);

    case Mode of
        IdSolid:
            Name := 'Solid';

        IdExclude:
            Name := 'Exclude';

        IdOffset:
            Name := 'Offset';
    end;

    with Plot^.Report do
    begin
        Lines[IdBox]^.Display(Bounds);
        Lines[IdEdges]^.Display(Edges);
        Lines[IdAreas]^.Display(Areas);
        Lines[IdEmpty]^.Display(EmptyBox);
        Lines[IdStage]^.Display('GP43   ' + Name + '    Run ' + Num(Count));
        Lines[IdCalls]^.Display(Calls);
        Lines[IdBounds]^.Display(ClipBox);
        Lines[IdPoints]^.Display(Points);
        Lines[IdRects]^.Display(Rectangles);
        Lines[IdDetached]^.Display(Detached);

        if Failure <> '' then
            Lines[IdGuide]^.Display(Failure)
        else
            Lines[IdGuide]^.Display(
                'World cut includes 48,56 to 111,103. Offset moves the clip by +48,-16.'
            );
    end;
end;

procedure TView.WMCommand(var Msg: TMessage);
begin
    case Msg.Param1Lo of
        IdSolid..IdOffset:
            ShowTrial(Msg.Param1Lo);

        IdRepeat:
            ShowTrial(LastMode);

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
    Captions: array[IdSolid..IdClose] of PChar = ('~Solid', '~Exclude', '~Offset', '~Repeat', '~Close');
    InitialCount = 0; { The first automatic measurement is run one. }

var
    I: Long;
    Action: PAction;
    Purpose: PPurpose;
    LabelLine: PLine;

    procedure Line(Id, Y: Long);
    begin
        Lines[Id] := New(PLine, Init(@Self, Id, nil, Edge, Y, InnerW, LineH, CaptionLimit));
    end;

    procedure Reading(Id, Y: Long);
    begin
        Lines[Id] := New(PLine, Init(@Self, Id, nil, ReadoutX, Y, ReadoutW, LineH, CaptionLimit));
    end;

begin
    Plot := New(PPlot, InitPlot(@Self));

    Line(IdHeading, HeadingY);
    Line(IdBox, BoxY);
    Line(IdEdges, EdgesY);
    Line(IdAreas, AreasY);
    Line(IdEmpty, EmptyY);
    Reading(IdStage, StageY);
    Reading(IdCalls, CallsY);
    Reading(IdBounds, ClipY);
    New(
        LabelLine,
        Init(
            @Self,
            IdScan,
            'At y=80    x = 16, 48, 80, 111, 112, 160',
            ReadoutX,
            SamplesY,
            ReadoutW,
            LineH,
            CaptionLimit
        )
    );
    Reading(IdPoints, PointsY);
    Reading(IdRects, RectanglesY);
    New(
        LabelLine,
        Init(
            @Self,
            IdLegend,
            'Point 1 out, 2 in    Rect 1 out, 2 partial, 3 in',
            ReadoutX,
            PlotY,
            ReadoutW,
            LineH,
            CaptionLimit
        )
    );
    Line(IdDetached, DetachedY);
    Line(IdGuide, GuideY);

    for I := IdSolid to IdClose do
        New(Action, InitAction(@Self, I, Captions[I]));

    New(Purpose, InitPurpose(@Self));

    inherited SetupWindow;
    Lines[IdHeading]^.Display('GP42   Device ring   Outer 16,32 to 144,128    Hole 48,56 to 112,104');

    Count := InitialCount;

    ShowTrial(IdSolid);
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

procedure TRegionApp.InitMainWindow;
begin
    MainWindow := New(PViewFrame, Init);
end;

begin
    App.Init(AppTitle);
    App.Run;
    App.Done;
end.
