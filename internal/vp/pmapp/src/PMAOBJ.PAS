(* PMObj: Basic objects                            *)
(* + PChar support                                 *)
(* + Extended methods and exception handling       *)
(* Version: Version 3.00                           *)
(* (c) 1995-2001 by Christoph Bratschi             *)
(* E-Mail: Christoph@bratschi.net                  *)
unit PMAObj;

{$X+,I-,S-,B-,CDecl-}

interface

uses Use32,OS2Def;

const

{ TStream access modes }

 stCreate    = $3C00;           { Create new file }
 stOpenRead  = $3D00;           { Read access only }
 stOpenWrite = $3D01;           { Write access only }
 stOpen      = $3D02;           { Read and write access }

{ Stream registration error options }

 seContinue = 0;
 seStop     = 1;

{ Collection error options }
 ceContinue = 0;
 ceStop     = 1;

{ TStream error codes }

 stOk         =  0;              { No error }
 stError      = -1;              { Access error }
 stInitError  = -2;              { Cannot initialize stream }
 stReadError  = -3;              { Read beyond end of stream }
 stWriteError = -4;              { Cannot expand stream }
 stGetError   = -5;              { Get of unregistered object type }
 stPutError   = -6;              { Put of unregistered object type }

{ Maximum TCollection size }

 MaxCollectionSize = 512*1024*1024 div SizeOf(Pointer);

{ TCollection error codes }

 coIndexError = -1;              { Index out of range }
 coOverflow   = -2;              { Overflow }

{ VMT header size }

 vmtHeaderSize = 12;

type

{ Type conversion records }

 WordRec = record
  Lo,Hi : Byte;
 end;

 LongRec = record
  Lo,Hi : SmallWord;
 end;

 PtrRec = record
  Ofs : LongInt;
 end;

{ String pointers }

 PString = ^String;

{ Character set type }

 PCharSet = ^TCharSet;
 TCharSet = set of Char;

{ General arrays }

 PByteArray = ^TByteArray;
 TByteArray = array[0..512*1024*1024] of Byte;

 PWordArray = ^TWordArray;
 TWordArray = array[0..512*1024*1024 div 2] of SmallWord;

 PLongArray = ^TLongArray;
 TLongArray = array[0..512*1024*1024 div 4] of LongInt;

 PPtrArray = ^TPtrArray;
 TPtrArray = array[0..512*1024*1024 div 4] of Pointer;

{ TObject base object }

 PObject = ^TObject;
 TObject = object
  Constructor Init;
  Procedure Free;
  Destructor Done; virtual;
 end;

{ TStreamRec }

 PStreamRec = ^TStreamRec;
 TStreamRec = record
  ObjType : LongInt;
  VmtLink : LongInt;
  Load : Pointer;
  Store : Pointer;
  Next : PStreamRec;
 end;

{ TStream }

 PStream = ^TStream;
 TStream = Object(TObject)
  Status : LongInt;
  ErrorInfo : LongInt;
  Constructor Init;
  Procedure CopyFrom(var S : TStream;Count : LongInt);
  Procedure Error(Code,Info : LongInt); virtual;
  Procedure Flush; virtual;
  Function Get : PObject;
  Function GetPos : LongInt; virtual;
  Function GetSize : LongInt; virtual;
  Procedure Put(P : PObject);
  Procedure Read(var Buf;Count : LongInt); virtual;
  Function ReadStr : PString;
  Procedure Reset;
  Procedure Seek(Pos : LongInt); virtual;
  Function StrRead : PChar;
  Procedure StrWrite(P : PChar);
  Procedure Truncate; virtual;
  Procedure Write(var Buf;Count : LongInt); virtual;
  Procedure WriteStr(P : PString);
  Function GetStatus : LongInt;
  Function SetStatus(aStatus : LongInt) : LongInt;
  Function GetErrorInfo : LongInt;
  Function SetErrorInfo(anErrorInfo : LongInt) : LongInt;
 end;

{ DOS file name string }

 FNameStr = PChar;

{ TDosStream }

 PDosStream = ^TDosStream;
 TDosStream = Object(TStream)
  Handle : LongInt;
  Constructor Init(FileName : FNameStr;Mode : LongInt);
  Destructor Done; virtual;
  Function GetPos : LongInt; virtual;
  Function GetSize : LongInt; virtual;
  Procedure Read(var Buf;Count : LongInt); virtual;
  Procedure Seek(Pos : LongInt); virtual;
  Procedure Truncate; virtual;
  Procedure Write(var Buf;Count : LongInt); virtual;
  Function GetHandle : LongInt;
 end;

{ TBufStream }

 PBufStream = ^TBufStream;
 TBufStream = Object(TDosStream)
  Buffer : Pointer;
  BufSize : LongInt;
  BufPtr : LongInt;
  BufEnd : LongInt;
  Constructor Init(FileName : FNameStr;Mode,Size : LongInt);
  Destructor Done; virtual;
  Procedure Flush; virtual;
  Function GetPos : LongInt; virtual;
  Function GetSize : LongInt; virtual;
  Procedure Read(var Buf;Count : LongInt); virtual;
  Procedure Seek(Pos : LongInt); virtual;
  Procedure Truncate; virtual;
  Procedure Write(var Buf;Count : LongInt); virtual;
 end;

{ TMemoryStream }

 PMemoryStream = ^TMemoryStream;
 TMemoryStream = Object(TStream)
  BlockCount : LongInt;
  BlockList : PPtrArray;
  CurBlock : LongInt;
  BlockSize : LongInt;
  Size : LongInt;
  Position : LongInt;
  Constructor Init(aLimit : LongInt;aBlockSize : LongInt);
  Destructor Done; virtual;
  Function GetPos : LongInt; virtual;
  Function GetSize : LongInt; virtual;
  Procedure Read(var Buf;Count : LongInt); virtual;
  Procedure Seek(Pos : LongInt); virtual;
  Procedure Truncate; virtual;
  Procedure Write(var Buf;Count : LongInt); virtual;
 private
  Function ChangeListSize(aLimit : LongInt) : Bool;
 end;

{ TCollection types }

 PItemList = ^TItemList;
 TItemList = array[0..MaxCollectionSize - 1] of Pointer;

{ TCollection object }

 PCollection = ^TCollection;
 TCollection = Object(TObject)
  Items : PItemList;
  Count : LongInt;
  Limit : LongInt;
  Delta : LongInt;
  Constructor Init(aLimit,aDelta : LongInt);
  Constructor Load(var S: TStream);
  Destructor Done; virtual;
  Function At(Index : LongInt) : Pointer;
  Procedure AtDelete(Index : LongInt);
  Procedure AtFree(Index : LongInt);
  Procedure AtInsert(Index : LongInt;Item : Pointer);
  Procedure AtPut(Index : LongInt;Item : Pointer);
  Procedure Delete(Item : Pointer);
  Procedure DeleteAll;
  Procedure Error(Code,Info : LongInt); virtual;
  Function FirstThat(Test : Pointer): Pointer;
  Procedure ForEach(Action : Pointer);
  Procedure Free(Item : Pointer);
  Procedure FreeAll;
  Procedure FreeItem(Item : Pointer); virtual;
  Function GetItem(var S : TStream) : Pointer; virtual;
  Function IndexOf(Item : Pointer) : LongInt; virtual;
  Procedure Insert(Item : Pointer); virtual;
  Function LastThat(Test : Pointer) : Pointer;
  Procedure Pack;
  Procedure PutItem(var S : TStream;Item : Pointer); virtual;
  Procedure SetLimit(aLimit : LongInt); virtual;
  Procedure Store(var S : TStream);
  Function GetCount : LongInt;
  Procedure SetCount(aCount : LongInt);
  Function GetDelta : LongInt;
  Function SetDelta(aDelta : LongInt) : LongInt;
  Function GetLimit : LongInt;
  Function GetItems : PItemList;
  Procedure SetItems(anItems : PItemList);
  Function GetItemList(var aItems : PItemList) : LongInt;
 end;

