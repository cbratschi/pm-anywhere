program Coast;
{$PMTYPE PM}

uses
    PMApp, OS2Def, OS2PMApi;

{ Change the four RGB colours and run again. }
const
    SkyTop = $251752;
    Horizon = $FF8262;
    Water = $642877;
    Deep = $101641;
    Ink = $111535;
    SunRange = 1000; { Horizontal position in thousandths of the client width. }
    NoCapture = 0; { Release the PM mouse capture. }

var
    SunX: LongInt;
    Dragging: Boolean;

type
    PView = ^TView;
    TView = object(TWindow)
        procedure Paint(PS: HPS; var R: RectL); virtual;
        procedure MoveSun(X: LongInt);
        procedure WMMouseMove(var Msg: TMessage); virtual wm_First + wm_MouseMove;
        procedure WMButton1Up(var Msg: TMessage); virtual wm_First + wm_Button1Up;
        procedure WMButton1Down(var Msg: TMessage); virtual wm_First + wm_Button1Down;
    end;

{ Linear interpolation of three colour channels. }
function Fade(A, B, I, N: LongInt): LongInt;
var
    Shift, C: LongInt;
begin
    C := 0;
    Shift := 0;

    repeat
        C := C or ((((A and 255) * (N - I) + (B and 255) * I) div N) shl Shift);
        A := A shr 8;
        B := B shr 8;

        Inc(Shift, 8);
    until Shift = 24;

    Fade := C;
end;

procedure TView.Paint(PS: HPS; var R: RectL);
var
    W, H, Sea, Sun, Rad, I, X, Y, D, Size: LongInt;

    { PM uses a bottom-left origin. Each strip is a real OS/2 rectangle. }
    procedure Bar(L, B, Right, Top, RGB: LongInt);
    var
        Box: RectL;
    begin
        Box.xLeft := L;
        Box.yBottom := B;
        Box.xRight := Right;
        Box.yTop := Top;

        WinFillRect(PS, Box, RGB);
    end;

begin
    W := R.xRight;
    H := R.yTop;

    if (W < 24) or (H < 24) then
        Exit;

    GpiCreateLogColorTable(PS, 0, lcolf_RGB, 0, 0, nil);

    Sea := H * 2 div 5;
    Sun := W * SunX div SunRange;
    Rad := H div 7;

    for I := 0 to 39 do
    begin
        Bar(
            0,
            Sea + (H - Sea) * I div 40,
            W,
            Sea + (H - Sea) * (I + 1) div 40,
            Fade(Horizon, SkyTop, I, 39)
        );
        Bar(0, Sea * I div 40, W, Sea * (I + 1) div 40, Fade(Deep, Water, I, 39));
    end;

    for I := 1 to 35 do
    begin
        X := (I * 93 + I * I * 17) mod W;
        Y := H - (I * 71 mod (H div 4)) - 6;

        Bar(X, Y, X + 2, Y + 2, $FFDED8);
    end;

    { A banded sun and a trail of reflected light. }
    for I := -20 to 20 do
    begin
        D := Trunc(Sqrt(420 - I * I) * Rad / 21);
        Y := Sea + Rad + I * Rad div 20;

        if (I > 0) or (I mod 4 <> 0) then
            Bar(
                Sun - D,
                Y,
                Sun + D,
                Sea + Rad + (I + 1) * Rad div 20 + 1,
                Fade($FF705C, $FFEDAC, I + 20, 40)
            );
    end;

    Bar(0, Sea - 2, W, Sea, $F57681);

    for I := 1 to 34 do
    begin
        X := Sun + (I * 37 mod Rad) - Rad div 2;
        Y := Sea - I * Sea div 38;
        D := (1 + I * 11 mod Rad) * (45 - I) div 39;

        Bar(X - D, Y, X + D + 1, Y + 2, Fade($FFBB78, Deep, I, 36));
    end;

    { Lighthouse on the headland. }
    Size := H div 24;
    X := W div 5;

    for I := 0 to 8 do
        Bar(0, Sea - Size, X + (10 - I) * Size div 2, Sea + I * Size div 3, Ink);

    Y := Sea + 2 * Size;

    Bar(X - Size, Y, X + Size, Y + 4 * Size, $FFE6CE);
    Bar(X, Y, X + Size, Y + 4 * Size, $CB839A);
    Bar(X - Size, Y + Size, X + Size, Y + 2 * Size, $B63654);
    Bar(X - Size - 3, Y + 4 * Size, X + Size + 3, Y + 5 * Size, Ink);
    Bar(X - Size + 2, Y + 4 * Size + 2, X + Size - 2, Y + 5 * Size - 2, $FFF5B9);

    for I := 0 to 5 do
    begin
        D := (6 - I) * Size div 4;

        Bar(X - D, Y + 5 * Size, X + D + 1, Y + 5 * Size + (I + 1) * Size div 6, Ink);
    end;

    R.yBottom := 8;

    WinDrawText(PS, -1, 'Click or drag to move the sun', R, clr_White, 0, dt_Center or dt_Bottom);
end;

procedure TView.MoveSun(X: LongInt);
var
    NextX: LongInt;
begin
    if Attr.W <= 0 then
        Exit;

    if X < 0 then
        X := 0;

    if X > Attr.W then
        X := Attr.W;

    NextX := X * SunRange div Attr.W;

    if NextX = SunX then
        Exit;

    SunX := NextX;

    RedrawAll;
end;

procedure TView.WMButton1Down(var Msg: TMessage);
begin
    Dragging := WinSetCapture(hwnd_Desktop, HWindow);

    MoveSun(Points(Msg.Param1).X);
end;

procedure TView.WMMouseMove(var Msg: TMessage);
begin
    if Dragging then
        MoveSun(Points(Msg.Param1).X);
end;

procedure TView.WMButton1Up(var Msg: TMessage);
begin
    if not Dragging then
        Exit;

    Dragging := False;

    WinSetCapture(hwnd_Desktop, NoCapture);
    MoveSun(Points(Msg.Param1).X);
end;

type
    PFrame = ^TFrame;
    TFrame = object(TFrameWindow)
        procedure InitClientWindow; virtual;
    end;

    TDemo = object(TApplication)
        procedure InitMainWindow; virtual;
    end;

procedure TFrame.InitClientWindow;
begin
    ClientWnd := New(PView, Init(@Self, nil));
end;

procedure TDemo.InitMainWindow;
begin
    MainWindow := New(PFrame, Init(nil, 'Afterglow  -  GPI seascape'));
end;

var
    App: TDemo;

begin
    SunX := 670;

    App.Init('Afterglow');
    App.Run;
    App.Done;
end.
