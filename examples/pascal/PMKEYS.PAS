program PMKeys;
{$PMTYPE PM}

{ PM Keys Probe 1.0. Translate private QMSG copies synchronously.
  Do not post or dispatch them. Restore the frame and queue before returning. }

uses
    PMApp, Strings, OS2Def, OS2PMApi;

const
    { Help belongs to the probe, outside the measured control IDs. }
    IdPurpose = 975;
    HelpHandled = 0; { WM_HELP has no return data. }
    PurposeText = 'Compare how PM translates accelerators with an explicit or current table. ' +
        'Read the input and output messages for each key. ' +
        'This test translates commands without executing them.';

    AppTitle = 'PM Keys Probe 1.0';
    NoHandle = 0;
    NoResource = 0;
    NoStyle = 0;
    NoCharacter = 0;
    NoVirtualKey = 0;
    OneRepeat = 1; { Low byte of the upper word of WM_CHAR.mp1, no scan code. }
    TestTime = $1234ABCD; { Distinct input fields reveal unintended changes. }
    TestX = 17;
    TestY = 29;
    TablePage = 850; { The character cases use ASCII keys on this code page. }
    MaxKeys = 3; { Largest in-memory table used by any single experiment. }
    IdExplicit = 201;
    IdCurrent = 202;
    IdDisabled = 203;
    IdShared = 204;
    IdClear = 205;
    IdClose = 206;
    IdHeading = 300;
    IdRows = 310;
    IdTests = 401;
    IdInactive = 402;
    IdHelp = 403;
    IdChar = 404;
    IdFrameKey = 501;
    IdQueueKey = 502;
    IdQueueOnly = 503;

    { PM client coordinates in pels. Four trials fit on one page. }
    Origin = 0;
    FrameSides = 2;
    Edge = 8;
    Gap = 6;
    PageWidth = 594; { Fixed width of the keyboard trace, in PM pels. }
    ButtonHeight = 26;
    Commands = IdClose - IdExplicit + 1;
    ButtonStep = (PageWidth + Gap) div (Commands + 1); { Include Help after the commands. }
    ButtonWidth = ButtonStep - Gap;
    ClientWidth = PageWidth + 2 * Edge;
    RowCount = 17;
    RowHeight = 18;
    MaxCaption = 110;
    HeadingY = Edge + ButtonHeight + Gap + RowCount * RowHeight;
    ClientHeight = HeadingY + RowHeight + Edge;