{ TSortedCollection object }

 PSortedCollection = ^TSortedCollection;
 TSortedCollection = Object(TCollection)
  Duplicates : Bool;
  Sort : Bool;
  Constructor Init(aLimit,aDelta : LongInt);
  Constructor Load(var S : TStream);
  Function Compare(Key1,Key2 : Pointer) : LongInt; virtual;
  Function IndexOf(Item : Pointer): LongInt; virtual;
  Procedure Insert(Item : Pointer); virtual;
  Function KeyOf(Item : Pointer) : Pointer; virtual;
  Function Search(Key : Pointer;var Index : LongInt) : Bool; virtual;
  Procedure Store(var S : TStream);
  Procedure EnableDuplicates;
  Procedure DisableDuplicates;
  Function GetDuplicates : Bool;
  Function SetDuplicates(aDuplicates : Bool) : Bool;
  Procedure EnableSort;
  Procedure DisableSort;
  Function GetSort : Bool;
  Function SetSort(aSort : Bool) : Bool;
 end;

{ TStringCollection object }

 PStringCollection = ^TStringCollection;
 TStringCollection = Object(TSortedCollection)
  Function Compare(Key1,Key2 : Pointer) : LongInt; virtual;
  Procedure FreeItem(Item : Pointer); virtual;
  Function GetItem(var S : TStream) : Pointer; virtual;
  Procedure PutItem(var S : TStream;Item : Pointer); virtual;
 end;

{ TStrCollection object }

 PStrCollection = ^TStrCollection;
 TStrCollection = Object(TSortedCollection)
  Function Compare(Key1,Key2 : Pointer) : LongInt; virtual;
  Procedure FreeItem(Item : Pointer); virtual;
  Function GetItem(var S : TStream) : Pointer; virtual;
  Procedure PutItem(var S : TStream;Item : Pointer); virtual;
 end;

{ Dynamic string handling routines }

Function NewStr(const S : String) : PString;
Procedure DisposeStr(P : PString);

{ Stream routines }

Function RegisterType(var S: TStreamRec) : Bool;

{ Abstract notification procedure }

Procedure Abstract;

{ Objects registration procedure }

Procedure RegisterObjects;

{ Analog to DOS int 21h I/O functions }

Procedure DosFn;

const

{ Stream error procedure }

 StreamRegisterError : Pointer = nil;
 StreamError : Pointer = nil;
 CollError : Pointer = nil;

{ Callback functions }

type
 TStreamRegisterErrorProc = Function(S : TStreamRec) : LongInt;
 TStreamErrorProc = Procedure(var S: TStream);
 TCollectionErrorProc = Function(Coll : PCollection;Code,Info : LongInt) : LongInt;

{ Stream registration records }

const
 RCollection: TStreamRec = (
  ObjType: 50;
  VmtLink: Ofs(TypeOf(TCollection)^);
  Load: @TCollection.Load;
  Store: @TCollection.Store);

const
 RStringCollection: TStreamRec = (
  ObjType: 51;
  VmtLink: Ofs(TypeOf(TStringCollection)^);
  Load: @TStringCollection.Load;
  Store: @TStringCollection.Store);

const
 RStrCollection: TStreamRec = (
  ObjType: 69;
  VmtLink: Ofs(TypeOf(TStrCollection)^);
  Load: @TStrCollection.Load;
  Store: @TStrCollection.Store);

implementation

uses
 Strings,OS2Base;

Procedure Abstract;
 begin
  RunError(211);
end;

{ TObject }

Constructor TObject.Init;
 begin
end;

{ Shorthand procedure for a done/dispose }

Procedure TObject.Free;
 begin
  Dispose(PObject(@Self),Done);
end;

Destructor TObject.Done;
 begin
end;

{ TStream type registration routines }

const
 StreamTypes : PStreamRec = nil;

Procedure RegisterError;
 begin
  RunError(212);
end;

Function RegisterType(var S : TStreamRec) : Bool;
 var
  P : PStreamRec;
 begin
  P := StreamTypes;
  while (P <> nil) and (P^.ObjType <> S.ObjType) do P := P^.Next;
  if (P <> nil) or (S.ObjType = 0) then
  begin
   RegisterType := false;
   if StreamRegisterError <> nil then
   begin
    if TStreamRegisterErrorProc(StreamRegisterError)(S) = seStop then RegisterError;
   end else RegisterError;
  end else
  begin
   RegisterType := True;
   S.Next := StreamTypes;
   StreamTypes := @S;
  end;
end;

{ TStream support routines }

const
 TStream_Error = vmtHeaderSize + $04;
 TStream_Flush = vmtHeaderSize + $08;
 TStream_Read  = vmtHeaderSize + $14;
 TStream_Write = vmtHeaderSize + $20;

{ Stream error handler                                  }
{ In    eax   = Error info                              }
{       dl    = Error code                              }
{       ecx   = Stream object pointer                   }
{ Uses  eax,edx                                         }

Procedure DoStreamError; assembler; {$USES ecx} {$FRAME-}
 asm
                movsx   edx,dl
                push    edx             { [1]:Integer = Code    }
                push    eax             { [2]:Integer = Info    }
                push    ecx             { [3]:Pointer = Self    }
                mov     eax,[ecx]
                Call    DWord Ptr [eax].TStream_Error
end;

{ TStream }

Constructor TStream.Init;
 begin
  TObject.Init;
  Status := 0;
  ErrorInfo := 0;
end;

Procedure TStream.CopyFrom(var S : TStream;Count : LongInt);
 var
  N : LongInt;
  Buffer : array[0..1023]of Byte;
 begin
  while Count > 0 do
  begin
   if Count > SizeOf(Buffer) then N := SizeOf(Buffer) else N := Count;
   S.Read(Buffer,N);
   Write(Buffer,N);
   Dec(Count,N);
  end;
end;

Procedure TStream.Error(Code,Info : LongInt);
 begin
  Status := Code;
  ErrorInfo := Info;
  if StreamError <> nil then TStreamErrorProc(StreamError)(Self);
end;

Procedure TStream.Flush;
 begin
end;

Function TStream.Get : PObject; assembler; {$USES None} {$FRAME+}
 asm
                push    eax
                mov     eax,esp
                push    eax                     { [1]:Pointer = Buf   }
                push    4                       { [2]:DWord   = Count }
                mov     eax,Self
                push    eax                     { [3]:Pointer = Self  }
                mov     eax,[eax]
                Call    DWord Ptr [eax].TStream_Read
                pop     eax
                test    eax,eax                 { Return nil }
                jz      @@4
                mov     edx,StreamTypes
                jmp     @@2
              @@1:
                cmp     eax,[edx].TStreamRec.ObjType
                je      @@3
                mov     edx,[edx].TStreamRec.Next
              @@2:
                test    edx,edx
                jnz     @@1
                mov     ecx,Self
                mov     dl,stGetError
                Call    DoStreamError
                xor     eax,eax                 { Return nil }
                jmp     @@4
              @@3:
                push    Self                    { [1]:Pointer = TStream }
                push    [edx].TStreamRec.VmtLink{ [2]:DWord   = VMT     }
                push    0                       { [3]:Pointer = Self = nil: allocate in dynamic memory }
                Call    [edx].TStreamRec.Load
              @@4:                              { Return Self or nil }
