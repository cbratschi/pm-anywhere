program PMLimit;
{$PMTYPE PM}

{ PM Entry Limits 1.0. Compare PM's default, ENTRYFDATA at creation
  and EM_SETTEXTLIMIT after creation without modifying clipboard data. }

uses
    PMApp, Strings, OS2Def, OS2PMApi;

const
    { Help belongs to the probe, outside the measured control IDs. }
    IdPurpose = 975;
    HelpHandled = 0; { WM_HELP has no return data. }
    PurposeText = 'Compare how entry fields handle their text limits. ' +
        'Append past the limit in 102. Try Refuse, Retry and Raise only. ' +
        'Check the text, selection and notification order.';

    AppTitle = 'PM Entry Limits 1.0';
    DefaultText = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ012345';
    InitialText = 'projects.xls';
    NoResource = 0;
    NoEvents = 0;
    InitialLimit = 12; { IBM PM Programming Guide ENTRYFDATA example. }
    ReducedLimit = 4; { Shorter than the text already supplied at creation. }
    RaisedLimit = 64; { Space for a retry in all three test fields. }
    CaptionLimit = 120;
    LogRows = 10; { Keep an entire append, overflow, retry and result visible. }

    { EM_SETSEL uses zero-based positions with an exclusive end. }
    FirstByte = 0;
    SelectStart = 1;
    SelectEnd = 4;
    ThroughEnd = -1; { Place $FFFF in the high word. }

    IdDefault = 101;
    IdData = 102;
    IdReduced = 103;
    IdAppend = 111;
    IdSelect = 121;
    IdAll = 122;
    IdPaste = 123;
    IdRefuse = 124;
    IdRetry = 125;
    IdRaise = 126;
    IdClear = 127;
    IdClose = 128;
    IdName = 131;
    IdResult = 141;
    IdMode = 151;
    IdGuide = 152;
    IdLog = 161;

    { Client and control rectangles in PM pels from the lower left. }
    Origin = 0;
    Sides = 2;
    Edge = 10;
    Gap = 6;
    LineH = 18;
    FieldH = 24;
    RowH = FieldH + Edge;
    ButtonW = 86;
    ButtonH = 26;
    Step = ButtonW + Gap;
    NameW = 141;
    FieldX = Edge + NameW + Gap;
    FieldW = 286;
    AppendX = FieldX + FieldW + Gap;
    ResultX = AppendX + Step;
    InnerW = (IdClose - IdSelect + 1) * Step - Gap;
    ClientW = InnerW + Sides * Edge;
    ResultW = ClientW - ResultX - Edge;
    ModeY = Edge + LogRows * LineH + Gap;
    ActionY = ModeY + LineH + Gap;
    LastY = ActionY + ButtonH + Edge;
    FirstY = LastY + (IdReduced - IdDefault) * RowH;
    GuideY = FirstY + RowH;
    ClientH = GuideY + LineH + Edge;

type
    PValue = ^TValue;
    TValue = object(TEntryField)
        Config: EntryFData;

        constructor InitValue(Owner: PWindowsObject; Id, Y: Long; Text: PChar);
        procedure SetupWindow; virtual;
        function Content: String;
        function Reading: String;
        function AppendMark: Bool;
    end;

    PAction = ^TAction;
    TAction = object(TButton)
        constructor InitAction(Owner: PWindowsObject; Id, X, Y: Long; Caption: PChar);
    end;

    PLine = ^TLine;
    TLine = object(TStatic)
        procedure Display(Text: String);
    end;

    PView = ^TView;
    TView = object(TWindow)
        Entries: array[IdDefault..IdReduced] of PValue;
        Results: array[IdDefault..IdReduced] of PLine;
        Rows: array[1..LogRows] of PLine;
        Status: PLine;
        Mode, Serial: Long;
        Ready: Bool;

        procedure SetupWindow; virtual;
        procedure Paint(PS: HPS; var Rect: RectL); virtual;
        procedure AddRow(Id: Long; Caption, Text, Button: PChar);
        procedure Choose(Action: Long);
        procedure ClearLog;
        procedure Log(Text: String);
        procedure RecordField(Id: Long; EventName: String);
        procedure WMControl(var Msg: TMessage); virtual wm_First + wm_Control;
        procedure WMCommand(var Msg: TMessage); virtual wm_First + wm_Command;
        procedure WMPurpose(var Msg: TMessage); virtual wm_First + wm_Help;
    end;

    PViewFrame = ^TViewFrame;
    TViewFrame = object(TFrameWindow)
        constructor Init;
        procedure InitClientWindow; virtual;
    end;

    TLimitApp = object(TApplication)
        procedure InitMainWindow; virtual;
    end;

