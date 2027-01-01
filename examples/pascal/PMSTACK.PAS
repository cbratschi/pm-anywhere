program PMStack;
{$PMTYPE PM}

{ PM Stack Probe 1.0. The push buttons are stock WC_BUTTON controls.
  Read each actual WM_COMMAND at its panel owner, independent of focus. }

uses
    PMApp, Strings, OS2Def, OS2PMApi;

const
    { Help belongs to the probe, outside the measured control IDs. }
    IdPurpose = 975;
    PurposeText = 'Compare overlapping push buttons and radio buttons. ' +
        'Hold down a button, drag out and release. ' +
        'Compare its bevel, command count and radio notifications.';

    AppTitle = 'PM Stack Probe 1.0';
    NoResource = 0;
    NoHandle = 0;
    NoResult = 0;
    NoSize = 0;
    IdPair = 101;
    IdBox = 102;
    IdCopper = 103;
    IdDenim = 104;
    IdEdge = 105;
    IdA = 111;
    IdB = 112;
    IdC = 113;
    IdD = 114;
    IdE = 115;
    IdRadio = 116;
    IdTopA = 201;
    IdLowA = 202;
    IdTopB = 203;
    IdLowB = 204;
    IdBlock = 205;
    IdEnable = 206;
    IdAlign = 207;
    IdPanels = 208;
    IdClear = 209;
    IdClose = 210;
    IdOrder = 301;
    IdCount = 302;
    IdMessage = 303;
    IdRadioCount = 304;
    IdAction = 305;
    IdPairTitle = 311;
    IdEdgeTitle = 312;
    IdHint = 320;

    { Lower-left PM client coordinates, in pels. }
    Origin = 0;
    Sides = 2;
    Edge = 8;
    Gap = 4;
    PageWidth = 596; { Preserve the measured client geometry, in PM pels. }
    ActionHeight = 26;
    ActionCount = IdClose - IdTopA + 1;
    ActionStep = (PageWidth + Gap) div (ActionCount + 1); { Include Help. }
    ActionWidth = ActionStep - Gap;
    ClientWidth = PageWidth + Sides * Edge;
    LineHeight = 19;
    MaxCaption = 100;
    ActionY = Edge + ActionHeight + Gap;
    RadioY = ActionY + LineHeight;
    MessageY = RadioY + LineHeight;
    CountY = MessageY + LineHeight;
    OrderY = CountY + LineHeight;
    BoxY = OrderY + LineHeight + Gap;
    BoxW = 338;
    BoxH = 128;
    PairY = BoxY + BoxH + Edge;
    PairH = 76;
    TitleY = PairY + PairH + Gap;
    ClientHeight = TitleY + LineHeight + Edge;
    HintX = Edge + BoxW + Edge;
    HintW = Edge + PageWidth - HintX;

    { Both buttons have the same size so Align can cover either one. }
    AX = 20;
    AY = 12;
    BX = 96;
    BY = 20;
    PairButtonW = 222;
    PairButtonH = 48;

    { The negative left edge of E falls in the empty gap beside its panel. }
    EdgeW = 148;
    EdgeX = Edge + PageWidth - EdgeW;
    Overhang = 96;
    EdgeInset = 12;
    EdgeButtonW = EdgeW + Overhang - EdgeInset;

    { C and D belong to different overlapping panels within the lower box. }
    PanelW = 230;
    PanelH = 108;
    PanelCX = 12;
    PanelCY = 6;
    PanelDX = 96;
    PanelDY = 14;
    Inset = 10;
    NestedW = PanelW - Sides * Inset;
    CopperY = 54;
    CopperH = 40;
    DenimY = 8;
    DenimH = 88;
    RadioX = 105;
    RadioBottom = 20;
    RadioW = 102;
    RadioH = 26;