end;

Function TStream.GetPos : LongInt;
 begin
  Abstract;
end;

Function TStream.GetSize : LongInt;
 begin
  Abstract;
end;

Procedure TStream.Put(P : PObject); assembler; {$USES None} {$FRAME+}
 asm
                mov     ecx,P
                jecxz   @@4
                mov     eax,[ecx]               { VMT pointer }
                mov     edx,StreamTypes
                jmp     @@2
              @@1:
                cmp     eax,[edx].TStreamRec.VmtLink
                je      @@3
                mov     edx,[edx].TStreamRec.Next
              @@2:
                test    edx,edx
                jne     @@1
                mov     ecx,Self
                mov     dl,stPutError
                Call    DoStreamError
                jmp     @@5
              @@3:
                mov     ecx,[edx].TStreamRec.ObjType
              @@4:
                push    edx
                push    ecx                     { Write object type  }
                mov     eax,esp
                push    eax                     { [1]:Pointer = Buf  }
                push    4                       { [2]:DWord   = Size }
                mov     eax,Self                { [3]:Pointer = Self }
                push    eax
                mov     eax,[eax]
                Call    DWord Ptr [eax].TStream_Write
                pop     ecx
                pop     edx
                jecxz   @@5
                push    Self                    { [1]:Pointer = TStream }
                push    P                       { [2]:Pointer = Self    }
                Call    [edx].TStreamRec.Store
              @@5:
end;

Procedure TStream.Read(var Buf;Count : LongInt);
 begin
  Abstract;
end;

Function TStream.ReadStr : PString;
 var
  L : Byte;
  P : PString;
 begin
  Read(L,1);
  if L > 0 then
  begin
   GetMem(P,L+1);
   P^[0] := Char(L);
   Read(P^[1],L);
   ReadStr := P;
  end else ReadStr := nil;
end;

Procedure TStream.Reset;
 begin
  Status := 0;
  ErrorInfo := 0;
end;

Procedure TStream.Seek(Pos : LongInt);
 begin
  Abstract;
end;

Function TStream.StrRead : PChar;
 var
  L : LongInt;
  P : PChar;
 begin
  Read(L,SizeOf(L));
  if L = 0 then StrRead := nil else
  begin
   GetMem(P,L+1);
   Read(P[0],L);
   P[L] := #0;
   StrRead := P;
  end;
end;

Procedure TStream.StrWrite(P : PChar);
 var
  L : LongInt;
 begin
  if P = nil then L := 0 else L := StrLen(P);
  Write(L,SizeOf(L));
  if P <> nil then Write(P[0],L);
end;

Procedure TStream.Truncate;
 begin
  Abstract;
end;

Procedure TStream.Write(var Buf;Count : LongInt);
 begin
  Abstract;
end;

Procedure TStream.WriteStr(P : PString);
 const
  Empty: String[1] = '';
 begin
  if P <> nil then Write(P^,Length(P^)+1) else Write(Empty,1);
end;

Function TStream.GetStatus : LongInt;
 begin
  GetStatus := Status;
end;

Function TStream.SetStatus(aStatus : LongInt) : LongInt;
 begin
  SetStatus := Status;
  Status := aStatus;
end;

Function TStream.GetErrorInfo : LongInt;
 begin
  GetErrorInfo := ErrorInfo;
end;

Function TStream.SetErrorInfo(anErrorInfo : LongInt) : LongInt;
 begin
  SetErrorInfo := ErrorInfo;
  ErrorInfo := anErrorInfo;
end;

{ TDosStream }

{$USES ebx,esi,edi} {$FRAME+}

Constructor TDosStream.Init(FileName : FNameStr;Mode : LongInt); assembler;
 asm
                push    0                       { [1]:DWord = VMT       }
                push    Self                    { [2]:Pointer = Self    }
                Call    TStream.Init            { Inherited Init;       }
                mov     edx,FileName
                xor     ecx,ecx                 { ecx = File attribute  }
                mov     eax,Mode                { ah=DosFn,al=Open mode }
                Call    DosFn
                jnc     @@2                     { eax = File Handle     }
                mov     ecx,Self
                mov     dl,stInitError
                Call    DoStreamError
                or      eax,-1
              @@2:
                mov     ecx,Self
                mov     [ecx].TDosStream.Handle,eax
end;

Destructor TDosStream.Done; assembler; {$USES ebx} {$FRAME+}
 asm
                mov     eax,Self
                mov     ebx,[eax].TDosStream.Handle
                cmp     ebx,-1
                je      @@1
                mov     ah,3Eh                  { Close file            }
                Call    DosFn
              @@1:
                push    0                       { [1]:DWord = VMT       }
                push    Self                    { [2]:Pointer = Self    }
                Call    TStream.Done            { Inherited Done;       }
end;

Function TDosStream.GetPos : LongInt; assembler; {$USES ebx} {$FRAME-}
 asm
                mov     eax,Self
                cmp     [eax].TDosStream.Status,stOk
                jne     @@1
                xor     ecx,ecx                 { ecx = Distance        }
                mov     ebx,[eax].TDosStream.Handle { ebx = File Handle }
                mov     ax,4201h                { Get current position  }
                Call    DosFn
                jnc     @@2
                mov     ecx,Self
                mov     dl,stError
                Call    DoStreamError           { eax = Current FilePtr }
              @@1:
                or      eax,-1
              @@2:
end;

Function TDosStream.GetSize : LongInt; assembler; {$USES ebx} {$FRAME-}
 asm
                mov     eax,Self
                cmp     [eax].TDosStream.Status,stOk
                jne     @@1
                xor     ecx,ecx                 { ecx = Distance        }
                mov     ebx,[eax].TDosStream.Handle
                mov     ax,4201h                { ebx = Handle          }
                Call    DosFn
                push    eax                     { Save current position }
                xor     ecx,ecx
                mov     ax,4202h                { Move to the EOF       }
                Call    DosFn
                pop     ecx
                push    eax
                mov     ax,4200h                { Restore old position  }
                Call    DosFn
                pop     eax
                jnc     @@2
                mov     ecx,Self
                mov     dl,stError
                Call    DoStreamError
              @@1:
                or      eax,-1
              @@2:
end;

Procedure TDosStream.Read(var Buf;Count : LongInt); assembler; {$USES ebx,edi} {$FRAME-}
 asm
                mov     edi,Self
                cmp     [edi].TDosStream.Status,stOk
                jne     @@2
                mov     edx,Buf                 { edx = Buffer@         }
                mov     ecx,Count               { ecx = Count           }
                mov     ebx,[edi].TDosStream.Handle { ebx = File Handle }
                mov     ah,3Fh                  { Read file             }
                Call    DosFn
                mov     dl,stError
                jc      @@1
                cmp     eax,ecx
                je      @@3
                xor     eax,eax
                mov     dl,stReadError
              @@1:
                mov     ecx,edi
                Call    DoStreamError
              @@2:
                mov     edi,Buf
                mov     ecx,Count
                xor     al,al
                cld
                rep     stosb
              @@3:
end;

