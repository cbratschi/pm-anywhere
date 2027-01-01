program PMTrace;
{$PMTYPE PM}

{ PM Input Trace 1.0. Observe only messages for this program's own
  controls and queue. The numbered rows wrap without writing a file. }

uses
    PMApp, Strings, OS2Def, OS2PMApi;

const
    { Help belongs to the probe, outside the measured control IDs. }
    IdPurpose = 975;
    PurposeText = 'Trace focus, mouse capture and message order. ' +
        'Drag in the blank area with capture off and on. ' +
        'Compare the numbered messages before the list wraps.';

    AppTitle = 'PM Input Trace 1.0';
    NoHandle = 0;
    NoResource = 0;
    AnyMessage = 0;
    NoParameter = 0;
    Handled = 0;
    TagA = wm_User + 1; { Posted at the beginning of a pad drag. }
    TagB = wm_User + 2; { Posted at its end, at the new pointer position. }

    IdCapture = 101;
    IdQueue = 102;
    IdRadioA = 103;
    IdRadioB = 104;
    IdTarget = 105;
    IdButtons = 106;
    IdReset = 107;
    IdClose = 108;
    IdHint = 109;
    IdCounts = 110;
    IdLegend = 111;
    IdFirstLine = 120;

    { PM client pels. The empty band below the controls belongs to the
      client itself. A nonzero frame origin separates local and desktop x,y. }
    FrameX = 8;
    FrameY = 20;
    FrameSides = 2;
    Edge = 8;
    Gap = 6;
    LabelHeight = 17;
    ButtonHeight = 26;
    DragHeight = 76;
    ToggleWidth = 84;
    RadioWidth = 58;
    CaptureX = Edge;
    QueueX = CaptureX + ToggleWidth + Gap;
    RadioX = QueueX + ToggleWidth + Gap;
    NextRadioX = RadioX + RadioWidth + Gap;
    TargetX = NextRadioX + RadioWidth + Gap;
    ClientWidth = 622; { Preserve the trace and capture area in PM pels. }
    ButtonCount = IdClose - IdTarget + 1;
    ButtonWidth = (ClientWidth - Edge - TargetX + Gap) div (ButtonCount + 1) - Gap;
    TestX = TargetX + ButtonWidth + Gap;
    ResetX = TestX + ButtonWidth + Gap;
    CloseX = ResetX + ButtonWidth + Gap;
    HelpX = CloseX + ButtonWidth + Gap;
    TextWidth = ClientWidth - 2 * Edge;
    RowCount = 14;
    MaxCaption = 160;
    CountsY = Edge + RowCount * LabelHeight;
    LegendY = CountsY + LabelHeight;
    PadBottom = LegendY + LabelHeight;
    HintY = PadBottom + DragHeight;
    ControlsY = HintY + LabelHeight + Gap;
    ClientHeight = ControlsY + ButtonHeight + Edge;