type
    PStack = ^TStack;
    PPanel = ^TPanel;
    TPanel = object(TWindow)
        Host: PStack;
        Color: Long;

        constructor InitPanel(Owner: PWindowsObject; View: PStack; Id, X, Y, W, H, Fill: Long);
        function GetClassName: PChar; virtual;
        procedure Paint(PS: HPS; var Rect: RectL); virtual;
        procedure WMCommand(var Msg: TMessage); virtual wm_First + wm_Command;
        procedure WMControl(var Msg: TMessage); virtual wm_First + wm_Control;
    end;

    PPush = ^TPush;
    TPush = object(TButton)
        constructor InitPush(Owner: PWindowsObject; Id: Long; Text: PChar; X, Y, W, H: Long);
    end;

    PChoice = ^TChoice;
    TChoice = object(TRadioButton)
        constructor InitChoice(Owner: PWindowsObject);
    end;

    PAction = ^TAction;
    TAction = object(TButton)
        constructor InitAction(Owner: PWindowsObject; Id: Long; Text: PChar);
    end;

    PLine = ^TLine;
    TLine = object(TStatic)
        constructor InitLine(Owner: PWindowsObject; Id, Y: Long);
        procedure Display(Text: String);
    end;

    TStack = object(TWindow)
        Pair, Box, Copper, Denim: PPanel;
        A, B: PPush;
        Radio: PChoice;
        Order, Counts, MessageLine, RadioLine, Action: PLine;
        Commands: array[IdA..IdE] of Long;
        Total, Clicks: Long;
        Ready: Boolean;

        procedure SetupWindow; virtual;
        procedure Paint(PS: HPS; var Rect: RectL); virtual;
        function Chain(Panel: PPanel): String;
        procedure ShowState;
        procedure Clear;
        procedure Command(Owner: Long; var Msg: TMessage);
        function BlockFront: String;
        function Align: String;
        function Flip: String;
        procedure WMCommand(var Msg: TMessage); virtual wm_First + wm_Command;
        procedure WMPurpose(var Msg: TMessage); virtual wm_First + wm_Help;
    end;

    PStackFrame = ^TStackFrame;
    TStackFrame = object(TFrameWindow)
        constructor Init;
        procedure InitClientWindow; virtual;
    end;

    TStackApp = object(TApplication)
        procedure InitMainWindow; virtual;
    end;

var
    App: TStackApp;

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

constructor TPanel.InitPanel(Owner: PWindowsObject; View: PStack; Id, X, Y, W, H, Fill: Long);
begin
    inherited Init(Owner, nil);

    Host := View;
    Color := Fill;
    Attr.ID := Id;
    Attr.X := X;
    Attr.Y := Y;
    Attr.W := W;
    Attr.H := H;
    Attr.Style := Attr.Style or ws_ClipChildren or ws_ClipSiblings;
end;

function TPanel.GetClassName: PChar;
begin
    GetClassName := 'PM Stack Probe panel';
end;

procedure TPanel.Paint(PS: HPS; var Rect: RectL);
begin
    WinFillRect(PS, Rect, Color);
end;

procedure TPanel.WMCommand(var Msg: TMessage);
begin
    if Host^.Ready and (Msg.Param1Lo >= IdA) and (Msg.Param1Lo <= IdE) then
    begin
        Host^.Command(Attr.ID, Msg);

        Msg.Result := NoResult;
    end
    else
        inherited WMCommand(Msg);
end;

procedure TPanel.WMControl(var Msg: TMessage);
begin
    if Host^.Ready and (Msg.Param1Lo = IdRadio) then
    begin
        if Msg.Param1Hi = bn_Clicked then
        begin
            Inc(Host^.Clicks);
            Host^.ShowState;
        end;

        Msg.Result := NoResult;
    end
    else
        inherited WMControl(Msg);
end;

constructor TPush.InitPush(Owner: PWindowsObject; Id: Long; Text: PChar; X, Y, W, H: Long);
begin
    inherited Init(Owner, Id, Text, X, Y, W, H, False);
    DisableSubclass;

    Attr.Style := Attr.Style or ws_ClipSiblings;
end;

constructor TChoice.InitChoice(Owner: PWindowsObject);
begin
    inherited Init(Owner, IdRadio, 'Radio', RadioX, RadioBottom, RadioW, RadioH, nil);
    DisableSubclass;

    Attr.Style := Attr.Style or ws_Group or ws_ClipSiblings;
end;

constructor TAction.InitAction(Owner: PWindowsObject; Id: Long; Text: PChar);
begin
    inherited Init(
        Owner,
        Id,
        Text,
        Edge + (Id - IdTopA) * ActionStep,
        Edge,
        ActionWidth,
        ActionHeight,
        False
    );
end;

constructor TLine.InitLine(Owner: PWindowsObject; Id, Y: Long);
begin
    inherited Init(Owner, Id, nil, Edge, Y, PageWidth, LineHeight, MaxCaption);
end;

procedure TLine.Display(Text: String);
var
    Buffer: array[0..MaxCaption] of Char;
begin
    SetText(StrPCopy(Buffer, Copy(Text, 1, MaxCaption)));
end;

function TStack.Chain(Panel: PPanel): String;
var
    First: HWnd;

    function Name(W: HWnd): String;
    begin
        if W = A^.HWindow then
            Name := 'A'
        else if W = B^.HWindow then
            Name := 'B'
        else if W = Copper^.HWindow then
            Name := 'C'
        else if W = Denim^.HWindow then
            Name := 'D'
        else if W = NoHandle then
            Name := 'NULL'
        else
            Name := Num(W);
    end;

begin
    First := WinQueryWindow(Panel^.HWindow, qw_Top);

    if First = NoHandle then
        Chain := Name(First)
    else
        Chain := Name(First) + ' ' + Name(WinQueryWindow(First, qw_Next));
