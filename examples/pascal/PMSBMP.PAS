program PMSBmp;
{$PMTYPE PM}

{ PM System Bitmaps 1.0. Ask PM for two live copies of each resource.
  The guest only draws and inspects the copies. It writes no files. }

uses
    PMApp, Strings, OS2Def, OS2PMApi;

const
    { Help belongs to the probe, outside the measured control IDs. }
    IdPurpose = 975;
    HelpHandled = 0; { WM_HELP has no return data. }
    PurposeText = 'Compare two copies of each PM system bitmap. ' +
        'Press Refresh to compare their sizes, colors and handles. ' +
        'Check the enlarged checkbox and radio button images.';

    AppTitle = 'PM System Bitmaps 1.0';
    NoResource = 0;
    NoHandle = 0;
    NoSize = 0;
    EmptyByte = 0;
    FirstColor = 0; { GpiQueryPel returns a negative result on an error. }
    FailedHandle = -1;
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
    IdRefresh = 101;
    IdClose = 102;

    { Client measurements in logical PM pels. The three upper examples
      use POINTL destinations so PM draws at the original resolution. }
    Origin = 0;
    Sides = 2;
    Edge = 12;
    Gap = 6;
    TextH = 17;
    CaptionLimit = 90;
    ImageCount = 4;
    ImageH = 4 * TextH + Gap;
    StartX = 150;
    SampleW = 76;
    SampleH = ImageH - Gap;
    Samples = 5;
    ReadX = StartX + Samples * SampleW;
    ClientW = 780;
    ReadW = ClientW - ReadX - Edge;
    ButtonW = 96;
    ButtonH = 26;
    ButtonStep = ButtonW + Gap;

    { Divide the complete observed atlas into quarters and thirds.
      The labels are coordinates, not assumptions about button states. }
    Columns = 4;
    Rows = 3;
    Tile = 34;
    Pitch = Tile + Gap;
    GridX = StartX;
    ZeroX = GridX + Columns * Pitch + Edge;
    ZeroColor = 0; { Identical foreground and background indices. }
    GridY = Edge + ButtonH + 2 * Gap;
    GridTop = GridY + Rows * Pitch;
    ImagesY = GridTop + TextH + Gap;
    HeadY = ImagesY + ImageCount * ImageH;
    ClientH = HeadY + TextH + Edge;

type
    PAction = ^TAction;
    TAction = object(TButton)
        constructor InitAction(Owner: PWindowsObject; Id: Long; Text: PChar);
    end;

    PProbe = ^TProbe;
    TProbe = object(TWindow)
        procedure SetupWindow; virtual;
        procedure Paint(PS: HPS; var Rect: RectL); virtual;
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

function FormatInfo(W, H, Planes, Bits: Long): String;
begin
    FormatInfo := Num(W) + 'x' + Num(H) + '   ' + Num(Planes) + 'x' + Num(Bits);
end;

procedure Caption(PS: HPS; X, Y, Width: Long; Text: String);
var
    Box: RectL;
    Buffer: array[0..CaptionLimit] of Char;
begin
    Box.xLeft := X;
    Box.xRight := X + Width;
    Box.yBottom := Y;
    Box.yTop := Y + TextH;

    StrPCopy(Buffer, Copy(Text, 1, CaptionLimit));
    WinDrawText(PS, StrLen(Buffer), Buffer, Box, clr_Black, sysclr_DialogBackground, dt_Left or dt_VCenter);
end;

function ShowImage(PS: HPS; Bitmap: HBitmap; X, Y, W, H, Ink, Paper, Flags: Long): String;
var
    Point: PointL;
begin
    ShowImage := '-';

    if (W <= NoSize) or (H <= NoSize) or (W > SampleW) or (H > SampleH) then
        Exit;

    Point.x := X + (SampleW - W) div Sides;
    Point.y := Y + (SampleH - H) div Sides;
    ShowImage := Flag(WinDrawBitmap(PS, Bitmap, nil, @Point, Ink, Paper, Flags));
end;

{ Read the origin and the first different color without storing a pixel array. }
function Contrast(PS: HPS; W, H: Long): String;
var
    Point: PointL;
    X, Y, Corner, Value: Long;
begin
    Point.x := Origin;
    Point.y := Origin;
    Corner := GpiQueryPel(PS, Point);
    Contrast := Num(Corner);

    if Corner < FirstColor then
        Exit;

    Contrast := Num(Corner) + ' / same';

    for Y := Origin to H - 1 do
        for X := Origin to W - 1 do
        begin
            Point.x := X;
            Point.y := Y;
            Value := GpiQueryPel(PS, Point);

            if Value <> Corner then
            begin
                Contrast := Num(Corner) + ' / ' + Num(Value) + ' at ' + Num(X) + ',' + Num(Y);

                Exit;
            end;
        end;
end;