Procedure TDosStream.Seek(Pos : LongInt); assembler; {$USES ebx} {$FRAME-}
 asm
                mov     eax,Self
                cmp     [eax].TDosStream.Status,stOk
                jne     @@2
                mov     ecx,Pos
                test    ecx,ecx
                jns     @@1
                xor     ecx,ecx
              @@1:
                mov     ebx,[eax].TDosStream.Handle
                mov     ax,4200h
                Call    DosFn
                jnc     @@2
                mov     ecx,Self
                mov     dl,stError
                Call    DoStreamError
              @@2:
end;

Procedure TDosStream.Truncate; assembler; {$USES ebx} {$FRAME-}
 asm
                mov     eax,Self
                cmp     [eax].TDosStream.Status,stOk
                jne     @@1
                xor     ecx,ecx                 { ecx=0: Truncate file  }
                mov     ebx,[eax].TDosStream.Handle
                mov     ah,40h                  { Write file            }
                Call    DosFn
                jnc     @@1
                mov     ecx,Self
                mov     dl,stError
                Call    DoStreamError
              @@1:
end;

Procedure TDosStream.Write(var Buf;Count : LongInt); assembler; {$USES ebx} {$FRAME-}
 asm
                mov     eax,Self
                cmp     [eax].TDosStream.Status,stOk
                jne     @@2
                mov     edx,Buf
                mov     ecx,Count
                mov     ebx,[eax].TDosStream.Handle
                mov     ah,40h
                Call    DosFn
                mov     dl,stError
                jc      @@1
                cmp     eax,ecx
                je      @@2
                xor     eax,eax
                mov     dl,stWriteError
              @@1:
                mov     ecx,Self
                Call    DoStreamError
              @@2:
end;

Function TDosStream.GetHandle : LongInt;
 begin
  GetHandle := Handle;
end;

{ TBufStream }

{ Flush TBufStream buffer                               }
{ In    AL    = Flush mode (0=Read, 1=Write, 2=Both)    }
{       edi   = TBufStream pointer                      }
{ Out   ZF    = Status test                             }

Procedure FlushBuffer; assembler; {$USES ebx} {$FRAME-}
 asm
                mov     ecx,[edi].TBufStream.BufPtr
                sub     ecx,[edi].TBufStream.BufEnd
                je      @@3
                mov     ebx,[edi].TDosStream.Handle
                ja      @@1
                cmp     al,1
                je      @@4
                mov     ax,4201h                { Seek from current position }
                Call    DosFn
                jmp     @@3
              @@1:
                cmp     al,0
                je      @@4
                mov     edx,[edi].TBufStream.Buffer
                mov     ah,40h
                Call    DosFn
                mov     dl,stError
                jc      @@2
                cmp     eax,ecx
                je      @@3
                xor     eax,eax
                mov     dl,stWriteError
              @@2:
                mov     ecx,edi
                Call    DoStreamError
              @@3:
                xor     eax,eax
                mov     [edi].TBufStream.BufPtr,eax
                mov     [edi].TBufStream.BufEnd,eax
                cmp     [edi].TStream.Status,stOk
              @@4:
end;

Constructor TBufStream.Init(FileName : FNameStr;Mode,Size : LongInt);
 begin
  TDosStream.Init(FileName,Mode);
  BufSize := Size;
  if Size = 0 then Error(stInitError,0)
  else GetMem(Buffer,Size);
  BufPtr := 0;
  BufEnd := 0;
end;

Destructor TBufStream.Done;
 begin
  TBufStream.Flush;
  TDosStream.Done;
  FreeMem(Buffer,BufSize);
end;

Procedure TBufStream.Flush; assembler;  {$USES edi} {$FRAME-}
 asm
                mov     edi,Self
                cmp     [edi].TBufStream.Status,stOk
                jne     @@1
                mov     al,2                    { Read/Write mode }
                Call    FlushBuffer
              @@1:
end;

Function TBufStream.GetPos: LongInt; assembler; {$USES edi} {$FRAME-}
 asm
                mov     edi,Self
                push    edi
                Call    TDosStream.GetPos
                test    eax,eax
                js      @@1
                sub     eax,[edi].TBufStream.BufEnd
                add     eax,[edi].TBufStream.BufPtr
              @@1:
end;

Function TBufStream.GetSize : LongInt; assembler; {$USES None} {$FRAME-}
 asm
                mov     eax,Self
                push    eax
                push    eax
                Call    TBufStream.Flush
                Call    TDosStream.GetSize
end;

Procedure TBufStream.Read(var Buf;Count : LongInt); assembler; {$USES ebx,esi,edi} {$FRAME-}
 asm
                mov     edi,Self
                cmp     [edi].TBufStream.Status,stOk
                jne     @@6
                mov     al,1                    { Write mode }
                Call    FlushBuffer
                jne     @@6
                xor     ebx,ebx
              @@1:
                mov     ecx,Count
                sub     ecx,ebx
                je      @@7
                mov     edi,Self
                mov     eax,[edi].TBufStream.BufEnd
                sub     eax,[edi].TBufStream.BufPtr
                ja      @@2
                push    ecx
                push    ebx
                mov     edx,[edi].TBufStream.Buffer
                mov     ecx,[edi].TBufStream.BufSize
                mov     ebx,[edi].TBufStream.Handle
                mov     ah,3Fh
                Call    DosFn
                pop     ebx
                pop     ecx
                mov     dl,stError
                jc      @@5
                and     [edi].TBufStream.BufPtr,0
                mov     [edi].TBufStream.BufEnd,eax
                test    eax,eax
                je      @@4
              @@2:
                cmp     ecx,eax
                jb      @@3
                mov     ecx,eax
              @@3:
                mov     esi,[edi].TBufStream.Buffer
                add     esi,[edi].TBufStream.BufPtr
                add     [edi].TBufStream.BufPtr,ecx
                mov     edi,Buf
                add     edi,ebx
                add     ebx,ecx
                cld
                rep     movsb
                jmp     @@1
              @@4:
                mov     dl,stReadError
              @@5:
                mov     ecx,edi
                Call    DoStreamError
              @@6:
                mov     edi,Buf
                mov     ecx,Count
                xor     al,al
                cld
                rep     stosb
              @@7:
end;

Procedure TBufStream.Seek(Pos : LongInt); assembler; {$USES edi} {$FRAME-}
 asm
                mov     edi,Self
                push    edi
                Call    TDosStream.GetPos
                test    eax,eax
                js      @@2
                sub     eax,Pos
                jne     @@1
                test    eax,eax
                je      @@1
                mov     edx,[edi].TBufStream.BufEnd
                sub     edx,eax
                jb      @@1
                mov     [edi].TBufStream.BufPtr,edx
                jmp     @@2
              @@1:
                push    edi
                Call    TBufStream.Flush
                push    Pos
                push    edi
                Call    TDosStream.Seek
              @@2:
end;

Procedure TBufStream.Truncate;
 begin
  TBufStream.Flush;
  TDosStream.Truncate;
end;