end;

procedure TStack.ShowState;
var
    I: Long;
    S: String;
begin
    Order^.Display(
        'QW_TOP / QW_NEXT    pair ' + Chain(Pair) +
            '    panels ' + Chain(Box) + '    enabled A B   ' + Flag(WinIsWindowEnabled(A^.HWindow)) +
            ' ' + Flag(WinIsWindowEnabled(B^.HWindow))
    );

    S := 'WM_COMMAND   total ' + Num(Total);

    for I := IdA to IdE do
        S := S + '     ' + Chr(Ord('A') + I - IdA) + ' ' + Num(Commands[I]);

    Counts^.Display(S);
    RadioLine^.Display(
        'WM_CONTROL    Radio BN_CLICKED ' + Num(Clicks) + '    checked ' + Num(Radio^.GetCheck)
    );
end;

procedure TStack.Clear;
var
    I: Long;
begin
    Total := 0;
    Clicks := 0;

    for I := IdA to IdE do
        Commands[I] := 0;

    MessageLine^.Display('Last command    none');
end;

procedure TStack.Command(Owner: Long; var Msg: TMessage);
begin
    Inc(Total);
    Inc(Commands[Msg.Param1Lo]);
    MessageLine^.Display(
        'Last command    owner ' + Num(Owner) + '    id ' + Num(Msg.Param1Lo) +
            '    source ' + Num(Msg.Param2Lo) + '    pointer ' + Num(Msg.Param2Hi)
    );
    ShowState;
end;

function TStack.BlockFront: String;
var
    W: HWnd;
begin
    W := WinQueryWindow(Pair^.HWindow, qw_Top);

    if W = A^.HWindow then
        BlockFront := 'Disable A   ' + Flag(A^.Disable)
    else if W = B^.HWindow then
        BlockFront := 'Disable B   ' + Flag(B^.Disable)
    else
        BlockFront := 'Unknown top handle   ' + Num(W);
end;

function TStack.Align: String;
var
    Pos: Swp;
    X, Y: Long;
begin
    if not WinQueryWindowPos(B^.HWindow, Pos) then
    begin
        Align := 'B position query failed';

        Exit;
    end;

    if (Pos.X = AX) and (Pos.Y = AY) then
    begin
        X := BX;
        Y := BY;
    end
    else
    begin
        X := AX;
        Y := AY;
    end;

    { PMApp has no child Move method. Keep the size and Z order unchanged. }
    Align := 'Move B to ' + Num(X) + ',' + Num(Y) +
        '   ' + Flag(WinSetWindowPos(B^.HWindow, NoHandle, X, Y, NoSize, NoSize, swp_Move));
end;

function TStack.Flip: String;
var
    W: HWnd;
begin
    W := WinQueryWindow(Box^.HWindow, qw_Top);

    if W = Copper^.HWindow then
        Flip := 'D panel top   ' + Flag(Denim^.SetZOrderTop)
    else if W = Denim^.HWindow then
        Flip := 'C panel top   ' + Flag(Copper^.SetZOrderTop)
    else
        Flip := 'Unknown panel handle   ' + Num(W);
end;

procedure TStack.WMCommand(var Msg: TMessage);
var
    S: String;
begin
    case Msg.Param1Lo of
        IdTopA:
            S := 'A top   ' + Flag(A^.SetZOrderTop);

        IdLowA:
            S := 'A bottom   ' + Flag(A^.SetZOrderBottom);

        IdTopB:
            S := 'B top   ' + Flag(B^.SetZOrderTop);

        IdLowB:
            S := 'B bottom   ' + Flag(B^.SetZOrderBottom);

        IdBlock:
            S := BlockFront;

        IdEnable:
            S := 'Enable A   ' + Flag(A^.Enable) + '    B   ' + Flag(B^.Enable);

        IdAlign:
            S := Align;

        IdPanels:
            S := Flip;

        IdClear:
            begin
                Clear;

                S := 'Cleared counters only';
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

    Action^.Display(S);
    ShowState;
end;

procedure TStack.WMPurpose(var Msg: TMessage);
begin
    if Msg.Param1Lo <> IdPurpose then
    begin
        DefWndProc(Msg);

        Exit;
    end;

    ShowMessage(HWindow, PurposeText, AppTitle);

    Msg.Result := NoResult;
end;

procedure TStack.SetupWindow;
var
    Clip: PPanel;
    Button: PPush;
    Tool: PAction;
    Text: PLine;
    Purpose: PHelpButton;

    procedure Hint(Row: Long; Caption: PChar);
    begin
        New(
            Text,
            Init(
                @Self,
                IdHint + Row,
                Caption,
                HintX,
                BoxY + BoxH - Row * LineHeight,
                HintW,
                LineHeight,
                MaxCaption
            )
        );
    end;

