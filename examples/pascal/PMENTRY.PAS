program PMEntry;
{$PMTYPE PM}

{ PM Entry Probe 1.0. All results come from the running controls.
  The trace is private to this process and wraps without writing a file. }

uses
    PMApp, Strings, OS2Def, OS2PMApi;

const
    { Help belongs to the probe, outside the measured control IDs. }
    IdPurpose = 975;
    HelpHandled = 0; { WM_HELP has no return data. }
    PurposeText = 'Compare entry field styles and an editable combo box. ' +
        'Move the caret beyond the visible text, then change focus. ' +
        'Read the first visible character and the notifications.';

    AppTitle = 'PM Entry Probe 1.0';
    NoHandle = 0;
    NoResource = 0;
    NoParameter = 0;
    RefreshMsg = wm_User + 1; { Sample again after a focus or scroll callback. }

    IdLeft = 101;
    IdFixed = 102;
    IdRight = 103;
    IdCombo = 104;
    IdSkip = 111;
    IdZero = 112;
    IdInvalid = 113;
    IdQuery = 114;
    IdFocus = 115;
    IdClear = 116;
    IdClose = 117;
    IdNote = 120;
    IdHeading = 121;
    IdNames = 130;
    IdResults = 140;
    IdLog = 150;

    { Each character occupies one code-page byte. PM offsets start at zero. }
    Prefix = 'BEGIN:';
    FullText = Prefix + 'Alpha Bravo Charlie Delta Echo Foxtrot Golf Hotel';
    ShortText = Prefix + 'Alpha Bravo';
    SkipPrefix = Length(Prefix);
    FirstOffset = 0;
    Limit = 80;
    PastEnd = Limit + 1;
    MaxCaption = 120;
    LogCount = 12; { Keep the full focus, offset and reset sequence on screen. }

    { Coordinates in PM pels from the lower left of the client. }
    Origin = 0;
    FrameSides = 2;
    Edge = 10;
    Gap = 6;
    LineHeight = 17;
    RowHeight = 30;
    EditHeight = 22;
    ListHeight = 84;
    ButtonHeight = 26;
    PageWidth = 596; { Width of the entry results and trace in PM pels. }
    Actions = IdClose - IdSkip + 1;
    ButtonStep = (PageWidth + Gap) div (Actions + 1); { Include Help. }
    ButtonWidth = ButtonStep - Gap;
    NameWidth = 146;
    EditWidth = 204;
    EditX = Edge + NameWidth + Gap;
    ResultX = EditX + EditWidth + Edge;
    ClientWidth = 2 * Edge + PageWidth;
    ResultWidth = ClientWidth - ResultX - Edge;
    HeadingY = Edge + LogCount * LineHeight;
    ButtonsY = HeadingY + LineHeight + Edge;
    NoteY = ButtonsY + ButtonHeight + Edge;
    ComboY = NoteY + LineHeight + Edge;
    TopY = ComboY + (IdCombo - IdLeft) * RowHeight;
    ClientHeight = TopY + EditHeight + Edge;

