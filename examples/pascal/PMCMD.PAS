program PMCmd;
{$H-}
{$M 131072} { 128 KiB stack for nested command frames and environment copies. }

{ PM Cmd 1.0. A small OS/2 command interpreter for testing the same LX
  program under PM Anywhere and OS/2. All paths and handles belong to OS/2. }

uses
    Strings, OS2Def, OS2Base, OS2PMApi;

const
    AppName = 'PM Cmd';
    Title = AppName + ' 1.0   OS/2 command prompt';
    CRLF = #13#10;
    Console = 0; { Default HKBD and HVIO. }
    StdOut = 1; { Standard output HFILE. }
    FreeHandle = -1; { DosDupHandle allocates an unused HFILE. }
    CurrentDisk = 0;
    FirstDisk = 1; { A: }
    EmptyFile = 0;
    FirstByte = 0;
    OneEntry = 1;

    { FSALLOCATE multiplies two unsigned ULONGs and one USHORT. The same
      accumulator also holds the sum of the 64-bit FILEFINDBUF4L lengths. }
    CountWords = (2 * SizeOf(ULong) + SizeOf(SmallWord)) div SizeOf(SmallWord);
    WordBase = LongInt(High(SmallWord)) + 1;
    LineLimit = 255; { Maximum short string in Virtual Pascal. }
    HistoryLimit = 24; { Recall the last commands in this session. }
    EntriesLimit = 64; { Maximum guest environment variables. }
    EnvironmentBytes = 4096; { PM Anywhere's process environment page. }
    BatchLines = 256; { Bound command file execution. }
    DataBytes = 4096; { File transfer buffer. }
    NormalCell = $0720; { Light gray space on black. }
    LastCell = $FFFF; { VioScrollUp clips to the physical screen. }
    Columns = 80; { Standard OS/2 text mode. }
    MaxPrefix = Columns div 2; { Reserve at least half the row for line editing. }
    PathTail = Columns div 4; { Keep the end of a long directory visible. }
    ClearRows = $FFFF; { Scroll every row out of the selected rectangle. }
    NoRedirect = 0; { No one-based position for an input or output operator. }
    EnvironmentEnd = 2; { A final ASCIIZ string and the extra terminating NUL. }
    RexxMarker = '/*'; { OS/2 command files starting with this require REXX. }
    ScanOnly = #0; { KBDKEYINFO carries a scan code without a character. }
    Origin = 0; { First VIO row or column. }
    ScanHome = $47;
    ScanUp = $48;
    ScanLeft = $4B;
    ScanRight = $4D;
    ScanEnd = $4F;
    ScanDown = $50;
    ScanDelete = $53;
    EnterKey = #13;
    BackspaceKey = #8;
    EscapeKey = #27;
    BreakKey = #3; { Ctrl+C }
    EndOfText = #26; { DOS text file marker. }
    ReadMode = open_access_ReadOnly or open_share_DenyNone;
    WriteMode = open_access_WriteOnly or open_share_DenyNone;

type
    TPath = array[0..cchMaxPath - 1] of Char;
    TEnvironment = array[1..EntriesLimit] of String;
    TByteCount = array[1..CountWords] of SmallWord; { Least significant word first. }

    { Both search levels return a length-prefixed name followed by a NUL.
      The VP records stop at the last character of a full-length name. }
    TFindBuffer = packed record
        case Boolean of
            True: (
                Wide: FileFindBuf4L;
                Terminator: Char
            );

            False: (Legacy: FileFindBuf4);
    end;

var
    History: array[1..HistoryLimit] of String;
    HistorySize, EnvCount: Integer;
    Vars: TEnvironment;
    Done, InBatch, Quiet, InChild, LeaveChild: Boolean;
    LastCode: ULong;

function Upper(S: String): String;
var
    I: Integer;
begin
    for I := 1 to Length(S) do
        S[I] := UpCase(S[I]);

    Upper := S;
end;

function Trim(S: String): String;
begin
    while (S <> '') and (S[1] <= ' ') do
        Delete(S, 1, 1);

    while (S <> '') and (S[Length(S)] <= ' ') do
        Delete(S, Length(S), 1);

    Trim := S;
end;

function Number(Value: LongInt): String;
var
    S: String;
begin
    Str(Value, S);

    Number := S;
end;

{ Split one word, preserving the original argument tail for DosExecPgm. }
function WordOf(var S: String): String;
var
    N: Integer;
    Stop: Char;
begin
    S := Trim(S);
    Stop := ' ';

    if (S <> '') and (S[1] = '"') then
    begin
        Stop := '"';

        Delete(S, 1, 1);
    end;

    N := Pos(Stop, S);

    if N = 0 then
        N := Length(S) + 1;

    WordOf := Copy(S, 1, N - 1);
    S := Trim(Copy(S, N + 1, LineLimit));
end;

{ Use the standard stream for commands and the screen for editing. }
procedure OutputText(S: String);
var
    Actual: ULong;
begin
    if S <> '' then
        DosWrite(StdOut, S[1], Length(S), Actual);
end;

procedure Display(S: String);
begin
    if S <> '' then
        VioWrtTTY(@S[1], Length(S), Console);
end;

function Directory: String;
var
    Disk, Mask, Capacity: ULong;
    Path: TPath;
begin
    Directory := '?';
    Capacity := SizeOf(Path);

    if DosQueryCurrentDisk(Disk, Mask) <> no_Error then
        Exit;

    if DosQueryCurrentDir(CurrentDisk, Path, Capacity) <> no_Error then
        Exit;

    Directory := Chr(Ord('A') + Disk - FirstDisk) + ':\' + StrPas(Path);
end;

{ The first arrow saves the editable draft. Match its prefix, ignoring
  case, and restore the exact draft and caret after the most recent match. }
procedure RecallCommand(Older: Boolean; var S, Draft: String; var Cursor, DraftCursor, Recall: Integer);
var
    Candidate, Step: Integer;
    Prefix: String;
begin
    if Recall > HistorySize then
    begin
        if not Older then
            Exit;

        Draft := S;
        DraftCursor := Cursor;
    end;

    Prefix := Upper(Draft);

    if Older then
        Step := -1
    else
        Step := 1;

    Candidate := Recall + Step;

    while (Candidate >= 1) and (Candidate <= HistorySize) do
    begin
        if Upper(Copy(History[Candidate], 1, Length(Prefix))) = Prefix then
        begin
            Recall := Candidate;
            S := History[Recall];
            Cursor := Length(S);

            Exit;
        end;

        Inc(Candidate, Step);
    end;

    if not Older then
    begin
        Recall := HistorySize + 1;
        S := Draft;
        Cursor := DraftCursor;
    end;
end;

{ Move an exact repeat to the newest slot. Keep case-sensitive arguments. }
procedure Remember(S: String);
var
    I: Integer;
begin
    if Trim(S) = '' then
        Exit;

    I := 1;

    while (I <= HistorySize) and (History[I] <> S) do
        Inc(I);

    if (I > HistorySize) and (HistorySize = HistoryLimit) then
        I := 1;

    if I > HistorySize then
        Inc(HistorySize)
    else
        while I < HistorySize do
        begin
            History[I] := History[I + 1];

            Inc(I);
        end;

    History[HistorySize] := S;
end;

procedure ReadCommand(var S: String);
var
    Key: KbdKeyInfo;
    Row, Column: SmallWord;
    Cursor, DraftCursor, Recall, Start, Width: Integer;
    Draft, Visible, Prefix: String;
begin
    S := '';
    Prefix := '[' + Directory + '] ';

    if Length(Prefix) >= MaxPrefix then
        Prefix := '[...\' + Copy(Prefix, Length(Prefix) - PathTail + 1, LineLimit);

    VioGetCurPos(Row, Column, Console);

    if Column <> Origin then
        Display(CRLF);

    Display(Prefix);
    VioGetCurPos(Row, Column, Console);

    Width := Columns - Column - 1;
    Cursor := 0;
    Recall := HistorySize + 1;
    Draft := '';
    DraftCursor := 0;
    Start := 1;

    repeat
        if KbdCharIn(Key, io_Wait, Console) <> no_Error then
        begin
            Done := True;

            Exit;
        end;

        case Key.chChar of
            EnterKey:
                Break;

            BreakKey, EscapeKey:
                begin
                    S := '';
                    Cursor := 0;
                    Recall := HistorySize + 1;
                end;

            BackspaceKey:
                if Cursor > 0 then
                begin
                    Recall := HistorySize + 1;

                    Delete(S, Cursor, 1);
                    Dec(Cursor);
                end;

            ScanOnly:
                case Key.chScan of
                    ScanLeft:
                        if Cursor > 0 then
                            Dec(Cursor);

                    ScanRight:
                        if Cursor < Length(S) then
                            Inc(Cursor);

                    ScanHome:
                        Cursor := 0;

                    ScanEnd:
                        Cursor := Length(S);

                    ScanDelete:
                        begin
                            Delete(S, Cursor + 1, 1);

                            Recall := HistorySize + 1;
                        end;

                    ScanUp, ScanDown:
                        RecallCommand(Key.chScan = ScanUp, S, Draft, Cursor, DraftCursor, Recall);
                end;

            else
                if (Key.chChar >= ' ') and (Length(S) < LineLimit) then
                begin
                    Recall := HistorySize + 1;

                    Inc(Cursor);
                    Insert(Key.chChar, S, Cursor);
                end;
        end;

        if Cursor < Start - 1 then
            Start := Cursor + 1;

        if Cursor >= Start + Width then
            Start := Cursor - Width + 1;

        Visible := Copy(S, Start, Width);

        while Length(Visible) < Width do
            Visible := Visible + ' ';

        VioSetCurPos(Row, Column, Console);
        Display(Visible);
        VioSetCurPos(Row, Column + Cursor - Start + 1, Console);
    until False;

    Display(CRLF);
    Remember(S);
end;

{ Keep a private copy. Construct the child's double-NUL environment
  explicitly without editing the process information block. }
procedure LoadEnvironment;
var
    T: PTib;
    P: PPib;
    Entry: PChar;
begin
    EnvCount := 0;

    if DosGetInfoBlocks(T, P) <> no_Error then
        Exit;

    Entry := P^.Pib_pchEnv;

    while (Entry^ <> #0) and (EnvCount < EntriesLimit) do
    begin
        Inc(EnvCount);

        Vars[EnvCount] := StrPas(Entry);

        Inc(Entry, StrLen(Entry) + 1);
    end;
end;

function Variable(Name: String): String;
var
    I: Integer;
begin
    Name := Upper(Name) + '=';

    for I := 1 to EnvCount do
        if Pos(Name, Upper(Vars[I])) = 1 then
        begin
            Variable := Copy(Vars[I], Length(Name) + 1, LineLimit);

            Exit;
        end;

    Variable := '';
end;

function SetVariable(S: String): ULong;
var
    I, N: Integer;
    Name: String;
begin
    SetVariable := no_Error;
    N := Pos('=', S);

    if N = 0 then
    begin
        for I := 1 to EnvCount do
            if (S = '') or (Pos(Upper(S), Upper(Vars[I])) = 1) then
                OutputText(Vars[I] + CRLF);

        Exit;
    end;

    SetVariable := error_Invalid_Parameter;

    if N = 1 then
        Exit;

    Name := Upper(Copy(S, 1, N));
    I := 1;

    while (I <= EnvCount) and (Pos(Name, Upper(Vars[I])) <> 1) do
        Inc(I);

    if I > EntriesLimit then
        Exit;

    if I > EnvCount then
        Inc(EnvCount);

    Vars[I] := Name + Copy(S, N + 1, LineLimit);

    if N = Length(S) then
    begin
        Vars[I] := Vars[EnvCount];

        Dec(EnvCount);
    end;

    SetVariable := no_Error;
end;

function Expand(var S: String): Boolean;
var
    First, Last: Integer;
    Value: String;
begin
    Expand := False;
    First := 1;

    while First <= Length(S) do
    begin
        if S[First] <> '%' then
            Inc(First)
        else
        begin
            Last := First + 1;

            while (Last <= Length(S)) and (S[Last] <> '%') do
                Inc(Last);

            if Last > Length(S) then
                Break;

            Value := Variable(Copy(S, First + 1, Last - First - 1));

            if Last = First + 1 then
                Value := '%';

            Delete(S, First, Last - First + 1);

            if Length(S) + Length(Value) > LineLimit then
                Exit;

            Insert(Value, S, First);
            Inc(First, Length(Value));
        end;
    end;

    Expand := True;
end;

{ Write a value right aligned without truncating large byte counts. }
function Padded(Value: String; Width: Integer; Fill: Char): String;
begin
    while Length(Value) < Width do
        Value := Fill + Value;

    Padded := Value;
end;

{ Warp uses QSV version 20.45 for the user-visible OS/2 4.50. }
function ShowVersion: ULong;
const
    WarpMajor = 20; { OS/2 2.x and Warp use the same API major. }
    DecimalBase = 10;
    MinorWidth = 2; { Always print two decimal places. }

var
    Version: record
        Major, Minor: ULong;
    end;

    Major, Minor, RC: ULong;
begin
    RC := DosQuerySysInfo(qsv_Version_Major, qsv_Version_Minor, Version, SizeOf(Version));

    if RC = no_Error then
    begin
        Major := Version.Major;
        Minor := Version.Minor;

        if Major = WarpMajor then
        begin
            Major := Minor div DecimalBase;
            Minor := Minor mod DecimalBase * DecimalBase;
        end;

        OutputText(
            CRLF + 'The Operating System/2 Version is ' + Number(Major) +
                '.' + Padded(Number(Minor), MinorWidth, '0') + CRLF + CRLF
        );
    end;

    ShowVersion := RC;
end;

{ Print each half of the volume serial as four uppercase hexadecimal digits. }
function HexWord(Value: SmallWord): String;
const
    Digits: String = '0123456789ABCDEF';
    HexBase = 16;
    WordDigits = 4;

var
    S: String;
    I: Integer;
begin
    S := '';

    for I := 1 to WordDigits do
    begin
        S := Digits[Value mod HexBase + 1] + S;
        Value := Value div HexBase;
    end;

    HexWord := S;
end;

{ DIR reads the active OS/2 country and process code page once per listing. }
procedure DirectoryFormat(var Format: CountryInfo);
const
    DefaultCountry = 0; { COUNTRYCODE selects the system country. }
    DefaultCodePage = 0; { Use the active process code page. }
    USCountry = 1; { The original US CMD.EXE uses dashes for DIR. }

var
    Code: CountryCode;
    Actual: ULong;
begin
    Code.country := DefaultCountry;
    Code.codepage := DefaultCodePage;

    if DosQueryCtryInfo(SizeOf(Format), Code, Format, Actual) <> no_Error then
    begin
        FillChar(Format, SizeOf(Format), 0);

        Format.country := USCountry;
        Format.szTimeSeparator[0] := ':';
    end;

    if Format.country = USCountry then
        Format.szDateSeparator[0] := '-';
end;

{ Keep the size column fixed for both 12-hour and 24-hour clocks. }
function FileStamp(Date: FDate; Time: FTime; const Format: CountryInfo): String;
const
    FileEpoch = 1980; { FDATE years start in 1980. }
    Century = 100;
    HalfDay = 12;
    PairWidth = 2;
    DayFirst = 1; { COUNTRYINFO.fsDateFmt }
    YearFirst = 2;
    Clock12 = 0; { COUNTRYINFO.fsTimeFmt }

var
    Month, Day, Year, Hour, Minute: Integer;
    DayText, MonthText, YearText, Stamp: String;
    Suffix, Separator, Padding: Char;
begin
    Month := (Date and mfdMonth) shr sfdMonth;
    Day := (Date and mfdDay) shr sfdDay;
    Year := (Date and mfdYear) shr sfdYear + FileEpoch;
    Hour := (Time and mftHours) shr sftHours;
    Minute := (Time and mftMinutes) shr sftMinutes;
    DayText := Padded(Number(Day), PairWidth, '0');
    MonthText := Padded(Number(Month), PairWidth, '0');
    YearText := Padded(Number(Year mod Century), PairWidth, '0');
    Separator := Format.szDateSeparator[0];

    case Format.fsDateFmt of
        DayFirst:
            Stamp := DayText + Separator + MonthText + Separator + YearText;

        YearFirst:
            Stamp := YearText + Separator + MonthText + Separator + DayText;

        else
            Stamp := Padded(Number(Month), PairWidth, ' ') + Separator + DayText + Separator + YearText;
    end;

    Suffix := ' ';
    Padding := '0';

    if Format.fsTimeFmt = Clock12 then
    begin
        if Hour < HalfDay then
            Suffix := 'a'
        else
            Suffix := 'p';

        Hour := Hour mod HalfDay;

        if Hour = 0 then
            Hour := HalfDay;

        Padding := ' ';
    end;

    FileStamp := Stamp + '  ' + Padded(Number(Hour), PairWidth, Padding) + Format.szTimeSeparator[0] +
        Padded(Number(Minute), PairWidth, '0') + Suffix;
end;

{ Resolve only the directory. Keep wildcards out of FIL_QUERYFULLNAME. }
function ListPath(var Mask, Folder: String): ULong;
var
    Name, Full: TPath;
    Status: FileStatus3;
    I: Integer;
    RC: ULong;
begin
    if Mask = '' then
        Mask := '*';

    if Mask[Length(Mask)] in [':', '\'] then
        Mask := Mask + '*'
    else if (DosQueryPathInfo(StrPCopy(Name, Mask), fil_Standard, Status, SizeOf(Status)) = no_Error) and
        (Status.attrFile and file_Directory <> 0) then
        Mask := Mask + '\*';

    I := Length(Mask);

    while (I > 0) and not (Mask[I] in [':', '\']) do
        Dec(I);

    Folder := Copy(Mask, 1, I);

    if (I = 0) or (Mask[I] = ':') then
        Folder := Folder + '.';

    RC := DosQueryPathInfo(StrPCopy(Name, Folder), fil_QueryFullName, Full, SizeOf(Full));

    if RC = no_Error then
        Folder := StrPas(Full);

    ListPath := RC;
end;

{ Virtual Pascal defines ULong as signed LongInt and QWord as two of
  those fields. Keep file sizes unsigned without a floating-point conversion. }
procedure AddBytes(var Total: TByteCount; const Amount: TByteCount);
var
    I: Integer;
    Sum: LongInt;
begin
    Sum := 0;

    for I := Low(Total) to High(Total) do
    begin
        Sum := Sum + Total[I] + Amount[I];
        Total[I] := Sum mod WordBase;
        Sum := Sum div WordBase;
    end;
end;

{ Treat every bit of an FSALLOCATE field as part of the unsigned factor. }
procedure MultiplyBytes(var Value: TByteCount; Factor: ULong);
var
    Part: TByteCount;
begin
    Part := Value;

    FillChar(Value, SizeOf(Value), 0);

    while Factor <> 0 do
    begin
        if Odd(Factor) then
            AddBytes(Value, Part);

        Factor := Factor shr 1;

        if Factor <> 0 then
            AddBytes(Part, Part);
    end;
end;

{ Divide from the most significant word. The carry is one decimal digit. }
function ByteText(Value: TByteCount): String;
const
    DecimalBase = 10;

var
    I: Integer;
    Carry: LongInt;
    S: String;
    More: Boolean;
begin
    S := '';

    repeat
        Carry := 0;
        More := False;

        for I := High(Value) downto Low(Value) do
        begin
            Carry := Carry * WordBase + Value[I];
            Value[I] := Carry div DecimalBase;
            Carry := Carry mod DecimalBase;

            if Value[I] <> 0 then
                More := True;
        end;

        S := Chr(Ord('0') + Carry) + S;
    until not More;

    ByteText := S;
end;

{ The US CMD.EXE listing aligns size, EA bytes and name at fixed columns.
  Use separate writes so a long name can wrap without losing its tail. }
procedure ListEntry(var Info: FileFindBuf4L; const Format: CountryInfo; var Used: TByteCount);
const
    SizeWidth = 10; { Last size digit at column 26. }
    EAWidth = 12; { Last EA digit at column 38. }
    EmptyEAList = SizeOf(ULong); { Only the FEA2LIST length field. }

var
    Size: String;
    EABytes: ULong;
    LengthBytes: TByteCount;
begin
    if Info.attrFile and file_Directory <> 0 then
        Size := '<DIR>'
    else
    begin
        FillChar(LengthBytes, SizeOf(LengthBytes), 0);
        Move(Info.cbFile, LengthBytes, SizeOf(Info.cbFile));
        AddBytes(Used, LengthBytes);

        Size := ByteText(LengthBytes);
    end;

    EABytes := Info.cbList;

    if EABytes <= EmptyEAList then
        EABytes := 0;

    OutputText(
        FileStamp(Info.fdateLastWrite, Info.ftimeLastWrite, Format) + Padded(' ' + Size, SizeWidth, ' ') +
            Padded(Number(EABytes), EAWidth, ' ') + '  '
    );
    OutputText(Info.achName);
    OutputText(CRLF);
end;

{ Query the selected OS/2 volume, including a drive other than the current
  one. Both dot entries count in a subdirectory. EA bytes are separate. }
function ListFiles(Mask: String): ULong;
const
    CountWidth = 9;
    SummaryWidth = 28; { Final digit of bytes used and bytes free. }
    CountLabel = ' file(s)';

var
    Name: TPath;
    Folder: String;
    Search: HDir;
    Buffer: TFindBuffer;
    Converted: FileFindBuf4L;
    LargeFiles: Boolean;
    Format: CountryInfo;
    Volume: FsInfo;
    Space: FsAllocate;
    Disk, Count, Files, RC: ULong;
    Used, FreeBytes: TByteCount;
begin
    RC := ListPath(Mask, Folder);

    if RC = no_Error then
    begin
        Disk := Ord(UpCase(Folder[1])) - Ord('A') + FirstDisk;
        RC := DosQueryFSInfo(Disk, fsil_VolSer, Volume, SizeOf(Volume));
    end;

    if RC = no_Error then
        RC := DosQueryFSInfo(Disk, fsil_Alloc, Space, SizeOf(Space));

    if RC <> no_Error then
    begin
        ListFiles := RC;

        Exit;
    end;

    OutputText(CRLF + ' The volume label in drive ' + Folder[1] + ' is ' + Volume.vol + '.' + CRLF);
    OutputText(
        ' The Volume Serial Number is ' + HexWord(Volume.ftimeCreation) +
            ':' + HexWord(Volume.fdateCreation) + '.' + CRLF
    );
    OutputText(' Directory of ');
    OutputText(Folder);
    OutputText(CRLF + CRLF);
    DirectoryFormat(Format);

    Files := 0;

    FillChar(Used, SizeOf(Used), 0);

    Search := hdir_Create;
    Count := OneEntry;
    RC := DosFindFirst(
        StrPCopy(Name, Mask),
        Search,
        file_Directory or file_ReadOnly,
        Buffer,
        SizeOf(Buffer),
        Count,
        fil_QueryEaSizeL
    );
    LargeFiles := RC <> error_Invalid_Level;

    if not LargeFiles then
    begin
        { Older OS/2 kernels implement only the original FILEFINDBUF4. }
        Search := hdir_Create;
        Count := OneEntry;
        RC := DosFindFirst(
            Name,
            Search,
            file_Directory or file_ReadOnly,
            Buffer,
            SizeOf(Buffer),
            Count,
            fil_QueryEaSize
        );
    end;

    if RC = no_Error then
    begin
        repeat
            if LargeFiles then
                ListEntry(Buffer.Wide, Format, Used)
            else
            begin
                Converted.fdateLastWrite := Buffer.Legacy.fdateLastWrite;
                Converted.ftimeLastWrite := Buffer.Legacy.ftimeLastWrite;
                Converted.cbFile.Lo := Buffer.Legacy.cbFile;
                Converted.cbFile.Hi := 0;
                Converted.attrFile := Buffer.Legacy.attrFile;
                Converted.cbList := Buffer.Legacy.cbList;
                Converted.achName := Buffer.Legacy.achName;

                ListEntry(Converted, Format, Used);
            end;

            Inc(Files);

            Count := OneEntry;
            RC := DosFindNext(Search, Buffer, SizeOf(Buffer), Count);
        until RC <> no_Error;

        DosFindClose(Search);

        if RC = error_No_More_Files then
        begin
            FillChar(FreeBytes, SizeOf(FreeBytes), 0);

            FreeBytes[Low(FreeBytes)] := Space.cbSector;

            MultiplyBytes(FreeBytes, Space.cSectorUnit);
            MultiplyBytes(FreeBytes, Space.cUnitAvail);
            OutputText(
                Padded(Number(Files), CountWidth, ' ') + CountLabel +
                    Padded(' ' + ByteText(Used), SummaryWidth - CountWidth - Length(CountLabel), ' ') +
                    ' bytes used' + CRLF
            );
            OutputText(Padded(ByteText(FreeBytes), SummaryWidth, ' ') + ' bytes free' + CRLF + CRLF);

            RC := no_Error;
        end;
    end;

    ListFiles := RC;
end;

{ Normalize bare LF for terminal display while leaving input bytes intact. }
function TypeFile(Name: PChar): ULong;
var
    FileHandle: HFile;
    Data: array[1..DataBytes] of Char;
    RC, Actual, Action, I, Offset: ULong;
    Previous: Char;
begin
    RC := DosOpen(
        Name,
        FileHandle,
        Action,
        EmptyFile,
        file_Normal,
        open_action_Open_If_Exists,
        ReadMode,
        nil
    );

    if RC = no_Error then
    begin
        Previous := #0;

        repeat
            RC := DosRead(FileHandle, Data, SizeOf(Data), Actual);

            if (RC <> no_Error) or (Actual = 0) then
                Break;

            Offset := 1;

            for I := 1 to Actual do
            begin
                if (Data[I] = #10) and (Previous <> #13) then
                begin
                    if I > Offset then
                        DosWrite(StdOut, Data[Offset], I - Offset, Action);

                    OutputText(#13);

                    Offset := I;
                end;

                Previous := Data[I];
            end;

            DosWrite(StdOut, Data[Offset], Actual - Offset + 1, Action);
        until False;

        DosClose(FileHandle);
    end;

    TypeFile := RC;
end;

function Locate(Name: String; var Path: TPath): Boolean;
var
    Buffer, Search: TPath;
    Info: FileStatus3;
begin
    if (Pos('\', Name) > 0) or (Pos(':', Name) > 0) or (Pos('/', Name) > 0) then
        Locate := (
            DosQueryPathInfo(StrPCopy(Buffer, Name), fil_Standard, Info, SizeOf(Info)) = no_Error
        ) and
            (DosQueryPathInfo(Buffer, fil_QueryFullName, Path, SizeOf(Path)) = no_Error)
    else
        Locate := DosSearchPath(
            dsp_ImpliedCur,
            StrPCopy(Search, Variable('PATH')),
            StrPCopy(Buffer, Name),
            Path,
            SizeOf(Path)
        ) = no_Error;
end;

{ An OS/2 argument list starts with the executable name, a NUL, the
  unparsed tail and two NULs. The environment is an independent list. }
function Launch(var Path: TPath; Args: String): ULong;
var
    Obj: TPath;
    Arguments: array[0..cchMaxPath + LineLimit + 1] of Char;
    Env: array[0..EnvironmentBytes - 1] of Char;
    Codes: ResultCodes;
    N, I: Integer;
    RC: ULong;
begin
    Launch := error_Invalid_Parameter;

    FillChar(Arguments, SizeOf(Arguments), 0);
    FillChar(Env, SizeOf(Env), 0);

    N := StrLen(Path);

    Move(Path, Arguments, N);

    if Args <> '' then
        Move(Args[1], Arguments[N + 1], Length(Args));

    N := 0;

    for I := 1 to EnvCount do
    begin
        if N + Length(Vars[I]) + EnvironmentEnd > SizeOf(Env) then
            Exit;

        Move(Vars[I][1], Env[N], Length(Vars[I]));
        Inc(N, Length(Vars[I]) + 1);
    end;

    RC := DosExecPgm(Obj, SizeOf(Obj), exec_Sync, Arguments, Env, Codes, Path);

    if RC = no_Error then
    begin
        LastCode := Codes.codeResult;

        if LastCode <> no_Error then
            Display('Exit code ' + Number(LastCode) + CRLF);
    end;

    Launch := RC;
end;

function RunLine(Line: String): ULong; forward;

{ Read a bounded text command file. Nested scripts and REXX are refused. }
function Batch(var Path: TPath): ULong;
var
    Data: array[1..DataBytes + 1] of Char;
    F: HFile;
    Line: String;
    RC, Actual, Action: ULong;
    I, Lines: Integer;
begin
    Batch := error_Invalid_Function;

    if InBatch then
        Exit;

    RC := DosOpen(Path, F, Action, EmptyFile, file_Normal, open_action_Open_If_Exists, ReadMode, nil);

    if RC <> no_Error then
    begin
        Batch := RC;

        Exit;
    end;

    RC := DosRead(F, Data, SizeOf(Data), Actual);

    DosClose(F);

    Batch := error_Bad_Format;

    if (RC <> no_Error) or (Actual > DataBytes) then
        Exit;

    if (Actual >= Length(RexxMarker)) and (StrLComp(@Data[1], RexxMarker, Length(RexxMarker)) = 0) then
        Exit;

    InBatch := True;
    Quiet := False;
    I := 1;
    Lines := 0;

    while (I <= Actual) and not Done and not LeaveChild do
    begin
        Inc(Lines);

        Line := '';

        while (I <= Actual) and not (Data[I] in [#0, #10, #13, EndOfText]) do
        begin
            if Length(Line) >= LineLimit then
                Break;

            Line := Line + Data[I];

            Inc(I);
        end;

        if (Lines > BatchLines) or ((I <= Actual) and not (Data[I] in [#10, #13, EndOfText])) then
        begin
            RC := error_Bad_Format;

            Break;
        end;

        if (I <= Actual) and (Data[I] = EndOfText) then
            I := Actual + 1;

        while (I <= Actual) and (Data[I] in [#10, #13]) do
            Inc(I);

        Line := Trim(Line);

        if (Line <> '') and (Line[1] = '@') then
            Delete(Line, 1, 1)
        else if not Quiet then
            Display(Line + CRLF);

        RC := RunLine(Line);

        if (RC <> no_Error) or (LastCode <> no_Error) then
            Break;
    end;

    InBatch := False;
    Quiet := False;
    Batch := RC;
end;

function ProgramOrScript(Name, Args: String): ULong;
var
    Path: TPath;
    Ext: String;
    Found: Boolean;
begin
    ProgramOrScript := error_File_Not_Found;
    Ext := Upper(Copy(Name, Length(Name) - Length('.EXE') + 1, Length('.EXE')));

    if (Ext = '.CMD') or (Ext = '.EXE') then
        Found := Locate(Name, Path)
    else
    begin
        if Length(Name) + Length('.EXE') > LineLimit then
            Exit;

        Found := Locate(Name + '.EXE', Path);

        if not Found then
            Found := Locate(Name + '.CMD', Path);
    end;

    if not Found then
        Exit;

    Name := StrPas(Path);

    if Upper(Copy(Name, Length(Name) - Length('.CMD') + 1, Length('.CMD'))) = '.CMD' then
    begin
        if Args <> '' then
            ProgramOrScript := error_Invalid_Parameter
        else
            ProgramOrScript := Batch(Path);
    end
    else
        ProgramOrScript := Launch(Path, Args);
end;

procedure Help;
begin
    OutputText('DIR [mask]   TYPE file   COPY source target   REN source target   DEL file' + CRLF);
    OutputText('CD [dir]   MD dir   RD dir   C:   CLS   SET [name=value]   ECHO text   EXIT' + CRLF);
    OutputText('Run a text EXE or a short .CMD file. Use %NAME% for variables.' + CRLF);
    OutputText('CMD /C command   IF [NOT] EXIST mask command   < input   > output   >> append' + CRLF);
    OutputText('Up/Down recall matching commands. Esc clears the line.' + CRLF);
end;

function Interpret(Line: String): ULong;
var
    Name, Cmd, Src, Dest, Args: String;
    A, B: TPath;
    Cell: SmallWord;
begin
    Interpret := no_Error;
    Name := WordOf(Line);
    Cmd := Upper(Name);
    Args := Line;
    Src := WordOf(Line);
    Dest := WordOf(Line);

    StrPCopy(A, Src);
    StrPCopy(B, Dest);

    if (Cmd = '') or (Cmd = 'REM') then
        Exit;

    if (Cmd = 'HELP') or (Cmd = '?') then
        Help
    else if Cmd = 'VER' then
        Interpret := ShowVersion
    else if Cmd = 'EXIT' then
    begin
        if InChild then
            LeaveChild := True
        else
            Done := True;
    end
    else if Cmd = 'CLS' then
    begin
        Cell := NormalCell;

        VioScrollUp(Origin, Origin, LastCell, LastCell, ClearRows, Cell, Console);
        VioSetCurPos(Origin, Origin, Console);
    end
    else if Cmd = 'SET' then
        Interpret := SetVariable(Args)
    else if Cmd = 'ECHO' then
    begin
        if Upper(Args) = 'OFF' then
            Quiet := True
        else if Upper(Args) = 'ON' then
            Quiet := False
        else
            OutputText(Args + CRLF);
    end
    else if (Length(Cmd) = Length('C:')) and (Cmd[2] = ':') and (Cmd[1] in ['A'..'Z']) then
        Interpret := DosSetDefaultDisk(Ord(Cmd[1]) - Ord('A') + FirstDisk)
    else if (Cmd = 'COPY') or (Cmd = 'REN') or (Cmd = 'RENAME') then
    begin
        if (Src = '') or (Dest = '') or (Line <> '') then
            Interpret := error_Invalid_Parameter
        else if Cmd = 'COPY' then
            Interpret := DosCopy(A, B, dcpy_Existing)
        else
            Interpret := DosMove(A, B);
    end
    else if (Cmd = 'CD') or (Cmd = 'CHDIR') then
    begin
        if Src = '' then
            OutputText(Directory + CRLF)
        else if Dest <> '' then
            Interpret := error_Invalid_Parameter
        else
            Interpret := DosSetCurrentDir(A);
    end
    else if Cmd = 'CD..' then
        Interpret := DosSetCurrentDir('..')
    else if Cmd = 'DIR' then
        Interpret := ListFiles(Src)
    else if Cmd = 'TYPE' then
        Interpret := TypeFile(A)
    else if (Cmd = 'MD') or (Cmd = 'MKDIR') then
        Interpret := DosCreateDir(A, nil)
    else if (Cmd = 'RD') or (Cmd = 'RMDIR') then
        Interpret := DosDeleteDir(A)
    else if (Cmd = 'DEL') or (Cmd = 'ERASE') then
    begin
        if Dest <> '' then
            Interpret := error_Invalid_Parameter
        else
            Interpret := DosDelete(A);
    end
    else
        Interpret := ProgramOrScript(Name, Args);
end;

{ Save and restore the actual OS/2 standard handle around one command. }
function WithFile(Line, Name: String; Input, AppendMode: Boolean): ULong;
const
    StdIn = 0; { Standard input HFILE. }

var
    F, Saved, Target: HFile;
    Path: TPath;
    Mode, Flags, RC, Action: ULong;
begin
    Target := StdOut;
    Mode := WriteMode;
    Flags := open_action_Create_If_New or open_action_Replace_If_Exists;

    if Input then
    begin
        Target := StdIn;
        Mode := ReadMode;
        Flags := open_action_Open_If_Exists;
    end
    else if AppendMode then
        Flags := open_action_Create_If_New or open_action_Open_If_Exists;

    Saved := FreeHandle;
    RC := DosDupHandle(Target, Saved);

    if RC = no_Error then
    begin
        RC := DosOpen(StrPCopy(Path, Name), F, Action, EmptyFile, file_Normal, Flags, Mode, nil);

        if RC = no_Error then
        begin
            if AppendMode then
                RC := DosSetFilePtr(F, FirstByte, file_End, Action);

            if RC = no_Error then
                RC := DosDupHandle(F, Target);

            DosClose(F);

            if RC = no_Error then
            begin
                RC := Interpret(Line);

                DosDupHandle(Saved, Target);
            end;
        end;

        DosClose(Saved);
    end;

    WithFile := RC;
end;

{ CMD /C has its own variable table. Restore the original disk and working
  directory after the command and leave the caller's files in place. }
function SubCommand(Args: String): ULong;
var
    Saved: TEnvironment;
    Count: Integer;
    Disk, Mask: ULong;
    Dir: TPath;
    OriginalBatch, OriginalQuiet: Boolean;
begin
    SubCommand := error_Invalid_Parameter;

    if InChild or InBatch then
        Exit;

    if Upper(WordOf(Args)) <> '/C' then
        Exit;

    if Args = '' then
        Exit;

    if (Length(Args) > 1) and (Args[1] = '"') and (Args[Length(Args)] = '"') then
        Args := Copy(Args, 2, Length(Args) - 2);

    if DosQueryCurrentDisk(Disk, Mask) <> no_Error then
        Exit;

    StrPCopy(Dir, Directory);

    Saved := Vars;
    Count := EnvCount;
    OriginalBatch := InBatch;
    OriginalQuiet := Quiet;
    InChild := True;
    SubCommand := RunLine(Args);
    InChild := False;
    LeaveChild := False;
    Quiet := OriginalQuiet;
    InBatch := OriginalBatch;
    Vars := Saved;
    EnvCount := Count;

    DosSetDefaultDisk(Disk);
    DosSetCurrentDir(Dir);
end;

{ Evaluate conditions before opening redirected files. The filesystem
  supplies wildcard matching and distinguishes missing files from errors. }
function Conditions(var Line: String): ULong;
const
    Attributes = file_Directory or file_ReadOnly or file_Hidden or file_System;

var
    Tail, Token, Mask: String;
    Name: TPath;
    Search: HDir;
    Info: FileFindBuf4;
    Count, RC: ULong;
    Negate, Found: Boolean;
begin
    Conditions := no_Error;

    repeat
        Tail := Line;

        if Upper(WordOf(Tail)) <> 'IF' then
            Exit;

        Token := Upper(WordOf(Tail));
        Negate := Token = 'NOT';

        if Negate then
            Token := Upper(WordOf(Tail));

        Mask := WordOf(Tail);

        if (Token <> 'EXIST') or (Mask = '') or (Tail = '') then
        begin
            Conditions := error_Invalid_Parameter;

            Exit;
        end;

        Search := hdir_Create;
        Count := OneEntry;
        RC := DosFindFirst(
            StrPCopy(Name, Mask),
            Search,
            Attributes,
            Info,
            SizeOf(Info),
            Count,
            fil_QueryEaSize
        );
        Found := RC = no_Error;

        if Found then
            DosFindClose(Search)
        else if (RC <> error_File_Not_Found) and
            (RC <> error_Path_Not_Found) and
            (RC <> error_No_More_Files) then
        begin
            Conditions := RC;

            Exit;
        end;

        if Found = Negate then
            Line := ''
        else
            Line := Tail;
    until Line = '';
end;

function RunLine(Line: String): ULong;
var
    I, CutAt: Integer;
    Quoted, Input, AppendMode: Boolean;
    Name, Args, Cmd: String;
    RC: ULong;
begin
    LastCode := no_Error;
    RunLine := no_Error;
    Line := Trim(Line);

    if Line = '' then
        Exit;

    Args := Line;
    Cmd := Upper(WordOf(Args));

    if Cmd = 'REM' then
        Exit;

    if (Cmd = 'CMD') or (Cmd = 'CMD.EXE') then
    begin
        RunLine := SubCommand(Args);

        Exit;
    end;

    RunLine := error_Invalid_Parameter;

    if not Expand(Line) then
        Exit;

    RC := Conditions(Line);

    if (RC <> no_Error) or (Line = '') then
    begin
        RunLine := RC;

        Exit;
    end;

    Quoted := False;
    CutAt := NoRedirect;

    for I := 1 to Length(Line) do
    begin
        if Line[I] = '"' then
            Quoted := not Quoted;

        if not Quoted then
        begin
            if Line[I] in ['|', '&'] then
                Exit;

            if Line[I] in ['<', '>'] then
            begin
                CutAt := I;

                Break;
            end;
        end;
    end;

    if Quoted then
        Exit;

    if CutAt = NoRedirect then
        RunLine := Interpret(Line)
    else
    begin
        Input := Line[CutAt] = '<';
        Args := Trim(Copy(Line, CutAt + 1, LineLimit));
        Line := Trim(Copy(Line, 1, CutAt - 1));
        AppendMode := not Input and (Args <> '') and (Args[1] = '>');

        if AppendMode then
            Delete(Args, 1, 1);

        if (Line = '') or (Args = '') then
            Exit;

        for I := 1 to Length(Args) do
            if Args[I] in ['<', '>', '|', '&', '*', '?'] then
                Exit;

        Name := WordOf(Args);

        if (Name = '') or (Args <> '') then
            Exit;

        RunLine := WithFile(Line, Name, Input, AppendMode);
    end;
end;

{ The PIB contains the program name followed by the original command tail.
  Reject an oversized tail instead of executing a truncated command. }
procedure RunStartupCommand;
var
    T: PTib;
    P: PPib;
    Tail: PChar;
    Args: String;
begin
    if DosGetInfoBlocks(T, P) <> no_Error then
        Exit;

    Tail := P^.Pib_pchCmd;

    if Tail = nil then
        Exit;

    Inc(Tail, StrLen(Tail) + 1);

    if StrLen(Tail) > LineLimit then
        Halt(error_Invalid_Parameter);

    Args := Trim(StrPas(Tail));

    if Args <> '' then
        Halt(SubCommand(Args));
end;

var
    Line: String;
    RC: ULong;

begin
    LoadEnvironment;
    RunStartupCommand;
    WinSetTitle(AppName);
    Display(Title + CRLF);
    Display('Type HELP for commands. Use EXIT to close the session.' + CRLF + CRLF);

    repeat
        ReadCommand(Line);

        if Done then
            Break;

        RC := RunLine(Line);

        if RC <> no_Error then
            Display('OS/2 error ' + Number(RC) + CRLF);
    until Done;
end.
