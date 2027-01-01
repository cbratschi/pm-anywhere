program PMText;
{$PMTYPE PM}

{ PM Text Services 1.0. Compare GP11, GP12, GP23, GP24 and GP38 on the same LX image.
  Report the data supplied by the system, including bytes after the count. }

uses
    PMApp, Strings, OS2Def, OS2Base, OS2PMApi;

const
    AppTitle = 'PM Text Services 1.0';
    IdCase = 101;
    IdInsert = 102;
    IdDiagnostic = 103;
    IdTranslate = 104;
    IdPointers = 105;
    IdClose = 106;
    IdSubstitutions = 107;
    IdHeading = 111;
    IdDetail = 112;
    IdGuide = 113;
    IdTable = 120;
    IdPurpose = 975; { Shared Help ID outside the test controls. }
    HelpHandled = 0; { WM_HELP returns no data. }
    PurposeText = 'Compare code pages and message inserts. Save each table on both systems. ' +
        'Check the guards and return values. Translate and Pointers show conversion and offsets. ' +
        'Substitutions shows which digits the window receives and in what order.';

    { Report geometry in logical PM pels. Row zero holds the column names. }
    Origin = 0;
    NoResource = 0;
    Sides = 2;
    Edge = 10;
    Gap = 6;
    LineH = 18;
    ButtonW = 96;
    ButtonH = 26;
    ButtonStep = ButtonW + Gap;
    RowCount = 16; { Four API results for each of four code pages. }
    Header = 0;
    Columns = 5;
    PageW = 78;
    CallW = 142;
    ResultW = 88;
    ErrorW = 98;
    DataW = 278;
    Widths: array[1..Columns] of Long = (PageW, CallW, ResultW, ErrorW, DataW);
    CaptionLimit = 127; { Allow a full row and a trailing NUL in the display buffer. }
    InnerW = PageW + CallW + ResultW + ErrorW + DataW + (Columns - 1) * Gap;
    ClientW = InnerW + Sides * Edge;
    ShortW = 56; { Close and Help share the right end of the original button row. }
    HelpX = ClientW - Edge - ShortW;
    CloseX = HelpX - Gap - ShortW;
    SubstitutionsX = CloseX - ButtonStep;
    GuideY = Edge + ButtonH + Gap;
    HeaderY = GuideY + Gap + (RowCount + 1) * LineH;
    DetailY = HeaderY + LineH + Gap;
    HeadingY = DetailY + LineH;
    ClientH = HeadingY + LineH + Edge;

    { GP11. The process code page is read only. Change only this PM queue. }
    Swiss = 41;
    ProcessPage = 0; { Ask the system to choose the default table. }
    LatinPage = 850;
    PCPage = 437;
    MissingPage = $FFFF; { Deliberately unsupported code page. }
    PageSlots = 16; { Room for the process and prepared code pages. }
    NoPage = 0; { An unavailable queue or process code page. }
    SharedByte = $9B; { CP850 small o with stroke or CP437 cent sign. }
    SmallU = $81; { Small u with diaeresis on both pages. }
    MapBytes = 6; { Includes the embedded NUL and following lowercase a. }

    { GP12. A guard follows every output buffer. Fill the buffer with the
      same marker to expose an added NUL or an untouched trailing byte. }
    Guard = $CC;
    CountMarker = $7FFFFFFF; { Initial pcbMsg, visible if the API leaves it alone. }
    MaxInserts = 9; { One digit follows a percent sign. }
    InvalidCount = MaxInserts + 1;
    ValueCount = 3; { Supply values for %1, %2 and %3 by default. }
    NoInserts = 0; { Ignore the pointer table. }
    SmallCapacity = 10;
    NoRoom = 0; { Request no output bytes, but supply a guarded buffer. }
    ValueText = 'OS/2';
    RowBytes = 8; { Two groups of four bytes on each diagnostic row. }
    FullCapacity = RowCount * RowBytes;

    { GP38. Numeric indexes in WM_SUBSTITUTESTRING. Use one reply buffer
      for every request so a stale pointer is visible on repeated fields. }
    ReservedMP2 = 0; { WM_SUBSTITUTESTRING reserves the second parameter. }
    LiteralIndex = 0;
    TextIndex = 1;
    EmptyIndex = 2;
    NullIndex = 3;
    AccentIndex = 9;
    SmallO = $94; { Small o with diaeresis on CP850. }

