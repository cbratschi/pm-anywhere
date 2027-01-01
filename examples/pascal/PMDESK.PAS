program PMDesk;
{$PMTYPE PM}

{ PM Desktop Layers 1.0. The right window is created before its owner.
  All three use the same registered PM class and window procedure. }

uses
    PMApp, Strings, OS2Def, OS2PMApi;

const
    { Help belongs to the probe, outside the measured control IDs. }
    IdPurpose = 975;
    HelpHandled = 0; { WM_HELP has no return data. }
    PurposeText = 'Check the stacking of desktop windows and a transparent badge. ' +
        'Show the layers and click the overlap and the badge. ' +
        'Press F6 to change the order, then try again.';

    AppTitle = 'PM Desktop Layers 1.0';
    GuideText = 'Cascade gives Right focus. F6 switches order. Esc steps back.';
    NoResource = 0;
    NoHandle = 0;
    NoSize = 0;
    NoFill = 0;
    NoFlags = 0;
    PointCount = 1;
    NullTerminated = -1;
    MaxLine = 100;

    IdPair = 101;
    IdSwap = 102;
    IdLink = 103;
    IdHide = 104;
    IdClose = 105;
    IdGuide = 201;
    IdEvent = 202;
    IdState = 203;
    IdBadge = 301;
    IdRight = 302;
    IdLeft = 303;

    { Private WM_HITTEST results with distinct low and high bytes. }
    LeftHit = 701;
    RightHit = 912;

    { Positions in PM client pels. The desktop windows are mapped at show time. }
    Origin = 0;
    Sides = 2;
    Edge = 12;
    Gap = 8;
    LineH = 20;
    LineW = 502; { Preserve the measured client geometry, in PM pels. }
    ButtonH = 26;
    ActionCount = IdClose - IdPair + 1;
    Step = (LineW + Gap) div (ActionCount + 1); { Include Help. }
    ButtonW = Step - Gap;
    BodyW = LineW + Sides * Edge;
    StateY = Edge + ButtonH + Gap;
    EventY = StateY + LineH;
    RightY = EventY + LineH + Edge;
    LeftY = RightY + 34;
    LeftX = Edge;
    LayerW = 186;
    LayerH = 72;
    RightX = LeftX + LayerW - 50;
    BadgeX = RightX + LayerW + Edge;
    BadgeW = BodyW - BadgeX - Edge;
    BadgeY = RightY + LineH;
    GuideY = LeftY + LayerH + Edge;
    BodyH = GuideY + LineH + Edge;

type
    PBody = ^TBody;
    PLayer = ^TLayer;
    TLayer = object(TWindow)
        Host: PBody;
        Face: Long;

        constructor InitLayer(View: PBody; Id, Width, Color: Long; Caption: PChar);
        function GetClassName: PChar; virtual;
        function GetHParent: HWnd; virtual;
        function GetHOwner: HWnd; virtual;
        procedure Present(X, Y: Long);
        procedure Paint(PS: HPS; var Rect: RectL); virtual;
        procedure WMHitTest(var Msg: TMessage); virtual wm_First + wm_HitTest;
        procedure WMButton1Down(var Msg: TMessage); virtual wm_First + wm_Button1Down;
        procedure WMButton1Up(var Msg: TMessage); virtual wm_First + wm_Button1Up;
        procedure WMButton1Click(var Msg: TMessage); virtual wm_First + wm_Button1Click;
        procedure WMChar(var Msg: TMessage); virtual wm_First + wm_Char;
        procedure WMFocusChange(var Msg: TMessage); virtual wm_First + wm_FocusChange;
    end;

    PAction = ^TAction;
    TAction = object(TButton)
        constructor InitAction(Owner: PWindowsObject; Id: Long; Caption: PChar);
    end;

    PLine = ^TLine;
    TLine = object(TStatic)
        constructor InitLine(Owner: PWindowsObject; Id, Y: Long; Caption: PChar);
        procedure Display(Text: String);
    end;

    TBody = object(TWindow)
        LeftLayer, RightLayer, Badge: PLayer;
        Guide, EventLine, StateLine: PLine;
        Hits: String;
        Linked, LeftOnTop: Bool;

        procedure RecordHit(var Msg: TMessage);
        procedure SetupWindow; virtual;
        procedure Paint(PS: HPS; var Rect: RectL); virtual;
        procedure Present(AsCascade: Bool);
        procedure Dismiss;
        procedure Swap;
        procedure Report(What: String);
        procedure WMButton1Down(var Msg: TMessage); virtual wm_First + wm_Button1Down;
        procedure WMCommand(var Msg: TMessage); virtual wm_First + wm_Command;
        procedure WMPurpose(var Msg: TMessage); virtual wm_First + wm_Help;
    end;

    PDeskFrame = ^TDeskFrame;
    TDeskFrame = object(TFrameWindow)
        constructor Init;
        procedure InitClientWindow; virtual;
    end;

    TDeskApp = object(TApplication)
        procedure InitMainWindow; virtual;
    end;

var
    App: TDeskApp;