var
    App: TLimitApp;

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

constructor TValue.InitValue(Owner: PWindowsObject; Id, Y: Long; Text: PChar);
begin
    inherited Init(Owner, Id, Text, FieldX, Y, FieldW, FieldH, RaisedLimit);

    if Id = IdData then
    begin
        FillChar(Config, SizeOf(Config), 0);

        Config.cb := SizeOf(Config);
        Config.cchEditLimit := InitialLimit;
        Attr.Data := @Config;
    end;
end;

procedure TValue.SetupWindow;
begin
    { TEntryField.SetupWindow always sets a limit. Use the normal control
      setup so that only the last field receives EM_SETTEXTLIMIT. }
    TControl.SetupWindow;

    if Attr.ID = IdReduced then
        SetTextLimit(ReducedLimit);
end;

function TValue.Content: String;
var
    Buffer: array[0..RaisedLimit] of Char;
begin
    Buffer[0] := #0;

    GetText(Buffer, SizeOf(Buffer));

    Content := StrPas(Buffer);
end;

function TValue.Reading: String;
var
    First, Last: SmallInt;
begin
    GetSelection(First, Last);

    Reading := 'Length ' + Num(GetTextLen) + '   Sel ' + Num(First) + '..' + Num(Last);
end;

function TValue.AppendMark: Bool;
var
    Buffer: array[0..RaisedLimit + 1] of Char;
begin
    AppendMark := SetText(StrPCopy(Buffer, Content + '!'));
end;

constructor TAction.InitAction(Owner: PWindowsObject; Id, X, Y: Long; Caption: PChar);
begin
    inherited Init(Owner, Id, Caption, X, Y, ButtonW, ButtonH, False);

    Attr.Style := Attr.Style or bs_NoPointerFocus;
end;

procedure TLine.Display(Text: String);
var
    Buffer: array[0..CaptionLimit] of Char;
begin
    SetText(StrPCopy(Buffer, Copy(Text, 1, CaptionLimit)));
end;

procedure TView.AddRow(Id: Long; Caption, Text, Button: PChar);
var
    Row, Y: Long;
    LabelLine: PLine;
    Action: PAction;
begin
    Row := Id - IdDefault;
    Y := FirstY - Row * RowH;

    New(LabelLine, Init(@Self, IdName + Row, Caption, Edge, Y, NameW, FieldH, CaptionLimit));

    Entries[Id] := New(PValue, InitValue(@Self, Id, Y, Text));

    New(Action, InitAction(@Self, IdAppend + Row, AppendX, Y, Button));

    Results[Id] := New(PLine, Init(@Self, IdResult + Row, nil, ResultX, Y, ResultW, FieldH, CaptionLimit));
end;

procedure TView.Choose(Action: Long);
begin
    Mode := Action;

    case Mode of
        IdRefuse:
            Status^.Display('Refuse   Return FALSE on overflow. No limit change.');

        IdRetry:
            Status^.Display('Retry   Raise the limit to 64 and return TRUE once.');

        IdRaise:
            Status^.Display('Raise only   Raise the limit to 64 and return FALSE once.');
    end;
end;

procedure TView.ClearLog;
var
    I: Long;
begin
    Serial := NoEvents;

    for I := 1 to LogRows do
        Rows[I]^.Display('');
end;

procedure TView.Log(Text: String);
begin
    Inc(Serial);
    Rows[1 + (Serial - 1) mod LogRows]^.Display(Num(Serial) + '   ' + Text);
end;

procedure TView.RecordField(Id: Long; EventName: String);
var
    Info: String;
begin
    Info := Entries[Id]^.Reading;

    Results[Id]^.Display(Info);
    Log(Num(Id) + '   ' + EventName + '   ' + Info + '   [' + Entries[Id]^.Content + ']');
end;

procedure TView.WMControl(var Msg: TMessage);
var
    Id, Code, Reply: Long;
    Raised: Bool;
    Details: String;
