program PMClip;
{$PMTYPE PM}

{ PM Clip Probe 1.0. All editors and buttons are stock PM controls.
  The owner reads them on command, without forcing a repaint. }

uses
    PMApp, Strings, OS2Def, OS2PMApi;

const
    { Help belongs to the probe, outside the measured control IDs. }
    IdPurpose = 975;
    HelpHandled = 0; { WM_HELP has no return data. }
    PurposeText = 'Check how overlapping controls clip text and receive input. ' +
        'Move B over A, select text backwards and click Read. ' +
        'Type again to see which entry kept the focus.';

    AppTitle = 'PM Clip Probe 1.0';
    NoResource = 0;
    NoHandle = 0;
    NoSize = 0;
    FirstItem = 0;
    FirstChar = 0;
    IdA = 101;
    IdB = 102;
    IdEditor = 103;
    IdList = 104;
    IdText = 111;
    IdVertical = 112;
    IdHorizontal = 113;
    IdStrip = 114;
    IdFront = 201;
    IdBehind = 202;
    IdMove = 203;
    IdTopA = 204;
    IdTopB = 205;
    IdRead = 206;
    IdClose = 207;
    IdRows = 301;
    IdEntryTitle = 311;
    IdEditorTitle = 312;
    IdListTitle = 313;

    { Limits include space for a long unwrapped line and a full page of rows. }
    MaxCaption = 104;
    EntryLimit = 150;
    Preview = 30;
    RowCount = 24;
    EditorLimit = 4096;
    LineBreak = #13#10;
    InitialA = 'A left  ABCDEFGHIJ  KLMNOPQRST  UVWXYZ  middle  0123456789  abcdefghij  right end';
    InitialB = 'B second field';

    { Dimensions in PM pels from the lower-left client corner. }
    Origin = 0;
    Sides = 2;
    Edge = 8;
    Gap = 6;
    ActionW = 80;
    ActionH = 26;
    ActionStep = ActionW + Gap;
    PageWidth = (IdClose - IdFront + 1) * ActionStep - Gap;
    ClientWidth = PageWidth + Sides * Edge;
    LineH = 19;
    OrderRow = 1;
    CommandRow = 2;
    EntryRow = 3;
    OtherRow = 4;
    EditorRow = 5;
    ListRow = 6;
    Readouts = ListRow;
    StatusY = Edge + ActionH + Gap;
    EditorY = StatusY + Readouts * LineH + Edge;
    EditorH = 154;
    EditorW = 340;
    ListX = 386;
    ListW = Edge + PageWidth - ListX - Edge;
    CaptionY = EditorY + EditorH + Gap;
    EntryY = CaptionY + LineH + Edge;
    EntryH = 38;
    EntryW = 402;
    OtherH = 24;
    OtherY = EntryY + (EntryH - OtherH) div 2;
    OtherX = 428;
    OtherW = Edge + PageWidth - OtherX;
    PartialX = Edge + EntryW - OtherW div 2;
    InsideX = Edge + (EntryW - OtherW) div 2;
    TitleY = EntryY + EntryH + Gap;
    ClientHeight = TitleY + LineH + Edge;

    { Each strip is covered only in the middle, leaving both arrows free. }
    MaskH = 26;
    MaskW = 92;
    TextX = Edge + (EntryW - MaskW) div 2;
    TextY = EntryY - 5;
    VerticalX = Edge + EditorW - 60;
    StripY = EditorY + (EditorH - MaskH) div 2;
    HorizontalX = Edge + (EditorW - MaskW) div 2;
    HorizontalY = EditorY - 4;
    StripX = Edge + PageWidth - MaskW;