Procedure TBufStream.Write(var Buf;Count : LongInt); assembler; {$USES esi,edi} {$FRAME-}
 asm
                mov     edi,Self
                cmp     [edi].TBufStream.Status,stOk
                jne     @@4
                mov     al,0                    { Read mode }
                Call    FlushBuffer
                jne     @@4
                xor     edx,edx
              @@1:
                mov     ecx,Count
                sub     ecx,edx
                je      @@4
                mov     edi,Self
                mov     eax,[edi].TBufStream.BufSize
                sub     eax,[edi].TBufStream.BufPtr
                ja      @@2
                push    ecx
                push    edx
                mov     al,1                    { Write mode }
                Call    FlushBuffer
                pop     edx
                pop     ecx
                jne     @@4
                mov     eax,[edi].TBufStream.BufSize
              @@2:
                cmp     ecx,eax
                jb      @@3
                mov     ecx,eax
              @@3:
                mov     eax,[edi].TBufStream.BufPtr
                add     [edi].TBufStream.BufPtr,ecx
                mov     edi,[edi].TBufStream.Buffer
                add     edi,eax
                mov     esi,Buf
                add     esi,edx
                add     edx,ecx
                cld
                rep     movsb
                jmp     @@1
              @@4:
end;

{ TMemoryStream }

const
 MaxBlockArraySize = 512*1024*1024 div 4;
 DefaultBlockSize = 8*1024;

{ Selects TMemoryStream memory block                            }
{ In    edi   = TMemoryStream pointer                           }
{ Out   ecx   = Distance between position and end of block      }
{       esi   = Position within the selected block              }

Procedure MemSelectBlock; assembler; {$USES None} {$FRAME-}
 asm
                mov     eax,[edi].TMemoryStream.Position
                xor     edx,edx
                mov     ecx,[edi].TMemoryStream.BlockSize
                div     ecx
                sub     ecx,edx
                mov     esi,edx
                shl     eax,2
                mov     [edi].TMemoryStream.CurBlock,eax
end;

const
 MemStreamSize = (SizeOf(TMemoryStream)-SizeOf(TStream)) div 2;

Constructor TMemoryStream.Init(aLimit : LongInt;aBlockSize : LongInt); assembler; {$USES edi} {$FRAME+}
 asm
                push    0
                push    Self
                Call    TStream.Init
                mov     edi,Self
                cmp     aBlockSize,0
                jnz     @@1
                mov     aBlockSize,DefaultBlockSize
              @@1:
                mov     ecx,aBlockSize
                mov     eax,aLimit
                xor     edx,edx
                div     ecx
                neg     edx
                adc     eax,0
                mov     [edi].TMemoryStream.BlockSize,ecx
                push    eax                     { [1]:DWord = ALimit    }
                push    edi                     { [2]:Pointer = Self    }
                Call    ChangeListSize
                test    al,al
                jnz     @@2
                mov     dl,stInitError
                mov     ecx,edi
                Call    DoStreamError
                and     aLimit,0
              @@2:
                mov     eax,aLimit
                mov     [edi].TMemoryStream.Size,eax
end;

Destructor TMemoryStream.Done;
 begin
  ChangeListSize(0);
  inherited Done;
end;

Function TMemoryStream.ChangeListSize(aLimit : LongInt) : Bool;
 var
  aItems : PPtrArray;
  Dif,Term : LongInt;
  NewBlock : Pointer;
 begin
  ChangeListSize := false;
  if aLimit > MaxBlockArraySize then aLimit := MaxBlockArraySize;
  if aLimit <> BlockCount then
  begin
   if aLimit = 0 then aItems := nil else
   begin
    GetMem(aItems,aLimit*SizeOf(Pointer));
    if aItems = nil then Exit;
    FillChar(aItems^,aLimit*SizeOf(Pointer),0);
    if (BlockCount <> 0) and (BlockList <> nil) then
    if BlockCount > aLimit then Move(BlockList^,aItems^,aLimit*SizeOf(Pointer))
    else Move(BlockList^,aItems^,BlockCount*SizeOf(Pointer));
   end;
   if aLimit < BlockCount then
   begin
    Dif  := aLimit;
    Term := BlockCount - 1;
    while Dif <= Term do
    begin
     if BlockList^[Dif] <> nil then
     FreeMem(BlockList^[Dif],BlockSize);
     Inc(Dif);
    end;
   end else
   begin
    Dif := BlockCount;
    Term := aLimit - 1;
    while Dif <= Term do
    begin
     GetMem(NewBlock,BlockSize);
     if NewBlock = nil then Break else AItems^[Dif] := NewBlock;
     Inc(Dif);
    end;
    if Dif = aLimit then ChangeListSize := True;
   end;
   if BlockCount <> 0 then FreeMem(BlockList,BlockCount*SizeOf(Pointer));
   BlockList := aItems;
   BlockCount := aLimit;
  end else ChangeListSize := True;
end;

Function TMemoryStream.GetPos : LongInt;
 begin
  if Status = stOk then GetPos := Position else GetPos := -1;
end;

Function TMemoryStream.GetSize : LongInt;
 begin
  if Status = stOk then GetSize := Size else GetSize := -1;
end;

Procedure TMemoryStream.Read(var Buf;Count : LongInt); assembler; {$USES ebx,esi,edi} {$FRAME+}
 asm
                mov     edi,Self
                cmp     [edi].TMemoryStream.Status,stOk
                jne     @@3
                xor     ebx,ebx
                mov     eax,[edi].TMemoryStream.Position
                add     eax,Count
                cmp     eax,[edi].TMemoryStream.Size
                jbe     @@7
                xor     eax,eax
                mov     ecx,edi
                mov     dl,stReadError
                Call    DoStreamError
              @@3:
                mov     edi,Buf
                mov     ecx,Count
                xor     al,al
                cld
                rep     stosb
                jmp     @@8
              @@5:
                Call    MemSelectBlock
                mov     eax,Count
                sub     eax,ebx
                cmp     ecx,eax
                jb      @@6
                mov     ecx,eax
              @@6:
                add     [edi].TMemoryStream.Position,ecx
                push    edi
                mov     edx,[edi].TMemoryStream.CurBlock
                mov     eax,[edi].TMemoryStream.BlockList
                add     esi,[eax+edx]           { Block base pointer }
                mov     edi,Buf
                add     edi,ebx
                add     ebx,ecx
                mov     al,cl
                shr     ecx,2
                and     al,11b
                cld
                rep     movsd
                mov     cl,al
                rep     movsb
                pop     edi
              @@7:
                cmp     ebx,Count
                jb      @@5
              @@8:
end;

Procedure TMemoryStream.Seek(Pos : LongInt);
 begin
  if Status = stOk then
  if Pos > 0 then Position := Pos else Position := 0;
end;

Procedure TMemoryStream.Truncate; assembler; {$USES None} {$FRAME-}
 asm
                mov     ecx,Self
                cmp     [ecx].TMemoryStream.Status,stOk
                jne     @@2
                mov     eax,[ecx].TMemoryStream.Position
                xor     edx,edx
                div     [ecx].TMemoryStream.BlockSize
                neg     edx
                adc     eax,0
                push    eax                     { [1]:DWord = ALimit    }
                push    ecx                     { [2]:Pointer = Self    }
                Call    ChangeListSize
                mov     ecx,Self
                test    al,al
                jnz     @@1
                mov     dl,stError
                Call    DoStreamError
                jmp     @@2
              @@1:
                mov     eax,[ecx].TMemoryStream.Position
                mov     [ecx].TMemoryStream.Size,eax
              @@2:
end;

