program PMPane;
{$PMTYPE PM}

{ PM Pane Probe 1.0. Compare the same nested PM windows side by side.
  All clipping, stacking and pointer delivery are left to PM. }

uses
    PMApp, Strings, OS2Def, OS2PMApi;

const
    { Help belongs to the probe, outside the measured control IDs. }
    IdPurpose = 975;
    HelpHandled = 0; { WM_HELP has no return data. }
    PurposeText = 'Compare how PM clips sibling and child windows. ' +
        'Click the same overlap on each board. Compare which pane ' +
        'reports the click and which pixels change.';

    AppTitle = 'PM Pane Probe 1.0';
    NoResource = 0;
    NoHandle = 0;
    NoSize = 0;
    NoFillColor = 0;
    NoClipFlags = 0;
    NullTerminated = -1;
    MaxCaption = 100;

    IdBoardA = 101;
    IdBoardB = 102;
    IdBack = 201; { Child IDs are local to each board. }
    IdFront = 202;
    IdMove = 301;
    IdHide = 302;
    IdShow = 303;
    IdPaintBack = 304;
    IdPaintBase = 305;
    IdDirect = 306;
    IdAll = 307;
    IdClose = 308;
    IdGuide = 401;
    IdAction = 402;
    IdDown = 403;
    IdUp = 404;

    { PM pels from the lower left of the corresponding parent. }
    Origin = 0;
    FrameSides = 2;
    Edge = 10;
    Gap = 6;
    LineHeight = 18;
    PageWidth = 594; { Preserve the measured client geometry, in PM pels. }
    ButtonHeight = 26;
    ActionCount = IdClose - IdMove + 1;
    ButtonStep = (PageWidth + Gap) div (ActionCount + 1); { Include Help. }
    ButtonWidth = ButtonStep - Gap;
    ClientWidth = PageWidth + FrameSides * Edge;
    UpY = Edge + ButtonHeight + Gap;
    DownY = UpY + LineHeight;
    ActionY = DownY + LineHeight;
    BottomGap = 30; { Leave both outside edges in view. }
    BoardGap = 40;
    BoardWidth = 260;
    BoardAX = 36;
    BoardBX = BoardAX + BoardWidth + BoardGap;
    BoardY = ActionY + LineHeight + BottomGap;
    BoardHeight = 170;
    GuideY = BoardY + BoardHeight + Edge;
    ClientHeight = GuideY + LineHeight + Edge;

    { Both red strips and the L and D glyphs are outside the board. }
    BackX = -28;
    BackY = -20;
    BackRight = 180;
    BackTop = 106;
    BackWidth = BackRight - BackX;
    BackHeight = BackTop - BackY;
    FrontX = 82;
    FrontY = 42;
    FrontWidth = 106;
    FrontHeight = 86;
    MovedInset = 8;
    MovedX = BoardWidth - FrontWidth - MovedInset;
    MovedY = MovedInset;
    SpotX = 12;
    SpotY = 14;
    SpotSize = 18;
    LabelX = 10;
    FrontTextY = 48;
    BackTextY = 76 - BackY;
    JointX = FrontX + LabelX - BackX;
    JointY = FrontY + SpotY - BackY;

    { Direct PS strokes cross both parent edges and the yellow square. }
    Stroke = 8;
    DirectX = SpotX - BackX;
    DirectY = JointY + (SpotSize - Stroke) div 2;
    LeftMarkX = 6;
    LeftMarkY = 50;
    BottomMarkX = 56;
    BottomMarkY = 1;

