program PMINI;
{$PMTYPE PM}
{$H-}

{ PM INI Editor 1.0. This PMApp example uses the OS/2 profile API for
  every lookup and update. Only Save writes a value. Opening a missing
  private profile asks PM to create that file. }

uses
    PMApp, Strings, OS2Def, OS2Base, OS2PMApi;

const
    AppTitle = 'PM INI Editor 1.0';
    Purpose = 'Inspect OS/2 application settings. Choose a profile, application and key. ' +
        'Type a new name to add an entry. Save writes text with its final zero or hex bytes exactly. ' +
        'Revert discards edits. Enter a different path and use Open / create for a private file.';
    NoResource = 0;
    NoProfile = 0;
    Handled = 0;
    FirstItem = 0;
    FirstByte = 0;
    NoBytes = 0;
    TerminatorBytes = 1;
    NameLimit = 240; { Leave headroom in a VP short string. }
    TextLimit = 254;
    ProfileLimit = 65535; { OS/2 binary INI record lengths are USHORTs. }
    PageBytes = 16; { One visible row of paired hex digits. }
    HexBase = 16;
    HexDigits: String[HexBase] = '0123456789ABCDEF';
    InvalidDigit = -1;

    IdUser = 101;
    IdSystem = 102;
    IdOpen = 103;
    IdPath = 104;
    IdCaption = 105;
    IdAppName = 111;
    IdKeyName = 112;
    IdApps = 113;
    IdKeys = 114;
    IdData = 121;
    IdMode = 122;
    IdPrevious = 123;
    IdNext = 124;
    IdSave = 131;
    IdRevert = 132;
    IdHelp = 133;
    IdStatus = 134;
    StaticID = $FFFF;

    { Lower-left PM coordinates. ES_MARGIN surrounds each requested text cell. }
    Origin = 0;
    Sides = 2; { Opposite edges of a rectangle. }
    NameColumns = 2; { Application and key lists. }
    SourceButtons = 2; { User and System precede the path. }
    ModeButtons = 3; { Format, Previous and Next. }
    Edge = 10;
    Gap = 8;
    EditMargin = 4;
    LineHeight = 16;
    EditHeight = LineHeight + Sides * EditMargin;
    ButtonWidth = 80;
    ButtonHeight = 26;
    ButtonStep = ButtonWidth + Gap;
    OpenWidth = 112;
    ColumnWidth = 270;
    ListHeight = 124;
    LeftX = Edge;
    RightX = LeftX + ColumnWidth + Gap;
    ContentWidth = NameColumns * ColumnWidth + Gap;
    ClientWidth = ContentWidth + Sides * Edge;
    RightEdge = ClientWidth - Edge;
    PathX = LeftX + SourceButtons * ButtonStep;
    OpenX = RightEdge - OpenWidth;
    HelpX = RightEdge - ButtonWidth;
    ActionY = Edge;
    StatusY = ActionY + ButtonHeight + Gap;
    ValueY = StatusY + LineHeight + Gap;
    ModeY = ValueY + EditHeight + Gap;
    ListY = ModeY + ButtonHeight + Gap;
    NameY = ListY + ListHeight + Gap;
    LabelY = NameY + EditHeight + Gap;
    CaptionY = LabelY + LineHeight + Gap;
    SourceY = CaptionY + LineHeight + Gap;
    ClientHeight = SourceY + ButtonHeight + Edge;