Procedure TMemoryStream.Write(var Buf;Count : LongInt); assembler; {$USES ebx,esi,edi} {$FRAME+}
 asm
                mov     edi,Self
                cmp     [edi].TMemoryStream.Status,stOk
                jne     @@7
                xor     ebx,ebx
                mov     eax,[edi].TMemoryStream.Position
                add     eax,Count
                xor     edx,edx
                div     [edi].TMemoryStream.BlockSize
                neg     edx
                adc     eax,0
                cmp     eax,[edi].TMemoryStream.BlockCount
                jbe     @@4
                push    eax                     { [1]:DWord = ALimit    }
                push    edi                     { [2]:Pointer = Self    }
                Call    ChangeListSize
                test    al,al
                jnz     @@4
              @@1:
                mov     ecx,edi
                mov     dl,stWriteError
                Call    DoStreamError
                jmp     @@7
              @@2:
                Call    MemSelectBlock
                mov     eax,Count
                sub     eax,ebx
                cmp     ecx,eax
                jb      @@3
                mov     ecx,eax
              @@3:
                add     [edi].TMemoryStream.Position,ecx
                push    edi
                mov     edx,[edi].TMemoryStream.CurBlock
                mov     eax,[edi].TMemoryStream.BlockList
                add     esi,[eax+edx]
                mov     edi,esi
                mov     esi,Buf
                add     esi,ebx
                add     ebx,ecx
                mov     al,cl
                shr     ecx,2
                and     al,11b
                cld
                rep     movsd
                mov     cl,al
                rep     movsb
                pop     edi
              @@4:
                cmp     ebx,Count
                jb      @@2
              @@5:
                mov     eax,[edi].TMemoryStream.Position
                cmp     eax,[edi].TMemoryStream.Size
                jbe     @@7
              @@6:
                mov     [edi].TMemoryStream.Size,eax
              @@7:
end;

{ TCollection }

const
 TCollection_Error    = vmtHeaderSize + $04;
 TCollection_SetLimit = vmtHeaderSize + $1C;

{ Reports collection error                                      }
{ In     al   = Error code                                      }
{       edx   = Error info                                      }
{       edi   = TCollection pointer                             }

Procedure CollectionError; assembler; {$USES None} {$FRAME-}
 asm
                movsx   eax,al
                push    eax                     { [1]:DWord = Error code }
                push    edx                     { [2]:DWord = Error info }
                push    edi                     { [3]:Pointer = Self     }
                mov     eax,[edi]
                Call    DWord Ptr [eax].TCollection_Error
end;

Constructor TCollection.Init(aLimit,aDelta : LongInt);
 begin
  TObject.Init;
  Items := nil;
  Count := 0;
  Limit := 0;
  Delta := aDelta;
  SetLimit(aLimit);
end;

Constructor TCollection.Load(var S : TStream);
 var
  C,I : LongInt;
 begin
  S.Read(Count,SizeOf(LongInt)*3);
  Items := nil;
  C := Count;
  I := Limit;
  Count := 0;
  Limit := 0;
  SetLimit(I);
  Count := C;
  for I := 0 to C - 1 do AtPut(I,GetItem(S));
end;

Destructor TCollection.Done;
 begin
  FreeAll;
  SetLimit(0);
end;

Function TCollection.At(Index : LongInt) : Pointer; assembler; {$USES edi} {$FRAME-}
 asm
                mov     edi,Self
                mov     edx,Index
                test    edx,edx
                jl      @@1
                cmp     edx,[edi].TCollection.Count
                jge     @@1
                mov     edi,[edi].TCollection.Items
                mov     eax,[edi+edx*4]
                jmp     @@2
              @@1:
                mov     al,coIndexError
                Call    CollectionError
                xor     eax,eax
              @@2:
end;

Procedure TCollection.AtDelete(Index : LongInt); assembler; {$USES esi,edi} {$FRAME-}
 asm
                mov     edi,Self
                mov     edx,Index
                test    edx,edx
                jl      @@1
                cmp     edx,[edi].TCollection.Count
                jge     @@1
                dec     [edi].TCollection.Count
                mov     ecx,[edi].TCollection.Count
                sub     ecx,edx
                je      @@2
                cld
                mov     edi,[edi].TCollection.Items
                lea     edi,[edi+edx*4]
                lea     esi,[edi+4]
                rep     movsd
                jmp     @@2
              @@1:
                mov     al,coIndexError
                Call    CollectionError
              @@2:
end;

Procedure TCollection.AtFree(Index : LongInt);
 var
  Item : Pointer;
 begin
  Item := At(Index);
  AtDelete(Index);
  FreeItem(Item);
end;

Procedure TCollection.AtInsert(Index : LongInt;Item : Pointer); assembler; {USES esi, edi} {$FRAME-}
 asm
                mov     edi,Self
                mov     edx,Index
                test    edx,edx
                jl      @@3
                mov     ecx,[edi].TCollection.Count
                cmp     edx,ecx
                jg      @@3
                cmp     ecx,[edi].TCollection.Limit
                jne     @@1
                push    ecx
                push    edx
                add     ecx,[edi].TCollection.Delta
                push    ecx                     { [1]:DWord = ALimit    }
                push    edi                     { [2]:Pointer = Self    }
                mov     eax,[edi]
                Call    DWord Ptr [eax].TCollection_SetLimit
                pop     edx
                pop     ecx
                cmp     ecx,[edi].TCollection.Limit
                je      @@4
              @@1:
                inc     [edi].TCollection.Count
                std
                mov     edi,[edi].TCollection.Items
                lea     edi,[edi+ecx*4]
                sub     ecx,edx
                je      @@2
                lea     esi,[edi-4]
                rep     movsd
              @@2:
                mov     eax,Item
                stosd
                cld
                jmp     @@6
              @@3:
                mov     al,coIndexError
                jmp     @@5
              @@4:
                mov     al,coOverflow
                mov     edx,ecx
              @@5:
                Call    CollectionError
              @@6:
end;

Procedure TCollection.AtPut(Index : LongInt;Item : Pointer); assembler; {$USES edi} {$FRAME-}
 asm
                mov     eax,Item
                mov     edi,Self
                mov     edx,Index
                test    edx,edx
                jl      @@1
                cmp     edx,[edi].TCollection.Count
                jge     @@1
                mov     edi,[edi].TCollection.Items
                mov     [edi+edx*4],eax
                jmp     @@2
              @@1:
                mov     al,coIndexError
                Call    CollectionError
              @@2:
end;

Procedure TCollection.Delete(Item : Pointer);
 begin
  AtDelete(IndexOf(Item));
end;

Procedure TCollection.DeleteAll;
 begin
  Count := 0;
end;

Procedure TCollection.Error(Code,Info : LongInt);
 begin
  if CollError <> nil then
  begin
   if TCollectionErrorProc(CollError)(@Self,Code,Info) = seStop then RunError(212-Code);
  end else RunError(212-Code);
end;

Function TCollection.FirstThat(Test : Pointer) : Pointer; assembler; {$USES ebx} {$FRAME-}
 asm
                mov     edx,Self
                mov     ecx,[edx].TCollection.Count
                jecxz   @@3
                mov     ebx,Test
                mov     edx,[edx].TCollection.Items
              @@1:
                push    edx
                push    ecx
                push    DWord Ptr [edx]         { [1]:Pointer = Item }
                Call    ebx
                pop     ecx
                pop     edx
                test    al,al
                jnz     @@2
                add     edx,4
                loop    @@1
                jmp     @@3
              @@2:
                mov     ecx,[edx]
              @@3:
                mov     eax,ecx
end;

