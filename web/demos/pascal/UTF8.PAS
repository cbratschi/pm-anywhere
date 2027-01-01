program PMUnicode;
{$PMTYPE PM}

{ PM UTF-8 1.0. Source literals use explicit bytes so a CP850 compiler
  and a UTF-8 editor supply identical data to the OS/2 converter. }

uses
    PMApp, Strings, OS2Def, OS2PMApi;

const
    AppTitle = 'PM UTF-8 1.0';
    CodePage = 1208; { IBM-1208, OS/2 UTF-8. }
    Success = 0;
    NameSize = 16; { UniChars including the IBM-1208 terminator. }
    BufferSize = 128; { Room for the longest sample and its terminator. }
    Margin = 16;
    LineHeight = 24;
    IdHelp = 975;
    HelpWidth = 88;
    HelpHeight = 26;
    Handled = 0; { WM_HELP returns no data. }
    Purpose = 'This example converts UTF-8 to UCS-2 and back with OS/2 UCONV. ' +
        'Click the page to compare the text with the bytes passed to GPI. ' +
        'The message queue keeps its original code page.';
    Swiss = 'Z'#$C3#$BC'rich  '#$C2#$B7'  Gen'#$C3#$A8've';
    Euro = 'Preis  '#$E2#$82#$AC' 12.50';
    Tokyo = 'Tokyo  '#$E6#$9D#$B1#$E4#$BA#$AC;
    Nibble = 16;
    Digits: String[Nibble] = '0123456789ABCDEF';

type
    TName = array[0..NameSize - 1] of Word;
    TUnicode = array[0..BufferSize - 1] of Word;
    TBuffer = array[0..BufferSize - 1] of Char;
    PView = ^TView;
    TView = object(TWindow)
        ShowBytes, Valid: Boolean;
        FirstLine, SecondLine, ThirdLine: String;

        procedure SetupWindow; virtual;
        procedure Paint(PS: HPS; var R: RectL); virtual;
        procedure WMButton1Down(var Msg: TMessage); virtual wm_First + wm_Button1Down;
        procedure WMPurpose(var Msg: TMessage); virtual wm_First + wm_Help;
    end;

    PFrame = ^TFrame;
    TFrame = object(TFrameWindow)
        procedure InitClientWindow; virtual;
    end;

    TDemo = object(TApplication)
        procedure InitMainWindow; virtual;
    end;

var
    App: TDemo;

{ The OS/2 Toolkit uses byte capacities for narrow text and UniChar
  capacities for wide text. Both include the terminating zero. }
function UniMapCpToUcsCp(Page: ULong; var Name: TName; Size: ULong): Long;
    cdecl; external 'UCONV' index 10;
function UniCreateUconvObject(var Name: TName; var Handle: ULong): Long;
    cdecl; external 'UCONV' index 1;
function UniStrToUcs(Handle: ULong; var Dest: TUnicode; Source: PChar; Size: ULong): Long;
    cdecl; external 'UCONV' index 12;
function UniStrFromUcs(Handle: ULong; Dest: PChar; var Source: TUnicode; Size: ULong): Long;
    cdecl; external 'UCONV' index 11;
function UniFreeUconvObject(Handle: ULong): Long;
    cdecl; external 'UCONV' index 4;

function RoundTrip(Handle: ULong; Text: String): String;
var
    Input, Output: TBuffer;
    Wide: TUnicode;
begin
    RoundTrip := '';
    StrPCopy(Input, Text);

    if UniStrToUcs(Handle, Wide, Input, BufferSize) <> Success then
        Exit;

    if UniStrFromUcs(Handle, Output, Wide, SizeOf(Output)) <> Success then
        Exit;

    RoundTrip := StrPas(Output);
end;

function Bytes(Text: String): String;
var
    I, Value: Integer;
    ResultText: String;
begin
    ResultText := '';

    for I := 1 to Length(Text) do
    begin
        Value := Ord(Text[I]);

        if I > 1 then
            ResultText := ResultText + ' ';

        ResultText := ResultText + Digits[Value div Nibble + 1] + Digits[Value mod Nibble + 1];
    end;

    Bytes := ResultText;
end;

procedure TView.SetupWindow;
var
    Help: PHelpButton;
    Name: TName;
    Handle: ULong;
begin
    New(Help, Init(@Self, IdHelp, '~Help', Margin, Margin, HelpWidth, HelpHeight));
    inherited SetupWindow;

    ShowBytes := False;
    Valid := False;

    if UniMapCpToUcsCp(CodePage, Name, NameSize) <> Success then
        Exit;

    if UniCreateUconvObject(Name, Handle) <> Success then
        Exit;

    FirstLine := RoundTrip(Handle, Swiss);
    SecondLine := RoundTrip(Handle, Euro);
    ThirdLine := RoundTrip(Handle, Tokyo);

    UniFreeUconvObject(Handle);

    Valid := (FirstLine = Swiss) and (SecondLine = Euro) and (ThirdLine = Tokyo);
end;

procedure TView.Paint(PS: HPS; var R: RectL);
var
    Position: PointL;
    Bounds: RectL;
    SavedPage: ULong;

    procedure Line(Text: String);
    var
        Buffer: TBuffer;
    begin
        StrPCopy(Buffer, Text);
        GpiCharStringAt(PS, Position, Length(Text), Buffer);

        Position.y := Position.y - LineHeight;
    end;

begin
    WinFillRect(PS, R, sysclr_DialogBackground);
    WinQueryWindowRect(HWindow, Bounds);

    Position.x := Margin;
    Position.y := Bounds.yTop - LineHeight;
    SavedPage := GpiQueryCp(PS);

    if not Valid then
    begin
        Line('UTF-8 round trip failed.');

        Exit;
    end;

    if not GpiSetCp(PS, CodePage) then
    begin
        Line('GPI cannot select IBM-1208.');

        Exit;
    end;

    GpiSetColor(PS, clr_DarkBlue);
    Line('UTF-8  /  UCS-2  /  UTF-8');
    GpiSetColor(PS, clr_Black);

    if ShowBytes then
    begin
        Line(Bytes(FirstLine));
        Line(Bytes(SecondLine));
        Line(Bytes(ThirdLine));
        Line('Click to see the text.');
    end
    else
    begin
        Line(FirstLine);
        Line(SecondLine);
        Line(ThirdLine);
        Line('Click to see the UTF-8 bytes.');
    end;

    GpiSetCp(PS, SavedPage);
end;

procedure TView.WMButton1Down(var Msg: TMessage);
begin
    ShowBytes := not ShowBytes;

    RedrawAll;
end;

procedure TView.WMPurpose(var Msg: TMessage);
begin
    if Msg.Param1Lo <> IdHelp then
    begin
        DefWndProc(Msg);

        Exit;
    end;

    ShowMessage(HWindow, Purpose, AppTitle);

    Msg.Result := Handled;
end;

procedure TFrame.InitClientWindow;
begin
    ClientWnd := New(PView, Init(@Self, nil));
end;

procedure TDemo.InitMainWindow;
begin
    MainWindow := New(PFrame, Init(nil, AppTitle));
end;

begin
    App.Init(AppTitle);
    App.Run;
    App.Done;
end.
