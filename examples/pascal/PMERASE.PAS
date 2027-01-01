program PMErase;
{$PMTYPE PM}

{ PM Erase 1.0. GP13 compares the same striped panels on a bitmap,
  an ordinary window PS and the PS supplied by PMApp during WM_PAINT.
  Exposing the window leaves the measured results and run count alone. }

uses
    PMApp, Strings, OS2Def, OS2PMApi;

const
    AppTitle = 'PM Erase 1.0';
    IdErase = 101;
    IdRGB = 102;
    IdReplay = 103;
    IdWindow = 104;
    IdPaint = 105;
    IdRepeat = 106;
    IdReset = 107;
    IdClose = 108;
    IdHeading = 111;
    IdBefore = 112;
    IdAfter = 113;
    IdPlate = 114;
    IdControls = 115;
    IdBounds = 116;
    IdGuide = 117;
    IdState = 118;
    IdChild = 119;
    IdCells = 120; { Two labels for each sample in each panel. }
    IdFinalBounds = 136; { First free ID after eight pairs. }
    IdPurpose = 975; { Shared Help ID outside the trial controls. }
    HelpHandled = 0; { WM_HELP returns no data. }
    PurposeText = 'Compare a clipped erase on a bitmap and a window. Erase turns ' +
        'display off. RGB changes the table. Replay adds a green box. Window ' +
        'and Paint protect a child. Read the middle row from left to right. ' +
        'Repeat runs the same test again.';

    { Client geometry in logical PM pels. Each half has the same four samples. }
    Origin = 0;
    Edge = 12;
    Gap = 6;
    LineH = 19;
    ButtonW = 57;
    ButtonH = 27;
    Step = ButtonW + Gap;
    Sides = 2;
    Columns = 4;
    CellW = 69;
    PanelW = Columns * CellW;
    PanelGap = 16;
    PanelStep = PanelW + PanelGap;
    InnerW = PanelStep + PanelW;
    Bands = 5;
    BandH = 26;
    PlateH = Bands * BandH;
    GuideY = Edge + ButtonH + Sides * Gap;
    StateY = GuideY + LineH;
    FinalBoundsY = StateY + LineH;
    BoundsY = FinalBoundsY + LineH;
    ControlsY = BoundsY + LineH;
    ValuesY = ControlsY + LineH + Gap;
    NamesY = ValuesY + LineH;
    PlateY = NamesY + LineH + Gap;
    CaptionsY = PlateY + PlateH + Gap;
    HeadingY = CaptionsY + LineH + Gap;
    ClientW = InnerW + Sides * Edge;
    ClientH = HeadingY + LineH + Edge;
    CaptionLimit = 127; { Maximum characters in a readout, excluding the NUL. }

    { Four disjoint device rectangles enclose an untouched center. }
    Rim = 18;
    Strip = 28;
    Parts = 4;
    Middle = PlateH div Sides;
    RingX = Rim + Strip div Sides;
    BoxX = PanelW - RingX;
    PenX = 9; { A known position outside the erase region. }
    PenY = 11;
    ChildW = 48;
    ChildX = PanelStep + (PanelW - ChildW) div Sides;
    ChildY = PlateH - Rim - (Strip + LineH) div Sides;
    HalfBox = 9; { Half-width of the retained green square. }
    SampleX: array[1..Columns] of Long = (Rim div Sides, RingX, PanelW div Sides, BoxX);
    BandColor: array[1..Bands] of Long = (clr_DarkBlue, clr_Cyan, clr_Red, clr_Cyan, clr_DarkBlue);

    { Normal GPI presentation space on a private true-color memory bitmap. }
    NoHandle = 0;
    NoResource = 0;
    FailedDC = -1; { DEV_ERROR from DevOpenDC. }
    NoInit = 0; { Supply no initial bitmap data. }
    EmptyByte = 0;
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
    NoColors = 0; { Direct RGB needs no initial color entries. }
    RGBYellow = $FFFF00; { Deliberately different from the RGB reset color. }
    Marker = 1; { Sole retained segment on this PS. }
    SquareCorner = 0; { No rounding in GpiBox. }
    FirstRun = 0; { Reset displays unmodified stripes. }