Procedure TCollection.ForEach(Action : Pointer); assembler; {$USES ebx} {$FRAME-}
 asm
                mov     edx,Self
                mov     ecx,[edx].TCollection.Count
                jecxz   @@2
                mov     ebx,Action
                mov     edx,[edx].TCollection.Items
              @@1:
                push    edx
                push    ecx
                push    DWord Ptr [edx]         { [1]:Pointer = Item }
                Call    ebx
                pop     ecx
                pop     edx
                add     edx,4
                loop    @@1
              @@2:
end;

Procedure TCollection.Free(Item : Pointer);
 begin
  Delete(Item);
  FreeItem(Item);
end;

Procedure TCollection.FreeAll;
 var
  I : LongInt;
 begin
  for I := 0 to Count-1 do FreeItem(At(I));
  Count := 0;
end;

Procedure TCollection.FreeItem(Item : Pointer);
 begin
  if Item <> nil then Dispose(PObject(Item),Done);
end;

Function TCollection.GetItem(var S : TStream) : Pointer;
 begin
  GetItem := S.Get;
end;

Function TCollection.IndexOf(Item : Pointer) : LongInt; assembler; {$USES edi} {$FRAME-}
 asm
                mov     eax,Item
                mov     edi,Self
                mov     ecx,[edi].TCollection.Count
                jecxz   @@1
                mov     edi,[edi].TCollection.Items
                mov     edx,edi
                cld
                repne   scasd
                jne     @@1
                mov     eax,edi
                sub     eax,edx
                shr     eax,2
                dec     eax
                jmp     @@2
              @@1:
                xor     eax,eax
                dec     eax
              @@2:
end;

Procedure TCollection.Insert(Item : Pointer);
 begin
  AtInsert(Count,Item);
end;

Function TCollection.LastThat(Test : Pointer) : Pointer; assembler; {$USES ebx} {$FRAME-}
 asm
                mov     edx,Self
                mov     ecx,[edx].TCollection.Count
                jecxz   @@3
                mov     edx,[edx].TCollection.Items
                lea     edx,[edx+ecx*4]
                mov     ebx,Test
              @@1:
                sub     edx,4
                push    edx
                push    ecx
                push    DWord Ptr [edx]         { [1]:Pointer = Item }
                Call    ebx
                pop     ecx
                pop     edx
                test    al,al
                jnz     @@2
                loop    @@1
                jmp     @@3
              @@2:
                mov     ecx,[edx]
              @@3:
                mov     eax,ecx
end;

Procedure TCollection.Pack; assembler; {$USES esi,edi} {$FRAME-}
 asm
                mov     edx,Self
                mov     ecx,[edx].TCollection.Count
                jecxz   @@3
                mov     edi,[edx].TCollection.Items
                mov     esi,edi
                cld
              @@1:
                lodsd
                test    eax,eax
                jz      @@2
                stosd
              @@2:
                loop    @@1
                sub     edi,[edx].TCollection.Items
                shr     edi,2
                mov     [edx].TCollection.Count,edi
              @@3:
end;

Procedure TCollection.PutItem(var S : TStream;Item : Pointer);
 begin
  S.Put(Item);
end;

Procedure TCollection.SetLimit(aLimit : LongInt);
 var
  aItems: PItemList;
 begin
  if aLimit < Count then aLimit := Count;
  if aLimit > MaxCollectionSize then aLimit := MaxCollectionSize;
  if aLimit <> Limit then
  begin
   if aLimit = 0 then aItems := nil else
   begin
    GetMem(aItems,aLimit*SizeOf(Pointer));
    if (Count <> 0) and (Items <> nil) then Move(Items^,aItems^,Count*SizeOf(Pointer));
   end;
   if Limit <> 0 then FreeMem(Items,Limit*SizeOf(Pointer));
   Items := aItems;
   Limit := aLimit;
  end;
end;

Procedure TCollection.Store(var S : TStream);
 Procedure DoPutItem(P : Pointer);
  begin
   PutItem(S, P);
 end;
 begin
  S.Write(Count,SizeOf(LongInt)*3);
  ForEach(@DoPutItem);
end;

Function TCollection.GetCount : LongInt;
 begin
  GetCount := Count;
end;

//truncate or expand collection
Procedure TCollection.SetCount(aCount : LongInt);
 var
  x : LongInt;
  aItems : PItemList;
 begin
  if Count = aCount then Exit;
  if aCount < Count then
  begin
   for x := Count-1 downto aCount do if Items^[x] <> nil then FreeItem(Items^[x]);
   Count := aCount;
  end else
  begin
   if aCount <= Limit then
   begin
    for x := Count to aCount-1 do Items^[x] := nil;
    Count := aCount;
   end else
   begin
    GetMem(aItems,aCount*SizeOf(Pointer));
    FillChar(aItems^,aCount*SizeOf(Pointer),0);
    Move(Items^,aItems^,Count*SizeOf(Pointer));
    if Limit <> 0 then FreeMem(Items,Limit*SizeOf(Pointer));
    Items := aItems;
    Limit := aCount;
    Count := aCount;
   end;
  end;
end;

Function TCollection.GetDelta : LongInt;
 begin
  GetDelta := Delta;
end;

Function TCollection.SetDelta(aDelta : LongInt) : LongInt;
 begin
  SetDelta := Delta;
  Delta := aDelta;
end;

Function TCollection.GetLimit : LongInt;
 begin
  GetLimit := Limit;
end;

Function TCollection.GetItems : PItemList;
 begin
  GetItems := Items;
end;

Procedure TCollection.SetItems(anItems : PItemList);
 begin
  if (anItems <> nil) and (Items <> nil) then Move(anItems^,Items^,Count);
end;

Function TCollection.GetItemList(var aItems : PItemList) : LongInt;
 begin
  aItems := Items;
  GetItemList := Count;
end;

{ TSortedCollection }

Constructor TSortedCollection.Init(aLimit,aDelta : LongInt);
 begin
  TCollection.Init(aLimit,aDelta);
  Duplicates := false;
  Sort := True;
end;

Constructor TSortedCollection.Load(var S : TStream);
 begin
  TCollection.Load(S);
  S.Read(Duplicates,SizeOf(Duplicates));
  S.Read(Sort,SizeOf(Sort));
end;

Function TSortedCollection.Compare(Key1,Key2 : Pointer) : LongInt;
 begin
  Abstract;
end;

Function TSortedCollection.IndexOf(Item : Pointer) : LongInt;
 var
  I : LongInt;
 begin
  if Sort then
  begin
   IndexOf := -1;
   if Search(KeyOf(Item),I) then
   begin
    if Duplicates then
    while (I < Count) and (Item <> Items^[I]) do Inc(I);
    if I < Count then IndexOf := I;
   end;
  end else IndexOf := inherited IndexOf(Item);
end;

Procedure TSortedCollection.Insert(Item : Pointer);
 var
  I : LongInt;
 begin
  if not Sort then inherited Insert(Item) else if not Search(KeyOf(Item),I) or Duplicates then AtInsert(I,Item);
end;

Function TSortedCollection.KeyOf(Item : Pointer) : Pointer;
 begin
  KeyOf := Item;
end;

Function TSortedCollection.Search(Key : Pointer;var Index : LongInt) : Bool;
 var
  L,H,I,C : LongInt;
 begin
  Search := false;
  L := 0;
  H := Count-1;
  while L <= H do
  begin
   I := (L+H) shr 1;
   C := Compare(KeyOf(Items^[I]),Key);
   if C < 0 then L := I+1 else
   begin
    H := I-1;
    if C = 0 then
    begin
     Search := True;
     if not Duplicates then L := I;
    end;
   end;
  end;
  Index := L;