type
    PValue = ^TValue;
    TValue = object(TEntryField)
        constructor InitValue(Owner: PWindowsObject; Id, Y: Long; Text: PChar; Style: Long);
    end;

    PEditable = ^TEditable;
    TEditable = object(TComboBox)
        procedure SetupWindow; virtual;
    end;

    PAction = ^TAction;
    TAction = object(TButton)
        constructor InitAction(Owner: PWindowsObject; Id: Long; Caption: PChar);
    end;

    PLine = ^TLine;
    TLine = object(TStatic)
        procedure Display(Text: String);
    end;

    PEntryView = ^TEntryView;
    TEntryView = object(TWindow)
        Entries: array[IdLeft..IdRight] of PValue;
        Combo: PEditable;
        Results: array[IdLeft..IdCombo] of PLine;
        LastSet: array[IdLeft..IdCombo] of String[12];
        Rows: array[1..LogCount] of PLine;
        Serial: Long;
        Ready, Pending: Boolean;

        procedure SetupWindow; virtual;
        procedure Paint(PS: HPS; var Rect: RectL); virtual;
        procedure LabelAt(Id, Y: Long; Caption: PChar);
        procedure ClearLog;
        procedure Log(Text: String);
        function First(Id: Long): SmallInt;
        function FocusName: String;
        procedure ReadValues;
        procedure TryOffset(Offset: SmallInt);
        procedure WMRefresh(var Msg: TMessage); virtual wm_First + RefreshMsg;
        procedure WMControl(var Msg: TMessage); virtual wm_First + wm_Control;
        procedure WMCommand(var Msg: TMessage); virtual wm_First + wm_Command;
        procedure WMPurpose(var Msg: TMessage); virtual wm_First + wm_Help;
    end;

    PEntryFrame = ^TEntryFrame;
    TEntryFrame = object(TFrameWindow)
        constructor Init;
        procedure InitClientWindow; virtual;
    end;

    TEntryApp = object(TApplication)
        procedure InitMainWindow; virtual;
    end;

var
    App: TEntryApp;

function Number(Value: Long): String;
var
    S: String;
begin
    Str(Value, S);

    Number := S;
end;

constructor TValue.InitValue(Owner: PWindowsObject; Id, Y: Long; Text: PChar; Style: Long);
begin
    { TEntryField.SetupWindow passes its length straight to SetTextLimit. }
    inherited Init(Owner, Id, Text, EditX, Y, EditWidth, EditHeight, Limit);

    { TEntryField supplies ES_AUTOSCROLL. Change only the experiment bits. }
    Attr.Style := (Attr.Style and not (es_AutoScroll or es_Center or es_Right)) or Style;
end;

procedure TEditable.SetupWindow;
begin
    inherited SetupWindow;
    AddString(FullText);
    AddString(ShortText);
    SetText(FullText);
end;

constructor TAction.InitAction(Owner: PWindowsObject; Id: Long; Caption: PChar);
begin
    inherited Init(
        Owner,
        Id,
        Caption,
        Edge + (Id - IdSkip) * ButtonStep,
        ButtonsY,
        ButtonWidth,
        ButtonHeight,
        False
    );

    { Clicking Query should leave the current entry focused. }
    Attr.Style := Attr.Style or bs_NoPointerFocus;
end;

procedure TLine.Display(Text: String);
var
    Buffer: array[0..MaxCaption] of Char;
begin
    SetText(StrPCopy(Buffer, Copy(Text, 1, MaxCaption)));
end;

procedure TEntryView.LabelAt(Id, Y: Long; Caption: PChar);
var
    Line: PLine;
begin
    New(Line, Init(@Self, IdNames + Id - IdLeft, Caption, Edge, Y, NameWidth, EditHeight, MaxCaption));

    Results[Id] := New(
        PLine,
        Init(@Self, IdResults + Id - IdLeft, nil, ResultX, Y, ResultWidth, EditHeight, MaxCaption)
    );
end;

procedure TEntryView.ClearLog;
var
    I: Long;
begin
    Serial := 0;

    for I := 1 to LogCount do
        Rows[I]^.Display('');
end;

procedure TEntryView.Log(Text: String);
begin
    Inc(Serial);
    Rows[1 + (Serial - 1) mod LogCount]^.Display(Number(Serial) + '   ' + Text);
end;

function TEntryView.First(Id: Long): SmallInt;
begin
    if Id = IdCombo then
        First := Combo^.GetFirstChar
    else
        First := Entries[Id]^.GetFirstChar;
end;

function TEntryView.FocusName: String;
var
    Window: HWnd;
    Id: Long;
begin
    Window := WinQueryFocus(hwnd_Desktop);

    if Window = NoHandle then
        FocusName := '-'
    else if Window = Combo^.HWindow then
        FocusName := Number(IdCombo)
    else
    begin
        for Id := IdLeft to IdRight do
            if Entries[Id]^.HWindow = Window then
            begin
                FocusName := Number(Id);

                Exit;
            end;

        FocusName := 'hwnd ' + Number(Window);
    end;