type
    TValues = array[1..Columns] of Long;
    TRegion = array[1..Parts] of RectL;

    { Only bitmap trials own the DC and PS. A window PS is borrowed. }
    TTrial = object
        DC: HDC;
        PS: HPS;
        Picture, Previous: HBitmap;
        Clip, OldClip: HRgn;
        Selected, Clipped, Valid: Boolean;
        Left, Right: TValues;
        Stage, ResultText, Controls, Bounds, FinalBounds, State: String;

        function Prepare: Boolean;
        function Stripes: Boolean;
        function MakeClip: Boolean;
        function RecordBox: Boolean;
        function Run(Mode: Long): Boolean;
        function Sample(Offset: Long): TValues;
        function Boundary: String;
        function Attributes(Mode: Long): String;
        function CheckChild: String;
        procedure Measure(Mode: Long; WindowPS: HPS);
    end;

    PGuard = ^TGuard;
    TGuard = object(TStatic)
        constructor InitGuard(Owner: PWindowsObject);
    end;

    PPlate = ^TPlate;
    TPlate = object(TWindow)
        Report: TTrial;
        Child: PGuard;
        Current: Long;
        CapturePaint: Boolean;

        constructor InitPlate(Owner: PWindowsObject);
        destructor Done; virtual;
        function GetClassName: PChar; virtual;
        procedure Paint(PS: HPS; var Rect: RectL); virtual;
        procedure SetupWindow; virtual;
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
        Plate: PPlate;
        Heading, Controls, Bounds, FinalBounds, State, Guide: PLine;
        Readings: array[1..Sides, 1..Columns] of PLine;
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

    TEraseApp = object(TApplication)
        procedure InitMainWindow; virtual;
    end;

var
    App: TEraseApp;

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

function Pel(Value, Mode: Long): String;
const
    Triplet = 6; { RRGGBB. Preserve negative error values in decimal. }
    Start = 2 * SizeOf(ULong) - Triplet + 1;
begin
    if (Mode = IdRGB) and (Value >= 0) then
        Pel := Copy(Hex32(Value), Start, Triplet)
    else
        Pel := Num(Value);
end;

procedure Box(var R: RectL; X1, Y1, X2, Y2: Long);
begin
    R.xLeft := X1;
    R.yBottom := Y1;
    R.xRight := X2;
    R.yTop := Y2;
end;

function TTrial.Prepare: Boolean;
var
    Size: SizeL;
    Header: BitmapInfoHeader2;
    Info: BitmapInfo2;
    Unused: ULong; { Keep the unused initial-data address DWORD aligned. }
begin
    Prepare := False;
    Stage := 'DevOpenDC';
    DC := DevOpenDC(HAnchor, od_Memory, '*', DeviceFields, @DisplayDevice, NoHandle);

    if (DC = NoHandle) or (Long(DC) = FailedDC) then
        Exit;

    Stage := 'GpiCreatePS';
    Size.cx := InnerW;
    Size.cy := PlateH;
    PS := GpiCreatePS(HAnchor, DC, Size, pu_Pels or gpif_Long or gpit_Normal or gpia_Assoc);

    if PS = NoHandle then
        Exit;

    Stage := 'GpiCreateBitmap';

    FillChar(Header, SizeOf(Header), EmptyByte);

    Header.cbFix := SizeOf(Header);
    Header.cx := InnerW;
    Header.cy := PlateH;
    Header.cPlanes := ColorPlanes;
    Header.cBitCount := ColorBits;

    FillChar(Info, SizeOf(Info), EmptyByte);

    Unused := EmptyByte;
    Picture := GpiCreateBitmap(PS, Header, NoInit, Unused, Info);

    if (Picture = NoHandle) or (Picture = hbm_Error) then
        Exit;

    Stage := 'GpiSetBitmap';
    Previous := GpiSetBitmap(PS, Picture);
    Selected := Previous <> hbm_Error;
    Prepare := Selected;
end;

function TTrial.Stripes: Boolean;
var
    R: RectL;
    I, X, Y: Long;
begin
    Stripes := False;
    Stage := 'WinFillRect';

    Box(R, PanelW, Origin, PanelStep, PlateH);

    if not WinFillRect(PS, R, sysclr_DialogBackground) then
        Exit;

    X := Origin;

    repeat
        for I := 1 to Bands do
        begin
            Y := (I - 1) * BandH;

            Box(R, X, Y, X + PanelW, Y + BandH);

            if not WinFillRect(PS, R, BandColor[I]) then
                Exit;
        end;

        Inc(X, PanelStep);
    until X >= InnerW;

    Stripes := True;