type
    PValue = ^TValue;
    TValue = object(TEntryField)
        constructor InitValue(Owner: PWindowsObject; Id: Long; Caption: PChar; X, Y, W, H: Long);
        function Reading: String;
    end;

    PEditor = ^TEditor;
    TEditor = object(TMLE)
        Buffer: array[0..EditorLimit] of Char;

        constructor InitEditor(Owner: PWindowsObject);
        procedure SetupWindow; virtual;
        function Reading: String;
    end;

    PChoices = ^TChoices;
    TChoices = object(TListBox)
        constructor InitList(Owner: PWindowsObject);
        procedure SetupWindow; virtual;
        function Reading: String;
    end;

    PPush = ^TPush;
    TPush = object(TButton)
        constructor InitMask(Owner: PWindowsObject; Id: Long; Caption: PChar; X, Y: Long);
        constructor InitAction(Owner: PWindowsObject; Id: Long; Caption: PChar);
    end;

    PLine = ^TLine;
    TLine = object(TStatic)
        procedure Display(Text: String);
    end;

    PClipView = ^TClipView;
    TClipView = object(TWindow)
        A, B: PValue;
        Editor: PEditor;
        Choices: PChoices;
        Mask: array[IdText..IdStrip] of PPush;
        Counts: array[IdText..IdStrip] of Long;
        Lines: array[1..Readouts] of PLine;
        Last: String[MaxCaption];

        procedure SetupWindow; virtual;
        procedure Paint(PS: HPS; var Rect: RectL); virtual;
        function Tag(W: HWnd): String;
        function Order: String;
        procedure ReadValues;
        procedure MoveB;
        procedure WMCommand(var Msg: TMessage); virtual wm_First + wm_Command;
        procedure WMPurpose(var Msg: TMessage); virtual wm_First + wm_Help;
    end;

    PClipFrame = ^TClipFrame;
    TClipFrame = object(TFrameWindow)
        constructor Init;
        procedure InitClientWindow; virtual;
    end;

    TClipApp = object(TApplication)
        procedure InitMainWindow; virtual;
    end;

var
    App: TClipApp;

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

constructor TValue.InitValue(Owner: PWindowsObject; Id: Long; Caption: PChar; X, Y, W, H: Long);
begin
    inherited Init(Owner, Id, Caption, X, Y, W, H, EntryLimit);

    { The overlap test uses exact outer rectangles, including the queried
      X position. ES_MARGIN would add a font-dependent border outside them. }
    Attr.Style := (Attr.Style or ws_ClipSiblings) and not es_Margin;
end;

function TValue.Reading: String;
var
    Text: array[0..EntryLimit] of Char;
    StartPos, EndPos: SmallInt;
begin
    Text[0] := #0;

    GetText(Text, SizeOf(Text));
    GetSelection(StartPos, EndPos);

    Reading := 'first ' + Num(GetFirstChar) + '   sel ' + Num(StartPos) +
        ',' + Num(EndPos) + '   ' + System.Copy(StrPas(Text), 1, Preview);
end;

constructor TEditor.InitEditor(Owner: PWindowsObject);
begin
    inherited Init(Owner, IdEditor, nil, Edge, EditorY, EditorW, EditorH, EditorLimit);

    { PMApp supplies MLS_HSCROLL, MLS_VSCROLL and MLS_IGNORETAB. }
    Attr.Style := (Attr.Style or ws_ClipSiblings) and not mls_WordWrap;
end;

procedure TEditor.SetupWindow;
var
    I, Used: Long;
    Row: String;
begin
    inherited SetupWindow;

    Used := 0;

    for I := 1 to RowCount do
    begin
        Row := 'Line ' + Num(I) + '   A 0123456789   B 0123456789   C 0123456789   ' +
            'D 0123456789   E 0123456789   F 0123456789   G 0123456789';

        if I < RowCount then
            Row := Row + LineBreak;

        if Used + Length(Row) > EditorLimit then
            Break;

        StrPCopy(@Buffer[Used], Row);
        Inc(Used, Length(Row));
    end;

    SetText(Buffer);
    SetSelection(FirstChar, FirstChar);
end;

function TEditor.Reading: String;
var
    First, Line: Long;
begin
    First := GetFirstChar;
    Line := GetLineFromPos(First);
    Buffer[0] := #0;

    if Line >= FirstItem then
        GetLine(Buffer, SizeOf(Buffer), Line);

    Reading := 'MLE   lines ' + Num(GetNumLines) +
        '   first ' + Num(First) + '   sel ' + Num(GetSelection(mlfqs_MinSel)) +
        ',' + Num(GetSelection(mlfqs_MaxSel)) + '   ' + System.Copy(StrPas(Buffer), 1, Preview);
end;

constructor TChoices.InitList(Owner: PWindowsObject);
begin
    inherited Init(Owner, IdList, ListX, EditorY, ListW, EditorH);

    Attr.Style := Attr.Style or ws_ClipSiblings or ls_NoAdjustPos;
end;

procedure TChoices.SetupWindow;
var
    I: Long;
    Buffer: array[0..MaxCaption] of Char;
begin
    inherited SetupWindow;

    for I := 1 to RowCount do
        AddString(StrPCopy(Buffer, 'Item ' + Num(I) + '    ABCDEFGHIJKLMNOPQRST'));

    SetSelIndex(FirstItem);
