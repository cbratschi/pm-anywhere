program PMThreads;
{$PMTYPE PM}
{$Q-} { The job results wrap at 32 bits. }
{$R-}

{ Only the PM thread paints. Workers send progress and checksums back as
  ordinary PM messages. A second click tests the owner's message loop. }

uses
    PMApp, OS2Def, OS2Base, OS2PMApi;

const
    { Help belongs to the probe, outside the measured control IDs. }
    IdPurpose = 975;
    HelpHandled = 0; { WM_HELP has no return data. }
    PurposeText = 'Check that the window responds while four workers run. ' +
        'Click the client area to start. Click again during the calculation ' +
        'and resize the window. Check the final result.';

    JobCount = 4;
    StackBytes = 16 * 1024;
    BlockCount = 64;
    StepCount = 24000;
    SeedStep = 7919;
    WordBits = 32;
    RotateBits = 5;
    ExpectedSum = -1147597809;
    YieldToPeers = 0;
    ProgressMsg = wm_User + 1;
    FinishMsg = wm_User + 2;

    AppTitle = 'PMApp worker threads';
    Edge = 8; { Footer button geometry in logical PM pels. }
    HelpWidth = 72;
    HelpHeight = 26;
    TitleRows = 2;
    FooterRows = 1;
    MarginDivisor = 10; { Inset each side by a tenth of the client width. }
    BarDivisor = 2; { Each progress bar occupies half a row. }
    NullTerminated = -1; { WinDrawText reads the trailing null. }
    NoFillColor = 0; { Unused without dt_EraseRect. }

type
    PJob = ^TJob;
    TJob = record
        Window: HWnd;
        Index: LongInt;
    end;

    PView = ^TView;
    TView = object(TWindow)
        procedure SetupWindow; virtual;
        procedure Paint(PS: HPS; var R: RectL); virtual;
        procedure Start;
        procedure WMButton1Down(var Msg: TMessage); virtual wm_First + wm_Button1Down;
        procedure Progress(var Msg: TMessage); virtual wm_First + ProgressMsg;
        procedure Finish(var Msg: TMessage); virtual wm_First + FinishMsg;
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
    Jobs: array[1..JobCount] of TJob;
    Blocks: array[1..JobCount] of LongInt;
    Active, Total: LongInt;
    Started, Responded, Failed: Boolean;

function Calculate(Argument: Pointer): LongInt;
var
    Window: HWnd;
    Index, Sample, Block, Value, Seed: LongInt;
begin
    Window := PJob(Argument)^.Window;
    Index := PJob(Argument)^.Index;
    Seed := Index * SeedStep;
    Value := Seed;

    for Block := 1 to BlockCount do
    begin
        for Sample := 1 to StepCount do
        begin
            Value := (Value shl RotateBits) or (Value shr (WordBits - RotateBits));
            Value := (Value + Sample) xor Seed;
        end;

        WinPostMsg(Window, ProgressMsg, Index, Block);
        DosSleep(YieldToPeers);
    end;

    WinPostMsg(Window, FinishMsg, Index, Value);
    Calculate := no_Error;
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

procedure TView.SetupWindow;
var
    Purpose: PHelpButton;
begin
    New(Purpose, Init(@Self, IdPurpose, '~Help',
        Edge, Edge, HelpWidth, HelpHeight));
    inherited SetupWindow;
end;

procedure TView.Start;
var
    Index: LongInt;
    ID: TID;
begin
    Started := True;
    Responded := False;
    Failed := False;
    Total := 0;
    Active := 0;

    for Index := 1 to JobCount do
    begin
        Blocks[Index] := 0;
        Jobs[Index].Window := HWindow;
        Jobs[Index].Index := Index;

        if BeginThread(nil, StackBytes, Calculate, @Jobs[Index], create_Ready, ID) = no_Error then
            Inc(Active)
        else
            Failed := True;
    end;
end;

procedure TView.WMButton1Down(var Msg: TMessage);
begin
    if Active = 0 then
        Start
    else
        Responded := True;

    RedrawAll;
end;

procedure TView.Progress(var Msg: TMessage);
begin
    if (Msg.Param1 < 1) or (Msg.Param1 > JobCount) or (Msg.Param2 > BlockCount) then
        Exit;

    Blocks[Msg.Param1] := Msg.Param2;
    RedrawAll;
end;

procedure TView.Finish(var Msg: TMessage);
begin
    if (Active = 0) or (Msg.Param1 < 1) or (Msg.Param1 > JobCount) then
        Exit;

    Total := Total + Msg.Param2;
    Dec(Active);
    RedrawAll;
end;

procedure TView.Paint(PS: HPS; var R: RectL);
var
    Bar, Line: RectL;
    Title: PChar;
    Index, Row, Margin: LongInt;
begin
    WinFillRect(PS, R, clr_DarkBlue);

    if Failed then
        Title := 'Could not start a worker'
    else if not Started then
        Title := 'Click to start four OS/2 threads'
    else if Active = 0 then
    begin
        if Total = ExpectedSum then
            Title := 'Checksum verified. Click to run again'
        else
            Title := 'Unexpected checksum';
    end
    else if Responded then
        Title := 'Click received while computing'
    else
        Title := 'Computing. Click to test input';

    Row := R.yTop div (TitleRows + JobCount + FooterRows);
    Margin := R.xRight div MarginDivisor;
    Line := R;
    Line.yBottom := R.yTop - Row * TitleRows;
    WinDrawText(PS, NullTerminated, Title, Line, clr_White, NoFillColor,
        dt_Center or dt_VCenter);

    for Index := 1 to JobCount do
    begin
        Bar.xLeft := Margin;
        Bar.xRight := R.xRight - Margin;
        Bar.yTop := R.yTop - (TitleRows + Index - 1) * Row;
        Bar.yBottom := Bar.yTop - Row div BarDivisor;
        WinFillRect(PS, Bar, clr_Blue);
        Bar.xRight := Bar.xLeft + (Bar.xRight - Bar.xLeft) * Blocks[Index] div BlockCount;
        WinFillRect(PS, Bar, clr_Cyan);
    end;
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
    App.Init('PMThreads');
    App.Run;
    App.Done;
end.