end;

function TTrial.MakeClip: Boolean;
var
    Rings: TRegion;
    L, R, B, T: Long;
begin
    MakeClip := False;
    L := PanelStep + Rim;
    R := InnerW - Rim;
    B := Rim;
    T := PlateH - Rim;

    Box(Rings[1], L, B, R, B + Strip);
    Box(Rings[2], L, B + Strip, L + Strip, T - Strip);
    Box(Rings[3], R - Strip, B + Strip, R, T - Strip);
    Box(Rings[4], L, T - Strip, R, T);

    Stage := 'GpiCreateRegion';
    Clip := GpiCreateRegion(PS, Parts, @Rings[1]);

    if (Clip = NoHandle) or (Clip = hrgn_Error) then
        Exit;

    Stage := 'GpiSetClipRegion';
    Clipped := GpiSetClipRegion(PS, Clip, OldClip) <> rgn_Error;
    MakeClip := Clipped;
end;

function TTrial.RecordBox: Boolean;
var
    Point: PointL;
    Drawn, Closed: Bool;
begin
    RecordBox := False;
    Stage := 'GpiSetDrawingMode';

    if not GpiSetDrawingMode(PS, dm_Retain) then
        Exit;

    Stage := 'GpiOpenSegment';

    if not GpiOpenSegment(PS, Marker) then
        Exit;

    Point.x := PanelStep + BoxX - HalfBox;
    Point.y := Middle - HalfBox;
    Stage := 'Retained GpiBox';
    Drawn := GpiSetColor(PS, clr_Green) and GpiMove(PS, Point);
    Point.x := PanelStep + BoxX + HalfBox - 1;
    Point.y := Middle + HalfBox - 1;

    if Drawn then
        Drawn := GpiBox(PS, dro_Fill, Point, SquareCorner, SquareCorner) <> Long(gpi_Error);

    Closed := GpiCloseSegment(PS);

    if not (Drawn and Closed) then
        Exit;

    Stage := 'GpiSetDrawingMode';
    RecordBox := GpiSetDrawingMode(PS, dm_Draw);
end;

function TTrial.Sample(Offset: Long): TValues;
var
    Values: TValues;
    Point: PointL;
    I: Long;
begin
    Point.y := Middle;

    for I := 1 to Columns do
    begin
        Point.x := Offset + SampleX[I];
        Values[I] := GpiQueryPel(PS, Point);
    end;

    Sample := Values;
end;

function TTrial.Boundary: String;
var
    R: RectL;
begin
    if GpiQueryBoundaryData(PS, R) then
        Boundary := '(' + Num(R.xLeft) + ',' + Num(R.yBottom) +
            ') to (' + Num(R.xRight) + ',' + Num(R.yTop) +
            ')'
    else
        Boundary := 'unavailable';
end;

function TTrial.Attributes(Mode: Long): String;
var
    Pen: PointL;
    Text: String;
begin
    if GpiQueryCurrentPosition(PS, Pen) then
        Text := '(' + Num(Pen.x) + ',' + Num(Pen.y) + ')'
    else
        Text := 'unknown';

    Attributes := Text + '   Back ' + Pel(GpiQueryBackColor(PS), Mode) +
        '   Mix ' + Num(GpiQueryBackMix(PS));
end;

{ Query the parent at the child center, after removing the application clip.
  The system visible region still applies to this call. }
function TTrial.CheckChild: String;
var
    Point: PointL;
    Value: Long;
    Error: ULong;
begin
    Point.x := ChildX + ChildW div Sides;
    Point.y := ChildY + LineH div Sides;

    WinGetLastError(HAnchor);

    Value := GpiQueryPel(PS, Point);
    Error := WinGetLastError(HAnchor);
    CheckChild := '    Child ' + Num(Value) + ' / ' + Hex32(Error);
end;

function TTrial.Run(Mode: Long): Boolean;
var
    Back, Display, Erase: Long;
    Displaced: HRgn;
    ResultCode: Bool;
    Error: ULong;
    Pen: PointL;
    CallName, Prior, PriorState: String;