type
    PTraceLine = ^TTraceLine;
    TTraceLine = object(TStatic)
        procedure WriteLine(Text: String);
    end;

    PTraceCheck = ^TTraceCheck;
    TTraceCheck = object(TCheckBox)
        procedure DefWndProc(var Msg: TMessage); virtual;
    end;

    PTraceRadio = ^TTraceRadio;
    TTraceRadio = object(TRadioButton)
        procedure DefWndProc(var Msg: TMessage); virtual;
    end;

    PTraceButton = ^TTraceButton;
    TTraceButton = object(TButton)
        procedure DefWndProc(var Msg: TMessage); virtual;
    end;

    PTraceView = ^TTraceView;
    TTraceView = object(TWindow)
        CaptureBox, QueueBox: PTraceCheck;
        RadioA, RadioB: PTraceRadio;
        Target: PTraceButton;
        Counts: PTraceLine;
        Rows: array[1..RowCount] of PTraceLine;
        Serial, Downs, Starts, Moves, Ends, Ups, AfterUp: Long;
        PadTop: Long;
        Held, OwnCapture, Probe: Boolean;

        procedure SetupWindow; virtual;
        procedure PlaceHeader;
        procedure SizeChanged(OldW, OldH: LongInt); virtual;
        procedure Paint(PS: HPS; var Rect: RectL); virtual;
        procedure ResetLog;
        procedure ShowCounts;
        procedure Log(Text: String);
        function NameOf(Window: HWnd): String;
        function State: String;
        procedure Sample(Action: String; var Q: QMsg; Found: Bool);
        procedure Marker(Tag: ULong);
        procedure Input(var Msg: TMessage; Source: String);
        procedure TrackPad(var Msg: TMessage);
        procedure TestButtons;
        procedure DropCapture;
        procedure DefWndProc(var Msg: TMessage); virtual;
        procedure WMControl(var Msg: TMessage); virtual wm_First + wm_Control;
        procedure WMCommand(var Msg: TMessage); virtual wm_First + wm_Command;
        procedure WMDestroy(var Msg: TMessage); virtual wm_First + wm_Destroy;
        procedure WMPurpose(var Msg: TMessage); virtual wm_First + wm_Help;
    end;

    PTraceFrame = ^TTraceFrame;
    TTraceFrame = object(TFrameWindow)
        constructor Init;
        procedure InitClientWindow; virtual;
    end;

    TTraceApp = object(TApplication)
        procedure InitMainWindow; virtual;
        procedure MessageLoop; virtual;
    end;

var
    App: TTraceApp;
    View: PTraceView;
    Current: QMsg;
    InDispatch: Boolean;

function Number(Value: Long): String;
var
    Text: String;
begin
    Str(Value, Text);

    Number := Text;
end;

{ MPARAM and ULONG are exactly 32 bits, even on a 64-bit host. }
function Hex32(Value: ULong): String;
const
    Nibble = 4;
    Mask = $F;
    Width = 8;
    Digits: String[Mask + 1] = '0123456789ABCDEF';

var
    I: Long;
    Text: String;
begin
    Text := '';

    for I := 1 to Width do
    begin
        Text := Digits[1 + (Value and Mask)] + Text;
        Value := Value shr Nibble;
    end;

    Hex32 := Text;
end;

function Flag(Value: Bool): String;
begin
    if Value then
        Flag := '1'
    else
        Flag := '0';
end;

function XY(Point: PointL): String;
begin
    XY := Number(Point.X) + ',' + Number(Point.Y);
end;

procedure TTraceLine.WriteLine(Text: String);
var
    Buffer: array[0..MaxCaption] of Char;
begin
    SetText(StrPCopy(Buffer, Copy(Text, 1, MaxCaption)));
end;

procedure TTraceView.Log(Text: String);
begin
    Inc(Serial);
    Rows[1 + (Serial - 1) mod RowCount]^.WriteLine(Number(Serial) + '   ' + Text);
end;

procedure TTraceView.ShowCounts;
begin
    Counts^.WriteLine(
        'Pad: down ' + Number(Downs) + '    start ' + Number(Starts) +
            '    held moves ' + Number(Moves) + '    end ' + Number(Ends) +
            '    up ' + Number(Ups) + '    moves after up ' + Number(AfterUp)
    );
end;

procedure TTraceView.ResetLog;
var
    I: Long;
begin
    Held := False;
    Probe := False;
    Serial := 0;
    Downs := 0;
    Starts := 0;
    Moves := 0;
    Ends := 0;
    Ups := 0;
    AfterUp := 0;

    for I := 1 to RowCount do
        Rows[I]^.WriteLine('');

    ShowCounts;
end;

function TTraceView.NameOf(Window: HWnd): String;
var
    Child: PWindowsObject;
    I: Long;
begin
    if Window = NoHandle then
        NameOf := '-'
    else if Window = HWindow then
        NameOf := 'Pad'
    else
    begin
        Child := ChildList;

        for I := 1 to ChildNr do
        begin
            if Child^.HWindow = Window then
            begin
                NameOf := Number(Child^.GetID);

                Exit;
            end;

            Child := Child^.Next;
        end;

        NameOf := '$' + Hex32(Window);
    end;
end;