type
    { PMWIN.H ACCELTABLE uses two USHORTs and consecutive ACCEL records.
      Supply storage for more than the binding's first variable-length entry. }
    TDefinitions = packed record
        Count, Page: SmallWord;
        Items: array[1..MaxKeys] of Accel;
    end;

    PLine = ^TLine;
    TLine = object(TStatic)
        procedure Display(Text: String);
    end;

    PAction = ^TAction;
    TAction = object(TButton)
        constructor InitAction(Owner: PWindowsObject; Id: Long; Caption: PChar);
    end;

    TProbeMenu = object(TMenu)
        procedure AddTests(var Popup: TProbeMenu);
        function DisabledBit(Id: SmallWord): SmallWord;
    end;

    PKeys = ^TKeys;
    TKeys = object(TWindow)
        Rows: array[1..RowCount] of PLine;
        Readings: array[1..RowCount] of String[MaxCaption];
        Count: Long;

        procedure SetupWindow; virtual;
        procedure Paint(PS: HPS; var Rect: RectL); virtual;
        procedure Log(Text: String);
        procedure Flush;
        procedure Trial(Name: String; A: HAccel; KeyFlags, Ch, VKey: SmallWord);
        procedure ExplicitKeys;
        procedure CurrentTables;
        procedure MenuKeys(Shared: Boolean);
        procedure WMCommand(var Msg: TMessage); virtual wm_First + wm_Command;
        procedure WMPurpose(var Msg: TMessage); virtual wm_First + wm_Help;
    end;

    PKeysFrame = ^TKeysFrame;
    TKeysFrame = object(TFrameWindow)
        constructor Init;
        procedure InitClientWindow; virtual;
        procedure SetupWindow; virtual;
        procedure WMCommand(var Msg: TMessage); virtual wm_First + wm_Command;
    end;

    TKeysApp = object(TApplication)
        procedure InitMainWindow; virtual;
    end;

var
    App: TKeysApp;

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

{ OS/2 handles, message fields and MPARAM are each 32 bits. }
function Hex32(Value: ULong): String;
const
    Nibble = 4;
    Mask = $F;
    Width = 8;
    Digits: String[Mask + 1] = '0123456789ABCDEF';

var
    I: Long;
    S: String;
begin
    S := '';

    for I := 1 to Width do
    begin
        S := Digits[1 + (Value and Mask)] + S;
        Value := Value shr Nibble;
    end;

    Hex32 := S;
end;

function Fields(var Q: QMsg): String;
begin
    Fields := '   H ' + Hex32(Q.hwnd) + '   M ' + Hex32(Q.msg) +
        '   A ' + Hex32(Q.mp1) + '   B ' + Hex32(Q.mp2) +
        '   T ' + Hex32(Q.time) + '   P ' + Num(Q.ptl.x) +
        ',' + Num(Q.ptl.y) + '   R ' + Hex32(Q.reserved);
end;

procedure StartTable(var D: TDefinitions);
begin
    FillChar(D, SizeOf(D), 0);

    D.Page := TablePage;
end;

procedure AddKey(var D: TDefinitions; Flags, Key, Cmd: SmallWord);
begin
    Inc(D.Count);

    D.Items[D.Count].fs := Flags;
    D.Items[D.Count].key := Key;
    D.Items[D.Count].cmd := Cmd;
end;

function MakeTable(var D: TDefinitions): HAccel;
begin
    MakeTable := WinCreateAccelTable(HAnchor, PAccelTable(@D)^);
end;

function FreeTable(A: HAccel): String;
begin
    if A = NoHandle then
        FreeTable := 'none'
    else
        FreeTable := Flag(WinDestroyAccelTable(A));
end;

procedure TLine.Display(Text: String);
var
    Buffer: array[0..MaxCaption] of Char;
begin
    SetText(StrPCopy(Buffer, Copy(Text, 1, MaxCaption)));
end;

constructor TAction.InitAction(Owner: PWindowsObject; Id: Long; Caption: PChar);
begin
    inherited Init(
        Owner,
        Id,
        Caption,
        Edge + (Id - IdExplicit) * ButtonStep,
        Edge,
        ButtonWidth,
        ButtonHeight,
        False
    );
end;

procedure TProbeMenu.AddTests(var Popup: TProbeMenu);
var
    Item: MenuItem;
begin
    Popup.AddText(IdExplicit, '~Explicit table');
    Popup.AddText(IdInactive, 'Disabled sample');
    Popup.Disable(IdInactive);
    Popup.AddText(sc_Move, 'Shared Move ID');
    Popup.Disable(sc_Move);
    FillChar(Item, SizeOf(Item), 0);

    Item.iPosition := mit_End;
    Item.afStyle := mis_Text or mis_SubMenu;
    Item.Id := IdTests;
    Item.HWndSubMenu := Popup.HMenu;

    Insert(@Item, '~Tests');
end;

function TProbeMenu.DisabledBit(Id: SmallWord): SmallWord;
begin
    DisabledBit := GetAttribute(Id, True, mia_Disabled);
end;

procedure TKeys.Log(Text: String);
begin
    if Count < RowCount then
    begin
        Inc(Count);

        Readings[Count] := Text;
    end
    else
        Readings[RowCount] := 'Additional readings exceed this page.';
end;

procedure TKeys.Flush;
var
    I: Long;
begin
    for I := 1 to RowCount do
        if I <= Count then
            Rows[I]^.Display(Readings[I])
        else
            Rows[I]^.Display('');

    Count := 0;
end;

procedure TKeys.Trial(Name: String; A: HAccel; KeyFlags, Ch, VKey: SmallWord);
var
    Q: QMsg;
    Before: String;
    ResultCode: Bool;
begin
    FillChar(Q, SizeOf(Q), 0);

    Q.hwnd := HWindow;
    Q.msg := wm_Char;
    Q.mp1 := mpFrom2Short(KeyFlags, OneRepeat);
    Q.mp2 := mpFrom2Short(Ch, VKey);
    Q.time := TestTime;
    Q.ptl.x := TestX;
    Q.ptl.y := TestY;
    Before := Fields(Q);
    ResultCode := WinTranslateAccel(HAnchor, GetHParent, A, Q);

    Log(Name + '    table ' + Hex32(A) + '    result ' + Flag(ResultCode));
    Log('In' + Before);
    Log('Out' + Fields(Q));
end;

procedure TKeys.ExplicitKeys;
var
    D: TDefinitions;
    A: HAccel;
begin
    StartTable(D);
    AddKey(D, af_VirtualKey, vk_F5, IdExplicit);
    AddKey(D, af_VirtualKey or af_Shift or af_Help, vk_F6, IdHelp);
    AddKey(D, af_Char, Ord('k'), IdChar);

    A := MakeTable(D);

    Log(
        'Explicit   frame ' + Hex32(GetHParent) + '    F5 command ' + Hex32(IdExplicit) +
            '    Shift+F6 help ' + Hex32(IdHelp)
    );

    if A = NoHandle then
    begin
        Log('WinCreateAccelTable returned NULLHANDLE.');

        Exit;
    end;

    Trial('F5', A, kc_VirtualKey, NoCharacter, vk_F5);
    Trial('Shift+F5', A, kc_VirtualKey or kc_Shift, NoCharacter, vk_F5);
    Trial('Shift+F6', A, kc_VirtualKey or kc_Shift, NoCharacter, vk_F6);
    Trial('Character k command ' + Hex32(IdChar), A, kc_Char, Ord('k'), NoVirtualKey);
    Log('Destroy=' + FreeTable(A));
end;

procedure TKeys.CurrentTables;
var
    D: TDefinitions;
    F, Q, OldF, OldQ: HAccel;
    Target: HWnd;
    SetF, SetQ: Bool;

    function Handles: String;
    begin
        Handles := '    frame ' + Hex32(WinQueryAccelTable(HAnchor, Target)) +
            '    queue ' + Hex32(WinQueryAccelTable(HAnchor, NoHandle));
    end;

    function Release(A: HAccel; W: HWnd): String;
    begin
        if (A <> NoHandle) and (WinQueryAccelTable(HAnchor, W) = A) then
            Release := 'still attached'
        else
            Release := FreeTable(A);
    end;

begin
    Target := GetHParent;
    OldF := WinQueryAccelTable(HAnchor, Target);
    OldQ := WinQueryAccelTable(HAnchor, NoHandle);

    Log('Original   frame ' + Hex32(OldF) + '    queue ' + Hex32(OldQ) + '    target ' + Hex32(Target));
    StartTable(D);
    AddKey(D, af_Char, Ord('k'), IdFrameKey);

    F := MakeTable(D);

    StartTable(D);
    AddKey(D, af_Char, Ord('k'), IdQueueKey);
    AddKey(D, af_Char, Ord('q'), IdQueueOnly);

    Q := MakeTable(D);

    if (F <> NoHandle) and (Q <> NoHandle) then
    begin
        SetQ := WinSetAccelTable(HAnchor, Q, NoHandle);
        SetF := WinSetAccelTable(HAnchor, F, Target);

        Log('Set F=' + Flag(SetF) + ' Q=' + Flag(SetQ) + Handles);

        if SetF and SetQ then
        begin
            Trial(
                'Both k   F ' + Hex32(IdFrameKey) + ' Q ' + Hex32(IdQueueKey),
                NoHandle,
                kc_Char,
                Ord('k'),
                NoVirtualKey
            );
            Trial('Both q   Q ' + Hex32(IdQueueOnly), NoHandle, kc_Char, Ord('q'), NoVirtualKey);
            Trial('Explicit F q', F, kc_Char, Ord('q'), NoVirtualKey);

            SetF := WinSetAccelTable(HAnchor, NoHandle, Target);

            Log('Detach F=' + Flag(SetF) + Handles);

            if SetF then
                Trial('Queue k   Q ' + Hex32(IdQueueKey), NoHandle, kc_Char, Ord('k'), NoVirtualKey);
        end;

        SetF := WinSetAccelTable(HAnchor, OldF, Target);
        SetQ := WinSetAccelTable(HAnchor, OldQ, NoHandle);

        Log('Restore F=' + Flag(SetF) + ' Q=' + Flag(SetQ) + Handles);
    end
    else
        Log('Create F=' + Hex32(F) + ' Q=' + Hex32(Q));

    Log('Destroy F=' + Release(F, Target) + ' Q=' + Release(Q, NoHandle));
end;

procedure TKeys.MenuKeys(Shared: Boolean);
var
    D: TDefinitions;
    A: HAccel;
    Bar, SystemMenu: TProbeMenu;
    Item, OldBar, OldSystem: SmallWord;
    ChangedBar, ChangedSystem: Bool;

    function Bits: String;
    var
        State: String;
    begin
        State := '    disabled mask   Tests ' + Hex32(Bar.DisabledBit(Item));

        if Shared then
            State := State + '    System ' + Hex32(SystemMenu.DisabledBit(Item));

        Bits := State;
    end;

    procedure Pair(Name: String);
    begin
        Trial(Name + ' F5 command', A, kc_VirtualKey, NoCharacter, vk_F5);

        if Shared then
            Trial(Name + ' F6 system', A, kc_VirtualKey, NoCharacter, vk_F6)
        else
            Trial(Name + ' F6 help', A, kc_VirtualKey, NoCharacter, vk_F6);
    end;

begin
    Bar.InitHandle(GetMenu(GetHParent));
    SystemMenu.InitHandle(GetSysMenu(GetHParent));
    StartTable(D);

    if Shared then
    begin
        Item := sc_Move;

        AddKey(D, af_VirtualKey or af_SysCommand, vk_F6, Item);
    end
    else
    begin
        Item := IdInactive;

        AddKey(D, af_VirtualKey or af_Help, vk_F6, Item);
    end;

    AddKey(D, af_VirtualKey, vk_F5, Item);

    A := MakeTable(D);

    Log(
        'Menu item ' + Hex32(Item) + '    target ' + Hex32(GetHParent) +
            '    Tests ' + Hex32(Bar.HMenu) + '    System ' + Hex32(SystemMenu.HMenu)
    );

    if A = NoHandle then
        Log('WinCreateAccelTable returned NULLHANDLE.')
    else if not Bar.IsIDValid(Item, True) then
        Log('Tests item unavailable.')
    else if Shared and not SystemMenu.IsIDValid(Item, True) then
        Log('System Move item unavailable.')
    else
    begin
        OldBar := Bar.DisabledBit(Item);

        if Shared then
            OldSystem := SystemMenu.DisabledBit(Item);

        Log('Before' + Bits);
        Pair('Before');

        ChangedBar := Bar.Enable(Item);

        if Shared then
        begin
            ChangedSystem := SystemMenu.Disable(Item);

            Log('Set=' + Flag(ChangedBar) + '/' + Flag(ChangedSystem) + Bits);
        end
        else
            Log('Set=' + Flag(ChangedBar) + Bits);

        Pair('After');

        ChangedBar := Bar.SetAttribute(Item, True, mia_Disabled, OldBar);

        if Shared then
        begin
            ChangedSystem := SystemMenu.SetAttribute(Item, True, mia_Disabled, OldSystem);

            Log('Restore=' + Flag(ChangedBar) + '/' + Flag(ChangedSystem) + Bits);
        end
        else
            Log('Restore=' + Flag(ChangedBar) + Bits);
    end;

    Log('Destroy=' + FreeTable(A));
    SystemMenu.Done;
    Bar.Done;
end;

procedure TKeys.WMCommand(var Msg: TMessage);
begin
    case Msg.Param1Lo of
        IdExplicit:
            ExplicitKeys;

        IdCurrent:
            CurrentTables;

        IdDisabled:
            MenuKeys(False);

        IdShared:
            MenuKeys(True);

        IdClear:
            Count := 0;

        IdClose:
            begin
                Application^.Quit(True);

                Exit;
            end;

        else
            inherited WMCommand(Msg);

            Exit;
    end;

    Flush;
end;

procedure TKeys.WMPurpose(var Msg: TMessage);
begin
    if Msg.Param1Lo <> IdPurpose then
    begin
        DefWndProc(Msg);

        Exit;
    end;

    ShowMessage(HWindow, PurposeText, AppTitle);

    Msg.Result := HelpHandled;
end;

procedure TKeys.SetupWindow;
var
    Button: PAction;
    Heading: PLine;
    I: Long;
    Purpose: PHelpButton;
begin
    Count := 0;

    New(
        Heading,
        Init(
            @Self,
            IdHeading,
            'H hwnd    M msg    A mp1    B mp2    T time    P point    R reserved    Hex except P and results',
            Edge,
            HeadingY,
            PageWidth,
            RowHeight,
            MaxCaption
        )
    );

    for I := 1 to RowCount do
        Rows[I] := New(
            PLine,
            Init(
                @Self,
                IdRows + I - 1,
                nil,
                Edge,
                HeadingY - I * RowHeight,
                PageWidth,
                RowHeight,
                MaxCaption
            )
        );

    New(Button, InitAction(@Self, IdExplicit, '~Explicit'));
    New(Button, InitAction(@Self, IdCurrent, 'C~urrent'));
    New(Button, InitAction(@Self, IdDisabled, '~Disabled'));
    New(Button, InitAction(@Self, IdShared, '~Shared ID'));
    New(Button, InitAction(@Self, IdClear, 'C~lear'));
    New(Button, InitAction(@Self, IdClose, 'Close'));
    New(
        Purpose,
        Init(@Self, IdPurpose, '~Help', Edge + Commands * ButtonStep, Edge, ButtonWidth, ButtonHeight)
    );
    inherited SetupWindow;
    Log('WinTranslateAccel   Local WM_CHAR records only. No trial is posted or dispatched.');
    Log('Explicit uses a supplied accelerator table for three entries and a modifier mismatch.');
    Log('Current tries HACCEL = NULL with frame and queue tables in this application.');
    Log('Disabled changes one item under Tests. Shared ID also uses Move in the system menu.');
    Log('Each page restores the previous tables and menu settings before returning.');
    Flush;
end;

procedure TKeys.Paint(PS: HPS; var Rect: RectL);
begin
    WinFillRect(PS, Rect, sysclr_DialogBackground);
end;

constructor TKeysFrame.Init;
begin
    inherited Init(nil, AppTitle);

    Attr.ID := NoResource;
    flCreate := fcf_TitleBar or fcf_SysMenu or fcf_DlgBorder;
    Attr.X := Origin;
    Attr.Y := Origin;
    Attr.W := ClientWidth + FrameSides * WinQuerySysValue(hwnd_Desktop, sv_CxDlgFrame);
    Attr.H := ClientHeight + FrameSides * WinQuerySysValue(hwnd_Desktop, sv_CyDlgFrame) +
        WinQuerySysValue(hwnd_Desktop, sv_CyTitleBar) + WinQuerySysValue(hwnd_Desktop, sv_CyMenu) +
        WinQuerySysValue(hwnd_Desktop, sv_CyBorder);
end;

procedure TKeysFrame.InitClientWindow;
begin
    ClientWnd := New(PKeys, Init(@Self, nil));
end;

procedure TKeysFrame.SetupWindow;
var
    Bar, Tests: TProbeMenu;
begin
    { Create the two WC_MENU windows as in the PM Controls sample. }
    Bar.InitHandle(
        WinCreateWindow(
            HWindow,
            wc_Menu,
            nil,
            ws_Visible or ms_ActionBar,
            Origin,
            Origin,
            ClientWidth,
            WinQuerySysValue(hwnd_Desktop, sv_CyMenu),
            HWindow,
            hwnd_Top,
            fid_Menu,
            nil,
            nil
        )
    );
    Tests.InitHandle(
        WinCreateWindow(
            hwnd_Object,
            wc_Menu,
            nil,
            NoStyle,
            Origin,
            Origin,
            ClientWidth,
            ClientHeight,
            NoHandle,
            hwnd_Top,
            IdTests,
            nil,
            nil
        )
    );
    Bar.AddTests(Tests);
    UpdateFrame(fcf_Menu);
    Tests.Done;
    Bar.Done;
    inherited SetupWindow;
end;

procedure TKeysFrame.WMCommand(var Msg: TMessage);
begin
    if Msg.Param1Lo = IdExplicit then
        ClientWnd^.WMCommand(Msg)
    else
        inherited WMCommand(Msg);
end;

procedure TKeysApp.InitMainWindow;
begin
    MainWindow := New(PKeysFrame, Init);
end;

begin
    App.Init(AppTitle);
    App.Run;
    App.Done;
end.