end;

function TChoices.Reading: String;
var
    Text: array[0..MaxCaption] of Char;
    Index: Long;
begin
    Index := GetSelIndex;
    Text[0] := #0;

    if Index >= FirstItem then
        GetSelString(Text, SizeOf(Text));

    Reading := 'List   top ' + Num(GetTopIndex) + '   selection ' + Num(Index) + '   ' + StrPas(Text);
end;

constructor TPush.InitMask(Owner: PWindowsObject; Id: Long; Caption: PChar; X, Y: Long);
begin
    inherited Init(Owner, Id, Caption, X, Y, MaskW, MaskH, False);

    Attr.Style := Attr.Style or ws_ClipSiblings;
end;

constructor TPush.InitAction(Owner: PWindowsObject; Id: Long; Caption: PChar);
begin
    inherited Init(Owner, Id, Caption, Edge + (Id - IdFront) * ActionStep, Edge, ActionW, ActionH, False);

    { A mouse click on Read can sample focus without taking it. }
    if Id = IdRead then
        Attr.Style := Attr.Style or bs_NoPointerFocus;
end;

procedure TLine.Display(Text: String);
var
    Buffer: array[0..MaxCaption] of Char;
begin
    SetText(StrPCopy(Buffer, Copy(Text, 1, MaxCaption)));
end;

function TClipView.Tag(W: HWnd): String;
begin
    if W = A^.HWindow then
        Tag := 'A'
    else if W = B^.HWindow then
        Tag := 'B'
    else if W = Editor^.HWindow then
        Tag := 'M'
    else if W = Choices^.HWindow then
        Tag := 'L'
    else if W = Mask[IdText]^.HWindow then
        Tag := 'T'
    else if W = Mask[IdVertical]^.HWindow then
        Tag := 'V'
    else if W = Mask[IdHorizontal]^.HWindow then
        Tag := 'H'
    else if W = Mask[IdStrip]^.HWindow then
        Tag := 'S'
    else
        Tag := '';
end;

function TClipView.Order: String;
var
    W: HWnd;
    I: Long;
    S, Name: String;
    Pos: Swp;
begin
    S := 'Top';
    W := WinQueryWindow(HWindow, qw_Top);

    for I := 1 to ChildNr do
    begin
        if W = NoHandle then
            Break;

        Name := Tag(W);

        if Name <> '' then
            S := S + ' ' + Name;

        W := WinQueryWindow(W, qw_Next);
    end;

    if WinQueryWindowPos(B^.HWindow, Pos) then
        S := S + '    B x ' + Num(Pos.X);

    W := WinQueryFocus(hwnd_Desktop);
    Name := Tag(W);

    if Name = '' then
        Name := Num(W);

    Order := S + '    Focus ' + Name;
end;

procedure TClipView.ReadValues;
var
    I: Long;
    S: String;
begin
    Lines[OrderRow]^.Display(Order);

    S := 'WM_COMMAND';

    for I := IdText to IdStrip do
        S := S + '   ' + Tag(Mask[I]^.HWindow) + ' ' + Num(Counts[I]);

    Lines[CommandRow]^.Display(S + '    ' + Last);
    Lines[EntryRow]^.Display('A   ' + A^.Reading);
    Lines[OtherRow]^.Display('B   ' + B^.Reading);
    Lines[EditorRow]^.Display(Editor^.Reading);
    Lines[ListRow]^.Display(Choices^.Reading);
end;

procedure TClipView.MoveB;
var
    Pos: Swp;
    X: Long;
begin
    if not WinQueryWindowPos(B^.HWindow, Pos) then
    begin
        Last := 'B position query failed';

        Exit;
    end;

    case Pos.X of
        OtherX:
            X := PartialX;

        PartialX:
            X := InsideX;

        else
            X := OtherX;
    end;

    { PMApp has no child Move method. Preserve size and sibling order. }
    Last := 'Move B ' + Flag(WinSetWindowPos(B^.HWindow, NoHandle, X, OtherY, NoSize, NoSize, swp_Move));
end;

procedure TClipView.WMCommand(var Msg: TMessage);
var
    I: Long;
    S: String;