function TTraceView.State: String;
begin
    State := '   C=' + NameOf(WinQueryCapture(hwnd_Desktop)) + ' F=' + NameOf(WinQueryFocus(hwnd_Desktop));
end;

{ Compare the retrieved queue snapshot with the PM query APIs before
  touching any output controls. Failed peeks have no valid QMSG fields. }
procedure TTraceView.Sample(Action: String; var Q: QMsg; Found: Bool);
var
    LastPoint, LivePoint: PointL;
    Stamp: ULong;
    Last, Live, Text: String;
begin
    Stamp := WinQueryMsgTime(HAnchor);

    if WinQueryMsgPos(HAnchor, LastPoint) then
        Last := XY(LastPoint)
    else
        Last := '?';

    if WinQueryPointerPos(hwnd_Desktop, LivePoint) then
        Live := XY(LivePoint)
    else
        Live := '?';

    Text := Action;

    if not Found then
        Text := Text + ' empty'
    else
    begin
        if Q.Msg = TagA then
            Text := Text + ' A'
        else if Q.Msg = TagB then
            Text := Text + ' B'
        else
            Text := Text + ' other ' + Hex32(Q.Msg);

        Text := Text + ' Q=' + Hex32(Q.Time) + '@' + XY(Q.ptl);
    end;

    Log(Text + ' M=' + Hex32(Stamp) + '@' + Last + ' P=' + Live + State);
end;

{ A is left for the normal WinGetMsg loop. Remove B only when the
  nonremoving peek found our own B, never an unrelated pending message. }
procedure TTraceView.Marker(Tag: ULong);
var
    Q: QMsg;
    Found: Bool;
begin
    if not WinPostMsg(HWindow, Tag, NoParameter, NoParameter) then
    begin
        Log('Post failed: ' + Hex32(Tag));

        Exit;
    end;

    Found := WinPeekMsg(HAnchor, Q, HWindow, Tag, Tag, pm_NoRemove);

    Sample('Peek', Q, Found);

    if (Tag <> TagB) or not Found then
        Exit;

    if (Q.hwnd <> HWindow) or (Q.Msg <> TagB) then
        Exit;

    Found := WinPeekMsg(HAnchor, Q, HWindow, TagB, TagB, pm_Remove);

    Sample('Remove', Q, Found);

    Found := WinPeekMsg(HAnchor, Q, HWindow, TagB, TagB, pm_NoRemove);

    Sample('After', Q, Found);
end;

procedure TTraceView.DropCapture;
var
    Released: Bool;
begin
    if OwnCapture and (WinQueryCapture(hwnd_Desktop) = HWindow) then
    begin
        Released := WinSetCapture(hwnd_Desktop, NoHandle);

        if View <> nil then
            Log('Release=' + Flag(Released) + State);
    end;

    OwnCapture := False;
    Held := False;
end;

procedure TTraceView.Input(var Msg: TMessage; Source: String);
var
    Event, Data: String;
    Pad: Boolean;
begin
    Pad := Msg.Receiver = HWindow;

    case Msg.Message of
        wm_Button1Down:
            Event := 'Down';

        wm_Button1Up:
            Event := 'Up';

        wm_Button1MotionStart:
            Event := 'Start';

        wm_Button1MotionEnd:
            Event := 'End';

        wm_Button1Click:
            Event := 'Click';

        wm_Button1DblClk:
            Event := 'Double';

        wm_MouseMove:
            begin
                if not Pad then
                    Exit;

                if Held then
                    Inc(Moves)
                else if Ups > 0 then
                    Inc(AfterUp)
                else
                    Exit;

                ShowCounts;

                if not Held and (AfterUp > 1) then
                    Exit;

                Event := 'Move';
            end;

        wm_Char:
            Event := 'Char';

        wm_SetFocus:
            Event := 'SetFocus';

        wm_FocusChange:
            Event := 'FocusChange';

        else
            Exit;
    end;

    if Msg.Message in [wm_Char, wm_SetFocus, wm_FocusChange] then
        Data := Hex32(Msg.Param1)
    else
        Data := Number(Msg.Param1LoInt) + ',' + Number(Msg.Param1HiInt);

    Data := Data + ' ' + Hex32(Msg.Param2);

    if Source = 'Q' then
        Data := Data + ' Q=' + Hex32(Current.Time) + '@' + XY(Current.ptl);

    Log(Source + ' ' + Event + ' ' + NameOf(Msg.Receiver) + ' ' + Data + State);

    if not Pad and Held and (Msg.Message = wm_Button1Up) then
    begin
        Probe := False;
        Held := False;
    end;