begin
    Run := False;

    if Mode in [IdWindow, IdPaint] then
    begin
        Stage := 'Window PS';

        if PS = NoHandle then
            Exit;
    end
    else if not Prepare then
        Exit;

    if not Stripes then
        Exit;

    Back := clr_Yellow;
    Display := dctl_Off;
    Erase := dctl_Off;

    case Mode of
        IdWindow:
            CallName := 'WinGetPS   GpiErase';

        IdPaint:
            CallName := 'WinBeginPaint   GpiErase';

        else
            CallName := 'GpiErase';
    end;

    if Mode = IdRGB then
    begin
        Stage := 'GpiCreateLogColorTable';

        if not GpiCreateLogColorTable(PS, lcol_Reset, lcolf_RGB, clr_Background, NoColors, nil) then
            Exit;

        Back := RGBYellow;
        CallName := 'GpiErase RGB';
    end;

    Left := Sample(Origin);

    if Mode = IdReset then
    begin
        Right := Sample(PanelStep);
        ResultText := 'Reset    Both panels show the original stripes.';
        Controls := 'GpiQueryPel reads four points along the red stripe in each panel.';
        Bounds := 'Edge and Island are outside the clip. Ring and Box are inside it.';
        FinalBounds := 'Compare the bounds before and after each call.';
        State := 'Window and Paint also measure the visible area around a child control.';
        Run := True;

        Exit;
    end;

    if Mode = IdReplay then
    begin
        if not RecordBox then
            Exit;

        Display := dctl_On;
        Erase := dctl_On;
        CallName := 'GpiDrawSegment';
    end;

    if not MakeClip then
        Exit;

    Stage := 'GpiSetBackColor';

    if not GpiSetBackColor(PS, Back) then
        Exit;

    Stage := 'GpiSetBackMix';

    if not GpiSetBackMix(PS, bm_Xor) then
        Exit;

    Stage := 'GpiSetCurrentPosition';
    Pen.x := PenX;
    Pen.y := PenY;

    if not GpiSetCurrentPosition(PS, Pen) then
        Exit;

    Stage := 'GpiSetDrawControl';

    { Retained commands apply to normal presentation spaces only. }
    if not (Mode in [IdWindow, IdPaint]) then
        if not GpiSetDrawControl(PS, dctl_Erase, Erase) then
            Exit;

    if not GpiSetDrawControl(PS, dctl_Display, Display) then
        Exit;

    if not GpiSetDrawControl(PS, dctl_Boundary, dctl_On) then
        Exit;

    Stage := 'GpiResetBoundaryData';

    if not GpiResetBoundaryData(PS) then
        Exit;

    Prior := Boundary;
    PriorState := Attributes(Mode);

    { Read the error immediately. No formatting or other PM calls intervene. }
    WinGetLastError(HAnchor);

    if Mode = IdReplay then
        ResultCode := GpiDrawSegment(PS, Marker)
    else
        ResultCode := GpiErase(PS);

    Error := WinGetLastError(HAnchor);
    ResultText := CallName + '    Result ' + Num(Ord(ResultCode)) + '    PM error ' + Hex32(Error);

    { Keep both signed LONG extremes readable on a 640-pel desktop. }
    Bounds := 'Bounds before    ' + Prior;
    FinalBounds := 'Bounds after       ' + Boundary;
    State := 'Pen   ' + PriorState + '    then   ' + Attributes(Mode);
    Controls := 'DCTL_DISPLAY ' + Num(GpiQueryDrawControl(PS, dctl_Display)) +
        '    DCTL_ERASE ' + Num(GpiQueryDrawControl(PS, dctl_Erase)) +
        '    DCTL_BOUNDARY ' + Num(GpiQueryDrawControl(PS, dctl_Boundary));

    { Remove the test clip before querying untouched parts of the bitmap. }
    Stage := 'Restore clip';

    if GpiSetClipRegion(PS, OldClip, Displaced) = rgn_Error then
        Exit;

    Clipped := False;
    Stage := 'Restore display';

    if not GpiSetDrawControl(PS, dctl_Display, dctl_On) then
        Exit;

    Right := Sample(PanelStep);

    if Mode in [IdWindow, IdPaint] then
        Controls := Controls + CheckChild;

    Run := True;
end;

procedure TTrial.Measure(Mode: Long; WindowPS: HPS);
var
    OK: Boolean;
    Error: ULong;