type
    PProbe = ^TProbe;
    PPane = ^TPane;
    TPane = object(TWindow)
        Host: PProbe;
        Tag: Char;
        Alternate: Boolean;

        constructor InitPane(
            Owner: PWindowsObject;
            View: PProbe;
            Side: Char;
            Id, X, Y, W, H, ClipStyle: Long
        );
        function GetClassName: PChar; virtual;
        function Caption: String;
        procedure Paint(PS: HPS; var Rect: RectL); virtual;
        procedure Repaint;
        function DrawDirect: Boolean;
        procedure WMButton1Down(var Msg: TMessage); virtual wm_First + wm_Button1Down;
        procedure WMButton1Up(var Msg: TMessage); virtual wm_First + wm_Button1Up;
    end;

    PBoard = ^TBoard;
    TBoard = object(TPane)
        Back, Front: PPane;

        function GetClassName: PChar; virtual;
        procedure SetupWindow; virtual;
        procedure Paint(PS: HPS; var Rect: RectL); virtual;
        procedure MoveFront(Away: Boolean);
    end;

    PAction = ^TAction;
    TAction = object(TButton)
        constructor InitAction(Owner: PWindowsObject; Id: Long; Text: PChar);
    end;

    PLine = ^TLine;
    TLine = object(TStatic)
        constructor InitLine(Owner: PWindowsObject; Id, Y: Long; Text: PChar);
        procedure Display(Text: String);
    end;

    TProbe = object(TWindow)
        Boards: array[IdBoardA..IdBoardB] of PBoard;
        Action, DownLine, UpLine: PLine;
        Moved: Boolean;
        Serial: Long;

        procedure SetupWindow; virtual;
        procedure Paint(PS: HPS; var Rect: RectL); virtual;
        procedure RecordPoint(Target: String; var Msg: TMessage);
        procedure WMButton1Down(var Msg: TMessage); virtual wm_First + wm_Button1Down;
        procedure WMButton1Up(var Msg: TMessage); virtual wm_First + wm_Button1Up;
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

function Number(Value: Long): String;
var
    S: String;
begin
    Str(Value, S);

    Number := S;
end;

function Block(PS: HPS; X, Y, W, H, Color: Long): Boolean;
var
    R: RectL;
begin
    R.xLeft := X;
    R.yBottom := Y;
    R.xRight := X + W;
    R.yTop := Y + H;
    Block := WinFillRect(PS, R, Color);
end;

procedure LabelAt(PS: HPS; X, Y, Right: Long; Text: String);
var
    R: RectL;
    Buffer: array[0..MaxCaption] of Char;
begin
    R.xLeft := X;
    R.yBottom := Y;
    R.xRight := Right;
    R.yTop := Y + LineHeight;

    WinDrawText(
        PS,
        NullTerminated,
        StrPCopy(Buffer, Text),
        R,
        clr_White,
        NoFillColor,
        dt_Left or dt_Bottom
    );
end;

constructor TPane.InitPane(
    Owner: PWindowsObject;
    View: PProbe;
    Side: Char;
    Id, X, Y, W, H, ClipStyle: Long
);
begin
    inherited Init(Owner, nil);

    Host := View;
    Tag := Side;
    Alternate := False;
    Attr.ID := Id;
    Attr.X := X;
    Attr.Y := Y;
    Attr.W := W;
    Attr.H := H;

    { TWindow normally supplies WS_CLIPSIBLINGS. Set each case explicitly. }
    Attr.Style := (Attr.Style and not (ws_ClipChildren or ws_ClipSiblings)) or ClipStyle;
end;

function TPane.GetClassName: PChar;
begin
    GetClassName := 'PM Pane Probe layer';
end;

function TPane.Caption: String;
begin
    case Attr.ID of
        IdBack:
            Caption := Tag + ' back';

        IdFront:
            Caption := Tag + ' front';

        else
            Caption := Tag + ' base';
    end;
end;

procedure TPane.Paint(PS: HPS; var Rect: RectL);
var
    Color: Long;
begin
    if Attr.ID = IdFront then
    begin
        Block(PS, Origin, Origin, FrontWidth, FrontHeight, clr_DarkRed);
        Block(PS, SpotX, SpotY, SpotSize, SpotSize, clr_Yellow);
        LabelAt(PS, LabelX, FrontTextY, FrontWidth, Caption);
    end
    else
    begin
        if Alternate then
            Color := clr_DarkGreen
        else
            Color := clr_DarkCyan;

        Block(PS, Origin, Origin, BackWidth, BackHeight, Color);
        Block(PS, Origin, Origin, -BackX, BackHeight, clr_Red);
        Block(PS, Origin, Origin, BackWidth, -BackY, clr_Red);
        LabelAt(PS, LeftMarkX, LeftMarkY, -BackX, 'L');
        LabelAt(PS, BottomMarkX, BottomMarkY, BackWidth, 'D');
        LabelAt(PS, LabelX - BackX, BackTextY, BackWidth, Caption);
        LabelAt(PS, JointX, JointY, BackWidth, Tag + ' joint');
    end;
