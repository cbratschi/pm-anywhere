program PMBound;
{$PMTYPE PM}

{ PM Entry Bounds 1.0. The same entry class with and without ES_MARGIN.
  Each row reports the actual HWND geometry in lower-left PM pels. }

uses
    PMApp, Strings, OS2Def, OS2PMApi;

const
    { Help belongs to the probe, outside the measured control IDs. }
    IdPurpose = 975;
    HelpHandled = 0; { WM_HELP has no return data. }
    PurposeText = 'Measure PM entry fields with and without a margin. ' +
        'Repeat a move, then change the position. Compare the rectangles ' +
        'and the flags reported during adjustment.';

    AppTitle = 'PM Entry Bounds 1.0';
    NoHandle = 0;
    NoResource = 0;
    NoStyle = 0;
    NoRecord = 0;
    NoErrors = 0;
    Measure = -1; { ES_AUTOSIZE sentinel for a creation axis. }
    Limit = 12; { PM4, Changing the Default Size of an Entry Field. }
    FileName = 'projects.xls';
    ThinText = 'iiii';
    WideText = 'WWWW';
    CaptionLimit = 100;

    FirstRow = 1;
    LastRow = 11;
    IdField = 100;
    IdName = 120;
    IdValue = 140;
    IdRead = 161;
    IdText = 162;
    IdPlace = 163;
    IdBypass = 164;
    IdSame = 165;
    IdReuse = 166;
    IdClose = 167;
    IdStatus = 171;
    IdHeading = 172;
    IdColumns = 173;
    IdEntry = 174;

    { All dimensions below are PM pels. Leave room for an expanded field. }
    Origin = 0;
    FrameSides = 2;
    Edge = 10;
    Gap = 6;
    FieldX = 128;
    FieldWidth = 100;
    FieldHeight = 16;
    MoveStep = 6; { Changed x and width force one real move and size. }
    ReuseStep = 1; { Distinguish a changed outer box from an exact repeat. }
    LabelWidth = FieldX - Edge - Gap;
    ResultX = 262;
    RowPitch = 35;
    LineHeight = 17;
    ButtonY = Edge;
    InnerWidth = 652; { Fixed width of the position reports, in PM pels. }
    ButtonHeight = 26;
    ColumnCount = IdClose - IdRead + 1;
    ButtonStep = (InnerWidth + Gap) div (ColumnCount + 1); { Reserve the last slot for Help. }
    ButtonWidth = ButtonStep - Gap;
    ClientWidth = Edge + InnerWidth + Edge;
    ResultWidth = ClientWidth - ResultX - Edge;
    StatusY = ButtonY + ButtonHeight + Gap;
    LastY = StatusY + LineHeight + Edge;
    FirstY = LastY + (LastRow - FirstRow) * RowPitch;
    HeaderY = FirstY + RowPitch;
    ClientHeight = HeaderY + LineHeight + Edge;

type
    { PM3, WM_WINDOWPOSCHANGED. The previous SWP follows the new one. }
    PStates = ^TStates;
    TStates = record
        Current, Previous: Swp;
    end;

    PEntry = ^TEntry;
    TEntry = object(TEntryField)
        BaseY, Adjustments, Changes, ChangedFlags, AdjustResult: Long;
        Old: Swp;

        constructor InitEntry(Owner: PWindowsObject; Row: Long; Text: PChar; W, H, Style: Long);
        procedure WMAdjustWindowPos(var Msg: TMessage); virtual wm_First + wm_AdjustWindowPos;
        procedure WMWindowPosChanged(var Msg: TMessage); virtual wm_First + wm_WindowPosChanged;
        function Position(Action: Long): Bool;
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

    PBounds = ^TBounds;
    TBounds = object(TWindow)
        Entries: array[FirstRow..LastRow] of PEntry;
        Readings: array[FirstRow..LastRow] of PLine;
        StatusLine: PLine;
        Same, Reuse: PAction;
        Serial: Long;

        procedure Add(Row: Long; Caption, Value: PChar; W, H, Style: Long);
        procedure ShowBounds(Action: String; Errors: Long);
        procedure Apply(Action: Long);
        procedure SetupWindow; virtual;
        procedure Paint(PS: HPS; var Rect: RectL); virtual;
        procedure WMCommand(var Msg: TMessage); virtual wm_First + wm_Command;
        procedure WMPurpose(var Msg: TMessage); virtual wm_First + wm_Help;
    end;

    PBoundsFrame = ^TBoundsFrame;
    TBoundsFrame = object(TFrameWindow)
        constructor Init;
        procedure InitClientWindow; virtual;
    end;

    TBoundsApp = object(TApplication)
        procedure InitMainWindow; virtual;
    end;

var
    App: TBoundsApp;

function Num(Value: Long): String;
var
    S: String;
begin
    Str(Value, S);

    Num := S;
end;