function ReadPels(Bitmap: HBitmap; W, H: Long): String;
var
    DC: HDC;
    PS: HPS;
    Size: SizeL;
    Previous: HBitmap;
begin
    ReadPels := '-';
    DC := DevOpenDC(HAnchor, od_Memory, '*', DeviceFields, @DisplayDevice, NoHandle);

    if (DC = NoHandle) or (Long(DC) = FailedHandle) then
        Exit;

    Size.cx := W;
    Size.cy := H;
    PS := GpiCreatePS(HAnchor, DC, Size, pu_Pels or gpit_Normal or gpia_Assoc);

    if PS <> NoHandle then
    begin
        Previous := GpiSetBitmap(PS, Bitmap);

        if Long(Previous) <> FailedHandle then
        begin
            ReadPels := Contrast(PS, W, H);

            GpiSetBitmap(PS, Previous);
        end;

        GpiAssociate(PS, NoHandle);
        GpiDestroyPS(PS);
    end;

    DevCloseDC(DC);
end;

procedure Atlas(PS: HPS; Bitmap: HBitmap; W, H: Long);
var
    Source, Target: RectL;
    Row, Column, Copied: Long;
begin
    Copied := 0;

    for Column := 1 to Columns do
        Caption(PS, GridX + (Column - 1) * Pitch, GridTop, Tile, Num(Column));

    for Row := 1 to Rows do
    begin
        Source.yTop := H - (Row - 1) * H div Rows;
        Source.yBottom := H - Row * H div Rows;
        Target.yBottom := GridTop - Row * Pitch;
        Target.yTop := Target.yBottom + Tile;

        Caption(PS, GridX - Pitch, Target.yBottom, Tile, Num(Row));

        for Column := 1 to Columns do
        begin
            Source.xLeft := (Column - 1) * W div Columns;
            Source.xRight := Column * W div Columns;
            Target.xLeft := GridX + (Column - 1) * Pitch;
            Target.xRight := Target.xLeft + Tile;

            if WinDrawBitmap(PS, Bitmap, @Source, @Target, clr_Black, clr_White, dbm_Stretch) then
                Inc(Copied);
        end;
    end;

    Caption(PS, Edge, GridTop, StartX - Edge, 'CHECKBOXES');
    Caption(PS, Edge, GridTop - TextH, StartX - Edge, 'PM stretch');
    Caption(
        PS,
        Edge,
        GridTop - 2 * TextH,
        StartX - Edge,
        Num(Copied) + '/' + Num(Rows * Columns) + ' drawn'
    );
end;

procedure Inspect(PS: HPS; Index, Y: Long; Name: String);
var
    A, B: HBitmap;
    Core: BitmapInfoHeader;
    Info: BitmapInfoHeader2;
    SizeA, SizeB, DropA, DropB, Pels: String[CaptionLimit];
    DrawA, DrawB, Invert, Colors, Reverse, Zero: String[1];
begin
    A := WinGetSysBitmap(hwnd_Desktop, Index);
    B := WinGetSysBitmap(hwnd_Desktop, Index);
    SizeA := '-';
    SizeB := '-';
    DropA := '-';
    DropB := '-';
    DrawA := '-';
    DrawB := '-';
    Invert := '-';
    Colors := '-';
    Reverse := '-';
    Pels := '-';

    if A <> NoHandle then
    begin
        FillChar(Core, SizeOf(Core), EmptyByte);

        Core.cbFix := SizeOf(Core);

        if GpiQueryBitmapParameters(A, Core) then
        begin
            SizeA := FormatInfo(Core.cx, Core.cy, Core.cPlanes, Core.cBitCount);
            DrawA := ShowImage(PS, A, StartX, Y, Core.cx, Core.cy, clr_Black, clr_White, dbm_Normal);
        end;

        DropA := Flag(GpiDeleteBitmap(A));
    end;

    { Do not pass a deleted handle to PM if the two calls returned an alias. }
    if (B <> NoHandle) and (B <> A) then
    begin
        FillChar(Info, SizeOf(Info), EmptyByte);

        Info.cbFix := SizeOf(Info);

        if GpiQueryBitmapInfoHeader(B, Info) then
        begin
            SizeB := FormatInfo(Info.cx, Info.cy, Info.cPlanes, Info.cBitCount);
            DrawB := ShowImage(
                PS,
                B,
                StartX + SampleW,
                Y,
                Info.cx,
                Info.cy,
                clr_Black,
                clr_White,
                dbm_Normal
            );
            Invert := ShowImage(
                PS,
                B,
                StartX + 2 * SampleW,
                Y,
                Info.cx,
                Info.cy,
                clr_Black,
                clr_White,
                dbm_Invert
            );
            Colors := ShowImage(
                PS,
                B,
                StartX + 3 * SampleW,
                Y,
                Info.cx,
                Info.cy,
                clr_Red,
                clr_Green,
                dbm_Normal
            );
            Reverse := ShowImage(
                PS,
                B,
                StartX + 4 * SampleW,
                Y,
                Info.cx,
                Info.cy,
                clr_Red,
                clr_Green,
                dbm_Invert
            );

            if Index = sbmp_ComboDown then
            begin
                Zero := ShowImage(PS, B, ZeroX, GridY, Info.cx, Info.cy, ZeroColor, ZeroColor, dbm_Normal);

                Caption(PS, ZeroX, GridTop, ReadX - ZeroX, 'COMBODOWN');
                Caption(PS, ZeroX, GridTop - TextH, ReadX - ZeroX, 'Both colors 0   draw=' + Zero);
            end;

            if Index = sbmp_CheckBoxes then
                Atlas(PS, B, Info.cx, Info.cy);

            Pels := ReadPels(B, Info.cx, Info.cy);
        end;

        DropB := Flag(GpiDeleteBitmap(B));
    end;

    Caption(PS, Edge, Y + 3 * TextH, StartX - Edge, Name);
    Caption(PS, Edge, Y + 2 * TextH, StartX - Edge, 'A   ' + SizeA);
    Caption(PS, Edge, Y + TextH, StartX - Edge, 'B   ' + SizeB);
    Caption(PS, ReadX, Y + 3 * TextH, ReadW, 'A=' + Num(A) + '    B=' + Num(B));
    Caption(PS, ReadX, Y + 2 * TextH, ReadW, 'Delete A=' + DropA + '    Delete B=' + DropB);
    Caption(
        PS,
        ReadX,
        Y + TextH,
        ReadW,
        'Draw    ' + DrawA + '/' + DrawB + '/' + Invert + '/' + Colors + '/' + Reverse
    );
    Caption(PS, ReadX, Y, ReadW, 'Pels    ' + Pels);