constructor TLayer.InitLayer(View: PBody; Id, Width, Color: Long; Caption: PChar);
begin
    inherited Init(View, Caption);

    Host := View;
    Face := Color;
    Attr.ID := Id;
    Attr.X := Origin;
    Attr.Y := Origin;
    Attr.W := Width;
    Attr.H := LayerH;
    Attr.Style := Attr.Style and not ws_Visible;
    Attr.ClassStyle := Attr.ClassStyle or cs_HitTest;
end;

function TLayer.GetClassName: PChar;
begin
    GetClassName := 'PM Desktop Probe layer';
end;

function TLayer.GetHParent: HWnd;
begin
    GetHParent := hwnd_Desktop;
end;

function TLayer.GetHOwner: HWnd;
begin
    GetHOwner := Host^.HWindow;
end;

procedure TLayer.Present(X, Y: Long);
var
    Pt: PointL;
begin
    Pt.X := X;
    Pt.Y := Y;

    { PMApp has no method for moving a child in desktop coordinates. }
    WinMapWindowPoints(Host^.HWindow, hwnd_Desktop, Pt, PointCount);
    WinSetWindowPos(HWindow, NoHandle, Pt.X, Pt.Y, NoSize, NoSize, swp_Move);
    SetZOrderTop;
    Show(swp_Show);
end;

procedure TLayer.Paint(PS: HPS; var Rect: RectL);
var
    R: RectL;
begin
    WinFillRect(PS, Rect, Face);

    R.xLeft := Edge;
    R.yBottom := (LayerH - LineH) div 2;
    R.xRight := Attr.W - Edge;
    R.yTop := R.yBottom + LineH;

    WinDrawText(PS, NullTerminated, Attr.Title, R, clr_White, NoFill, dt_Center or dt_Bottom);
end;

procedure TLayer.WMHitTest(var Msg: TMessage);
begin
    case Attr.ID of
        IdBadge:
            Msg.Result := ht_Transparent;

        IdLeft:
            Msg.Result := LeftHit;

        IdRight:
            Msg.Result := RightHit;

        else
            DefWndProc(Msg);
    end;
end;

procedure TLayer.WMButton1Down(var Msg: TMessage);
begin
    Host^.Report('Press on ' + StrPas(Attr.Title));
    Host^.RecordHit(Msg);
end;

procedure TLayer.WMButton1Up(var Msg: TMessage);
begin
    Host^.RecordHit(Msg);
end;

procedure TLayer.WMButton1Click(var Msg: TMessage);
begin
    Host^.RecordHit(Msg);
end;

procedure TLayer.WMChar(var Msg: TMessage);
begin
    if (Msg.Param1Lo and (kc_VirtualKey or kc_KeyUp)) = kc_VirtualKey then
    begin
        case Msg.Param2Hi of
            vk_Esc:
                begin
                    if Attr.ID = IdRight then
                    begin
                        Host^.LeftLayer^.Focus;
                        Hide;
                        Host^.Report('Esc on Right');
                    end
                    else
                        Host^.Focus;

                    Exit;
                end;

            vk_F6:
                begin
                    Host^.Swap;

                    Exit;
                end;
        end;
    end;

    DefWndProc(Msg);
end;

procedure TLayer.WMFocusChange(var Msg: TMessage);
begin
    if (Msg.Param2Lo = NoFlags) and
        Host^.Linked and
        (Msg.Param1 <> Host^.LeftLayer^.HWindow) and
        (Msg.Param1 <> Host^.RightLayer^.HWindow) then
        Host^.Dismiss;

    DefWndProc(Msg);
end;

constructor TAction.InitAction(Owner: PWindowsObject; Id: Long; Caption: PChar);
begin
    inherited Init(Owner, Id, Caption, Edge + (Id - IdPair) * Step, Edge, ButtonW, ButtonH, False);
end;

constructor TLine.InitLine(Owner: PWindowsObject; Id, Y: Long; Caption: PChar);
begin
    inherited Init(Owner, Id, Caption, Edge, Y, LineW, LineH, MaxLine);
end;

procedure TLine.Display(Text: String);
var
    Buffer: array[0..MaxLine] of Char;
begin
    SetText(StrPCopy(Buffer, Copy(Text, 1, MaxLine)));
end;

procedure TBody.WMPurpose(var Msg: TMessage);
begin
    if Msg.Param1Lo <> IdPurpose then
    begin
        DefWndProc(Msg);

        Exit;
    end;

    ShowMessage(HWindow, PurposeText, AppTitle);

    Msg.Result := HelpHandled;
end;

procedure TBody.SetupWindow;
var
    Button: PAction;
    Purpose: PHelpButton;