end;

{ Only act on a press or release delivered to the pad's own procedure.
  Merely reading a queue item must not claim or release mouse capture. }
procedure TTraceView.TrackPad(var Msg: TMessage);
begin
    case Msg.Message of
        wm_Button1Down:
            begin
                Inc(Downs);

                Held := True;

                if (Msg.Param1HiInt < PadBottom) or (Msg.Param1HiInt >= PadTop) then
                begin
                    ShowCounts;

                    Exit;
                end;

                if (CaptureBox^.GetCheck = bf_Checked) and (WinQueryCapture(hwnd_Desktop) = NoHandle) then
                begin
                    OwnCapture := WinSetCapture(hwnd_Desktop, HWindow);

                    Log('Capture=' + Flag(OwnCapture) + State);
                end;

                Probe := QueueBox^.GetCheck = bf_Checked;

                if Probe then
                    Marker(TagA);
            end;

        wm_Button1MotionStart:
            Inc(Starts);

        wm_Button1MotionEnd:
            Inc(Ends);

        wm_Button1Up:
            begin
                Inc(Ups);

                if Probe then
                    Marker(TagB);

                Probe := False;

                DropCapture;
            end;

        else
            Exit;
    end;

    ShowCounts;
end;

{ PM can also deliver a message synchronously. Exclude the same queue
  item already recorded at WinGetMsg, preserving calls to a new receiver. }
procedure Observe(var Msg: TMessage);
begin
    if View = nil then
        Exit;

    if InDispatch and
        (Current.hwnd = Msg.Receiver) and
        (Current.Msg = Msg.Message) and
        (Current.mp1 = Msg.Param1) and
        (Current.mp2 = Msg.Param2) then
        Exit;

    View^.Input(Msg, 'S');
end;

procedure TTraceCheck.DefWndProc(var Msg: TMessage);
begin
    Observe(Msg);
    inherited DefWndProc(Msg);
end;

procedure TTraceRadio.DefWndProc(var Msg: TMessage);
begin
    Observe(Msg);
    inherited DefWndProc(Msg);
end;

procedure TTraceButton.DefWndProc(var Msg: TMessage);
begin
    Observe(Msg);
    inherited DefWndProc(Msg);
end;

procedure TTraceView.DefWndProc(var Msg: TMessage);
begin
    Observe(Msg);

    if (View <> nil) and (Msg.Receiver = HWindow) then
        TrackPad(Msg);

    inherited DefWndProc(Msg);
end;

procedure TTraceView.TestButtons;
var
    Before, SetOn, During, HiliteRestore, DefaultOn, DefaultOff: Bool;
begin
    Before := Target^.GetHilite;
    SetOn := Target^.SetHilite(True);
    During := Target^.GetHilite;
    HiliteRestore := Target^.SetHilite(Before);

    Log(
        'Target Hilite query=' + Flag(Before) + ' set=' + Flag(SetOn) +
            ' query=' + Flag(During) + ' restore=' + Flag(HiliteRestore) +
            ' query=' + Flag(Target^.GetHilite)
    );

    DefaultOn := Target^.SetDefault(True);
    DefaultOff := Target^.SetDefault(False);

    Log(
        'Target Default set=' + Flag(DefaultOn) + ' clear=' + Flag(DefaultOff) +
            ' enabled=' + Flag(WinIsWindowEnabled(Target^.HWindow)) +
            ' radio index=' + Number(RadioA^.GetCheckIndex)
    );
    Log('Target BM_CLICK' + State);
    Target^.Click(True);
end;

procedure TTraceView.WMControl(var Msg: TMessage);
var
    Detail: String;