begin
    Ready := False;
    Pair := New(PPanel, InitPanel(@Self, @Self, IdPair, Edge, PairY, BoxW, PairH, clr_DarkCyan));
    A := New(PPush, InitPush(Pair, IdA, 'A Alpha', AX, AY, PairButtonW, PairButtonH));
    B := New(PPush, InitPush(Pair, IdB, 'B Bravo', BX, BY, PairButtonW, PairButtonH));
    Clip := New(PPanel, InitPanel(@Self, @Self, IdEdge, EdgeX, PairY, EdgeW, PairH, clr_DarkCyan));

    New(Button, InitPush(Clip, IdE, '++++++   E Edge', -Overhang, AY, EdgeButtonW, PairButtonH));

    Box := New(PPanel, InitPanel(@Self, @Self, IdBox, Edge, BoxY, BoxW, BoxH, sysclr_DialogBackground));
    Copper := New(PPanel, InitPanel(Box, @Self, IdCopper, PanelCX, PanelCY, PanelW, PanelH, clr_DarkGreen));

    New(Button, InitPush(Copper, IdC, 'C Copper', Inset, CopperY, NestedW, CopperH));

    Radio := New(PChoice, InitChoice(Copper));
    Denim := New(PPanel, InitPanel(Box, @Self, IdDenim, PanelDX, PanelDY, PanelW, PanelH, clr_DarkBlue));

    New(Button, InitPush(Denim, IdD, 'D Denim', Inset, DenimY, NestedW, DenimH));

    Order := New(PLine, InitLine(@Self, IdOrder, OrderY));
    Counts := New(PLine, InitLine(@Self, IdCount, CountY));
    MessageLine := New(PLine, InitLine(@Self, IdMessage, MessageY));
    RadioLine := New(PLine, InitLine(@Self, IdRadioCount, RadioY));
    Action := New(PLine, InitLine(@Self, IdAction, ActionY));

    New(
        Text,
        Init(@Self, IdPairTitle, 'Sibling buttons A and B', Edge, TitleY, BoxW, LineHeight, MaxCaption)
    );
    New(
        Text,
        Init(
            @Self,
            IdEdgeTitle,
            'E has six plus signs at the left',
            HintX,
            TitleY,
            HintW,
            LineHeight,
            MaxCaption
        )
    );
    Hint(1, 'A and B share one parent.');
    Hint(2, 'Block disables the front one.');
    Hint(3, 'Align toggles full overlap.');
    Hint(4, 'Panels swaps C and D parents.');
    Hint(5, 'Radio belongs to the C panel.');
    Hint(6, 'Clear resets the counts only.');
    New(Tool, InitAction(@Self, IdTopA, 'A top'));
    New(Tool, InitAction(@Self, IdLowA, 'A low'));
    New(Tool, InitAction(@Self, IdTopB, 'B top'));
    New(Tool, InitAction(@Self, IdLowB, 'B low'));
    New(Tool, InitAction(@Self, IdBlock, 'Block'));
    New(Tool, InitAction(@Self, IdEnable, 'Enable'));
    New(Tool, InitAction(@Self, IdAlign, 'Align'));
    New(Tool, InitAction(@Self, IdPanels, 'Panels'));
    New(Tool, InitAction(@Self, IdClear, 'Clear'));
    New(Tool, InitAction(@Self, IdClose, 'Close'));
    New(
        Purpose,
        Init(@Self, IdPurpose, '~Help', Edge + ActionCount * ActionStep, Edge, ActionWidth, ActionHeight)
    );
    inherited SetupWindow;
    Clear;
    Action^.Display('Click the overlap and the exposed ends. Compare the counts.');

    Ready := True;

    ShowState;
end;

procedure TStack.Paint(PS: HPS; var Rect: RectL);
begin
    WinFillRect(PS, Rect, sysclr_DialogBackground);
end;

constructor TStackFrame.Init;
begin
    inherited Init(nil, AppTitle);

    Attr.ID := NoResource;
    flCreate := fcf_TitleBar or fcf_SysMenu or fcf_DlgBorder;
    Attr.X := Origin;
    Attr.Y := Origin;
    Attr.W := ClientWidth + Sides * WinQuerySysValue(hwnd_Desktop, sv_CxDlgFrame);
    Attr.H := ClientHeight + Sides * WinQuerySysValue(hwnd_Desktop, sv_CyDlgFrame) +
        WinQuerySysValue(hwnd_Desktop, sv_CyTitleBar);
end;

procedure TStackFrame.InitClientWindow;
begin
    ClientWnd := New(PStack, Init(@Self, nil));
end;

procedure TStackApp.InitMainWindow;
begin
    MainWindow := New(PStackFrame, Init);
end;

begin
    App.Init(AppTitle);
    App.Run;
    App.Done;
end.
