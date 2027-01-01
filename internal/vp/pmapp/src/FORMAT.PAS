(* Format: Format String Utility                    *)
(* Version: Version 1.05                            *)
(* (c) 1995-97 by Christoph Bratschi                *)
(* E-Mail: cbratschi@datacomm.ch                    *)

unit Format;

interface

function FormatStr(DestStr, Format: PChar; var ArgList): LongInt;

implementation

uses
    OS2Def, PMAObj, Strings;

{String formater -> windows wvsprintf clone}

{Format parameter: [% + Left/Hex/Fill0/Width/Precision/Type]
   Left:     -         Arrange left
   Hex:      # or #0X  Hex uppercase
             #0x       Hex lowercase
   Fill0     0         Fill with 0
   Width     1..x      String width in chars
   Precision .1..x     Number of Digits
   Type      s         String (only Left/Width)
             d         Decimal/Number
  see FORMSTR.PAS in \EXAMPLES\PMTEST\}
function FormatStr(DestStr, Format: PChar; var ArgList): LongInt;
type
    ByteRec = record
        Byte1: Byte;
        Byte2: Byte;
        Byte3: Byte;
        Byte4: Byte;
    end;

const
    HexNr: array[0..15] of Char = '0123456789abcdef';
    Hex_None = 0;
    Hex_Lower = 1;
    Hex_Upper = 2;

var
    DestPos, FormatPos, ArgPos, x, y, FoundPos: LongInt;
    Found: Bool;
    aStr: PChar;
    Left: Bool;
    Hex: LongInt;
    Fill0: Bool;
    Width: LongInt;
    Digits: LongInt;
    Nr: Bool;
    Char10: array[0..10] of Char;

    procedure Abort;
    var
        x: LongInt;
    begin
        Found := False;

        for x := FoundPos to FormatPos do
        begin
            DestStr[DestPos] := Format[x];

            Inc(DestPos);
        end;
    end;

