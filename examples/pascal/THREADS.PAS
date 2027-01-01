program ThreadWork;

{ Compile with the OS/2 Virtual Pascal compiler. Each worker owns a range
  of a reproducible 32-bit calculation. The owner waits for the result
  events and combines them in creation order. }
{$Q-} { The checksum deliberately wraps at 32 bits. }
{$R-}

uses
    OS2Base, OS2Def;

const
    JobCount = 8;
    StackBytes = 16 * 1024;
    BlocksPerJob = 16;
    StepsPerBlock = 24000;
    RotateBits = 5;
    WordBits = 32;
    SeedStep = 7919;
    YieldToPeers = 0;
    ProcessLocal = 0;
    ProcessorCountIndex = 26; { QSV_NUMPROCESSORS }
    QueryFailed = 1;
    EventFailed = 2;
    ThreadFailed = 3;
    WaitFailed = 4;

type
    PJob = ^TJob;
    TJob = record
        Seed, Checksum: LongInt;
        Done: HEv;
        ThreadID: TID;
    end;

var
    Jobs: array[1..JobCount] of TJob;
    CPUs, Index, Total: LongInt;

function Calculate(Argument: Pointer): LongInt;
var
    Job: PJob;
    Block, Step, Seed, Value: LongInt;
begin
    Job := PJob(Argument);
    Seed := Job^.Seed;
    Value := Seed;

    for Block := 1 to BlocksPerJob do
    begin
        for Step := 1 to StepsPerBlock do
        begin
            Value := (Value shl RotateBits) or (Value shr (WordBits - RotateBits));
            Value := (Value + Step) xor Seed;
        end;

        DosSleep(YieldToPeers);
    end;

    Job^.Checksum := Value;
    Calculate := DosPostEventSem(Job^.Done);
end;

begin
    if DosQuerySysInfo(ProcessorCountIndex, ProcessorCountIndex, CPUs, SizeOf(CPUs)) <> no_Error then
        Halt(QueryFailed);

    WriteLn('Processors: ', CPUs);

    for Index := 1 to JobCount do
        with Jobs[Index] do
        begin
            Seed := Index * SeedStep;

            if DosCreateEventSem(nil, Done, ProcessLocal, False) <> no_Error then
                Halt(EventFailed);

            if BeginThread(
                nil,
                StackBytes,
                Calculate,
                @Jobs[Index],
                create_Ready,
                ThreadID
            ) <> no_Error then
                Halt(ThreadFailed);
        end;

    Total := 0;

    for Index := 1 to JobCount do
        with Jobs[Index] do
        begin
            if DosWaitEventSem(Done, sem_Indefinite_Wait) <> no_Error then
                Halt(WaitFailed);

            DosCloseEventSem(Done);

            Total := Total + Checksum;

            WriteLn('Job ', Index, ' = ', Checksum);
        end;

    WriteLn('Checksum: ', Total);
end.