begin
    { This value object contains no virtual fields or managed strings. }
    FillChar(Self, SizeOf(Self), EmptyByte);

    PS := WindowPS;

    WinGetLastError(HAnchor);

    OK := Run(Mode);
    Error := WinGetLastError(HAnchor);

    if (Clip <> NoHandle) and (Clip <> hrgn_Error) and not Clipped then
        GpiDestroyRegion(PS, Clip);

    if Selected then
    begin
        if GpiSetBitmap(PS, Previous) = hbm_Error then
        begin
            Stage := 'Deselect bitmap';
            Error := WinGetLastError(HAnchor);
            OK := False;
        end;
    end;

    if (DC <> NoHandle) and (PS <> NoHandle) then
    begin
        GpiAssociate(PS, NoHandle);
        GpiDestroyPS(PS);
    end;

    if (DC <> NoHandle) and (Long(DC) <> FailedDC) then
        DevCloseDC(DC);

    Valid := OK;

    if not OK then
    begin
        if (Picture <> NoHandle) and (Picture <> hbm_Error) then
            GpiDeleteBitmap(Picture);

        Picture := NoHandle;
        ResultText := Stage + ' failed    PM error ' + Hex32(Error);
        Controls := 'The trial could not complete. Save the reported error before repeating.';
        Bounds := '';
        FinalBounds := '';
        State := '';
    end;
end;

constructor TGuard.InitGuard(Owner: PWindowsObject);
begin
    inherited Init(Owner, IdChild, 'Child', ChildX, ChildY, ChildW, LineH, CaptionLimit);

    Attr.Style := (Attr.Style and not (ws_Visible or dt_Bottom)) or dt_Center or dt_VCenter;
end;

constructor TPlate.InitPlate(Owner: PWindowsObject);
begin
    inherited Init(Owner, nil);

    Report.Picture := NoHandle;
    CapturePaint := False;
    Current := IdReset;
    Attr.Style := Attr.Style or ws_ClipChildren;
    Attr.ID := IdPlate;
    Attr.X := Edge;
    Attr.Y := PlateY;
    Attr.W := InnerW;
    Attr.H := PlateH;
end;

destructor TPlate.Done;
begin
    if Report.Picture <> NoHandle then
        GpiDeleteBitmap(Report.Picture);

    inherited Done;
end;

function TPlate.GetClassName: PChar;
begin
    GetClassName := 'PM Erase comparison';
end;

procedure TPlate.SetupWindow;
begin
    Child := New(PGuard, InitGuard(@Self));

    inherited SetupWindow;
end;

procedure TPlate.Paint(PS: HPS; var Rect: RectL);
var
    Position: PointL;
    Refresh: TTrial;
begin
    if Current in [IdWindow, IdPaint] then
    begin
        { PMApp brackets this method with WinBeginPaint and WinEndPaint.
          Later exposure can cover a smaller region. Keep the full reading. }
        if CapturePaint then
        begin
            CapturePaint := False;

            Report.Measure(IdPaint, PS);
        end
        else
            Refresh.Measure(Current, PS);

        Exit;
    end;

    Position.x := Origin;
    Position.y := Origin;

    if Report.Picture <> NoHandle then
        if WinDrawBitmap(PS, Report.Picture, nil, @Position, clr_Black, clr_White, dbm_Normal) then
            Exit;

    WinFillRect(PS, Rect, sysclr_DialogBackground);
end;

procedure TPlate.Capture(Mode: Long);
var
    Space: HPS;
begin
    if Report.Picture <> NoHandle then
        GpiDeleteBitmap(Report.Picture);

    Report.Picture := NoHandle;
    Current := Mode;

    if Mode in [IdWindow, IdPaint] then
    begin
        Child^.Show(swp_Show);

        if Mode = IdWindow then
        begin
            { TWindow has no ordinary GetPS wrapper. }
            Space := WinGetPS(HWindow);

            Report.Measure(IdWindow, Space);

            if Space <> NoHandle then
                WinReleasePS(Space);
        end
        else
        begin
            CapturePaint := True;

            Redraw;
            Update;

            if CapturePaint then
            begin
                CapturePaint := False;

                Report.Measure(IdPaint, NoHandle);
            end;
        end;
    end
    else
    begin
        Child^.Hide;
        Report.Measure(Mode, NoHandle);
        Redraw;
    end;
end;

constructor TAction.InitAction(Owner: PWindowsObject; Id: Long; Caption: PChar);
begin
    inherited Init(Owner, Id, Caption, Edge + (Id - IdErase) * Step, Edge, ButtonW, ButtonH, False);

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
    I: Long;
    Prompt: String;