function Geometry(X, Y, W, H: Long): String;
begin
    Geometry := Num(X) + ',' + Num(Y) + ' ' + Num(W) + 'x' + Num(H);
end;

constructor TEntry.InitEntry(Owner: PWindowsObject; Row: Long; Text: PChar; W, H, Style: Long);
begin
    inherited Init(Owner, IdField + Row, Text, FieldX, FirstY - (Row - FirstRow) * RowPitch, W, H, Limit);

    BaseY := Attr.Y;

    { PMApp enables ES_MARGIN and ES_AUTOSCROLL by default. }
    Attr.Style := (Attr.Style and not (es_Margin or es_AutoSize)) or Style;
    Adjustments := NoRecord;
    Changes := NoRecord;
end;

procedure TEntry.WMAdjustWindowPos(var Msg: TMessage);
begin
    Inc(Adjustments);
    DefWndProc(Msg);
end;

procedure TEntry.WMWindowPosChanged(var Msg: TMessage);
var
    States: PStates;
begin
    if Msg.Param1 <> NoHandle then
    begin
        States := PStates(Msg.Param1);

        Inc(Changes);

        ChangedFlags := States^.Current.fl;
        AdjustResult := Msg.Param2;
        Old := States^.Previous;
    end;

    inherited WMWindowPosChanged(Msg);
end;

function TEntry.Position(Action: Long): Bool;
var
    MoveFlags, X, W: Long;
begin
    { PMApp supplies UpdateWindowRect. A specific SWP flag combination
      needs WinSetWindowPos, including the per-request SWP_NOADJUST. }
    MoveFlags := swp_Move or swp_Size;

    case Action of
        IdSame, IdReuse:
            begin
                UpdateWindowRect;

                X := Attr.X;
                W := Attr.W;

                if Action = IdReuse then
                begin
                    Inc(X, ReuseStep);
                    Inc(W, ReuseStep);
                end;

                Position := WinSetWindowPos(HWindow, NoHandle, X, Attr.Y, W, Attr.H, MoveFlags);
            end;

        IdPlace:
            Position := WinSetWindowPos(
                HWindow,
                NoHandle,
                FieldX + MoveStep,
                BaseY,
                FieldWidth + MoveStep,
                FieldHeight,
                MoveFlags
            );

        else
            Position := WinSetWindowPos(
                HWindow,
                NoHandle,
                FieldX,
                BaseY,
                FieldWidth,
                FieldHeight,
                MoveFlags or swp_NoAdjust
            );
    end;
end;

function TEntry.Reading: String;
var
    S: String;
begin
    UpdateWindowRect;

    S := Geometry(Attr.X, Attr.Y, Attr.W, Attr.H) + '   A' + Num(Adjustments) + ' C' + Num(Changes);

    if Changes > NoRecord then
        S := S + ' F' + Num(ChangedFlags) + ' R' + Num(AdjustResult) +
            '   old ' + Geometry(Old.X, Old.Y, Old.cx, Old.cy);

    Reading := S;
end;

procedure TLine.Display(Text: String);
var
    Buffer: array[0..CaptionLimit] of Char;
begin
    SetText(StrPCopy(Buffer, Copy(Text, 1, CaptionLimit)));
end;

constructor TAction.InitAction(Owner: PWindowsObject; Id: Long; Caption: PChar);
begin
    inherited Init(
        Owner,
        Id,
        Caption,
        Edge + (Id - IdRead) * ButtonStep,
        ButtonY,
        ButtonWidth,
        ButtonHeight,
        False
    );

    Attr.Style := Attr.Style or bs_NoPointerFocus;
end;

procedure TBounds.Add(Row: Long; Caption, Value: PChar; W, H, Style: Long);
var
    Line: PLine;
    Y: Long;
begin
    Y := FirstY - (Row - FirstRow) * RowPitch;

    New(Line, Init(@Self, IdName + Row, Caption, Edge, Y, LabelWidth, LineHeight, CaptionLimit));

    Entries[Row] := New(PEntry, InitEntry(@Self, Row, Value, W, H, Style));
    Readings[Row] := New(
        PLine,
        Init(@Self, IdValue + Row, nil, ResultX, Y, ResultWidth, LineHeight, CaptionLimit)
    );
end;

procedure TBounds.ShowBounds(Action: String; Errors: Long);
var
    Row: Long;
begin
    Inc(Serial);

    for Row := FirstRow to LastRow do
        Readings[Row]^.Display(Entries[Row]^.Reading);

    StatusLine^.Display(
        Action + ' ' + Num(Serial) + '   Errors ' + Num(Errors) +
            '   Base x ' + Num(FieldX) + '   Fixed ' + Num(FieldWidth) +
            'x' + Num(FieldHeight) + '   Row step ' + Num(RowPitch)
    );
end;

procedure TBounds.Apply(Action: Long);
var
    Row, Errors: Long;