end;

procedure TPane.Repaint;
begin
    Alternate := not Alternate;

    Redraw;
    Update;
end;

{ Draw immediately on the rear HWND. No invalidation or WM_PAINT here. }
function TPane.DrawDirect: Boolean;
var
    PS: HPS;
    Painted: Boolean;
begin
    DrawDirect := False;
    PS := WinGetPS(HWindow);

    if PS = NoHandle then
        Exit;

    Painted := Block(PS, Origin, DirectY, BackWidth, Stroke, clr_Pink);

    if not Block(PS, DirectX, Origin, Stroke, DirectY + Stroke, clr_Pink) then
        Painted := False;

    if not WinReleasePS(PS) then
        Exit;

    DrawDirect := Painted;
end;

procedure TPane.WMButton1Down(var Msg: TMessage);
begin
    Host^.RecordPoint(Caption, Msg);
    inherited WMButton1Down(Msg);
end;

procedure TPane.WMButton1Up(var Msg: TMessage);
begin
    Host^.RecordPoint(Caption, Msg);
    DefWndProc(Msg);
end;

function TBoard.GetClassName: PChar;
begin
    GetClassName := 'PM Pane Probe board';
end;

procedure TBoard.SetupWindow;
var
    Style: Long;
begin
    if Attr.ID = IdBoardA then
        Style := ws_ClipSiblings
    else
        Style := NoClipFlags;

    { PMApp creates each child at HWND_TOP. Front is created last. }
    Back := New(PPane, InitPane(@Self, Host, Tag, IdBack, BackX, BackY, BackWidth, BackHeight, Style));
    Front := New(
        PPane,
        InitPane(@Self, Host, Tag, IdFront, FrontX, FrontY, FrontWidth, FrontHeight, Style)
    );

    inherited SetupWindow;
end;

procedure TBoard.Paint(PS: HPS; var Rect: RectL);
var
    Color: Long;
begin
    if Alternate then
        Color := clr_Blue
    else
        Color := clr_DarkBlue;

    Block(PS, Origin, Origin, BoardWidth, BoardHeight, Color);
    LabelAt(PS, LabelX, BoardHeight - LineHeight - Edge, BoardWidth, Caption);
end;

procedure TBoard.MoveFront(Away: Boolean);
var
    X, Y: Long;
begin
    if Away then
    begin
        X := MovedX;
        Y := MovedY;
    end
    else
    begin
        X := FrontX;
        Y := FrontY;
    end;

    { PMApp exposes Show and Hide but no child Move method. }
    WinSetWindowPos(Front^.HWindow, NoHandle, X, Y, NoSize, NoSize, swp_Move);
end;

constructor TAction.InitAction(Owner: PWindowsObject; Id: Long; Text: PChar);
begin
    inherited Init(
        Owner,
        Id,
        Text,
        Edge + (Id - IdMove) * ButtonStep,
        Edge,
        ButtonWidth,
        ButtonHeight,
        False
    );
end;

constructor TLine.InitLine(Owner: PWindowsObject; Id, Y: Long; Text: PChar);
begin
    inherited Init(Owner, Id, Text, Edge, Y, PageWidth, LineHeight, MaxCaption);
end;

procedure TLine.Display(Text: String);
var
    Buffer: array[0..MaxCaption] of Char;
begin
    SetText(StrPCopy(Buffer, Copy(Text, 1, MaxCaption)));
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
    Line: PLine;
    Button: PAction;
    Purpose: PHelpButton;
