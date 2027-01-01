program PMBand;
{$PMTYPE PM}

{ PM Frame Controls 1.0. Two owners create the same standard PM controls.
  A TFrameControl reserves the upper row during WM_FORMATFRAME. }

uses
    PMApp, Strings, OS2Def, OS2PMApi;

const
    { Help belongs to the probe, outside the measured control IDs. }
    IdPurpose = 975;
    HelpHandled = 0; { WM_HELP has no return data. }
    PurposeText = 'Compare matching controls in a frame strip and the client. ' +
        'Press Read both, cycle Cover and check which control has focus. ' +
        'Hold a button and drag away to test mouse capture.';

    AppTitle = 'PM Frame Controls 1.0';
    NoResource = 0;
    NoHandle = 0;
    NoSize = 0;
    NoReads = 0;
    MaxCaption = 104;
    EntryLimit = 24;
    FirstIndex = 0;
    NumericResult = 0; { SPBM_QUERYVALUE returns a LongInt. }
    SpinMin = 0;
    SpinMax = 10;
    SpinStart = 5;
    ScaleSteps = 11;
    ScaleStart = ScaleSteps div 2;
    AutoSpacing = 0; { Let PM position the slider increments. }

    { Each owner uses its own block of IDs in the same order. }
    IdUpper = 345;
    UpperBase = 1000;
    BodyBase = 2000;
    IdCheck = 1;
    IdA = 2;
    IdB = 3;
    IdRead = 4;
    IdDrop = 5;
    IdSpin = 6;
    IdEntry = 7;
    IdSlider = 8;
    IdList = 9;
    IdHeading = 11;
    IdDropLabel = 12;
    IdSpinLabel = 13;
    IdEntryLabel = 14;
    IdSliderLabel = 15;
    IdListLabel = 16;
    IdMiddle = 17;
    IdFull = 18;
    IdBoth = 301;
    IdRedraw = 302;
    IdClose = 303;
    IdCover = 304;
    IdDelay = 305;
    CoverTimer = 1;
    DelayMS = 2000; { Time to press Read before the cover changes. }
    IdReport = 401;
    TopRow = 1;
    ClientRow = 3;
    Readouts = 4;

    { PM pels from the lower left of each control's actual parent. }
    Origin = 0;
    Edge = 10;
    Gap = 6;
    Sides = 2;
    LineH = 20;
    ButtonW = 100;
    ButtonH = 26;
    HeadY = 108;
    LabelY = 82;
    FieldY = 56;
    FieldH = 24;
    DropX = Edge;
    DropW = 134;
    LowY = 6;
    DropH = FieldY + FieldH - LowY;
    SpinX = 156;
    SpinW = 84;
    EntryX = 252;
    EntryW = 172;
    ScaleX = 216;
    ScaleW = EntryX + EntryW - ScaleX;
    ScaleH = 36;
    ListX = 436;
    ListW = 164;
    CheckX = 136;
    CheckW = 110;
    RadioX = 252;
    RadioW = 94;
    BandW = ListX + ListW + Edge;
    BandH = HeadY + ButtonH + Edge;
    ReadX = BandW - Edge - ButtonW;
    MaskW = 36;
    MaskX = ReadX + (ButtonW - MaskW) div Sides;
    ActionStep = ButtonW + Gap;
    ActionStart = Edge + Sides * ActionStep;
    CoverX = ActionStart + ActionStep;
    DelayX = CoverX + ActionStep;
    HelpX = DelayX + ActionStep;
    ReportY = Edge + ButtonH + Gap;
    ReportW = BandW - Sides * Edge;
    BodyY = ReportY + Readouts * LineH;
    BodyH = BodyY + BandH;
    FullH = BodyH + BandH;

type
    PLine = ^TLine;
    TLine = object(TStatic)
        procedure Display(Text: String);
    end;

    PAction = ^TAction;
    TAction = object(TButton)
        constructor InitAction(
            Owner: PWindowsObject;
            Id: Long;
            Caption: PChar;
            X, Y: Long;
            KeepFocus: Bool
        );
    end;

    { Each control keeps the PMApp class behavior and the system appearance. }
    PFlag = ^TFlag;
    TFlag = object(TCheckBox)
    end;

    POption = ^TOption;
    TOption = object(TRadioButton)
    end;

    PChoice = ^TChoice;
    TChoice = object(TComboBox)
    end;

    PNumber = ^TNumber;
    TNumber = object(TSpinButton)
    end;

    PText = ^TText;
    TText = object(TEntryField)
    end;

    PScale = ^TScale;
    TScale = object(TSlider)
    end;

    PItems = ^TItems;
    TItems = object(TListBox)
    end;

    TCover = (Exposed, MiddleCovered, FullyCovered);
    PMask = ^TMask;
    TMask = object(TStatic)
        constructor InitMask(Owner: PWindowsObject; Id: Long; Text: PChar; X, Y, W: Long);
        procedure Reveal;
    end;

    TBandRow = object
        Middle, Full: PMask;
        Flag: PFlag;
        A, B: POption;
        Choice: PChoice;
        Spin: PNumber;
        Entry: PText;
        Scale: PScale;
        Items: PItems;
        Reads: Long;
        Title: String[12];

        procedure Build(Owner: PWindowsObject; Base, Y: Long; Name, Caption, Value: PChar);
        procedure Prepare(Owner: PWindowsObject);
        procedure SetCover(Mode: TCover);
        function FocusName: String;
        procedure Report(First, Second: PLine);
    end;

    PUpper = ^TUpper;
    TUpper = object(TFrameControl)
        Row: TBandRow;

        constructor InitUpper(Owner: PWindowsObject);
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
        procedure SetupWindow; virtual;
        procedure Paint(PS: HPS; var Rect: RectL); virtual;
        procedure WMCommand(var Msg: TMessage); virtual wm_First + wm_Command;
    end;

    PBody = ^TBody;
    TBody = object(TWindow)
        Upper: PUpper;
        Row: TBandRow;
        Lines: array[1..Readouts] of PLine;
        Mode: TCover;

        procedure NextCover;
        procedure WMTimer(var Msg: TMessage); virtual wm_First + wm_Timer;
        procedure SetupWindow; virtual;
        procedure Paint(PS: HPS; var Rect: RectL); virtual;
        procedure ReadUpper;
        procedure ReadClient;
        procedure WMCommand(var Msg: TMessage); virtual wm_First + wm_Command;
        procedure WMPurpose(var Msg: TMessage); virtual wm_First + wm_Help;
    end;

    PBandFrame = ^TBandFrame;
    TBandFrame = object(TFrameWindow)
        constructor Init;
        procedure InitClientWindow; virtual;
    end;

    TBandApp = object(TApplication)
        procedure InitMainWindow; virtual;
    end;

var
    App: TBandApp;

function Num(Value: Long): String;
var
    S: String;
begin
    Str(Value, S);

    Num := S;
end;

procedure TLine.Display(Text: String);
var
    Buffer: array[0..MaxCaption] of Char;
begin
    SetText(StrPCopy(Buffer, Copy(Text, 1, MaxCaption)));
end;

constructor TAction.InitAction(
    Owner: PWindowsObject;
    Id: Long;
    Caption: PChar;
    X, Y: Long;
    KeepFocus: Bool
);
begin
    inherited Init(Owner, Id, Caption, X, Y, ButtonW, ButtonH, False);

    if KeepFocus then
        Attr.Style := Attr.Style or bs_NoPointerFocus;
end;

constructor TMask.InitMask(Owner: PWindowsObject; Id: Long; Text: PChar; X, Y, W: Long);
begin
    inherited Init(Owner, Id, Text, X, Y, W, ButtonH, MaxCaption);

    Attr.Style := (Attr.Style and not ws_Visible) or ws_ClipSiblings or dt_Center or dt_VCenter;
end;

procedure TMask.Reveal;
begin
    SetZOrderTop;
    Show(swp_Show);
end;

procedure TBandRow.SetCover(Mode: TCover);
begin
    if Mode = MiddleCovered then
        Middle^.Reveal
    else
        Middle^.Hide;

    if Mode = FullyCovered then
        Full^.Reveal
    else
        Full^.Hide;
end;

procedure TBandRow.Build(Owner: PWindowsObject; Base, Y: Long; Name, Caption, Value: PChar);
var
    Action: PAction;

    procedure LabelAt(Id: Long; Text: PChar; X, AtY, W: Long);
    var
        Line: PLine;
    begin
        New(Line, Init(Owner, Base + Id, Text, X, Y + AtY, W, LineH, MaxCaption));
    end;

begin
    Reads := NoReads;
    Title := StrPas(Name);

    LabelAt(IdHeading, Name, Edge, HeadY + (ButtonH - LineH) div Sides, CheckX - Edge);

    Flag := New(PFlag, Init(Owner, Base + IdCheck, 'Check box', CheckX, Y + HeadY, CheckW, ButtonH, nil));
    A := New(POption, Init(Owner, Base + IdA, 'Radio A', RadioX, Y + HeadY, RadioW, ButtonH, nil));
    B := New(
        POption,
        Init(Owner, Base + IdB, 'Radio B', RadioX + RadioW + Gap, Y + HeadY, RadioW, ButtonH, nil)
    );
    A^.Attr.Style := A^.Attr.Style or ws_Group;
    B^.Attr.Style := B^.Attr.Style and not ws_TabStop;
    Action := New(PAction, InitAction(Owner, Base + IdRead, Caption, ReadX, Y + HeadY, True));
    Action^.Attr.Style := Action^.Attr.Style or ws_Group or ws_ClipSiblings;
    Middle := New(PMask, InitMask(Owner, Base + IdMiddle, 'Mid', MaskX, Y + HeadY, MaskW));
    Full := New(PMask, InitMask(Owner, Base + IdFull, 'Covered', ReadX, Y + HeadY, ButtonW));

    LabelAt(IdDropLabel, 'Drop-down list', DropX, LabelY, DropW);

    Choice := New(
        PChoice,
        Init(Owner, Base + IdDrop, DropX, Y + LowY, DropW, DropH, cbs_DropDownList, EntryLimit)
    );

    LabelAt(IdSpinLabel, 'Spin button', SpinX, LabelY, SpinW);

    Spin := New(
        PNumber,
        Init(Owner, Base + IdSpin, SpinX, Y + FieldY, SpinW, FieldH, spbs_NumericOnly or spbs_Master)
    );

    LabelAt(IdEntryLabel, 'Entry field', EntryX, LabelY, EntryW);

    Entry := New(PText, Init(Owner, Base + IdEntry, Value, EntryX, Y + FieldY, EntryW, FieldH, EntryLimit));

    LabelAt(IdSliderLabel, 'Slider', SpinX, LowY + (ScaleH - LineH) div Sides, ScaleX - SpinX - Gap);

    Scale := New(
        PScale,
        Init(Owner, Base + IdSlider, ScaleX, Y + LowY, ScaleW, ScaleH, ScaleSteps, AutoSpacing, True, True)
    );
    Scale^.Attr.Style := Scale^.Attr.Style or sls_Bottom;

    LabelAt(IdListLabel, 'List box', ListX, LabelY, ListW);

    Items := New(PItems, Init(Owner, Base + IdList, ListX, Y + LowY, ListW, DropH));
end;

procedure TBandRow.Prepare(Owner: PWindowsObject);

    { PMApp creates children at HWND_TOP. Keep A and B in a single group
      in the same sibling order for the frame control and FID_CLIENT. }
    procedure OrderChild(Child: PWindowsObject);
    begin
        Child^.SetZOrderBottom;
    end;

begin
    Owner^.ForEach(@OrderChild);
    A^.Check;
    Choice^.AddString('Red');
    Choice^.AddString('Green');
    Choice^.AddString('Blue');
    Choice^.SetSelIndex(FirstIndex);
    Items^.AddString('Mercury');
    Items^.AddString('Venus');
    Items^.AddString('Earth');
    Items^.SetSelIndex(FirstIndex);
    Spin^.SetLimits(SpinMax, SpinMin);
    Spin^.SetCurrentValue(SpinStart);
    Scale^.SetSliderInfo(sma_SliderArmPosition, sma_IncrementValue, ScaleStart);
end;

function TBandRow.FocusName: String;
var
    Current: HWnd;
begin
    Current := WinQueryFocus(hwnd_Desktop);

    if Current = Flag^.HWindow then
        FocusName := 'Check'
    else if Current = A^.HWindow then
        FocusName := 'A'
    else if Current = B^.HWindow then
        FocusName := 'B'
    else if Current = Choice^.HWindow then
        FocusName := 'Choice'
    else if Current = Spin^.HWindow then
        FocusName := 'Spin'
    else if Current = Entry^.HWindow then
        FocusName := 'Entry'
    else if Current = Scale^.HWindow then
        FocusName := 'Slider'
    else if Current = Items^.HWindow then
        FocusName := 'List'
    else
        FocusName := 'Other';
end;

procedure TBandRow.Report(First, Second: PLine);
var
    Text: array[0..EntryLimit] of Char;
    Value: Long;
    S: String;
begin
    Inc(Reads);

    S := Title + '   Read ' + Num(Reads) + '   Check ' + Num(Flag^.GetCheck) +
        '   A ' + Num(A^.GetCheck) + '   B ' + Num(B^.GetCheck);
    Text[0] := #0;

    Choice^.GetText(Text, SizeOf(Text));

    S := S + '   Choice ' + StrPas(Text);
    Text[0] := #0;

    Items^.GetSelString(Text, SizeOf(Text));
    First^.Display(S + '   List ' + StrPas(Text));

    S := 'Spin ';

    if Spin^.GetValue(PChar(@Value), NumericResult, spbq_UpdateIfValid) then
        S := S + Num(Value)
    else
        S := S + 'failed';

    Text[0] := #0;

    Entry^.GetText(Text, SizeOf(Text));
    Second^.Display(
        S + '   Slider ' + Num(Scale^.GetSliderInfo(sma_SliderArmPosition, sma_IncrementValue)) +
            '   Entry [' + StrPas(Text) + ']   Focus ' + FocusName
    );
end;

constructor TUpper.InitUpper(Owner: PWindowsObject);
begin
    inherited Init(Owner, nil);

    Attr.ID := IdUpper;
    Attr.Style := Attr.Style or ws_ClipChildren;
    Attr.X := Origin;
    Attr.Y := BodyH;
    Attr.W := BandW;
    Attr.H := BandH;

    Row.Build(@Self, UpperBase, Origin, 'Upper frame', 'Read upper', 'upper');
end;

function TUpper.GetClassName: PChar;
begin
    GetClassName := 'Upper frame controls';
end;

function TUpper.Format(Param: Pointer; Items: SmallWord; Client, Control: PSwp; ClientRect: PRectL): Bool;
begin
    Format := False;

    if (HWindow = NoHandle) or (Client = nil) or (Control = nil) then
        Exit;

    inherited Format(Param, Items, Client, Control, ClientRect);

    Control^.Wnd := HWindow;
    Control^.Fl := swp_Move or swp_Size;
    Control^.X := Client^.X;

    Dec(Client^.cY, BandH);

    Control^.Y := Client^.Y + Client^.cY;
    Control^.cX := Client^.cX;
    Control^.cY := BandH;

    if ClientRect <> nil then
        Dec(ClientRect^.yTop, BandH);

    Format := True;
end;

function TUpper.CalcFrameRect(Rect: PRectL; IsFrame: Bool): Bool;
begin
    CalcFrameRect := Rect <> nil;

    if Rect = nil then
        Exit;

    if IsFrame then
        Inc(Rect^.yTop, BandH)
    else
        Dec(Rect^.yTop, BandH);
end;

function TUpper.GetMinWidth: Long;
begin
    GetMinWidth := NoSize;
end;

function TUpper.GetMinHeight: Long;
begin
    GetMinHeight := BandH;
end;

procedure TUpper.SetupWindow;
begin
    inherited SetupWindow;
    Row.Prepare(@Self);
end;

procedure TUpper.Paint(PS: HPS; var Rect: RectL);
begin
    WinFillRect(PS, Rect, sysclr_DialogBackground);
end;

procedure TUpper.WMCommand(var Msg: TMessage);
begin
    if Msg.Param1Lo = UpperBase + IdRead then
        PBody(PFrameWindow(Parent)^.ClientWnd)^.ReadUpper
    else
        inherited WMCommand(Msg);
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
    Action: PAction;
    Purpose: PHelpButton;
begin
    Row.Build(@Self, BodyBase, BodyY, 'Client', 'Read client', 'client');

    for I := 1 to Readouts do
        Lines[I] := New(
            PLine,
            Init(
                @Self,
                IdReport + I - 1,
                nil,
                Edge,
                ReportY + (Readouts - I) * LineH,
                ReportW,
                LineH,
                MaxCaption
            )
        );

    New(Action, InitAction(@Self, IdBoth, 'Read both', Edge, Edge, True));
    New(Action, InitAction(@Self, IdRedraw, 'Redraw', Edge + ActionStep, Edge, True));
    New(Action, InitAction(@Self, IdClose, 'Close', ActionStart, Edge, False));
    New(Action, InitAction(@Self, IdCover, 'Cover', CoverX, Edge, True));
    New(Action, InitAction(@Self, IdDelay, 'After 2s', DelayX, Edge, True));

    Mode := Exposed;

    New(Purpose, Init(@Self, IdPurpose, '~Help', HelpX, Edge, BandW - Edge - HelpX, ButtonH));
    inherited SetupWindow;
    Row.Prepare(@Self);
    Lines[TopRow]^.Display('Choose Read both to compare the two sets of controls.');
end;

procedure TBody.Paint(PS: HPS; var Rect: RectL);
begin
    WinFillRect(PS, Rect, sysclr_DialogBackground);
end;

procedure TBody.ReadUpper;
begin
    Upper^.Row.Report(Lines[TopRow], Lines[TopRow + 1]);
end;

procedure TBody.ReadClient;
begin
    Row.Report(Lines[ClientRow], Lines[ClientRow + 1]);
end;

procedure TBody.NextCover;
begin
    if Mode = FullyCovered then
        Mode := Exposed
    else
        Mode := Succ(Mode);

    Upper^.Row.SetCover(Mode);
    Row.SetCover(Mode);
end;

procedure TBody.WMTimer(var Msg: TMessage);
begin
    if Msg.Param1Lo = CoverTimer then
    begin
        WinStopTimer(HAnchor, HWindow, CoverTimer);
        NextCover;
    end
    else
        DefWndProc(Msg);
end;

procedure TBody.WMCommand(var Msg: TMessage);
begin
    case Msg.Param1Lo of
        BodyBase + IdRead:
            ReadClient;

        IdBoth:
            begin
                ReadUpper;
                ReadClient;
            end;

        IdRedraw:
            begin
                Upper^.RedrawAll;
                RedrawAll;
            end;

        IdCover:
            NextCover;

        { PMApp has no general window timer wrapper. }
        IdDelay:
            WinStartTimer(HAnchor, HWindow, CoverTimer, DelayMS);

        IdClose:
            Application^.Quit(True);

        else
            inherited WMCommand(Msg);
    end;
end;

constructor TBandFrame.Init;
begin
    inherited Init(nil, AppTitle);

    Attr.ID := NoResource;
    flCreate := fcf_TitleBar or fcf_SysMenu or fcf_DlgBorder;
    Attr.X := Origin;
    Attr.Y := Origin;
    Attr.W := BandW + Sides * WinQuerySysValue(hwnd_Desktop, sv_CxDlgFrame);
    Attr.H := FullH + Sides * WinQuerySysValue(hwnd_Desktop, sv_CyDlgFrame) +
        WinQuerySysValue(hwnd_Desktop, sv_CyTitleBar);
    PBody(ClientWnd)^.Upper := New(PUpper, InitUpper(@Self));
end;

procedure TBandFrame.InitClientWindow;
begin
    ClientWnd := New(PBody, Init(@Self, nil));
    ClientWnd^.Attr.Style := ClientWnd^.Attr.Style or ws_ClipChildren;
end;

procedure TBandApp.InitMainWindow;
begin
    MainWindow := New(PBandFrame, Init);
end;

begin
    App.Init(AppTitle);
    App.Run;
    App.Done;
end.