begin
    Errors := NoErrors;

    for Row := FirstRow to LastRow do
        if not Entries[Row]^.Position(Action) then
            Inc(Errors);

    { Limit repeated outsets that could cover a neighboring row. }
    case Action of
        IdSame:
            Same^.Disable;

        IdReuse:
            Reuse^.Disable;

        else
            Same^.Enable;
            Reuse^.Enable;
    end;

    case Action of
        IdPlace:
            ShowBounds('Place', Errors);

        IdBypass:
            ShowBounds('No adjust', Errors);

        IdSame:
            ShowBounds('Same', Errors);

        IdReuse:
            ShowBounds('Reuse', Errors);
    end;
end;

procedure TBounds.WMCommand(var Msg: TMessage);
var
    Row: Long;
begin
    case Msg.Param1Lo of
        IdRead:
            ShowBounds('Read', NoErrors);

        IdText:
            begin
                for Row := FirstRow to LastRow do
                    Entries[Row]^.SetText(WideText);

                ShowBounds('Text', NoErrors);
            end;

        IdPlace, IdBypass, IdSame, IdReuse:
            Apply(Msg.Param1Lo);

        IdClose:
            Application^.Quit(True);

        else
            inherited WMCommand(Msg);
    end;
end;

procedure TBounds.Paint(PS: HPS; var Rect: RectL);
begin
    WinFillRect(PS, Rect, sysclr_DialogBackground);
end;

procedure TBounds.WMPurpose(var Msg: TMessage);
begin
    if Msg.Param1Lo <> IdPurpose then
    begin
        DefWndProc(Msg);

        Exit;
    end;

    ShowMessage(HWindow, PurposeText, AppTitle);

    Msg.Result := HelpHandled;
end;

procedure TBounds.SetupWindow;
var
    Line: PLine;
    Button: PAction;
    Purpose: PHelpButton;
begin
    Serial := NoRecord;

    New(Line, Init(@Self, IdHeading, 'Sizing', Edge, HeaderY, LabelWidth, LineHeight, CaptionLimit));
    New(Line, Init(@Self, IdEntry, 'Entry field', FieldX, HeaderY, FieldWidth, LineHeight, CaptionLimit));
    New(
        Line,
        Init(
            @Self,
            IdColumns,
            'x,y w x h   Adjust / Change   Flags   Result   Old rectangle',
            ResultX,
            HeaderY,
            ResultWidth,
            LineHeight,
            CaptionLimit
        )
    );
    Add(1, 'Fixed', FileName, FieldWidth, FieldHeight, NoStyle);
    Add(2, 'Fixed + margin', FileName, FieldWidth, FieldHeight, es_Margin);
    Add(3, 'Width', FileName, Measure, FieldHeight, es_AutoSize);
    Add(4, 'Width + margin', FileName, Measure, FieldHeight, es_AutoSize or es_Margin);
    Add(5, 'Height', FileName, FieldWidth, Measure, es_AutoSize);
    Add(6, 'Height + margin', FileName, FieldWidth, Measure, es_AutoSize or es_Margin);
    Add(7, 'Both', FileName, Measure, Measure, es_AutoSize);
    Add(8, 'Both + margin', FileName, Measure, Measure, es_AutoSize or es_Margin);
    Add(9, 'Thin', ThinText, Measure, Measure, es_AutoSize);
    Add(10, 'Wide', WideText, Measure, Measure, es_AutoSize);
    Add(11, 'Empty', '', Measure, Measure, es_AutoSize);

    StatusLine := New(
        PLine,
        Init(@Self, IdStatus, nil, Edge, StatusY, InnerWidth, LineHeight, CaptionLimit)
    );

    New(Button, InitAction(@Self, IdRead, '~Read'));
    New(Button, InitAction(@Self, IdText, '~Text'));
    New(Button, InitAction(@Self, IdPlace, '~Place'));
    New(Button, InitAction(@Self, IdBypass, '~No adjust'));

    Same := New(PAction, InitAction(@Self, IdSame, '~Same'));
    Reuse := New(PAction, InitAction(@Self, IdReuse, 'Re~use +1'));

    New(Button, InitAction(@Self, IdClose, 'Close'));

    New(
        Purpose,
        Init(@Self, IdPurpose, '~Help', Edge + ColumnCount * ButtonStep, ButtonY, ButtonWidth, ButtonHeight)
    );
    inherited SetupWindow;
    ShowBounds('Initial', NoErrors);
end;

constructor TBoundsFrame.Init;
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

procedure TBoundsFrame.InitClientWindow;
begin
    ClientWnd := New(PBounds, Init(@Self, nil));
end;

procedure TBoundsApp.InitMainWindow;
begin
    MainWindow := New(PBoundsFrame, Init);
end;

begin
    App.Init(AppTitle);
    App.Run;
    App.Done;
end.