begin
    Id := Msg.Param1Lo;
    Code := Msg.Param1Hi;

    if Ready and
        (Id >= IdDefault) and
        (Id <= IdReduced) and
        ((Code = en_Overflow) or (Code = en_Change)) then
    begin
        Msg.Result := Long(False);
        Details := '   HWND ' + Flag(Msg.Param2 = Entries[Id]^.HWindow);

        if Code = en_Change then
            RecordField(Id, 'EN_CHANGE' + Details)
        else
        begin
            RecordField(Id, 'EN_OVERFLOW' + Details);

            Reply := Mode;

            if Reply <> IdRefuse then
            begin
                Choose(IdRefuse);

                Raised := Entries[Id]^.SetTextLimit(RaisedLimit);
                Msg.Result := Long((Reply = IdRetry) and Raised);

                Log(
                    Num(Id) + '   SetTextLimit 64   rc ' + Flag(Raised) +
                        '   Overflow reply ' + Num(Msg.Result)
                );
            end;
        end;
    end
    else
        inherited WMControl(Msg);
end;

procedure TView.WMCommand(var Msg: TMessage);
var
    Id, Action: Long;
    Success: Bool;
begin
    Action := Msg.Param1Lo;

    case Action of
        IdAppend..IdAppend + IdReduced - IdDefault:
            begin
                Id := IdDefault + Action - IdAppend;
                Success := Entries[Id]^.AppendMark;

                RecordField(Id, 'SetText rc ' + Flag(Success));
            end;

        IdSelect, IdAll:
            begin
                Entries[IdData]^.Focus;

                if Action = IdSelect then
                    Success := Entries[IdData]^.SetSelection(SelectStart, SelectEnd)
                else
                    Success := Entries[IdData]^.SetSelection(FirstByte, ThroughEnd);

                RecordField(IdData, 'SetSelection rc ' + Flag(Success));
            end;

        IdPaste:
            begin
                Success := Entries[IdData]^.Paste;

                RecordField(IdData, 'Paste rc ' + Flag(Success));
            end;

        IdRefuse, IdRetry, IdRaise:
            Choose(Action);

        IdClear:
            ClearLog;

        IdClose:
            begin
                Ready := False;

                Application^.Quit(True);
            end;

        else
            inherited WMCommand(Msg);
    end;
end;

procedure TView.Paint(PS: HPS; var Rect: RectL);
begin
    WinFillRect(PS, Rect, sysclr_DialogBackground);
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

procedure TView.SetupWindow;
const
    Captions: array[IdSelect..IdClose] of PChar = (
        '~Select',
        'Select ~all',
        '~Paste 102',
        '~Refuse',
        'Re~try',
        'Raise ~only',
        'C~lear log',
        'Close'
    );

var
    Line: PLine;
    Button: PAction;
    I: Long;
    Purpose: PHelpButton;
begin
    Ready := False;

    AddRow(IdDefault, '101   Default', DefaultText, 'Set 101');
    AddRow(IdData, '102   Initial 12', InitialText, 'Set 102');
    AddRow(IdReduced, '103   Lowered 4', InitialText, 'Set 103');

    for I := IdSelect to IdClose do
        New(Button, InitAction(@Self, I, Edge + (I - IdSelect) * Step, ActionY, Captions[I]));

    New(
        Line,
        Init(
            @Self,
            IdGuide,
            'Set appends ! with WinSetWindowText. Select and Paste use 102.',
            Edge,
            GuideY,
            InnerW - Step,
            LineH,
            CaptionLimit
        )
    );

    Status := New(PLine, Init(@Self, IdMode, nil, Edge, ModeY, InnerW, LineH, CaptionLimit));

    for I := 1 to LogRows do
        Rows[I] := New(
            PLine,
            Init(@Self, IdLog + I - 1, nil, Edge, ModeY - Gap - I * LineH, InnerW, LineH, CaptionLimit)
        );

    New(
        Purpose,
        Init(
            @Self,
            IdPurpose,
            '~Help',
            ClientW - Edge - ButtonW,
            GuideY - (ButtonH - LineH) div Sides,
            ButtonW,
            ButtonH
        )
    );
    inherited SetupWindow;

    for I := IdDefault to IdReduced do
        Results[I]^.Display(Entries[I]^.Reading);

    ClearLog;
    Choose(IdRefuse);

    Ready := True;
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

procedure TLimitApp.InitMainWindow;
begin
    MainWindow := New(PViewFrame, Init);
end;

begin
    App.Init(AppTitle);
    App.Run;
    App.Done;
end.