type
    TText = array[0..TextLimit] of Char;
    TBytes = array[FirstByte..ProfileLimit - 1] of Byte;

    PLine = ^TLine;
    TLine = object(TStatic)
        procedure Display(S: String);
    end;

    PField = ^TField;
    TField = object(TEntryField)
        constructor InitField(Owner: PWindowsObject; Id, X, Y, W, Limit: LongInt);
        function Value: String;
        procedure Display(S: String);
    end;

    PNames = ^TNames;
    TNames = object(TListBox)
        constructor InitList(Owner: PWindowsObject; Id, X: LongInt);
        function Chosen: String;
        function Populate(Profile: HINI; Section: PChar; Wanted: String): Boolean;
    end;

    PAction = ^TAction;
    TAction = object(TButton)
        constructor InitAction(Owner: PWindowsObject; Id, X, Y: LongInt; Caption: PChar);
    end;

    PEditor = ^TEditor;
    TEditor = object(TWindow)
        Profile: HINI;
        PrivateFile, Updating, Hex, Loaded, Readable: Boolean;
        DataSize, Offset: LongInt;
        Original, CurrentApp, CurrentKey: String;
        UserPath, SystemPath, CurrentPath: String;
        Apps, Keys: PNames;
        AppName, KeyName, Data, Path: PField;
        CaptionLine, FormatLine, Status: PLine;
        Mode, PrevPage, NextPage, SaveButton: PAction;

        procedure SetupWindow; virtual;
        destructor Done; virtual;
        procedure Paint(PS: HPS; var R: RectL); virtual;
        procedure Switch(Handle: HINI; Title: String);
        procedure OpenPrivate;
        procedure Refresh(AppWanted, KeyWanted: String);
        procedure SelectApp(KeyWanted: String);
        procedure SelectKey;
        procedure Render;
        function CanSwitch: Boolean;
        function MatchesStored(Section, Key: PChar): Boolean;
        function PrepareValue(var NewSize: LongInt): Boolean;
        procedure Save;
        procedure WMCommand(var Msg: TMessage); virtual wm_First + wm_Command;
        procedure WMControl(var Msg: TMessage); virtual wm_First + wm_Control;
        procedure WMHelp(var Msg: TMessage); virtual wm_First + wm_Help;
    end;

    PEditorFrame = ^TEditorFrame;
    TEditorFrame = object(TFrameWindow)
        constructor Init;
        procedure InitClientWindow; virtual;
    end;

    TEditorApp = object(TApplication)
        procedure InitMainWindow; virtual;
    end;

var
    App: TEditorApp;

    { The editor has one client. Keep large PM buffers off the stack. }
    Names: array[FirstByte..ProfileLimit] of Char;
    Stored, Proposed: TBytes;

function Number(N: LongInt): String;
var
    S: String;
begin
    Str(N, S);

    Number := S;
end;

function HexDigit(C: Char): LongInt;
begin
    HexDigit := Pos(UpCase(C), HexDigits) - 1;
end;

{ Only a single terminated printable string can round-trip through an entry. }
function IsText(Size: LongInt): Boolean;
var
    I: LongInt;