begin
    Linked := False;
    LeftOnTop := False;
    Guide := New(PLine, InitLine(@Self, IdGuide, GuideY, GuideText));
    EventLine := New(
        PLine,
        InitLine(@Self, IdEvent, EventY, 'Show layers, then click the overlap and the transparent badge.')
    );
    StateLine := New(PLine, InitLine(@Self, IdState, StateY, 'No layers visible'));

    New(Button, InitAction(@Self, IdPair, 'Show layers'));
    New(Button, InitAction(@Self, IdSwap, 'Swap order'));
    New(Button, InitAction(@Self, IdLink, 'Cascade'));
    New(Button, InitAction(@Self, IdHide, 'Hide layers'));
    New(Button, InitAction(@Self, IdClose, 'Close'));

    Badge := New(PLayer, InitLayer(@Self, IdBadge, BadgeW, clr_DarkGreen, 'Pass through'));
    RightLayer := New(PLayer, InitLayer(@Self, IdRight, LayerW, clr_DarkRed, 'Right'));
    LeftLayer := New(PLayer, InitLayer(@Self, IdLeft, LayerW, clr_DarkBlue, 'Left'));

    New(Purpose, Init(@Self, IdPurpose, '~Help', Edge + ActionCount * Step, Edge, ButtonW, ButtonH));
    inherited SetupWindow;
end;

procedure TBody.Paint(PS: HPS; var Rect: RectL);
begin
    WinFillRect(PS, Rect, sysclr_DialogBackground);
end;

procedure TBody.Present(AsCascade: Bool);
var
    Owner: HWnd;
begin
    Linked := AsCascade;
    LeftOnTop := False;

    if Linked then
        Owner := LeftLayer^.HWindow
    else
        Owner := HWindow;

    { Only the notification owner changes. The parent remains HWND_DESKTOP. }
    WinSetOwner(RightLayer^.HWindow, Owner);
    Badge^.Present(BadgeX, BadgeY);
    LeftLayer^.Present(LeftX, LeftY);
    RightLayer^.Present(RightX, RightY);
    Guide^.Display(GuideText);

    if Linked then
        RightLayer^.Focus;

    Report('Right raised');
end;

procedure TBody.Dismiss;
begin
    Linked := False;

    Badge^.Hide;
    RightLayer^.Hide;
    LeftLayer^.Hide;
    EventLine^.Display('Layers closed');
    StateLine^.Display('No layers visible');
end;

procedure TBody.Swap;
begin
    LeftOnTop := not LeftOnTop;

    if LeftOnTop then
    begin
        LeftLayer^.SetZOrderTop;
        Report('Left raised');
    end
    else
    begin
        RightLayer^.SetZOrderTop;
        Report('Right raised');
    end;
end;

procedure TBody.RecordHit(var Msg: TMessage);
var
    Code, KeyText: String;
begin
    Str(Msg.Param2Lo, Code);
    Str(Msg.Param2Hi, KeyText);

    case Msg.Message of
        wm_Button1Down:
            Hits := 'Hit and flags   Down ';

        wm_Button1Up:
            Hits := Hits + '   Up ';

        wm_Button1Click:
            Hits := Hits + '   Click ';
    end;

    Hits := Copy(Hits + Code + '/' + KeyText, 1, MaxLine);

    Guide^.Display(Hits);
end;

procedure TBody.Report(What: String);
var
    W: HWnd;
    S: String;
begin
    EventLine^.Display(What);

    W := WinQueryWindow(RightLayer^.HWindow, qw_FrameOwner);

    if W = LeftLayer^.HWindow then
        S := 'Left'
    else if W = GetHParent then
        S := 'frame'
    else
        S := 'other';

    S := 'Right frame owner = ' + S + '      Focus = ';
    W := WinQueryFocus(hwnd_Desktop);

    if W = LeftLayer^.HWindow then
        S := S + 'Left'
    else if W = RightLayer^.HWindow then
        S := S + 'Right'
    else
        S := S + 'client side';

    StateLine^.Display(S);
end;

procedure TBody.WMButton1Down(var Msg: TMessage);
begin
    Report('Press on client');
end;

procedure TBody.WMCommand(var Msg: TMessage);
begin
    case Msg.Param1Lo of
        IdPair:
            Present(False);

        IdSwap:
            Swap;

        IdLink:
            Present(True);

        IdHide:
            Dismiss;

        IdClose:
            Application^.Quit(True);

        else
            inherited WMCommand(Msg);
    end;
end;

constructor TDeskFrame.Init;
begin
    inherited Init(nil, AppTitle);

    Attr.ID := NoResource;
    flCreate := fcf_TitleBar or fcf_SysMenu or fcf_DlgBorder;
    Attr.X := Origin;
    Attr.Y := Origin;
    Attr.W := BodyW + Sides * WinQuerySysValue(hwnd_Desktop, sv_CxDlgFrame);
    Attr.H := BodyH + Sides * WinQuerySysValue(hwnd_Desktop, sv_CyDlgFrame) +
        WinQuerySysValue(hwnd_Desktop, sv_CyTitleBar);
end;

procedure TDeskFrame.InitClientWindow;
begin
    ClientWnd := New(PBody, Init(@Self, nil));
end;

procedure TDeskApp.InitMainWindow;
begin
    MainWindow := New(PDeskFrame, Init);
end;

begin
    App.Init(AppTitle);
    App.Run;
    App.Done;
end.