begin
    if Mode = IdReset then
    begin
        Count := FirstRun;
        LastMode := IdErase;
    end
    else
    begin
        LastMode := Mode;

        Inc(Count);
    end;

    Plate^.Capture(Mode);
    Heading^.Display('GP13    Run ' + Num(Count) + '    ' + Plate^.Report.ResultText);
    Controls^.Display(Plate^.Report.Controls);
    Bounds^.Display(Plate^.Report.Bounds);
    FinalBounds^.Display(Plate^.Report.FinalBounds);
    State^.Display(Plate^.Report.State);

    for I := 1 to Columns do
    begin
        if not Plate^.Report.Valid then
        begin
            Readings[1, I]^.Display('-');
            Readings[2, I]^.Display('-');
        end
        else
        begin
            Readings[1, I]^.Display(Pel(Plate^.Report.Left[I], Mode));
            Readings[2, I]^.Display(Pel(Plate^.Report.Right[I], Mode));
        end;
    end;

    case Mode of
        IdErase:
            Prompt := 'Compare the ring with the window color. The back color is yellow.';

        IdRGB:
            Prompt := 'RGB values are in hex. Compare the ring and the untouched red island.';

        IdReplay:
            Prompt := 'Look for a green square on the right side of the erased ring.';

        IdWindow:
            Prompt := 'WinGetPS draws around Child. Compare the result with Paint.';

        IdPaint:
            Prompt := 'WinBeginPaint draws around Child. Cover and expose the window again.';

        else
            Prompt := 'Choose Erase to start. Repeat runs the same trial. Reset clears the count.';
    end;

    Guide^.Display(Prompt);
end;

procedure TView.WMCommand(var Msg: TMessage);
begin
    case Msg.Param1Lo of
        IdErase..IdPaint, IdReset:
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
    Captions: array[IdErase..IdClose] of PChar = (
        '~Erase',
        'RG~B',
        'Re~play',
        '~Window',
        'P~aint',
        '~Repeat',
        'Re~set',
        'C~lose'
    );
    Labels: array[1..Columns] of PChar = ('Edge', 'Ring', 'Island', 'Box');

var
    Action: PAction;
    Purpose: PPurpose;
    LabelLine: PLine;
    Side, I, Id, X: Long;
begin
    Heading := New(PLine, Init(@Self, IdHeading, nil, Edge, HeadingY, InnerW, LineH, CaptionLimit));

    New(LabelLine, Init(@Self, IdBefore, 'Before', Edge, CaptionsY, PanelW, LineH, CaptionLimit));
    New(LabelLine, Init(@Self, IdAfter, 'After', Edge + PanelStep, CaptionsY, PanelW, LineH, CaptionLimit));

    Plate := New(PPlate, InitPlate(@Self));

    Id := IdCells;

    for Side := 1 to Sides do
    begin
        X := Edge + (Side - 1) * PanelStep;

        for I := 1 to Columns do
        begin
            New(LabelLine, Init(@Self, Id, Labels[I], X, NamesY, CellW, LineH, CaptionLimit));
            Inc(Id);

            Readings[Side, I] := New(PLine, Init(@Self, Id, nil, X, ValuesY, CellW, LineH, CaptionLimit));

            Inc(Id);
            Inc(X, CellW);
        end;
    end;

    Controls := New(PLine, Init(@Self, IdControls, nil, Edge, ControlsY, InnerW, LineH, CaptionLimit));
    Bounds := New(PLine, Init(@Self, IdBounds, nil, Edge, BoundsY, InnerW, LineH, CaptionLimit));
    FinalBounds := New(
        PLine,
        Init(@Self, IdFinalBounds, nil, Edge, FinalBoundsY, InnerW, LineH, CaptionLimit)
    );
    State := New(PLine, Init(@Self, IdState, nil, Edge, StateY, InnerW, LineH, CaptionLimit));
    Guide := New(PLine, Init(@Self, IdGuide, nil, Edge, GuideY, InnerW, LineH, CaptionLimit));

    for I := IdErase to IdClose do
        New(Action, InitAction(@Self, I, Captions[I]));

    New(Purpose, InitPurpose(@Self));

    inherited SetupWindow;
    ShowTrial(IdReset);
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

procedure TEraseApp.InitMainWindow;
begin
    MainWindow := New(PViewFrame, Init);
end;

begin
    App.Init(AppTitle);
    App.Run;
    App.Done;
end.