begin
    case Msg.Param1Lo of
        IdText..IdStrip:
            begin
                Inc(Counts[Msg.Param1Lo]);

                Last := 'id ' + Num(Msg.Param1Lo) + '   source ' + Num(Msg.Param2Lo) +
                    '   pointer ' + Num(Msg.Param2Hi);
            end;

        IdFront, IdBehind:
            begin
                if Msg.Param1Lo = IdFront then
                    S := 'Top'
                else
                    S := 'Bottom';

                for I := IdText to IdStrip do
                    if Msg.Param1Lo = IdFront then
                        S := S + ' ' + Flag(Mask[I]^.SetZOrderTop)
                    else
                        S := S + ' ' + Flag(Mask[I]^.SetZOrderBottom);

                Last := S;
            end;

        IdMove:
            MoveB;

        IdTopA:
            Last := 'A top ' + Flag(A^.SetZOrderTop);

        IdTopB:
            Last := 'B top ' + Flag(B^.SetZOrderTop);

        IdRead:
            Last := 'Read';

        IdClose:
            begin
                Application^.Quit(True);

                Exit;
            end;

        else
            inherited WMCommand(Msg);

            Exit;
    end;

    ReadValues;
end;

procedure TClipView.WMPurpose(var Msg: TMessage);
begin
    if Msg.Param1Lo <> IdPurpose then
    begin
        DefWndProc(Msg);

        Exit;
    end;

    ShowMessage(HWindow, PurposeText, AppTitle);

    Msg.Result := HelpHandled;
end;

procedure TClipView.SetupWindow;
var
    Action: PPush;
    Info: PLine;
    I: Long;
    Purpose: PHelpButton;
begin
    A := New(PValue, InitValue(@Self, IdA, InitialA, Edge, EntryY, EntryW, EntryH));
    B := New(PValue, InitValue(@Self, IdB, InitialB, OtherX, OtherY, OtherW, OtherH));
    Editor := New(PEditor, InitEditor(@Self));
    Choices := New(PChoices, InitList(@Self));

    Mask[IdText] := New(PPush, InitMask(@Self, IdText, 'T  Text', TextX, TextY));
    Mask[IdVertical] := New(PPush, InitMask(@Self, IdVertical, 'V  Vertical', VerticalX, StripY));
    Mask[IdHorizontal] := New(
        PPush,
        InitMask(@Self, IdHorizontal, 'H  Horizontal', HorizontalX, HorizontalY)
    );
    Mask[IdStrip] := New(PPush, InitMask(@Self, IdStrip, 'S  List', StripX, StripY));

    New(
        Info,
        Init(
            @Self,
            IdEntryTitle,
            'Entry A and B   /   Move B cycles through three positions',
            Edge,
            TitleY,
            PageWidth - ActionStep,
            LineH,
            MaxCaption
        )
    );
    New(
        Info,
        Init(@Self, IdEditorTitle, 'M   Multiline editor', Edge, CaptionY, EditorW, LineH, MaxCaption)
    );
    New(Info, Init(@Self, IdListTitle, 'L   List box', ListX, CaptionY, ListW, LineH, MaxCaption));

    for I := 1 to Readouts do
        Lines[I] := New(
            PLine,
            Init(
                @Self,
                IdRows + I - 1,
                nil,
                Edge,
                StatusY + (Readouts - I) * LineH,
                PageWidth,
                LineH,
                MaxCaption
            )
        );

    New(Action, InitAction(@Self, IdFront, 'Covers'));
    New(Action, InitAction(@Self, IdBehind, 'Behind'));
    New(Action, InitAction(@Self, IdMove, 'Move B'));
    New(Action, InitAction(@Self, IdTopA, 'A top'));
    New(Action, InitAction(@Self, IdTopB, 'B top'));
    New(Action, InitAction(@Self, IdRead, 'Read'));
    New(Action, InitAction(@Self, IdClose, 'Close'));
    New(
        Purpose,
        Init(
            @Self,
            IdPurpose,
            '~Help',
            Edge + PageWidth - ActionW,
            TitleY + (LineH - ActionH) div Sides,
            ActionW,
            ActionH
        )
    );
    inherited SetupWindow;

    for I := IdText to IdStrip do
        Counts[I] := 0;

    Last := 'Ready';

    ReadValues;
end;

procedure TClipView.Paint(PS: HPS; var Rect: RectL);
begin
    WinFillRect(PS, Rect, sysclr_DialogBackground);
end;

constructor TClipFrame.Init;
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

procedure TClipFrame.InitClientWindow;
begin
    ClientWnd := New(PClipView, Init(@Self, nil));
end;

procedure TClipApp.InitMainWindow;
begin
    MainWindow := New(PClipFrame, Init);
end;

begin
    App.Init(AppTitle);
    App.Run;
    App.Done;
end.