begin
    Serial := 0;
    Moved := False;
    Boards[IdBoardA] := New(
        PBoard,
        InitPane(@Self, @Self, 'A', IdBoardA, BoardAX, BoardY, BoardWidth, BoardHeight, ws_ClipChildren)
    );
    Boards[IdBoardB] := New(
        PBoard,
        InitPane(@Self, @Self, 'B', IdBoardB, BoardBX, BoardY, BoardWidth, BoardHeight, NoClipFlags)
    );

    New(
        Line,
        InitLine(
            @Self,
            IdGuide,
            GuideY,
            'A uses WS_CLIPCHILDREN on base and WS_CLIPSIBLINGS on layers. B omits both.'
        )
    );

    Action := New(
        PLine,
        InitLine(
            @Self,
            IdAction,
            ActionY,
            'Click a yellow square, then the same point after Move and Hide.'
        )
    );
    DownLine := New(PLine, InitLine(@Self, IdDown, DownY, 'Down'));
    UpLine := New(PLine, InitLine(@Self, IdUp, UpY, 'Up'));

    New(Button, InitAction(@Self, IdMove, '~Move'));
    New(Button, InitAction(@Self, IdHide, '~Hide'));
    New(Button, InitAction(@Self, IdShow, '~Show'));
    New(Button, InitAction(@Self, IdPaintBack, 'Paint ~back'));
    New(Button, InitAction(@Self, IdPaintBase, 'Paint b~ase'));
    New(Button, InitAction(@Self, IdDirect, '~Direct'));
    New(Button, InitAction(@Self, IdAll, '~Redraw all'));
    New(Button, InitAction(@Self, IdClose, 'Close'));
    New(
        Purpose,
        Init(@Self, IdPurpose, '~Help', Edge + ActionCount * ButtonStep, Edge, ButtonWidth, ButtonHeight)
    );
    inherited SetupWindow;
end;

procedure TProbe.Paint(PS: HPS; var Rect: RectL);
begin
    WinFillRect(PS, Rect, sysclr_DialogBackground);
end;

procedure TProbe.RecordPoint(Target: String; var Msg: TMessage);
var
    Info: String;
begin
    Inc(Serial);

    Info := Number(Serial) + '   ' + Target + '   x=' + Number(SmallInt(Msg.Param1Lo)) +
        '   y=' + Number(SmallInt(Msg.Param1Hi));

    if Msg.Message = wm_Button1Down then
        DownLine^.Display('Down ' + Info)
    else
        UpLine^.Display('Up ' + Info);
end;

procedure TProbe.WMButton1Down(var Msg: TMessage);
begin
    RecordPoint('client', Msg);
    inherited WMButton1Down(Msg);
end;

procedure TProbe.WMButton1Up(var Msg: TMessage);
begin
    RecordPoint('client', Msg);
    DefWndProc(Msg);
end;

procedure TProbe.WMCommand(var Msg: TMessage);
var
    I: Long;
    Status: String;
begin
    case Msg.Param1Lo of
        IdMove:
            begin
                Moved := not Moved;

                for I := IdBoardA to IdBoardB do
                    Boards[I]^.MoveFront(Moved);

                if Moved then
                    Status := 'Move both fronts to the lower right'
                else
                    Status := 'Move both fronts to their initial positions';
            end;

        IdHide:
            begin
                for I := IdBoardA to IdBoardB do
                    Boards[I]^.Front^.Hide;

                Status := 'Hide both fronts';
            end;

        IdShow:
            begin
                for I := IdBoardA to IdBoardB do
                    Boards[I]^.Front^.Show(swp_Show);

                Status := 'Show both fronts';
            end;

        IdPaintBack:
            begin
                for I := IdBoardA to IdBoardB do
                    Boards[I]^.Back^.Repaint;

                Status := 'Redraw and update each back layer only';
            end;

        IdPaintBase:
            begin
                for I := IdBoardA to IdBoardB do
                    Boards[I]^.Repaint;

                Status := 'Redraw and update each base only';
            end;

        IdDirect:
            begin
                Status := 'Two pink strokes on each back layer using WinGetPS';

                for I := IdBoardA to IdBoardB do
                    if not Boards[I]^.Back^.DrawDirect then
                        Status := 'WinGetPS, WinFillRect or WinReleasePS failed';
            end;

        IdAll:
            begin
                RedrawAll;

                Status := 'Redraw the full client and its children';
            end;

        IdClose:
            begin
                Application^.Quit(True);

                Exit;
            end;

        else
            inherited WMCommand(Msg);

            Exit;
    end;

    Action^.Display(Status);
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