end;

constructor TAction.InitAction(Owner: PWindowsObject; Id: Long; Text: PChar);
begin
    inherited Init(Owner, Id, Text, Edge + (Id - IdRefresh) * ButtonStep, Edge, ButtonW, ButtonH, False);
end;

procedure TProbe.WMPurpose(var Msg: TMessage);
begin
    if Msg.Param1Lo <> IdPurpose then
    begin
        DefWndProc(Msg);

        Exit;
    end;

    ShowMessage(HWindow, PurposeText, AppTitle);

    Msg.Result := HelpHandled;
end;

procedure TProbe.SetupWindow;
var
    Button: PAction;
    Purpose: PHelpButton;
begin
    New(Button, InitAction(@Self, IdRefresh, '~Refresh'));
    New(Button, InitAction(@Self, IdClose, '~Close'));
    New(Purpose, Init(@Self, IdPurpose, '~Help', Edge + 2 * ButtonStep, Edge, ButtonW, ButtonH));
    inherited SetupWindow;
end;

procedure TProbe.WMCommand(var Msg: TMessage);
begin
    case Msg.Param1Lo of
        IdRefresh:
            RedrawAll;

        IdClose:
            Application^.Quit(True);

        else
            inherited WMCommand(Msg);
    end;
end;

procedure TProbe.Paint(PS: HPS; var Rect: RectL);
begin
    WinFillRect(PS, Rect, sysclr_DialogBackground);
    Caption(PS, Edge, HeadY, StartX - Edge, 'Size   planes x bits');
    Caption(PS, StartX, HeadY, SampleW, 'A normal');
    Caption(PS, StartX + SampleW, HeadY, SampleW, 'B after A');
    Caption(PS, StartX + 2 * SampleW, HeadY, SampleW, 'B invert');
    Caption(PS, StartX + 3 * SampleW, HeadY, SampleW, 'B red/green');
    Caption(PS, StartX + 4 * SampleW, HeadY, SampleW, 'B inv R/G');
    Caption(PS, ReadX, HeadY, ReadW, 'Handles and PM results');
    Inspect(PS, sbmp_CheckBoxes, HeadY - ImageH, 'SBMP_CHECKBOXES');
    Inspect(PS, sbmp_TreePlus, HeadY - 2 * ImageH, 'SBMP_TREEPLUS');
    Inspect(PS, sbmp_TreeMinus, HeadY - 3 * ImageH, 'SBMP_TREEMINUS');
    Inspect(PS, sbmp_ComboDown, HeadY - 4 * ImageH, 'SBMP_COMBODOWN');
    Caption(PS, ReadX, GridTop, ReadW, 'A and B are separate PM requests.');
    Caption(PS, ReadX, GridTop - TextH, ReadW, 'A is released before the B query.');
    Caption(PS, ReadX, GridTop - 2 * TextH, ReadW, '1 = success    0 = failure    - = skipped');
    Caption(PS, ReadX, GridTop - 4 * TextH, ReadW, 'Read the atlas from the top left.');
    Caption(PS, ReadX, GridTop - 5 * TextH, ReadW, 'Numbers give physical positions.');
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
