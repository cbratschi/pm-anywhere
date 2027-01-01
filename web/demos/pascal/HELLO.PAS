program Greeting;
{$PMTYPE PM}

uses
    PMApp, OS2Def, OS2PMApi;

type
    PGreeting = ^TGreeting;
    TGreeting = object(TWindow)
        procedure Paint(PS: HPS; var R: RectL); virtual;
        procedure WMButton1Down(var Msg: TMessage); virtual wm_First + wm_Button1Down;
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
    German: Boolean;

procedure TGreeting.Paint(PS: HPS; var R: RectL);
var
    Line: RectL;
    Greeting, Hint: PChar;
begin
    if German then
    begin
        Greeting := 'Hallo Welt!';
        Hint := 'Klicken für Englisch';
    end
    else
    begin
        Greeting := 'Hello World!';
        Hint := 'Click for German';
    end;

    WinFillRect(PS, R, clr_DarkBlue);

    Line := R;
    Line.yBottom := R.yTop div 2;

    WinDrawText(PS, -1, Greeting, Line, clr_White, 0, dt_Center or dt_Bottom);

    Line := R;
    Line.yTop := R.yTop div 2 - 10;

    WinDrawText(PS, -1, Hint, Line, clr_Cyan, 0, dt_Center);
end;

procedure TGreeting.WMButton1Down(var Msg: TMessage);
begin
    German := not German;

    RedrawAll;
end;

procedure TFrame.InitClientWindow;
begin
    ClientWnd := New(PGreeting, Init(@Self, nil));
end;

procedure TDemo.InitMainWindow;
begin
    MainWindow := New(PFrame, Init(nil, 'Hello World!'));
end;

begin
    App.Init('Greeting');
    App.Run;
    App.Done;
end.
