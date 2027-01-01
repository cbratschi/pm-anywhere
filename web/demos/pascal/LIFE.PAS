program Life;
{$PMTYPE PM}

uses
    PMApp, OS2Def, OS2PMApi;

{ Click cells to draw. Click the strip below the grid to advance. }
const
    Cols = 28;
    Rows = 18;
    Footer = 32;
    NextParts = 2; { Next generation occupies the first two thirds of the footer. }
    FooterParts = 3;

type
    TBoard = array[0..Rows - 1, 0..Cols - 1] of Boolean;
    PView = ^TView;
    TView = object(TWindow)
        procedure Paint(PS: HPS; var R: RectL); virtual;
        procedure WMButton1Down(var Msg: TMessage); virtual wm_First + wm_Button1Down;
    end;

var
    Board: TBoard;

procedure Seed;
var
    I: Integer;
begin
    FillChar(Board, SizeOf(Board), 0);

    for I := 0 to 9 do
        Board[8, I + 9] := True;

    Board[14, 3] := True;
    Board[13, 4] := True;

    for I := 2 to 4 do
        Board[12, I] := True;
end;

procedure Advance;
var
    X, Y, DX, DY, N: Integer;
    Next: TBoard;
begin
    for Y := 0 to Rows - 1 do
        for X := 0 to Cols - 1 do
        begin
            N := 0;

            for DY := -1 to 1 do
                for DX := -1 to 1 do
                    if ((DX <> 0) or (DY <> 0)) and
                        Board[(Y + DY + Rows) mod Rows, (X + DX + Cols) mod Cols] then
                        Inc(N);

            Next[Y, X] := (N = 3) or ((N = 2) and Board[Y, X]);
        end;

    Board := Next;
end;

procedure TView.Paint(PS: HPS; var R: RectL);
var
    W, H, X, Y: LongInt;
    Cell: RectL;
begin
    GpiCreateLogColorTable(PS, 0, lcolf_RGB, 0, 0, nil);
    WinFillRect(PS, R, $25505B);

    W := R.xRight;
    H := R.yTop - Footer;

    if (W < Cols * 2) or (H < Rows * 2) then
        Exit;

    for Y := 0 to Rows - 1 do
        for X := 0 to Cols - 1 do
        begin
            Cell.xLeft := X * W div Cols;
            Cell.xRight := (X + 1) * W div Cols - 1;
            Cell.yBottom := Footer + Y * H div Rows;
            Cell.yTop := Footer + (Y + 1) * H div Rows - 1;

            if Board[Y, X] then
                WinFillRect(PS, Cell, $8AF6A5)
            else
                WinFillRect(PS, Cell, $102E3C);
        end;

    R.yTop := Footer;
    R.xRight := W * NextParts div FooterParts;

    WinFillRect(PS, R, $22617A);
    WinDrawText(PS, -1, 'Next generation', R, clr_White, 0, dt_Center or dt_VCenter);

    R.xLeft := R.xRight + 1;
    R.xRight := W;

    WinFillRect(PS, R, $25425B);
    WinDrawText(PS, -1, 'Reset', R, clr_White, 0, dt_Center or dt_VCenter);
end;

procedure TView.WMButton1Down(var Msg: TMessage);
var
    X, Y: LongInt;
begin
    X := Points(Msg.Param1).X;
    Y := Points(Msg.Param1).Y;

    if Y < Footer then
    begin
        if X < Attr.W * NextParts div FooterParts then
            Advance
        else
            Seed;
    end
    else if (Attr.H > Footer) and (Attr.W > 0) then
    begin
        X := ((X + 1) * Cols - 1) div Attr.W;
        Y := ((Y - Footer + 1) * Rows - 1) div (Attr.H - Footer);

        if (X >= 0) and (X < Cols) and (Y >= 0) and (Y < Rows) then
            Board[Y, X] := not Board[Y, X];
    end;

    RedrawAll;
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
    MainWindow := New(PFrame, Init(nil, 'Life  -  Click cells to edit'));
end;

var
    App: TDemo;

begin
    Seed;
    App.Init('Life');
    App.Run;
    App.Done;
end.