type
    TCaseBuffer = array[0..MapBytes + 1] of Char; { NUL and guard after the count. }
    TOutput = array[0..FullCapacity] of Char;

    PAction = ^TAction;
    TAction = object(TButton)
        constructor InitAction(Owner: PWindowsObject; Id: Long; Caption: PChar);
    end;

    PPurpose = ^TPurpose;
    TPurpose = object(THelpButton)
        constructor InitPurpose(Owner: PWindowsObject);
    end;

    PLine = ^TLine;
    TLine = object(TStatic)
        procedure Display(Text: String);
    end;

    PView = ^TView;
    TView = object(TWindow)
        Heading, Detail, Guide: PLine;
        Cells: array[Header..RowCount, 1..Columns] of PLine;
        NextRow: Long;
        Substituting: Boolean;
        Requests: ULong;
        Indexes: String;
        Reply: array[0..Length(ValueText)] of Char; { Longest reply plus NUL. }

        procedure SetupWindow; virtual;
        procedure Paint(PS: HPS; var Rect: RectL); virtual;
        procedure Row(Name, Operation, Code, Count, Data: String);
        procedure ShowCase;
        procedure ShowInserts;
        procedure ShowDiagnostic;
        procedure ShowTranslate;
        procedure ShowPointers;
        procedure ShowSubstitutions;
        procedure WMSubstituteString(var Msg: TMessage); virtual wm_First + wm_SubstituteString;
        procedure ShowPage(Id: Long);
        procedure WMCommand(var Msg: TMessage); virtual wm_First + wm_Command;
        procedure WMPurpose(var Msg: TMessage); virtual wm_First + wm_Help;
    end;

    PViewFrame = ^TViewFrame;
    TViewFrame = object(TFrameWindow)
        constructor Init;
        procedure InitClientWindow; virtual;
    end;

    TTextApp = object(TApplication)
        procedure InitMainWindow; virtual;
    end;

var
    App: TTextApp;

function Number(Value: ULong): String;
var
    Text: String;
begin
    Str(Value, Text);

    Number := Text;
end;

function Hex32(Value: ULong): String;
const
    Digits = 2 * SizeOf(ULong); { Two per byte in an OS/2 ULONG. }

var
    Text: array[0..Digits] of Char;
begin
    Hex32 := StrPas(Long2Hex(LongInt(Value), Text));
end;

function Bytes(Data: PChar; Count: Long): String;
const
    Nibble = 4;
    Mask = $F;
    GroupSize = 4; { Group four raw bytes for comparison. }
    Digits: array[0..Mask] of Char = '0123456789ABCDEF';

var
    I: Long;
    Text: String;
begin
    Text := '';

    for I := 0 to Count - 1 do
    begin
        if (I > 0) and (I mod GroupSize = 0) then
            Text := Text + ' ';

        Text := Text + Digits[Ord(Data[I]) shr Nibble] + Digits[Ord(Data[I]) and Mask];
    end;

    Bytes := Text;
end;

constructor TAction.InitAction(Owner: PWindowsObject; Id: Long; Caption: PChar);
var
    X, W: Long;
begin
    X := Edge + (Id - IdCase) * ButtonStep;
    W := ButtonW;

    case Id of
        IdPointers:
            W := SubstitutionsX - Gap - X;

        IdSubstitutions:
            X := SubstitutionsX;

        IdClose:
            begin
                X := CloseX;
                W := ShortW;
            end;
    end;

    inherited Init(Owner, Id, Caption, X, Edge, W, ButtonH, False);

    Attr.Style := Attr.Style or bs_NoPointerFocus;
end;

constructor TPurpose.InitPurpose(Owner: PWindowsObject);
begin
    inherited Init(Owner, IdPurpose, '~Help', HelpX, Edge, ShortW, ButtonH);
end;

procedure TLine.Display(Text: String);
var
    Buffer: array[0..CaptionLimit] of Char;
begin
    SetText(StrPCopy(Buffer, Copy(Text, 1, CaptionLimit)));
end;