begin
    FormatStr := 0;

    if Format = nil then
        Exit;

    DestPos := 0;
    FormatPos := 0;
    ArgPos := 0;
    Found := False;

    while Format[FormatPos] <> #0 do
    begin
        if Format[FormatPos] = '%' then
        begin
            if Found then
            begin
                Found := False;
                DestStr[DestPos] := '%';

                Inc(DestPos);
            end
            else
            begin
                Found := True;
                Left := False;
                Hex := Hex_None;
                Fill0 := False;
                Width := 0;
                Digits := 0;
                FoundPos := FormatPos;
            end;
        end
        else
        begin
            if Found then
            begin
                if Format[FormatPos] = '-' then
                begin
                    Left := True;

                    Inc(FormatPos);

                    if Format[FormatPos] = #0 then
                        Break;
                end;

                if Format[FormatPos] = '#' then
                begin
                    Inc(FormatPos);

                    if Format[FormatPos] = '0' then
                    begin
                        Inc(FormatPos);

                        if Format[FormatPos] = 'x' then
                        begin
                            Hex := Hex_Lower;

                            Inc(FormatPos);
                        end
                        else if Format[FormatPos] = 'X' then
                        begin
                            Hex := Hex_Upper;

                            Inc(FormatPos);
                        end
                        else
                        begin
                            Hex := Hex_Upper;

                            Dec(FormatPos);
                        end;

                        if Format[FormatPos] = #0 then
                            Break;
                    end
                    else
                        Hex := Hex_Upper;
                end;

                if Format[FormatPos] = '0' then
                begin
                    Fill0 := True;

                    Inc(FormatPos);

                    if Format[FormatPos] = #0 then
                        Break;
                end;

                if Format[FormatPos] in ['0'..'9'] then
                begin
                    x := 0;

                    repeat
                        Char10[x] := Format[FormatPos + x];

                        Inc(x);
                    until (x = 10) or not (Format[FormatPos + x] in ['0'..'9']);

                    Inc(FormatPos, x - 1);

                    if (x = 10) and (Format[FormatPos + 1] in ['0'..'9']) then
                    begin
                        Inc(FormatPos, 2);
                        Abort;
                        Inc(FormatPos);

                        Continue;
                    end;

                    Char10[x] := #0;

                    Val(Char10, Width, x);

                    if x <> 0 then
                    begin
                        Inc(FormatPos);
                        Abort;
                        Inc(FormatPos);

                        Continue;
                    end;

                    Inc(FormatPos);

                    if Format[FormatPos] = #0 then
                        Break;
                end;

                if Format[FormatPos] = '.' then
                begin
                    Inc(FormatPos);

                    if Format[FormatPos] = #0 then
                        Break;

                    x := 0;

                    repeat
                        Char10[x] := Format[FormatPos + x];

                        Inc(x);
                    until (x = 10) or not (Format[FormatPos + x] in ['0'..'9']);

                    Inc(FormatPos, x - 1);

                    if (x = 10) and (Format[FormatPos + 1] in ['0'..'9']) then
                    begin
                        Inc(FormatPos, 2);
                        Abort;
                        Inc(FormatPos);

                        Continue;
                    end;

                    Char10[x] := #0;

                    Val(Char10, Digits, x);

                    if x <> 0 then
                    begin
                        Inc(FormatPos);
                        Abort;
                        Inc(FormatPos);

                        Continue;
                    end;

                    Inc(FormatPos);

                    if Format[FormatPos] = #0 then
                        Break;
                end;

                case UpCase(Format[FormatPos]) of
                    'S':
                        begin
                            Move(TByteArray(ArgList)[ArgPos], aStr, SizeOf(Pointer));

                            if aStr = nil then
                            begin
                                Inc(FormatPos);
                                Inc(ArgPos, SizeOf(Pointer));

                                Found := False;

                                Continue;
                            end;

                            x := StrLen(aStr);

                            if Left then
                            begin
                                if (x > Width) and (Width <> 0) then
                                begin
                                    StrLCopy(@DestStr[DestPos], aStr, Width);
                                    Inc(DestPos, Width);
                                end
                                else
                                begin
                                    StrCopy(@DestStr[DestPos], aStr);
                                    Inc(DestPos, x);

                                    if Width <> 0 then
                                    begin
                                        for y := 0 to Width - x - 1 do
                                            DestStr[DestPos + y] := ' ';

                                        Inc(DestPos, Width - x);
                                    end;
                                end;
                            end
                            else
                            begin
                                if (x > Width) and (Width <> 0) then
                                begin
                                    StrLCopy(@DestStr[DestPos], aStr, Width);
                                    Inc(DestPos, Width);
                                end
                                else
                                begin
                                    if Width <> 0 then
                                    begin
                                        for y := 0 to Width - x - 1 do
                                            DestStr[DestPos + y] := ' ';

                                        Inc(DestPos, Width - x);
                                    end;

                                    StrCopy(@DestStr[DestPos], aStr);
                                    Inc(DestPos, x);
                                end;
                            end;

                            Inc(ArgPos, SizeOf(Pointer));

                            Found := False;
                        end;

                    'D':
                        begin
                            Move(TByteArray(ArgList)[ArgPos], x, SizeOf(LongInt));

                            if Hex <> Hex_None then
                            begin
                                Char10[0] := HexNr[ByteRec(x).Byte4 shr 4];
                                Char10[1] := HexNr[ByteRec(x).Byte4 and $0F];
                                Char10[2] := HexNr[ByteRec(x).Byte3 shr 4];
                                Char10[3] := HexNr[ByteRec(x).Byte3 and $0F];
                                Char10[4] := HexNr[ByteRec(x).Byte2 shr 4];
                                Char10[5] := HexNr[ByteRec(x).Byte2 and $0F];
                                Char10[6] := HexNr[ByteRec(x).Byte1 shr 4];
                                Char10[7] := HexNr[ByteRec(x).Byte1 and $0F];
                                Char10[8] := #0;
                                y := 0;

                                while Char10[y] = '0' do
                                    Inc(y);

                                if Odd(y) then
                                    Dec(y);

                                for x := y to 8 do
                                    Char10[x - y] := Char10[x];

                                if Hex = Hex_Upper then
                                    StrUpper(Char10);
                            end
                            else
                                Str(x, Char10);

                            x := StrLen(Char10);

                            if Left then
                            begin
                                if Width > x then
                                begin
                                    if Digits >= Width then
                                    begin
                                        for y := 0 to Width - x - 1 do
                                            DestStr[DestPos + y] := '0';

                                        Inc(DestPos, Width - x);
                                        StrCopy(@DestStr[DestPos], Char10);
                                        Inc(DestPos, x);
                                    end
                                    else
                                    begin
                                        if Digits > x then
                                        begin
                                            for y := 0 to Digits - x - 1 do
                                                DestStr[DestPos + y] := '0';

                                            Inc(DestPos, Digits - x);
                                        end
                                        else
                                            Digits := x;

                                        StrCopy(@DestStr[DestPos], Char10);
                                        Inc(DestPos, x);

                                        if Fill0 then
                                            for y := 0 to Width - Digits - 1 do
                                                DestStr[DestPos + y] := '0'
                                        else
                                            for y := 0 to Width - Digits - 1 do
                                                DestStr[DestPos + y] := ' ';

                                        Inc(DestPos, Width - Digits);
                                    end;
                                end
                                else
                                begin
                                    if (Width = 0) and (Digits > x) then
                                    begin
                                        for y := 0 to Digits - x - 1 do
                                            DestStr[DestPos + y] := '0';

                                        Inc(DestPos, Digits - x);
                                    end;

                                    StrCopy(@DestStr[DestPos], Char10);
                                    Inc(DestPos, x);
                                end;
                            end
                            else
                            begin
                                if Width > x then
                                begin
                                    if Digits >= Width then
                                    begin
                                        for y := 0 to Width - x - 1 do
                                            DestStr[DestPos + y] := '0';

                                        Inc(DestPos, Width - x);
                                        StrCopy(@DestStr[DestPos], Char10);
                                        Inc(DestPos, x);
                                    end
                                    else
                                    begin
                                        Digits := x;

                                        if Fill0 then
                                            for y := 0 to Width - Digits - 1 do
                                                DestStr[DestPos + y] := '0'
                                        else
                                            for y := 0 to Width - Digits - 1 do
                                                DestStr[DestPos + y] := ' ';

                                        Inc(DestPos, Width - Digits);

                                        if Digits > x then
                                        begin
                                            for y := 0 to Digits - x - 1 do
                                                DestStr[DestPos + y] := '0';

                                            Inc(DestPos, Digits - x);
                                        end;

                                        StrCopy(@DestStr[DestPos], Char10);
                                        Inc(DestPos, x);
                                    end;
                                end
                                else
                                begin
                                    if (Width = 0) and (Digits > x) then
                                    begin
                                        for y := 0 to Digits - x - 1 do
                                            DestStr[DestPos + y] := '0';

                                        Inc(DestPos, Digits - x);
                                    end;

                                    StrCopy(@DestStr[DestPos], Char10);
                                    Inc(DestPos, x);
                                end;
                            end;

                            Inc(ArgPos, SizeOf(LongInt));

                            Found := False;
                        end;

                    else
                        Abort;
                end;
            end
            else
            begin
                DestStr[DestPos] := Format[FormatPos];

                Inc(DestPos);
            end;
        end;

        Inc(FormatPos);
    end;

    if Found then
        Abort;

    DestStr[DestPos] := #0;
    FormatStr := StrLen(DestStr);
end;

end.
