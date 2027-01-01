program PMCheck;
{$PMTYPE PM}

{ PM Control Checks 1.0 complements CONTROLS.PAS. Run the same EXE on
  OS/2 and in PM Anywhere. All coordinates are PM client pixels. }

uses
    PMApp, Strings, OS2Def, OS2PMApi;

const
    { Help belongs to the probe, outside the measured control IDs. }
    IdPurpose = 975;
    HelpHandled = 0; { WM_HELP has no return data. }
    PurposeText = 'Check numeric input and scrolling. ' +
        'Enter signed and unsigned values and press Check values. ' +
        'Compare the list, slider and scroll bar.';

    AppTitle = 'PM Control Checks 1.0';
    NoHandle = 0;
    NoResource = 0;
    StaticID = $FFFF;
    IdSigned = 101;
    IdUnsigned = 102;
    IdReadOnly = 103;
    IdCheck = 104;
    IdChoices = 105;
    IdScroll = 106;
    IdScale = 107;
    IdReset = 108;
    IdClose = 109;
    IdResult = 110;

    { Edge cases for the 16-bit PM dialog number functions. }
    SignedBits = $8000;
    UnsignedBits = $FFFF;
    MaxDigits = 8; { Allow overflow and sign tests in the entry fields. }
    MaxCaption = 96;
    FirstIndex = 0;
    ChoiceCount = 24; { More entries than the list can display at once. }
    RangeMin = 0;
    RangeMax = 100;
    RangePage = 10;
    StartPosition = 25;
    Increments = 11;
    CenterTick = Increments div 2;
    AutoSpacing = 0;
    SystemWidth = 0; { PMApp queries SV_CXVSCROLL for the current screen. }

    Origin = 0;
    FrameSides = 2;
    Margin = 10;
    LabelHeight = 16;
    FieldHeight = 22;
    ButtonHeight = 26;
    NumberWidth = 162;
    ListWidth = 142;
    RangeWidth = 148;
    GroupHeight = 236;
    GroupY = Margin + LabelHeight + Margin;
    NumberX = Margin;
    ListX = NumberX + NumberWidth + Margin;
    RangeX = ListX + ListWidth + Margin;
    ClientWidth = RangeX + RangeWidth + Margin;
    ClientHeight = GroupY + GroupHeight + Margin;
    ContentY = GroupY + Margin;
    ContentTop = GroupY + GroupHeight - 2 * Margin;
    ContentHeight = ContentTop - ContentY;
    FieldWidth = NumberWidth - 2 * Margin;
    FieldStep = LabelHeight + FieldHeight + Margin;
    FirstLabel = ContentTop - LabelHeight;
    RangeHeight = ContentHeight - LabelHeight - ButtonHeight - Margin;
    RangeY = ContentY + ButtonHeight + Margin;
    HalfRange = RangeWidth div 2;
    RangeButtonWidth = HalfRange - Margin - Margin div 2;

type
    PNumberField = ^TNumberField;
    TNumberField = object(TEntryField)
        IsSigned: Bool;

        constructor InitField(Owner: PWindowsObject; Id, Y: Long; SignedMode: Bool);
        procedure ResetValue;
        function ReadNumber(var Value: Long): Boolean;
    end;

    PChoiceList = ^TChoiceList;
    TChoiceList = object(TListBox)
        procedure SetupWindow; virtual;
    end;

    PVerticalBar = ^TVerticalBar;
    TVerticalBar = object(TScrollBar)
        procedure SetupWindow; virtual;
        procedure SetPositionCall(ThumbPos: LongInt); virtual;
    end;

    PVerticalScale = ^TVerticalScale;
    TVerticalScale = object(TSlider)
        procedure ResetPosition;
        function Position: Long;
    end;

    PCheckView = ^TCheckView;
    TCheckView = object(TWindow)
        SignedField, UnsignedField: PNumberField;
        Choices: PChoiceList;
        Bar: PVerticalBar;
        Scale: PVerticalScale;
        ResultLine: PStatic;

        procedure SetupWindow; virtual;
        procedure Paint(PS: HPS; var Rect: RectL); virtual;
        procedure Group(Caption: PChar; X, W: Long);
        procedure LabelAt(Caption: PChar; X, Y, W: Long);
        procedure ResetFields;
        procedure CheckFields;
        procedure Report(Text: String);
        procedure WMControl(var Msg: TMessage); virtual wm_First + wm_Control;
        procedure WMCommand(var Msg: TMessage); virtual wm_First + wm_Command;
        procedure WMPurpose(var Msg: TMessage); virtual wm_First + wm_Help;
    end;

    PCheckFrame = ^TCheckFrame;
    TCheckFrame = object(TFrameWindow)
        constructor Init;
        procedure InitClientWindow; virtual;
    end;

    TCheckApp = object(TApplication)
        procedure InitMainWindow; virtual;
    end;