procedure TView.Row(Name, Operation, Code, Count, Data: String);
begin
    Cells[NextRow, 1]^.Display(Name);
    Cells[NextRow, 2]^.Display(Operation);
    Cells[NextRow, 3]^.Display(Code);
    Cells[NextRow, 4]^.Display(Count);
    Cells[NextRow, 5]^.Display(Data);
    Inc(NextRow);
end;

procedure TView.ShowCase;
var
    Pages: array[1..PageSlots] of ULong;
    Used, QueryRC, OriginalCP, ActiveCP, FinalCP, SelectError, RestoreError: ULong;
    SetOK, RestoreOK: Bool;

    { WinGetLastError reads and clears the current thread's pending error.
      Read it immediately before and after each PM test call. }
    procedure TestChar(Page, Value: ULong);
    var
        Answer, Error: ULong;
        C: Char;
    begin
        C := Chr(Value);

        WinGetLastError(HAnchor);

        Answer := WinUpperChar(HAnchor, Page, Swiss, Value);
        Error := WinGetLastError(HAnchor);

        Row(Number(Page), 'WinUpperChar', Hex32(Answer), Hex32(Error), 'Input ' + Bytes(@C, SizeOf(C)));
    end;

    procedure TestPage(Page: ULong);
    const
        CaseInput: TCaseBuffer = (Chr(SharedByte), Chr(SmallU), #$84, #$94, #0, 'a', #0, 'g');

    var
        Code: CountryCode;
        Buffer: TCaseBuffer;
        Answer, Error: ULong;
    begin
        Buffer := CaseInput;

        WinGetLastError(HAnchor);

        Answer := WinUpper(HAnchor, Page, Swiss, @Buffer);
        Error := WinGetLastError(HAnchor);

        Row(Number(Page), 'WinUpper', Number(Answer), Hex32(Error), Bytes(@Buffer, SizeOf(Buffer)));

        TestChar(Page, SharedByte);
        TestChar(Page, SmallU);

        Code.Country := Swiss;
        Code.CodePage := Page;
        Buffer := CaseInput;
        Answer := DosMapCase(MapBytes, Code, @Buffer);

        Row(Number(Page), 'DosMapCase', Number(Answer), '', Bytes(@Buffer, SizeOf(Buffer)));
    end;

begin
    FillChar(Pages, SizeOf(Pages), NoPage);

    QueryRC := DosQueryCp(SizeOf(Pages), Pages[1], Used);

    WinGetLastError(HAnchor);

    OriginalCP := WinQueryCp(HMsgQ);

    if OriginalCP = NoPage then
    begin
        SelectError := WinGetLastError(HAnchor);

        Heading^.Display('GP11   WinQueryCp failed with ' + Hex32(SelectError));
        Detail^.Display('The previous queue code page is unknown. No change was attempted.');
        Guide^.Display('Click Case mapping to retry.');

        Exit;
    end;

    WinGetLastError(HAnchor);

    SetOK := WinSetCp(HMsgQ, PCPage);
    SelectError := WinGetLastError(HAnchor);
    ActiveCP := WinQueryCp(HMsgQ);

    Row('Page', 'Call', 'Result', 'PM error', 'Hex bytes');
    TestPage(ProcessPage);
    TestPage(LatinPage);
    TestPage(PCPage);
    TestPage(MissingPage);

    WinGetLastError(HAnchor);

    RestoreOK := WinSetCp(HMsgQ, OriginalCP);
    RestoreError := WinGetLastError(HAnchor);
    FinalCP := WinQueryCp(HMsgQ);

    Heading^.Display(
        'GP11   Country 41   Process CP ' + Number(Pages[1]) +
            '   DosQueryCp rc ' + Number(QueryRC) + '   Page 0 uses the default.'
    );
    Detail^.Display(
        'Queue ' + Number(OriginalCP) + ' to ' + Number(ActiveCP) +
            ' to ' + Number(FinalCP) + '   Set 437 ' + Number(Ord(SetOK)) +
            ' / ' + Hex32(SelectError) + '   Restore ' + Number(Ord(RestoreOK)) +
            ' / ' + Hex32(RestoreError)
    );
    Guide^.Display('Input 9B818494 00610067. Char results in hex. DosMapCase maps six bytes.');
end;

{ Keep all ten pointers valid. Even the invalid count test has complete data. }
function InsertFields(
    Format: String;
    Count, Capacity: ULong;
    var Buffer: TOutput;
    var Actual: ULong
): ULong;
var
    Values: array[1..InvalidCount] of PChar;
    I: Long;
    Input: array[0..CaptionLimit] of Char;
begin
    for I := 1 to InvalidCount do
        Values[I] := 'X';

    Values[1] := '%2';
    Values[2] := ValueText;
    Values[3] := #0;

    { Move by length so an embedded NUL remains part of the source. }
    Move(Format[1], Input, Length(Format));

    Input[Length(Format)] := #0;

    FillChar(Buffer, SizeOf(Buffer), Guard);

    Actual := CountMarker;

    InsertFields := DosInsertMessage(Values[1], Count, Input, Length(Format), Buffer, Capacity, Actual);
end;

procedure TView.ShowInserts;

    procedure Test(Format, LabelText: String; Capacity, Count: ULong);
    var
        Buffer: TOutput;
        Actual, ReturnCode: ULong;
    begin
        if LabelText = '' then
            LabelText := Format;

        if Count <> ValueCount then
            LabelText := LabelText + '   n=' + Number(Count);

        ReturnCode := InsertFields(Format, Count, Capacity, Buffer, Actual);

        Row(Number(Capacity), LabelText, Number(ReturnCode), Number(Actual), Bytes(Buffer, Capacity + 1));
    end;

begin
    Heading^.Display('GP12   DosInsertMessage   First insert = %2   Second = OS/2' + '   Third is empty.');
    Detail^.Display('Three inputs unless n is shown. Each buffer and its guard start as CC.');
    Guide^.Display('With n=9, values 4 through 9 are X. Diagnostic shows the ten-insert result.');

    Row('Size', 'Format', 'Return', 'Count', 'Hex bytes');
    Test('%2%1%3%2', '', SmallCapacity, ValueCount);
    Test('%9', '', SmallCapacity, ValueCount);
    Test('%%1', '', SmallCapacity, ValueCount);
    Test('A%3B', '', SmallCapacity, ValueCount);
    Test('A'#0'%2'#13#10, 'A NUL %2 CR LF', SmallCapacity, ValueCount);
    Test('%1', '', SmallCapacity, ValueCount);
    Test('%2', '', Length(ValueText), ValueCount);
    Test('%2', '', Length(ValueText) - 1, ValueCount);
    Test('%2', '', NoRoom, ValueCount);
    Test('%3', '', NoRoom, ValueCount);
    Test('%2XYZ', '', Length(ValueText) + Length('XY'), ValueCount);
    Test('%2%3', '', Length(ValueText), ValueCount);
    Test('%% %0 %X %', '', SmallCapacity, ValueCount);
    Test('%1', '', SmallCapacity, NoInserts);
    Test('%9', '', SmallCapacity, MaxInserts);
    Test('%2-%2', '', SmallCapacity, ValueCount);
end;

procedure TView.ShowDiagnostic;
const
    HalfRow = RowBytes div 2; { Keep each four-byte group in guest memory order. }
    Space = 32; { Inclusive start of printable ASCII. }
    PrintableEnd = 126;
    Mnemonic = '~'; { PM static text consumes mnemonic prefixes. }

var
    Buffer: TOutput;
    Actual, ReturnCode: ULong;
    I, J, Offset: Long;
    Text: String;
    C: Char;
begin
    ReturnCode := InsertFields('%1', InvalidCount, FullCapacity, Buffer, Actual);

    Heading^.Display(
        'GP12   DosInsertMessage   10 inserts   Size ' + Number(FullCapacity) +
            '   Return ' + Number(ReturnCode) + '   Count ' + Number(Actual)
    );
    Detail^.Display(
        'All bytes start as CC. The byte after the buffer is ' +
            Bytes(@Buffer[FullCapacity], SizeOf(Char)) +
            '.'
    );
    Guide^.Display('Dots in the ASCII preview stand for nonprintable bytes, high bytes and tilde.');

    Row('Offset', 'Hex +0 to +3', 'Hex +4 to +7', '', 'ASCII preview');

    for I := 0 to RowCount - 1 do
    begin
        Offset := I * RowBytes;
        Text := '';

        for J := Offset to Offset + RowBytes - 1 do
        begin
            C := Buffer[J];

            if (Ord(C) < Space) or (Ord(C) > PrintableEnd) or (C = Mnemonic) then
                C := '.';

            Text := Text + C;
        end;

        Row(
            Number(Offset),
            Bytes(@Buffer[Offset], HalfRow),
            Bytes(@Buffer[Offset + HalfRow], HalfRow),
            '',
            Text
        );
    end;
end;

procedure TView.ShowTranslate;
const
    LatinTwo = 852;
    Publishing = 1004;
    Breve = $F4; { Floating breve on CP852. }
    EBCDICUS = 37;
    EBCDICInternational = 500;
    Example = 'TRANSLATE'; { IBM WinCpTranslateString example. }
    TextBytes = Length(Example);
    BufferBytes = TextBytes + SizeOf(Char); { Include the terminating NUL. }

type
    TGuarded = packed record
        Lead: Char;
        Data: array[0..BufferBytes - 1] of Char;
        Tail: Char;
    end;

    function Pages(Source, Target: ULong): String;
    begin
        Pages := Number(Source) + ' > ' + Number(Target);
    end;

    procedure TestChar(Source, Target: ULong; Value: Char);
    var
        Answer: Char;
        Error: ULong;
    begin
        WinGetLastError(HAnchor);

        Answer := WinCpTranslateChar(HAnchor, Source, Value, Target);
        Error := WinGetLastError(HAnchor);

        Row(
            'Char',
            Pages(Source, Target),
            Hex32(Ord(Answer)),
            Hex32(Error),
            Bytes(@Value, SizeOf(Value)) + ' > ' + Bytes(@Answer, SizeOf(Answer))
        );
    end;

    { The manual advertises nine bytes with ten allocated. Use a fresh
      source and destination for each call and always show both guards. }
    procedure TestString(Capacity: ULong);
    var
        Source, Target: TGuarded;
        Answer: Bool;
        Error: ULong;
    begin
        FillChar(Source, SizeOf(Source), Guard);
        FillChar(Target, SizeOf(Target), Guard);
        StrPCopy(Source.Data, Example);
        WinGetLastError(HAnchor);

        Answer := WinCpTranslateString(HAnchor, PCPage, Source.Data, LatinPage, Capacity, Target.Data);
        Error := WinGetLastError(HAnchor);

        Row('Source', Pages(PCPage, LatinPage), '', '', Bytes(@Source, SizeOf(Source)));
        Row(
            'Size ' + Number(Capacity),
            'Destination',
            Number(Ord(Answer)),
            Hex32(Error),
            Bytes(@Target, SizeOf(Target))
        );
    end;

begin
    Heading^.Display('GP23   WinCpTranslateChar and WinCpTranslateString');
    Detail^.Display('Char returns hex. Size is the advertised capacity. Both arrays hold ten bytes.');
    Guide^.Display('TRANSLATE plus NUL. Each array has a CC guard on both sides. The output starts as CC.');

    Row('Test', 'From > To', 'Result', 'PM error', 'Hex bytes');
    TestChar(PCPage, LatinPage, 'A');
    TestChar(PCPage, LatinPage, Chr(SharedByte));
    TestChar(LatinPage, PCPage, Chr(SharedByte));
    TestChar(LatinTwo, Publishing, Chr(Breve));
    TestChar(LatinPage, EBCDICUS, '[');
    TestChar(LatinPage, EBCDICInternational, '[');
    TestChar(EBCDICUS, LatinPage, 'A');
    TestChar(EBCDICInternational, LatinPage, 'A');
    TestChar(ProcessPage, LatinPage, Chr(SharedByte));
    TestChar(LatinPage, ProcessPage, Chr(SharedByte));
    TestChar(MissingPage, LatinPage, Chr(SharedByte));
    TestChar(LatinPage, MissingPage, Chr(SharedByte));
    TestString(TextBytes);
    TestString(BufferBytes);
end;

procedure TView.ShowPointers;
const
    ReservedCountry = 0; { Required for WinNextChar and WinPrevChar. }
    FirstByte = 1; { A CC guard precedes the input. }
    Terminator = 3; { NUL offset from the first character of A, u-umlaut, B. }

type
    TWalk = array[0..FirstByte + Terminator + 1] of Char;
    TDirection = (ForwardStep, BackwardStep);

const
    Input: TWalk = (Chr(Guard), 'A', Chr(SmallU), 'B', #0, Chr(Guard));

    { Compare offsets instead of process addresses. A returned pointer is
      never dereferenced or reused as input to a subsequent call. }
    procedure Test(Page: ULong; AtByte: Long; Direction: TDirection);
    var
        Buffer: TWalk;
        Start, Current, Answer: PChar;
        Error: ULong;
        Operation, Position, Data: String;
    begin
        Buffer := Input;
        Start := @Buffer[FirstByte];
        Current := @Buffer[FirstByte + AtByte];

        WinGetLastError(HAnchor);

        if Direction = ForwardStep then
            Answer := WinNextChar(HAnchor, Page, ReservedCountry, Current)
        else
            Answer := WinPrevChar(HAnchor, Page, ReservedCountry, Start, Current);

        Error := WinGetLastError(HAnchor);

        if Direction = ForwardStep then
            Operation := 'WinNextChar'
        else
            Operation := 'WinPrevChar';

        Data := Bytes(@Buffer, SizeOf(Buffer));

        if ULong(Answer) = ULong(nil) then
            Position := 'NIL'
        else if (ULong(Answer) >= ULong(Start)) and
            (ULong(Answer) <= ULong(@Buffer[FirstByte + Terminator])) then
            Position := Number(ULong(Answer) - ULong(Start))
        else
        begin
            Position := 'Outside';
            Data := Data + '   ' + Hex32(ULong(Answer));
        end;

        Row(Number(Page), Operation, Number(AtByte) + ' > ' + Position, Hex32(Error), Data);
    end;

    procedure TestPage(Page: ULong);
    var
        I: Long;
    begin
        for I := 0 to Terminator do
        begin
            Test(Page, I, ForwardStep);
            Test(Page, I, BackwardStep);
        end;
    end;

begin
    Heading^.Display('GP24   WinNextChar and WinPrevChar   Country 0   Queue ' + Number(WinQueryCp(HMsgQ)));
    Detail^.Display('Offsets start at A. Offset 3 is NUL. Page 65535 requests the queue fallback.');
    Guide^.Display(
        'Each call starts with CC 41 81 42 00 CC. Compare both guards and the returned offsets.'
    );

    Row('Page', 'Call', 'In > Out', 'PM error', 'Hex bytes');
    TestPage(LatinPage);
    TestPage(MissingPage);
end;

procedure TView.WMSubstituteString(var Msg: TMessage);
var
    Text: String;
begin
    if not Substituting then
    begin
        DefWndProc(Msg);

        Exit;
    end;

    Inc(Requests);

    if Indexes <> '' then
        Indexes := Indexes + ',';

    Indexes := Indexes + Number(Word(Msg.Param1Lo));

    if Msg.Param2 <> ReservedMP2 then
        Indexes := Indexes + '*';

    Msg.Result := Long(nil);

    case Msg.Param1Lo of
        LiteralIndex:
            Text := '%2';

        TextIndex:
            Text := ValueText;

        EmptyIndex:
            Text := '';

        NullIndex:
            Exit;

        AccentIndex:
            Text := Chr(SmallO);

        else
            Exit;
    end;

    Msg.Result := Long(StrPCopy(Reply, Text));
end;

procedure TView.ShowSubstitutions;
const
    GuardBytes = SizeOf(Char); { One byte at each end of the advertised buffer. }
    FirstByte = GuardBytes;
    NulBytes = SizeOf(Char);
    TextBytes = Length(ValueText);
    TextWithNul = TextBytes + NulBytes;
    Prefix = 'AB';
    ShortText = Length(Prefix) + NulBytes; { Room for AB and a terminator. }

    procedure Test(Format, LabelText: String; Capacity: Long);
    var
        Source, Target: TOutput;
        Answer: Long;
        Error: ULong;
        ResultText, Calls: String;
    begin
        if LabelText = '' then
            LabelText := Format;

        StrPCopy(Source, Format);
        FillChar(Target, SizeOf(Target), Guard);

        Requests := 0;
        Indexes := '';
        Substituting := True;

        WinGetLastError(HAnchor);

        Answer := WinSubstituteStrings(HWindow, Source, Capacity, @Target[FirstByte]);
        Error := WinGetLastError(HAnchor);
        Substituting := False;

        Str(Answer, ResultText);

        Calls := Number(Requests);

        if Indexes <> '' then
            Calls := Calls + '/' + Indexes;

        Row(
            Number(Capacity) + '/' + ResultText,
            LabelText,
            Calls,
            Hex32(Error),
            Bytes(@Target, FirstByte + Capacity + GuardBytes)
        );
    end;

begin
    Heading^.Display('GP38   WinSubstituteStrings   Queue ' + Number(WinQueryCp(HMsgQ)));
    Detail^.Display('Replies   0 = %2    1 = OS/2    2 = empty    3 = NULL    9 = byte 94');
    Guide^.Display(
        'Calls show count and indexes in order. An asterisk flags nonzero MP2. CC guards both ends.'
    );

    Row('Size/Len', 'Source', 'Calls/Index', 'PM error', 'Hex bytes');
    Test('%0%9%0', '', SmallCapacity);
    Test('%%1', '', SmallCapacity);
    Test('%%%1', '', SmallCapacity);
    Test('%X%', '', SmallCapacity);
    Test('A%2B', '', SmallCapacity);
    Test('A%3B', '', SmallCapacity);
    Test(Chr(SmallU) + '%9', '81 hex then %9', SmallCapacity);
    Test('%10', '', SmallCapacity);
    Test('%1%1', '', SmallCapacity);
    Test('%1', '', TextWithNul);
    Test('%1', '', TextBytes);
    Test('%1', '', NulBytes);
    Test('%1', '', NoRoom);
    Test(Prefix + '%1', '', ShortText);
    Test('%1%9', '', ShortText);
    Test('%1%9', '', TextWithNul);
end;

procedure TView.ShowPage(Id: Long);
begin
    NextRow := Header;

    case Id of
        IdCase:
            ShowCase;

        IdInsert:
            ShowInserts;

        IdDiagnostic:
            ShowDiagnostic;

        IdTranslate:
            ShowTranslate;

        IdPointers:
            ShowPointers;

        IdSubstitutions:
            ShowSubstitutions;
    end;

    while NextRow <= RowCount do
        Row('', '', '', '', '');
end;

procedure TView.WMCommand(var Msg: TMessage);
begin
    case Msg.Param1Lo of
        IdCase..IdPointers, IdSubstitutions:
            ShowPage(Msg.Param1Lo);

        IdClose:
            Application^.Quit(True);

        else
            inherited WMCommand(Msg);
    end;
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

procedure TView.Paint(PS: HPS; var Rect: RectL);
begin
    WinFillRect(PS, Rect, sysclr_DialogBackground);
end;

procedure TView.SetupWindow;
const
    Captions: array[IdCase..IdPointers] of PChar = (
        '~Case mapping',
        '~Insertions',
        '~Diagnostic',
        '~Translate',
        '~Pointers'
    );

var
    I, J, X, Id: Long;
    Action: PAction;
    Purpose: PPurpose;
begin
    Substituting := False;
    Heading := New(PLine, Init(@Self, IdHeading, nil, Edge, HeadingY, InnerW, LineH, CaptionLimit));
    Detail := New(PLine, Init(@Self, IdDetail, nil, Edge, DetailY, InnerW, LineH, CaptionLimit));
    Guide := New(PLine, Init(@Self, IdGuide, nil, Edge, GuideY, InnerW, LineH, CaptionLimit));

    Id := IdTable;

    for I := Header to RowCount do
    begin
        X := Edge;

        for J := 1 to Columns do
        begin
            Cells[I, J] := New(
                PLine,
                Init(@Self, Id, nil, X, HeaderY - I * LineH, Widths[J], LineH, CaptionLimit)
            );

            Inc(X, Widths[J] + Gap);
            Inc(Id);
        end;
    end;

    for I := IdCase to IdPointers do
        New(Action, InitAction(@Self, I, Captions[I]));

    New(Action, InitAction(@Self, IdSubstitutions, '~Substitutions'));
    New(Action, InitAction(@Self, IdClose, 'C~lose'));
    New(Purpose, InitPurpose(@Self));
    inherited SetupWindow;
    ShowPage(IdCase);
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

procedure TTextApp.InitMainWindow;
begin
    MainWindow := New(PViewFrame, Init);
end;

begin
    App.Init(AppTitle);
    App.Run;
    App.Done;
end.