begin
    IsText := False;

    if (Size < TerminatorBytes) or (Size > TextLimit + TerminatorBytes) then
        Exit;

    if Stored[Size - TerminatorBytes] <> Ord(#0) then
        Exit;

    for I := FirstByte to Size - TerminatorBytes - 1 do
        if Stored[I] < Ord(' ') then
            Exit;

    IsText := True;
end;

procedure TLine.Display(S: String);
var
    Buffer: TText;
begin
    SetText(StrPCopy(Buffer, S));
end;

constructor TField.InitField(Owner: PWindowsObject; Id, X, Y, W, Limit: LongInt);
begin
    inherited Init(
        Owner,
        Id,
        nil,
        X + EditMargin,
        Y + EditMargin,
        W - Sides * EditMargin,
        LineHeight,
        Limit
    );
end;

function TField.Value: String;
var
    Buffer: TText;
begin
    GetText(Buffer, SizeOf(Buffer));

    Value := StrPas(Buffer);
end;

procedure TField.Display(S: String);
var
    Buffer: TText;
begin
    SetText(StrPCopy(Buffer, S));
end;

constructor TAction.InitAction(Owner: PWindowsObject; Id, X, Y: LongInt; Caption: PChar);
begin
    inherited Init(Owner, Id, Caption, X, Y, ButtonWidth, ButtonHeight, False);
end;

constructor TNames.InitList(Owner: PWindowsObject; Id, X: LongInt);
begin
    inherited Init(Owner, Id, X, ListY, ColumnWidth, ListHeight);

    Attr.Style := Attr.Style or ls_NoAdjustPos or ls_HorzScroll;
end;

function TNames.Chosen: String;
var
    Buffer: TText;
begin
    Chosen := '';

    if GetSelIndex < FirstItem then
        Exit;

    GetSelString(Buffer, SizeOf(Buffer));

    Chosen := StrPas(Buffer);
end;

{ A null section enumerates applications. The returned byte count omits
  the extra NUL after the last entry. Never display a partial name. }
function TNames.Populate(Profile: HINI; Section: PChar; Wanted: String): Boolean;
var
    Count, I, Start, Target: LongInt;
begin
    Populate := False;

    ClearList;

    Count := NoBytes;

    if not PrfQueryProfileSize(Profile, Section, nil, Count) then
    begin
        Populate := True;

        Exit;
    end;

    if (Count <= NoBytes) or (Count > SizeOf(Names)) then
        Exit;

    if not PrfQueryProfileData(Profile, Section, nil, @Names, Count) then
        Exit;

    Target := FirstItem;
    I := FirstByte;

    while I < Count do
    begin
        Start := I;

        while (I < Count) and (Names[I] <> #0) do
            Inc(I);

        if (I >= Count) or (I - Start > NameLimit) then
            Exit;

        if I = Start then
            Break;

        if StrPas(@Names[Start]) = Wanted then
            Target := GetCount;

        if SmallInt(AddString(@Names[Start])) < FirstItem then
            Exit;

        Inc(I);
    end;

    if GetCount > FirstItem then
        SetSelIndex(Target);

    Populate := True;
end;

procedure TEditor.SetupWindow;
var
    Action: PAction;
    LabelLine: PLine;
    Help: PHelpButton;
    Files: PrfProfile;
    UserName, SystemName: TText;
begin
    Updating := True;
    Profile := NoProfile;
    PrivateFile := False;

    New(Action, InitAction(@Self, IdUser, LeftX, SourceY, '~User'));
    New(Action, InitAction(@Self, IdSystem, LeftX + ButtonStep, SourceY, '~System'));

    Path := New(PField, InitField(@Self, IdPath, PathX, SourceY, OpenX - PathX - Gap, NameLimit));

    New(Action, Init(@Self, IdOpen, '~Open / create', OpenX, SourceY, OpenWidth, ButtonHeight, False));

    CaptionLine := New(
        PLine,
        Init(@Self, IdCaption, nil, LeftX, CaptionY, ContentWidth, LineHeight, TextLimit)
    );

    New(LabelLine, Init(@Self, StaticID, 'Application', LeftX, LabelY, ColumnWidth, LineHeight, TextLimit));
    New(LabelLine, Init(@Self, StaticID, 'Key', RightX, LabelY, ColumnWidth, LineHeight, TextLimit));

    AppName := New(PField, InitField(@Self, IdAppName, LeftX, NameY, ColumnWidth, NameLimit));
    KeyName := New(PField, InitField(@Self, IdKeyName, RightX, NameY, ColumnWidth, NameLimit));
    Apps := New(PNames, InitList(@Self, IdApps, LeftX));
    Keys := New(PNames, InitList(@Self, IdKeys, RightX));
    Mode := New(PAction, InitAction(@Self, IdMode, LeftX, ModeY, 'He~x'));
    FormatLine := New(
        PLine,
        Init(
            @Self,
            StaticID,
            nil,
            LeftX + ButtonStep,
            ModeY + EditMargin,
            ContentWidth - ModeButtons * ButtonStep,
            LineHeight,
            TextLimit
        )
    );
    PrevPage := New(PAction, InitAction(@Self, IdPrevious, HelpX - ButtonStep, ModeY, '~Previous'));
    NextPage := New(PAction, InitAction(@Self, IdNext, HelpX, ModeY, '~Next'));
    Data := New(PField, InitField(@Self, IdData, LeftX, ValueY, ContentWidth, TextLimit));
    Status := New(PLine, Init(@Self, IdStatus, nil, LeftX, StatusY, ContentWidth, LineHeight, TextLimit));
    SaveButton := New(PAction, InitAction(@Self, IdSave, LeftX, ActionY, 'Sa~ve'));

    New(Action, InitAction(@Self, IdRevert, LeftX + ButtonStep, ActionY, '~Revert'));
    New(Help, Init(@Self, IdHelp, '~Help', HelpX, ActionY, ButtonWidth, ButtonHeight));
    inherited SetupWindow;

    Files.cchUserName := SizeOf(UserName);
    Files.pszUserName := @UserName;
    Files.cchSysName := SizeOf(SystemName);
    Files.pszSysName := @SystemName;
    UserPath := '';
    SystemPath := '';

    if PrfQueryProfile(HAnchor, @Files) then
    begin
        UserPath := StrPas(@UserName);
        SystemPath := StrPas(@SystemName);
    end;

    Switch(HINI_UserProfile, 'User profile');
end;

destructor TEditor.Done;
begin
    if PrivateFile then
        PrfCloseProfile(Profile);

    inherited Done;
end;

procedure TEditor.Paint(PS: HPS; var R: RectL);
begin
    WinFillRect(PS, R, sysclr_DialogBackground);
end;

procedure TEditor.Switch(Handle: HINI; Title: String);
begin
    if PrivateFile then
        PrfCloseProfile(Profile);

    Profile := Handle;
    PrivateFile := (Profile <> HINI_UserProfile) and (Profile <> HINI_SystemProfile);

    if Handle = HINI_UserProfile then
        CurrentPath := UserPath
    else if Handle = HINI_SystemProfile then
        CurrentPath := SystemPath
    else
        CurrentPath := Title;

    Path^.Display(CurrentPath);
    CaptionLine^.Display(Title);
    Refresh('', '');
end;

procedure TEditor.OpenPrivate;
const
    PathsEqual = 0; { StrIComp returns zero for a case-insensitive match. }

var
    Buffer, Known: TText;
    Handle: HINI;
begin
    StrPCopy(Buffer, Path^.Value);

    if StrIComp(Buffer, StrPCopy(Known, UserPath)) = PathsEqual then
    begin
        Switch(HINI_UserProfile, 'User profile');

        Exit;
    end;

    if StrIComp(Buffer, StrPCopy(Known, SystemPath)) = PathsEqual then
    begin
        Switch(HINI_SystemProfile, 'System profile');

        Exit;
    end;

    Handle := PrfOpenProfile(HAnchor, Buffer);

    if Handle = NoProfile then
        Status^.Display('Cannot open this private profile. Check the path and INI format.')
    else
        Switch(Handle, Path^.Value);
end;

procedure TEditor.Refresh(AppWanted, KeyWanted: String);
begin
    Updating := True;
    Readable := Apps^.Populate(Profile, nil, AppWanted);

    SelectApp(KeyWanted);

    Updating := False;
end;

procedure TEditor.SelectApp(KeyWanted: String);
var
    Buffer: TText;
begin
    CurrentApp := Apps^.Chosen;

    AppName^.Display(CurrentApp);
    Keys^.ClearList;

    if Readable and (CurrentApp <> '') then
        Readable := Keys^.Populate(Profile, StrPCopy(Buffer, CurrentApp), KeyWanted);

    SelectKey;
end;

procedure TEditor.SelectKey;
var
    A, K: TText;
begin
    CurrentKey := Keys^.Chosen;

    KeyName^.Display(CurrentKey);

    Offset := FirstByte;
    DataSize := NoBytes;
    Loaded := Readable and (CurrentApp <> '') and (CurrentKey <> '');

    if Loaded then
    begin
        StrPCopy(A, CurrentApp);
        StrPCopy(K, CurrentKey);

        Readable := PrfQueryProfileSize(Profile, A, K, DataSize);

        if (DataSize < NoBytes) or (DataSize > SizeOf(Stored)) then
            Readable := False;

        if Readable and (DataSize > NoBytes) then
            Readable := PrfQueryProfileData(Profile, A, K, @Stored, DataSize);
    end;

    Hex := Loaded and not IsText(DataSize);

    Render;
end;

procedure TEditor.Render;
var
    I, Last: LongInt;
    B: Byte;
begin
    PrevPage^.Disable;
    NextPage^.Disable;

    Original := '';

    if not Readable then
    begin
        FormatLine^.Display('');
        Data^.Display('');
        Data^.Disable;
        SaveButton^.Disable;
        Mode^.Disable;
        Status^.Display('Could not read the entire list or value. No changes made.');

        Exit;
    end;

    Data^.Enable;
    SaveButton^.Enable;
    Mode^.Enable;

    if Hex then
    begin
        FormatLine^.Display('Hexadecimal bytes');
        Mode^.SetCaption('~Text');

        if Loaded and not IsText(DataSize) then
            Mode^.Disable;

        Last := Offset + PageBytes;

        if Last > DataSize then
            Last := DataSize;

        for I := Offset to Last - 1 do
        begin
            B := Stored[I];

            if I > Offset then
                Original := Original + ' ';

            Original := Original + HexDigits[B div HexBase + 1] + HexDigits[B mod HexBase + 1];
        end;

        if Offset > FirstByte then
            PrevPage^.Enable;

        if Last < DataSize then
            NextPage^.Enable;

        if DataSize = NoBytes then
            Status^.Display('Hex input. Enter pairs of digits, for example 00 FF 80.')
        else
            Status^.Display(
                'Hex bytes ' + Number(Offset + 1) + ' to ' + Number(Last) +
                    ' of ' + Number(DataSize) + '. Save applies this row.'
            );
    end
    else
    begin
        FormatLine^.Display('Text with a terminating zero');
        Mode^.SetCaption('He~x');

        if Loaded then
        begin
            Original := StrPas(@Stored);

            Status^.Display('Text value. ' + Number(DataSize) + ' bytes including the final zero.');
        end
        else
            Status^.Display('Type an application, key and value. Save adds the entry.');
    end;

    Data^.Display(Original);
end;

function TEditor.CanSwitch: Boolean;
begin
    Result := Data^.Value = Original;

    if not Result then
        Status^.Display('Save or revert the edited value before switching.');
end;

{ Refuse to overwrite the other rows of a value edited since selection.
  The profile API has no atomic compare-and-write operation. }
function TEditor.MatchesStored(Section, Key: PChar): Boolean;
var
    Count, I: LongInt;
begin
    MatchesStored := False;

    if not PrfQueryProfileSize(Profile, Section, Key, Count) then
        Exit;

    if Count <> DataSize then
        Exit;

    if Count > NoBytes then
    begin
        if not PrfQueryProfileData(Profile, Section, Key, @Proposed, Count) then
            Exit;

        if Count <> DataSize then
            Exit;

        for I := FirstByte to Count - 1 do
            if Stored[I] <> Proposed[I] then
                Exit;
    end;

    MatchesStored := True;
end;

{ A multi-row edit changes exactly one page. Preserve the original bytes
  outside it, even if they contain zeros or resemble a string. }
function TEditor.PrepareValue(var NewSize: LongInt): Boolean;
var
    S: String;
    I, Digit, High, N, Required: LongInt;
begin
    PrepareValue := False;
    S := Data^.Value;

    if not Hex then
    begin
        StrPCopy(@Proposed, S);

        NewSize := Length(S) + TerminatorBytes;
        PrepareValue := True;

        Exit;
    end;

    if DataSize > NoBytes then
        Move(Stored, Proposed, DataSize);

    High := InvalidDigit;
    N := NoBytes;

    for I := 1 to Length(S) do
        if S[I] <> ' ' then
        begin
            Digit := HexDigit(S[I]);

            if Digit = InvalidDigit then
                Exit;

            if High = InvalidDigit then
                High := Digit
            else
            begin
                if (N >= PageBytes) or (Offset + N >= SizeOf(Proposed)) then
                    Exit;

                Proposed[Offset + N] := High * HexBase + Digit;

                Inc(N);

                High := InvalidDigit;
            end;
        end;

    if High <> InvalidDigit then
        Exit;

    NewSize := N;

    if DataSize > PageBytes then
    begin
        Required := DataSize - Offset;

        if Required > PageBytes then
            Required := PageBytes;

        if N <> Required then
            Exit;

        NewSize := DataSize;
    end;

    PrepareValue := True;
end;

procedure TEditor.Save;
var
    Section, Key: String;
    A, K: TText;
    NewSize, Existing: LongInt;
    Same: Boolean;
begin
    if not Readable then
        Exit;

    if Path^.Value <> CurrentPath then
    begin
        Status^.Display('Open the new path before editing, or revert to the current profile.');

        Exit;
    end;

    Section := AppName^.Value;
    Key := KeyName^.Value;

    if (Section = '') or (Key = '') then
    begin
        Status^.Display('Both application and key names are required.');

        Exit;
    end;

    StrPCopy(A, Section);
    StrPCopy(K, Key);

    Same := Loaded and (Section = CurrentApp) and (Key = CurrentKey);

    if not Same and PrfQueryProfileSize(Profile, A, K, Existing) then
    begin
        Status^.Display('This key exists. Select it from the list before editing.');

        Exit;
    end;

    if Same and (Data^.Value = Original) then
    begin
        Status^.Display('No changes to save.');

        Exit;
    end;

    if Same and not MatchesStored(A, K) then
    begin
        Status^.Display('The value changed since selection. Revert to read the latest version.');

        Exit;
    end;

    if not PrepareValue(NewSize) then
    begin
        Status^.Display(
            'Enter up to ' + Number(PageBytes) +
                ' hex pairs. Keep the same row length for multi-row values.'
        );

        Exit;
    end;

    if not PrfWriteProfileData(Profile, A, K, @Proposed, NewSize) then
    begin
        Status^.Display('Save failed. Check the profile and available disk space.');

        Exit;
    end;

    Refresh(Section, Key);

    if Readable then
        Status^.Display('Saved ' + Number(NewSize) + ' bytes.');
end;

procedure TEditor.WMCommand(var Msg: TMessage);
begin
    case Msg.Param1Lo of
        IdUser:
            if CanSwitch then
                Switch(HINI_UserProfile, 'User profile');

        IdSystem:
            if CanSwitch then
                Switch(HINI_SystemProfile, 'System profile');

        IdOpen:
            if CanSwitch then
                OpenPrivate;

        IdMode:
            if CanSwitch and (not Hex or not Loaded or IsText(DataSize)) then
            begin
                Hex := not Hex;
                Offset := FirstByte;

                Render;
            end;

        IdPrevious:
            if CanSwitch and (Offset >= PageBytes) then
            begin
                Dec(Offset, PageBytes);
                Render;
            end;

        IdNext:
            if CanSwitch and (Offset + PageBytes < DataSize) then
            begin
                Inc(Offset, PageBytes);
                Render;
            end;

        IdSave:
            Save;

        IdRevert:
            begin
                Path^.Display(CurrentPath);
                Refresh(CurrentApp, CurrentKey);
            end;

        else
            inherited WMCommand(Msg);
    end;
end;

procedure TEditor.WMControl(var Msg: TMessage);
var
    Buffer: TText;
begin
    if (Msg.Param1Hi = ln_Select) and (Msg.Param1Lo in [IdApps, IdKeys]) then
    begin
        if Updating then
            Exit;

        Updating := True;

        if CanSwitch then
        begin
            if Msg.Param1Lo = IdApps then
                SelectApp('')
            else
                SelectKey;
        end
        else if Msg.Param1Lo = IdApps then
            Apps^.SetSelString(StrPCopy(Buffer, CurrentApp), lit_First)
        else
            Keys^.SetSelString(StrPCopy(Buffer, CurrentKey), lit_First);

        Updating := False;
    end
    else
        inherited WMControl(Msg);
end;

procedure TEditor.WMHelp(var Msg: TMessage);
begin
    ShowMessage(HWindow, Purpose, AppTitle);

    Msg.Result := Handled;
end;

constructor TEditorFrame.Init;
begin
    inherited Init(nil, AppTitle);

    Attr.Id := NoResource;
    flCreate := fcf_TitleBar or fcf_SysMenu or fcf_DlgBorder;
    Attr.X := Origin;
    Attr.Y := Origin;
    Attr.W := ClientWidth + Sides * WinQuerySysValue(hwnd_Desktop, sv_CxDlgFrame);
    Attr.H := ClientHeight + Sides * WinQuerySysValue(hwnd_Desktop, sv_CyDlgFrame) +
        WinQuerySysValue(hwnd_Desktop, sv_CyTitleBar);
end;

procedure TEditorFrame.InitClientWindow;
begin
    ClientWnd := New(PEditor, Init(@Self, nil));
end;

procedure TEditorApp.InitMainWindow;
begin
    MainWindow := New(PEditorFrame, Init);
end;

begin
    App.Init(AppTitle);
    App.Run;
    App.Done;
end.