var
    App: TCheckApp;

function Number(Value: Long): String;
var
    S: String;
begin
    Str(Value, S);

    Number := S;
end;

constructor TNumberField.InitField(Owner: PWindowsObject; Id, Y: Long; SignedMode: Bool);
begin
    inherited Init(Owner, Id, nil, NumberX + Margin, Y, FieldWidth, FieldHeight, MaxDigits);

    IsSigned := SignedMode;
end;

{ PMApp exposes text access. Exercise the standard SHORT APIs here so
  the two systems perform the conversion themselves. }
procedure TNumberField.ResetValue;
var
    Bits: SmallWord;
begin
    if IsSigned then
        Bits := SignedBits
    else
        Bits := UnsignedBits;

    WinSetDlgItemShort(Parent^.HWindow, Attr.ID, Bits, IsSigned);
end;

function TNumberField.ReadNumber(var Value: Long): Boolean;
var
    Bits: SmallInt;
begin
    ReadNumber := False;

    if not WinQueryDlgItemShort(Parent^.HWindow, Attr.ID, @Bits, IsSigned) then
        Exit;

    if IsSigned then
        Value := Bits
    else
        Value := SmallWord(Bits);

    ReadNumber := True;
end;

procedure TChoiceList.SetupWindow;
var
    Index: Long;
    Buffer: array[0..MaxCaption] of Char;
begin
    inherited SetupWindow;

    for Index := 1 to ChoiceCount do
        AddString(StrPCopy(Buffer, 'Item ' + Number(Index)));
end;

procedure TVerticalBar.SetupWindow;
begin
    inherited SetupWindow;
    SetRange(RangeMin, RangeMax);
    SetPageMagnitude(RangePage);
    SetThumb(RangePage, RangeMax + RangePage);
end;

procedure TVerticalBar.SetPositionCall(ThumbPos: LongInt);
begin
    PCheckView(Parent)^.Report('Scroll bar position: ' + Number(ThumbPos));
end;

procedure TVerticalScale.ResetPosition;
begin
    SetSliderInfo(sma_SliderArmPosition, sma_IncrementValue, CenterTick);
end;

function TVerticalScale.Position: Long;
begin
    Position := GetSliderInfo(sma_SliderArmPosition, sma_IncrementValue);
end;

procedure TCheckView.Paint(PS: HPS; var Rect: RectL);
begin
    WinFillRect(PS, Rect, sysclr_DialogBackground);
end;

procedure TCheckView.Group(Caption: PChar; X, W: Long);
var
    Box: PGroupBox;
begin
    New(Box, Init(@Self, StaticID, Caption, X, GroupY, W, GroupHeight));
end;

procedure TCheckView.LabelAt(Caption: PChar; X, Y, W: Long);
var
    CaptionText: PStatic;
begin
    New(CaptionText, Init(@Self, StaticID, Caption, X, Y, W, LabelHeight, MaxCaption));
end;

procedure TCheckView.WMPurpose(var Msg: TMessage);
begin
    if Msg.Param1Lo <> IdPurpose then
    begin
        DefWndProc(Msg);

        Exit;
    end;

    ShowMessage(HWindow, PurposeText, AppTitle);

    Msg.Result := HelpHandled;
end;

procedure TCheckView.SetupWindow;
var
    Sample: PEntryField;
    Button: PButton;
    Purpose: PHelpButton;