end;

Procedure TSortedCollection.Store(var S : TStream);
 begin
  TCollection.Store(S);
  S.Write(Duplicates,SizeOf(Bool));
  S.Write(Sort,SizeOf(Sort));
end;

Procedure TSortedCollection.EnableDuplicates;
 begin
  Duplicates := True;
end;

Procedure TSortedCollection.DisableDuplicates;
 begin
  Duplicates := false;
end;

Function TSortedCollection.GetDuplicates : Bool;
 begin
  GetDuplicates := Duplicates;
end;

Function TSortedCollection.SetDuplicates(aDuplicates : Bool) : Bool;
 begin
  SetDuplicates := Duplicates;
  Duplicates := aDuplicates;
end;

Procedure TSortedCollection.EnableSort;
 begin
  Sort := True;
end;

Procedure TSortedCollection.DisableSort;
 begin
  Sort := false;
end;

Function TSortedCollection.GetSort : Bool;
 begin
  GetSort := Sort;
end;

Function TSortedCollection.SetSort(aSort : Bool) : Bool;
 begin
  SetSort := Sort;
  Sort := aSort;
end;

{ TStringCollection }

{$USES esi,edi} {$FRAME-}

Function TStringCollection.Compare(Key1,Key2 : Pointer) : LongInt; assembler;
 asm
                cld
                xor     eax,eax
                xor     edx,edx
                mov     esi,Key1
                mov     edi,Key2
                lodsb
                mov     dl,[edi]
                inc     edi
                mov     ecx,eax
                cmp     cl,dl
                jbe     @@1
                mov     cl,dl
              @@1:
                repe    cmpsb
                je      @@2
                mov     al,[esi-1]
                mov     dl,[edi-1]
              @@2:
                sub     eax,edx
end;

Procedure TStringCollection.FreeItem(Item : Pointer);
 begin
  DisposeStr(Item);
end;

Function TStringCollection.GetItem(var S : TStream) : Pointer;
 begin
  GetItem := S.ReadStr;
end;

Procedure TStringCollection.PutItem(var S : TStream;Item : Pointer);
 begin
  S.WriteStr(Item);
end;

{ TStrCollection }

Function TStrCollection.Compare(Key1,Key2 : Pointer) : LongInt;
 begin
  Compare := StrComp(Key1,Key2);
end;

Procedure TStrCollection.FreeItem(Item : Pointer);
 begin
  StrDispose(Item);
end;

Function TStrCollection.GetItem(var S : TStream) : Pointer;
 begin
  GetItem := S.StrRead;
end;

Procedure TStrCollection.PutItem(var S : TStream;Item : Pointer);
 begin
  S.StrWrite(Item);
end;

{ Private resource manager types }

const
 RStreamMagic: Longint = $52504246; { 'FBPR' }
 RStreamBackLink: Longint = $4C424246; { 'FBBL' }

type
 PResourceItem = ^TResourceItem;
 TResourceItem = record
  Pos : LongInt;
  Size : LongInt;
  Key : String;
 end;

{ Dynamic string handling routines }

Function NewStr(const S : String) : PString;
 var
  P : PString;
 begin
  if S = '' then P := nil else
  begin
   GetMem(P,Length(S)+1);
   P^ := S;
  end;
  NewStr := P;
end;

Procedure DisposeStr(P : PString);
 begin
  if P <> nil then FreeMem(P,Length(P^)+1);
end;

{ Objects registration procedure }

Procedure RegisterObjects;
 begin
  RegisterType(RCollection);
  RegisterType(RStringCollection);
  RegisterType(RStrCollection);
end;

{ Peforms services analogous to DOS INT 21h Fns: 3Ch,3Dh,3Eh,3Fh,40h,42h }

Procedure DosFn; assembler; {$USES ecx} {$FRAME+}
 var
  Written,NewPtr,Handle,Result,Fn : LongInt;
 asm
                cmp     ah,42h
                je      @@Seek
                cmp     ah,3Fh
                je      @@Read
                cmp     ah,40h
                je      @@Write
                cmp     ah,3Eh
                je      @@Close         { 3Ch, 3Dh                      }
{ Open or create file}
                mov     Fn,eax
                push    0               { [8]:Pointer = @EAs            }
                or      al,40h          { Deny none                     }
                cmp     ah,3Ch
                jne     @@1
                mov     al,42h          { Create: Read/Write access     }
              @@1:
                movzx   eax,al
                push    eax             { [7]:DWord = OpenMode          }
                mov     al,1            { If file exist, open it        }
                cmp     Fn.Byte[1],3Dh
                je      @@2
                mov     al,12h          { If file doesn't exist, create it, if exist truncate }
              @@2:
                push    eax             { [6]:DWord = OpenFlags         }
                push    ecx             { [5]:DWord = Attr              }
                push    0               { [4]:DWord = File Size         }
                lea     eax,Result      { [3]:Pointer =  @OpenResult    }
                push    eax
                lea     eax,Handle      { [2]:Pointer = @Handle         }
                push    eax
                push    edx             { [1]:Pointer = file name       }
                Call    DosOpen
                add     esp,8*4         { Stack cleanup after "C" call  }
                test    eax,eax
                stc
                jnz     @@RET
                mov     eax,Handle
                jmp     @@OK
{ Seek file }
              @@Seek:
                lea     edx,NewPtr      { [4]:Pointer = @NewPtr         }
                push    edx
                movzx   eax,al          { [3]:DWord = Method            }
                push    eax
                push    ecx             { [2]:DWord = Distance          }
                push    ebx             { [1]:DWord = File Handle       }
                Call    DosSetFilePtr
                add     esp,4*4         { Stack cleanup after "C" call  }
                test    eax,eax
                stc
                jnz     @@RET
                mov     eax,NewPtr
                jmp     @@OK
{ Read file }
              @@Read:
                lea     eax,Written     { [4]:Pointer = @BytesRead      }
                push    eax
                push    ecx             { [3]:DWord   = ReadCount       }
                push    edx             { [2]:Pointer = @Buffer         }
                push    ebx             { [1]:DWord = File Handle       }
                Call    DosRead
                jmp     @@3
{ Write file }
              @@Write:
                jecxz   @@Truncate
                lea     eax,Written
                push    eax             { [4]:Pointer = @BytesWritten   }
                push    ecx             { [3]:DWord   = WriteCount      }
                push    edx             { [2]:Pointer = @Buffer         }
                push    ebx             { [1]:DWord = File Handle       }
                Call    DosWrite
              @@3:
                add     esp,4*4         { Stack cleanup after "C" call  }
                test    eax,eax
                stc
                jnz     @@RET
                mov     eax,Written
                jmp     @@OK
{ Write 0 bytes = Truncate file }
              @@Truncate:               { Seek mode: Current Pointer    }
                mov     ax,4201h        { ebx = Handle                  }
                Call    DosFn           { ecx = 0 = Distance            }
                jc      @@RET           { eax = Current File Pointer    }
                push    eax             { [2]:Longint = New File Size   }
                push    ebx             { [1]:Longint = File Handle     }
                Call    DosSetFileSize
                add     esp,2*4
                test    eax,eax
                stc
                jnz     @@RET
                jmp     @@OK
{ Close file }
              @@Close:
                push    ebx             { [1]:DWord = File Handle       }
                Call    DosClose
                test    eax,eax
                stc
                jnz     @@RET
              @@OK:
                clc
              @@RET:
end;

end.