begin
    if View <> nil then
    begin
        Detail := '';

        if Msg.Param1Hi = bn_Clicked then
            case Msg.Param1Lo of
                IdCapture:
                    Detail := ' check=' + Number(CaptureBox^.GetCheck);

                IdQueue:
                    Detail := ' check=' + Number(QueueBox^.GetCheck);

                IdRadioA, IdRadioB:
                    Detail := ' index=' + Number(RadioA^.GetCheckIndex);
            end;

        Log(
            'Control id=' + Number(Msg.Param1Lo) + ' code=' + Number(Msg.Param1Hi) +
                ' mp2=' + Hex32(Msg.Param2) + Detail + State
        );
    end;

    inherited WMControl(Msg);
end;

procedure TTraceView.WMCommand(var Msg: TMessage);
begin
    Log(
        'Command id=' + Number(Msg.Param1Lo) + ' source=' + Number(Msg.Param2Lo) +
            ' mp2=' + Hex32(Msg.Param2) + State
    );

    case Msg.Param1Lo of
        IdTarget:
            Msg.Result := Handled;

        IdButtons:
            TestButtons;

        IdReset:
            ResetLog;

        IdClose:
            Application^.Quit(True);

        else
            inherited WMCommand(Msg);
    end;
end;

procedure TTraceView.WMDestroy(var Msg: TMessage);
begin
    View := nil;

    DropCapture;
    inherited WMDestroy(Msg);
end;

procedure TTraceView.Paint(PS: HPS; var Rect: RectL);
begin
    WinFillRect(PS, Rect, sysclr_DialogBackground);
end;

{ Keep the button row at the top and use extra height for pointer input.
  PMApp reports size changes but has no child Move method. }
procedure TTraceView.PlaceHeader;
const
    NoSize = 0; { Ignored by SWP_MOVE. }

var
    Id, Y: Long;

    procedure MoveChild(ChildID, YPos: Long);
    var
        Child: PWindow;
    begin
        Child := PWindow(ChildWithID(ChildID));

        if (Child <> nil) and (Child^.Attr.Y <> YPos) then
            WinSetWindowPos(Child^.HWindow, NoHandle, Child^.Attr.X, YPos, NoSize, NoSize, swp_Move);
    end;

begin
    PadTop := HintY;

    if Attr.H > ClientHeight then
        Inc(PadTop, Attr.H - ClientHeight);

    Y := PadTop + LabelHeight + Gap;

    for Id := IdCapture to IdClose do
        MoveChild(Id, Y);

    MoveChild(IdPurpose, Y);
    MoveChild(IdHint, PadTop);
end;

procedure TTraceView.SizeChanged(OldW, OldH: LongInt);
begin
    inherited SizeChanged(OldW, OldH);

    if View <> nil then
        PlaceHeader;
end;

procedure TTraceView.WMPurpose(var Msg: TMessage);
begin
    if Msg.Param1Lo <> IdPurpose then
    begin
        DefWndProc(Msg);

        Exit;
    end;

    ShowMessage(HWindow, PurposeText, AppTitle);

    Msg.Result := Handled;
end;

procedure TTraceView.SetupWindow;
var
    I: Long;
    Line: PTraceLine;
    Button: PTraceButton;
    Purpose: PHelpButton;