begin
    Group('Entry fields', NumberX, NumberWidth);
    LabelAt('Signed short', NumberX + Margin, FirstLabel, FieldWidth);

    SignedField := New(PNumberField, InitField(@Self, IdSigned, FirstLabel - FieldHeight, True));

    LabelAt('Unsigned short', NumberX + Margin, FirstLabel - FieldStep, FieldWidth);

    UnsignedField := New(
        PNumberField,
        InitField(@Self, IdUnsigned, FirstLabel - FieldStep - FieldHeight, False)
    );

    LabelAt('Read-only field', NumberX + Margin, FirstLabel - 2 * FieldStep, FieldWidth);

    Sample := New(
        PEntryField,
        Init(
            @Self,
            IdReadOnly,
            'Select and copy',
            NumberX + Margin,
            FirstLabel - 2 * FieldStep - FieldHeight,
            FieldWidth,
            FieldHeight,
            MaxCaption
        )
    );

    New(
        Button,
        Init(@Self, IdCheck, '~Check values', NumberX + Margin, ContentY, FieldWidth, ButtonHeight, True)
    );

    Group('List box', ListX, ListWidth);

    Choices := New(
        PChoiceList,
        Init(@Self, IdChoices, ListX + Margin, ContentY, ListWidth - 2 * Margin, ContentHeight)
    );

    Group('Vertical controls', RangeX, RangeWidth);
    LabelAt('Scroll bar', RangeX + Margin, FirstLabel, HalfRange);

    Bar := New(
        PVerticalBar,
        Init(
            @Self,
            IdScroll,
            RangeX + (HalfRange - WinQuerySysValue(hwnd_Desktop, sv_CxVScroll)) div 2,
            RangeY,
            SystemWidth,
            RangeHeight,
            False
        )
    );

    LabelAt('Slider', RangeX + HalfRange + Margin, FirstLabel, HalfRange - Margin);

    Scale := New(
        PVerticalScale,
        Init(
            @Self,
            IdScale,
            RangeX + HalfRange,
            RangeY,
            HalfRange - Margin,
            RangeHeight,
            Increments,
            AutoSpacing,
            True,
            False
        )
    );

    New(
        Button,
        Init(@Self, IdReset, '~Reset', RangeX + Margin, ContentY, RangeButtonWidth, ButtonHeight, False)
    );
    New(
        Button,
        Init(
            @Self,
            IdClose,
            'Close',
            RangeX + HalfRange + Margin div 2,
            ContentY,
            RangeButtonWidth,
            ButtonHeight,
            False
        )
    );

    ResultLine := New(
        PStatic,
        Init(
            @Self,
            IdResult,
            nil,
            Margin,
            Margin,
            ClientWidth - 3 * Margin - RangeButtonWidth,
            LabelHeight,
            MaxCaption
        )
    );

    New(
        Purpose,
        Init(
            @Self,
            IdPurpose,
            '~Help',
            ClientWidth - Margin - RangeButtonWidth,
            Margin - (ButtonHeight - LabelHeight) div FrameSides,
            RangeButtonWidth,
            ButtonHeight
        )
    );
    inherited SetupWindow;
    Sample^.EnableReadOnly;
    ResetFields;
end;

procedure TCheckView.ResetFields;
begin
    SignedField^.ResetValue;
    UnsignedField^.ResetValue;
    Choices^.SetSelIndex(FirstIndex);
    Bar^.SetPosition(StartPosition);
    Scale^.ResetPosition;
    CheckFields;
end;

procedure TCheckView.CheckFields;
var
    SignedValue, UnsignedValue: Long;
begin
    if not SignedField^.ReadNumber(SignedValue) then
        Report('Signed short: conversion failed')
    else if not UnsignedField^.ReadNumber(UnsignedValue) then
        Report('Unsigned short: conversion failed')
    else
        Report('Signed: ' + Number(SignedValue) + '    Unsigned: ' + Number(UnsignedValue));
end;

procedure TCheckView.Report(Text: String);
var
    Buffer: array[0..MaxCaption] of Char;
begin
    if (ResultLine <> nil) and (ResultLine^.HWindow <> NoHandle) then
        ResultLine^.SetText(StrPCopy(Buffer, Text));
end;

procedure TCheckView.WMControl(var Msg: TMessage);
var
    Text: array[0..MaxCaption] of Char;
begin
    case Msg.Param1Lo of
        IdChoices:
            if Choices^.GetSelIndex >= FirstIndex then
            begin
                Choices^.GetSelString(Text, SizeOf(Text));
                Report('List box: ' + StrPas(Text));
            end;

        IdScale:
            Report('Slider step: ' + Number(Scale^.Position));

        else
            inherited WMControl(Msg);
    end;
end;

procedure TCheckView.WMCommand(var Msg: TMessage);
begin
    case Msg.Param1Lo of
        IdCheck:
            CheckFields;

        IdReset:
            ResetFields;

        IdClose:
            Application^.Quit(True);

        else
            inherited WMCommand(Msg);
    end;
end;

constructor TCheckFrame.Init;
begin
    inherited Init(nil, AppTitle);

    Attr.ID := NoResource;
    flCreate := fcf_TitleBar or fcf_SysMenu or fcf_DlgBorder;
    Attr.X := Origin;
    Attr.Y := Origin;
    Attr.W := ClientWidth + FrameSides * WinQuerySysValue(hwnd_Desktop, sv_CxDlgFrame);
    Attr.H := ClientHeight + FrameSides * WinQuerySysValue(hwnd_Desktop, sv_CyDlgFrame) +
        WinQuerySysValue(hwnd_Desktop, sv_CyTitleBar);
end;

procedure TCheckFrame.InitClientWindow;
begin
    ClientWnd := New(PCheckView, Init(@Self, nil));
end;

procedure TCheckApp.InitMainWindow;
begin
    MainWindow := New(PCheckFrame, Init);
end;

begin
    App.Init(AppTitle);
    App.Run;
    App.Done;
end.