end;

{ The bracketed character is calculated from the queried offset and the
  current text, independently of which glyph PM actually paints at left. }
procedure TEntryView.ReadValues;
var
    Id, Offset, Count: Long;
    Text: array[0..Limit] of Char;
    Initial: String;
begin
    for Id := IdLeft to IdCombo do
    begin
        Offset := First(Id);

        if Id = IdCombo then
            Count := Combo^.GetText(Text, SizeOf(Text))
        else
            Count := Entries[Id]^.GetText(Text, SizeOf(Text));

        if (Offset < FirstOffset) or (Offset >= Count) or (Offset > Limit) then
            Initial := '-'
        else if Text[Offset] = ' ' then
            Initial := 'space'
        else
            Initial := Text[Offset];

        Results[Id]^.Display(
            'Set ' + LastSet[Id] + '   First ' + Number(Offset) +
                ' [' + Initial + ']   Length ' + Number(Count)
        );
    end;
end;

procedure TEntryView.TryOffset(Offset: SmallInt);
var
    Id: Long;
    Accepted: Bool;
begin
    Log('Request ' + Number(Offset) + '    Focus ' + FocusName);

    for Id := IdLeft to IdCombo do
    begin
        if Id = IdCombo then
            Accepted := Combo^.SetFirstChar(Offset)
        else
            Accepted := Entries[Id]^.SetFirstChar(Offset);

        if Accepted then
            LastSet[Id] := 'TRUE'
        else
            LastSet[Id] := 'FALSE';
    end;

    ReadValues;
end;

{ Code 2 is EN_KILLFOCUS on an entry and CBN_EFSCROLL on a combo.
  Keep unknown notification codes visible for the eCS comparison. }
function Notice(Id, Code: Long): String;
begin
    Notice := 'WM_CONTROL';

    if Id = IdCombo then
        case Code of
            cbn_EFChange:
                Notice := 'CBN_EFCHANGE';

            cbn_EFScroll:
                Notice := 'CBN_EFSCROLL';

            cbn_LBSelect:
                Notice := 'CBN_LBSELECT';

            cbn_ShowList:
                Notice := 'CBN_SHOWLIST';

            cbn_Enter:
                Notice := 'CBN_ENTER';
        end
    else
        case Code of
            en_SetFocus:
                Notice := 'EN_SETFOCUS';

            en_KillFocus:
                Notice := 'EN_KILLFOCUS';

            en_Change:
                Notice := 'EN_CHANGE';

            en_Scroll:
                Notice := 'EN_SCROLL';

            en_Overflow:
                Notice := 'EN_OVERFLOW';
        end;
end;

procedure TEntryView.WMControl(var Msg: TMessage);
var
    Id, Code: Long;
begin
    Id := Msg.Param1Lo;
    Code := Msg.Param1Hi;

    if Ready and (Id >= IdLeft) and (Id <= IdCombo) then
    begin
        Log(
            Number(Id) + '   ' + Notice(Id, Code) + ' (' + Number(Code) +
                ')   First ' + Number(First(Id)) + '   Focus ' + FocusName +
                '   mp2 ' + Number(Msg.Param2)
        );

        if not Pending then
            Pending := WinPostMsg(HWindow, RefreshMsg, NoParameter, NoParameter);
    end;

    inherited WMControl(Msg);
end;

procedure TEntryView.WMRefresh(var Msg: TMessage);
begin
    Pending := False;

    if Ready then
        ReadValues;
end;

procedure TEntryView.WMCommand(var Msg: TMessage);
begin
    case Msg.Param1Lo of
        IdSkip:
            TryOffset(SkipPrefix);

        IdZero:
            TryOffset(FirstOffset);

        IdInvalid:
            TryOffset(PastEnd);

        IdQuery:
            begin
                Log('Query    Focus ' + FocusName);
                ReadValues;
            end;

        IdFocus:
            Entries[IdLeft]^.Focus;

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