begin
    CaptureBox := New(
        PTraceCheck,
        Init(@Self, IdCapture, '~Capture', CaptureX, ControlsY, ToggleWidth, ButtonHeight, nil)
    );
    QueueBox := New(
        PTraceCheck,
        Init(@Self, IdQueue, '~Queue A/B', QueueX, ControlsY, ToggleWidth, ButtonHeight, nil)
    );
    RadioA := New(
        PTraceRadio,
        Init(@Self, IdRadioA, '~Alpha', RadioX, ControlsY, RadioWidth, ButtonHeight, nil)
    );
    RadioA^.Attr.Style := RadioA^.Attr.Style or ws_Group;
    RadioB := New(
        PTraceRadio,
        Init(@Self, IdRadioB, '~Beta', NextRadioX, ControlsY, RadioWidth, ButtonHeight, nil)
    );
    Target := New(
        PTraceButton,
        Init(@Self, IdTarget, '~Target', TargetX, ControlsY, ButtonWidth, ButtonHeight, False)
    );
    Target^.Attr.Style := Target^.Attr.Style or ws_Group;

    New(Button, Init(@Self, IdButtons, 'B~uttons', TestX, ControlsY, ButtonWidth, ButtonHeight, False));
    New(Button, Init(@Self, IdReset, '~Reset', ResetX, ControlsY, ButtonWidth, ButtonHeight, False));
    New(Button, Init(@Self, IdClose, 'Close', CloseX, ControlsY, ButtonWidth, ButtonHeight, False));
    New(
        Line,
        Init(
            @Self,
            IdHint,
            'Drag in the blank band below. Capture and Queue A/B are optional. Buttons tests Target.',
            Edge,
            HintY,
            TextWidth,
            LabelHeight,
            MaxCaption
        )
    );
    New(
        Line,
        Init(
            @Self,
            IdLegend,
            'Q queued    S sent    ID    x,y or mp1    mp2    Q time@x,y    M query    P pointer    C capture    F focus',
            Edge,
            LegendY,
            TextWidth,
            LabelHeight,
            MaxCaption
        )
    );

    Counts := New(
        PTraceLine,
        Init(@Self, IdCounts, nil, Edge, CountsY, TextWidth, LabelHeight, MaxCaption)
    );

    for I := 1 to RowCount do
        Rows[I] := New(
            PTraceLine,
            Init(
                @Self,
                IdFirstLine + I - 1,
                nil,
                Edge,
                CountsY - I * LabelHeight,
                TextWidth,
                LabelHeight,
                MaxCaption
            )
        );

    New(Purpose, Init(@Self, IdPurpose, '~Help', HelpX, ControlsY, ButtonWidth, ButtonHeight));
    inherited SetupWindow;
    UpdateWindowRect;
    PlaceHeader;

    OwnCapture := False;
    View := @Self;

    ResetLog;
end;

constructor TTraceFrame.Init;
begin
    inherited Init(nil, AppTitle);

    Attr.ID := NoResource;
    flCreate := fcf_TitleBar or fcf_SysMenu or fcf_Border;
    Attr.X := FrameX;
    Attr.Y := FrameY;
    Attr.W := ClientWidth + FrameSides * WinQuerySysValue(hwnd_Desktop, sv_CxBorder);
    Attr.H := ClientHeight + FrameSides * WinQuerySysValue(hwnd_Desktop, sv_CyBorder) +
        WinQuerySysValue(hwnd_Desktop, sv_CyTitleBar);
end;

procedure TTraceFrame.InitClientWindow;
begin
    ClientWnd := New(PTraceView, Init(@Self, nil));
end;

procedure TTraceApp.InitMainWindow;
begin
    MainWindow := New(PTraceFrame, Init);
end;

{ PMApp exposes the loop as a virtual method. Read only this application's
  queue, with the same closing handshake as TApplication.MessageLoop. }
procedure TTraceApp.MessageLoop;
var
    Msg: TMessage;
begin
    repeat
        while WinGetMsg(HAnchor, Current, NoHandle, AnyMessage, AnyMessage) do
        begin
            if View <> nil then
            begin
                if (Current.hwnd = View^.HWindow) and ((Current.Msg = TagA) or (Current.Msg = TagB)) then
                begin
                    View^.Sample('Get', Current, True);

                    Continue;
                end;

                Msg.Receiver := Current.hwnd;
                Msg.Message := Current.Msg;
                Msg.Param1 := Current.mp1;
                Msg.Param2 := Current.mp2;

                View^.Input(Msg, 'Q');
            end;

            InDispatch := True;

            WinDispatchMsg(HAnchor, Current);

            InDispatch := False;
        end;
    until (MainWindow = nil) or Quit(True);

    if MainWindow <> nil then
        inherited MessageLoop;
end;

begin
    View := nil;
    InDispatch := False;

    App.Init(AppTitle);
    App.Run;
    App.Done;
end.
