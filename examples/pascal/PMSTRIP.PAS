program PMStrip;
{$PMTYPE PM}

{ PM Strip Probe 1.0. PMApp calls Format for both frame controls from
  WM_FORMATFRAME. Only the client has buttons. All fields are WC_ENTRYFIELD. }

uses
    PMApp, Strings, OS2Def, OS2PMApi;

const
    { Help belongs to the probe, outside the measured control IDs. }
    IdPurpose = 975;
    HelpHandled = 0; { WM_HELP has no return data. }
    PurposeText = 'Compare entries in a frame strip and its client. ' +
        'Move B between parents, hide and show the strips, then read all four values.';

    AppTitle = 'PM Strip Probe 1.0';
    NoResource = 0;
    NoHandle = 0;
    NoSize = 0;
    NullTerminated = -1;
    NoFillColor = 0;
    EntryLimit = 90;
    Preview = 42;
    MaxCaption = 100;

    { Window IDs deliberately have no relationship to field order. }
    IdTopStrip = 345;
    IdLeftStrip = 364;
    IdGroup = 631;
    IdA = 143;
    IdB = 917;
    IdC = 251;
    IdD = 742;
    IdRead = 211;
    IdTop = 212;
    IdLeft = 213;
    IdMove = 214;
    IdParent = 215;
    IdClose = 216;
    IdLabelA = 310;
    IdLabelB = 311;
    IdLabelC = 312;
    IdLabelD = 313;
    IdGuide = 314;
    IdReading = 401;
    ClientRow = 1;
    GroupRow = 2;
    RowA = 3;
    RowB = 4;
    RowC = 5;
    RowD = 6;
    Readouts = RowD;

    { OS/2 pels relative to each parent's lower left corner. }
    Origin = 0;
    Sides = 2;
    BodyWidth = 546;
    BodyHeight = 312;
    RailWidth = 112;
    TopHeight = 58;
    FullWidth = BodyWidth + RailWidth;
    FullHeight = BodyHeight + TopHeight;
    Edge = 10;
    Gap = 6;
    LineH = 20;
    EntryW = 182;
    EntryH = 24;
    EntryX = 70;
    OtherX = 320;
    EntryY = 252;
    TopY = (TopHeight - EntryH) div 2;
    GroupW = 222;
    GroupH = 42;
    GroupX = 262;
    GroupAltX = BodyWidth - GroupW - Edge;
    GroupY = (TopHeight - GroupH) div 2;
    GroupBodyY = 190;
    GroupFieldX = 30;
    GroupFieldY = (GroupH - EntryH) div 2;
    CaptionLift = (EntryH - LineH) div 2;
    ButtonH = 26;
    ActionCount = IdClose - IdRead + 1;
    ButtonStep = (BodyWidth - Sides * Edge + Gap) div (ActionCount + 1); { Include Help. }
    ButtonW = ButtonStep - Gap;
    ReadoutY = Edge + ButtonH + 2 * Gap;
    RailTextY = BodyHeight - Edge - LineH;

type
    PValue = ^TValue;
    TValue = object(TEntryField)
        constructor InitValue(Owner: PWindowsObject; Id: Long; Caption: PChar; X, Y: Long);
        function Reading: String;
    end;

    PLine = ^TLine;
    TLine = object(TStatic)
        procedure Display(Text: String);
    end;

    PAction = ^TAction;
    TAction = object(TButton)
        constructor InitAction(Owner: PWindowsObject; Id: Long; Caption: PChar);
    end;

    PGroup = ^TGroup;
    TGroup = object(TWindow)
        B: PValue;

        constructor InitGroup(Owner: PWindowsObject);
        function GetClassName: PChar; virtual;
        procedure Paint(PS: HPS; var Rect: RectL); virtual;
        procedure Relocate(Dest: PWindowsObject; X, Y: Long);
    end;

    PEdge = ^TEdge;
    TEdge = object(TFrameControl)
        IsTop, Expanded: Bool;
        A: PValue;
        Group: PGroup;

        constructor InitEdge(Owner: PWindowsObject; Id: Long);
        function GetClassName: PChar; virtual;
        function Format(
            Param: Pointer;
            Items: SmallWord;
            Client, Control: PSwp;
            ClientRect: PRectL
        ): Bool; virtual;
        function CalcFrameRect(Rect: PRectL; IsFrame: Bool): Bool; virtual;
        function GetMinWidth: Long; virtual;
        function GetMinHeight: Long; virtual;
        procedure Toggle;
        procedure Paint(PS: HPS; var Rect: RectL); virtual;
    end;

    PBody = ^TBody;
    TBody = object(TWindow)
        Upper, Rail: PEdge;
        C, D: PValue;
        Rows: array[1..Readouts] of PLine;
        Reads: Long;

        procedure SetupWindow; virtual;
        procedure Paint(PS: HPS; var Rect: RectL); virtual;
        procedure ReadValues;
        procedure ChangeGroup(Reparent: Bool);
        procedure WMCommand(var Msg: TMessage); virtual wm_First + wm_Command;
        procedure WMPurpose(var Msg: TMessage); virtual wm_First + wm_Help;
    end;

    PStripFrame = ^TStripFrame;
    TStripFrame = object(TFrameWindow)
        constructor Init;
        procedure InitClientWindow; virtual;
    end;

    TStripApp = object(TApplication)
        procedure InitMainWindow; virtual;
    end;

var
    App: TStripApp;

function Num(Value: Long): String;
var
    S: String;
begin
    Str(Value, S);

    Num := S;
end;

constructor TValue.InitValue(Owner: PWindowsObject; Id: Long; Caption: PChar; X, Y: Long);
begin
    inherited Init(Owner, Id, Caption, X, Y, EntryW, EntryH, EntryLimit);
end;

function TValue.Reading: String;
var
    Text: array[0..EntryLimit] of Char;
begin
    Text[0] := #0;

    GetText(Text, SizeOf(Text));

    Reading := System.Copy(StrPas(Text), 1, Preview);
end;

procedure TLine.Display(Text: String);
var
    Buffer: array[0..MaxCaption] of Char;
begin
    SetText(StrPCopy(Buffer, Copy(Text, 1, MaxCaption)));
end;

constructor TAction.InitAction(Owner: PWindowsObject; Id: Long; Caption: PChar);
begin
    inherited Init(Owner, Id, Caption, Edge + (Id - IdRead) * ButtonStep, Edge, ButtonW, ButtonH, False);

    if Id = IdRead then
        Attr.Style := Attr.Style or bs_NoPointerFocus;
end;

constructor TGroup.InitGroup(Owner: PWindowsObject);
var
    LabelB: PLine;
begin
    inherited Init(Owner, nil);

    Attr.ID := IdGroup;
    Attr.X := GroupX;
    Attr.Y := GroupY;
    Attr.W := GroupW;
    Attr.H := GroupH;
    Attr.Style := Attr.Style or ws_ClipChildren;

    New(
        LabelB,
        Init(
            @Self,
            IdLabelB,
            'B',
            Edge,
            GroupFieldY + CaptionLift,
            GroupFieldX - Edge - Gap,
            LineH,
            MaxCaption
        )
    );

    B := New(PValue, InitValue(@Self, IdB, 'nested beta', GroupFieldX, GroupFieldY));
end;

function TGroup.GetClassName: PChar;
begin
    GetClassName := 'Value group';
end;

procedure TGroup.Paint(PS: HPS; var Rect: RectL);
begin
    WinFillRect(PS, Rect, sysclr_DialogBackground);
end;

procedure TGroup.Relocate(Dest: PWindowsObject; X, Y: Long);
begin
    { WinSetParent leaves the PM owner unchanged. Keep the PMApp child list
      in step with the parent so disposal follows the actual window tree. }
    if Dest <> Parent then
    begin
        if not WinSetParent(HWindow, Dest^.HWindow, True) then
            Exit;

        Parent^.RemoveChild(@Self);

        Parent := Dest;

        Parent^.AddChild(@Self);
    end;

    WinSetWindowPos(HWindow, NoHandle, X, Y, NoSize, NoSize, swp_Move);
end;

constructor TEdge.InitEdge(Owner: PWindowsObject; Id: Long);
var
    LabelA: PLine;
begin
    inherited Init(Owner, nil);

    Attr.ID := Id;
    Attr.Style := Attr.Style or ws_ClipChildren;
    IsTop := Id = IdTopStrip;
    Expanded := True;
    Attr.X := Origin;

    if IsTop then
    begin
        Attr.Y := BodyHeight;
        Attr.W := FullWidth;
        Attr.H := TopHeight;

        New(
            LabelA,
            Init(@Self, IdLabelA, 'Top A', Edge, TopY + CaptionLift, EntryX - Edge - Gap, LineH, MaxCaption)
        );

        A := New(PValue, InitValue(@Self, IdA, 'top alpha', EntryX, TopY));
        Group := New(PGroup, InitGroup(@Self));
    end
    else
    begin
        Attr.Y := Origin;
        Attr.W := RailWidth;
        Attr.H := BodyHeight;
    end;
end;

function TEdge.GetClassName: PChar;
begin
    GetClassName := 'Frame edge';
end;

function TEdge.Format(Param: Pointer; Items: SmallWord; Client, Control: PSwp; ClientRect: PRectL): Bool;
begin
    Format := False;

    if not Expanded or (HWindow = NoHandle) or (Client = nil) or (Control = nil) then
        Exit;

    inherited Format(Param, Items, Client, Control, ClientRect);

    Control^.Wnd := HWindow;
    Control^.Fl := swp_Move or swp_Size;
    Control^.X := Client^.X;

    if IsTop then
    begin
        Dec(Client^.cY, TopHeight);

        Control^.Y := Client^.Y + Client^.cY;
        Control^.cX := Client^.cX;
        Control^.cY := TopHeight;

        if ClientRect <> nil then
            Dec(ClientRect^.yTop, TopHeight);
    end
    else
    begin
        Control^.Y := Client^.Y;
        Control^.cX := RailWidth;
        Control^.cY := Client^.cY;

        Inc(Client^.X, RailWidth);
        Dec(Client^.cX, RailWidth);

        if ClientRect <> nil then
            Inc(ClientRect^.xLeft, RailWidth);
    end;

    Format := True;
end;

function TEdge.CalcFrameRect(Rect: PRectL; IsFrame: Bool): Bool;
begin
    CalcFrameRect := Expanded and (Rect <> nil);

    if not Expanded or (Rect = nil) then
        Exit;

    if IsTop then
    begin
        if IsFrame then
            Inc(Rect^.yTop, TopHeight)
        else
            Dec(Rect^.yTop, TopHeight);
    end
    else
    begin
        if IsFrame then
            Dec(Rect^.xLeft, RailWidth)
        else
            Inc(Rect^.xLeft, RailWidth);
    end;
end;

function TEdge.GetMinWidth: Long;
begin
    if Expanded and not IsTop then
        GetMinWidth := RailWidth
    else
        GetMinWidth := NoSize;
end;

function TEdge.GetMinHeight: Long;
begin
    if Expanded and IsTop then
        GetMinHeight := TopHeight
    else
        GetMinHeight := NoSize;
end;

procedure TEdge.Toggle;
begin
    Expanded := not Expanded;

    ShowWindow(Expanded);
end;

procedure TEdge.Paint(PS: HPS; var Rect: RectL);
var
    R: RectL;
begin
    if IsTop then
        WinFillRect(PS, Rect, sysclr_DialogBackground)
    else
    begin
        WinFillRect(PS, Rect, clr_DarkCyan);

        R.xLeft := Edge;
        R.xRight := RailWidth - Edge;
        R.yBottom := RailTextY;
        R.yTop := RailTextY + LineH;

        WinDrawText(PS, NullTerminated, 'Left sibling', R, clr_White, NoFillColor, dt_Left or dt_Bottom);
    end;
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
    I: Long;
    Info: PLine;
    Action: PAction;
    Purpose: PHelpButton;
begin
    Reads := 0;

    New(
        Info,
        Init(
            @Self,
            IdGuide,
            'Client fields C and D   /   Read samples all four entries',
            Edge,
            BodyHeight - Edge - LineH,
            BodyWidth - 2 * Edge,
            LineH,
            MaxCaption
        )
    );
    New(
        Info,
        Init(@Self, IdLabelC, 'Body C', Edge, EntryY + CaptionLift, EntryX - Edge - Gap, LineH, MaxCaption)
    );
    New(
        Info,
        Init(
            @Self,
            IdLabelD,
            'Body D',
            OtherX - EntryX + Edge,
            EntryY + CaptionLift,
            EntryX - Edge - Gap,
            LineH,
            MaxCaption
        )
    );

    C := New(PValue, InitValue(@Self, IdC, 'body gamma', EntryX, EntryY));
    D := New(PValue, InitValue(@Self, IdD, 'body delta', OtherX, EntryY));

    for I := 1 to Readouts do
        Rows[I] := New(
            PLine,
            Init(
                @Self,
                IdReading + I - 1,
                nil,
                Edge,
                ReadoutY + (Readouts - I) * LineH,
                BodyWidth - 2 * Edge,
                LineH,
                MaxCaption
            )
        );

    New(Action, InitAction(@Self, IdRead, 'Read'));
    New(Action, InitAction(@Self, IdTop, 'Top'));
    New(Action, InitAction(@Self, IdLeft, 'Left'));
    New(Action, InitAction(@Self, IdMove, 'Move B'));
    New(Action, InitAction(@Self, IdParent, 'Parent B'));
    New(Action, InitAction(@Self, IdClose, 'Close'));
    New(Purpose, Init(@Self, IdPurpose, '~Help', Edge + ActionCount * ButtonStep, Edge, ButtonW, ButtonH));
    inherited SetupWindow;
end;

procedure TBody.Paint(PS: HPS; var Rect: RectL);
begin
    WinFillRect(PS, Rect, sysclr_DialogBackground);
end;

procedure TBody.ReadValues;
var
    Pos: Swp;
    S: String;
    W: HWnd;
begin
    Inc(Reads);

    S := 'Read ' + Num(Reads) + '    Client';

    if WinQueryWindowPos(HWindow, Pos) then
        S := S + '   x ' + Num(Pos.X) + '   y ' + Num(Pos.Y) +
            '   width ' + Num(Pos.cX) + '   height ' + Num(Pos.cY);

    Rows[ClientRow]^.Display(S);

    W := WinQueryWindow(Upper^.Group^.HWindow, qw_Parent);
    S := 'B group parent   ';

    if W = Upper^.HWindow then
        S := S + 'top'
    else if W = HWindow then
        S := S + 'client'
    else
        S := S + Num(W);

    if WinQueryWindowPos(Upper^.Group^.HWindow, Pos) then
        S := S + '   x ' + Num(Pos.X) + '   y ' + Num(Pos.Y);

    Rows[GroupRow]^.Display(S);
    Rows[RowA]^.Display('A   ' + Upper^.A^.Reading);
    Rows[RowB]^.Display('B   ' + Upper^.Group^.B^.Reading);
    Rows[RowC]^.Display('C   ' + C^.Reading);
    Rows[RowD]^.Display('D   ' + D^.Reading);
end;

procedure TBody.ChangeGroup(Reparent: Bool);
var
    Pos: Swp;
    Dest: PWindowsObject;
    X, Y: Long;
begin
    if not WinQueryWindowPos(Upper^.Group^.HWindow, Pos) then
        Exit;

    X := Pos.X;
    Dest := Upper^.Group^.Parent;

    if Reparent then
    begin
        if Dest = Upper then
            Dest := @Self
        else
            Dest := Upper;
    end
    else if X = GroupX then
        X := GroupAltX
    else
        X := GroupX;

    if Dest = Upper then
        Y := GroupY
    else
        Y := GroupBodyY;

    Upper^.Group^.Relocate(Dest, X, Y);
end;

procedure TBody.WMCommand(var Msg: TMessage);
begin
    case Msg.Param1Lo of
        IdRead:
            ReadValues;

        IdTop:
            Upper^.Toggle;

        IdLeft:
            Rail^.Toggle;

        IdMove:
            ChangeGroup(False);

        IdParent:
            ChangeGroup(True);

        IdClose:
            Application^.Quit(True);

        else
            begin
                inherited WMCommand(Msg);

                Exit;
            end;
    end;
end;

constructor TStripFrame.Init;
begin
    inherited Init(nil, AppTitle);

    Attr.ID := NoResource;
    flCreate := fcf_TitleBar or fcf_SysMenu or fcf_DlgBorder;
    Attr.X := Origin;
    Attr.Y := Origin;
    Attr.W := FullWidth + Sides * WinQuerySysValue(hwnd_Desktop, sv_CxDlgFrame);
    Attr.H := FullHeight + Sides * WinQuerySysValue(hwnd_Desktop, sv_CyDlgFrame) +
        WinQuerySysValue(hwnd_Desktop, sv_CyTitleBar);
    PBody(ClientWnd)^.Upper := New(PEdge, InitEdge(@Self, IdTopStrip));
    PBody(ClientWnd)^.Rail := New(PEdge, InitEdge(@Self, IdLeftStrip));
end;

procedure TStripFrame.InitClientWindow;
begin
    ClientWnd := New(PBody, Init(@Self, nil));
    ClientWnd^.Attr.Style := ClientWnd^.Attr.Style or ws_ClipChildren;
end;

procedure TStripApp.InitMainWindow;
begin
    MainWindow := New(PStripFrame, Init);
end;

begin
    App.Init(AppTitle);
    App.Run;
    App.Done;
end.