procedure TEntryView.Paint(PS: HPS; var Rect: RectL);
begin
    WinFillRect(PS, Rect, sysclr_DialogBackground);
end;

procedure TEntryView.WMPurpose(var Msg: TMessage);
begin
    if Msg.Param1Lo <> IdPurpose then
    begin
        DefWndProc(Msg);

        Exit;
    end;

    ShowMessage(HWindow, PurposeText, AppTitle);

    Msg.Result := HelpHandled;
end;

procedure TEntryView.SetupWindow;
var
    Line: PLine;
    Button: PAction;
    I, Y: Long;
    Purpose: PHelpButton;
begin
    Ready := False;
    Pending := False;
    Y := TopY;

    LabelAt(IdLeft, Y, '101  Left + autoscroll');

    Entries[IdLeft] := New(PValue, InitValue(@Self, IdLeft, Y, FullText, es_Left or es_AutoScroll));

    Dec(Y, RowHeight);
    LabelAt(IdFixed, Y, '102  Left, no scroll');

    Entries[IdFixed] := New(PValue, InitValue(@Self, IdFixed, Y, ShortText, es_Left));

    Dec(Y, RowHeight);
    LabelAt(IdRight, Y, '103  Right + autoscroll');

    Entries[IdRight] := New(PValue, InitValue(@Self, IdRight, Y, ShortText, es_Right or es_AutoScroll));

    LabelAt(IdCombo, ComboY, '104  Editable combo');

    { TComboBox.SetupWindow subtracts one byte for the terminating NUL. }
    Combo := New(
        PEditable,
        Init(
            @Self,
            IdCombo,
            EditX,
            ComboY + EditHeight - ListHeight,
            EditWidth,
            ListHeight,
            cbs_DropDown,
            Limit + 1
        )
    );

    New(
        Line,
        Init(
            @Self,
            IdNote,
            'Skip BEGIN: with offset 6. Compare [A] to the visible text. Try Tab and Query.',
            Edge,
            NoteY,
            PageWidth,
            LineHeight,
            MaxCaption
        )
    );
    New(Button, InitAction(@Self, IdSkip, '~Skip 6'));
    New(Button, InitAction(@Self, IdZero, '~Reset 0'));
    New(Button, InitAction(@Self, IdInvalid, '~Invalid 81'));
    New(Button, InitAction(@Self, IdQuery, '~Query'));
    New(Button, InitAction(@Self, IdFocus, '~Focus 101'));
    New(Button, InitAction(@Self, IdClear, 'C~lear log'));
    New(Button, InitAction(@Self, IdClose, 'Close'));

    New(
        Line,
        Init(
            @Self,
            IdHeading,
            'WM_CONTROL   /   First at callback   /   Focus ID or handle   /   Raw mp2',
            Edge,
            HeadingY,
            PageWidth,
            LineHeight,
            MaxCaption
        )
    );

    for I := 1 to LogCount do
        Rows[I] := New(
            PLine,
            Init(
                @Self,
                IdLog + I - 1,
                nil,
                Edge,
                HeadingY - I * LineHeight,
                PageWidth,
                LineHeight,
                MaxCaption
            )
        );

    New(
        Purpose,
        Init(@Self, IdPurpose, '~Help', Edge + Actions * ButtonStep, ButtonsY, ButtonWidth, ButtonHeight)
    );
    inherited SetupWindow;

    for I := IdLeft to IdCombo do
        LastSet[I] := '-';

    ClearLog;
    ReadValues;

    Ready := True;
end;

constructor TEntryFrame.Init;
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

procedure TEntryFrame.InitClientWindow;
begin
    ClientWnd := New(PEntryView, Init(@Self, nil));
end;

procedure TEntryApp.InitMainWindow;
begin
    MainWindow := New(PEntryFrame, Init);
end;

begin
    App.Init(AppTitle);
    App.Run;
    App.Done;
end.
