(* PMApp: Presentation Manager Interface for VP/2  *)
(* Version: Version 2.10                           *)
(* (c) 1995-2001 by Christoph Bratschi             *)
(* E-Mail: Christoph@bratschi.net                  *)
(* Homepage: http://www.bratschi.net               *)
Unit PMApp;

interface

{$R PMAPP.RES}              //Use SaveWindow instead of SaveApplication

{*$Define PMAppDebug}

uses
 OS2Def,OS2Base,OS2PMApi,Strings,Use32,WinDos,PMAObj,Format,Warp4

{$IfDef PMAppDebug}

 ,Debug

{$EndIf}
;

const
 PMAppVer : array[0..3]of Char = '0105';
 CmdShow : LongInt = swp_Activate or swp_Show;

 { Window Flags }

 wf_AutoCreate       = $00001; { Create window with children }
 wf_Subclass         = $00002; { Subclass an existing window class }
 wf_Frame            = $00004; { The window is a frame window }
 wf_FrameControl     = $00008; { The window is a frame control }
 wf_FrameClient      = $00010; { The window is a frame client }
 wf_MDIChild         = $00020; { The window is a MDI child }
 wf_CenterDialog     = $00040; { Center the dialog }
 wf_Resource         = $00080; { Subclass an existing window }
 wf_MDIAutoSize      = $00100;
 wf_MDIArrangeTop    = $00200;
 wf_MDIArrangeRight  = $00400;
 wf_Transfer         = $00800;
 wf_PaintClientLast  = $01000;
 wf_ModalParentOwner = $02000;
 wf_Dialog           = $04000; { The window is a dialog window }
 wf_NotebookMinor    = $08000;
 wf_ObjectWindow     = $10000; { The window is an object window }
 wf_MouseEnterLeave  = $20000;
 wf_ReRegister       = $40000;
 wf_RectCenter       = $80000;

 wm_First = wm_Null;
 wm_User  = OS2PMApi.wm_User;
 id_First    = $8000;
 id_Internal = $8F00;
 nf_First    = $9000;
 nf_Internal = $9F00;
 cm_First    = $A000;
 cm_Internal = $FF00;
 wm_Count    = $8000;
 id_Count    = $1000;
 nf_Count    = $1000;
 cm_Count    = $6000;
 id_Delta = cm_First-id_First;

 { Standard ID's }

 id_Ok     = mbid_Ok;
 id_Cancel = mbid_Cancel;
 id_Abort  = mbid_Abort;
 id_Retry  = mbid_Retry;
 id_Ignore = mbid_Ignore;
 id_Yes    = mbid_Yes;
 id_No     = mbid_No;
 id_Help   = mbid_Help;
 id_Enter  = mbid_Enter;
 id_User   = 100; { ID's < 100 are reserved for PMApp }
 id_Error  = mbid_Error;

 { Menu ID's }

 cm_File   = 100;
 cm_Edit   = 200;
 cm_Window = 800;
 cm_Help   = 900;
 cm_About  = 999;

 { TMDIWindow messages }

 cm_Reserved         = cm_Internal - cm_First;
 cm_Cut              = cm_Reserved +  0; { 24320 }
 cm_Copy             = cm_Reserved +  1; { 24321 }
 cm_Paste            = cm_Reserved +  2; { 24322 }
 cm_Delete           = cm_Reserved +  3; { 24323 }
 cm_Clear            = cm_Reserved +  4; { 24324 }
 cm_Undo             = cm_Reserved +  5; { 24325 }
 cm_Find             = cm_Reserved +  6; { 24326 }
 cm_Replace          = cm_Reserved +  7; { 24327 }
 cm_FindNext         = cm_Reserved +  8; { 24328 }
 cm_FileNew          = cm_Reserved +  9; { 24329 }
 cm_FileOpen         = cm_Reserved + 10; { 24330 }
 cm_MDIFileNew       = cm_Reserved + 11; { 24331 }
 cm_MDIFileOpen      = cm_Reserved + 12; { 24332 }
 cm_FileSave         = cm_Reserved + 13; { 24333 }
 cm_FileSaveAs       = cm_Reserved + 14; { 24334 }
 cm_ArrangeIcons     = cm_Reserved + 15; { 24335 }
 cm_TileChildren     = cm_Reserved + 16; { 24336 }
 cm_CascadeChildren  = cm_Reserved + 17; { 24337 }
 cm_CloseChildren    = cm_Reserved + 18; { 24338 }
 cm_CreateChild      = cm_Reserved + 19; { 24339 }
 cm_MinimizeChildren = cm_Reserved + 20; { 24340 }
 cm_MaximizeChildren = cm_Reserved + 21; { 24341 }
 cm_RestoreChildren  = cm_Reserved + 22; { 24342 }
 cm_Horizontal       = cm_Reserved + 23; { 24343 }
 cm_Vertical         = cm_Reserved + 24; { 24344 }
 cm_MDIWindow0       = cm_Reserved + 25; { 24345 }
 cm_MDIWindow1       = cm_Reserved + 26; { 24346 }
 cm_MDIWindow2       = cm_Reserved + 27; { 24347 }
 cm_MDIWindow3       = cm_Reserved + 28; { 24348 }
 cm_MDIWindow4       = cm_Reserved + 29; { 24349 }
 cm_MDIWindow5       = cm_Reserved + 30; { 24350 }
 cm_MDIWindow6       = cm_Reserved + 31; { 24351 }
 cm_MDIWindow7       = cm_Reserved + 32; { 24352 }
 cm_MDIWindow8       = cm_Reserved + 33; { 24353 }
 cm_MDIWindow9       = cm_Reserved + 34; { 24354 }
 cm_MDIMore          = cm_Reserved + 35; { 24355 }
 cm_MDISeparator1    = cm_Reserved + 36; { 24356 }
 cm_MDISeparator2    = cm_Reserved + 37; { 24357 }
 cm_Exit             = cm_Reserved + 38; { 24358 }
 cm_MDIClose         = cm_Reserved + 39; { 24359 }
 cm_MDIRestore       = cm_Reserved + 40; { 24360 }
 cm_MDINext          = cm_Reserved + 41; { 24361 }
 cm_MDIMove          = cm_Reserved + 42; { 24362 }
 cm_MDISize          = cm_Reserved + 43; { 24363 }
 cm_MDIMinimize      = cm_Reserved + 44; { 24364 }
 cm_MDIMaximize      = cm_Reserved + 45; { 24365 }
 cm_MDIHide          = cm_Reserved + 46; { 24366 }
 cm_HelpIndex        = cm_Reserved + 47; { 24367 }
 cm_HelpGeneral      = cm_Reserved + 48; { 24368 }
 cm_HelpUsage        = cm_Reserved + 49; { 24369 }
 cm_HelpKeys         = cm_Reserved + 50; { 24370 }
 cm_SelectAll        = cm_Reserved + 51; { 24371 }
 cm_PrinterSetup     = cm_Reserved + 52; { 24372 }
 cm_Print            = cm_Reserved + 53; { 24373 }
 cm_MDISysFirst      = cm_Reserved + 54; { 24374 }
 cm_MDISysLast       = cm_Reserved + 63; { 24383 }
 cm_MDISizeFirst     = cm_Reserved + 64; { 24384 }
 cm_MDISizeLast      = cm_Reserved + 73; { 24393 }

 { Standard ID's }

 id_Reserved        = id_Internal - id_First;
 id_MDIWindow       = id_Reserved +  1; { 3841 }
 id_MDIClient       = id_Reserved +  2; { 3842 }
 id_MDIMoreDialog   = id_Reserved +  3; { 3843 }
 id_InputDialog     = id_Reserved +  4; { 3844 }
 id_SearchDialog    = id_Reserved +  5; { 3845 }
 id_ReplaceDialog   = id_Reserved +  6; { 3846 }
 id_EditWindow      = id_Reserved +  7; { 3847 }
 id_FileWindow      = id_Reserved +  8; { 3848 }
 id_PrinterSetupDlg = id_Reserved +  9; { 3849 }
 id_PrintDialog     = id_Reserved + 10; { 3850 }
 id_PrinterAbortDlg = id_Reserved + 11; { 3851 }

 { TInputDialog}

 id_Prompt = 100;
 id_Input  = 101;

 { TSearch Dialog }

 id_SearchEdit   = 100;
 id_ReplaceEdit  = 101;
 id_SearchCheck1 = 200;
 id_SearchCheck2 = 201;
 id_SearchRadio1 = 300;
 id_SearchRadio2 = 301;

 { MDI Auto Size Constants }

 mdi_Normal     = 0;
 mdi_Tile       = 1;
 mdi_Cascade    = 2;
 mdi_Horizontal = 3;
 mdi_Vertical   = 4;
 id_MDIMoreListBox = 100;

 { Checkbox States }

 bf_Unchecked = 0;
 bf_Checked   = 1;
 bf_Grayed    = 2;

 { Frame Control ID's }

 fid_ToolBar   = 10;
 fid_StatusBar = 11;

 { ToolBar Modes }

 tm_Top    = 1;
 tm_Right  = 2;
 tm_Bottom = 4;
 tm_Left   = 8;
 tba_Bottom = 1;
 tba_Left   = 1;
 tba_Center = 2;
 tba_Top    = 3;
 tba_Right  = 3;

 { ToolBar Notifications }

 tbn_Button1Down      =  1;
 tbn_Button2Down      =  2;
 tbn_Button3Down      =  3;
 tbn_MouseMove        =  4;
 tbn_ContextMenu      =  5;
 tbn_MenuTopPos       = 10;
 tbn_MenuBottomPos    = 11;
 tbn_MenuLeftPos      = 12;
 tbn_MenuRightPos     = 13;
 tbn_MenuCloseToolBar = 14;
 tbn_InitMenu         = 20;
 tbn_MenuSelect       = 21;
 tbn_MenuEnd          = 22;
 tbn_MouseEnter       = 23;
 tbn_MouseLeave       = 24;
 tbn_ModeChanged      = 30;
 tbn_ToolSizeChanged  = 31;

 { TNotifyButton Notifications }

 nbn_Push    = 1;
 nbn_Context = 2;

 { ToolBar Menu Commands }

 tbm_TopPos       = 100;
 tbm_BottomPos    = 101;
 tbm_LeftPos      = 102;
 tbm_RightPos     = 103;
 tbm_CloseToolBar = 104;

 { StatusBar Notifications }

 id_SBEndText = -1;
 sbn_Button1Down      =  1;
 sbn_Button2Down      =  2;
 sbn_Button3Down      =  3;
 sbn_Button1Click     =  4;
 sbn_Button2Click     =  5;
 sbn_Button3Click     =  6;
 sbn_Button1DblClk    =  7;
 sbn_Button2DblClk    =  8;
 sbn_Button3DblClk    =  9;
 sbn_MouseMove        = 10;
 sbn_ContextMenu      = 11;
 sbn_InitMenu         = 20;
 sbn_MenuSelect       = 21;
 sbn_MenuEnd          = 22;

 { MLE Notifications }

 mln_BeginSelect = 100;
 mln_EndSelect   = 101;
 mln_ButtonDown  = 102;
 mln_DblClk      = 103;
 mln_ButtonUp    = 104;
 mln_Cut         = 105;
 mln_Copy        = 106;
 mln_Paste       = 107;
 mln_Char        = 108;

 { Tip Pos Info }

 tip_Top        = $0001;
 tip_Bottom     = $0002;
 tip_Left       = $0004;
 tip_Right      = $0008;
 tip_Center     = $0010;
 tip_xLeft      = $0020;
 tip_xRight     = $0040;
 tip_yTop       = $0080;
 tip_yBottom    = $0100;
 tip_TextCenter = $0200;
 tip_TextLeft   = $0400;
 tip_TextRight  = $0800;
 tip_ParentFont = $1000;

 { NewSlider ColorMode }

 clrm_Green     =   1;
 clrm_Red       =   2;
 clrm_Blue      =   3;
 clrm_White     =   4;
 clrm_Pink      =   5;
 clrm_Cyan      =   6;
 clrm_Yellow    =   7;
 clrm_DarkGray  =   8;
 clrm_DarkBlue  =   9;
 clrm_DarkRed   =  10;
 clrm_DarkPink  =  11;
 clrm_DarkGreen =  12;
 clrm_DarkCyan  =  13;
 clrm_Brown     =  14;
 clrm_PaleGray  =  15;
 clrm_GYR       =  50;
 clrm_GBRY      =  51;
 clrm_GreenL    = 100;
 clrm_GreenR    = 101;
 clrm_GreenM1   = 102;
 clrm_GreenM2   = 103;
 clrm_RedL      = 104;
 clrm_RedR      = 105;
 clrm_RedM1     = 106;
 clrm_RedM2     = 107;
 clrm_BlueL     = 108;
 clrm_BlueR     = 109;
 clrm_BlueM1    = 110;
 clrm_BlueM2    = 111;
 clrm_CyanL     = 112;
 clrm_CyanR     = 113;
 clrm_CyanM1    = 114;
 clrm_CyanM2    = 115;
 clrm_PinkL     = 116;
 clrm_PinkR     = 117;
 clrm_PinkM1    = 118;
 clrm_PinkM2    = 119;
 clrm_YellowL   = 120;
 clrm_YellowR   = 121;
 clrm_YellowM1  = 122;
 clrm_YellowM2  = 123;
 clrm_WhiteL    = 124;
 clrm_WhiteR    = 125;
 clrm_WhiteM1   = 126;
 clrm_WhiteM2   = 127;

 { NewComboBox }

 id_NewComboEntry = 100;
 id_NewComboList  = 101;

 { Error Types }

 es_MainWindowError =  1;
 es_WindowError     =  2;
 es_HelpError       =  3;
 es_UnknownError    =  4;
 es_ErrorAppend     = 99;

 { Error Numbers }

 err_InitFirst        =   0;
 err_Anchor           = 100;
 err_MsgQ             = 101;
 err_InitLast         = 199;
 err_MainWindowFirst  = 200;
 err_MainWindowCreate = 200;
 err_MainWindowNil    = 201;
 err_MainWindowLast   = 299;
 err_WindowFirst      = 300;
 err_WindowCreate     = 300;
 err_WindowNil        = 301;
 err_ClientWindowNil  = 302;
 err_WindowWord       = 303;
 err_WindowLast       = 399;
 err_HelpFirst        = 400;
 err_InitHelp         = 400;
 err_HelpLast         = 499;
 err_User             = 500;
 err_Last             = 999;

 { Ressource Strings }

 rs_First          = 1000;
 rs_MDIMore        = rs_First +  0;
 rs_MDIMoreTitle   = rs_First +  1;
 rs_MDIClose       = rs_First +  5;
 rs_MDIRestore     = rs_First +  6;
 rs_MDINext        = rs_First +  7;
 rs_MDIMove        = rs_First +  8;
 rs_MDISize        = rs_First +  9;
 rs_MDIMinimize    = rs_First + 10;
 rs_MDIMaximize    = rs_First + 11;
 rs_MDIHide        = rs_First + 12;
 rs_FWUntitled     = rs_First + 20;
 rs_FWChanged      = rs_First + 21;
 rs_FWChanged2     = rs_First + 22;
 rs_FWFileChanged  = rs_First + 23;
 rs_SearchError    = rs_First + 30;
 rs_SearchNotFound = rs_First + 31;
 rs_FileError      = rs_First + 40;
 rs_FileOpen       = rs_First + 41;
 rs_FileRead       = rs_First + 42;
 rs_FileCreate     = rs_First + 43;
 rs_FileWrite      = rs_First + 44;
 rs_FileClose      = rs_First + 45;
 rs_FileErase      = rs_First + 46;
 {PMPrint}
 rs_PrintTitle     = rs_First + 50;
 rs_PrintAbort     = rs_First + 51;
 rs_PrintError     = rs_First + 52;
 {rs_PMValidFirst  = rs_First + 100}
 rs_User           = 2000;

 { TWindowsObject Transfer codes }

 tf_SizeData = 0;
 tf_GetData  = 1;
 tf_SetData  = 2;

threadvar
 HAnchor : HAB;
 HMsgQ : HMQ;

type
 PMessage = ^TMessage;
 TMessage = record
  Receiver : HWnd;
  Message : ULong;
  Case LongInt of
   0: (
    Param1 : MParam;
    Param2 : MParam;
    Result : MResult);
   1: (
    Param1Lo : SmallWord;
    Param1Hi : SmallWord;
    Param2Lo : SmallWord;
    Param2Hi : SmallWord;
    ResultLo : SmallWord;
    ResultHi : SmallWord);
   2: (
    Param1LoInt : SmallInt;
    Param1HiInt : SmallInt;
    Param2LoInt : SmallInt;
    Param2HiInt : SmallInt;
    ResultLoInt : SmallInt;
    ResultHiInt : SmallInt);
   3: (
    Param1LoByteLo : Byte;
    Param1LoByteHi : Byte;
    Param1HiByteLo : Byte;
    Param1HiByteHi : Byte;
    Param2LoByteLo : Byte;
    Param2LoByteHi : Byte;
    Param2HiByteLo : Byte;
    Param2HiByteHi : Byte;
    ResultLoByteLo : Byte;
    ResultLoByteHi : Byte;
    ResultHiByteLo : Byte;
    ResultHiByteHi : Byte);
   4: (
    Param1LoByteLoShort : ShortInt;
    Param1LoByteHiShort : ShortInt;
    Param1HiByteLoShort : ShortInt;
    Param1HiByteHiShort : ShortInt;
    Param2LoByteLoShort : ShortInt;
    Param2LoByteHiShort : ShortInt;
    Param2HiByteLoShort : ShortInt;
    Param2HiByteHiShort : ShortInt;
    ResultLoByteLoShort : ShortInt;
    ResultLoByteHiShort : ShortInt;
    ResultHiByteLoShort : ShortInt;
    ResultHiByteHiShort : ShortInt);
   5: (
    Pointer1 : Pointer;
    Pointer2 : Pointer;
    ResPointer : Pointer);
 end;

 PLongInt = ^LongInt;

 { Window objects }

 PThreadObject = ^TThreadObject;
 TThreadObject = object(TObject)
  Function CreateThread(ID,StackSize : LongInt) : TID;
 end;

 { Abstract TValidator object }

 PValidator = ^TValidator;
 TValidator = object(TObject)
  Status : LongInt;
  Options : LongInt;
  Parent : HWnd;
  Constructor Init(aParent : HWnd);
  Constructor Load(var S : TStream);
  Procedure Store(var S : TStream);
  Procedure Error; virtual;
  Function GetStatus : LongInt;
  Function SetStatus(aStatus : LongInt) : LongInt;
  Function GetOptions : LongInt;
  Function SetOptions(anOptions : LongInt) : LongInt;
  Function GetParent : HWnd;
  Function SetParent(aParent : HWnd) : HWnd;
  Function IsValidInput(Text : PChar;SuppressFill : Bool) : Bool; virtual;
  Function IsValid(Text : PChar) : Bool; virtual;
  Function Transfer(Text : PChar;Buffer : Pointer;Flag : LongInt) : LongInt; virtual;
  Function Valid(Text : PChar) : Bool;
 end;

 PFrameWindow = ^TFrameWindow;

 PWindowsObject = ^TWindowsObject;
 TWindowsObject = object(TObject)
  Parent : PWindowsObject;
  Childlist : PWindowsObject;
  SiblingList : PWindowsObject;
  HWindow : HWnd;
  ChildNr : LongInt;
  UserFlags,Flags : LongInt;
  OldWndProc : ^FnWP;
  WndProc : FnWP;
  TransferBuffer : Pointer;
  Constructor Init(aParent : PWindowsObject);
  Destructor Done; virtual;
  Constructor Load(var S : TStream);
  Procedure Store(var S : TStream);
  { Do not change position }
  Procedure DefWndProc(var Msg : TMessage); virtual;
  Procedure DefCommandProc(var Msg : TMessage); virtual;
  Procedure DefChildProc(var Msg : TMessage); virtual;
  Procedure DefNotificationProc(var Msg : TMessage); virtual;
  { Do not change position }
  Procedure DefSysWndProc(var Msg : TMessage); virtual;
  Procedure InitFlags; virtual;
  Procedure SetFlags(Mask : LongInt;OnOff : Bool);
  Function IsFlagSet(Mask : LongInt) : Bool;
  Procedure SetUserFlags(Mask : LongInt;OnOff : Bool);
  Function IsUserFlagSet(Mask : LongInt) : Bool;
  Function FirstThat(Test : Pointer) : PWindowsObject;
  Procedure ForEach(Action : Pointer);
  Function Next : PWindowsObject;
  Function Previous : PWindowsObject;
  Procedure Focus; virtual;
  Function Enable : Bool;
  Function Disable : Bool;
  Function EnableUpdate : Bool; virtual;
  Function DisableUpdate : Bool; virtual;
  Function Update : Bool;
  Procedure EnableAutoCreate;
  Procedure DisableAutoCreate;
  Procedure EnableSubclass;
  Procedure DisableSubclass;
  Procedure EnableFrameClient;
  Procedure DisableFrameClient;
  Procedure EnableMDIChild;
  Procedure DisableMDIChild;
  Procedure EnableResource;
  Procedure DisableResource;
  Procedure EnableTransfer;
  Procedure DisableTransfer;
  Procedure EnableNotebookMinor;
  Procedure DisableNotebookMinor;
  Procedure EnableMouseEnterLeave;
  Procedure DisableMouseEnterLeave;
  Function Create : Bool; virtual;
  Function Execute : LongInt; virtual;
  Procedure CreateChildren; virtual;
  Procedure Destroy; virtual;
  Procedure DestroyChildren; virtual;
  Procedure CloseWindow; virtual;
  Function GetID : LongInt; virtual;
  Procedure SetID(aID : LongInt); virtual;
  Function ChildWithID(ID : LongInt) : PWindowsObject;
  Function GetClassName : PChar; virtual;
  Procedure GetChildPtr(var S : TStream;var P);
  Procedure PutChildPtr(var S : TStream;P : PWindowsObject);
  Procedure GetSiblingPtr(var S : TStream;var P);
  Procedure PutSiblingPtr(var S : TStream;P : PWindowsObject);
  Procedure SetupWindow; virtual;
  Procedure Show(ShowCmd : LongInt);
  Function CanClose : Bool; virtual;
  Function Transfer(DataPtr : Pointer;TransferFlag : LongInt) : LongInt; virtual;
  Procedure TransferData(Direction : LongInt); virtual;
  Procedure GetChildren(var S : TStream); virtual;
  Procedure PutChildren(var S : TStream); virtual;
  Procedure AddChild(aChild : PWindowsObject); virtual;
  Procedure RemoveChild(aChild : PWindowsObject); virtual;
  Function IndexOf(P : PWindowsObject) : LongInt;
  Function At(I : LongInt) : PWindowsObject;
  Function GetHParent : HWnd; virtual;
  Function GetHOwner : HWnd; virtual;
  Procedure SaveApplication; virtual;
  Procedure SaveWindow; virtual;
  Function GetFrame : PFrameWindow;
  Function GetFocusChild : HWnd;
  Procedure SetFocusChild(aChild : HWnd);
  Function GetFocusChildPtr : PWindowsObject;
  Procedure SetFocusChildPtr(aChild : PWindowsObject);
  Function CreateThread(ID,StackSize : LongInt) : TID;
  Function SetPresParam(AttrType,Len : LongInt;Value : Pointer) : Bool;
  Function GetPresParam(First,Second : LongInt;AttrType : PLongInt;Len : LongInt;Value : Pointer;Options : LongInt) : LongInt;
  Function RemovePresParam(AttrType : LongInt) : Bool;
  Function Hide : Bool;
  Function Minimize : Bool;
  Function Maximize : Bool;
  Function Restore : Bool;
  Function SetZOrder(InsertBehind : PWindowsObject) : Bool;
  Function SetZOrderTop : Bool;
  Function SetZOrderBottom : Bool;
  Function Redraw : Bool;
  Function RedrawAll : Bool;
  Procedure MouseEnterLeave(Enter : Bool;Child : PWindowsObject); virtual;
  Procedure WMClose(var Msg : TMessage); virtual wm_First + wm_Close;
  Procedure WMDestroy(var Msg : TMessage); virtual wm_First + wm_Destroy;
  Procedure WMCommand(var Msg : TMessage); virtual wm_First + wm_Command;
  Procedure WMControl(var Msg : TMessage); virtual wm_First + wm_Control;
  Procedure WMSaveApplication(var Msg : TMessage); virtual wm_First + wm_SaveApplication;
  Procedure WMDrawItem(var Msg : TMessage); virtual wm_First + wm_DrawItem;
  Procedure WMMeasureItem(var Msg : TMessage); virtual wm_First + wm_MeasureItem;
  Procedure WMMouseEnter(var Msg : TMessage); virtual wm_First + wm_MouseEnter;
  Procedure WMMouseLeave(var Msg : TMessage); virtual wm_First + wm_MouseLeave;
  Procedure HMError(var Msg : TMessage); virtual wm_First + hm_Error;
  Procedure CMExit(var Msg : TMessage); virtual cm_First + cm_Exit;
 end;

 PWindowAttr = ^TWindowAttr;
 TWindowAttr = record
  ClassStyle : LongInt;
  Style : LongInt;
  ID : LongInt;
  Title : PChar;
  X,Y,W,H : LongInt;
  Data : Pointer;
  Params : Pointer;
  Module : HModule;
 end;

 PWindow = ^TWindow;
 TWindow = object(TWindowsObject)
  Attr : TWindowAttr;
  Constructor Init(aParent : PWindowsObject;aTitle : PChar);
  Constructor InitResource(aParent : PWindowsObject;ResourceID : LongInt);
  Destructor Done; virtual;
  Constructor Load(var S : TStream);
  Procedure Store(var S : TStream);
  Procedure EnableReRegister;
  Procedure DisableReRegister;
  Function Create : Bool; virtual;
  Function Register : Bool; virtual;
  Procedure CloseWindow; virtual;
  Procedure SetupWindow; virtual;
  Function GetClassName : PChar; virtual;
  Function GetID : LongInt; virtual;
  Procedure SetID(aID : LongInt); virtual;
  Procedure SetCaption(aTitle : PChar); virtual;
  Procedure UpdateWindowRect; virtual;
  Function SendControl(Code : SmallInt;Info : LongInt) : LongInt;
  Function PostControl(Code : SmallInt;Info : LongInt) : Bool;
  Procedure DispatchScroll(var Msg : TMessage); virtual;
  Procedure WMPaint(var Msg : TMessage); virtual wm_First + wm_Paint;
  Procedure Paint(PS : HPS;var Rect : RectL); virtual;
  Procedure WMHScroll(var Msg : TMessage); virtual wm_First + wm_HScroll;
  Procedure WMVScroll(var Msg : TMessage); virtual wm_First + wm_VScroll;
  Procedure WMCreate(var Msg : TMessage); virtual wm_First + wm_Create;
  Procedure SizeChanged(OldW,OldH : LongInt); virtual;
  Procedure PositionChanged(OldX,OldY : LongInt); virtual;
  Procedure WMSize(var Msg : TMessage); virtual wm_First + wm_Size;
  Procedure WMButton1Down(var Msg : TMessage); virtual wm_First + wm_Button1Down;
  Procedure WMWindowPosChanged(var Msg : TMessage); virtual wm_First + wm_WindowPosChanged;
 end;

 PObjectWindow = ^TObjectWindow;
 TObjectWindow = object(TWindow)
  Constructor Init(aTitle : PChar);
  Constructor InitResource(ResourceID : LongInt);
  Function GetClassName : PChar; virtual;
  Procedure EnableObjectWindow;
  Procedure DisableObjectWindow;
 end;

 PSwpArray = ^TSwpArray;
 TSwpArray = array[0..MaxLongInt div SizeOf(Swp) -1]of Swp;

 PFrameControl = ^TFrameControl;
 TFrameControl = object(TWindow)
  Constructor Init(aParent : PWindowsObject;aTitle : PChar);
  Procedure EnableFrameControl;
  Procedure DisableFrameControl;
  Procedure InitFlags; virtual;
  Procedure SetupWindow; virtual;
  Function Format(Param : Pointer;Items : SmallWord;Client,Control : PSwp;ClientRect : PRectL) : Bool; virtual;
  Function CalcFrameRect(Rect : PRectL;IsFrame : Bool) : Bool; virtual;
  Function GetX : LongInt;
  Function GetY : LongInt;
  Function GetMinHeight : LongInt; virtual;
  Function GetMinWidth : LongInt; virtual;
  Function ShowWindow(aShow : Bool) : Bool;
  Procedure UpdateFrame; virtual;
  Procedure WMDestroy(var Msg : TMessage); virtual wm_First + wm_Destroy;
  Procedure WMCalcFrameRect(var Msg : TMessage); virtual wm_First + wm_CalcFrameRect;
 end;

 PScroller = ^TScroller;

 TFrameWindow = object(TWindow)
  ClientWnd : PWindow;
  flCreate : LongInt;
  Scroller : PScroller;
  Controls : LongInt;
  Constructor Init(aParent : PWindowsObject;aTitle : PChar);
  Destructor Done; virtual;
  Constructor Load(var S : TStream);
  Procedure Store(var S : TStream);
  Procedure EnableFrame;
  Procedure DisableFrame;
  Procedure EnablePaintClientLast;
  Procedure DisablePaintClientLast;
  Procedure InitClientWindow; virtual;
  Function GetClient : PWindow; virtual;
  Function Create : Bool; virtual;
  Procedure SetupWindow; virtual;
  Function GetClassName : PChar; virtual;
  Procedure AddChild(aChild : PWindowsObject); virtual;
  Procedure RemoveChild(aChild : PWindowsObject); virtual;
  Procedure Focus; virtual;
  Procedure SetCaption(aTitle : PChar); virtual;
  Function Activate : Bool;
  Function UpdateFrame(flCreateFlags : LongInt) : Bool; virtual;
  Procedure CMHelpIndex(var Msg : TMessage); virtual cm_First + cm_HelpIndex;
  Procedure CMHelpGeneral(var Msg : TMessage); virtual cm_First + cm_HelpGeneral;
  Procedure CMHelpUsage(var Msg : TMessage); virtual cm_First + cm_HelpUsage;
  Procedure CMHelpKeys(var Msg : TMessage); virtual cm_First + cm_HelpKeys;
  Procedure WMPaint(var Msg : TMessage); virtual wm_First + wm_Paint;
  Procedure WMHScroll(var Msg : TMessage); virtual wm_First + wm_HScroll;
  Procedure WMVScroll(var Msg : TMessage); virtual wm_First + wm_VScroll;
  Procedure WMActivate(var Msg : TMessage); virtual wm_First + wm_Activate;
  Procedure SizeChanged(OldW,OldH : LongInt); virtual;
  Procedure WMAdjustFramePos(var Msg : TMessage); virtual wm_First + wm_AdjustFramePos;
  Procedure WMWindowPosChanged(var Msg : TMessage); virtual wm_First + wm_WindowPosChanged;
  Procedure WMQueryFrameCtlCount(var Msg : TMessage); virtual wm_First + wm_QueryFrameCtlCount;
  Procedure WMFormatFrame(var Msg : TMessage); virtual wm_First + wm_FormatFrame;
  Procedure WMQueryTrackInfo(var Msg : TMessage); virtual wm_First + wm_QueryTrackInfo;
  Procedure WMCalcFrameRect(var Msg : TMessage); virtual wm_First + wm_CalcFrameRect;
  Procedure WMSysCommand(var Msg : TMessage); virtual wm_First + wm_SysCommand;
  //Note: WM_CalcValidRects handling was removed (cvr_Redraw was always returned)
 end;

 { MDI objects }

 PMenu = ^TMenu;
 PPopupMenu = ^TPopupMenu;

 PMDIWindow = ^TMDIWindow;
 TMDIWindow = object(TFrameWindow)
  ChildMenuPos : LongInt;
  Menu : PMenu;
  CheckedMenuID : LongInt;
  LastPos : LongInt;
  MDIMode : LongInt;
  ChildSizeRatio : LongInt;
  StoreZOrder : Bool;
  WinMDI : Bool;
  UseShadow : Bool;
  XShadow : LongInt;
  YShadow : LongInt;
  Popup : PPopupMenu;
  PopupOpen : Bool;
  Constructor Init(aParent : PWindowsObject;aTitle : PChar);
  Destructor Done; virtual;
  Constructor Load(var S : TStream);
  Procedure Store(var S : TStream);
  Procedure EnableMDIAutoSize;
  Procedure DisableMDIAutoSize;
  Procedure EnableMDIArrangeTop;
  Procedure DisableMDIArrangeTop;
  Procedure EnableMDIArrangeRight;
  Procedure DisableMDIArrangeRight;
  Procedure SetupWindow; virtual;
  Procedure SaveWindow; virtual;
  Procedure InitClientWindow; virtual;
  Procedure AddMenu(MDIChildren : LongInt;aWindow : PWindow);
  Procedure ClearMenu;
  Procedure UpdateMenu;
  Procedure CreatePopup;  virtual;
  Procedure DestroyPopup; virtual;
  Procedure OpenPopup(MDIChildren : LongInt);
  Function GetFocusChild : PFrameWindow;
  Function GetMenu : PMenu;
  Function GetChildSizeRatio : LongInt;
  Function SetChildSizeRatio(aRatio : LongInt) : LongInt;
  Function GetStoreZOrder : Bool;
  Function SetStoreZOrder(aStoreZOrder : Bool) : Bool;
  Procedure EnableWinMDI;
  Procedure DisableWinMDI;
  Function GetWinMDI : Bool;
  Function SetWinMDI(aWinMDI : Bool) : Bool;
  Procedure EnableShadow;
  Procedure DisableShadow;
  Function GetUseShadow : Bool;
  Function SetUseShadow(aUseShadow : Bool) : Bool;
  Function GetXShadow : LongInt;
  Function SetXShadow(anXShadow : LongInt) : LongInt;
  Function GetYShadow : LongInt;
  Function SetYShadow(anYShadow : LongInt) : LongInt;
  Procedure GetShadow(var anXShadow,anYShadow : LongInt);
  Procedure SetShadow(anXShadow,anYShadow : LongInt);
  Function GetPopup : PPopupMenu;
  Function GetPopupOpen : Bool;
  Procedure ChildNrChanged(aChildNr : LongInt); virtual;
  Function InitChild : PFrameWindow; virtual;
  Procedure CheckTitle(Window : PFrameWindow;var Title : PChar); virtual;
  Function CreateChild(aChild : PFrameWindow) : PFrameWindow; virtual;
  Procedure CMCreateChild(var Msg : TMessage); virtual cm_First + cm_CreateChild;
  Procedure CMTileChildren(var Msg : TMessage); virtual cm_First + cm_TileChildren;
  Procedure CMCascadeChildren(var Msg : TMessage); virtual cm_First + cm_CascadeChildren;
  Procedure CMArrangeIcons(var Msg : TMessage); virtual cm_First + cm_ArrangeIcons;
  Procedure CMCloseChildren(var Msg : TMessage); virtual cm_First + cm_CloseChildren;
  Procedure CMMinimizeChildren(var Msg : TMessage); virtual cm_First + cm_MinimizeChildren;
  Procedure CMMaximizeChildren(var Msg : TMessage); virtual cm_First + cm_MaximizeChildren;
  Procedure CMRestoreChildren(var Msg : TMessage); virtual cm_First + cm_RestoreChildren;
  Procedure CMHorizontal(var Msg : TMessage); virtual cm_First + cm_Horizontal;
  Procedure CMVertical(var Msg : TMessage); virtual cm_First + cm_Vertical;
  Procedure CMMDIMore(var Msg : TMessage); virtual cm_First + cm_MDIMore;
  Procedure WMInitMenu(var Msg : TMessage); virtual wm_First + wm_InitMenu;
  Procedure WMMenuEnd(var Msg : TMessage); virtual wm_First + wm_MenuEnd;
  Procedure WMMenuSelect(var Msg : TMessage); virtual wm_First + wm_MenuSelect;
  Procedure WMCommand(var Msg : TMessage); virtual wm_First + wm_Command;
  Procedure CMMDIClose(var Msg : TMessage); virtual cm_First + cm_MDIClose;
  Procedure CMMDIRestore(var Msg : TMessage); virtual cm_First + cm_MDIRestore;
  Procedure CMMDINext(var Msg : TMessage); virtual cm_First + cm_MDINext;
  Procedure CMMDIMove(var Msg : TMessage); virtual cm_First + cm_MDIMove;
  Procedure CMMDISize(var Msg : TMessage); virtual cm_First + cm_MDISize;
  Procedure CMMDIMinimize(var Msg : TMessage); virtual cm_First + cm_MDIMinimize;
  Procedure CMMDIMaximize(var Msg : TMessage); virtual cm_First + cm_MDIMaximize;
  Procedure CMMDIHide(var Msg : TMessage); virtual cm_First + cm_MDIHide;
 end;

 PMDIClient = ^TMDIClient;
 TMDIClient = object(TWindow)
  MDIChildren : LongInt;
  MDIFocusChild : PFrameWindow;
  SX,SY,SW,SH : LongInt;
  MaxMenu : Bool;
  InMaxMenu : Bool;
  SysData : Pointer;
  SizeData : Pointer;
  MaxMenuOpen : Bool;
  OldMenuStyle : LongInt;
  InCloseChildren : Bool;
  Constructor Init(aParent : PWindowsObject;aTitle : PChar);
  Destructor Done; virtual;
  Constructor Load(var S : TStream);
  Procedure Store(var S : TStream);
  Procedure DefChildProc(var Msg : TMessage); virtual;
  Function GetClassName : PChar; virtual;
  Procedure CreateChildren; virtual;
  Procedure PutChildren(var S : TStream); virtual;
  Procedure RemoveChild(aChild : PWindowsObject); virtual;
  Function SetMDIFocusChild(aChild : PFrameWindow) : PFrameWindow; virtual;
  Function DrawAllShadows(PS : HPS) : Bool; virtual;
  Procedure Paint(PS : HPS;var Rect : RectL); virtual;
  Function CountNotMinimized : LongInt;
  Function CountMinimized : LongInt;
  Function CountRestored : LongInt;
  Function CountMaximized : LongInt;
  Procedure TileChildren(Forced : Bool); virtual;
  Procedure CascadeChildren(Forced : Bool); virtual;
  Procedure ArrangeIcons; virtual;
  Function CloseChildren : Bool; virtual;
  Procedure MinimizeChildren; virtual;
  Procedure MaximizeChildren; virtual;
  Procedure RestoreChildren; virtual;
  Procedure Horizontal(Forced : Bool); virtual;
  Procedure Vertical(Forced : Bool); virtual;
  Procedure UpdateSize(Forced : Bool); virtual;
  Procedure SendSysCommand(Cmd : LongInt); virtual;
  Procedure SendCommand(Cmd : LongInt); virtual;
  Procedure CloseChild; virtual;
  Procedure RestoreChild; virtual;
  Procedure NextChild; virtual;
  Procedure MoveChild; virtual;
  Procedure SizeChild; virtual;
  Procedure MinimizeChild; virtual;
  Procedure MaximizeChild; virtual;
  Procedure HideChild; virtual;
  Procedure InitMenu(var Msg : TMessage); virtual;
  Procedure MenuEnd(var Msg : TMessage); virtual;
  Procedure MenuSelect(var Msg : TMessage); virtual;
  Procedure ClearShadow(Window : PFrameWindow); virtual;
  Procedure DrawShadow(PS : HPS;Window : PFrameWindow;Clear : Bool); virtual;
  Procedure InitAdjustWindow(Window : PFrameWindow;var Msg : TMessage); virtual;
  Procedure EndAdjustWindow(Window : PFrameWindow;var Msg : TMessage); virtual;
  Procedure RemoveMaxMenu; virtual;
  Procedure CreateMaxMenu(Window : PFrameWindow;NewSwp : PSwp); virtual;
  Procedure ChildMinimized(aChild : PFrameWindow); virtual;
  Procedure ChildRestored(aChild : PFrameWindow); virtual;
  Procedure ChildMaximized(aChild : PFrameWindow); virtual;
  Procedure InitAdjustFrame(Window : PFrameWindow;var Msg : TMessage); virtual;
  Procedure EndAdjustFrame(Window : PFrameWindow;var Msg : TMessage); virtual;
  Procedure SizeChanged(OldW,OldH : LongInt); virtual;
  Procedure WMChord(var Msg : TMessage); virtual wm_First + wm_Chord;
  Procedure WMContextMenu(var Msg : TMessage); virtual wm_First + wm_ContextMenu;
 end;

 { Frame control interfaces }

 PFrameObject = ^TFrameObject;
 TFrameObject = object(TObject)
  Window : PFrameWindow;
  Constructor Init(TheWindow : PFrameWindow);
  Constructor Load(var S : TStream);
  Procedure Store(var S : TStream);
 end;

 TScroller = object(TFrameObject)
  HWindowHorz : HWnd;
  HWindowVert : HWnd;
  XPos,YPos : LongInt;
  XUnit,YUnit : SmallInt;
  XRange,YRange : LongInt;
  XLine,YLine : SmallInt;
  XPage,YPage : SmallInt;
  AutoMode : Bool;
  TrackMode : Bool;
  AutoOrg : Bool;
  HasHScrollBar : Bool;
  HasVScrollBar : Bool;
  ScrollFlags : LongInt;
  Constructor Init(TheWindow : PFrameWindow;TheXUnit,TheYUnit : SmallInt;TheXRange,TheYRange : LongInt);
  Destructor Done; virtual;
  Constructor Load(var S : TStream);
  Procedure Store(var S : TStream);
  Procedure InitScroller; virtual;
  Procedure SetUnits(TheXUnit,TheYUnit : LongInt);
  Procedure SetPageSize; virtual;
  Procedure SetSBarRange; virtual;
  Procedure SetRange(TheXRange,TheYRange : LongInt);
  Function GetHPos : SmallInt;
  Function GetVPos : SmallInt;
  Function GetXPos : LongInt;
  Function GetYPos : LongInt;
  Function SetHPos(aPos : SmallInt) : Bool;
  Function SetVPos(aPos : SmallInt) : Bool;
  Function SetXPos(aPos : LongInt) : Bool;
  Function SetYPos(aPos : LongInt) : Bool;
  Procedure ScrollHTo(X : SmallInt);
  Procedure ScrollVTo(Y : SmallInt);
  Procedure ScrollTo(X,Y : LongInt);
  Procedure ScrollHBy(Dx : SmallInt);
  Procedure ScrollVBy(Dy : SmallInt);
  Procedure ScrollBy(Dx,Dy : LongInt);
  Procedure HScroll(ScrollRequest,ThumbPos : SmallInt); virtual;
  Procedure VScroll(ScrollRequest,ThumbPos : SmallInt); virtual;
  Function IsVisibleRect(X,Y : LongInt;XExt,YExt : SmallInt) : Bool;
  Function GetHRange : LongInt;
  Function GetVRange : LongInt;
  Procedure EnableHScroller;
  Procedure EnableVScroller;
  Procedure DisableHScroller;
  Procedure DisableVScroller;
  Procedure BeginView(PS : HPS;var Rect : RectL); virtual;
  Procedure SetHLinePage(aLine,aPage : SmallInt);
  Procedure SetVLinePage(aLine,aPage : SmallInt);
  Procedure AutoLinePage;
  Procedure AutoScroll; virtual;
 end;

 TMenu = object(TFrameObject)
  HMenu,HMainMenu : HWnd;
  OldPosList : Pointer;
  Constructor Init(TheWindow : PFrameWindow);
  Constructor InitHandle(Menu : HWnd);
  Constructor InitResource(TheWindow : PWindowsObject;ID : LongInt);
  Constructor Load(var S : TStream);
  Destructor Done; virtual;
  Procedure InitMenu; virtual;
  Procedure InitSysMenu; virtual;
  Function Delete(ID : SmallWord;IncludeSub : Bool) : SmallInt;
  Function AtDelete(Index : SmallInt) : SmallInt;
  Procedure DeleteAll;
  Function Remove(ID : SmallWord;IncludeSub : Bool) : SmallInt;
  Function AtRemove(Index : SmallInt) : SmallInt;
  Procedure RemoveAll;
  Function Insert(Item : PMenuItem;aText : PChar) : SmallInt;
  Function GetID(Index : SmallInt) : SmallWord;
  Function GetPos(ID : SmallWord;IncludeSub : Bool) : SmallInt;
  Function GetMenu(ID : SmallWord;IncludeSub : Bool;Item : PMenuItem) : Bool;
  Function SetMenu(IncludeSub : Bool;Item : PMenuItem) : Bool;
  Function GetSubMenu(ID : SmallWord) : HWnd;
  Procedure FreeOldPosList;
  Procedure AddToOldPosList(OldPos : HWnd);
  Function GetLastPos : HWnd;
  Function GoToSubMenu(ID : SmallWord) : Bool;
  Function GoAtSubMenu(Index : SmallInt) : Bool;
  Function GoBack : HWnd;
  Function GoToRoot : HWnd;
  Function SetMenuHandle(Menu : HWnd) : HWnd;
  Function AddText(ID : SmallWord;aText : PChar) : SmallInt;
  Function InsertText(ID : SmallWord;Index : SmallInt;aText : PChar) : SmallInt;
  Function AddSeparator(ID : SmallWord) : SmallInt;
  Function InsertSeparator(ID : SmallWord;Index : SmallInt) : SmallInt;
  Function GetCount : SmallInt;
  Function GetAttribute(ID : SmallWord;IncludeSub : Bool;aMask : SmallWord) : SmallWord;
  Function SetAttribute(ID : SmallWord;IncludeSub : Bool;aMask,aData : SmallWord) : Bool;
  Function Check(ID : SmallWord) : Bool;
  Function UnCheck(ID : SmallWord) : Bool;
  Function Enable(ID : SmallWord) : Bool;
  Function Disable(ID : SmallWord) : Bool;
  Function StartMenuMode(ShowSubMenu,ResumeMenu : Bool) : Bool;
  Function EndMenuMode(Dismiss : Bool) : LongInt;
  Function IsIDValid(ID : SmallWord;IncludeSub : Bool) : Bool;
  Function GetDefaultID : LongInt;
  Function SetDefaultID(ID : LongInt) : Bool;
  Function GetText(ID : SmallWord;MaxCount : SmallInt;Buffer : PChar) : SmallInt;
  Function SetText(ID : SmallWord;Buffer : PChar) : Bool;
  Function GetTextLength(ID : SmallWord) : SmallInt;
  Function GetSelID(IncludeSub : Bool) : SmallInt;
  Function Select(ID : SmallWord;IncludeSub,Dismiss : Bool) : Bool;
  Function SetHandle(ID : SmallWord;Handle : LongInt) : Bool;
  Function GetRect(ID : SmallWord;IncludeSub : Bool;Rect : PRectl) : Bool;
  Function SetConditional(ID,DefaultID : SmallWord) : Bool;
  Function SetConditionalAt(Pos,DefaultID : SmallWord) : Bool;
  Function CreatePopup(Item,Flags : LongInt) : Bool;
  Function DestroyMenu : Bool;
  Function GetHeight : LongInt;
  Function GetWidth : LongInt;
  Function GetX : LongInt;
  Function GetY : LongInt;
 end;

 TPopupMenu = object(TMenu)
  Constructor Init(TheWindow : PWindowsObject;anID,aStyle : LongInt);
  Destructor Done; virtual;
 end;

 PTitleBar = ^TTitleBar;
 TTitleBar = object(TFrameObject)
  HTitleBar : HWnd;
  Constructor Init(TheWindow : PFrameWindow);
  Constructor Load(var S : TStream);
  Procedure InitTitleBar; virtual;
  Function GetHilite : Bool;
  Function SetHilite(SwitchOn : Bool) : Bool;
 end;

 { OS/2 2.11 controls }

 PControl = ^TControl;
 TControl = object(TWindow)
  Constructor Init(aParent : PWindowsObject;anID : LongInt;aTitle : PChar;X,Y,W,H : LongInt);
  Constructor InitResource(aParent : PWindowsObject;ResourceID : LongInt);
  Function Register : Bool; virtual;
  Function GetClassName : PChar; virtual;
  Procedure SetupWindow; virtual;
  Procedure WMPaint(var Msg : TMessage); virtual wm_First + wm_Paint;
 end;

 PButton = ^TButton;
 TButton = object(TControl)
  Constructor Init(aParent : PWindowsObject;anID : LongInt;aTitle : PChar;X,Y,W,H : LongInt;IsDefault : Bool);
  Constructor InitResource(aParent : PWindowsObject;ResourceID : LongInt);
  Function GetClassName : PChar; virtual;
  Function SetDefault(SwitchOn : Bool) : Bool;
  Function GetHilite : Bool;
  Function SetHilite(SwitchOn : Bool) : Bool;
  Procedure Click(Up : Bool);
 end;

 PIconButton = ^TIconButton;
 TIconButton = object(TButton)
  Constructor Init(aParent : PWindowsObject;anID : LongInt;aTitle : PChar;X,Y,W,H : LongInt);
 end;

 PBitmapButton = ^TBitmapButton;
 TBitmapButton = object(TButton)
  Flat : Bool;
  Bmp : HBitmap;
  MouseIn : Bool;
  NoFocus : Bool;
  Highlighted : Bool;
  Bmp2ID : LongInt;
  Bmp2 : HBitmap;
  BitmapVisible : HBitmap;
  Constructor Init(aParent : PWindowsObject;anID : LongInt;aTitle : PChar;X,Y,W,H : LongInt;aFlat : Bool);
  Constructor InitResource(aParent : PWindowsObject;ResourceID : LongInt;aFlat : Bool);
  Destructor Done; virtual;
  Constructor Load(var S : TStream);
  Procedure Store(var S : TStream);
  Procedure EnableFlat;
  Procedure DisableFlat;
  Function GetFlat : Bool;
  Function SetFlat(aFlat : Bool) : Bool;
  Procedure EnableHighlight;
  Procedure DisableHighlight;
  Function GetHighlight : Bool;
  Function SetHighlight(SwitchOn : Bool) : Bool;
  Function GetBmp2ID : LongInt;
  Function SetBmp2ID(anID : LongInt) : LongInt;
  Procedure RepaintBitmap(PS : HPS;UseBmp2 : Bool);
  Procedure DrawRect2(PS : HPS;Enabled : Bool);
  Procedure DrawRect(Enabled : Bool);
  Procedure WMMouseEnter(var Msg : TMessage); virtual wm_First + wm_MouseEnter;
  Procedure WMMouseLeave(var Msg : TMessage); virtual wm_First + wm_MouseLeave;
  Procedure WMFocusChange(var Msg : TMessage); virtual wm_First + wm_SetFocus;
  Procedure LoadBitmap(PS : HPS);
  Procedure BNPaint(var Msg : TMessage); virtual nf_First + bn_Paint;
 end;

 PNotifyBitmapButton = ^TNotifyBitmapButton;
 TNotifyBitmapButton = object(TBitmapButton)
  TimerInterval : LongInt;
  TimerRunning : Bool;
  NotifyWindow : PWindowsObject;
  Btn1Down : Bool;
  Constructor Init(aParent : PWindowsObject;anID : LongInt;aTitle : PChar;X,Y,W,H : LongInt;aFlat : Bool;aNotifyWindow : PWindowsObject);
  Procedure StartPushTimer;
  Procedure StopPushTimer;
  Procedure PushNotify; virtual;
  Procedure ContextNotify; virtual;
  Procedure WMButton1Down(var Msg : TMessage); virtual wm_First + wm_Button1Down;
  Procedure WMButton1Up(var Msg : TMessage); virtual wm_First + wm_Button1Up;
  Procedure WMMouseMove(var Msg : TMessage); virtual wm_First + wm_MouseMove;
  Procedure WMContextMenu(var Msg : TMessage); virtual wm_First + wm_ContextMenu;
  Procedure WMTimer(var Msg : TMessage); virtual wm_First + wm_Timer;
 end;

 PTextButton = ^TTextButton;
 TTextButton = object(TButton)
  Flat : Bool;
  MouseIn : Bool;
  NoFocus : Bool;
  Highlighted : Bool;
  Constructor Init(aParent : PWindowsObject;anID : LongInt;aTitle : PChar;X,Y,W,H : LongInt;aFlat : Bool);
  Constructor InitResource(aParent : PWindowsObject;ResourceID : LongInt;aFlat : Bool);
  Constructor Load(var S : TStream);
  Procedure Store(var S : TStream);
  Procedure EnableFlat;
  Procedure DisableFlat; virtual;
  Function GetFlat : Bool;
  Function SetFlat(aFlat : Bool) : Bool; virtual;
  Procedure EnableHighlight;
  Procedure DisableHighlight;
  Function GetHighlight : Bool;
  Function SetHighlight(SwitchOn : Bool) : Bool;
  Procedure RepaintText(PS : HPS);
  Procedure DrawRect2(PS : HPS;Enabled : Bool);
  Procedure DrawRect(Enabled : Bool);
  Procedure WMMouseEnter(var Msg : TMessage); virtual wm_First + wm_MouseEnter;
  Procedure WMMouseLeave(var Msg : TMessage); virtual wm_First + wm_MouseLeave;
  Procedure WMFocusChange(var Msg : TMessage); virtual wm_First + wm_SetFocus;
  Procedure BNPaint(var Msg : TMessage); virtual nf_First + bn_Paint;
 end;

 PHelpButton = ^THelpButton;
 THelpButton = object(TButton)
  Constructor Init(aParent : PWindowsObject;anID : LongInt;aTitle : PChar;X,Y,W,H : LongInt);
 end;

 PBmpButton = ^TBmpButton;
 TBmpButton = object(TButton)
  BmpFocus,BmpDown,BmpNoFocus : HBitmap;
  Constructor Init(aParent : PWindowsObject;anID : LongInt;X,Y : LongInt);
  Destructor Done; virtual;
  Constructor Load(var S : TStream);
  Function LoadBitmaps : Bool;
  Procedure BNPaint(var Msg : TMessage); virtual nf_First + bn_Paint;
 end;

 PStatic = ^TStatic;
 TStatic = object(TControl)
  TextLen : LongInt;
  Constructor Init(aParent : PWindowsObject;anID : LongInt;aTitle : PChar;X,Y,W,H : LongInt;aTextLen : LongInt);
  Constructor InitResource(aParent : PWindowsObject;ResourceID : LongInt;aTextLen : LongInt);
  Constructor Load(var S : TStream);
  Procedure Store(var S : TStream);
  Function GetClassName : PChar; virtual;
  Function GetText(aTextString : PChar;MaxChars : LongInt) : LongInt;
  Function SetText(aTextString : PChar) : Bool;
  Function GetTextLen : LongInt; virtual;
  Function Clear : Bool;
  Function GetHandle : HBitmap;
  Function SetHandle(aHandle : HBitmap) : HBitmap;
  Function Transfer(DataPtr : Pointer;TransferFlag : LongInt) : LongInt; virtual;
 end;

 PGroupBox = ^TGroupBox;
 TGroupBox = object(TControl)
  NotifyParent : Bool;
  Constructor Init(aParent : PWindowsObject;anID : LongInt;aTitle : PChar;X,Y,W,H : LongInt);
  Constructor InitResource(aParent : PWindowsObject;ResourceID : LongInt);
  Constructor Load(var S : TStream);
  Procedure Store(var S : TStream);
  Function GetClassName : PChar; virtual;
  Procedure SelectionChanged(ControlID : SmallWord); virtual;
 end;

 PCheckBox = ^TCheckBox;
 TCheckBox = object(TButton)
  Group : PGroupBox;
  Constructor Init(aParent : PWindowsObject;anID : LongInt;aTitle : PChar;X,Y,W,H : LongInt;aGroup : PGroupBox);
  Constructor InitResource(aParent : PWindowsObject;ResourceID : LongInt);
  Constructor Load(var S : TStream);
  Procedure Store(var S : TStream);
  Function Check : SmallWord;
  Function Uncheck : SmallWord;
  Function Toggle : SmallWord; virtual;
  Function GetCheck : SmallWord;
  Function SetCheck(CheckFlag : SmallWord) : SmallWord; virtual;
  Function GetCheckIndex : SmallInt;
  Function Transfer(DataPtr : Pointer;TransferFlag : LongInt) : LongInt; virtual;
  Procedure BNClicked(var Msg : TMessage); virtual nf_First + bn_Clicked;
 end;

 PRadioButton = ^TRadioButton;
 TRadioButton = object(TCheckBox)
  Constructor Init(aParent : PWindowsObject;anID : LongInt;aTitle : PChar;X,Y,W,H : LongInt;aGroup : PGroupBox);
 end;

 P3State = ^T3State;
 T3State = object(TCheckBox)
  Constructor Init(aParent : PWindowsObject;anID : LongInt;aTitle : PChar;X,Y,W,H : LongInt;aGroup : PGroupBox);
  Function Gray : SmallWord;
  Function Toggle : SmallWord; virtual;
 end;

 PEntryField = ^TEntryField;
 TEntryField = object(TStatic)
  Validator : PValidator;
  Constructor Init(aParent : PWindowsObject;anID : LongInt;aTitle : PChar;X,Y,W,H : LongInt;aTextLen : SmallInt);
  Constructor InitResource(aParent : PWindowsObject;ResourceID : LongInt;aTextLen : SmallInt);
  Destructor Done; virtual;
  Constructor Load(var S : TStream);
  Procedure Store(var S : TStream);
  Procedure SetupWindow; virtual;
  Function GetClassName : PChar; virtual;
  Function CanClose : Bool; virtual;
  Function Delete : Bool;
  Function Copy : Bool;
  Function Cut : Bool;
  Function Paste : Bool;
  Function IsModified : Bool;
  Function GetFirstChar : SmallInt;
  Function SetFirstChar(anOffset : SmallInt) : Bool;
  Procedure EnableReadOnly;
  Procedure DisableReadOnly;
  Function GetReadOnly : Bool;
  Function SetReadOnly(aReadOnly : Bool) : Bool;
  Function IsSelected : Bool;
  Procedure GetSelection(var StartPos,EndPos : SmallInt);
  Function SetSelection(StartPos,EndPos : SmallInt) : Bool;
  Function SetInsertMode(SwitchOn : Bool) : Bool;
  Function SetTextLimit(aLimit : SmallInt) : Bool;
  Procedure GetSubText(aTextString : PChar;StartPos,EndPos : SmallInt);
  Function IsValid(ReportError : Bool) : Bool;
  Procedure SetValidator(aValid : PValidator);
  Function Transfer(DataPtr : Pointer;TransferFlag : LongInt) : LongInt; virtual;
  Function SelectAll : Bool;
  Procedure CMCut(var Msg : TMessage); virtual cm_First + cm_Cut;
  Procedure CMCopy(var Msg : TMessage); virtual cm_First + cm_Copy;
  Procedure CMPaste(var Msg : TMessage); virtual cm_First + cm_Paste;
  Procedure CMDelete(var Msg : TMessage); virtual cm_First + cm_Delete;
  Procedure CMClear(var Msg : TMessage); virtual cm_First + cm_Clear;
  Procedure CMSelectAll(var Msg : TMessage); virtual cm_First + cm_SelectAll;
  Procedure WMChar(var Msg : TMessage); virtual wm_First + wm_Char;
 end;

 PDropEntryField = ^TDropEntryField;
 TDropEntryField = object(TEntryField)
  Procedure DMDragOver(var Msg : TMessage); virtual wm_First + dm_DragOver;
  Procedure DMDrop(var Msg : TMessage); virtual wm_First + dm_Drop;
 end;

 PMLE = ^TMLE;
 TMLE = object(TStatic)
  Validator : PValidator;
  Constructor Init(aParent : PWindowsObject;anID : LongInt;aTitle : PChar;X,Y,W,H : LongInt;aTextLen : LongInt);
  Constructor Load(var S : TStream);
  Procedure Store(var S : TStream);
  Procedure SetupWindow; virtual;
  Function GetClassName : PChar; virtual;
  Function Delete : LongInt;
  Function Copy : LongInt;
  Function Cut : LongInt;
  Function Paste : LongInt;
  Function GetLineIndex(LineNumber : LongInt) : IPT;
  Function DeleteText(StartPos : IPT;Chars : LongInt) : LongInt;
  Function DisableRefresh : Bool;
  Function EnableRefresh : Bool;
  Function GetImportExport(var aBuffer : PChar;aSize : PLongInt) : LongInt;
  Function SetImportExport(aBuffer : PChar;aSize : LongInt) : Bool;
  Function Export(StartPos : PIPT;Chars : PLongInt) : LongInt;
  Function Import(StartPos : PIPT;Chars : LongInt) : LongInt;
  Function SetFormat(aFormat : SmallWord) : SmallWord;
  Function Insert(aTextString : PChar) : LongInt;
  Function GetLineFromPos(CharPos : IPT) : LongInt;
  Function GetBackColor : LongInt;
  Function SetBackColor(aColor : LongInt) : LongInt;
  Function IsModified : Bool;
  Function SetModified(Modified : Bool) : Bool;
  Procedure ClearModify;
  Function GetFirstChar : IPT;
  Function SetFirstChar(anOffset : IPT) : Bool;
  Function GetFont(aFont : PFAttrs) : Bool;
  Function SetFont(aFont : FAttrs) : Bool;
  Function GetFormatLineLength(StartPos : IPT) : IPT;
  Function GetFormatTextLength(StartPos : IPT;Chars : LongInt) : LongInt;
  Function GetFormatRect(aRect : PPointL;flFlags : LongInt) : LongInt;
  Function SetFormatRect(aRect : PointL;flFlags : LongInt) : Bool;
  Function GetNumLines : LongInt;
  Function GetLineLength(StartPos : IPT) : IPT;
  Procedure EnableReadOnly;
  Procedure DisableReadOnly;
  Function GetReadOnly : Bool;
  Function SetReadOnly(aReadOnly : Bool) : Bool;
  Function GetSelection(SelMode : LongInt) : IPT;
  Function SetSelection(StartPos,EndPos : IPT) : Bool;
  Function GetSelText(aBuffer : PChar) : LongInt;
  Function GetTabStop : PIX;
  Function SetTabStop(aTabStop : PIX) : PIX;
  Function GetTextColor : LongInt;
  Function SetTextColor(aColor : LongInt) : LongInt;
  Function GetTextLen : LongInt; virtual;
  Function GetTextLimit : LongInt;
  Function SetTextLimit(aLimit : LongInt) : LongInt;
  Function GetUndo : LongInt;
  Function CanUndo: Bool;
  Function Undo : Bool;
  Function ResetUndo : SmallWord;
  Function CanPaste : Bool;
  Function CanDelete : Bool;
  Function CanCopy : Bool;
  Function CanCut : Bool;
  Function CanClear : Bool;
  Function GetWrap : Bool;
  Function SetWrap(aWrap : Bool) : Bool;
  Function Search(aStyle : LongInt;SearchData : PMLE_SearchData) : Bool;
  Function GetLine(aTextString : PChar;StrSize,LineNumber : LongInt) : Bool;
  Function GetSubText(aTextString : PChar;StartPos,EndPos : IPT) : Bool;
  Function DeleteSubText(StartPos,EndPos : LongInt) : Bool;
  Function DeleteLine(LineNumber : LongInt) : Bool;
  Function DeleteSelection : Bool;
  Procedure Scroll(HorizontalUnit,VerticalUnit : LongInt);
  Function Transfer(DataPtr : Pointer;TransferFlag : LongInt) : LongInt; virtual;
  Function ChangeFont : Bool;
  Function SelectAll : Bool;
  Procedure CMCut(var Msg : TMessage); virtual cm_First + cm_Cut;
  Procedure CMCopy(var Msg : TMessage); virtual cm_First + cm_Copy;
  Procedure CMPaste(var Msg : TMessage); virtual cm_First + cm_Paste;
  Procedure CMDelete(var Msg : TMessage); virtual cm_First + cm_Delete;
  Procedure CMClear(var Msg : TMessage); virtual cm_First + cm_Clear;
  Procedure CMUndo(var Msg : TMessage); virtual cm_First + cm_Undo;
  Procedure CMSelectAll(var Msg : TMessage); virtual cm_First + cm_SelectAll;
  Procedure WMBeginSelect(var Msg : TMessage); virtual wm_First + wm_BeginSelect;
  Procedure WMEndSelect(var Msg : TMessage); virtual wm_First + wm_EndSelect;
  Procedure WMButton1Down(var Msg : TMessage); virtual wm_First + wm_Button1Down;
  Procedure WMButton1DblClk(var Msg : TMessage); virtual wm_First + wm_Button1DblClk;
  Procedure WMButton1Up(var Msg : TMessage); virtual wm_First + wm_Button1Up;
  Procedure MLMCut(var Msg : TMessage); virtual wm_First + mlm_Cut;
  Procedure MLMCopy(var Msg : TMessage); virtual wm_First + mlm_Copy;
  Procedure MLMPaste(var Msg : TMessage); virtual wm_First + mlm_Paste;
  Procedure WMChar(var Msg : TMessage); virtual wm_First + wm_Char;
 end;

 PIcon = ^TIcon;
 TIcon = object(TStatic)
  Constructor Init(aParent : PWindowsObject;anID : LongInt;aTitle : PChar;X,Y,W,H : LongInt);
  Function GetBitmap : HBitmap;
  Function SetBitmap(aBitmap : HBitmap) : HBitmap;
 end;

 PSysIcon = ^TSysIcon;
 TSysIcon = object(TIcon)
  Constructor Init(aParent : PWindowsObject;anID : LongInt;aTitle : PChar;X,Y,W,H : LongInt);
 end;

 PBitmap = ^TBitmap;
 TBitmap = object(TIcon)
  Constructor Init(aParent : PWindowsObject;anID : LongInt;aTitle : PChar;X,Y,W,H : LongInt);
 end;

 PMultiSelRec = ^TMultiSelRec;
 TMultiSelRec = record
  Count : SmallInt;
  Selections : array[0..32760] of SmallInt;
 end;

 PListBox = ^TListBox;
 TListBox = object(TControl)
  AddPos : LongInt;
  Constructor Init(aParent : PWindowsObject;anID : LongInt;X,Y,W,H : LongInt);
  Constructor InitResource(aParent : PWindowsObject;ResourceID : LongInt);
  Constructor Load(var S : TStream);
  Procedure Store(var S : TStream);
  Function GetClassName : PChar; virtual;
  Procedure SetAddPos(aPos : LongInt);
  Function GetAddPos : LongInt;
  Function AddString(aString : PChar) : LongInt;
  Function InsertString(aString : PChar;Index : SmallInt) : SmallInt;
  Function InsertMulti(Strings : Pointer;Count : LongInt;Index : SmallInt) : LongInt;
  Function DeleteString(Index : SmallInt) : SmallInt;
  Function ClearList : Bool;
  Function GetCount : SmallInt;
  Function GetString(aString : PChar;Index,MaxChars : SmallInt) : SmallInt;
  Function SetString(aString : PChar;Index : SmallInt) : Bool;
  Function GetStringLen(Index : SmallInt) : SmallInt;
  Function GetSelString(aString : PChar;MaxChars : SmallInt) : SmallInt;
  Function SetSelString(aString : PChar;Index : SmallInt) : Bool;
  Function GetSelIndex : SmallInt;
  Function GetSelIndexAt(Index : SmallInt) : SmallInt;
  Function SetSelIndex(Index : SmallInt) : Bool;
  Function SearchString(aString : PChar;Index : SmallInt) : SmallInt;
  Function GetHandle(Index : SmallInt) : LongInt;
  Function SetHandle(aHandle : LongInt;Index : SmallInt) : Bool;
  Function SetHeight(aHeight : LongInt) : Bool;
  Function GetTopIndex : LongInt;
  Function SetTopIndex(Index : LongInt) : Bool;
  Function SetWidth(Width : LongInt) : Bool;
  Function Transfer(DataPtr : Pointer;TransferFlag : LongInt) : LongInt; virtual;
 end;

 PComboBox = ^TComboBox;
 TComboBox = object(TListBox)
  TextLen : SmallInt;
  Validator : PValidator;
  Constructor Init(aParent : PWindowsObject;anID : LongInt;X,Y,W,H : LongInt;aStyle : LongInt;aTextLen : SmallInt);
  Constructor InitResource(aParent : PWindowsObject;ResourceID : LongInt;aTextLen : SmallInt);
  Destructor Done; virtual;
  Constructor Load(var S : TStream);
  Procedure Store(var S : TStream);
  Procedure SetupWindow; virtual;
  Function GetClassName : PChar; virtual;
  Function CanClose : Bool; virtual;
  Function ShowList : Bool;
  Function HideList : Bool;
  Function IsListShowing : Bool;
  Function Hilite(SwitchOn : Bool) : Bool;
  Function GetFirstChar : SmallInt;
  Function SetFirstChar(anOffset : SmallInt) : Bool;
  Procedure EnableReadOnly;
  Procedure DisableReadOnly;
  Function GetReadOnly : Bool;
  Function SetReadOnly(aReadOnly : Bool) : Bool;
  Function IsModified : Bool;
  Function GetText(aTextString : PChar;MaxChars : LongInt) : LongInt;
  Function SetText(aTextString : PChar) : Bool;
  Function GetTextLen : LongInt;
  Procedure GetEditSel(var StartPos,EndPos : SmallInt);
  Function SetEditSel(StartPos,EndPos : SmallInt) : Bool;
  Function SetTextLimit(aLimit : SmallInt) : Bool;
  Function SetInsertMode(SwitchOn : Bool) : Bool;
  Procedure GetSubText(aTextString : PChar;StartPos,EndPos : SmallInt);
  Function Clear : Bool;
  Function Delete : Bool;
  Function Copy : Bool;
  Function Cut : Bool;
  Function Paste : Bool;
  Function IsValid(ReportError : Bool) : Bool;
  Procedure SetValidator(aValid : PValidator);
  Function Transfer(DataPtr : Pointer;TransferFlag : LongInt) : LongInt; virtual;
  Function SelectAll : Bool;
  Procedure WMChar(var Msg : TMessage); virtual wm_First + wm_Char;
  Procedure CMCut(var Msg : TMessage); virtual cm_First + cm_Cut;
  Procedure CMCopy(var Msg : TMessage); virtual cm_First + cm_Copy;
  Procedure CMPaste(var Msg : TMessage); virtual cm_First + cm_Paste;
  Procedure CMDelete(var Msg : TMessage); virtual cm_First + cm_Delete;
  Procedure CMClear(var Msg : TMessage); virtual cm_First + cm_Clear;
  Procedure CMSelectAll(var Msg : TMessage); virtual cm_First + cm_SelectAll;
 end;

 PComboEntryField = ^TComboEntryField;
 TComboEntryField = object(TEntryField)
  Constructor Init(aParent : PWindowsObject;anID : LongInt;aTitle : PChar;X,Y,W,H : LongInt;aTextLen : SmallInt);
  Procedure WMChar(var Msg : TMessage); virtual wm_First + wm_Char;
  Procedure WMButton1DblClk(var Msg : TMessage); virtual wm_First + wm_Button1DblClk;
  Procedure WMPaint(var Msg : TMessage); virtual wm_First + wm_Paint;
 end;

 PComboListBox = ^TComboListBox;
 TComboListBox = object(TListBox)
  Visible : Bool;
  Constructor Init(aParent : PWindowsObject;anID : LongInt;X,Y,W,H : LongInt);
  Function GetHParent : HWnd; virtual;
  Function GetHOwner : HWnd; virtual;
  Procedure WMFocusChange(var Msg : TMessage); virtual wm_First + wm_FocusChange;
 end;

 PNewComboBox = ^TNewComboBox;
 TNewComboBox = object(TWindow)
  Entry : PComboEntryField;
  ListBox : PComboListBox;
  DownSize : PointL;
  DownBmp : HBitmap;
  ComboStyle : LongInt;
  ListShowing : Bool;
  ListHeight : LongInt;
  LBtnDown : Bool;
  SetupWindowDone : Bool;
  InBtn1Down : Bool;
  Constructor Init(aParent : PWindowsObject;anID : LongInt;aX,aY,aW,aH : LongInt;aStyle : LongInt;aTextLen : SmallInt;aListHeight : LongInt);
  Destructor Done; virtual;
  Procedure SetupWindow; virtual;
  Procedure DefCommandProc(var Msg : TMessage); virtual;
  Function GetClassName : PChar; virtual;
  Procedure Paint(PS : HPS;var Rect : RectL); virtual;
  Procedure Focus; virtual;
  Function ShowList : Bool;
  Function HideList : Bool;
  Function IsListShowing : Bool;
  //Entry
  Function GetFirstChar : SmallInt;
  Function SetFirstChar(anOffset : SmallInt) : Bool;
  Procedure EnableReadOnly;
  Procedure DisableReadOnly;
  Function GetReadOnly : Bool;
  Function SetReadOnly(aReadOnly : Bool) : Bool;
  Function IsModified : Bool;
  Function GetText(aTextString : PChar;MaxChars : LongInt) : LongInt;
  Function SetText(aTextString : PChar) : Bool;
  Function GetTextLen : LongInt;
  Procedure GetEditSel(var StartPos,EndPos : SmallInt);
  Function SetEditSel(StartPos,EndPos : SmallInt) : Bool;
  Function SetTextLimit(aLimit : SmallInt) : Bool;
  Function SetInsertMode(SwitchOn : Bool) : Bool;
  Procedure GetSubText(aTextString : PChar;StartPos,EndPos : SmallInt);
  Function Clear : Bool;
  Function Delete : Bool;
  Function Copy : Bool;
  Function Cut : Bool;
  Function Paste : Bool;
  Function IsValid(ReportError : Bool) : Bool;
  Procedure SetValidator(aValid : PValidator);
  Function SelectAll : Bool;
  //List
  Procedure SetAddPos(aPos : LongInt);
  Function GetAddPos : LongInt;
  Function AddString(aString : PChar) : LongInt;
  Function InsertString(aString : PChar;Index : SmallInt) : SmallInt;
  Function InsertMulti(Strings : Pointer;Count : LongInt;Index : SmallInt) : LongInt;
  Function DeleteString(Index : SmallInt) : SmallInt;
  Function ClearList : Bool;
  Function GetCount : SmallInt;
  Function GetString(aString : PChar;Index,MaxChars : SmallInt) : SmallInt;
  Function SetString(aString : PChar;Index : SmallInt) : Bool;
  Function GetStringLen(Index : SmallInt) : SmallInt;
  Function GetSelString(aString : PChar;MaxChars : SmallInt) : SmallInt;
  Function SetSelString(aString : PChar;Index : SmallInt) : Bool;
  Function GetSelIndex : SmallInt;
  Function GetSelIndexAt(Index : SmallInt) : SmallInt;
  Function SetSelIndex(Index : SmallInt) : Bool;
  Function SearchString(aString : PChar;Index : SmallInt) : SmallInt;
  Function GetHandle(Index : SmallInt) : LongInt;
  Function SetHandle(aHandle : LongInt;Index : SmallInt) : Bool;
  Function SetHeight(aHeight : LongInt) : Bool;
  Function GetTopIndex : LongInt;
  Function SetTopIndex(Index : LongInt) : Bool;
  Function SetWidth(Width : LongInt) : Bool;
  // Notifications
  Procedure EntryEnter;
  Procedure EntryUp;
  Procedure EntryDown;
  Procedure EntryPageUp;
  Procedure EntryPageDown;
  Procedure ListKillFocus;
  Procedure SizeChanged(OldW,OldH : LongInt); virtual;
  Procedure IDEntry(var Msg : TMessage); virtual id_First + id_NewComboEntry;
  Procedure IDListBox(var Msg : TMessage); virtual id_First + id_NewComboList;
  Procedure WMButton1Down(var Msg : TMessage); virtual wm_First + wm_Button1Down;
  Procedure WMButton1Up(var Msg : TMessage); virtual wm_First + wm_Button1Up;
  Procedure WMButton1DblClk(var Msg : TMessage); virtual wm_First + wm_Button1DblClk;
 end;

 PSlider = ^TSlider;
 TSlider = object(TControl)
  Data : SldcData;
  Constructor Init(aParent : PWindowsObject;anID : LongInt;X,Y,W,H,Increments,Spacing : LongInt;Scale1,IsHSlider : Bool);
  Constructor Load(var S : TStream);
  Procedure Store(var S : TStream);
  Function GetClassName : PChar; virtual;
  Function AddDetent(aPos : SmallWord) : LongInt;
  Function RemoveDetent(ID : LongInt) : Bool;
  Procedure GetDetentPos(ID : LongInt;var aPos,aLocation : SmallWord);
  Function GetScaleText(aLocation,aTextLen : SmallWord;Text : PChar) : SmallInt;
  Function SetScaleText(aLocation : SmallWord;Text : PChar) : Bool;
  Function GetSliderInfo(aType,aFormat : SmallWord) : LongInt;
  Function SetSliderInfo(aType,aFormat : SmallWord;aValue : LongInt) : Bool;
  Procedure GetTickPos(aLocation : SmallWord;var aX,aY : SmallWord);
  Function GetTickSize(aLocation : SmallWord) : SmallWord;
  Function SetTickSize(aLocation,aSize : SmallWord) : Bool;
 end;

 PScrollBarTransferRec = ^TScrollBarTransferRec;
 TScrollBarTransferRec = record
  LowValue : SmallInt;
  HighValue : SmallInt;
  Position : SmallInt;
 end;

 PScrollBar = ^TScrollBar;
 TScrollBar = object(TControl)
  LineMagnitude,PageMagnitude : SmallInt;
  Constructor Init(aParent : PWindowsObject;anID : LongInt;X,Y,W,H : LongInt;IsHScrollBar : Bool);
  Constructor InitResource(aParent : PWindowsObject;ResourceID : LongInt);
  Constructor Load(var S : TStream);
  Procedure Store(var S : TStream);
  Procedure SetupWindow; virtual;
  Function GetClassName : PChar; virtual;
  Procedure GetRange(var LoVal,HiVal : SmallInt);
  Function GetPosition : SmallInt;
  Function SetRange(LoVal,HiVal : SmallInt) : Bool;
  Procedure SetPositionCall(ThumbPos : LongInt); virtual;
  Function SetPosition(ThumbPos : SmallInt) : Bool;
  Function SetThumb(aVisible,anEntire : SmallInt) : Bool;
  Function DeltaPos(Delta : SmallInt) : SmallInt;
  Function GetLineMagnitude : SmallInt;
  Procedure SetLineMagnitude(aLineMagnitude : SmallInt);
  Function GetPageMagnitude : SmallInt;
  Procedure SetPageMagnitude(aPageMagnitude : SmallInt);
  Function Transfer(DataPtr : Pointer;TransferFlag : LongInt) : LongInt; virtual;
  Procedure SBLineUp(var Msg : TMessage); virtual nf_First + sb_LineUp;
  Procedure SBLineDown(var Msg : TMessage); virtual nf_First + sb_LineDown;
  Procedure SBPageUp(var Msg : TMessage); virtual nf_First + sb_PageUp;
  Procedure SBPageDown(var Msg : TMessage); virtual nf_First + sb_PageDown;
  Procedure SBSliderTrack(var Msg : TMessage); virtual nf_First + sb_SliderTrack;
  Procedure SBSliderPosition(var Msg : TMessage); virtual nf_First + sb_SliderPosition;
  Procedure SBEndScroll(var Msg : TMessage); virtual nf_First + sb_EndScroll;
 end;

 PNewSlider = ^TNewSlider;
 TNewSlider = object(TScrollBar)
  NewStyle : Bool;
  Invert : Bool;
  BtnDown : LongInt;
  LoValue,HiValue,Position : SmallInt;
  Visible,Entire : SmallInt;
  ColorMode : LongInt;
  DrawFrame : Bool;
  Horizontal : Bool;
  SwitchSide : Bool;
  Constructor Init(aParent : PWindowsObject;anID : LongInt;X,Y,W,H : LongInt;IsHScrollBar : Bool);
  Constructor InitResource(aParent : PWindowsObject;ResourceID : LongInt;IsHScrollBar : Bool);
  Function GetNewStyle : Bool;
  Function SetNewStyle(SwitchOn : Bool) : Bool;
  Procedure EnableNewStyle;
  Procedure DisableNewStyle;
  Procedure EnableSwitchSide;
  Procedure DisableSwitchSide;
  Function GetSwitchSide : Bool;
  Function SetSwitchSide(SwitchOn : Bool) : Bool;
  Function GetColorMode : LongInt;
  Function SetColorMode(aColorMode : LongInt) : LongInt;
  Function GetDrawFrame : Bool;
  Function SetDrawFrame(SwitchOn : Bool) : Bool;
  Procedure GetRange(var LoVal,HiVal : SmallInt);
  Function GetPosition : SmallInt;
  Function SetRange(LoVal,HiVal : SmallInt) : Bool;
  Function SetPosition(ThumbPos : SmallInt) : Bool;
  Function SetThumb(aVisible,anEntire : SmallInt) : Bool;
  Procedure InitColor(PS : HPS;var Color : LongInt);
  Procedure GetRectWColor(Rect : RectL;var Color : LongInt);
  Procedure GetRectHColor(Rect : RectL;var Color : LongInt);
  Procedure DrawValue(PS : HPS);
  Procedure Paint(PS : HPS;var Rect : RectL); virtual;
  Procedure WMPaint(var Msg : TMessage); virtual wm_First + wm_Paint;
  Procedure UpdatePosition(OldPos,NewPos : LongInt);
  Function Pos2Position(Pos : LongInt) : LongInt;
  Procedure ButtonDown(var Msg : TMessage);
  Procedure ButtonMove(var Msg : TMessage);
  Procedure ButtonUp(var Msg : TMessage);
  Procedure WMButton1Down(var Msg : TMessage); virtual wm_First + wm_Button1Down;
  Procedure WMButton2Down(var Msg : TMessage); virtual wm_First + wm_Button2Down;
  Procedure WMButton3Down(var Msg : TMessage); virtual wm_First + wm_Button3Down;
  Procedure WMButton1DblClk(var Msg : TMessage); virtual wm_First + wm_Button1DblClk;
  Procedure WMButton2DblClk(var Msg : TMessage); virtual wm_First + wm_Button2DblClk;
  Procedure WMButton3DblClk(var Msg : TMessage); virtual wm_First + wm_Button3DblClk;
  Procedure WMButton1Up(var Msg : TMessage); virtual wm_First + wm_Button1Up;
  Procedure WMButton2Up(var Msg : TMessage); virtual wm_First + wm_Button2Up;
  Procedure WMButton3Up(var Msg : TMessage); virtual wm_First + wm_Button3Up;
  Procedure WMMouseMove(var Msg : TMessage); virtual wm_First + wm_MouseMove;
  Procedure WMChar(var Msg : TMessage); virtual wm_First + wm_Char;
  Procedure WMFocusChange(var Msg : TMessage); virtual wm_First + wm_SetFocus;
  Procedure WMEnable(var Msg : TMessage); virtual wm_First + wm_Enable;
  Function DeltaPos(Delta : SmallInt) : SmallInt;
  Procedure SBLineUp(var Msg : TMessage); virtual nf_First + sb_LineUp;
  Procedure SBLineDown(var Msg : TMessage); virtual nf_First + sb_LineDown;
  Procedure SBPageUp(var Msg : TMessage); virtual nf_First + sb_PageUp;
  Procedure SBPageDown(var Msg : TMessage); virtual nf_First + sb_PageDown;
  Procedure SBSliderPosition(var Msg : TMessage); virtual nf_First + sb_SliderPosition;
 end;

 PExtScrollBarTransferRec = ^TExtScrollBarTransferRec;
 TExtScrollBarTransferRec = record
  LowValue : LongInt;
  HighValue : LongInt;
  Position : LongInt;
 end;

 PExtScrollBar = ^TExtScrollBar;
 TExtScrollBar = object(TScrollBar)
  LoValue,HiValue,Position : LongInt;
  Constructor Init(aParent : PWindowsObject;anID : LongInt;X,Y,W,H : LongInt;IsHScrollBar : Bool);
  Constructor InitResource(aParent : PWindowsObject;ResourceID : LongInt);
  Constructor Load(var S : TStream);
  Procedure Store(var S : TStream);
  Procedure SetupWindow; virtual;
  Function Small2Long(Small : SmallInt) : LongInt;
  Function Long2Small(Long : LongInt) : SmallInt;
  Procedure GetRange(var LoVal,HiVal : LongInt);
  Function GetPosition : LongInt;
  Function SetRange(LoVal,HiVal : LongInt) : Bool;
  Function SetPosition(ThumbPos : LongInt) : Bool;
  Function SetThumb(aVisible,anEntire : LongInt) : Bool;
  Function DeltaPos(Delta : LongInt) : LongInt;
  Function Transfer(DataPtr : Pointer;TransferFlag : LongInt) : LongInt; virtual;
  Procedure SBLineUp(var Msg : TMessage); virtual nf_First + sb_LineUp;
  Procedure SBLineDown(var Msg : TMessage); virtual nf_First + sb_LineDown;
  Procedure SBPageUp(var Msg : TMessage); virtual nf_First + sb_PageUp;
  Procedure SBPageDown(var Msg : TMessage); virtual nf_First + sb_PageDown;
  Procedure SBSliderTrack(var Msg : TMessage); virtual nf_First + sb_SliderTrack;
  Procedure SBSliderPosition(var Msg : TMessage); virtual nf_First + sb_SliderPosition;
  Procedure SBEndScroll(var Msg : TMessage); virtual nf_First + sb_EndScroll;
 end;

 PMenuBar = ^TMenuBar;
 TMenuBar = object(TControl)
  Function GetClassName : PChar; virtual;
  Function DeleteItem(ID : SmallWord;IncludeSub : Bool) : SmallInt;
  Function RemoveItem(ID : SmallWord;IncludeSub : Bool) : SmallInt;
  Function InsertItem(Item : PMenuItem;aText : PChar) : SmallInt;
  Function StartMenuMode(ShowSubMenu,ResumeMenu : Bool) : Bool;
  Function EndMenuMode(Dismiss : Bool) : LongInt;
  Function IsItemValid(ID : SmallWord;IncludeSub : Bool) : Bool;
  Function GetIDFromPosition(aPos : SmallInt) : SmallInt;
  Function GetPositionFromID(ID : SmallWord;IncludeSub : Bool) : SmallInt;
  Function GetDefaultItemID : LongInt;
  Function SetDefaultItemID(ID : LongInt) : Bool;
  Function GetItem(ID : SmallWord;IncludeSub : Bool;Item : PMenuItem) : Bool;
  Function SetItem(IncludeSub : Bool;Item : PMenuItem) : Bool;
  Function GetItemAttr(ID : SmallWord;IncludeSub : Bool;aMask : SmallWord) : SmallWord;
  Function SetItemAttr(ID : SmallWord;IncludeSub : Bool;aMask,aData : SmallWord) : Bool;
  Function GetItemCount : SmallInt;
  Function GetItemText(ID : SmallWord;MaxCount : SmallInt;Buffer : PChar) : SmallInt;
  Function SetItemText(ID : SmallWord;Buffer : PChar) : Bool;
  Function GetItemTextLength(ID : SmallWord) : SmallInt;
  Function GetSelItemID(IncludeSub : Bool) : SmallInt;
  Function SelectItem(ID : SmallWord;IncludeSub,Dismiss : Bool) : Bool;
  Function SetItemHandle(ID : SmallWord;Handle : LongInt) : Bool;
  Function GetItemRect(ID : SmallWord;IncludeSub : Bool;Rect : PRectl) : Bool;
  Function AddText(ID : SmallWord;aText : PChar) : SmallInt;
  Function InsertText(ID : SmallWord;Index : SmallInt;aText : PChar) : SmallInt;
  Function AddSeparator(ID : SmallWord) : SmallInt;
  Function InsertSeparator(ID : SmallWord;Index : SmallInt) : SmallInt;
 end;

 PNotebook = ^TNotebook;
 TNotebook = object(TControl)
  PageStyle : LongInt;
  Constructor Init(aParent : PWindowsObject;anID : LongInt;X,Y,W,H,aPageStyle : LongInt);
  Constructor InitResource(aParent : PWindowsObject;ResourceID : LongInt;aPageStyle : LongInt);
  Constructor Load(var S : TStream);
  Procedure Store(var S : TStream);
  Function GetClassName : PChar; virtual;
  Function CalcPageSize(aRect : PRectL;CalcPage : Bool) : Bool;
  Function DeletePage(ID : LongInt;DeleteFlags : SmallWord) : Bool;
  Function InsertPage(ID : LongInt;Style,Order : SmallWord) : LongInt;
  Function InvalidateTabs : Bool;
  Function GetPageCount(ID : LongInt;EndPos : SmallWord) : SmallInt;
  Function GetPageData(ID : LongInt) : LongInt;
  Function SetPageData(ID,Data : LongInt) : Bool;
  Function GetPageID(ID : LongInt;Order,Style : SmallWord) : LongInt;
  Function GetPageIDAt(Pos : LongInt) : LongInt;
  Function GetPageInfo(ID : LongInt;Info : PBookPageInfo) : Bool;
  Function SetPageInfo(ID : LongInt;Info : PBookPageInfo) : Bool;
  Function GetPageStyle(ID : LongInt) : SmallWord;
  Function GetPageWindow(ID : LongInt) : HWnd;
  Function SetPageWindow(ID : LongInt;Window : HWnd) : Bool;
  Function GetStatusLineText(ID : LongInt;BkText : PBookText) : SmallWord;
  Function SetStatusLineText(ID : LongInt;Text : PChar) : Bool;
  Function GetTabBitmap(ID : LongInt) : HBitmap;
  Function SetTabBitmap(ID : LongInt;Bitmap : HBitmap) : Bool;
  Function GetTabText(ID : LongInt;BkText : PBookText) : LongInt;
  Function SetTabText(ID : LongInt;Text : PChar) : Bool;
  Function SetDimensions(W,H,aType : SmallWord) : Bool;
  Function SetColors(Color : LongInt;ColorAttr : SmallWord) : Bool;
  Function TurnToPage(ID : LongInt) : Bool;
  Function TurnToPageAt(Pos : LongInt) : Bool;
  Function InsertWindow(Window : PWindowsObject) : LongInt;
  Procedure CreateChildren; virtual;
 end;

 PSpinButton = ^TSpinButton;
 TSpinButton = object(TControl)
  Constructor Init(aParent : PWindowsObject;anID : LongInt;X,Y,W,H,aStyle : LongInt);
  Function GetClassName : PChar; virtual;
  Function GetLimits(aUp,aDown : PLongInt) : Bool;
  Function SetLimits(aUp,aDown : LongInt) : Bool;
  Function SetOverrideLimits(aUp,aDown : LongInt) : Bool;
  Function GetValue(aBuffer : PChar;aBufferSize,aMode : SmallWord) : Bool;
  Function SetCurrentValue(aValue : LongInt) : Bool;
  Function SetArray(aArray : PChar;Items : SmallWord) : Bool;
  Function SetMaster(aComponent : HWnd) : Bool;
  Function SetTextLimit(aLimit : SmallWord) : Bool;
  Function SpinDown(Item : LongInt) : Bool;
  Function SpinUp(Item : LongInt) : Bool;
 end;

 PContainer = ^TContainer;
 TContainer = object(TControl)
  Constructor Init(aParent : PWindowsObject;anID : LongInt;aTitle : PChar;X,Y,W,H : LongInt);
  Procedure SetupWindow; virtual;
  Function GetClassName : PChar; virtual;
  Function AllocDetailFieldInfo(FieldNr : SmallWord) : PFieldInfo;
  Function AllocRecord(RecordData : LongInt;RecordNr : SmallWord) : PRecordCore;
  Function Arrange : Bool;
  Function CloseEdit : Bool;
  Function CollapseTree(RecordCore : PRecordCore) : Bool;
  Function EraseRecord(RecordCore : PRecordCore) : Bool;
  Function ExpandTree(RecordCore : PRecordCore) : Bool;
  Function Filter(FilterProc : PFN;Storage : Pointer) : Bool;
  Function FreeDetailFieldInfo(FieldArray : Pointer;FieldNr : SmallWord) : Bool;
  Function FreeRecord(RecordArray : Pointer;RecordNr : SmallWord) : Bool;
  Function HorzScrollSplitWindow(Window : SmallWord;DeltaPos : LongInt) : Bool;
  Function InsertDetailFieldInfo(FieldInfo : PFieldInfo;FieldInfoInsert : PFieldInfoInsert) : SmallWord;
  Function InsertRecord(RecordCore : PRecordCore;RecordInsert : PRecordInsert) : LongInt;
  Function InsertRecordArray(RecordArray : Pointer;RecordInsert : PRecordInsert) : LongInt;
  Function InvalidateDetailFieldInfo : Bool;
  Function InvalidateRecord(RecordArray : Pointer;RecordNr,Options : SmallWord) : Bool;
  Function MoveTree(TreeMove : PTreeMove) : Bool;
  Function OpenEdit(CnrEditData : PCnrEditData) : Bool;
  Function PaintBackground(OwnerBackground : POwnerBackground) : Bool;
  Function GetCnrInfo(CnrInfo : PCnrInfo;BufferSize : SmallWord) : SmallWord;
  Function SetCnrInfo(CnrInfo : PCnrInfo;Options : LongInt) : Bool;
  Function GetDetailFieldInfo(FieldInfo : PFieldInfo;Cmd : SmallWord) : PFieldInfo;
  Function GetDragImage(RecordCore : PRecordCore) : LHandle;
  Function GetRecord(RecordCore : PRecordCore;Cmd,Order : SmallWord) : PRecordCore;
  Function GetRecordEmphasis(RecordCore : PRecordCore;Mask : SmallWord) : PRecordCore;
  Function SetRecordEmphasis(RecordCore : PRecordCore;Options : Bool;Attribute : SmallWord) : Bool;
  Function GetRecordFromRect(RecordCore : PRecordCore;RecRect : PQueryRecFromRect) : PRecordCore;
  Function GetRecordInfo(RecordArray : Pointer;RecordNr :SmallWord) : Bool;
  Function GetRecordRect(Rect : PRectL;RecordRect : PQueryRecordRect) : Bool;
  Function GetViewportRect(Rect : PRectL;Indicator : SmallWord;RightSplitWindow : Bool) : Bool;
  Function RemoveDetailFieldInfo(InfoArray : Pointer;FieldNr,Options : SmallWord) : SmallInt;
  Function RemoveRecord(RecordArray : Pointer;RecordNr,Options : SmallWord) : LongInt;
  Function RemoveAll : LongInt;
  Function ScrollWindow(Direction : SmallWord;DeltaPos : LongInt) : Bool;
  Function SearchString(SearchStr : PSearchString;RecordCore : PRecordCore) : PRecordCore;
  Function SortRecord(CompareProc : PFN;Storage : Pointer) : Bool;
  Function SetTitle(Title : PChar) : Bool;
  Function GetTitle(var Title : PChar) : Bool;
  Function ShowTitle : Bool;
  Function HideTitle : Bool;
  Function SetOwnerDraw(OwnerDraw : Bool) : Bool;
  Function SetOwnerPaintBackground(OwnerPaintBackground : Bool) : Bool;
  Function SetView(Attrs : LongInt) : Bool;
  Function SetIconView(MiniIcons,Tree : Bool) : Bool;
  Function SetTextView(Flow,Tree : Bool) : Bool;
  Function SetTreeView(Icons,Line : Bool) : Bool;
  Function EnableTreeLine : Bool;
  Function DisableTreeLine : Bool;
  Function SetTextVisibility(Visible : Bool) : Bool;
  Function SetNameView(MiniIcons,Flow : Bool) : Bool;
  Function SetDetailView(Titles : Bool) : Bool;
  Function GetOrigin : PointL;
  Function SetOrigin(Origin : PointL) : Bool;
  Function GetBitmapSize : SizeL;
  Function SetBitmapSize(Size : SizeL) : Bool;
  Function GetTreeBitmapSize : SizeL;
  Function SetTreeBitmapSize(Size : SizeL) : Bool;
  Function GetTreeBitmapExpanded : HBitmap;
  Function GetTreeBitmapCollapsed : HBitmap;
  Function SetTreeBitmap(Expanded,Collapsed : HBitmap) : Bool;
  Function GetTreeIconExpanded : HPointer;
  Function GetTreeIconCollapsed : HPointer;
  Function SetTreeIcon(Expanded,Collapsed : HPointer) : Bool;
  Function GetLineSpacing : LongInt;
  Function SetLineSpacing(Spacing : LongInt) : Bool;
  Function GetTreeIndent : LongInt;
  Function SetTreeIndent(Indent : LongInt) : Bool;
  Function GetTreeLine : LongInt;
  Function SetTreeLine(Line : LongInt) : Bool;
  Function GetVertSplitBar : LongInt;
  Function SetVertSplitBar(LastInfo : PFieldInfo;VertPos : LongInt) : Bool;
  Function SetCursored(RecordCore : PRecordCore;SwitchOn : Bool) : Bool;
  Function SetDisabled(RecordCore : PRecordCore;SwitchOn : Bool) : Bool;
  Function SetInUse(RecordCore : PRecordCore;SwitchOn : Bool) : Bool;
  Function SetSelected(RecordCore : PRecordCore;SwitchOn : Bool) : Bool;
  Function SetSource(RecordCore : PRecordCore;SwitchOn : Bool) : Bool;
 end;

 PMultiAttrRec = ^TMultiAttrRec;
 TMultiAttrRec = record
  Count : SmallInt;
  Attr : array[0..32767]of SmallWord;
 end;

 PMultiLongRec = ^TMultiLongRec;
 TMultiLongRec = record
  Count : SmallInt;
  Item : array[0..32767]of LongInt;
 end;

 PValueSetTransferRec = ^TValueSetTransferRec;
 TValueSetTransferRec = record
  Size : LongInt;
  Spacing : LongInt;
  Attr : PMultiAttrRec;
  Case Pointer of
   0: (RGB : PMultiLongRec);
   1: (ColorIndex : PMultiLongRec);
   2: (Strings : PStrCollection);
 end;

 PValueSet = ^TValueSet;
 TValueSet = object(TControl)
  Data : VscData;
  Constructor Init(aParent : PWindowsObject;anID : LongInt;X,Y,W,H : LongInt;aRow,aColumn : SmallWord;aStyle : LongInt);
  Constructor Load(var S : TStream);
  Procedure Store(var S : TStream);
  Function GetClassName : PChar; virtual;
  Function GetItem(RowIndex,ColumnIndex : SmallWord;Item : PVsText) : LongInt;
  Function SetItem(RowIndex,ColumnIndex : SmallWord;Item : LongInt) : Bool;
  Function GetItemAttr(RowIndex,ColumnIndex : SmallWord) : SmallWord;
  Function SetItemAttr(RowIndex,ColumnIndex,ItemAttr : SmallWord;DoSet : Bool) : Bool;
  Function GetMetrics(Metric : SmallWord) : LongInt;
  Function SetMetrics(Metric : SmallWord;IndexID : LongInt) : Bool;
  Function GetSelIndex(var RowIndex,ColumnIndex : SmallWord) : Bool;
  Function SetSelIndex(RowIndex,ColumnIndex : SmallWord) : Bool;
  Function Transfer(DataPtr : Pointer;TransferFlag : LongInt) : LongInt; virtual;
 end;

 { MMPM controls }

 PCircularSliderTransferRec = ^TCircularSliderTransferRec;
 TCircularSliderTransferRec = record
  Scroll : SmallWord;
  Tick : SmallWord;
  Low : SmallInt;
  High : SmallInt;
  Value : SmallInt;
 end;

 PCircularSlider = ^TCircularSlider;
 TCircularSlider = object(TControl)
  Function GetClassName : PChar; virtual;
  Function GetIncrement(Scroll,Tick : PSmallWord) : Bool;
  Function SetIncrement(Scroll,Tick : SmallWord) : Bool;
  Function GetRadius(Radius : PSmallWord) : Bool;
  Function GetRange(Low,High : PSmallWord) : Bool;
  Function SetRange(Low,High : SmallInt) : Bool;
  Function GetValue(Value : PSmallInt) : Bool;
  Function SetValue(Value : SmallInt) : Bool;
  Function SetBitmapData(Data : PCSBitmapData) : Bool;
  Function Transfer(DataPtr : Pointer;TransferFlag : LongInt) : LongInt; virtual;
 end;

 { Standard windows }

 PEditWindow = ^TEditWindow;
 TEditWindow = object(TFrameWindow)
  MLE : PMLE;
  SearchData : MLE_SearchData;
  Style : LongInt;
  CanSearch : Bool;
  Constructor Init(aParent : PWindowsObject;aTitle : PChar);
  Destructor Done; virtual;
  Constructor Load(var S : TStream);
  Procedure Store(var S : TStream);
  Procedure SetupWindow; virtual;
  Procedure InitClientWindow; virtual;
  Procedure NotFound;
  Procedure DoSearch;
  Function CanFindNext : Bool;
  Procedure CMFind(var Msg : TMessage); virtual cm_First + cm_Find;
  Procedure CMFindNext(var Msg : TMessage); virtual cm_First + cm_FindNext;
  Procedure CMReplace(var Msg : TMessage);  virtual cm_First + cm_Replace;
 end;

 PFileWindow = ^TFileWindow;
 TFileWindow = object(TEditWindow)
  FileName,Title : PChar;
  IsNewFile : Bool;
  LastError : LongInt;
  Constructor Init(aParent : PWindowsObject;aTitle,aFileName : PChar);
  Destructor Done; virtual;
  Constructor Load(var S : TStream);
  Procedure Store(var S : TStream);
  Procedure SetupWindow; virtual;
  Procedure SetFileName(aFileName : PChar);
  Procedure NewFile;
  Procedure ReplaceWith(aFileName : PChar);
  Procedure Open;
  Procedure FileError(ErrorNr : LongInt);
  Function Read : Bool;
  Function Save : Bool;
  Function SaveAs : Bool;
  Function Write : Bool;
  Function CanClear : Bool; virtual;
  Function CanClose : Bool; virtual;
  Procedure CMFileNew(var Msg : TMessage); virtual cm_First + cm_FileNew;
  Procedure CMFileOpen(var Msg : TMessage); virtual cm_First + cm_FileOpen;
  Procedure CMFileSave(var Msg : TMessage); virtual cm_First + cm_FileSave;
  Procedure CMFileSaveAs(var Msg : TMessage); virtual cm_First + cm_FileSaveAs;
 end;

 { Frame Extensions }

 PToolComboBox = ^TToolComboBox;
 TToolComboBox = object(TComboBox)
  Procedure WMButton1DblClk(var Msg : TMessage); virtual wm_First + wm_Button1DblClk;
 end;

 PToolEntryField = ^TToolEntryField;
 TToolEntryField = object(TEntryField)
 end;

 PToolStatic = ^TToolStatic;
 TToolStatic = object(TStatic)
  Procedure WMQueryDlgCode(var Msg : TMessage); virtual wm_First + wm_QueryDlgCode;
 end;

 PToolInfo = ^TToolInfo;
 TToolInfo = object(TObject)
  cbSize : LongInt;
  Window : HWnd;
  Pointer : PWindow;
  Pos1,Pos2,W,H : LongInt;
  Touch : Bool;
  Visible : Bool;
  InfoText : PChar;
  Sizeable : Bool;
  Direction : LongInt;
  OldSize : PointL;
  MinSize : PointL;
  Constructor Init(acbSize : LongInt;aWindow : HWnd;aPointer : PWindow;aPos1,aPos2,aW,aH : LongInt;aTouch,aVisible : Bool;aInfoText : PChar);
  Destructor Done; virtual;
  Function GetInfoText : PChar;
  Procedure SetInfoText(aInfoText : PChar);
  Function GetSizeable : Bool;
  Procedure SetSizeable(aSizeable : Bool);
  Procedure EnableSizeable(aDirection : LongInt;aMinSize : PointL);
  Procedure DisableSizeable;
 end;

 PTipWindow = ^TTipWindow;
 TTipWindow = object(TWindow)
  Text : PChar;
  Font : FAttrs;
  Window : PWindowsObject;
  WindowHandle : HWnd;
  PosX,PosY,PosW,PosH : LongInt;
  PosInfo : LongInt;
  InAdjust : Bool;
  ParentFont : Bool;
  SetupWindowDone : Bool;
  Constructor Init(aText : PChar;aWindow : PWindowsObject;aPosX,aPosY,aPosW,aPosH : LongInt;aPosInfo : LongInt);
  Constructor Init2(aText : PChar;aWindow : HWnd;aPosX,aPosY,aPosW,aPosH : LongInt;aPosInfo : LongInt);
  Procedure SetupWindow; virtual;
  Procedure SaveWindow; virtual;
  Procedure SetText(aText : PChar);
  Function GetText : PChar;
  Procedure Paint(PS : HPS;var Rect : RectL); virtual;
  Procedure WMTimer(var Msg : TMessage); virtual wm_First + wm_Timer;
 end;

 PToolBar = ^TToolBar;
 TToolBar = object(TFrameControl)
  Mode : LongInt;
  Distance,Space : LongInt;
  LastPos : LongInt;
  Tools : PCollection;
  Align : LongInt;
  RBtnDrag : Bool;
  DragMode : LongInt;
  DragRect : array[1..3]of RectL;
  DrawFrame : Bool;
  DrawInvertedFrame : Bool;
  MouseEnter : Bool;
  DrawSeparators : Bool;
  ToolBarUpdate : Bool;
  InSize : Bool;
  SizePoint : PointL;
  LastSizePoint : PointL;
  SizeTool : PToolInfo;
  SizeNr : LongInt;
  HorzPtr : HPointer;
  VertPtr : HPointer;
  Constructor Init(aParent : PWindowsObject;aMode : LongInt);
  Constructor InitResource(aParent : PWindowsObject;anID,aMode : LongInt);
  Destructor Done; virtual;
  Constructor Load(var S : TStream);
  Procedure Store(var S : TStream);
  Function GetClassName : PChar; virtual;
  Procedure PutChildren(var S : TStream); virtual;
  Function Format(Param : Pointer;Items : SmallWord;Client,Control : PSwp;ClientRect : PRectL) : Bool; virtual;
  Function CalcFrameRect(Rect : PRectL;IsFrame : Bool) : Bool; virtual;
  Function GetMinHeight : LongInt; virtual;
  Function GetMinWidth : LongInt; virtual;
  Procedure EnableDrawFrame;
  Procedure DisableDrawFrame;
  Function GetDrawFrame : Bool;
  Function SetDrawFrame(SwitchOn : Bool) : Bool;
  Procedure EnableDrawInvertedFrame;
  Procedure DisableDrawInvertedFrame;
  Function GetDrawInvertedFrame : Bool;
  Function SetDrawInvertedFrame(SwitchOn : Bool) : Bool;
  Procedure EnableDrawSeparators;
  Procedure DisableDrawSeparators;
  Function GetDrawSeparators : Bool;
  Function SetDrawSeparators(SwitchOn : Bool) : Bool;
  Procedure SetPointers(aHorzPtr,aVertPtr : HPointer);
  Procedure Paint(PS : HPS;var Rect : RectL); virtual;
  Procedure EnableToolBarUpdate;
  Procedure DisableToolBarUpdate;
  Function AddTool(aTool : PWindow;Touch : Bool) : Bool;
  Function AddTool2(aTool : PWindow;aWidth,aHeight : LongInt;aTouch,aVisible : Bool;aInfoText : PChar;aSizeable : Bool;aDirection : LongInt;aMinSize : PointL) : Bool;
  Procedure MoveTools(NewPosition : Bool);
  Function InsertTool(aTool : PWindow;Touch : Bool;Pos : LongInt) : Bool;
  Function InsertTool2(aTool : PWindow;aWidth,aHeight : LongInt;aTouch,aVisible : Bool;aInfoText : PChar;Pos : LongInt) : Bool;
  Function DeleteTool(ID : LongInt) : Bool;
  Function DeleteToolAt(Pos : LongInt) : Bool;
  Procedure DeleteAllTools;
  Function AddButton(ID : LongInt;aTitle : PChar;aWidth,aHeight : LongInt;Touch : Bool) : Bool;
  Function InsertButton(ID : LongInt;aTitle : PChar;aWidth,aHeight : LongInt;Touch : Bool;Pos : LongInt) : Bool;
  Function AddIconButton(ID : LongInt;aTitle : PChar;aWidth,aHeight : LongInt;Touch : Bool) : Bool;
  Function InsertIconButton(ID : LongInt;aTitle : PChar;aWidth,aHeight : LongInt;Touch : Bool;Pos : LongInt) : Bool;
  Function AddBitmapButton(ID : LongInt;aTitle : PChar;aWidth,aHeight : LongInt;aFlat,Touch : Bool) : Bool;
  Function InsertBitmapButton(ID : LongInt;aTitle : PChar;aWidth,aHeight : LongInt;aFlat,Touch : Bool;Pos : LongInt) : Bool;
  Function AddNotifyBitmapButton(ID : LongInt;aTitle : PChar;aWidth,aHeight : LongInt;aFlat,Touch : Bool) : Bool;
  Function InsertNotifyBitmapButton(ID : LongInt;aTitle : PChar;aWidth,aHeight : LongInt;aFlat,Touch : Bool;Pos : LongInt) : Bool;
  Function AddTextButton(ID : LongInt;aTitle : PChar;aWidth,aHeight : LongInt;aFlat,Touch : Bool) : Bool;
  Function InsertTextButton(ID : LongInt;aTitle : PChar;aWidth,aHeight : LongInt;aFlat,Touch : Bool;Pos : LongInt) : Bool;
  Function AddComboBox(ID : LongInt;aWidth,aHeight : LongInt;DropDownList,Touch : Bool;Sizeable : Bool;Direction : LongInt;MinSize : PointL) : Bool;
  Function AddComboBox2(ID : LongInt;aWidth,aHeight : LongInt;DropDownList,Touch : Bool;Sizeable : Bool;Direction : LongInt;MinSize : PointL;EntryHeight,TextLength : LongInt) : Bool;
  Function AddText(ID : LongInt;aText : PChar;Touch : Bool) : Bool;
  Function InsertText(ID : LongInt;aText : PChar;Touch : Bool;Pos : LongInt) : Bool;
  Function EnableTool(ID : LongInt) : Bool;
  Function DisableTool(ID : LongInt) : Bool;
  Function EnableToolAt(Pos : LongInt) : Bool;
  Function DisableToolAt(Pos : LongInt) : Bool;
  Procedure EnableAllTools;
  Procedure DisableAllTools;
  Function GetToolInfo(ID : LongInt) : PToolInfo;
  Function GetToolInfoAt(Pos : LongInt) : PToolInfo;
  Function IsToolVisible(ID : LongInt) : Bool;
  Function SetToolVisible(ID : LongInt;IsVisible : Bool) : Bool;
  Function IsToolVisibleAt(Pos : LongInt) : Bool;
  Function SetToolVisibleAt(Pos : LongInt;IsVisible : Bool) : Bool;
  Function GetInfoText(ID : LongInt) : PChar;
  Function SetInfoText(ID : LongInt;aInfoText : PChar) : Bool;
  Function GetInfoTextAt(Pos : LongInt) : PChar;
  Function SetInfoTextAt(Pos : LongInt;aInfoText : PChar) : Bool;
  Function SetToolSize(ID,W,H : LongInt) : Bool;
  Function GetMode : LongInt;
  Function SetMode(aMode : LongInt) : Bool;
  Function GetTool(ID : LongInt) : PWindow;
  Function GetToolAt(Pos : LongInt) : PWindow;
  Function GetToolPos(ID : LongInt) : LongInt;
  Function GetToolNr : LongInt;
  Procedure SetDistance(aDistance : LongInt);
  Function GetDistance : LongInt;
  Procedure SetSpace(aSpace : LongInt);
  Function GetSpace : LongInt;
  Procedure DoAlign;
  Function SetAlign(anAlign : LongInt) : Bool;
  Function GetAlign : LongInt;
  Procedure MouseEnterLeave(Enter : Bool;Child : PWindowsObject); virtual;
  Procedure NotifyParent(var Msg : TMessage);
  Procedure WMCommand(var Msg : TMessage); virtual wm_First + wm_Command;
  Procedure WMControl(var Msg : TMessage); virtual wm_First + wm_Control;
  Procedure SizeChanged(OldW,OldH : LongInt); virtual;
  Procedure WMButton2MotionStart(var Msg : TMessage); virtual wm_First + wm_Button2MotionStart;
  Function IsSizeablePoint(Point : PointL;var FirstTool : PToolInfo) : Bool;
  Procedure UpdateSizePoint(Point : PointL);
  Procedure WMMouseMove(var Msg : TMessage); virtual wm_First + wm_MouseMove;
  Procedure WMButton2MotionEnd(var Msg : TMessage); virtual wm_First + wm_Button2MotionEnd;
  Procedure WMButton1Down(var Msg : TMessage); virtual wm_First + wm_Button1Down;
  Procedure WMButton1Up(var Msg : TMessage); virtual wm_First + wm_Button1Up;
  Procedure WMChar(var Msg : TMessage); virtual wm_First + wm_Char;
  Procedure WMButton2Down(var Msg : TMessage); virtual wm_First + wm_Button2Down;
  Procedure WMButton3Down(var Msg : TMessage); virtual wm_First + wm_Button3Down;
  Procedure WMContextMenu(var Msg : TMessage); virtual wm_First + wm_ContextMenu;
  Procedure WMInitMenu(var Msg : TMessage); virtual wm_First + wm_InitMenu;
  Procedure WMMenuSelect(var Msg : TMessage); virtual wm_First + wm_MenuSelect;
  Procedure WMMenuEnd(var Msg : TMessage); virtual wm_First + wm_MenuEnd;
  Procedure CMTopPos(var Msg : TMessage); virtual cm_First + tbm_TopPos;
  Procedure CMBottomPos(var Msg : TMessage); virtual cm_First + tbm_BottomPos;
  Procedure CMLeftPos(var Msg : TMessage); virtual cm_First + tbm_LeftPos;
  Procedure CMRightPos(var Msg : TMessage); virtual cm_First + tbm_RightPos;
  Procedure CMCloseToolBar(var Msg : TMessage); virtual cm_First + tbm_CloseToolBar;
 end;

 PStatusText = ^TStatusText;
 TStatusText = object(TObject)
  Text : PChar;
  Width : LongInt;
  Align : LongInt;
  Color : LongInt;
  Constructor Init(aText : PChar;aWidth,aAlign,aColor : LongInt);
  Destructor Done; virtual;
 end;

 PStatusBarTransferRec = ^TStatusBarTransferRec;
 TStatusBarTransferRec = record
  Coll : PCollection;
  HelpText : PChar;
  HelpMode : Bool;
  HelpAlign : LongInt;
  HelpColor : LongInt;
  Font : FAttrs;
  EndText : PChar;
  EndAlign : LongInt;
  EndColor : LongInt;
  FrameSize : LongInt;
  Space : LongInt;
  Inverted : Bool;
 end;

 PStatusBarMouseNotify = ^TStatusBarMouseNotify;
 TStatusBarMouseNotify = record
  Message : PMessage;
  Pos : PointL;
  HelpMode : Bool;
  ID : LongInt;
 end;

 PStatusBarPaintProc = ^TStatusBarPaintProc;
 TStatusBarPaintProc = Procedure(PS : HPS;Point : PointL;ClipRect : RectL;Text : PChar;CanChangeColor : Bool);

 PStatusBar = ^TStatusBar;
 TStatusBar = object(TFrameControl)
  Coll : PCollection;
  HelpText : PChar;
  HelpMode : Bool;
  HelpAlign : LongInt;
  HelpColor : LongInt;
  Font : FAttrs;
  EndText : PChar;
  EndAlign : LongInt;
  EndColor : LongInt;
  EndPaintProc : PStatusBarPaintProc;
  FrameSize : LongInt;
  Space : LongInt;
  Inverted : Bool;
  Constructor Init(aParent : PWindowsObject;Height,aFrameSize : LongInt);
  Destructor Done; virtual;
  Constructor Load(var S : TStream);
  Procedure Store(var S : TStream);
  Function GetClassName : PChar; virtual;
  Procedure Paint(PS : HPS;var Rect : RectL); virtual;
  Function Format(Param : Pointer;Items : SmallWord;Client,Control : PSwp;ClientRect : PRectL) : Bool; virtual;
  Function CalcFrameRect(Rect : PRectL;IsFrame : Bool) : Bool; virtual;
  Function GetMinHeight : LongInt; virtual;
  Function GetMinWidth : LongInt; virtual;
  Procedure SetHeight(aHeight : LongInt);
  Function GetPS : HPS;
  Procedure RedrawText(Pos,Width,Align,Color : LongInt;OldText,NewText : PChar;PaintProc : PStatusBarPaintProc);
  Function AddText(aText : PChar;aWidth : LongInt) : LongInt;
  Function AddText2(aText : PChar;aWidth : LongInt;DoRedraw,DoRedrawAll : Bool) : LongInt;
  Procedure ReplaceText(Pos : LongInt;aText : PChar;aWidth : LongInt);
  Procedure DeleteAllTexts;
  Procedure AtDelete(Pos : LongInt);
  Function GetIDPos(ID : LongInt) : LongInt;
  Function SetText(ID : LongInt;aText : PChar) : Bool;
  Function GetText(ID : LongInt) : PChar;
  Function SetTextWidth(ID,aWidth : LongInt) : Bool;
  Function GetTextWidth(ID : LongInt) : LongInt;
  Function SetTextAlign(ID,anAlign : LongInt) : Bool;
  Function GetTextAlign(ID : LongInt) : LongInt;
  Function SetTextColor(ID,aColor : LongInt) : Bool;
  Function GetTextColor(ID : LongInt) : LongInt;
  Procedure SetHelpText(aText : PChar);
  Function GetHelpText : PChar;
  Function SetHelpAlign(anAlign : LongInt) : LongInt;
  Function GetHelpAlign : LongInt;
  Function SetHelpColor(aColor : LongInt) : LongInt;
  Function GetHelpColor : LongInt;
  Function SetHelpMode(SwitchOn : Bool) : Bool;
  Function GetHelpMode : Bool;
  Procedure SetFont(NewFont : FAttrs);
  Procedure GetFont(var aFont : FAttrs);
  Function ChangeFont : Bool;
  Procedure SetEndText(aText : PChar);
  Function GetEndText : PChar;
  Function SetEndAlign(anAlign : LongInt) : LongInt;
  Function GetEndAlign : LongInt;
  Function SetEndColor(aColor : LongInt) : LongInt;
  Function GetEndColor : LongInt;
  Function GetEndPaintProc : PStatusBarPaintProc;
  Procedure SetEndPaintProc(aEndPaintProc : PStatusBarPaintProc);
  Function GetFrameSize : LongInt;
  Function SetFrameSize(aFrameSize : LongInt) : LongInt;
  Function GetSpace : LongInt;
  Function SetSpace(aSpace : LongInt) : LongInt;
  Procedure EnableInverted;
  Procedure DisableInverted;
  Function GetInverted : Bool;
  Function SetInverted(SwitchOn : Bool) : Bool;
  Function GetIDFromPos(Pos : PointL) : LongInt;
  Function GetCount : LongInt;
  Function Transfer(DataPtr : Pointer;TransferFlag : LongInt) : LongInt; virtual;
  Procedure FillMouseNotify(Notify : PStatusBarMouseNotify;Msg : PMessage);
  Procedure WMButton1Down(var Msg : TMessage); virtual wm_First + wm_Button1Down;
  Procedure WMButton2Down(var Msg : TMessage); virtual wm_First + wm_Button2Down;
  Procedure WMButton3Down(var Msg : TMessage); virtual wm_First + wm_Button3Down;
  Procedure WMButton1Click(var Msg : TMessage); virtual wm_First + wm_Button1Click;
  Procedure WMButton2Click(var Msg : TMessage); virtual wm_First + wm_Button2Click;
  Procedure WMButton3Click(var Msg : TMessage); virtual wm_First + wm_Button3Click;
  Procedure WMButton1DblClk(var Msg : TMessage); virtual wm_First + wm_Button1DblClk;
  Procedure WMButton2DblClk(var Msg : TMessage); virtual wm_First + wm_Button2DblClk;
  Procedure WMButton3DblClk(var Msg : TMessage); virtual wm_First + wm_Button3DblClk;
  Procedure WMMouseMove(var Msg : TMessage); virtual wm_First + wm_MouseMove;
  Procedure WMContextMenu(var Msg : TMessage); virtual wm_First + wm_ContextMenu;
  Procedure WMInitMenu(var Msg : TMessage); virtual wm_First + wm_InitMenu;
  Procedure WMMenuSelect(var Msg : TMessage); virtual wm_First + wm_MenuSelect;
  Procedure WMMenuEnd(var Msg : TMessage); virtual wm_First + wm_MenuEnd;
 end;

 { Dialogs }

 PDialogAttr = ^TDialogAttr;
 TDialogAttr = record
  Module : HModule;
  ID : LongInt;
  Params : Pointer;
 end;

 PDialog = ^TDialog;
 TDialog = object(TWindowsObject)
  Attr : TDialogAttr;
  IsModal : Bool;
  Constructor Init(aParent : PWindowsObject;anID : LongInt);
  Constructor Load(var S : TStream);
  Procedure Store(var S : TStream);
  Procedure EnableCenterDialog;
  Procedure DisableCenterDialog;
  Procedure EnableModalParentOwner;
  Procedure DisableModalParentOwner;
  Procedure EnableDialog;
  Procedure DisableDialog;
  Procedure EnableRectCenter;
  Procedure DisableRectCenter;
  Function GetClassName : PChar; virtual;
  Function Create : Bool; virtual;
  Function Execute : LongInt; virtual;
  Procedure CloseWindow; virtual;
  Procedure SetupWindow; virtual;
  Function GetID : LongInt; virtual;
  Procedure SetID(aID : LongInt); virtual;
  Function Activate : Bool;
  Procedure EndDlg(aRetValue : LongInt); virtual;
  Function GetItemHandle(DlgItemID : LongInt) : HWnd;
  Function GetDlgItemText(DlgItemID : LongInt;BufferMax : LongInt;Buffer : PChar): LongInt;
  Function GetDlgItemTextLength(DlgItemID : LongInt) : LongInt;
  Function SendDlgItemMsg(DlgItemID : LongInt;aMsg,Param1,Param2 : LongInt) : LongInt;
  Function GetDefButton : HWnd;
  Procedure Ok(var Msg : TMessage); virtual id_First + id_Ok;
  Procedure Cancel(var Msg : TMessage); virtual id_First + id_Cancel;
  Procedure WMInitDlg(var Msg : TMessage); virtual wm_First + wm_InitDlg;
  Procedure DispatchScroll(var Msg : TMessage); virtual;
  Procedure WMHScroll(var Msg : TMessage); virtual wm_First + wm_HScroll;
  Procedure WMVScroll(var Msg : TMessage); virtual wm_First + wm_VScroll;
  Procedure SizeChanged(OldW,OldH,NewW,NewH : LongInt); virtual;
  Procedure PositionChanged(OldX,OldY,NewX,NewY : LongInt); virtual;
  Procedure WMSize(var Msg : TMessage); virtual wm_First + wm_Size;
  Procedure WMAdjustFramePos(var Msg : TMessage); virtual wm_First + wm_AdjustFramePos;
 end;

 PDlgWindow = ^TDlgWindow;
 TDlgWindow = object(TDialog)
  Switch : HSwitch;
  Destructor Done; virtual;
  Procedure SetupWindow; virtual;
  Procedure SetCaption(aTitle : PChar); virtual;
  Procedure IconSaver(fShow : Bool); virtual;
  Procedure WMMinMaxFrame(var Msg : TMessage); virtual wm_First + wm_MinMaxFrame;
 end;

 PMDIMoreDialog = ^TMDIMoreDialog;
 TMDIMoreDialog = object(TDialog)
  ListBox : PListBox;
  MDIClient : PMDIClient;
  FocusChild : PFrameWindow;
  Constructor Init(aParent : PWindowsObject;anID : LongInt;aMDIClient : PMDIClient;aFocusChild : PFrameWindow);
  Procedure SetupWindow; virtual;
  Procedure Ok(var Msg : TMessage); virtual id_First + id_Ok;
  Procedure IDListBox(var Msg : TMessage); virtual id_First + id_MDIMoreListBox;
 end;

 PInputDialog = ^TInputDialog;
 TInputDialog = object(TDialog)
  Caption : PChar;
  Prompt : PChar;
  Buffer : PChar;
  BufferSize : LongInt;
  Constructor Init(aParent : PWindowsObject;aCaption,aPrompt,aBuffer : PChar;aBufferSize : LongInt);
  Procedure SetupWindow; virtual;
  Function CanClose : Bool; virtual;
 end;

 PSearchDialog = ^TSearchDialog;
 TSearchDialog = object(TDialog)
  SearchData : PMLE_SearchData;
  Style : PLongInt;
  Replace : Bool;
  MLE : PMLE;
  SearchEdit : PEntryField;
  ReplaceEdit : PEntryField;
  Check : array[1..2]of PCheckBox;
  Radio : array[1..2]of PRadioButton;
  Constructor Init(aParent : PWindowsObject;anID : LongInt;DoReplace : Bool;aMLE : PMLE;aSearchData : PMLE_SearchData;aStyle : PLongInt);
  Procedure SetupWindow; virtual;
  Procedure Ok(var Msg : TMessage); virtual id_First + id_Ok;
 end;

 { Application object }

 PApplication = ^TApplication;
 TApplication = object(TObject)
  Name : PChar;
  MainWindow : PWindowsObject;
  Module : HModule;
  UseHelp : Bool;
  HelpInfo : HelpInit;
  HelpWnd : HWnd;
  LastError : LongInt;
  Constructor Init(aName : PChar);
  Destructor Done; virtual;
  Procedure SetName(aName : PChar);
  Function GetName : PChar;
  Procedure InitApplication; virtual;
  Procedure InitInstance; virtual;
  Procedure InitMainWindow; virtual;
  Procedure Run; virtual;
  Procedure MessageLoop; virtual;
  Function MakeWindow(aWindow : PWindowsObject) : PWindowsObject; virtual;
  Function ExecDialog(aDialog : PWindowsObject) : LongInt; virtual;
  Function CanClose : Bool; virtual;
  Function Quit(TestCanClose : Bool) : Bool; virtual;
  Function LoadString(ID : LongInt;Buffer : PChar;BufferSize : LongInt) : LongInt; virtual;
  Function GetStringSize(ID : LongInt) : LongInt; virtual;
  Function NewString(ID : LongInt) : PChar; virtual;
  Procedure Error(ErrorCode : LongInt); virtual;
  Procedure InitHelp; virtual;
  Function HelpError(ErrorCode : LongInt) : LongInt; virtual;
  Function SendHelpMsg(Msg : ULong;Mp1,Mp2 : MParam) : LongInt;
  Function GetModule : HModule;
  Function SetModule(aModule : HModule) : HModule;
 end;

const
 Application : PApplication = nil;
 MaxSmallInt = System.MaxInt;

threadvar
 CreationWindow : PWindowsObject;

{ PMApp default window procedures }

Function GetObjectPtr(HWindow : HWnd) : PWindowsObject;
Function PMAppWndProc(Window : HWnd;Msg : ULong;MP1,MP2 : MParam) : MResult; cdecl; export;
Function PMAppDlgProc(Window : HWnd;Msg : ULong;MP1,MP2 : MParam) : MResult; cdecl; export;

{ Process functions }

Function GetProcessID : LongInt;
Function GetProcessParentID : LongInt;
Function GetModuleHandle : LongInt;
Function GetCommandLine : PChar;
Function GetParameter : PChar;
Function GetEnvironment : PChar;
Function GetProcessStatus : LongInt;
Function GetProcessType : LongInt;

{ Thread functions }

Function GetThreadID : LongInt;
Function GetThreadPriority : LongInt;
Function GetThreadPriorityClass : LongInt;
Function GetThreadPriorityLevel : LongInt;

{ Debug functions }

Procedure ShowMessage(aWindow : HWnd;aText,aCaption : PChar);
Procedure ShowString(aWindow : HWnd;aString : PChar);
Procedure ShowNr(aWindow : HWnd;aNr : LongInt);
Function Long2Hex(Nr : LongInt;Buffer : PChar) : PChar;
Function Long2Hex2(Nr : LongInt;Buffer : PChar) : PChar;
Function Long2Bin(Nr : LongInt;Buffer : PChar) : PChar;
Procedure ShowHexNr(aWindow : HWnd;aNr : LongInt);
Procedure ShowBinNr(aWindow : HWnd;aNr : LongInt);
Procedure ShowLastError(aWindow : HWnd;aCaption : PChar);
Procedure WriteLastError(FileName : PChar;FileAppend : Bool);
Procedure RestoreExceptionHandler;

{ Useful Functions }

Function IsMinimized(aWindow : HWnd) : Bool;
Function IsMaximized(aWindow : HWnd) : Bool;
Function IsRestored(aWindow : HWnd) : Bool;
Function GetSysMenu(aWindow : HWnd) : HWnd;
Function GetTitleBar(aWindow : HWnd) : HWnd;
Function GetMinMax(aWindow : HWnd) : HWnd;
Function GetMenu(aWindow : HWnd) : HWnd;
Function GetVertScroll(aWindow : HWnd) : HWnd;
Function GetHorzScroll(aWindow : HWnd) : HWnd;
Function GetClient(aWindow : HWnd) : HWnd;
Function GetFileName(aWindow : HWnd;Buffer : PChar;Open : Bool) : Bool;
Function GetFontName(aWindow : HWnd;var Attrs : FAttrs) : Bool;
Function OpenColorPal(HiRes : Bool) : Bool;
Function CreatePopupMenu(Parent : PWindowsObject;ID,Item,Flags : LongInt) : Bool;
Function CreatePopupMenu2(Parent : PWindowsObject;Menu : HWnd;Item,Flags : LongInt) : Bool;
Function GetFrameHeight(Client : PWindow;ClientHeight : LongInt) : LongInt;
Function GetFrameWidth(Client : PWindow;ClientWidth : LongInt) : LongInt;
Function GetTextWidth(PS : HPS;Text : PChar;TextLen : LongInt) : LongInt;
Function GetTextWidth2(Window : HWnd;Text : PChar;TextLen : LongInt) : LongInt;
Function GetTextHeight(PS : HPS;Text : PChar;TextLen : LongInt) : LongInt;
Function GetTextHeight2(Window : HWnd;Text : PChar;TextLen : LongInt) : LongInt;
Function GetTextWH(PS : HPS;Text : PChar;TextLen : LongInt;var W,H : LongInt) : Bool;
Function ColorIndex2RGB(CI : LongInt) : LongInt;
Function MakeRGB(bRed,bGreen,bBlue : LongInt) : LongInt;
Function DarkerRGB(Color,PerCent : LongInt) : LongInt;
Function LighterRGB(Color,PerCent : LongInt) : LongInt;
Function LoWord(x : LongInt) : LongInt;
Function HiWord(x : LongInt) : LongInt;
Function Min(x,y : LongInt) : LongInt;
Function Max(x,y : LongInt) : LongInt;
Function StrPNew(S : String) : PChar;
Function GetPMAppVersion : LongInt;

{ Listbox transfer functions }

Function AllocMultiSel(Size : SmallInt) : PMultiSelRec;
Procedure FreeMultiSel(P : PMultiSelRec);

{ ValueSet transfer functions }

Function AllocMultiAttr(Size : SmallInt) : PMultiAttrRec;
Procedure FreeMultiAttr(P : PMultiAttrRec);
Function AllocMultiLong(Size : SmallInt) : PMultiLongRec;
Procedure FreeMultiLong(P : PMultiLongRec);

{ Stream routines }

Procedure RegisterAll;
Procedure RegisterPMApp;

{ Stream registration records (1-42)}

const
 PMApp_Stream_First =  1;
 PMApp_Stream_Last  = 43;

const
 RWindowsObject : TStreamRec = (
  ObjType : 1;
  VmtLink : Ofs(TypeOf(TWindowsObject)^);
  Load : @TWindowsObject.Load;
  Store : @TWindowsObject.Store);

const
 RWindow : TStreamRec = (
  ObjType : 2;
  VmtLink : Ofs(TypeOf(TWindow)^);
  Load : @TWindow.Load;
  Store : @TWindow.Store);

const
 RFrameControl : TStreamRec = (
  ObjType : 3;
  VmtLink : Ofs(TypeOf(TFrameControl)^);
  Load : @TFrameControl.Load;
  Store : @TFrameControl.Store);

const
 RFrameWindow : TStreamRec = (
  ObjType : 4;
  VmtLink : Ofs(TypeOf(TFrameWindow)^);
  Load : @TFrameWindow.Load;
  Store : @TFrameWindow.Store);

const
 RMDIWindow : TStreamRec = (
  ObjType : 5;
  VmtLink : Ofs(TypeOf(TMDIWindow)^);
  Load : @TMDIWindow.Load;
  Store : @TMDIWindow.Store);

const
 RMDIClient : TStreamRec = (
  ObjType : 6;
  VmtLink : Ofs(TypeOf(TMDIClient)^);
  Load : @TMDIClient.Load;
  Store : @TMDIClient.Store);

const
 RFrameObject : TStreamRec = (
  ObjType : 7;
  VmtLink : Ofs(TypeOf(TFrameObject)^);
  Load : @TFrameObject.Load;
  Store : @TFrameObject.Store);

const
 RScroller : TStreamRec = (
  ObjType : 8;
  VmtLink : Ofs(TypeOf(TScroller)^);
  Load : @TScroller.Load;
  Store : @TScroller.Store);

const
 RMenu : TStreamRec = (
  ObjType : 9;
  VmtLink : Ofs(TypeOf(TMenu)^);
  Load : @TMenu.Load;
  Store : @TMenu.Store);

const
 RTitleBar : TStreamRec = (
  ObjType : 10;
  VmtLink : Ofs(TypeOf(TTitleBar)^);
  Load : @TTitleBar.Load;
  Store : @TTitleBar.Store);

const
 RControl : TStreamRec = (
  ObjType : 11;
  VmtLink : Ofs(TypeOf(TControl)^);
  Load : @TControl.Load;
  Store : @TControl.Store);

const
 RButton : TStreamRec = (
  ObjType : 12;
  VmtLink : Ofs(TypeOf(TButton)^);
  Load : @TButton.Load;
  Store : @TButton.Store);

const
 RIconButton : TStreamRec = (
  ObjType : 13;
  VmtLink : Ofs(TypeOf(TIconButton)^);
  Load : @TIconButton.Load;
  Store : @TIconButton.Store);

const
 RBitmapButton : TStreamRec = (
  ObjType : 14;
  VmtLink : Ofs(TypeOf(TBitmapButton)^);
  Load : @TBitmapButton.Load;
  Store : @TBitmapButton.Store);

const
 RHelpButton : TStreamRec = (
  ObjType : 15;
  VmtLink : Ofs(TypeOf(THelpButton)^);
  Load : @THelpButton.Load;
  Store : @THelpButton.Store);

const
 RBmpButton : TStreamRec = (
  ObjType : 16;
  VmtLink : Ofs(TypeOf(TBmpButton)^);
  Load : @TBmpButton.Load;
  Store : @TBmpButton.Store);

const
 RStatic : TStreamRec = (
  ObjType : 17;
  VmtLink : Ofs(TypeOf(TStatic)^);
  Load : @TStatic.Load;
  Store : @TStatic.Store);

const
 RGroupBox : TStreamRec = (
  ObjType : 18;
  VmtLink : Ofs(TypeOf(TGroupBox)^);
  Load : @TGroupBox.Load;
  Store : @TGroupBox.Store);

const
 RCheckBox : TStreamRec = (
  ObjType : 19;
  VmtLink : Ofs(TypeOf(TCheckBox)^);
  Load : @TCheckBox.Load;
  Store : @TCheckBox.Store);

const
 RRadioButton : TStreamRec = (
  ObjType : 20;
  VmtLink : Ofs(TypeOf(TRadioButton)^);
  Load : @TRadioButton.Load;
  Store : @TRadioButton.Store);

const
 R3State : TStreamRec = (
  ObjType : 21;
  VmtLink : Ofs(TypeOf(T3State)^);
  Load : @T3State.Load;
  Store : @T3State.Store);

const
 REntryField : TStreamRec = (
  ObjType : 22;
  VmtLink : Ofs(TypeOf(TEntryField)^);
  Load : @TEntryField.Load;
  Store : @TEntryField.Store);

const
 RMLE : TStreamRec = (
  ObjType : 23;
  VmtLink : Ofs(TypeOf(TMLE)^);
  Load : @TMLE.Load;
  Store : @TMLE.Store);

const
 RIcon : TStreamRec = (
  ObjType : 24;
  VmtLink : Ofs(TypeOf(TIcon)^);
  Load : @TIcon.Load;
  Store : @TIcon.Store);

const
 RSysIcon : TStreamRec = (
  ObjType : 25;
  VmtLink : Ofs(TypeOf(TSysIcon)^);
  Load : @TSysIcon.Load;
  Store : @TSysIcon.Store);

const
 RBitmap : TStreamRec = (
  ObjType : 26;
  VmtLink : Ofs(TypeOf(TBitmap)^);
  Load : @TBitmap.Load;
  Store : @TBitmap.Store);

const
 RListBox : TStreamRec = (
  ObjType : 27;
  VmtLink : Ofs(TypeOf(TListBox)^);
  Load : @TListBox.Load;
  Store : @TListBox.Store);

const
 RComboBox : TStreamRec = (
  ObjType : 28;
  VmtLink : Ofs(TypeOf(TComboBox)^);
  Load : @TComboBox.Load;
  Store : @TComboBox.Store);

const
 RSlider : TStreamRec = (
  ObjType : 29;
  VmtLink : Ofs(TypeOf(TSlider)^);
  Load : @TSlider.Load;
  Store : @TSlider.Store);

const
 RScrollBar : TStreamRec = (
  ObjType : 30;
  VmtLink : Ofs(TypeOf(TScrollBar)^);
  Load : @TScrollBar.Load;
  Store : @TScrollBar.Store);

const
 RMenuBar : TStreamRec = (
  ObjType : 31;
  VmtLink : Ofs(TypeOf(TMenuBar)^);
  Load : @TMenuBar.Load;
  Store : @TMenuBar.Store);

const
 RNotebook : TStreamRec = (
  ObjType : 32;
  VmtLink : Ofs(TypeOf(TNotebook)^);
  Load : @TNotebook.Load;
  Store : @TNotebook.Store);

const
 RSpinButton : TStreamRec = (
  ObjType : 33;
  VmtLink : Ofs(TypeOf(TSpinButton)^);
  Load : @TSpinButton.Load;
  Store : @TSpinButton.Store);

const
 RContainer : TStreamRec = (
  ObjType : 34;
  VmtLink : Ofs(TypeOf(TContainer)^);
  Load : @TContainer.Load;
  Store : @TContainer.Store);

const
 RValueSet : TStreamRec = (
  ObjType : 35;
  VmtLink : Ofs(TypeOf(TValueSet)^);
  Load : @TValueSet.Load;
  Store : @TValueSet.Store);

const
 RCircularSlider : TStreamRec = (
  ObjType : 36;
  VmtLink : Ofs(TypeOf(TCircularSlider)^);
  Load : @TCircularSlider.Load;
  Store : @TCircularSlider.Store);

const
 REditWindow : TStreamRec = (
  ObjType : 37;
  VmtLink : Ofs(TypeOf(TEditWindow)^);
  Load : @TEditWindow.Load;
  Store : @TEditWindow.Store);

const
 RFileWindow : TStreamRec = (
  ObjType : 38;
  VmtLink : Ofs(TypeOf(TFileWindow)^);
  Load : @TFileWindow.Load;
  Store : @TFileWindow.Store);

const
 RDialog : TStreamRec = (
  ObjType : 39;
  VmtLink : Ofs(TypeOf(TDialog)^);
  Load : @TDialog.Load;
  Store : @TDialog.Store);

const
 RDlgWindow : TStreamRec = (
  ObjType : 40;
  VmtLink : Ofs(TypeOf(TDlgWindow)^);
  Load : @TDlgWindow.Load;
  Store : @TDlgWindow.Store);

const
 RToolBar : TStreamRec = (
  ObjType : 41;
  VmtLink : Ofs(TypeOf(TToolBar)^);
  Load : @TToolBar.Load;
  Store : @TToolBar.Store);

const
 RStatusBar : TStreamRec = (
  ObjType : 42;
  VmtLink : Ofs(TypeOf(TStatusBar)^);
  Load : @TStatusBar.Load;
  Store : @TStatusBar.Store);

const
 RExtScrollBar : TStreamRec = (
  ObjType : 43;
  VmtLink : Ofs(TypeOf(TExtScrollBar)^);
  Load : @TExtScrollBar.Load;
  Store : @TExtScrollBar.Store);

{Object: 50,51,52,52,69}
{PMValid: 80-83}
{PMPrint 90}

{ Virtual method table }

type
 TVMT = record
  InstSize : LongInt;     { Size of the object instance            }
  NegCheckSum : LongInt;  { Negative size of the object instance   }
  DMTPtr : LongInt;       { Pointer to the Dynamic Method Table    }
  EntryTable : record
               end;       { Pointers to the virtual methods        }
 end;                     { start here                             }

{ Dynamic method table }

 TDMT = record
  Parent : LongInt;       { Offset of the parent's DMT             }
  CacheEntry : LongInt;   { Last used dynamic method entry         }
  CacheIndex : LongInt;   { Last used dynamic index                }
  EntryCount : LongInt;   { Number of entries in the DMT           }
  EntryTable : record
               end;       { Dynamic indices start here, pointers   }
 end;                     { to the method entries follow them      }

 TOwlHookProc = Procedure(Receiver : HWnd;Message : ULong;Mp1,Mp2 : MParam;Self : Pointer);
 TMsgProc = Procedure(var Msg : TMessage;Self : Pointer);

{ TWindowsObject VMT offsets }

const
 TWindowsObject_DefWndProc          = SizeOf(TVMT) +  4;
 TWindowsObject_DefCommandProc      = SizeOf(TVMT) +  8;
 TWindowsObject_DefChildProc        = SizeOf(TVMT) + 12;
 TWindowsObject_DefNotificationProc = SizeOf(TVMT) + 16;

Procedure DispatchHook(var Msg : TMessage;Self : Pointer);
Procedure MsgPerform(W : PWindowsObject;var M : TMessage;DVMTIndex : LongInt;FailureProc : LongInt);

Procedure AttachProperties(HWindow : HWnd;Self : PWindowsObject);
Procedure RemoveProperties(HWindow : HWnd);

Function DMTLookup(Index : LongInt;VMT : Pointer;Default : LongInt) : Pointer;

const
 __OWL_DISPATCH_HOOK__ : Pointer = nil;

{ Window Word Replacement }

const
 PMAppWindowList : PCollection = nil;
 UsePMAppWindowList = True;

type
 PPMAppWindow = ^TPMAppWindow;
 TPMAppWindow = object(TObject)
  Handle : HWnd;
  Window : PWindowsObject;
  Constructor Init(aHandle : HWnd;aWindow : PWindowsObject);
  Function GetHandle : HWnd; virtual;
  Function GetWindow : PWindowsObject; virtual;
 end;

implementation

{ Lookup a dynamic method call                         }
{ RETURNS:      eax = Location of the method's address }

Function DMTLookup(Index : LongInt;VMT : Pointer;Default : LongInt) : Pointer; assembler; {$USES ebx,edi} {$FRAME-}
 asm
                mov     edx,VMT
                mov     eax,Index
                mov     edx,[edx].TVMT.DMTPtr
                test    edx,edx
                jz      @@Default
                mov     edi,[edx].TDMT.CacheEntry
                cmp     eax,[edx].TDMT.CacheIndex
                jne     @@Search
                test    edi,edi                 { WM_NULL also matches an empty cache. }
                jnz     @@Done
              @@Search:
                cld
              @@1:
                mov     ecx,[edx].TDMT.EntryCount
                jecxz   @@Parent                { An empty scan leaves the flags unchanged. }
                mov     ebx,ecx
                lea     edi,[edx].TDMT.EntryTable
                repne   scasd
                je      @@Found
              @@Parent:
                mov     edx,[edx].TDMT.Parent
                test    edx,edx
                jne     @@1
              @@Default:
                mov     edi,VMT
                add     edi,Default
                mov     edi,[edi]
                jmp     @@Done
              @@Found:
                mov     edi,[edi+ebx*4-4]
                test    edi,edi
                jz      @@Parent
                mov     edx,VMT
                mov     edx,[edx].TVMT.DMTPtr
                mov     [edx].TDMT.CacheIndex,eax
                mov     [edx].TDMT.CacheEntry,edi
              @@Done:
                mov     eax,edi
end;

{ Owl dispatch hook call }

Procedure DispatchHook(var Msg : TMessage;Self : Pointer);
 begin
  if Assigned(__OWL_DISPATCH_HOOK__) then
  TOwlHookProc(__OWL_DISPATCH_HOOK__)(Msg.Receiver,Msg.Message,Msg.Param1,Msg.Param2,Self);
end;

Procedure MsgPerform(W : PWindowsObject;var M : TMessage;DVMTIndex : LongInt;FailureProc : LongInt);
 var
  MsgMethod : Pointer;
 begin
  MsgMethod := DMTLookup(DVMTIndex,Pointer(Pointer(W)^),FailureProc);
  DispatchHook(M,W);
  TMsgProc(MsgMethod)(M,W);
end;

Constructor TPMAppWindow.Init(aHandle : HWnd;aWindow : PWindowsObject);
 begin
  inherited Init;
  Handle := aHandle;
  Window := aWindow;
end;

Function TPMAppWindow.GetHandle : HWnd;
 begin
  GetHandle := Handle;
end;

Function TPMAppWindow.GetWindow : PWindowsObject;
 begin
  GetWindow := Window;
end;

Procedure AttachProperties(HWindow : HWnd;Self : PWindowsObject);
 Function DoFind(Window : PPMAppWindow) : Bool;
  begin
   DoFind := Window^.Handle = HWindow;
 end;
 var
  Window : PPMAppWindow;
 begin
  if (HWindow = 0) or (Self = nil) then Exit;
  if UsePMAppWindowList then
  begin
   if PMAppWindowList <> nil then
   begin
    Window := PMAppWindowList^.FirstThat(@DoFind);
    if Window <> nil then Window^.Window := Self else PMAppWindowList^.Insert(New(PPMAppWindow,Init(HWindow,Self)));
   end else
   begin
    PMAppWindowList := New(PCollection,Init(100,100));
    PMAppWindowList^.Insert(New(PPMAppWindow,Init(HWindow,Self)));
   end;
   WinSetWindowULong(HWindow,qwl_User,0);
  end else WinSetWindowULong(HWindow,qwl_User,LongInt(Self));
end;

Procedure RemoveProperties(HWindow : HWnd);
 Function DoFind(Window : PPMAppWindow) : Bool;
  begin
   DoFind := Window^.Handle = HWindow;
 end;
 var
  Window : PPMAppWindow;
 begin
  if HWindow = 0 then Exit;
  if UsePMAppWindowList then
  begin
   if PMAppWindowList <> nil then
   begin
    Window := PMAppWindowList^.FirstThat(@DoFind);
    if Window <> nil then PMAppWindowList^.Free(Window);
   end;
  end else WinSetWindowULong(HWindow,qwl_User,0);
end;

Function GetObjectPtr(HWindow : HWnd) : PWindowsObject;
 Function DoFind(Window : PPMAppWindow) : Bool;
  begin
   DoFind := Window^.Handle = HWindow;
 end;
 var
  Window : PPMAppWindow;
 begin
  if UsePMAppWindowList then
  begin
   if PMAppWindowList = nil then GetObjectPtr := nil else
   begin
    Window := PMAppWindowList^.FirstThat(@DoFind);
    if Window = nil then GetObjectPtr := nil else GetObjectPtr := Window^.Window;
   end;
  end else GetObjectPtr := PWindowsObject(WinQueryWindowULong(HWindow,qwl_User));
end;

{ Standard window procedure }

Function PMAppWndProc(Window : HWnd;Msg : ULong;MP1,MP2 : MParam) : MResult;
 var
  Exist : Bool;
  aWindow : PWindowsObject;
  aMsg : TMessage;
  MsgMethod : Pointer;
 begin
  {$IfDef PMAppDebug}
  DebugMessage(Msg);
  {$EndIf PMAppDebug}
  aWindow := GetObjectPtr(Window);
  if aWindow = nil then
  begin
   if (Msg = wm_Create) and (CreationWindow <> nil) then
   begin
    aWindow := CreationWindow;
    aWindow^.HWindow := Window;
    AttachProperties(Window,aWindow);
    CreationWindow := nil;
    Exist := True;
   end else Exist := false;
  end else Exist := True;
  if Exist then
  begin
   with aMsg do
   begin
    Receiver := Window;
    Message := Msg;
    Param1 := MP1;
    Param2 := MP2;
    Result := 0;
   end;
{   try}
    MsgMethod := DMTLookup(Msg,Pointer(Pointer(aWindow)^),TWindowsObject_DefWndProc);
    DispatchHook(aMsg,aWindow);
    TMsgProc(MsgMethod)(aMsg,aWindow);
{   except
    Application^.Error(err_WindowWord);
   end;}
   PMAppWndProc := aMsg.Result;
  end else PMAppWndProc := WinDefWindowProc(Window,Msg,MP1,MP2);
end;

{ Standard dialog procedure }

Function PMAppDlgProc(Window : HWnd;Msg : ULong;MP1,MP2 : MParam) : MResult;
 var
  Exist : Bool;
  aWindow : PWindowsObject;
  aMsg : TMessage;
  MsgMethod : Pointer;
 begin
  {$IfDef PMAppDebug}
  DebugMessage(Msg);
  {$EndIf PMAppDebug}
  aWindow := GetObjectPtr(Window);
  if aWindow = nil then
  begin
   if Msg = wm_InitDlg then
   begin
    aWindow := PWindowsObject(MP2);
    aWindow^.HWindow := Window;
    AttachProperties(Window,aWindow);
    Exist := True;
   end else if CreationWindow <> nil then
   begin
    aWindow := CreationWindow;
    aWindow^.HWindow := Window;
    AttachProperties(Window,aWindow);
    CreationWindow := nil;
    Exist := True;
   end else Exist := false;
  end else Exist := True;
  if Exist then
  begin
   with aMsg do
   begin
    Receiver := Window;
    Message := Msg;
    Param1 := MP1;
    Param2 := MP2;
    Result := 0;
   end;
{   try}
    MsgMethod := DMTLookup(Msg,Pointer(Pointer(aWindow)^),TWindowsObject_DefWndProc);
    DispatchHook(aMsg,aWindow);
    TMsgProc(MsgMethod)(aMsg,aWindow);
{   except
    Application^.Error(err_WindowWord);
   end;}
   PMAppDlgProc := aMsg.Result;
  end else PMAppDlgProc := WinDefDlgProc(Window,Msg,MP1,MP2);
end;

Function GetPMAppVersion : LongInt;
 var
  Ver : LongInt;
 begin
  Move(PMAppVer,Ver,SizeOf(Ver));
  GetPMAppVersion := Ver;
end;

{ Process functions }

Function GetProcessID : LongInt;
 var
  Tib : PTib;
  Pib : PPib;
 begin
  if DosGetInfoBlocks(Tib,Pib) = no_Error then GetProcessID := Pib^.pib_ulPid else GetProcessID := 0;
end;

Function GetProcessParentID : LongInt;
 var
  Tib : PTib;
  Pib : PPib;
 begin
  if DosGetInfoBlocks(Tib,Pib) = no_Error then GetProcessParentID := Pib^.pib_ulPPid else GetProcessParentID := 0;
end;

Function GetModuleHandle : LongInt;
 var
  Tib : PTib;
  Pib : PPib;
 begin
  if DosGetInfoBlocks(Tib,Pib) = no_Error then GetModuleHandle := Pib^.pib_hMte else GetModuleHandle := 0;
end;

Function GetCommandLine : PChar;
 var
  Tib : PTib;
  Pib : PPib;
 begin
  if DosGetInfoBlocks(Tib,Pib) = no_Error then GetCommandLine := Pib^.pib_pchCmd else GetCommandLine := nil;
end;

Function GetParameter : PChar;
 var
  CommandLine : PChar;
 begin
  CommandLine := GetCommandLine;
  if CommandLine = nil then GetParameter := nil else GetParameter := StrEnd(GetCommandLine)+1;
end;

Function GetEnvironment : PChar;
 var
  Tib : PTib;
  Pib : PPib;
 begin
  if DosGetInfoBlocks(Tib,Pib) = no_Error then GetEnvironment := Pib^.pib_pchEnv else GetEnvironment := nil;
end;

Function GetProcessStatus : LongInt;
 var
  Tib : PTib;
  Pib : PPib;
 begin
  if DosGetInfoBlocks(Tib,Pib) = no_Error then GetProcessStatus := Pib^.pib_flStatus else GetProcessStatus := 0;
end;

Function GetProcessType : LongInt;
 var
  Tib : PTib;
  Pib : PPib;
 begin
  if DosGetInfoBlocks(Tib,Pib) = no_Error then GetProcessType := Pib^.pib_ulPid else GetProcessType := 0;
end;

{ Thread functions }

Function GetThreadID : LongInt;
 var
  Tib : PTib;
  Pib : PPib;
 begin
  if DosGetInfoBlocks(Tib,Pib) = no_Error then GetThreadID := Tib^.tib_PTib2^.tib2_ulTid else GetThreadID := 0;
end;

Function GetThreadPriority : LongInt;
 var
  Tib : PTib;
  Pib : PPib;
 begin
  if DosGetInfoBlocks(Tib,Pib) = no_Error then GetThreadPriority := Tib^.tib_PTib2^.tib2_ulPri else GetThreadPriority := 0;
end;

Function GetThreadPriorityClass : LongInt;
 begin
  GetThreadPriorityClass := (GetThreadPriority shr 8) and $00FF;
end;

Function GetThreadPriorityLevel : LongInt;
 begin
  GetThreadPriorityLevel := GetThreadPriority and $001F;
end;

{ Debug functions }

Procedure ShowMessage(aWindow : HWnd;aText,aCaption : PChar);
 begin
  if aText = nil then aText := '(null)';
  WinMessageBox(HWnd_Desktop,aWindow,aText,aCaption,0,mb_Ok or mb_Moveable);
end;

Procedure ShowString(aWindow : HWnd;aString : PChar);
 begin
  if aString = nil then aString := '(null)';
  WinMessageBox(HWnd_Desktop,aWindow,aString,'',0,mb_Ok or mb_Moveable);
end;

Procedure ShowNr(aWindow : HWnd;aNr : LongInt);
 var
  Char10 : array[0..10]of Char;
 begin
  Str(aNr,Char10);
  WinMessageBox(HWnd_Desktop,aWindow,Char10,'',0,mb_Ok or mb_Moveable);
end;

Function Long2Hex(Nr : LongInt;Buffer : PChar) : PChar;
 type
  ByteRec = record
   Byte1 : Byte;
   Byte2 : Byte;
   Byte3 : Byte;
   Byte4 : Byte;
  end;
 const
  Hex : array[0..15]of Char = '0123456789ABCDEF';
 begin
  Buffer[0] := Hex[ByteRec(Nr).Byte4 shr 4];
  Buffer[1] := Hex[ByteRec(Nr).Byte4 and $0F];
  Buffer[2] := Hex[ByteRec(Nr).Byte3 shr 4];
  Buffer[3] := Hex[ByteRec(Nr).Byte3 and $0F];
  Buffer[4] := Hex[ByteRec(Nr).Byte2 shr 4];
  Buffer[5] := Hex[ByteRec(Nr).Byte2 and $0F];
  Buffer[6] := Hex[ByteRec(Nr).Byte1 shr 4];
  Buffer[7] := Hex[ByteRec(Nr).Byte1 and $0F];
  Buffer[8] := #0;
  Long2Hex := Buffer;
end;

Function Long2Hex2(Nr : LongInt;Buffer : PChar) : PChar;
 var
  P : PChar;
 begin
  P := Long2Hex(Nr,Buffer);
  if (P <> nil) and (P[0] <> #0) then
  begin
   while P[0] = '0' do Inc(P);
   if P[0] = #0 then Dec(P);
   Long2Hex2 := P;
  end else Long2Hex2 := P;
end;

Function Long2Bin(Nr : LongInt;Buffer : PChar) : PChar;
 var
  x : LongInt;
 begin
  for x := 0 to 31 do if (Nr and (1 shl x)) = (1 shl x) then Buffer[31-x] := '1' else Buffer[31-x] := '0';
  Buffer[32] := #0;
  Long2Bin := Buffer;
end;

Procedure ShowHexNr(aWindow : HWnd;aNr : LongInt);
 var
  Char8 : array[0..8]of Char;
 begin
  WinMessageBox(HWnd_Desktop,aWindow,Long2Hex(aNr,Char8),'',0,mb_Ok or mb_Moveable);
end;

Procedure ShowBinNr(aWindow : HWnd;aNr : LongInt);
 var
  Char32 : array[0..32]of Char;
 begin
  WinMessageBox(HWnd_Desktop,aWindow,Long2Bin(aNr,Char32),'',0,mb_Ok or mb_Moveable);
end;

Procedure ShowLastError(aWindow : HWnd;aCaption : PChar);
 var
  x : LongInt;
  Severity,Error : array[0..20]of Char;
  Char50 : array[0..50]of Char;
  P : PChar;
 begin
  x := WinGetLastError(HAnchor);
  if LongRec(x).Hi = 0 then StrCopy(Char50,'0') else
  begin
   P := Long2Hex(LongRec(x).Hi,Severity);
   while P[0] = '0' do Inc(P);
   StrCopy(Char50,P);
  end;
  StrCat(Char50,' - ');
  if LongRec(x).Lo = 0 then StrCat(Char50,'0') else
  begin
   P := Long2Hex(LongRec(x).Lo,Error);
   while P[0] = '0' do Inc(P);
   StrCat(Char50,P);
  end;
  WinMessageBox(HWnd_Desktop,aWindow,Char50,aCaption,0,mb_Ok or mb_Moveable);
end;

Procedure WriteLastError(FileName : PChar;FileAppend : Bool);
 var
  f : Text;
  x : LongInt;
  Char20 : array[0..20]of Char;
 begin
  {$I-}
  Assign(f,FileName);
  {$I+}
  if IOResult <> 0 then Exit;
  {$I-}
  if FileAppend then Append(f) else ReWrite(f);
  {$I+}
  if IOResult <> 0 then
  begin
   {$I-}
   Close(f);
   {$I+}
  end;
  {$I-}
  x := WinGetLastError(HAnchor);
  WriteLn(f,'Severity: 0x',Long2Hex2(LongRec(x).Hi,Char20),' Error: 0x',Long2Hex2(LongRec(x).Lo,Char20));
  Close(f);
  {$I+}
end;

Procedure RestoreExceptionHandler;
 asm
  mov fs:[0].longint,-1
end;

Function IsMinimized(aWindow : HWnd) : Bool;
 var
  Swap : Swp;
 begin
  if WinQueryWindowPos(aWindow,Swap) then
  begin
   IsMinimized := (Swap.Fl and swp_Minimize) = swp_Minimize;
  end else IsMinimized := false;
end;

Function IsMaximized(aWindow : HWnd) : Bool;
 var
  Swap : Swp;
 begin
  if WinQueryWindowPos(aWindow,Swap) then
  begin
   IsMaximized := (Swap.Fl and swp_Maximize) = swp_Maximize;
  end else IsMaximized := false;
end;

Function IsRestored(aWindow : HWnd) : Bool;
 var
  Swap : Swp;
 begin
  if WinQueryWindowPos(aWindow,Swap) then
  begin
   IsRestored := (Swap.Fl and swp_Restore) = swp_Restore;
  end else IsRestored := false;
end;

Function GetSysMenu(aWindow : HWnd) : HWnd;
 begin
  GetSysMenu := WinWindowFromID(aWindow,fid_SysMenu);
end;

Function GetTitleBar(aWindow : HWnd) : HWnd;
 begin
  GetTitleBar := WinWindowFromID(aWindow,fid_TitleBar);
end;

Function GetMinMax(aWindow : HWnd) : HWnd;
 begin
  GetMinMax := WinWindowFromID(aWindow,fid_MinMax);
end;

Function GetMenu(aWindow : HWnd) : HWnd;
 begin
  GetMenu := WinWindowFromID(aWindow,fid_Menu);
end;

Function GetVertScroll(aWindow : HWnd) : HWnd;
 begin
  GetVertScroll := WinWindowFromID(aWindow,fid_VertScroll);
end;

Function GetHorzScroll(aWindow : HWnd) : HWnd;
 begin
  GetHorzScroll := WinWindowFromID(aWindow,fid_HorzScroll);
end;

Function GetClient(aWindow : HWnd) : HWnd;
 begin
  GetClient := WinWindowFromID(aWindow,fid_Client);
end;

Function GetFileName(aWindow : HWnd;Buffer : PChar;Open : Bool) : Bool;
 const
  DefFlags = fds_Center;
 var
  Data : FileDlg;
 begin
  FillChar(Data,SizeOf(Data),0);
  with Data do
  begin
   cbSize := SizeOf(Data);
   if Open then fl := DefFlags or fds_Open_Dialog else fl := DefFlags or fds_SaveAs_Dialog;
   StrCopy(szFullFile,Buffer);
  end;
  if (WinFileDlg(HWnd_Desktop,aWindow,Data) <> 0) and (Data.lReturn = did_Ok) then
  begin
   GetFileName := True;
   StrCopy(Buffer,Data.szFullFile);
  end else GetFileName := false;
end;

Function GetFontName(aWindow : HWnd;var Attrs : FAttrs) : Bool;
 var
  Data : FontDlg;
 begin
  FillChar(Data,SizeOf(Data),0);
  with Data do
  begin
   cbSize := SizeOf(Data);
   FAttrs := Attrs;
   hpsScreen := WinGetPS(aWindow);
   pszFamilyName := FAttrs.szFaceName;
   usFamilyBufLen := FaceSize;
   fl := fnts_Center or fnts_InitFromFAttrs;
   clrFore := clr_Black;
   clrBack := sysclr_Window;
  end;
  if (WinFontDlg(HWnd_Desktop,aWindow,Data) <> 0) and (Data.lReturn = did_Ok) then
  begin
   GetFontName := True;
   Attrs := Data.FAttrs;
  end else GetFontName := false;
  WinReleasePS(Data.hpsScreen);
end;

Function OpenColorPal(HiRes : Bool) : Bool;
 begin
  if HiRes then OpenColorPal := WinSetObjectData(WinQueryObject('<WP_HIRESCLRPAL>'),'OPEN=DEFAULT')
  else OpenColorPal := WinSetObjectData(WinQueryObject('<WP_LORESCLRPAL>'),'OPEN=DEFAULT');
end;

Function CreatePopupMenu(Parent : PWindowsObject;ID,Item,Flags : LongInt) : Bool;
 var
  Menu : HWnd;
 begin
  Menu := WinLoadMenu(Parent^.HWindow,Application^.Module,ID);
  CreatePopupMenu := CreatePopupMenu2(Parent,Menu,Item,Flags);
end;

Function CreatePopupMenu2(Parent : PWindowsObject;Menu : HWnd;Item,Flags : LongInt) : Bool;
 var
  Point : PointL;
 begin
  WinQueryPointerPos(HWnd_Desktop,Point);
  WinMapWindowPoints(HWnd_Desktop,Parent^.HWindow,Point,1);
  CreatePopupMenu2 := WinPopupMenu(Parent^.HWindow,Parent^.HWindow,Menu,Point.x,Point.y,Item,Flags);
end;

Function GetFrameHeight(Client : PWindow;ClientHeight : LongInt) : LongInt;
 var
  Swap1,Swap2 : Swp;
 begin
  WinQueryWindowPos(Client^.Parent^.HWindow,Swap1);
  WinQueryWindowPos(Client^.HWindow,Swap2);
  GetFrameHeight := Swap1.cy-Swap2.cy+ClientHeight;
end;

Function GetFrameWidth(Client : PWindow;ClientWidth : LongInt) : LongInt;
 var
  Swap1,Swap2 : Swp;
 begin
  WinQueryWindowPos(Client^.Parent^.HWindow,Swap1);
  WinQueryWindowPos(Client^.HWindow,Swap2);
  GetFrameWidth := Swap1.cx-Swap2.cx+ClientWidth;
end;

Function GetTextWidth(PS : HPS;Text : PChar;TextLen : LongInt) : LongInt;
 var
  Point : array[0..TxtBox_Count]of PointL;
  Width : LongInt;
  P : PChar;
 begin
  if TextLen > 512 then
  begin
   Width := 0;
   P := Text;
   repeat
    if TextLen > 512 then GpiQueryTextBox(PS,512,P,TxtBox_Count,Point[0])
    else GpiQueryTextBox(PS,TextLen,P,TxtBox_Count,Point[0]);
    Inc(Width,Point[TxtBox_TopRight].X-Point[TxtBox_BottomLeft].X);
    Dec(TextLen,512);
    Inc(P,512);
   until TextLen <= 0;
   GetTextWidth := Width;
  end else
  begin
   GpiQueryTextBox(PS,TextLen,Text,TxtBox_Count,Point[0]);
   GetTextWidth := Point[TxtBox_TopRight].X-Point[TxtBox_BottomLeft].X;
  end;
end;

Function GetTextWidth2(Window : HWnd;Text : PChar;TextLen : LongInt) : LongInt;
 var
  PS : HPS;
 begin
  PS := WinGetPS(Window);
  GetTextWidth2 := GetTextWidth(PS,Text,TextLen);
  WinReleasePS(PS);
end;

Function GetTextHeight(PS : HPS;Text : PChar;TextLen : LongInt) : LongInt;
 var
  Point : array[0..TxtBox_Count]of PointL;
  Height,NewHeight : LongInt;
  P : PChar;
 begin
  if TextLen > 512 then
  begin
   Height := 0;
   P := Text;
   repeat
    if TextLen > 512 then GpiQueryTextBox(PS,512,P,TxtBox_Count,Point[0])
    else GpiQueryTextBox(PS,TextLen,P,TxtBox_Count,Point[0]);
    NewHeight := Point[TxtBox_TopRight].Y-Point[TxtBox_BottomLeft].Y;
    if NewHeight > Height then Height := NewHeight;
    Dec(TextLen,512);
    Inc(P,512);
   until TextLen <= 0;
   GetTextHeight := Height;
  end else
  begin
   GpiQueryTextBox(PS,TextLen,Text,TxtBox_Count,Point[0]);
   GetTextHeight := Point[TxtBox_TopRight].Y-Point[TxtBox_BottomLeft].Y;
  end;
end;

Function GetTextHeight2(Window : HWnd;Text : PChar;TextLen : LongInt) : LongInt;
 var
  PS : HPS;
 begin
  PS := WinGetPS(Window);
  GetTextHeight2 := GetTextHeight(PS,Text,TextLen);
  WinReleasePS(PS);
end;

Function GetTextWH(PS : HPS;Text : PChar;TextLen : LongInt;var W,H : LongInt) : Bool;
 var
  Point : array[0..TxtBox_Count]of PointL;
  Width : LongInt;
  Height,NewHeight : LongInt;
  P : PChar;
 begin
  if TextLen > 512 then
  begin
   GetTextWH := True;
   Width := 0;
   Height := 0;
   P := Text;
   repeat
    if TextLen > 512 then GpiQueryTextBox(PS,512,P,TxtBox_Count,Point[0])
    else GpiQueryTextBox(PS,TextLen,P,TxtBox_Count,Point[0]);
    Inc(Width,Point[TxtBox_TopRight].X-Point[TxtBox_BottomLeft].X);
    NewHeight := Point[TxtBox_TopRight].Y-Point[TxtBox_BottomLeft].Y;
    if NewHeight > Height then Height := NewHeight;
    Dec(TextLen,512);
    Inc(P,512);
   until TextLen <= 0;
   W := Width;
   H := Height;
  end else
  begin
   GetTextWH := GpiQueryTextBox(PS,TextLen,Text,TxtBox_Count,Point[0]);
   W := Point[TxtBox_TopRight].X-Point[TxtBox_BottomLeft].X;
   H := Point[TxtBox_TopRight].Y-Point[TxtBox_BottomLeft].Y;
  end;
end;

Function ColorIndex2RGB(CI : LongInt) : LongInt;
 begin
  Case CI of
   clr_White: ColorIndex2RGB := rgb_White;
   clr_Black: ColorIndex2RGB := rgb_Black;
   clr_Blue: ColorIndex2RGB := rgb_Blue;
   clr_Red: ColorIndex2RGB := rgb_Red;
   clr_Pink: ColorIndex2RGB := rgb_Pink;
   clr_Green: ColorIndex2RGB := rgb_Green;
   clr_Cyan: ColorIndex2RGB := rgb_Cyan;
   clr_Yellow: ColorIndex2RGB := rgb_Yellow;
   clr_DarkGray: ColorIndex2RGB :=  $00808080;
   clr_DarkBlue: ColorIndex2RGB :=  $00000080;
   clr_DarkRed: ColorIndex2RGB :=   $00800000;
   clr_DarkPink: ColorIndex2RGB :=  $00800080;
   clr_DarkGreen: ColorIndex2RGB := $00008000;
   clr_DarkCyan: ColorIndex2RGB :=  $00008080;
   clr_Brown: ColorIndex2RGB :=     $00808000;
   clr_PaleGray: ColorIndex2RGB := (204 shl 16)+(204 shl 8)+204;
   else ColorIndex2RGB := 0;
  end;
end;

Function MakeRGB(bRed,bGreen,bBlue : LongInt) : LongInt;
 begin
  RGB2(Result).bRed := bRed;
  RGB2(Result).bGreen := bGreen;
  RGB2(Result).bBlue := bBlue;
  RGB2(Result).fcOptions := 0;
end;

Function DarkerRGB(Color,PerCent : LongInt) : LongInt;
 begin
  RGB2(Color).bBlue := Max(Round(RGB2(Color).bBlue-255/100*PerCent),0);
  RGB2(Color).bGreen := Max(Round(RGB2(Color).bGreen-255/100*PerCent),0);
  RGB2(Color).bRed := Max(Round(RGB2(Color).bRed-255/100*PerCent),0);
  DarkerRGB := Color;
end;

Function LighterRGB(Color,PerCent : LongInt) : LongInt;
 begin
  RGB2(Color).bBlue := Max(Round(RGB2(Color).bBlue+255/100*PerCent),0);
  RGB2(Color).bGreen := Max(Round(RGB2(Color).bGreen+255/100*PerCent),0);
  RGB2(Color).bRed := Max(Round(RGB2(Color).bRed+255/100*PerCent),0);
  LighterRGB := Color;
end;

Function LoWord(x : LongInt) : LongInt;
 begin
  LoWord := x and $0000FFFF;
end;

Function HiWord(x : LongInt) : LongInt;
 begin
  HiWord := x and $FFFF0000;
end;

Function Min(x,y : LongInt) : LongInt;
 begin
  if x < y then Min := x else Min := y;
end;

Function Max(x,y : LongInt) : LongInt;
 begin
  if x > y then Max := x else Max := y;
end;

Function StrPNew(S : String) : PChar;
 var
  P : PChar;
 begin
  if Byte(S[0]) = 0 then StrPNew := nil else
  begin
   GetMem(P,Byte(S[0])+1);
   Move(S[1],P^,Byte(S[0]));
   P[Byte(S[0])] := #0;
   StrPNew := P;
  end;
end;

{ TApplication }

Constructor TApplication.Init(aName : PChar);
 begin
  inherited Init;
  Application := @Self;
  Module := ModuleHandle;
  Name := StrNew(aName);
  LastError := 0;
  HAnchor := WinInitialize(0);
  if HAnchor = 0 then Error(err_Anchor);
  HMsgQ := WinCreateMsgQueue(HAnchor,0);
  if HMsgQ = 0 then Error(err_MsgQ);
  MainWindow := nil;
  FillChar(HelpInfo,SizeOf(HelpInfo),0);
  HelpWnd := 0;
  UseHelp := false;
  InitApplication;
  InitInstance;
end;

Destructor TApplication.Done;
 begin
  if MainWindow <> nil then MainWindow^.CloseWindow;
  if UseHelp then
  begin
   if HelpInfo.PCharHelpLibraryName <> nil then StrDispose(HelpInfo.PCharHelpLibraryName);
   if HelpWnd <> 0 then WinDestroyHelpInstance(HelpWnd);
  end;
  if PMAppWindowList <> nil then
  begin
   Dispose(PMAppWindowList,Done);
   PMAppWindowList := nil;
  end;
  Application := nil;
  if Name <> nil then StrDispose(Name);
  WinDestroyMsgQueue(HMsgQ);
  WinTerminate(HAnchor);
  inherited Done;
end;

Procedure TApplication.SetName(aName : PChar);
 begin
  if Name <> nil then StrDispose(Name);
  Name := aName;
end;

Function TApplication.GetName : PChar;
 begin
  GetName := Name;
end;

Procedure TApplication.InitApplication;
 begin
end;

Procedure TApplication.InitInstance;
 begin
  InitMainWindow;
  MakeWindow(MainWindow);
  if MainWindow = nil then Halt(LastError);
  MainWindow^.Show(CmdShow);
  if UseHelp then
  begin
   InitHelp;
   HelpWnd := WinCreateHelpInstance(HAnchor,HelpInfo);
   if HelpWnd = 0 then Error(err_InitHelp) else WinAssociateHelpInstance(HelpWnd,MainWindow^.HWindow);
  end;
end;

Procedure TApplication.InitMainWindow;
 begin
  MainWindow := New(PFrameWindow,Init(nil,''));
end;

Procedure TApplication.Run;
 begin
  MessageLoop;
end;

Procedure TApplication.MessageLoop;
 var
  Message : QMsg;
 begin
  repeat
   while WinGetMsg(HAnchor,Message,0,0,0) do WinDispatchMsg(Hanchor,Message);
   if MainWindow <> nil then //Close main window
   begin
    if Quit(True) then
    begin
     while WinGetMsg(HAnchor,Message,0,0,0) do WinDispatchMsg(Hanchor,Message);
     Break;
    end;
   end else Break;
  until false;
end;

Function TApplication.MakeWindow(aWindow : PWindowsObject) : PWindowsObject;
 begin
  MakeWindow := nil;
  if aWindow <> nil then
  begin
   if not aWindow^.IsFlagSet(wf_AutoCreate) then Exit;
   if aWindow^.HWindow <> 0 then Exit;
   if not aWindow^.Create then
   begin
    if MainWindow = aWindow then Error(err_MainWindowCreate) else Error(err_WindowCreate);
   end else MakeWindow := aWindow;
  end else if MainWindow = nil then Error(err_MainWindowNil) else Error(err_WindowNil);
end;

Function TApplication.ExecDialog(aDialog : PWindowsObject) : LongInt;
 begin
  if aDialog <> nil then ExecDialog := aDialog^.Execute else
  begin
   Error(err_WindowNil);
   ExecDialog := 0;
  end;
end;

Function TApplication.CanClose : Bool;
 begin
  if MainWindow <> nil then CanClose := MainWindow^.CanClose else CanClose := True;
end;

Function TApplication.Quit(TestCanClose : Bool) : Bool;
 begin
  if not TestCanClose then
  begin
   Quit := True;
   MainWindow^.CloseWindow;
  end else
  begin
   if CanClose then
   begin
    Quit := True;
    MainWindow^.CloseWindow;
   end else Quit := false;
  end;
end;

Function TApplication.LoadString(ID : LongInt;Buffer : PChar;BufferSize : LongInt) : LongInt;
 begin
  if (BufferSize > 0) and (Buffer <> nil) then Buffer[0] := #0;
  LoadString := WinLoadString(HAnchor,Module,ID,BufferSize,Buffer);
end;

Function TApplication.GetStringSize(ID : LongInt) : LongInt;
 var
  P : Pointer;
  x : LongInt;
 begin
  if DosGetResource(ModuleHandle,rt_string,(ID div 16)+1,P) <> no_Error then
  begin
   GetStringSize := 0;
   Exit;
  end;
  Inc(LongInt(P),2);
  for x := 0 to (ID mod 16)-1 do
  begin
   P := StrEnd(P);
   Inc(LongInt(P));
  end;
  GetStringSize := StrLen(P)+1;
end;

Function TApplication.NewString(ID : LongInt) : PChar;
 var
  P : Pointer;
  x : LongInt;
 begin
  if DosGetResource(ModuleHandle,rt_string,(ID div 16)+1,P) <> no_Error then
  begin
   NewString := nil;
   Exit;
  end;
  Inc(LongInt(P),2);
  for x := 0 to (ID mod 16)-1 do
  begin
   P := StrEnd(P);
   Inc(LongInt(P));
  end;
  NewString := StrNew(P);
  DosFreeResource(P);
end;

Procedure TApplication.Error(ErrorCode : LongInt);
 var
  Buffer : PChar;
  BufferSize : LongInt;
  Title : array[0..100]of Char;
  TitleID : LongInt;
 begin
  if ErrorCode = 0 then Exit else LastError := ErrorCode;
  if ErrorCode <= err_InitLast then
  begin
   DosBeep(1000,1000);
   Halt(ErrorCode);
  end;
  BufferSize := 200;
  GetMem(Buffer,BufferSize);
  if LoadString(ErrorCode,Buffer,BufferSize-20) <> 0 then
  begin
   if LoadString(es_ErrorAppend,Title,20) = 0 then StrCat(Buffer,'! Continue?')
   else StrCat(Buffer,Title);
   Case ErrorCode of
    err_MainWindowFirst..err_MainWindowLast: TitleID := es_MainWindowError;
    err_WindowFirst..err_WindowLast: TitleID := es_WindowError;
    err_HelpFirst..err_HelpLast: TitleID := es_HelpError;
    else TitleID := es_UnknownError;
   end;
   if LoadString(TitleID,Title,SizeOf(Title)) = 0 then StrCopy(Title,'Unknown Error');
  end else
  begin
   StrCopy(Title,'Unknown Error');
   StrCopy(Buffer,'Unknown Error! Continue?');
  end;
  if WinMessageBox(HWnd_Desktop,HWnd_Desktop,Buffer,Title,0,mb_ApplModal or mb_Moveable or mb_YesNo or mb_Error) = mbid_No then Halt(ErrorCode);
  FreeMem(Buffer,BufferSize);
end;

Procedure TApplication.InitHelp;
 begin
  with HelpInfo do
  begin
   cb := SizeOf(HelpInfo);
   PCharHelpWindowTitle := Name;
  end;
end;

Function TApplication.HelpError(ErrorCode : LongInt) : LongInt;
 begin
  HelpError := 0;
end;

Function TApplication.SendHelpMsg(Msg : ULong;Mp1,Mp2 : MParam) : LongInt;
 begin
  if HelpWnd <> 0 then SendHelpMsg := WinSendMsg(HelpWnd,Msg,Mp1,Mp2) else SendHelpMsg := 0;
end;

Function TApplication.GetModule : HModule;
 begin
  GetModule := Module;
end;

Function TApplication.SetModule(aModule : HModule) : HModule;
 begin
  SetModule := Module;
  Module := aModule;
end;

{ TThreadObject }

Function TThreadObject.CreateThread(ID,StackSize : LongInt) : TID;
 var
  ProcPointer : Pointer;
  ThreadID : TID;
 begin
  ProcPointer := DMTLookup(id_First+ID,Pointer(Pointer(@Self)^),0);
  if ProcPointer = @TThreadObject.Done then CreateThread := 0 else
  if BeginThread(nil,StackSize,TThreadFunc(ProcPointer),@Self,create_Ready,ThreadID) = 0 then CreateThread := ThreadID else CreateThread := 0;
end;

{ TValidator }

Constructor TValidator.Init(aParent : HWnd);
 begin
  inherited Init;
  Parent := aParent;
  Status := 0;
  Options := 0;
end;

Constructor TValidator.Load(var S : TStream);
 begin
  inherited Init;
  Parent := HWnd_Desktop;
  Status := 0;
  S.Read(Options,SizeOf(Options));
end;

Procedure TValidator.Store(var S : TStream);
 begin
  S.Write(Options,SizeOf(Options));
end;

Procedure TValidator.Error;
 begin
end;

Function TValidator.GetStatus : LongInt;
 begin
  GetStatus := Status;
end;

Function TValidator.SetStatus(aStatus : LongInt) : LongInt;
 begin
  SetStatus := Status;
  Status := aStatus;
end;

Function TValidator.GetOptions : LongInt;
 begin
  GetOptions := Options;
end;

Function TValidator.SetOptions(anOptions : LongInt) : LongInt;
 begin
  SetOptions := Options;
  Options := anOptions;
end;

Function TValidator.GetParent : HWnd;
 begin
  GetParent := Parent;
end;

Function TValidator.SetParent(aParent : HWnd) : HWnd;
 begin
  SetParent := Parent;
  Parent := aParent;
end;

Function TValidator.IsValidInput(Text : PChar;SuppressFill : Bool) : Bool;
 begin
  IsValidInput := True;
end;

Function TValidator.IsValid(Text : PChar) : Bool;
 begin
  IsValid := True;
end;

Function TValidator.Transfer(Text : PChar;Buffer : Pointer;Flag : LongInt) : LongInt;
 begin
  Transfer := 0;
end;

Function TValidator.Valid(Text : PChar) : Bool;
 begin
  Valid := false;
  if not IsValid(Text) then
  begin
   Error;
   Exit;
  end;
  Valid := True;
end;

{ TWindowsObject }

Constructor TWindowsObject.Init(aParent : PWindowsObject);
 begin
  inherited Init;
  Parent := aParent;
  Childlist := nil;
  SiblingList := @Self;
  HWindow := 0;
  ChildNr := 0;
  UserFlags := 0;
  Flags := 0;
  OldWndProc := nil;
  WndProc := nil;
  TransferBuffer := nil;
  EnableAutoCreate;
  InitFlags;
  if Parent <> nil then Parent^.AddChild(@Self);
end;

Destructor TWindowsObject.Done;
 begin
  if HWindow <> 0 then
  begin
   RemoveProperties(HWindow);
   WinSubclassWindow(HWindow,FnWP(OldWndProc));
  end;
  if Parent <> nil then Parent^.RemoveChild(@Self);
  inherited Done;
end;

Constructor TWindowsObject.Load(var S : TStream);
 begin
  TObject.Init;
  HWindow := 0;
  Parent := nil;
  SiblingList := @Self;
  ChildList := nil;
  TransferBuffer := nil;
  WndProc := nil;
  OldWndProc := nil;
  S.Read(UserFlags,SizeOf(UserFlags));
  S.Read(Flags,SizeOf(Flags));
  ChildNr := 0;
  GetChildren(S);
end;

Procedure TWindowsObject.Store(var S : TStream);
 var
  SavedFlags : LongInt;
 begin
  S.Write(UserFlags,SizeOf(UserFlags));
  SavedFlags := Flags;
  if HWindow <> 0 then SavedFlags := SavedFlags or wf_AutoCreate;
  S.Write(SavedFlags,SizeOf(SavedFlags));
  PutChildren(S);
end;

Procedure TWindowsObject.DefWndProc(var Msg: TMessage);
 begin
  with Msg do Result := FnWP(OldWndProc)(Receiver,Message,Param1,Param2);
end;

Procedure TWindowsObject.DefCommandProc(var Msg: TMessage);
 var
  Target : PWindowsObject;
 begin
  if Msg.Receiver = HWindow then Target := nil else if Parent <> nil then Target := Parent else Target := GetObjectPtr(Msg.Receiver);
  if Target = nil then DefWndProc(Msg) else MsgPerform(Target,Msg,cm_First+Msg.Param1Lo,TWindowsObject_DefCommandProc);
end;

Procedure TWindowsObject.DefChildProc(var Msg: TMessage);
 begin
  if IsFlagSet(wf_FrameClient) then MsgPerform(Parent,Msg,id_First+Msg.Param1Lo,TWindowsObject_DefChildProc)
  else DefWndProc(Msg);
end;

Procedure TWindowsObject.DefNotificationProc(var Msg: TMessage);
 begin
  if Parent <> nil then MsgPerform(Parent,Msg,id_First+Msg.Param1Lo,TWindowsObject_DefChildProc);
end;

Procedure TWindowsObject.DefSysWndProc(var Msg : TMessage);
 begin
  with Msg do Result := WinDefWindowProc(Receiver,Message,Param1,Param2);
end;

Procedure TWindowsObject.InitFlags;
 begin
end;

Procedure TWindowsObject.SetFlags(Mask : LongInt;OnOff : Bool);
 begin
  if OnOff then Flags := Flags or Mask else Flags := Flags and not Mask;
end;

Function TWindowsObject.IsFlagSet(Mask : LongInt) : Bool;
 begin
  IsFlagSet := (Flags and Mask) = Mask;
end;

Procedure TWindowsObject.SetUserFlags(Mask : LongInt;OnOff : Bool);
 begin
  if OnOff then UserFlags := UserFlags or Mask else UserFlags := UserFlags and not Mask;
end;

Function TWindowsObject.IsUserFlagSet(Mask : LongInt) : Bool;
 begin
  IsUserFlagSet := (UserFlags and Mask) = Mask;
end;

Function TWindowsObject.FirstThat(Test : Pointer) : PWindowsObject; assembler; {$USES ebx,edi} {$FRAME-}
 var
  Last : Pointer;
 asm
                mov     eax,Self
                mov     eax,[eax].TWindowsObject.ChildList
                test    eax,eax
                jz      @@2
                mov     Last,eax
              @@1:
                mov     ecx,Test
                mov     eax,[eax].TWindowsObject.SiblingList
                push    eax
                push    eax             { [1]:PWindowsObject }
                Call    ecx
                test    al,al
                pop     eax
                jnz     @@2
                cmp     eax,Last
                jne     @@1
                xor     eax,eax
              @@2:
end;

Procedure TWindowsObject.ForEach(Action : Pointer); assembler; {$USES ebx,edi} {$FRAME-}
 var
  Last : Pointer;
 asm
                mov     ecx,Self
                mov     ecx,[ecx].TWindowsObject.ChildList
                jecxz   @@RET
                mov     ebx,Action
                mov     Last,ecx
                mov     ecx,[ecx].TWindowsObject.SiblingList
              @@1:
                cmp     ecx,Last
                je      @@2
                push    [ecx].TWindowsObject.SiblingList
                push    ecx             { [1]:PWindowsObject }
                Call    ebx
                pop     ecx
                jmp     @@1
              @@2:
                push    ecx             { [1]:PWindowsObject }
                Call    ebx
              @@RET:
end;

Function TWindowsObject.Next : PWindowsObject;
 begin
  Next := SiblingList;
end;

Function TWindowsObject.Previous : PWindowsObject;
 var
  x : LongInt;
  aWindow : PWindowsObject;
 begin
  if (SiblingList = @Self) or (Parent = nil) then Previous := nil else
  begin
   aWindow := @Self;
   for x := 1 to Parent^.ChildNr-1 do aWindow := aWindow^.SiblingList;
   Previous := aWindow;
  end;
end;

Procedure TWindowsObject.Focus;
 begin
  WinSetFocus(HWnd_Desktop,HWindow);
end;

Function TWindowsObject.Enable : Bool;
 begin
  if HWindow <> 0 then Enable := WinEnableWindow(HWindow,True)
  else Enable := false;
end;

Function TWindowsObject.Disable : Bool;
 begin
  if HWindow <> 0 then Disable := WinEnableWindow(HWindow,false)
  else Disable := false;
end;

Function TWindowsObject.EnableUpdate : Bool;
 begin
  if HWindow <> 0 then EnableUpdate := WinEnableWindowUpdate(HWindow,True)
  else EnableUpdate := false;
end;

Function TWindowsObject.DisableUpdate : Bool;
 begin
  if HWindow <> 0 then DisableUpdate := WinEnableWindowUpdate(HWindow,false)
  else DisableUpdate := false;
end;

Function TWindowsObject.Update : Bool;
 begin
  Update := WinUpdateWindow(HWindow);
end;

Procedure TWindowsObject.EnableAutoCreate;
 begin
  SetFlags(wf_AutoCreate,True);
end;

Procedure TWindowsObject.DisableAutoCreate;
 begin
  SetFlags(wf_AutoCreate,false);
end;

Procedure TWindowsObject.EnableSubclass;
 begin
  SetFlags(wf_Subclass,True);
end;

Procedure TWindowsObject.DisableSubclass;
 begin
  SetFlags(wf_Subclass,false);
end;

Procedure TWindowsObject.EnableFrameClient;
 begin
  SetFlags(wf_FrameClient,True);
end;

Procedure TWindowsObject.DisableFrameClient;
 begin
  SetFlags(wf_FrameClient,false);
end;

Procedure TWindowsObject.EnableMDIChild;
 begin
  SetFlags(wf_MDIChild,True);
end;

Procedure TWindowsObject.DisableMDIChild;
 begin
  SetFlags(wf_MDIChild,false);
end;

Procedure TWindowsObject.EnableResource;
 begin
  SetFlags(wf_Resource,True);
end;

Procedure TWindowsObject.DisableResource;
 begin
  SetFlags(wf_Resource,false);
end;

Procedure TWindowsObject.EnableTransfer;
 begin
  SetFlags(wf_Transfer,True);
end;

Procedure TWindowsObject.DisableTransfer;
 begin
  SetFlags(wf_Transfer,false);
end;

Procedure TWindowsObject.EnableNotebookMinor;
 begin
  SetFlags(wf_NotebookMinor,True);
end;

Procedure TWindowsObject.DisableNotebookMinor;
 begin
  SetFlags(wf_NotebookMinor,false);
end;

Procedure TWindowsObject.EnableMouseEnterLeave;
 begin
  SetFlags(wf_MouseEnterLeave,True);
end;

Procedure TWindowsObject.DisableMouseEnterLeave;
 begin
  SetFlags(wf_MouseEnterLeave,false);
end;

Function TWindowsObject.Create : Bool;
 begin
  Abstract;
end;

Function TWindowsObject.Execute : LongInt;
 begin
  Abstract;
end;

Procedure TWindowsObject.CreateChildren;
 Procedure CreateChild(aChild : PWindowsObject);
  begin
   Application^.MakeWindow(aChild);
 end;
 begin
  ForEach(@CreateChild);
end;

Function TWindowsObject.GetClassName : PChar;
 begin
  Abstract;
end;

Procedure TWindowsObject.GetChildPtr(var S : TStream;var P);
 var
  Index : LongInt;
 begin
  S.Read(Index,SizeOf(Index));
  if Index = 0 then Pointer(P) := nil else Pointer(P) := At(Index);
end;

Procedure TWindowsObject.PutChildPtr(var S : TStream;P : PWindowsObject);
 var
  Index : LongInt;
 begin
  if P = nil then Index := 0 else Index := IndexOf(P);
  S.Write(Index,SizeOf(Index));
end;

Procedure TWindowsObject.GetSiblingPtr(var S : TStream;var P);
 var
  Index,x : LongInt;
  Window : PWindowsObject;
 begin
  S.Read(Index,SizeOf(Index));
  if Index = 0 then Pointer(P) := nil else
  begin
   Window := SiblingList;
   for x := 1 to Index-1 do Window := Window^.Next;
   Pointer(P) := Window;
  end;
end;

Procedure TWindowsObject.PutSiblingPtr(var S : TStream;P : PWindowsObject);
 var
  Index : LongInt;
 begin
  if P = nil then Index := 0 else Index := Parent^.IndexOf(P);
  S.Write(Index,SizeOf(Index));
end;

Procedure TWindowsObject.Destroy;
 begin
  DestroyChildren;
  if @Self = Application^.MainWindow then
  begin
   WinPostMsg(0,wm_Quit,0,0);
   Application^.MainWindow := nil;
  end;
end;

Procedure TWindowsObject.DestroyChildren;
 Procedure DestroyChild(aChild : PWindowsObject);
  begin
   aChild^.CloseWindow;
 end;
 begin
  ForEach(@DestroyChild);
end;

Procedure TWindowsObject.CloseWindow;
 begin
  Abstract;
end;

Function TWindowsObject.GetID : LongInt;
 begin
  GetID := -1;
end;

Procedure TWindowsObject.SetID(aID : LongInt);
 begin
  Abstract;
end;

Function TWindowsObject.ChildWithID(ID : LongInt) : PWindowsObject;
 Function IsItThisChild(P : PWindowsObject): Bool;
  begin
   IsItThisChild := P^.GetID = ID;
 end;
 begin
  ChildWithID := FirstThat(@IsItThisChild);
end;

Procedure TWindowsObject.SetupWindow;
 begin
  CreateChildren;
  TransferData(tf_SetData);
end;

Procedure TWindowsObject.Show(ShowCmd : LongInt);
 begin
  WinSetWindowPos(HWindow,0,0,0,0,0,ShowCmd);
end;

Function TWindowsObject.CanClose : Bool;
 Function CannotCloseChild(P : PWindowsObject) : Bool;
  begin
   CannotCloseChild := (P^.HWindow <> 0) and not P^.CanClose;
  end;
 begin
  CanClose := FirstThat(@CannotCloseChild) = nil;
end;

Function TWindowsObject.Transfer(DataPtr : Pointer;TransferFlag : LongInt) : LongInt;
 begin
  Transfer := 0;
end;

Procedure TWindowsObject.TransferData(Direction : LongInt);
 var
  DataPtr : Pointer;
 Procedure TransferDataChild(aChild : PWindowsObject);
  begin
   if aChild^.IsFlagSet(wf_Transfer) then Inc(LongInt(DataPtr),aChild^.Transfer(DataPtr,Direction));
 end;
 begin
  if TransferBuffer <> nil then
  begin
   DataPtr := TransferBuffer;
   ForEach(@TransferDataChild);
  end;
end;

Procedure TWindowsObject.GetChildren(var S : TStream);
 var
  ChildCount,x : LongInt;
  Child : PWindowsObject;
 begin
  S.Read(ChildCount,SizeOf(ChildCount));
  for x := 1 to ChildCount do
  begin
   Child := PWindowsObject(S.Get);
   Child^.Parent := @Self;
   AddChild(Child);
  end;
end;

Procedure TWindowsObject.PutChildren(var S : TStream);
 Procedure DoPutChild(P : PWindowsObject);
  begin
   S.Put(P);
 end;
 begin
  S.Write(ChildNr,SizeOf(ChildNr));
  ForEach(@DoPutChild);
end;

Procedure TWindowsObject.AddChild(aChild : PWindowsObject);
 begin
  if aChild <> nil then
  begin
   if ChildList = nil then
   begin
    ChildList := aChild;
    aChild^.SiblingList := aChild;
   end else
   begin
    aChild^.SiblingList := ChildList^.SiblingList;
    ChildList^.SiblingList := aChild;
    ChildList := aChild;
   end;
   Inc(ChildNr);
  end;
end;

Procedure TWindowsObject.RemoveChild(aChild : PWindowsObject);
 var
  x : LongInt;
  aWindow : PWindowsObject;
 begin
  if aChild = nil then Exit;
  aWindow := ChildList;
  for x := 1 to ChildNr do
  begin
   if aWindow^.SiblingList = aChild then
   begin
    Dec(ChildNr);
    if ChildNr = 0 then ChildList := nil else
    begin
     if aChild = ChildList then ChildList := aWindow;
     aWindow^.SiblingList := aChild^.SiblingList;
     Break;
    end;
   end;
   aWindow := aWindow^.SiblingList;
  end;
end;

Function TWindowsObject.IndexOf(P : PWindowsObject) : LongInt; assembler; {$USES None} {$FRAME-}
 asm
                mov     eax,Self
                mov     eax,[eax].TWindowsObject.ChildList
                test    eax,eax
                jz      @@2
                mov     edx,eax
                mov     ecx,eax
                xor     eax,eax
              @@1:
                inc     eax
                mov     edx,[edx].TWindowsObject.SiblingList
                cmp     edx,P
                je      @@2
                cmp     edx,ecx
                jne     @@1
                xor     eax,eax
              @@2:
end;

Function TWindowsObject.At(I : LongInt) : PWindowsObject; assembler; {$USES None} {$FRAME-}
 asm
                mov     eax,Self
                mov     eax,[eax].TWindowsObject.ChildList
                test    eax,eax
                jz      @@2
                mov     ecx,I
              @@1:
                mov     eax,[eax].TWindowsObject.SiblingList
                loop    @@1
              @@2:
end;

Function TWindowsObject.GetHParent : HWnd;
 begin
  if Parent <> nil then GetHParent := Parent^.HWindow else if IsFlagSet(wf_ObjectWindow) then GetHParent := HWnd_Object else GetHParent := HWnd_Desktop;
end;

Function TWindowsObject.GetHOwner : HWnd;
 begin
  if IsFlagSet(wf_ObjectWindow) then GetHOwner := 0 else GetHOwner := GetHParent;
end;

Procedure TWindowsObject.SaveApplication;
 begin
end;

Procedure TWindowsObject.SaveWindow;
 begin
end;

Function TWindowsObject.GetFrame : PFrameWindow;
 var
  Window : PWindowsObject;
 begin
  if IsFlagSet(wf_Frame) then GetFrame := @Self else
  begin
   Window := @Self;
   repeat
    Window := Window^.Parent;
   until (Window = nil) or Window^.IsFlagSet(wf_Frame);
   GetFrame := PFrameWindow(Window);
  end;
end;

Function TWindowsObject.GetFocusChild : HWnd;
 begin
  GetFocusChild := WinQueryWindowULong(HWindow,qwl_HWndFocusSave);
end;

Procedure TWindowsObject.SetFocusChild(aChild : HWnd);
 begin
  WinSetWindowULong(HWindow,qwl_HWndFocusSave,aChild);
end;

Function TWindowsObject.GetFocusChildPtr : PWindowsObject;
 begin
  GetFocusChildPtr := GetObjectPtr(GetFocusChild);
end;

Procedure TWindowsObject.SetFocusChildPtr(aChild : PWindowsObject);
 begin
  SetFocusChild(aChild^.HWindow);
end;

Function TWindowsObject.CreateThread(ID,StackSize : LongInt) : TID;
 var
  ProcPointer : Pointer;
  ThreadID : TID;
 begin
  ProcPointer := DMTLookup(id_First+ID,Pointer(Pointer(@Self)^),TWindowsObject_DefCommandProc);
  if ProcPointer = @TWindowsObject.DefCommandProc then CreateThread := 0 else
  if BeginThread(nil,StackSize,TThreadFunc(ProcPointer),@Self,create_Ready,ThreadID) = 0 then CreateThread := ThreadID else CreateThread := 0;
end;

Function TWindowsObject.SetPresParam(AttrType,Len : LongInt;Value : Pointer) : Bool;
 begin
  SetPresParam := WinSetPresParam(HWindow,AttrType,Len,Value);
end;

Function TWindowsObject.GetPresParam(First,Second : LongInt;AttrType : PLongInt;Len : LongInt;Value : Pointer;Options : LongInt) : LongInt;
 begin
  GetPresParam := WinQueryPresParam(HWindow,First,Second,PULong(AttrType),Len,Value,Options);
end;

Function TWindowsObject.RemovePresParam(AttrType : LongInt) : Bool;
 begin
  RemovePresParam := WinRemovePresParam(HWindow,AttrType);
end;

Function TWindowsObject.Hide : Bool;
 begin
  Hide := WinSetWindowPos(HWindow,0,0,0,0,0,swp_Hide);
end;

Function TWindowsObject.Minimize : Bool;
 begin
  Minimize := WinSetWindowPos(HWindow,0,0,0,0,0,swp_Minimize);
end;

Function TWindowsObject.Maximize : Bool;
 begin
  Maximize := WinSetWindowPos(HWindow,0,0,0,0,0,swp_Maximize);
end;

Function TWindowsObject.Restore : Bool;
 begin
  Restore := WinSetWindowPos(HWindow,0,0,0,0,0,swp_Restore);
end;

Function TWindowsObject.SetZOrder(InsertBehind : PWindowsObject) : Bool;
 begin
  SetZOrder := WinSetWindowPos(HWindow,InsertBehind^.HWindow,0,0,0,0,swp_ZOrder);
end;

Function TWindowsObject.SetZOrderTop : Bool;
 begin
  SetZOrderTop := WinSetWindowPos(HWindow,HWnd_Top,0,0,0,0,swp_ZOrder);
end;

Function TWindowsObject.SetZOrderBottom : Bool;
 begin
  SetZOrderBottom := WinSetWindowPos(HWindow,HWnd_Bottom,0,0,0,0,swp_ZOrder);
end;

Function TWindowsObject.Redraw : Bool;
 begin
  Redraw := WinInvalidateRect(HWindow,nil,false);
end;

Function TWindowsObject.RedrawAll : Bool;
 begin
  RedrawAll := WinInvalidateRect(HWindow,nil,True);
end;

Procedure TWindowsObject.MouseEnterLeave(Enter : Bool;Child : PWindowsObject);
 begin
end;

Procedure TWindowsObject.WMClose(var Msg : TMessage);
 var
  WillClose : Bool;
 begin
  if Application^.MainWindow = @Self then WillClose := Application^.CanClose
  else if IsFlagSet(wf_FrameClient) then WillClose := Parent^.CanClose
  else WillClose := CanClose;
  if WillClose then
  begin
   if IsFlagSet(wf_FrameClient) then Parent^.CloseWindow else CloseWindow;
   Msg.Result := 0;
  end else Msg.Result := LongInt(True);
end;

Procedure TWindowsObject.WMDestroy(var Msg : TMessage);
 begin
  SaveWindow;
  RemoveProperties(HWindow);
  Destroy;
  HWindow := 0;
  Free;
end;

Procedure TWindowsObject.WMCommand(var Msg : TMessage);
 var
  FocusWindow : HWnd;
  FocusChild : PWindowsObject;
 Function FindFocusChild(aChild : PWindowsObject) : Bool;
  begin
   FindFocusChild := aChild^.HWindow = FocusWindow;
 end;
 begin
  Case Msg.Param2Lo  of
   cmdsrc_Menu,cmdsrc_Accelerator: begin
                                    FocusWindow := WinQueryFocus(HWnd_Desktop);
                                    FocusChild := GetObjectPtr(FocusWindow);
                                    if FocusChild = nil then FocusChild := @Self;
                                    MsgPerform(FocusChild,Msg,cm_First+Msg.Param1Lo,TWindowsObject_DefCommandProc);
                                   end;
   cmdsrc_PushButton: begin
                       FocusWindow := WinQueryFocus(HWnd_Desktop);
                       FocusChild := FirstThat(@FindFocusChild);
                       if FocusChild <> nil then MsgPerform(FocusChild,Msg,nf_First+bn_Clicked,TWindowsObject_DefNotificationProc)
                       else MsgPerform(@Self,Msg,id_First+Msg.Param1Lo,TWindowsObject_DefChildProc);
                      end;
   else DefWndProc(Msg);
  end;
end;

Procedure TWindowsObject.WMControl(var Msg : TMessage);
 var
  FocusChild : PWindowsObject;
 begin
  FocusChild := ChildWithID(Msg.Param1Lo);
  if FocusChild <> nil then MsgPerform(FocusChild,Msg,nf_First+Msg.Param1Hi,TWindowsObject_DefNotificationProc)
  else MsgPerform(@Self,Msg,id_First+Msg.Param1Lo,TWindowsObject_DefChildProc);
end;

Procedure TWindowsObject.WMSaveApplication(var Msg : TMessage);
 begin
  DefWndProc(Msg);
  SaveApplication;
end;

Procedure TWindowsObject.WMDrawItem(var Msg : TMessage);
 var
  Child : PWindowsObject;
 begin
  Child := ChildWithID(Msg.Param1Lo);
  if Child <> nil then MsgPerform(Child,Msg,wm_DrawItem,TWindowsObject_DefWndProc)
  else DefWndProc(Msg);
end;

Procedure TWindowsObject.WMMeasureItem(var Msg : TMessage);
 var
  Child : PWindowsObject;
 begin
  Child := ChildWithID(Msg.Param1Lo);
  if Child <> nil then MsgPerform(Child,Msg,wm_MeasureItem,TWindowsObject_DefWndProc)
  else DefWndProc(Msg);
end;

Procedure TWindowsObject.WMMouseEnter(var Msg : TMessage);
 begin
  if (Parent <> nil) and IsFlagSet(wf_MouseEnterLeave) then Parent^.MouseEnterLeave(True,@Self);
  DefWndProc(Msg);
end;

Procedure TWindowsObject.WMMouseLeave(var Msg : TMessage);
 begin
  if (Parent <> nil) and IsFlagSet(wf_MouseEnterLeave) then Parent^.MouseEnterLeave(false,@Self);
  DefWndProc(Msg);
end;

Procedure TWindowsObject.HMError(var Msg : TMessage);
 begin
  Msg.Result := Application^.HelpError(Msg.Param1);
end;

Procedure TWindowsObject.CMExit(var Msg : TMessage);
 begin
  Application^.Quit(True);
end;

{ TWindow }

Constructor TWindow.Init(aParent : PWindowsObject;aTitle : PChar);
 begin
  inherited Init(aParent);
  OldWndProc := @WinDefWindowProc;
  WndProc := PMAppWndProc;
  with Attr do
  begin
   ClassStyle := cs_SizeRedraw or cs_MoveNotify;
   if IsFlagSet(wf_Frame) then Style := ws_Visible or ws_SyncPaint else Style := ws_Visible or ws_ClipSiblings or ws_SyncPaint; // ws_SaveBits deleted
   ID := -1;
   Title := StrNew(aTitle);
   X := -1;
   Y := -1;
   W := -1;
   H := -1;
   Data := nil;
   Params := nil;
   Module := Application^.GetModule;
  end;
end;

Constructor TWindow.InitResource(aParent : PWindowsObject;ResourceID : LongInt);
 begin
  TWindowsObject.Init(aParent);
  OldWndProc := nil;
  WndProc := PMAppWndProc;
  EnableResource;
  with Attr do
  begin
   ClassStyle := 0;
   Style := 0;
   ID := ResourceID;
   Title := nil;
   X := -1;
   Y := -1;
   W := -1;
   H := -1;
   Data := nil;
   Params := nil;
   Module := 0;
  end;
end;

Destructor TWindow.Done;
 begin
  if Attr.Title <> nil then StrDispose(Attr.Title);
  inherited Done;
end;

Constructor TWindow.Load(var S : TStream);
 begin
  inherited Load(S);
  if IsFlagSet(wf_Resource) then
  begin
   OldWndProc := nil;
   FillChar(Attr,SizeOf(Attr),0);
   with Attr do
   begin
    X := -1;
    Y := -1;
    W := -1;
    H := -1;
   end;
  end else
  begin
   with Attr do
   begin
    S.Read(ClassStyle,SizeOf(ClassStyle));
    S.Read(Style,SizeOf(Style));
    Title := S.StrRead;
    S.Read(X,SizeOf(X));
    S.Read(Y,SizeOf(Y));
    S.Read(W,SizeOf(W));
    S.Read(H,SizeOf(H));
    Data := nil;
    Params := nil;
    Module := 0;
   end;
   OldWndProc := @WinDefWindowProc;
  end;
  WndProc := PMAppWndProc;
  S.Read(Attr.ID,SizeOf(Attr.ID));
end;

Procedure TWindow.Store(var S : TStream);
 var
  SaveStyle : LongInt;
  Restored : Bool;
  RX,RY,RW,RH : LongInt;
 begin
  inherited Store(S);
  if not IsFlagSet(wf_Resource) then with Attr do
  begin
   S.Write(ClassStyle,SizeOf(ClassStyle));
   SaveStyle := Style and not (ws_Minimized or ws_Maximized);
   if HWindow <> 0 then if IsMinimized(HWindow) then
   begin
    SaveStyle := SaveStyle or ws_Minimized;
    Restored := false;
   end else if IsMaximized(HWindow) then
   begin
    SaveStyle := SaveStyle or ws_Maximized;
    Restored := false;
   end else Restored := True else Restored := True;
   S.Write(SaveStyle,SizeOf(SaveStyle));
   S.StrWrite(Title);
   if Restored then
   begin
    S.Write(X,SizeOf(X));
    S.Write(Y,SizeOf(Y));
    S.Write(W,SizeOf(W));
    S.Write(H,SizeOf(H));
   end else
   begin
    RX := WinQueryWindowUShort(HWindow,qws_xRestore);
    RY := WinQueryWindowUShort(HWindow,qws_yRestore);
    S.Write(RX,SizeOf(RX));
    S.Write(RY,SizeOf(RY));
    RW := WinQueryWindowUShort(HWindow,qws_cxRestore);
    RH := WinQueryWindowUShort(HWindow,qws_cyRestore);
    S.Write(RW,SizeOf(RW));
    S.Write(RH,SizeOf(RH));
   end;
  end;
  S.Write(Attr.ID,SizeOf(Attr.ID));
end;

Procedure TWindow.EnableReRegister;
 begin
  SetFlags(wf_ReRegister,True);
end;

Procedure TWindow.DisableReRegister;
 begin
  SetFlags(wf_ReRegister,false);
end;

Function TWindow.Create : Bool;
 begin
  if IsFlagSet(wf_FrameClient) then
  begin
   Create := True;
   Exit;
  end;
  if not IsFlagSet(wf_Resource) then
  begin
   CreationWindow := @Self;
   if not Register then
   begin
    Create := false;
    Exit;
   end;
   if IsFlagSet(wf_ObjectWindow) then
   begin
    HWindow := WinCreateWindow(HWnd_Object,GetClassName,Attr.Title,0,0,0,0,0,0,HWnd_Top,Attr.ID,Attr.Data,Attr.Params);
   end else
   begin
    HWindow := WinCreateWindow(GetHParent,GetClassName,Attr.Title,Attr.Style,Attr.X,Attr.Y,Attr.W,Attr.H,GetHOwner,HWnd_Top,Attr.ID,Attr.Data,Attr.Params);
   end;
   if HWindow = 0 then
   begin
    Create := false;
    Exit;
   end;
   if IsFlagSet(wf_Subclass) then
   begin
    AttachProperties(HWindow,@Self);
    OldWndProc := WinSubclassWindow(HWindow,WndProc);
    SetupWindow;
   end;
  end else
  begin
   HWindow := WinWindowFromID(GetHParent,Attr.ID);
   if HWindow = 0 then
   begin
    Create := false;
    Exit;
   end;
   AttachProperties(HWindow,@Self);
   OldWndProc := WinSubclassWindow(HWindow,WndProc);
   if OldWndProc = @WndProc then OldWndProc := @WinDefWindowProc;
   SetupWindow;
  end;
  Create := True;
end;

Function TWindow.Register : Bool;
 var
  ClassInf : ClassInfo;
 begin
  if IsFlagSet(wf_ReRegister) or (not WinQueryClassInfo(HAnchor,GetClassName,ClassInf)) then
  begin
   Register := WinRegisterClass(HAnchor,GetClassName,WndProc,Attr.ClassStyle,SizeOf(Pointer))
  end else
  begin
   if @ClassInf.pfnWindowProc <> @WndProc then EnableSubclass;
   Register := True;
  end;
end;

Procedure TWindow.CloseWindow;
 begin
  WinDestroyWindow(HWindow);
end;

Procedure TWindow.SetupWindow;
 var
  aX,aY,aW,aH : LongInt;
 begin
  inherited SetupWindow;
  if not IsFlagSet(wf_FrameClient) then
  with Attr do if (X <> -1) or (Y <> -1) or (W <> -1) or (H <> -1) then
  begin
   if Style and ws_Minimized = ws_Minimized then
   begin
    aX := X;
    aY := Y;
    aW := W;
    aH := H;
    WinSetWindowPos(HWindow,0,0,0,0,0,swp_Minimize);
    WinSetWindowUShort(HWindow,qws_xRestore,SmallWord(aX));
    WinSetWindowUShort(HWindow,qws_yRestore,SmallWord(aY));
    WinSetWindowUShort(HWindow,qws_cxRestore,SmallWord(aW));
    WinSetWindowUShort(HWindow,qws_cyRestore,SmallWord(aH));
   end else if Style and ws_Maximized = ws_Maximized then
   begin
    aX := X;
    aY := Y;
    aW := W;
    aH := H;
    WinSetWindowPos(HWindow,0,0,0,0,0,swp_Maximize);
    WinSetWindowUShort(HWindow,qws_xRestore,SmallWord(aX));
    WinSetWindowUShort(HWindow,qws_yRestore,SmallWord(aY));
    WinSetWindowUShort(HWindow,qws_cxRestore,SmallWord(aW));
    WinSetWindowUShort(HWindow,qws_cyRestore,SmallWord(aH));
   end else WinSetWindowPos(HWindow,0,X,Y,W,H,swp_Size or swp_Move);
  end;
  UpdateWindowRect;
end;

Function TWindow.GetClassName : PChar;
 begin
  GetClassName := 'CB Window';
end;

Function TWindow.GetID : LongInt;
 begin
  GetID := Attr.ID;
end;

Procedure TWindow.SetID(aID : LongInt);
 begin
  Attr.ID := aID;
  WinSetWindowUShort(HWindow,qws_ID,Attr.ID);
end;

Procedure TWindow.SetCaption(aTitle : PChar);
 begin
  with Attr do
  begin
   if Title <> nil then StrDispose(Title);
   Title := StrNew(aTitle);
   if HWindow <> 0 then WinSetWindowText(HWindow,Title);
  end;
end;

Procedure TWindow.UpdateWindowRect;
 var
  Swap : Swp;
 begin
  WinQueryWindowPos(HWindow,Swap);
  Attr.X := Swap.X;
  Attr.Y := Swap.Y;
  Attr.W := Swap.cX;
  Attr.H := Swap.cY;
end;

Function TWindow.SendControl(Code : SmallInt;Info : LongInt) : LongInt;
 begin
  if Parent <> nil then SendControl := WinSendMsg(GetHParent,wm_Control,mpFrom2Short(SmallWord(Attr.ID),Code),Info) else SendControl := 0;
end;

Function TWindow.PostControl(Code : SmallInt;Info : LongInt) : Bool;
 begin
  if Parent <> nil then PostControl := WinPostMsg(GetHParent,wm_Control,mpFrom2Short(SmallWord(Attr.ID),Code),Info) else PostControl := false;
end;

Procedure TWindow.DispatchScroll(var Msg : TMessage);
 var
  FocusChld : PWindowsObject;
 begin
  FocusChld := ChildWithID(Msg.Param1Lo);
  if FocusChld <> nil then MsgPerform(FocusChld,Msg,nf_First+Msg.Param2Hi,TWindowsObject_DefNotificationProc)
  else MsgPerform(@Self,Msg,id_First+Msg.Param1Lo,TWindowsObject_DefCommandProc);
end;

Procedure TWindow.WMPaint(var Msg : TMessage);
 var
  PS : HPS;
  Rect : RectL;
 begin
  PS := WinBeginPaint(HWindow,0,@Rect);
  if IsFlagSet(wf_FrameClient) and (PFrameWindow(Parent)^.Scroller <> nil) then
  begin
   PFrameWindow(Parent)^.Scroller^.BeginView(PS,Rect);
   Paint(PS,Rect);
  end else Paint(PS,Rect);
  WinEndPaint(PS);
end;

Procedure TWindow.Paint(PS : HPS;var Rect : RectL);
 begin
  WinFillRect(PS,Rect,sysclr_Window);
end;

Procedure TWindow.WMHScroll(var Msg : TMessage);
 begin
  DispatchScroll(Msg);
end;

Procedure TWindow.WMVScroll(var Msg : TMessage);
 begin
  DispatchScroll(Msg);
end;

Procedure TWindow.WMCreate(var Msg : TMessage);
 begin
  if not IsFlagSet(wf_FrameClient) then SetupWindow;
  Msg.Result := 0;
end;

Procedure TWindow.SizeChanged(OldW,OldH : LongInt);
 begin
end;

Procedure TWindow.PositionChanged(OldX,OldY : LongInt);
 begin
end;

Procedure TWindow.WMSize(var Msg : TMessage);
 var
  OldW,OldH : LongInt;
 begin
  OldW := SmallInt(Msg.Param1Lo);
  OldH := SmallInt(Msg.Param1Hi);
  Attr.W := SmallInt(Msg.Param2Lo);
  Attr.H := SmallInt(Msg.Param2Hi);
  DefWndProc(Msg);
  if (OldW <> Attr.W) or (OldH <> Attr.H) then SizeChanged(OldW,OldH);
end;

Procedure TWindow.WMButton1Down(var Msg : TMessage);
 var
  LoopMsg : QMsg;
 begin
  if IsFlagSet(wf_FrameClient) and (PFrameWindow(Parent)^.Scroller <> nil) and PFrameWindow(Parent)^.Scroller^.AutoMode then
  begin
   WinSetCapture(HWnd_Desktop,HWindow);
   repeat
    if WinPeekMsg(HAnchor,LoopMsg,0,0,0,pm_Remove) then WinDispatchMsg(HAnchor,LoopMsg);
    PFrameWindow(Parent)^.Scroller^.AutoScroll;
   until LoopMsg.Msg = wm_Button1Up;
   WinSetCapture(HWnd_Desktop,0);
  end;
  DefWndProc(Msg);
end;

Procedure TWindow.WMWindowPosChanged(var Msg : TMessage);
 var
  Swp : PSwp;
  OldW,OldH : LongInt;
  OldX,OldY : LongInt;
 begin
  DefWndProc(Msg);
  Swp := PSwp(Msg.Param1);
  if (Swp^.fl and swp_Size) = swp_Size then
  begin
   OldW := Attr.W;
   OldH := Attr.H;
   Attr.W := Swp^.cx;
   Attr.H := Swp^.cy;
   if (OldW <> Attr.W) or (OldH <> Attr.H) then SizeChanged(OldW,OldH);
  end;
  if (Swp^.fl and swp_Move) = swp_Move then
  begin
   OldX := Attr.X;
   OldY := Attr.Y;
   Attr.X := Swp^.X;
   Attr.Y := Swp^.Y;
   if (OldX <> Attr.X) or (OldY <> Attr.Y) then PositionChanged(OldX,OldY);
  end;
end;

{ TObjectWindow }

Constructor TObjectWindow.Init(aTitle : PChar);
 begin
  inherited Init(nil,aTitle);
  EnableObjectWindow;
end;

Constructor TObjectWindow.InitResource(ResourceID : LongInt);
 begin
  inherited InitResource(nil,ResourceID);
  EnableObjectWindow;
end;

Function TObjectWindow.GetClassName : PChar;
 begin
  GetClassName := 'CB Object Window';
end;

Procedure TObjectWindow.EnableObjectWindow;
 begin
  SetFlags(wf_ObjectWindow,True);
end;

Procedure TObjectWindow.DisableObjectWindow;
 begin
  SetFlags(wf_ObjectWindow,false);
end;

{ TFrameControl }

Constructor TFrameControl.Init(aParent : PWindowsObject;aTitle : PChar);
 begin
  inherited Init(aParent,aTitle);
  Attr.Style := Attr.Style or fs_NoByteAlign;
end;

Procedure TFrameControl.EnableFrameControl;
 begin
  SetFlags(wf_FrameControl,True);
end;

Procedure TFrameControl.DisableFrameControl;
 begin
  SetFlags(wf_FrameControl,false);
end;

Procedure TFrameControl.InitFlags;
 begin
  EnableFrameControl;
end;

Procedure TFrameControl.SetupWindow;
 begin
  inherited SetupWindow;
  UpdateFrame;
end;

Function TFrameControl.Format(Param : Pointer;Items : SmallWord;Client,Control : PSwp;ClientRect : PRectL) : Bool;
 begin
  WinQueryWindowPos(HWindow,Control^);
end;

Function TFrameControl.CalcFrameRect(Rect : PRectL;IsFrame : Bool) : Bool;
 begin
  Abstract;
end;

Function TFrameControl.GetX : LongInt;
 begin
  GetX := Attr.X;
end;

Function TFrameControl.GetY : LongInt;
 begin
  GetY := Attr.Y;
end;

Function TFrameControl.GetMinHeight : LongInt;
 begin
  Abstract;
end;

Function TFrameControl.GetMinWidth : LongInt;
 begin
  Abstract;
end;

Function TFrameControl.ShowWindow(aShow : Bool) : Bool;
 var
  OldShow : Bool;
 begin
  OldShow := WinIsWindowVisible(HWindow);
  if WinShowWindow(HWindow,aShow) then if OldShow <> aShow then UpdateFrame;
  ShowWindow := OldShow;
end;

Procedure TFrameControl.UpdateFrame;
 begin
  WinSendMsg(GetHParent,wm_UpdateFrame,0,0);
end;

Procedure TFrameControl.WMDestroy(var Msg : TMessage);
 begin
  UpdateFrame;
  inherited WMDestroy(Msg);
end;

Procedure TFrameControl.WMCalcFrameRect(var Msg : TMessage);
 begin
  DefWndProc(Msg);
  Msg.Result := LongInt(CalcFrameRect(PRectL(Msg.Param1),Bool(Msg.Param1Lo)));
end;

{ TFrameWindow }

Constructor TFrameWindow.Init(aParent : PWindowsObject;aTitle : PChar);
 begin
  inherited Init(aParent,aTitle);
  flCreate := fcf_MinMax or fcf_SizeBorder or fcf_SysMenu or fcf_TitleBar
              or fcf_ShellPosition or fcf_TaskList or fcf_NoByteAlign or fcf_AutoIcon;
  Scroller := nil;
  Controls := 0;
  EnableFrame;
  EnableSubclass;
  InitClientWindow;
  if ClientWnd = nil then
  begin
   Application^.Error(err_ClientWindowNil);
   Done;
   fail;
  end else
  begin
   ClientWnd^.EnableFrameClient;
   ClientWnd^.Attr.ID := fid_Client;
  end;
end;

Destructor TFrameWindow.Done;
 begin
  if Scroller <> nil then Dispose(Scroller,Done);
  inherited Done;
end;

Constructor TFrameWindow.Load(var S : TStream);
 begin
  Controls := 0;
  inherited Load(S);
  GetChildPtr(S,ClientWnd);
  S.Read(flCreate,SizeOf(flCreate));
  Scroller := PScroller(S.Get);
  if Scroller <> nil then Scroller^.Window := @Self;
end;

Procedure TFrameWindow.Store(var S : TStream);
 var
  CreateFlags : LongInt;
 begin
  inherited Store(S);
  PutChildPtr(S,ClientWnd);
  CreateFlags := flCreate and not fcf_ShellPosition;
  S.Write(CreateFlags,SizeOf(CreateFlags));
  S.Put(Scroller);
end;

Procedure TFrameWindow.EnableFrame;
 begin
  SetFlags(wf_Frame,True);
end;

Procedure TFrameWindow.DisableFrame;
 begin
  SetFlags(wf_Frame,false);
end;

Procedure TFrameWindow.EnablePaintClientLast;
 begin
  SetFlags(wf_PaintClientLast,True);
end;

Procedure TFrameWindow.DisablePaintClientLast;
 begin
  SetFlags(wf_PaintClientLast,false);
end;

Procedure TFrameWindow.InitClientWindow;
 begin
  ClientWnd := New(PWindow,Init(@Self,nil));
end;

Function TFrameWindow.GetClient : PWindow;
 begin
  GetClient := ClientWnd;
end;

Function TFrameWindow.Create : Bool;
 begin
  CreationWindow := ClientWnd;
  if not ClientWnd^.Register then
  begin
   Create := false;
   Exit;
  end;
  HWindow := WinCreateStdWindow(GetHParent,Attr.Style,flCreate,ClientWnd^.GetClassName,Attr.Title,ClientWnd^.Attr.Style,Attr.Module,Attr.ID,@ClientWnd^.HWindow);
  if HWindow = 0 then
  begin
   Create := false;
   Exit;
  end;
  Application^.MakeWindow(ClientWnd);
  AttachProperties(HWindow,@Self);
  OldWndProc := WinSubclassWindow(HWindow,WndProc);
  if ClientWnd^.IsFlagSet(wf_Subclass) then
  begin
   AttachProperties(ClientWnd^.HWindow,ClientWnd);
   ClientWnd^.OldWndProc := WinSubclassWindow(ClientWnd^.HWindow,ClientWnd^.WndProc);
  end;
  WinSetOwner(ClientWnd^.HWindow,HWindow);
  SetupWindow;
  Create := True;
end;

Procedure TFrameWindow.SetupWindow;
 Procedure ChangeSysMenu;
  var
   SysMenu : PMenu;
   Char50 : array[0..50]of Char;
   Char100 : array[0..100]of Char;
   P : PChar;
  begin
   SysMenu := New(PMenu,Init(@Self));
   SysMenu^.InitSysMenu;
   Application^.LoadString(rs_MDIRestore,Char50,SizeOf(Char50));
   SysMenu^.GetText(sc_Restore,SizeOf(Char100),Char100);
   P := StrPos(Char100,#9#0);
   if P <> nil then StrCopy(P+1,Char50) else
   begin
    StrCat(P,#9#0);
    StrCat(P,Char50);
   end;
   SysMenu^.SetText(sc_Restore,Char100);
   Application^.LoadString(rs_MDIMove,Char50,SizeOf(Char50));
   SysMenu^.GetText(sc_Move,SizeOf(Char100),Char100);
   P := StrPos(Char100,#9#0);
   if P <> nil then StrCopy(P+1,Char50) else
   begin
    StrCat(P,#9#0);
    StrCat(P,Char50);
   end;
   SysMenu^.SetText(sc_Move,Char100);
   Application^.LoadString(rs_MDISize,Char50,SizeOf(Char50));
   SysMenu^.GetText(sc_Size,SizeOf(Char100),Char100);
   P := StrPos(Char100,#9#0);
   if P <> nil then StrCopy(P+1,Char50) else
   begin
    StrCat(P,#9#0);
    StrCat(P,Char50);
   end;
   SysMenu^.SetText(sc_Size,Char100);
   Application^.LoadString(rs_MDIMinimize,Char50,SizeOf(Char50));
   SysMenu^.GetText(sc_Minimize,SizeOf(Char100),Char100);
   P := StrPos(Char100,#9#0);
   if P <> nil then StrCopy(P+1,Char50) else
   begin
    StrCat(P,#9#0);
    StrCat(P,Char50);
   end;
   SysMenu^.SetText(sc_Minimize,Char100);
   Application^.LoadString(rs_MDIMaximize,Char50,SizeOf(Char50));
   SysMenu^.GetText(sc_Maximize,SizeOf(Char100),Char100);
   P := StrPos(Char100,#9#0);
   if P <> nil then StrCopy(P+1,Char50) else
   begin
    StrCat(P,#9#0);
    StrCat(P,Char50);
   end;
   SysMenu^.SetText(sc_Maximize,Char100);
   Application^.LoadString(rs_MDIHide,Char50,SizeOf(Char50));
   SysMenu^.GetText(sc_Hide,SizeOf(Char100),Char100);
   P := StrPos(Char100,#9#0);
   if P <> nil then StrCopy(P+1,Char50) else
   begin
    StrCat(P,#9#0);
    StrCat(P,Char50);
   end;
   SysMenu^.SetText(sc_Hide,Char100);
   Application^.LoadString(rs_MDIClose,Char50,SizeOf(Char50));
   SysMenu^.GetText(sc_Close,SizeOf(Char100),Char100);
   P := StrPos(Char100,#9#0);
   if P <> nil then StrCopy(P+1,Char50) else
   begin
    StrCat(P,#9#0);
    StrCat(P,Char50);
   end;
   SysMenu^.SetText(sc_Close,Char100);
   Dispose(SysMenu,Done);
 end;
 begin
  inherited SetupWindow;
  WinSetWindowText(ClientWnd^.HWindow,ClientWnd^.Attr.Title);
  ClientWnd^.SetupWindow;
  if Parent <> nil then Focus;
  if Scroller <> nil then with Scroller^ do
  begin
   InitScroller;
   SetSBarRange;
   SetPageSize;
  end;
  if IsFlagSet(wf_MDIChild) then ChangeSysMenu;
  if Controls > 0 then WinSendMsg(HWindow,wm_UpdateFrame,0,0);
end;

Function TFrameWindow.GetClassName : PChar;
 begin
  GetClassName := wc_Frame;
end;

Procedure TFrameWindow.AddChild(aChild : PWindowsObject);
 begin
  if aChild = nil then Exit;
  if ChildNr = 0 then inherited AddChild(aChild)
  else if aChild^.IsFlagSet(wf_FrameControl) then
  begin
   Inc(Controls);
   inherited AddChild(aChild)
  end else
  begin
   aChild^.Parent := ClientWnd;
   ClientWnd^.AddChild(aChild);
  end;
end;

Procedure TFrameWindow.RemoveChild(aChild : PWindowsObject);
 begin
  if aChild = nil then Exit;
  if aChild^.IsFlagSet(wf_FrameControl) then Dec(Controls);
  inherited RemoveChild(aChild);
end;

Procedure TFrameWindow.Focus;
 begin
  ClientWnd^.Focus;
end;

Procedure TFrameWindow.SetCaption(aTitle : PChar);
 var
  P : PChar;
 begin
  if IsFlagSet(wf_MDIChild) then
  begin
   P := StrNew(aTitle);
   PMDIWindow(Parent^.Parent)^.CheckTitle(@Self,P);
   inherited SetCaption(P);
   StrDispose(P);
  end else inherited SetCaption(aTitle);
  if IsFlagSet(wf_MDIChild) then
  begin
   PMDIWindow(Parent^.Parent)^.ClearMenu;
   PMDIWindow(Parent^.Parent)^.UpdateMenu;
  end;
end;

Function TFrameWindow.Activate : Bool;
 begin
  Activate := WinSetWindowPos(HWindow,0,0,0,0,0,swp_Activate);
end;

Function TFrameWindow.UpdateFrame(flCreateFlags : LongInt) : Bool;
 begin
  UpdateFrame := WinSendMsg(HWindow,wm_UpdateFrame,flCreateFlags,0) = 1;
end;

Procedure TFrameWindow.CMHelpIndex(var Msg : TMessage);
 begin
  Application^.SendHelpMsg(hm_Help_Index,0,0);
end;

Procedure TFrameWindow.CMHelpGeneral(var Msg : TMessage);
 begin
  Application^.SendHelpMsg(hm_General_Help,0,0);
end;

Procedure TFrameWindow.CMHelpUsage(var Msg : TMessage);
 begin
  Application^.SendHelpMsg(hm_Display_Help,0,0);
end;

Procedure TFrameWindow.CMHelpKeys(var Msg : TMessage);
 begin
  Application^.SendHelpMsg(hm_Keys_Help,0,0);
end;

Procedure TFrameWindow.WMPaint(var Msg : TMessage);
 begin
  DefWndProc(Msg);
end;

Procedure TFrameWindow.WMHScroll(var Msg : TMessage);
 begin
  if Msg.Param1 <> fid_HorzScroll then WMHScroll(Msg)
  else if Scroller <> nil then Scroller^.HScroll(Msg.Param2Hi,Msg.Param2Lo)
  else DefWndProc(Msg);
end;

Procedure TFrameWindow.WMVScroll(var Msg : TMessage);
 begin
  if Msg.Param1 <> fid_VertScroll then inherited WMVScroll(Msg)
  else if Scroller <> nil then Scroller^.VScroll(Msg.Param2Hi,Msg.Param2Lo)
  else DefWndProc(Msg);
end;

Procedure TFrameWindow.WMActivate(var Msg : TMessage);
 begin
  if IsFlagSet(wf_MDIChild) then
  begin
   {if Msg.Param1 = 0 then PMDIClient(Parent)^.SetMDIFocusChild(nil)
   else} PMDIClient(Parent)^.SetMDIFocusChild(@Self);
  end;
  DefWndProc(Msg);
end;

Procedure TFrameWindow.WMWindowPosChanged(var Msg : TMessage);
 begin
  if IsFlagSet(wf_MDIChild) then
  begin
   PMDIClient(Parent)^.InitAdjustWindow(@Self,Msg);
   inherited WMWindowPosChanged(Msg);
   PMDIClient(Parent)^.EndAdjustWindow(@Self,Msg);
  end else inherited WMWindowPosChanged(Msg);
end;

Procedure TFrameWindow.SizeChanged(OldW,OldH : LongInt);
 begin
  inherited SizeChanged(OldW,OldH);
  if Scroller <> nil then Scroller^.SetPageSize;
end;

Procedure TFrameWindow.WMAdjustFramePos(var Msg : TMessage);
 Procedure Adjust;
  var
   Swp : PSwp;
   OldW,OldH : LongInt;
   OldX,OldY : LongInt;
  begin
   DefWndProc(Msg);
   Swp := PSwp(Msg.Param1);
   if (Swp^.fl and swp_Size) = swp_Size then
   begin
    OldW := Attr.W;
    OldH := Attr.H;
    Attr.W := Swp^.cX;
    Attr.H := Swp^.cY;
    if (OldW <> Attr.W) or (OldH <> Attr.H) then SizeChanged(OldW,OldH);
   end;
   if (Swp^.fl and swp_Move) = swp_Move then
   begin
    OldX := Attr.X;
    OldY := Attr.Y;
    Attr.X := Swp^.X;
    Attr.Y := Swp^.Y;
    if (OldX <> Attr.X) or (OldY <> Attr.Y) then PositionChanged(OldX,OldY);
   end;
 end;
 begin
  if IsFlagSet(wf_MDIChild) then
  begin
   PMDIClient(Parent)^.InitAdjustFrame(@Self,Msg);
   Adjust;
   PMDIClient(Parent)^.EndAdjustFrame(@Self,Msg);
  end else Adjust;
end;

Procedure TFrameWindow.WMQueryFrameCtlCount(var Msg : TMessage);
 begin
  DefWndProc(Msg);
  Inc(Msg.ResultLo,Controls);
end;

Procedure TFrameWindow.WMFormatFrame(var Msg : TMessage);
 var
  Control,Client : PSwp;
  Pos : LongInt;
  Temp : Swp;
  ClientRect : PRectL;
 Procedure FormatControl(aChild : PFrameControl);
  begin
   if aChild^.IsFlagSet(wf_FrameControl) then
   begin
    Control := @PSwpArray(Msg.Param1)^[Msg.ResultLo+Pos];
    if aChild^.Format(Pointer(Msg.Param1),Msg.ResultLo,Client,Control,ClientRect) then Inc(Pos);
   end;
 end;
 Procedure MDIWinMax;
  var
   x,cy : LongInt;
   TitleBar : HWnd;
   MinMax : HWnd;
   SysMenu : HWnd;
  begin
   TitleBar := GetTitleBar(HWindow);
   if TitleBar <> 0 then
   begin
    MinMax := GetMinMax(HWindow);
    SysMenu := GetSysMenu(HWindow);
    Client := @PSwpArray(Msg.Param1)^[Msg.ResultLo-1];
    cy := 0;
    for x := 0 to Msg.ResultLo-1 do
    begin
     Control := @PSwpArray(Msg.Param1)^[x];
     if Control^.Wnd = TitleBar then
     begin
      cy := Control^.cy;
      Inc(Control^.y,Control^.cy);
      Control^.cy := 0;
      Control^.HWndInsertBehind := HWnd_Bottom;
      Control^.Fl := swp_Hide;
     end else if (Control^.Wnd = MinMax) or (Control^.Wnd = SysMenu) then
     begin
      Inc(Control^.y,Control^.cy);
      Control^.cy := 0;
      Control^.HWndInsertBehind := HWnd_Bottom;
      Control^.Fl := swp_Hide;
     end;
    end;
    if cy > 0 then
    begin
     Inc(Client^.cy,cy);
     Client^.HWndInsertBehind := HWnd_Top;
    end;
   end;
 end;
 var
  x : LongInt;
 begin
  DefWndProc(Msg);
  if IsFlagSet(wf_MDIChild) and PMDIWindow(Parent^.Parent)^.WinMDI and IsMaximized(HWindow) {and (PMDIClient(Parent)^.MDIFocusChild = @Self)} then MDIWinMax;
  if Controls <> 0 then
  begin
   Client := @PSwpArray(Msg.Param1)^[Msg.ResultLo-1];
   if WinQueryWindowUShort(Client^.Wnd,qws_ID) <> fid_Client then
   begin
    Client := nil;
    for x := 0 to Msg.ResultLo-1 do if WinQueryWindowUShort(PSwp(@PSwpArray(Msg.Param1)^[x])^.Wnd,qws_ID) = fid_Client then
    begin
     Client := @PSwpArray(Msg.Param1)^[x];
     Break;
    end;
   end;
   ClientRect := PRectL(Msg.Param2);
   Pos := 0;
   ForEach(@FormatControl);
   if Pos > 0 then
   begin
    Inc(Msg.ResultLo,Pos);
    if IsFlagSet(wf_PaintClientLast) then
    begin
     Move(Client^,Temp,SizeOf(Temp));
     Move(Control^,Client^,SizeOf(Swp));
     Move(Temp,Control^,SizeOf(Temp));
    end;
   end;
  end;
end;

Procedure TFrameWindow.WMQueryTrackInfo(var Msg : TMessage);
 var
  MinH,MinW : LongInt;
 begin
  DefWndProc(Msg);
  with PTrackInfo(Msg.Param2)^.ptlMinTrackSize do
  begin
   MinH := Attr.H-ClientWnd^.Attr.H;
   if Y < MinH then Y := MinH;
   MinW := Attr.W-ClientWnd^.Attr.W;
   if X < MinW then X := MinW;
  end;
end;

Procedure TFrameWindow.WMCalcFrameRect(var Msg : TMessage);
 Procedure CalcFrameRect(aChild : PFrameControl);
  begin
   if aChild^.IsFlagSet(wf_FrameControl) then if aChild^.CalcFrameRect(PRectL(Msg.Param1),Bool(Msg.Param2Lo)) then Msg.Result := 1;
 end;
 begin
  DefWndProc(Msg);
  if Controls > 0 then
  begin
   Msg.Result := 0;
   ForEach(@CalcFrameRect);
  end else Msg.Result := 0;
end;

Procedure TFrameWindow.WMSysCommand(var Msg : TMessage);
 begin
  if IsFlagSet(wf_MDIChild) and (Msg.Param2Lo = cmdsrc_Accelerator) then WinSendMsg(Parent^.Parent^.HWindow,wm_SysCommand,Msg.Param1,Msg.Param2)
  else DefWndProc(Msg);
end;

{Procedure TFrameWindow.WMCalcValidRects(var Msg : TMessage);
 begin
  DefWndProc(Msg);
  Msg.ResultLo := cvr_Redraw;
end;}

{ TMDIWindow }

Constructor TMDIWindow.Init(aParent : PWindowsObject;aTitle : PChar);
 begin
  inherited Init(aParent,aTitle);
  flCreate := flCreate or fcf_Menu or fcf_AccelTable;
  Attr.ID := id_MDIWindow;
  ChildMenuPos := 0;
  LastPos := 0;
  MDIMode := mdi_Cascade;
  ChildSizeRatio := 75;
  Menu := New(PMenu,Init(@Self));
  EnableMDIArrangeTop;
  StoreZOrder := True;
  WinMDI := True;
  UseShadow := True;
  XShadow := 10;
  YShadow := 10;
  Popup := nil;
  PopupOpen := false;
end;

Destructor TMDIWindow.Done;
 begin
  Dispose(Menu,Done);
  inherited Done;
end;

Constructor TMDIWindow.Load(var S : TStream);
 begin
  inherited Load(S);
  S.Read(ChildMenuPos,SizeOf(ChildMenuPos));
  S.Read(LastPos,SizeOf(LastPos));
  S.Read(MDIMode,SizeOf(MDIMode));
  S.Read(ChildSizeRatio,SizeOf(ChildSizeRatio));
  Menu := PMenu(S.Get);
  if Menu <> nil then Menu^.Window := @Self;
  S.Read(StoreZOrder,SizeOf(StoreZOrder));
  S.Read(WinMDI,SizeOf(WinMDI));
  S.Read(UseShadow,SizeOf(UseShadow));
  S.Read(XShadow,SizeOf(XShadow));
  S.Read(YShadow,SizeOf(YShadow));
  Popup := nil;
  PopupOpen := false;
end;

Procedure TMDIWindow.Store(var S : TStream);
 begin
  inherited Store(S);
  S.Write(ChildMenuPos,SizeOf(ChildMenuPos));
  S.Write(LastPos,SizeOf(LastPos));
  S.Write(MDIMode,SizeOf(MDIMode));
  S.Write(ChildSizeRatio,SizeOf(ChildSizeRatio));
  S.Put(Menu);
  S.Write(StoreZOrder,SizeOf(StoreZOrder));
  S.Write(WinMDI,SizeOf(WinMDI));
  S.Write(UseShadow,SizeOf(UseShadow));
  S.Write(XShadow,SizeOf(XShadow));
  S.Write(YShadow,SizeOf(YShadow));
end;

Procedure TMDIWindow.EnableMDIAutoSize;
 begin
  SetFlags(wf_MDIAutoSize,True);
end;

Procedure TMDIWindow.DisableMDIAutoSize;
 begin
  SetFlags(wf_MDIAutoSize,false);
end;

Procedure TMDIWindow.EnableMDIArrangeTop;
 begin
  SetFlags(wf_MDIArrangeTop,True);
end;

Procedure TMDIWindow.DisableMDIArrangeTop;
 begin
  SetFlags(wf_MDIArrangeTop,false);
end;

Procedure TMDIWindow.EnableMDIArrangeRight;
 begin
  SetFlags(wf_MDIArrangeRight,True);
end;

Procedure TMDIWindow.DisableMDIArrangeRight;
 begin
  SetFlags(wf_MDIArrangeRight,false);
end;

Procedure TMDIWindow.SetupWindow;
 begin
  if Menu <> nil then Menu^.InitMenu;
  inherited SetupWindow;
  if PMDIClient(ClientWnd)^.MDIChildren = 0 then ChildNrChanged(0);
  CreatePopup;
end;

Procedure TMDIWindow.SaveWindow;
 begin
  DestroyPopup;
  inherited SaveWindow;
end;

Procedure TMDIWindow.InitClientWindow;
 begin
  ClientWnd := New(PMDIClient,Init(@Self,nil));
  if ClientWnd <> nil then ClientWnd^.Attr.ID := id_MDIClient;
end;

Procedure TMDIWindow.AddMenu(MDIChildren : LongInt;aWindow : PWindow);
 var
  Text : PChar;
  TextLen : LongInt;
  Char10 : array[0..10]of Char;
 begin
  if Menu <> nil then if Menu^.GotoSubMenu(Menu^.GetID(ChildMenuPos)) then
  begin
   if MDIChildren = 1 then Menu^.AddSeparator(cm_MDISeparator1);
   if MDIChildren = 11 then
   begin
    Menu^.AddSeparator(cm_MDISeparator2);
    TextLen := 50;
    GetMem(Text,TextLen);
    Application^.LoadString(rs_MDIMore,Text,TextLen);
    Menu^.AddText(cm_MDIMore,Text);
    FreeMem(Text,TextLen);
   end else if MDIChildren < 11 then
   begin
    if aWindow^.Attr.Title <> nil then TextLen := StrLen(aWindow^.Attr.Title)+10
    else TextLen := 10;
    GetMem(Text,TextLen);
    StrCopy(Text,'~');
    Str(MDIChildren-1,Char10);
    StrCat(Text,Char10);
    StrCat(Text,'. ');
    if aWindow^.Attr.Title <> nil then StrCat(Text,aWindow^.Attr.Title);
    Menu^.AddText(cm_MDIWindow0+MDIChildren-1,Text);
    FreeMem(Text,TextLen);
   end;
   Menu^.GoBack;
  end;
end;

Procedure TMDIWindow.ClearMenu;
 var
  MDIChildren : LongInt;
  x,Count : LongInt;
 begin
  if Menu <> nil then if Menu^.GotoSubMenu(Menu^.GetID(ChildMenuPos)) then
  begin
   MDIChildren := PMDIClient(ClientWnd)^.MDIChildren;
   if MDIChildren = 0 then
   begin
    Menu^.GoBack;
    Exit;
   end;
   Count := Menu^.GetCount;
   if MDIChildren < 11 then for x := Count-1 downto Count-1-MDIChildren do Menu^.AtDelete(x)
   else for x := Count-1 downto Count-1-12 do Menu^.AtDelete(x);
   Menu^.GoBack;
  end;
end;

Procedure TMDIWindow.UpdateMenu;
 var
  MDIChildren : LongInt;
  Nr : LongInt;
  Text : PChar;
  TextLen : LongInt;
 Function AddChildToMenu(aChild : PWindow) : Bool;
  var
   Text : PChar;
   TextLen : LongInt;
   Char10 : array[0..10]of Char;
  begin
   AddChildToMenu := false;
   if aChild^.IsFlagSet(wf_MDIChild) then
   begin
    Inc(Nr);
    if Nr > 10 then
    begin
     AddChildToMenu := True;
     Exit;
    end;
    if aChild^.Attr.Title <> nil then TextLen := StrLen(aChild^.Attr.Title)+10
    else TextLen := 10;
    GetMem(Text,TextLen);
    StrCopy(Text,'~');
    Str(Nr-1,Char10);
    StrCat(Text,Char10);
    StrCat(Text,'. ');
    if aChild^.Attr.Title <> nil then StrCat(Text,aChild^.Attr.Title);
    Menu^.AddText(cm_MDIWindow0+Nr-1,Text);
    FreeMem(Text,TextLen);
   end;
 end;
 begin
  if Menu <> nil then if Menu^.GotoSubMenu(Menu^.GetID(ChildMenuPos)) then
  begin
   MDIChildren := PMDIClient(ClientWnd)^.MDIChildren;
   if MDIChildren > 0 then
   begin
    Menu^.AddSeparator(cm_MDISeparator1);
    Nr := 0;
    ClientWnd^.FirstThat(@AddChildToMenu);
    if MDIChildren > 10 then
    begin
     Menu^.AddSeparator(cm_MDISeparator2);
     TextLen := 50;
     GetMem(Text,TextLen);
     Application^.LoadString(rs_MDIMore,Text,TextLen);
     Menu^.AddText(cm_MDIMore,Text);
     FreeMem(Text,TextLen);
    end;
   end;
   Menu^.GoBack;
  end;
end;

Procedure TMDIWindow.CreatePopup;
 var
  Char100 : array[0..100]of Char;
 begin
  if Popup = nil then
  begin
   Popup := New(PPopupMenu,Init(@Self,-1,0));
   if WinQueryPresParam(Menu^.HMainMenu,pp_FontNameSize,0,nil,SizeOf(Char100),@Char100,0) <> 0 then WinSetPresParam(Popup^.HMainMenu,pp_FontNameSize,SizeOf(Char100),@Char100);
  end;
end;

Procedure TMDIWindow.DestroyPopup;
 begin
  if Popup <> nil then
  begin
   Dispose(Popup,Done);
   Popup := nil;
  end;
end;

Procedure TMDIWindow.OpenPopup(MDIChildren : LongInt);
 var
  x,DefID : LongInt;
 Function FillMenu(Window : PFrameWindow) : Bool;
  var
   Text : PChar;
   TextLen : LongInt;
   Char10 : array[0..15]of Char;
  begin
   if Window^.IsFlagSet(wf_MDIChild) then
   begin
    Inc(x);
    if x = 11 then
    begin
     Popup^.AddSeparator(cm_MDISeparator2);
     TextLen := 50;
     GetMem(Text,TextLen);
     Application^.LoadString(rs_MDIMore,Text,TextLen);
     Popup^.AddText(cm_MDIMore,Text);
     FreeMem(Text,TextLen);
     FillMenu := True;
    end else
    begin
     if Window^.Attr.Title <> nil then TextLen := StrLen(Window^.Attr.Title)+10
     else TextLen := 10;
     GetMem(Text,TextLen);
     StrCopy(Text,'~');
     Str(x-1,Char10);
     StrCat(Text,Char10);
     StrCat(Text,'. ');
     if Window^.Attr.Title <> nil then StrCat(Text,Window^.Attr.Title);
     Popup^.AddText(cm_MDIWindow0+x-1,Text);
     FreeMem(Text,TextLen);
     if Window = PMDIClient(ClientWnd)^.MDIFocusChild then
     begin
      DefID := cm_MDIWindow0+x-1;
      Popup^.Check(DefID);
     end;
     FillMenu := false;
    end;
   end else FillMenu := false;
 end;
 begin
  if (Popup <> nil) and (MDIChildren > 1) then
  begin
   Popup^.DeleteAll;
   x := 0;
   DefID := cm_MDIMore;
   ClientWnd^.FirstThat(@FillMenu);
   Popup^.CreatePopup(DefID,pu_Keyboard or pu_MouseButton1 or pu_HConstrain or pu_VConstrain or pu_SelectItem);
   PopupOpen := True;
  end;
end;

Function TMDIWindow.GetFocusChild : PFrameWindow;
 begin
  GetFocusChild := PMDIClient(ClientWnd)^.MDIFocusChild;
end;

Function TMDIWindow.GetMenu : PMenu;
 begin
  GetMenu := Menu;
end;

Function TMDIWindow.GetChildSizeRatio : LongInt;
 begin
  GetChildSizeRatio := ChildSizeRatio;
end;

Function TMDIWindow.SetChildSizeRatio(aRatio : LongInt) : LongInt;
 begin
  SetChildSizeRatio := ChildSizeRatio;
  ChildSizeRatio := aRatio;
end;

Function TMDIWindow.GetStoreZOrder : Bool;
 begin
  GetStoreZOrder := StoreZOrder;
end;

Function TMDIWindow.SetStoreZOrder(aStoreZOrder : Bool) : Bool;
 begin
  SetStoreZOrder := StoreZOrder;
  StoreZOrder := aStoreZOrder;
end;

Procedure TMDIWindow.EnableWinMDI;
 begin
  WinMDI := True;
end;

Procedure TMDIWindow.DisableWinMDI;
 begin
  WinMDI := false;
end;

Function TMDIWindow.GetWinMDI : Bool;
 begin
  GetWinMDI := WinMDI;
end;

Function TMDIWindow.SetWinMDI(aWinMDI : Bool) : Bool;
 begin
  SetWinMDI := WinMDI;
  WinMDI := aWinMDI;
end;

Procedure TMDIWindow.EnableShadow;
 begin
  UseShadow := True;
end;

Procedure TMDIWindow.DisableShadow;
 begin
  UseShadow := false;
end;

Function TMDIWindow.GetUseShadow : Bool;
 begin
  GetUseShadow := UseShadow;
end;

Function TMDIWindow.SetUseShadow(aUseShadow : Bool) : Bool;
 begin
  SetUseShadow := UseShadow;
  UseShadow := aUseShadow;
end;

Function TMDIWindow.GetXShadow : LongInt;
 begin
  GetXShadow := XShadow;
end;

Function TMDIWindow.SetXShadow(anXShadow : LongInt) : LongInt;
 begin
  SetXShadow := XShadow;
  XShadow := anXShadow;
end;

Function TMDIWindow.GetYShadow : LongInt;
 begin
  GetYShadow := YShadow;
end;

Function TMDIWindow.SetYShadow(anYShadow : LongInt) : LongInt;
 begin
  SetYShadow := YShadow;
  YShadow := anYShadow;
end;

Procedure TMDIWindow.GetShadow(var anXShadow,anYShadow : LongInt);
 begin
  anXShadow := XShadow;
  anYShadow := YShadow;
end;

Procedure TMDIWindow.SetShadow(anXShadow,anYShadow : LongInt);
 begin
  XShadow := anXShadow;
  YShadow := anYShadow;
end;

Function TMDIWindow.GetPopup : PPopupMenu;
 begin
  GetPopup := Popup;
end;

Function TMDIWindow.GetPopupOpen : Bool;
 begin
  GetPopupOpen := PopupOpen;
end;

Procedure TMDIWindow.ChildNrChanged(aChildNr : LongInt);
 begin
  Case aChildNr of
   0: Menu^.Disable(cm_Window);
   1: Menu^.Enable(cm_Window);
  end;
end;

Function TMDIWindow.InitChild : PFrameWindow;
 begin
  InitChild := New(PFrameWindow,Init(@Self,'MDI Child'));
end;

Procedure TMDIWindow.CheckTitle(Window : PFrameWindow;var Title : PChar);
 var
  P : PChar;
  PSize : LongInt;
  x,y : LongInt;
 Function SearchTitle : PFrameWindow;
  Function DoSearch(aChild : PFrameWindow) : Bool;
   begin
    DoSearch := (Window <> aChild) and aChild^.IsFlagSet(wf_MDIChild) and (StrComp(aChild^.Attr.Title,P) = 0);
  end;
  begin
   SearchTitle := PFrameWindow(ClientWnd^.FirstThat(@DoSearch));
 end;
 var
  Wnd : PFrameWindow;
  Char20 : array[0..20]of Char;
  P2 : PChar;
 begin
  if Title <> nil then
  begin
   P := StrPos(Title,'%s');
   if P <> nil then
   begin
    x := 1;
    Dec(P);
    while (P >= Title) and (P[0] = '%') do
    begin
     Dec(P);
     Inc(x);
    end;
    if Odd(x) then
    begin
     PSize := StrLen(Title)+20;
     GetMem(P,PSize);
     P2 := '';
     FormatStr(P,Title,P2);
     Wnd := SearchTitle;
     if Wnd = nil then
     begin
      StrDispose(Title);
      Title := StrNew(P);
     end else
     begin
      x := 1;
      repeat
       Inc(x);
       Str(x,Char20);
       for y := StrLen(Char20) downto 0 do Char20[y+1] := Char20[y];
       Char20[0] := ':';
       P2 := Char20;
       FormatStr(P,Title,P2);
       Wnd := SearchTitle;
      until Wnd = nil;
      StrDispose(Title);
      Title := StrNew(P);
     end;
     FreeMem(P,PSize);
    end;
   end;
  end;
end;

Function TMDIWindow.CreateChild(aChild : PFrameWindow) : PFrameWindow;
 var
  aX,aY,aW,aH : LongInt;
  Swap : Swp;
  DoUpdate : Bool;
 begin
  if aChild = nil then
  begin
   Application^.Error(err_WindowNil);
   CreateChild := nil;
   Exit;
  end;
  CheckTitle(aChild,aChild^.Attr.Title);
  Inc(PMDIClient(ClientWnd)^.MDIChildren);
  aChild^.EnableMDIChild;
  if not IsFlagSet(wf_MDIAutoSize) or (MDIMode = mdi_Normal) or (MDIMode = mdi_Cascade) then
  begin
   aW := Round(ClientWnd^.Attr.W/100*ChildSizeRatio);
   aH := Round(ClientWnd^.Attr.H/100*ChildSizeRatio);
   aX := LastPos;
   aY := ClientWnd^.Attr.H-aH-aX;
   WinQueryWindowPos(GetSysMenu(HWindow),Swap);
   if (aX+aW > ClientWnd^.Attr.W) or (aY < 0) then
   begin
    aX := 0;
    aY := ClientWnd^.Attr.H-aH;
    LastPos := Swap.cX;
   end else Inc(LastPos,Swap.cX);
   with aChild^.Attr do
   begin
    X := aX;
    Y := aY;
    W := aW;
    H := aH;
   end;
  end;
  if IsFlagSet(wf_MDIAutoSize) and (PMDIClient(ClientWnd)^.MDIFocusChild <> nil) and IsMaximized(PMDIClient(ClientWnd)^.MDIFocusChild^.HWindow) then aChild^.Attr.Style := aChild^.Attr.Style or ws_Maximized;
  aChild^.flCreate := aChild^.flCreate and not fcf_ShellPosition;
  AddMenu(PMDIClient(ClientWnd)^.MDIChildren,aChild);
  CreateChild := PFrameWindow(Application^.MakeWindow(aChild));
  ChildNrChanged(PMDIClient(ClientWnd)^.MDIChildren);
  if IsFlagSet(wf_MDIAutoSize) then PMDIClient(ClientWnd)^.UpdateSize(false);
end;

Procedure TMDIWindow.CMCreateChild(var Msg : TMessage);
 begin
  CreateChild(InitChild);
end;

Procedure TMDIWindow.CMTileChildren(var Msg : TMessage);
 begin
  PMDIClient(ClientWnd)^.TileChildren(True);
  MDIMode := mdi_Tile;
end;

Procedure TMDIWindow.CMCascadeChildren(var Msg : TMessage);
 begin
  PMDIClient(ClientWnd)^.CascadeChildren(True);
  MDIMode := mdi_Cascade;
end;

Procedure TMDIWindow.CMArrangeIcons(var Msg : TMessage);
 begin
  PMDIClient(ClientWnd)^.ArrangeIcons;
end;

Procedure TMDIWindow.CMCloseChildren(var Msg : TMessage);
 begin
  PMDIClient(ClientWnd)^.CloseChildren;
end;

Procedure TMDIWindow.CMMinimizeChildren(var Msg : TMessage);
 begin
  PMDIClient(ClientWnd)^.MinimizeChildren;
end;

Procedure TMDIWindow.CMMaximizeChildren(var Msg : TMessage);
 begin
  PMDIClient(ClientWnd)^.MaximizeChildren;
end;

Procedure TMDIWindow.CMRestoreChildren(var Msg : TMessage);
 begin
  PMDIClient(ClientWnd)^.RestoreChildren;
end;

Procedure TMDIWindow.CMHorizontal(var Msg : TMessage);
 begin
  PMDIClient(ClientWnd)^.Horizontal(True);
  MDIMode := mdi_Horizontal;
end;

Procedure TMDIWindow.CMVertical(var Msg : TMessage);
 begin
  PMDIClient(ClientWnd)^.Vertical(True);
  MDIMode := mdi_Vertical;
end;

Procedure TMDIWindow.CMMDIMore(var Msg : TMessage);
 begin
  Application^.ExecDialog(New(PMDIMoreDialog,Init(@Self,id_MDIMoreDialog,PMDIClient(ClientWnd),PMDIClient(ClientWnd)^.MDIFocusChild)));
end;

Procedure TMDIWindow.WMInitMenu(var Msg : TMessage);
 var
  Nr : LongInt;
 Function FindMDIChild(aChild : PFrameWindow) : Bool;
  begin
   FindMDIChild := false;
   if aChild^.IsFlagSet(wf_MDIChild) then
   begin
    Inc(Nr);
    if aChild = PMDIClient(ClientWnd)^.MDIFocusChild then FindMDIChild := True;
   end;
 end;
 begin
  if (Msg.Param2 = Menu^.GetSubMenu(Menu^.GetID(ChildMenuPos))) and (Menu <> nil) then if Menu^.GotoSubMenu(Menu^.GetID(ChildMenuPos)) then
  begin
   Nr := 0;
   ClientWnd^.FirstThat(@FindMDIChild);
   if (Nr > 0) and (Nr < 11) then
   begin
    CheckedMenuID := cm_MDIWindow0+Nr-1;
    Menu^.Check(CheckedMenuID);
   end else CheckedMenuID := 0;
   Menu^.GoBack;
  end;
  PMDIClient(ClientWnd)^.InitMenu(Msg);
end;

Procedure TMDIWindow.WMMenuEnd(var Msg : TMessage);
 begin
  if (Popup <> nil) and (Msg.Param2 = Popup^.HMainMenu) then PopupOpen := false;
  if (Msg.Param2 = Menu^.GetSubMenu(Menu^.GetID(ChildMenuPos))) and (CheckedMenuID <> 0) then if Menu^.GotoSubMenu(Menu^.GetID(ChildMenuPos)) then
  begin
   Menu^.UnCheck(CheckedMenuID);
   Menu^.GoBack;
  end;
  PMDIClient(ClientWnd)^.MenuEnd(Msg);
end;

Procedure TMDIWindow.WMMenuSelect(var Msg : TMessage);
 begin
  PMDIClient(ClientWnd)^.MenuSelect(Msg);
end;

Procedure TMDIWindow.WMCommand(var Msg : TMessage);
 var
  Nr,MDIChildNr : LongInt;
 Function FocusMDIChild(aChild : PWindowsObject) : Bool;
  begin
   FocusMDIChild := false;
   if aChild^.IsFlagSet(wf_MDIChild) then
   begin
    Inc(Nr);
    if Nr = MDIChildNr then
    begin
     aChild^.Focus;
     FocusMDIChild := True;
    end;
   end;
 end;
 begin
  if (Msg.Param2Lo = cmdsrc_Menu) and (Msg.Param1Lo >= cm_MDIWindow0) and (Msg.Param1Lo <= cm_MDIWindow9) then
  begin
   Nr := 0;
   MDIChildNr := Msg.Param1Lo-cm_MDIWindow0+1;
   ClientWnd^.FirstThat(@FocusMDIChild);
   DefWndProc(Msg);
  end else inherited WMCommand(Msg);
end;

Procedure TMDIWindow.CMMDIClose(var Msg : TMessage);
 begin
  PMDIClient(ClientWnd)^.CloseChild;
end;

Procedure TMDIWindow.CMMDIRestore(var Msg : TMessage);
 begin
  PMDIClient(ClientWnd)^.RestoreChild;
end;

Procedure TMDIWindow.CMMDINext(var Msg : TMessage);
 begin
  PMDIClient(ClientWnd)^.NextChild;
end;

Procedure TMDIWindow.CMMDIMove(var Msg : TMessage);
 begin
  PMDIClient(ClientWnd)^.MoveChild;
end;

Procedure TMDIWindow.CMMDISize(var Msg : TMessage);
 begin
  PMDIClient(ClientWnd)^.SizeChild;
end;

Procedure TMDIWindow.CMMDIMinimize(var Msg : TMessage);
 begin
  PMDIClient(ClientWnd)^.MinimizeChild;
end;

Procedure TMDIWindow.CMMDIMaximize(var Msg : TMessage);
 begin
  PMDIClient(ClientWnd)^.MaximizeChild;
end;

Procedure TMDIWindow.CMMDIHide(var Msg : TMessage);
 begin
  PMDIClient(ClientWnd)^.HideChild;
end;

{ TMDIClient }

Constructor TMDIClient.Init(aParent : PWindowsObject;aTitle : PChar);
 begin
  inherited Init(aParent,aTitle);
  Attr.Style := Attr.Style and not ws_ClipSiblings and not ws_SaveBits or ws_ClipChildren;
  MDIChildren := 0;
  MDIFocusChild := nil;
  SX := 0;
  SY := 0;
  SW := 0;
  SH := 0;
  MaxMenu := false;
  InMaxMenu := false;
  SysData := nil;
  SizeData := nil;
  MaxMenuOpen := false;
  OldMenuStyle := 0;
  InCloseChildren := false;
end;

Destructor TMDIClient.Done;
 begin
  if SysData <> nil then FreeMem(SysData,(PLongArray(SysData)^[0]+1)*4);
  if SizeData <> nil then FreeMem(SizeData,(PLongArray(SizeData)^[0]+1)*4);
  inherited Done;
end;

Constructor TMDIClient.Load(var S : TStream);
 begin
  MDIChildren := 0;
  inherited Load(S);
  GetChildPtr(S,MDIFocusChild);
  SX := 0;
  SY := 0;
  SW := 0;
  SH := 0;
  MaxMenu := false;
  SysData := nil;
  SizeData := nil;
  MaxMenuOpen := false;
  OldMenuStyle := 0;
  InCloseChildren := false;
end;

Procedure TMDIClient.Store(var S : TStream);
 begin
  inherited Store(S);
  if not PMDIWindow(Parent)^.StoreZOrder then PutChildPtr(S,MDIFocusChild);
end;

Procedure TMDIClient.DefChildProc(var Msg : TMessage);
 begin
  if (MDIChildren > 0) and (MDIFocusChild <> nil) then MsgPerform(MDIFocusChild^.ClientWnd,Msg,id_First+Msg.Param1Lo,TWindowsObject_DefChildProc)
  else inherited DefChildProc(Msg);
end;

Function TMDIClient.GetClassName : PChar;
 begin
  GetClassName := 'CB MDIClient';
end;

Procedure TMDIClient.CreateChildren;
 Procedure CreateChild(aChild : PFrameWindow);
  var
   OldNr : LongInt;
  begin
   if aChild^.IsFlagSet(wf_MDIChild) then
   begin
    Inc(MDIChildren);
    OldNr := MDIChildren;
    MDIChildren := 0;
    Application^.MakeWindow(aChild);
    MDIChildren := OldNr;
    PMDIWindow(Parent)^.AddMenu(MDIChildren,aChild);
    PMDIWindow(Parent)^.ChildNrChanged(MDIChildren);
   end else Application^.MakeWindow(aChild);
 end;
 begin
  ForEach(@CreateChild);
  if MDIChildren > 0 then if Parent^.IsFlagSet(wf_MDIAutoSize) then UpdateSize(false);
end;

type
 PChildObj = ^TChildObj;
 TChildObj = object(TObject)
  Window : PWindowsObject;
  Handle : HWnd;
  Constructor Init(aWindow : PWindowsObject);
 end;

 Constructor TChildObj.Init(aWindow : PWindowsObject);
  begin
   inherited Init;
   if aWindow = nil then fail;
   Window := aWindow;
   Handle := Window^.HWindow;
 end;

Procedure TMDIClient.PutChildren(var S : TStream);
 var
  Coll,NewColl : PCollection;
 Procedure DoCollect(P : PWindowsObject);
  var
   ChildObj : PChildObj;
  begin
   ChildObj := New(PChildObj,Init(P));
   Coll^.Insert(ChildObj);
 end;
 Procedure DoPut(P : PChildObj);
  begin
   S.Put(P^.Window);
 end;
 Procedure ZOrder;
  Procedure MoveObj(P : PChildObj);
   begin
    NewColl^.Insert(P);
  end;
  var
   Wnd : HWnd;
  Function Matches(P : PChildObj) : Bool;
   begin
    Matches := P^.Handle = Wnd;
  end;
  var
   Enum : HEnum;
   ChildObj : PChildObj;
  begin
   Enum := WinBeginEnumWindows(HWindow);
   Wnd := WinGetNextWindow(Enum);
   while Wnd <> 0 do
   begin
    ChildObj := Coll^.FirstThat(@Matches);
    if ChildObj <> nil then
    begin
     Coll^.Delete(ChildObj);
     NewColl^.AtInsert(0,ChildObj);
    end;
    Wnd := WinGetNextWindow(Enum);
   end;
   WinEndEnumWindows(Enum);
   if Coll^.GetCount > 0 then
   begin
    Coll^.ForEach(@MoveObj);
    Coll^.DeleteAll;
   end;
 end;
 var
  Index : LongInt;
 Function GetChildIndex(P : PChildObj) : Bool;
  begin
   Inc(Index);
   GetChildIndex := P^.Window = MDIFocusChild;
 end;
 begin
  S.Write(ChildNr,SizeOf(ChildNr));
  if PMDIWindow(Parent)^.StoreZOrder then
  begin
   if ChildNr = 0 then Exit;
   Coll := New(PCollection,Init(10,10));
   NewColl := New(PCollection,Init(10,10));
   ForEach(@DoCollect);
   ZOrder;
   NewColl^.ForEach(@DoPut);
   Index := 0;
   NewColl^.FirstThat(@GetChildIndex);
   S.Write(Index,SizeOf(Index));
   Dispose(Coll,Done);
   Dispose(NewColl,Done);
  end else inherited PutChildren(S);
end;

Procedure TMDIClient.RemoveChild(aChild : PWindowsObject);
 begin
  if aChild = nil then Exit;
  if aChild^.IsFlagSet(wf_MDIChild) then
  begin
   Dec(MDIChildren);
   if MDIChildren = 0 then
   begin
    MDIFocusChild := nil;
    PMDIWindow(Parent)^.LastPos := 0;
    if MaxMenu then RemoveMaxMenu;
   end;
   if MDIChildren <= 11 then
   begin
    Inc(MDIChildren);
    PMDIWindow(Parent)^.ClearMenu;
    Dec(MDIChildren);
    inherited RemoveChild(aChild);
    PMDIWindow(Parent)^.UpdateMenu;
   end else inherited RemoveChild(aChild);
   PMDIWindow(Parent)^.ChildNrChanged(MDIChildren);
   if (not InCloseChildren) and Parent^.IsFlagSet(wf_MDIAutoSize) then UpdateSize(false);
   if PMDIWindow(Parent)^.UseShadow then ClearShadow(PFrameWindow(aChild));
  end else inherited RemoveChild(aChild);
end;

Function TMDIClient.SetMDIFocusChild(aChild : PFrameWindow) : PFrameWindow;
 Procedure UpdateMax;
  var
   Swap : Swp;
  begin
   WinQueryWindowPos(aChild^.HWindow,Swap);
   CreateMaxMenu(aChild,@Swap);
   WinSetWindowPos(Swap.Wnd,Swap.HWndInsertBehind,Swap.X,Swap.Y,Swap.cX,Swap.cY,Swap.fl);
 end;
 begin
  SetMDIFocusChild := MDIFocusChild;
  MDIFocusChild := aChild;
  if PMDIWindow(Parent)^.WinMDI then
  begin
   if MaxMenu then
   begin
    if (aChild <> nil) and IsMaximized(aChild^.HWindow) then aChild^.UpdateFrame(0) else RemoveMaxMenu;
   end else if (aChild <> nil) and IsMaximized(aChild^.HWindow) then UpdateMax;
  end;
end;

Function TMDIClient.DrawAllShadows(PS : HPS) : Bool;
 Procedure Draw(Frame : PFrameWindow);
  begin
   if Frame^.IsFlagSet(wf_MDIChild) then DrawShadow(PS,Frame,false);
 end;
 begin
  if PMDIWindow(Parent)^.UseShadow then
  begin
   DrawAllShadows := True;
   ForEach(@Draw);
  end else DrawAllShadows := false;
end;

Procedure TMDIClient.Paint(PS : HPS;var Rect : RectL);
 begin
  WinFillRect(PS,Rect,sysclr_DialogBackGround);
  DrawAllShadows(PS);
end;

Function TMDIClient.CountNotMinimized : LongInt;
 var
  x : LongInt;
 Procedure TestNotMinimized(aChild : PWindowsObject);
  begin
   if aChild^.IsFlagSet(wf_MDIChild) and not IsMinimized(aChild^.HWindow) then Inc(x);
 end;
 begin
  x := 0;
  ForEach(@TestNotMinimized);
  CountNotMinimized := x;
end;

Function TMDIClient.CountMinimized : LongInt;
 var
  x : LongInt;
 Procedure TestMinimized(aChild : PWindowsObject);
  begin
   if aChild^.IsFlagSet(wf_MDIChild) and IsMinimized(aChild^.HWindow) then Inc(x);
 end;
 begin
  x := 0;
  ForEach(@TestMinimized);
  CountMinimized := x;
end;

Function TMDIClient.CountRestored : LongInt;
 var
  x : LongInt;
 Procedure TestRestored(aChild : PWindowsObject);
  begin
   if aChild^.IsFlagSet(wf_MDIChild) and IsRestored(aChild^.HWindow) then Inc(x);
 end;
 begin
  x := 0;
  ForEach(@TestRestored);
  CountRestored := x;
end;

Function TMDIClient.CountMaximized : LongInt;
 var
  x : LongInt;
 Procedure TestMaximized(aChild : PWindowsObject);
  begin
   if aChild^.IsFlagSet(wf_MDIChild) and IsMaximized(aChild^.HWindow) then Inc(x);
 end;
 begin
  x := 0;
  ForEach(@TestMaximized);
  CountMaximized := x;
end;

Procedure TMDIClient.TileChildren(Forced : Bool);
 var
  Top,Left : LongInt;
  aX,aY,W,H : Real;
  a,b,z : LongInt;
  aChild : PWindowsObject;
  Children : LongInt;
  Swap : ^TSwpArray;
  Nr : LongInt;
 begin
  if Forced then Children := CountNotMinimized else Children := CountRestored;
  if Children = 0 then Exit;
  GetMem(Swap,Children*SizeOf(Swp));
  Nr := 0;
  Left := Trunc(Sqrt(Children));
  Top := Trunc(Children / Left);
  if Children = 3 then Top := 2;
  aChild := ChildList;
  W := Attr.W / Top;
  aX := -W;
  for a := 1 to Top do
  begin
   aX := aX+W;
   z := Left;
   if Left*Top <> Children then if Top-a+1 <= Children-Left*Top then Inc(z);
   H := Attr.H / z;
   aY := Attr.H;
   for b := 1 to z do
   begin
    aY := aY-H;
    if Forced then
    begin
     repeat
      aChild := aChild^.SiblingList;
     until aChild^.IsFlagSet(wf_MDIChild) and not IsMinimized(aChild^.HWindow);
    end else
    begin
     repeat
      aChild := aChild^.SiblingList;
     until aChild^.IsFlagSet(wf_MDIChild) and IsRestored(aChild^.HWindow);
    end;
    with Swap^[Nr] do
    begin
     wnd := aChild^.HWindow;
     hwndInsertBehind := 0;
     fl := swp_Move or swp_Size or swp_Show or swp_Restore;
     y := Trunc(aY);
     x := Trunc(aX);
     cx := Trunc(W);
     cy := Trunc(H);
     ulReserved1 := 0;
     ulReserved2 := 0;
    end;
    Inc(Nr);
   end;
  end;
  WinSetMultWindowPos(HAnchor,Swap^[0],Children);
  FreeMem(Swap,Children*SizeOf(Swp));
end;

Procedure TMDIClient.CascadeChildren(Forced : Bool);
 var
  aX,aY,W,H : LongInt;
  Swap : Swp;
  SwapArray : ^TSwpArray;
  Children,Nr : LongInt;
  FocusFound : Bool;
  FocusSwp : Swp;
 Procedure MoveMDIChild(aChild : PWindowsObject);
  var
   x : LongInt;
  begin
   if aChild^.IsFlagSet(wf_MDIChild) then
   begin
    if Forced then
    begin
     if IsMinimized(aChild^.HWindow) then Exit;
    end else
    begin
     if not IsRestored(aChild^.HWindow) then Exit;
    end;
    Inc(aX,Swap.cX);
    Dec(aY,Swap.cX);
    if (aX+W > Attr.W) or (aY < 0) then
    begin
     aX := 0;
     aY := Attr.H-H;
    end;
    if aChild = MDIFocusChild then
    begin
     FocusFound := True;
     with FocusSwp do
     begin
      wnd := aChild^.HWindow;
      hwndInsertBehind := HWnd_Top;
      fl := swp_Move or swp_Size or swp_Show or swp_Restore or swp_ZOrder;
      y := aY;
      x := aX;
      cx := W;
      cy := H;
      ulReserved1 := 0;
      ulReserved2 := 0;
     end;
    end else
    begin
     with SwapArray^[Nr] do
     begin
      wnd := aChild^.HWindow;
      hwndInsertBehind := HWnd_Top;
      fl := swp_Move or swp_Size or swp_Show or swp_Restore or swp_ZOrder;
      y := aY;
      x := aX;
      cx := W;
      cy := H;
      ulReserved1 := 0;
      ulReserved2 := 0;
     end;
     Inc(Nr);
    end;
   end;
 end;
 Procedure MaximizedTop(aChild : PWindowsObject);
  begin
   if aChild^.IsFlagSet(wf_MDIChild) and IsMaximized(aChild^.HWindow) then
   begin
    if aChild = MDIFocusChild then
    begin
     FocusFound := True;
     with FocusSwp do
     begin
      wnd := aChild^.HWindow;
      hwndInsertBehind := HWnd_Top;
      fl := swp_Show or swp_Maximize or swp_ZOrder;
      y := 0;
      x := 0;
      cx := 0;
      cy := 0;
      ulReserved1 := 0;
      ulReserved2 := 0;
     end;
    end else
    begin
     with SwapArray^[Nr] do
     begin
      wnd := aChild^.HWindow;
      hwndInsertBehind := HWnd_Top;
      fl := swp_Show or swp_Maximize or swp_ZOrder;
      y := 0;
      x := 0;
      cx := 0;
      cy := 0;
      ulReserved1 := 0;
      ulReserved2 := 0;
     end;
     Inc(Nr);
    end;
   end;
 end;
 begin
  Children := CountNotMinimized;
  if Children = 0 then Exit;
  FocusFound := false;
  GetMem(SwapArray,Children*SizeOf(Swp));
  Nr := 0;
  WinQueryWindowPos(GetSysMenu(GetHParent),Swap);
  W := Round(Attr.W/100*PMDIWindow(Parent)^.ChildSizeRatio);
  H := Round(Attr.H/100*PMDIWindow(Parent)^.ChildSizeRatio);
  aX := -Swap.cX;
  aY := Attr.H-H+Swap.cX;
  ForEach(@MoveMDIChild);
  PMDIWindow(Parent)^.LastPos := aX+Swap.cX;
  if not Forced then ForEach(@MaximizedTop);
  if FocusFound then
  begin
   SwapArray^[Nr] := FocusSwp;
   Inc(Nr);
  end;
  WinSetMultWindowPos(HAnchor,SwapArray^[0],Nr);
  FreeMem(SwapArray,Children*SizeOf(Swp));
end;

Procedure TMDIClient.ArrangeIcons;
 var
  Swap : ^TSwpArray;
  Children,Nr : LongInt;
 Procedure Arrange(aChild : PWindowsObject);
  begin
   if aChild^.IsFlagSet(wf_MDIChild) and IsMinimized(aChild^.HWindow) then
   begin
    FillChar(Swap^[Nr],SizeOf(Swp),0);
    with Swap^[Nr] do
    begin
     wnd := aChild^.HWindow;
     fl := swp_Move;
    end;
    Inc(Nr);
   end;
 end;
 begin
  Children := CountMinimized;
  if Children = 0 then Exit;
  GetMem(Swap,Children*SizeOf(Swp));
  Nr := 0;
  ForEach(@Arrange);
  WinSetMultWindowPos(HAnchor,Swap^[0],Children);
  FreeMem(Swap,Children*SizeOf(Swp));
end;

Function TMDIClient.CloseChildren : Bool;
 Function CannotClose(aChild : PWindowsObject) : Bool;
  begin
   if aChild^.IsFlagSet(wf_MDIChild) then CannotClose := not aChild^.CanClose
   else CannotClose := false;
 end;
 Procedure DestroyMDIChild(aChild : PWindowsObject);
  begin
   if aChild^.IsFlagSet(wf_MDIChild) then aChild^.CloseWindow;
 end;
 begin
  if FirstThat(@CannotClose) = nil then
  begin
   CloseChildren := True;
   InCloseChildren := True;
   ForEach(@DestroyMDIChild);
   InCloseChildren := false;
   MDIChildren := 0;
  end else CloseChildren := false;
end;

Procedure TMDIClient.MinimizeChildren;
 var
  Swap : ^TSwpArray;
  Nr : LongInt;
 Procedure MinimizeMDIChild(aChild : PWindowsObject);
  begin
   if aChild^.IsFlagSet(wf_MDIChild) then
   begin
    FillChar(Swap^[Nr],SizeOf(Swp),0);
    with Swap^[Nr] do
    begin
     wnd := aChild^.HWindow;
     fl := swp_Minimize;
    end;
    Inc(Nr);
   end;
 end;
 begin
  if MDIChildren = 0 then Exit;
  GetMem(Swap,MDIChildren*SizeOf(Swp));
  Nr := 0;
  ForEach(@MinimizeMDIChild);
  WinSetMultWindowPos(HAnchor,Swap^[0],MDIChildren);
  FreeMem(Swap,MDIChildren*SizeOf(Swp));
end;

Procedure TMDIClient.MaximizeChildren;
 var
  Swap : ^TSwpArray;
  Nr : LongInt;
 Procedure MaximizeMDIChild(aChild : PWindowsObject);
  begin
   if aChild^.IsFlagSet(wf_MDIChild) then
   begin
    FillChar(Swap^[Nr],SizeOf(Swp),0);
    with Swap^[Nr] do
    begin
     wnd := aChild^.HWindow;
     fl := swp_Maximize;
    end;
    Inc(Nr);
   end;
 end;
 begin
  if MDIChildren = 0 then Exit;
  GetMem(Swap,MDIChildren*SizeOf(Swp));
  Nr := 0;
  ForEach(@MaximizeMDIChild);
  WinSetMultWindowPos(HAnchor,Swap^[0],MDIChildren);
  FreeMem(Swap,MDIChildren*SizeOf(Swp));
end;

Procedure TMDIClient.RestoreChildren;
 var
  Swap : ^TSwpArray;
  Nr : LongInt;
 Procedure RestoreMDIChild(aChild : PWindowsObject);
  begin
   if aChild^.IsFlagSet(wf_MDIChild) then
   begin
    FillChar(Swap^[Nr],SizeOf(Swp),0);
    with Swap^[Nr] do
    begin
     wnd := aChild^.HWindow;
     fl := swp_Restore;
    end;
    Inc(Nr);
   end;
 end;
 begin
  if MDIChildren = 0 then Exit;
  GetMem(Swap,MDIChildren*SizeOf(Swp));
  Nr := 0;
  ForEach(@RestoreMDIChild);
  WinSetMultWindowPos(HAnchor,Swap^[0],MDIChildren);
  FreeMem(Swap,MDIChildren*SizeOf(Swp));
end;

Procedure TMDIClient.Horizontal(Forced : Bool);
 var
  aY,H : Extended;
  Swap : ^TSwpArray;
  Children,Nr : LongInt;
 Procedure SetHorizontal(aChild : PWindowsObject);
  begin
   if aChild^.IsFlagSet(wf_MDIChild) then
   begin
    if Forced then
    begin
     if IsMinimized(aChild^.HWindow) then Exit;
    end else
    begin
     if not IsRestored(aChild^.HWindow) then Exit;
    end;
    with Swap^[Nr] do
    begin
     wnd := aChild^.HWindow;
     hwndInsertBehind := 0;
     fl := swp_Move or swp_Size or swp_Show or swp_Restore;
     y := Round(aY);
     x := 0;
     cx := Attr.W;
     cy := Round(H);
     ulReserved1 := 0;
     ulReserved2 := 0;
    end;
    Inc(Nr);
    aY := aY-H;
   end;
 end;
 begin
  if Forced then Children := CountNotMinimized else Children := CountRestored;
  if Children = 0 then Exit;
  GetMem(Swap,Children*SizeOf(Swp));
  H := Attr.H/Children;
  aY := Attr.H-H;
  Nr := 0;
  ForEach(@SetHorizontal);
  WinSetMultWindowPos(HAnchor,Swap^[0],MDIChildren);
  FreeMem(Swap,Children*SizeOf(Swp));
end;

Procedure TMDIClient.Vertical(Forced : Bool);
 var
  aX,W : Extended;
  Swap : ^TSwpArray;
  Children,Nr : LongInt;
 Procedure SetVertical(aChild : PWindowsObject);
  begin
   if aChild^.IsFlagSet(wf_MDIChild) then
   begin
    if Forced then
    begin
     if IsMinimized(aChild^.HWindow) then Exit;
    end else
    begin
     if not IsRestored(aChild^.HWindow) then Exit;
    end;
    with Swap^[Nr] do
    begin
     wnd := aChild^.HWindow;
     hwndInsertBehind := 0;
     fl := swp_Move or swp_Size or swp_Show or swp_Restore;
     y := 0;
     x := Round(aX);
     cx := Round(W);
     cy := Attr.H;
     ulReserved1 := 0;
     ulReserved2 := 0;
    end;
    Inc(Nr);
    aX := aX+W;
   end;
 end;
 begin
  if Forced then Children := CountNotMinimized else Children := CountRestored;
  if Children = 0 then Exit;
  GetMem(Swap,Children*SizeOf(Swp));
  aX := 0;
  W := Attr.W/Children;
  Nr := 0;
  ForEach(@SetVertical);
  WinSetMultWindowPos(HAnchor,Swap^[0],MDIChildren);
  FreeMem(Swap,Children*SizeOf(Swp));
end;

Procedure TMDIClient.UpdateSize(Forced : Bool);
 begin
  if Parent^.IsFlagSet(wf_MDIAutoSize) then
  Case PMDIWindow(Parent)^.MDIMode of
   mdi_Tile: TileChildren(Forced);
   mdi_Cascade: CascadeChildren(Forced);
   mdi_Horizontal: Horizontal(Forced);
   mdi_Vertical: Vertical(Forced);
  end;
end;

Procedure TMDIClient.InitMenu(var Msg : TMessage);
 var
  Menu,SMenu : PMenu;
 Procedure EmulateOpen(ID : LongInt;Window : HWnd);
  begin
   WinSendMsg(MDIFocusChild^.HWindow,wm_InitMenu,ID,Window);
   WinSendMsg(MDIFocusChild^.HWindow,wm_MenuEnd,ID,Window);
 end;
 Procedure CopyMenu;
  var
   Item : MenuItem;
   Count : LongInt;
   x : LongInt;
   OldMenu,OldSMenu : HWnd;
   ID : LongInt;
   Text : PChar;
   TextSize : LongInt;
  begin
   Count := SMenu^.GetCount;
   for x := 0 to Count-1 do
   begin
    ID := SMenu^.GetID(x);
    SMenu^.GetMenu(ID,false,@Item);
    TextSize := SMenu^.GetTextLength(ID);
    if TextSize = 0 then Text := nil else
    begin
     Inc(TextSize);
     GetMem(Text,TextSize);
     SMenu^.GetText(ID,TextSize,Text);
    end;
    if Item.afStyle and mis_SubMenu = mis_SubMenu then
    begin
     OldMenu := Menu^.HMenu;
     OldSMenu := SMenu^.HMenu;
     SMenu^.HMenu := Item.HWndSubMenu;
     EmulateOpen(ID,Item.HWndSubMenu);
     Item.HWndSubMenu :=  WinCreateWindow(Menu^.HMenu,wc_Menu,nil,0,0,0,0,0,SMenu^.HMenu,HWnd_Top,Item.ID,nil,nil);
     Menu^.Insert(@Item,Text);
     Menu^.HMenu := Item.HWndSubMenu;
     CopyMenu;
     Menu^.HMenu := OldMenu;
     SMenu^.HMenu := OldSMenu;
    end else Menu^.Insert(@Item,Text);
    if Text <> nil then FreeMem(Text,TextSize);
   end;
 end;
 var
  Item : MenuItem;
  ID : LongInt;
 begin
  if MaxMenu then
  begin
   if (Msg.Param1Lo >= cm_MDISysFirst) and (Msg.Param1Lo <= cm_MDISysLast) then
   begin
    MaxMenuOpen := True;
    SMenu := New(PMenu,InitHandle(GetSysMenu(MDIFocusChild^.HWindow)));
    ID := PLongArray(SysData)^[Msg.Param1Lo-cm_MDISysFirst+1];
    SMenu^.GetMenu(ID,false,@Item);
    if Item.afStyle and mis_SubMenu = mis_SubMenu then
    begin
     SMenu^.InitHandle(Item.HWndSubMenu);
     EmulateOpen(ID,Item.HWndSubMenu);
     Menu := New(PMenu,InitHandle(Msg.Param2));
     Menu^.DeleteAll;
     CopyMenu;
     Dispose(Menu,Done);
    end;
    Dispose(SMenu,Done);
   end else if (Msg.Param1Lo >= cm_MDISizeFirst) and (Msg.Param1Lo <= cm_MDISizeLast) then
   begin
    MaxMenuOpen := True;
    SMenu := New(PMenu,InitHandle(GetMinMax(MDIFocusChild^.HWindow)));
    ID := PLongArray(SizeData)^[Msg.Param1Lo-cm_MDISizeFirst+1];
    SMenu^.GetMenu(ID,false,@Item);
    if Item.afStyle and mis_SubMenu = mis_SubMenu then
    begin
     SMenu^.InitHandle(Item.HWndSubMenu);
     EmulateOpen(ID,Item.HWndSubMenu);
     Menu := New(PMenu,InitHandle(Msg.Param2));
     Menu^.DeleteAll;
     CopyMenu;
     Dispose(Menu,Done);
    end;
    Dispose(SMenu,Done);
   end;
  end;
  DefWndProc(Msg);
end;

Procedure TMDIClient.MenuEnd(var Msg : TMessage);
 begin
  if MaxMenu then if ((Msg.Param1Lo >= cm_MDISysFirst) and (Msg.Param1Lo <= cm_MDISysLast)) or ((Msg.Param1Lo >= cm_MDISizeFirst) and (Msg.Param1Lo <= cm_MDISizeLast)) then MaxMenuOpen := false;
  DefWndProc(Msg);
end;

Procedure TMDIClient.MenuSelect(var Msg : TMessage);
 var
  Item : MenuItem;
  Menu,SMenu : PMenu;
  ID,Cmd : LongInt;
 begin
  if MaxMenuOpen and (Msg.Param1Hi = 1)then
  begin
   Menu := New(PMenu,InitHandle(Msg.Param2));
   Menu^.GetMenu(Msg.Param1Lo,false,@Item);
   Dispose(Menu,Done);
   if Item.afStyle and mis_SubMenu <> mis_SubMenu then
   begin
    if Item.afStyle and mis_SysCommand = mis_SysCommand then SendSysCommand(Msg.Param1Lo) else SendCommand(Msg.Param1Lo);
    Exit;
   end;
  end;
  if MaxMenu and (Msg.Param1Hi = 1) then if (Msg.Param1Lo >= cm_MDISysFirst) and (Msg.Param1Lo <= cm_MDISysLast) then
  begin
   SMenu := New(PMenu,InitHandle(GetSysMenu(MDIFocusChild^.HWindow)));
   Cmd := PLongArray(SysData)^[Msg.Param1Lo-cm_MDISysFirst+1];
   SMenu^.GetMenu(Cmd,false,@Item);
   if Item.afStyle and mis_SubMenu <> mis_SubMenu then
   if Item.afStyle and mis_SysCommand = mis_SysCommand then SendSysCommand(Cmd) else SendCommand(Cmd);
   Dispose(SMenu,Done);
  end else if (Msg.Param1Lo >= cm_MDISizeFirst) and (Msg.Param1Lo <= cm_MDISizeLast) then
  begin
   SMenu := New(PMenu,InitHandle(GetMinMax(MDIFocusChild^.HWindow)));
   Cmd := PLongArray(SizeData)^[Msg.Param1Lo-cm_MDISizeFirst+1];
   SMenu^.GetMenu(Cmd,false,@Item);
   if Item.afStyle and mis_SubMenu <> mis_SubMenu then
   if Item.afStyle and mis_SysCommand = mis_SysCommand then SendSysCommand(Cmd) else SendCommand(Cmd);
   Dispose(SMenu,Done);
  end;
  DefWndProc(Msg);
end;

Procedure TMDIClient.ClearShadow(Window : PFrameWindow);
 var
  XShadow,YShadow : LongInt;
  Rect : RectL;
  X,Y,W,H : LongInt;
 begin
  if Window = nil then Exit;
  XShadow := PMDIWindow(Parent)^.XShadow;
  YShadow := PMDIWindow(Parent)^.YShadow;
  with Window^ do
  begin
   X := Attr.X;
   Y := Attr.Y;
   W := Attr.W;
   H := Attr.H;
  end;
  if XShadow <> 0 then
  begin
   if XShadow > 0 then
   begin
    Rect.xLeft := X+W;
    Rect.xRight := Rect.xLeft+XShadow;
   end else
   begin
    Rect.xRight := X;
    Rect.xLeft := Rect.xRight+XShadow;
   end;
   Rect.yBottom := Y-YShadow;
   Rect.yTop := Rect.yBottom+H;
   WinInvalidateRect(HWindow,@Rect,false);
  end;
  if YShadow <> 0 then
  begin
   if  YShadow > 0 then
   begin
    Rect.yTop := Y;
    Rect.yBottom := Rect.yTop-YShadow;
   end else
   begin
    Rect.yBottom := Y+H;
    Rect.yTop := Rect.yBottom-YShadow;
   end;
   Rect.xLeft := X+XShadow;
   Rect.xRight := Rect.xLeft+W-XShadow;
   WinInvalidateRect(HWindow,@Rect,false);
  end;
end;

Procedure TMDIClient.DrawShadow(PS : HPS;Window : PFrameWindow;Clear : Bool);
 var
  XShadow,YShadow : LongInt;
  X,Y,W,H : LongInt;
  DrawPS : HPS;
  Color : LongInt;
  Rect1,Rect2 : RectL;
  Rect1Used,Rect2Used : Bool;
 Procedure DoClear;
  var
   Rect,Rect3 : RectL;
   Ok : Bool;
  begin
   if XShadow <> 0 then
   begin
    if XShadow > 0 then
    begin
     Rect.xLeft := SX+SW;
     Rect.xRight := Rect.xLeft+XShadow;
    end else
    begin
     Rect.xRight := SX;
     Rect.xLeft := Rect.xRight+XShadow;
    end;
    Rect.yBottom := SY-YShadow;
    Rect.yTop := Rect.yBottom+SH;
    WinInvalidateRect(HWindow,@Rect,false);
    if Rect1Used then WinValidateRect(HWindow,@Rect1,false);
   end;
   if YShadow <> 0 then
   begin
    if  YShadow > 0 then
    begin
     Rect.yTop := SY;
     Rect.yBottom := Rect.yTop-YShadow;
    end else
    begin
     Rect.yBottom := SY+SH;
     Rect.yTop := Rect.yBottom-YShadow;
    end;
    Rect.xLeft := SX+XShadow;
    Rect.xRight := Rect.xLeft+SW-XShadow;
    WinInvalidateRect(HWindow,@Rect,false);
    if Rect2Used then WinValidateRect(HWindow,@Rect2,false);
   end;
 end;
 begin
  XShadow := PMDIWindow(Parent)^.XShadow;
  YShadow := PMDIWindow(Parent)^.YShadow;
  if not IsMinimized(Window^.HWindow) then
  begin
   with Window^ do
   begin
    X := Attr.X;
    Y := Attr.Y;
    W := Attr.W;
    H := Attr.H;
   end;
   Color := clr_DarkGray;
   if PS <> 0 then DrawPS := PS else DrawPS := WinGetPS(HWindow);
   if XShadow <> 0 then
   begin
    Rect1Used := True;
    if XShadow > 0 then
    begin
     Rect1.xLeft := X+W;
     Rect1.xRight := Rect1.xLeft+XShadow;
    end else
    begin
     Rect1.xRight := X;
     Rect1.xLeft := Rect1.xRight+XShadow;
    end;
    Rect1.yBottom := Y-YShadow;
    Rect1.yTop := Rect1.yBottom+H;
    WinFillRect(DrawPS,Rect1,Color);
   end else Rect1Used := false;
   if YShadow <> 0 then
   begin
    Rect2Used := True;
    if  YShadow > 0 then
    begin
     Rect2.yTop := Y;
     Rect2.yBottom := Rect2.yTop-YShadow;
    end else
    begin
     Rect2.yBottom := Y+H;
     Rect2.yTop := Rect2.yBottom-YShadow;
    end;
    Rect2.xLeft := X+XShadow;
    Rect2.xRight := Rect2.xLeft+W-XShadow;
    WinFillRect(DrawPS,Rect2,Color);
   end else Rect2Used := false;
   if PS = 0 then WinReleasePS(DrawPS);
  end else
  begin
   Rect1Used := false;
   Rect2Used := false;
  end;
  if Clear then DoClear;
end;

Procedure TMDIClient.RemoveMaxMenu;
 var
  Menu : PMenu;
  x,y : LongInt;
 begin
  Menu := PMDIWindow(Parent)^.Menu;
  WinSetWindowULong(Menu^.HMainMenu,qwl_Style,OldMenuStyle);
  WinEnableWindowUpdate(Menu^.HMainMenu,false);
  if SysData <> nil then
  begin
   x := PLongArray(SysData)^[0];
   Dec(PMDIWindow(Parent)^.ChildMenuPos,x);
   for y := 1 to x do Menu^.Delete(cm_MDISysFirst+y-1,false);
   FreeMem(SysData,(PLongArray(SysData)^[0]+1)*4);
   SysData := nil;
  end;
  if SizeData <> nil then
  begin
   x := PLongArray(SizeData)^[0];
   for y := 1 to x do Menu^.Delete(cm_MDISizeFirst+y-1,false);
   FreeMem(SizeData,(PLongArray(SizeData)^[0]+1)*4);
   SizeData := nil;
  end;
  WinEnableWindowUpdate(Menu^.HMainMenu,True);
  MaxMenu := false;
end;

Procedure TMDIClient.CreateMaxMenu(Window : PFrameWindow;NewSwp : PSwp);
 var
  PS : HPS;
  DC : HDC;
 Procedure InitPSDC;
  var
   DOP : DevOpenStruc;
   Size : SizeL;
  begin
   with DOP do
   begin
    pszLogAddress := nil;
    pdriv := nil;
    pszDataType := nil;
    pszDriverName := 'DISPLAY';
   end;
   DC := DevOpenDC(HAnchor,od_Memory,'*',4,@DOP,0);
   Size.cX := 0;
   Size.cY := 0;
   PS := GpiCreatePS(HAnchor,DC,Size,pu_Pels or gpia_Assoc);
   if PS = 0 then
   begin
    DevCloseDC(DC);
    DC := 0;
   end;
 end;
 Procedure ClosePSDC;
  begin
   GpiAssociate(PS,0);
   DevCloseDC(DC);
   WinReleasePS(PS);
 end;
 Function DuplicateBitmap(Bmp : HBitmap) : HBitmap;
  const
   DOP : DevOpenStruc = (pszLogAddress:nil;pszDriverName:'DISPLAY';pDriv:nil;pszDataType:nil;pszComment:nil;pszQueueProcName:nil;pszQueueProcParams:nil;pszSpoolerParams:nil;pszNetworkParams:nil);
  var
   Header : BitmapInfoHeader2;
   Info : PBitmapInfo2;
   Buffer : PByte;
   OldBmp : HBitmap;
   NewBmp : HBitmap;
   Points : array[0..3]of PointL;
   PS : HPS;
   DC : HDC;
   Size : SizeL;
  begin
   DuplicateBitmap := 0;
   if Bmp <> 0 then
   begin
    Header.cbFix := SizeOf(Header);
    GpiQueryBitmapInfoHeader(Bmp,Header);
    Buffer := nil;
    Info := nil;
    FillChar(Size,SizeOf(Size),0);
    DC := DevOpenDC(HAnchor,od_Memory,'*',5,@DOP,0);
    Size.cx := 0;
    Size.cy := 0;
    PS := GpiCreatePS(HAnchor,DC,Size,pu_Pels or gpit_Micro or gpia_Assoc);
    NewBmp := GpiCreateBitmap(PS,Header,0,Buffer,Info^);
    if NewBmp = 0 then
    begin
     GpiDestroyPS(PS);
     DevCloseDC(DC);
     Exit;
    end;
    OldBmp := GpiSetBitmap(PS,NewBmp);
    Points[0].X := 0;
    Points[0].Y := 0;
    Points[2] := Points[0];
    Points[1].X := Header.cX;
    Points[1].Y := Header.cY;
    Points[3] := Points[1];
    if GpiWCBitBlt(PS,Bmp,4,Points[0],rop_SrcCopy,0) = 0 then
    begin
     GpiDeleteBitmap(NewBmp);
     NewBmp := 0;
    end;
    GpiSetBitmap(PS,OldBmp);
    GpiDestroyPS(PS);
    DevCloseDC(DC);
    DuplicateBitmap := NewBmp;
   end else DuplicateBitmap := 0;
 end;
 var
  Menu,SMenu : PMenu;
  Item : MenuItem;
  x,y,Count,RealCount : LongInt;
  SysMenu : HWnd;
  MenuText : PChar;
  MenuTextSize : LongInt;
  ID : LongInt;
  OldH : LongInt;
  OldSwp : Swp;
  NewSizeData : Pointer;
 begin
  MaxMenu := True;
  OldH := Attr.H;
  Menu := PMDIWindow(Parent)^.Menu;
  OldMenuStyle := WinQueryWindowULong(Menu^.HMainMenu,qwl_Style);
  WinSetWindowULong(Menu^.HMainMenu,qwl_Style,OldMenuStyle or ms_ActionBar {or ms_TitleButton});
  InitPSDC;
  WinEnableWindowUpdate(Menu^.HMainMenu,false);
  SysMenu := GetSysMenu(Window^.HWindow);
  if SysMenu <> 0 then
  begin
   SMenu := New(PMenu,InitHandle(SysMenu));
   Count := SMenu^.GetCount;
   Inc(PMDIWindow(Parent)^.ChildMenuPos,Count);
   if SysData <> nil then FreeMem(SysData,(PLongArray(SysData)^[0]+1)*4);
   GetMem(SysData,(Count+1)*4);
   PLongArray(SysData)^[0] := Count;
   for y := 1 to Count do
   begin
    x := SMenu^.GetID(y-1);
    PLongArray(SysData)^[y] := x;
    ID := SMenu^.GetID(y-1);
    SMenu^.GetMenu(ID,false,@Item);
    Item.ID := cm_MDISysFirst+y-1;
    if Item.afStyle and mis_SubMenu = mis_SubMenu then Item.HWndSubMenu := WinCreateWindow(SMenu^.HMainMenu,wc_Menu,nil,0,0,0,0,0,SMenu^.HMainMenu,HWnd_Top,Item.ID,nil,nil)
    else Item.HWndSubMenu := 0;
    if Item.afStyle and mis_Bitmap = mis_Bitmap then
    begin
     Item.afStyle := mis_Bitmap;
     Item.HItem := DuplicateBitmap(Item.HItem);
    end else Item.afStyle := mis_Text;
    Item.afAttribute := 0;
    Item.iPosition := y-1;
    MenuTextSize := SMenu^.GetTextLength(ID);
    if MenuTextSize = 0 then MenuText := nil else
    begin
     Inc(MenuTextSize);
     GetMem(MenuText,MenuTextSize);
     SMenu^.GetText(ID,MenuTextSize,MenuText);
    end;
    Menu^.Insert(@Item,nil);
    if MenuText <> nil then FreeMem(MenuText,MenuTextSize);
   end;
   Dispose(SMenu,Done);
  end;
  SysMenu := GetMinMax(Window^.HWindow);
  if SysMenu <> 0 then
  begin
   SMenu := New(PMenu,InitHandle(SysMenu));
   RealCount := SMenu^.GetCount;
   Count := 2;
   if SizeData <> nil then FreeMem(SizeData,(PLongArray(SizeData)^[0]+1)*4);
   GetMem(SizeData,(Count+1)*4);
   PLongArray(SizeData)^[0] := Count;
   x := 1;
   for y := 1 to RealCount do
   begin
    ID := SMenu^.GetID(y-1);
    if (ID = sc_Restore) or (ID = sc_Minimize) then
    begin
     PLongArray(SizeData)^[x] := ID;
     SMenu^.GetMenu(ID,false,@Item);
     if Item.afStyle and mis_Bitmap = mis_Bitmap then
     begin
      Item.afStyle := mis_Bitmap;
      Item.HItem := DuplicateBitmap(Item.HItem);
     end else Item.afStyle := mis_Text;
     Item.afStyle := Item.afStyle or mis_ButtonSeparator;
     Item.afAttribute := 0;
     Item.ID := cm_MDISizeFirst+x-1;
     Item.HWndSubMenu := 0;
     Item.iPosition := mit_End;
     MenuTextSize := SMenu^.GetTextLength(ID);
     if MenuTextSize = 0 then MenuText := nil else
     begin
      Inc(MenuTextSize);
      GetMem(MenuText,MenuTextSize);
      SMenu^.GetText(ID,MenuTextSize,MenuText);
     end;
     Menu^.Insert(@Item,nil);
     if MenuText <> nil then FreeMem(MenuText,MenuTextSize);
     Inc(x);
    end;
   end;
   if x < 3 then
   begin
    if x = 1 then NewSizeData := nil else
    begin
     GetMem(SizeData,x*4);
     PLongArray(SizeData)^[0] := x-1;
     for y := 1 to x-1 do PLongArray(NewSizeData)^[y] := PLongArray(SizeData)^[y];
    end;
    FreeMem(SizeData,(PLongArray(SizeData)^[0]+1)*4);
    SizeData := NewSizeData;
   end;
   Dispose(SMenu,Done);
  end;
  WinEnableWindowUpdate(Menu^.HMainMenu,True);
  ClosePSDC;
  if OldH <> Attr.H then Dec(NewSwp^.cY,OldH-Attr.H);
end;

Procedure TMDIClient.ChildMinimized(aChild : PFrameWindow);
 begin
  if aChild <> nil then
  begin
   UpdateSize(false);
  end;
end;

Procedure TMDIClient.ChildRestored(aChild : PFrameWindow);
 begin
  if aChild <> nil then
  begin
   UpdateSize(false);
  end;
end;

Procedure TMDIClient.ChildMaximized(aChild : PFrameWindow);
 begin
  if aChild <> nil then
  begin
   UpdateSize(false);
  end;
end;

Procedure TMDIClient.InitAdjustFrame(Window : PFrameWindow;var Msg : TMessage);
 var
  Swp : PSwp;
 begin
  if PMDIWindow(Parent)^.WinMDI and (PMDIWindow(Parent)^.Menu <> nil) and (not InMaxMenu) then
  begin
   InMaxMenu := True;
   Swp := PSwp(Msg.Param1);
   if Swp^.fl and swp_Minimize = swp_Minimize then
   begin
    if MaxMenu and (MDIFocusChild = Window) then RemoveMaxMenu;
   end else if Swp^.fl and swp_Restore = swp_Restore then
   begin
    if MaxMenu and (MDIFocusChild = Window) then RemoveMaxMenu;
   end else if Swp^.fl and swp_Maximize = swp_Maximize then
   begin
    if (MDIFocusChild = Window) then if (not MaxMenu) then CreateMaxMenu(Window,Swp) else if not IsMaximized(Window^.HWindow) then Window^.UpdateFrame(0);
   end;
   InMaxMenu := false;
  end;
end;

Procedure TMDIClient.EndAdjustFrame(Window : PFrameWindow;var Msg : TMessage);
 begin
end;

Procedure TMDIClient.InitAdjustWindow(Window : PFrameWindow;var Msg : TMessage);
 begin
  if PMDIWindow(Parent)^.UseShadow then
  begin
   if IsMinimized(Window^.HWindow) then
   begin
    SX := 0;
    SY := 0;
    SW := 0;
    SH := 0;
   end else with Window^.Attr do
   begin
    SX := X;
    SY := Y;
    SW := W;
    SH := H;
   end;
  end;
end;

Procedure TMDIClient.EndAdjustWindow(Window : PFrameWindow;var Msg : TMessage);
 var
  Swp : PSwp;
 begin
  Swp := PSwp(Msg.Param1);
  if Swp^.fl and swp_Minimize = swp_Minimize then ChildMinimized(Window)
  else if Swp^.fl and swp_Restore = swp_Restore then
  begin
   ChildRestored(Window);
   if Window <> nil then
   begin
    Swp^.x := Window^.Attr.X;
    Swp^.y := Window^.Attr.Y;
    Swp^.cx := Window^.Attr.W;
    Swp^.cy := Window^.Attr.H;
   end;
  end else if Swp^.fl and swp_Maximize = swp_Maximize then ChildMaximized(Window);
  if PMDIWindow(Parent)^.UseShadow then DrawShadow(0,Window,True);
end;

Procedure TMDIClient.SizeChanged(OldW,OldH : LongInt);
 var
  Pos : LongInt;
  Swap : ^TSwpArray;
 Procedure FillMaximize(aChild : PWindowsObject);
  begin
   if aChild^.IsFlagSet(wf_MDIChild) then
   begin
    if IsMaximized(aChild^.HWindow) then
    begin
     WinQueryWindowPos(aChild^.HWindow,Swap^[Pos]);
     with Swap^[Pos] do
     begin
      wnd := aChild^.HWindow;
      hwndInsertBehind := 0;
      fl := swp_Size or swp_Maximize;
      Inc(cx,Attr.W-OldW);
      Inc(cy ,Attr.H-OldH);
      ulReserved1 := 0;
      ulReserved2 := 0;
     end;
     Inc(Pos);
    end;
   end;
 end;
 Procedure ArrangeTop(aChild : PWindow);
  begin
   if aChild^.IsFlagSet(wf_MDIChild) then
   begin
    if IsMaximized(aChild^.HWindow) then
    WinSetWindowUShort(aChild^.HWindow,qws_YRestore,UShort(WinQueryWindowUShort(aChild^.HWindow,qws_YRestore)+Attr.H-OldH))
    else WinSetWindowPos(aChild^.HWindow,0,aChild^.Attr.X,aChild^.Attr.Y+Attr.H-OldH,0,0,swp_Move);
   end;
 end;
 Procedure ArrangeRight(aChild : PWindow);
  begin
   if aChild^.IsFlagSet(wf_MDIChild) then
   begin
    if IsMaximized(aChild^.HWindow) then
    WinSetWindowUShort(aChild^.HWindow,qws_XRestore,UShort(WinQueryWindowUShort(aChild^.HWindow,qws_XRestore)+Attr.W-OldW))
    else WinSetWindowPos(aChild^.HWindow,0,aChild^.Attr.X+Attr.W-OldW,aChild^.Attr.Y,0,0,swp_Move);
   end;
 end;
 Procedure UpdateMaximized;
  var
   x : LongInt;
  begin
   x := CountMaximized;
   if x > 0 then
   begin
    GetMem(Swap,x*SizeOf(Swp));
    Pos := 0;
    ForEach(@FillMaximize);
    WinSetMultWindowPos(HAnchor,Swap^[0],x);
    FreeMem(Swap,x*SizeOf(Swp));
   end;
   if Parent^.IsFlagSet(wf_MDIArrangeTop) then ForEach(@ArrangeTop);
   if Parent^.IsFlagSet(wf_MDIArrangeRight) then ForEach(@ArrangeRight);
 end;
 begin
  inherited SizeChanged(OldW,OldH);
  UpdateMaximized;
  if Parent^.IsFlagSet(wf_MDIAutoSize) and (not InMaxMenu) then UpdateSize(false);
end;

Procedure TMDIClient.WMChord(var Msg : TMessage);
 begin
  if MDIChildren > 1 then PMDIWindow(Parent)^.CMMDIMore(Msg);
  Msg.Result := 1;
end;

Procedure TMDIClient.SendSysCommand(Cmd : LongInt);
 var
  Param2 : LongInt;
 begin
  if (MDIChildren <> 0) and (MDIFocusChild <> nil) then
  begin
   Param2 := cmdsrc_Menu;
   FnWP(MDIFocusChild^.OldWndProc)(MDIFocusChild^.HWindow,wm_SysCommand,Cmd,Param2);
  end;
end;

Procedure TMDIClient.SendCommand(Cmd : LongInt);
 var
  Param2 : LongInt;
 begin
  if (MDIChildren <> 0) and (MDIFocusChild <> nil) then
  begin
   Param2 := cmdsrc_Menu;
   FnWP(MDIFocusChild^.OldWndProc)(MDIFocusChild^.HWindow,wm_Command,Cmd,Param2);
  end;
end;

Procedure TMDIClient.CloseChild;
 begin
  SendSysCommand(sc_Close);
end;

Procedure TMDIClient.RestoreChild;
 begin
  SendSysCommand(sc_Restore);
end;

Procedure TMDIClient.NextChild;
 begin
  if (MDIChildren > 1) and (MDIFocusChild <> nil) then MDIFocusChild^.SiblingList^.Focus;
end;

Procedure TMDIClient.MoveChild;
 begin
  SendSysCommand(sc_Move);
end;

Procedure TMDIClient.SizeChild;
 begin
  SendSysCommand(sc_Size);
end;

Procedure TMDIClient.MinimizeChild;
 begin
  SendSysCommand(sc_Minimize);
end;

Procedure TMDIClient.MaximizeChild;
 begin
  SendSysCommand(sc_Maximize);
end;

Procedure TMDIClient.HideChild;
 begin
  SendSysCommand(sc_Hide);
end;

Procedure TMDIClient.WMContextMenu(var Msg : TMessage);
 begin
  PMDIWindow(Parent)^.OpenPopup(MDIChildren);
  Msg.Result := 1;
end;

{ TFrameObject }

Constructor TFrameObject.Init(TheWindow : PFrameWindow);
 begin
  inherited Init;
  Window := TheWindow;
  if Window = nil then fail;
end;

Constructor TFrameObject.Load(var S : TStream);
 begin
  inherited Init;
  Window := nil;
end;

Procedure TFrameObject.Store(var S : TStream);
 begin
end;

{ TScroller }

Constructor TScroller.Init(TheWindow : PFrameWindow;TheXUnit,TheYUnit : SmallInt;TheXRange,TheYRange : LongInt);
 begin
  inherited Init(TheWindow);
  XPos := 0;
  YPos := 0;
  XUnit := TheXUnit;
  YUnit := TheYUnit;
  XRange := TheXRange;
  YRange := TheYRange;
  XLine := 1;
  YLine := 1;
  XPage := 1;
  YPage := 1;
  HasHScrollBar := Window^.flCreate and fcf_HorzScroll = fcf_HorzScroll;
  HasVScrollBar := Window^.flCreate and fcf_VertScroll = fcf_VertScroll;
  HWindowHorz := 0;
  HWindowVert := 0;
  AutoMode := True;
  TrackMode := True;
  AutoOrg := True;
  ScrollFlags := sw_ScrollChildren or sw_InvalidateRgn;
end;

Destructor TScroller.Done;
 begin
  if Window^.Scroller = @Self then Window^.Scroller := nil;
  inherited Done;
end;

Constructor TScroller.Load(var S : TStream);
 begin
  inherited Load(S);
  S.Read(XPos,SizeOf(XPos));
  S.Read(YPos,SizeOf(YPos));
  S.Read(XUnit,SizeOf(XUnit));
  S.Read(YUnit,SizeOf(YUnit));
  S.Read(XRange,SizeOf(XRange));
  S.Read(YRange,SizeOf(YRange));
  S.Read(XLine,SizeOf(XLine));
  S.Read(YLine,SizeOf(YLine));
  S.Read(XPage,SizeOf(XPage));
  S.Read(YPage,SizeOf(YPage));
  S.Read(HasHScrollBar,SizeOf(HasHScrollBar));
  S.Read(HasVScrollBar,SizeOf(HasVScrollBar));
  HWindowHorz := 0;
  HWindowVert := 0;
  S.Read(AutoMode,SizeOf(AutoMode));
  S.Read(TrackMode,SizeOf(TrackMode));
  S.Read(AutoOrg,SizeOf(AutoOrg));
  S.Read(ScrollFlags,SizeOf(ScrollFlags));
end;

Procedure TScroller.Store(var S : TStream);
 begin
  inherited Store(S);
  S.Write(XPos,SizeOf(XPos));
  S.Write(YPos,SizeOf(YPos));
  S.Write(XUnit,SizeOf(XUnit));
  S.Write(YUnit,SizeOf(YUnit));
  S.Write(XRange,SizeOf(XRange));
  S.Write(YRange,SizeOf(YRange));
  S.Write(XLine,SizeOf(XLine));
  S.Write(YLine,SizeOf(YLine));
  S.Write(XPage,SizeOf(XPage));
  S.Write(YPage,SizeOf(YPage));
  S.Write(HasHScrollBar,SizeOf(HasHScrollBar));
  S.Write(HasVScrollBar,SizeOf(HasVScrollBar));
  S.Write(AutoMode,SizeOf(AutoMode));
  S.Write(TrackMode,SizeOf(TrackMode));
  S.Write(AutoOrg,SizeOf(AutoOrg));
  S.Write(ScrollFlags,SizeOf(ScrollFlags));
end;

Procedure TScroller.InitScroller;
 begin
  if Window <> nil then
  begin
   if HasHScrollBar then HWindowHorz := GetHorzScroll(Window^.HWindow);
   if HasVScrollBar then HWindowVert := GetVertScroll(Window^.HWindow);
  end;
end;

Procedure TScroller.SetUnits(TheXUnit,TheYUnit : LongInt);
 begin
  XUnit := TheXUnit;
  YUnit := TheYUnit;
  SetPageSize;
end;

Procedure TScroller.SetPageSize;
 var
  ClientRect : RectL;
  Width,Height : SmallInt;
 begin
  WinQueryWindowRect(Window^.ClientWnd^.HWindow,ClientRect);
  with ClientRect do
  begin
   Width := xRight-xLeft;
   Height := yTop-yBottom;
   if (Width <> 0) and (Height <> 0) and (XUnit > 0) and (YUnit > 0) then
   begin
    XPage := ((Width+1) div XUnit)-1;
    YPage := ((Height+1) div YUnit)-1;
   end;
  end;
end;

Procedure TScroller.SetSBarRange;
 begin
  if HasHScrollBar then
  begin
   WinSendMsg(HWindowHorz,sbm_SetScrollBar,Max(0,Min(XPos,XRange)),mpFrom2Short(0,Min(XRange,MaxSmallInt)));
   WinSendMsg(HWindowHorz,sbm_SetThumbSize,mpFrom2Short(Window^.ClientWnd^.Attr.W,Window^.ClientWnd^.Attr.W+XRange),0);
  end;
  if HasVScrollBar then
  begin
   WinSendMsg(HWindowVert,sbm_SetScrollBar,Max(0,Min(YPos,YRange)),mpFrom2Short(0,Min(YRange,MaxSmallInt)));
   WinSendMsg(HWindowVert,sbm_SetThumbSize,mpFrom2Short(Window^.ClientWnd^.Attr.H,Window^.ClientWnd^.Attr.H+YRange),0);
  end;
end;

Procedure TScroller.SetRange(TheXRange,TheYRange : LongInt);
 begin
  XRange := TheXRange;
  YRange := TheYRange;
  SetSBarRange;
  ScrollTo(Min(TheXRange,XPos),Min(TheYRange,YPos));
end;

Function TScroller.GetHPos : SmallInt;
 begin
  if HasHScrollBar then GetHPos := WinSendMsg(HWindowHorz,sbm_QueryPos,0,0) else GetHPos := 0;
end;

Function TScroller.GetVPos : SmallInt;
 begin
  if HasVScrollBar then GetVPos := WinSendMsg(HWindowVert,sbm_QueryPos,0,0) else GetVPos := 0;
end;

Function TScroller.GetXPos : LongInt;
 begin
  GetXPos := GetHPos*XUnit;
end;

Function TScroller.GetYPos : LongInt;
 begin
  GetYPos := GetVPos*YUnit;
end;

Function TScroller.SetHPos(aPos : SmallInt) : Bool;
 var
  Return : Bool;
 begin
  if HasHScrollBar then
  begin
   Return := WinSendMsg(HWindowHorz,sbm_SetPos,Max(0,Min(aPos,XRange)),0) = 1;
   if Return then XPos := aPos;
   SetHPos := Return;
  end else SetHPos := false;
end;

Function TScroller.SetVPos(aPos : SmallInt) : Bool;
 var
  Return : Bool;
 begin
  if HasVScrollBar then
  begin
   Return := WinSendMsg(HWindowVert,sbm_SetPos,Max(0,Min(aPos,YRange)),0) = 1;
   if Return then YPos := aPos;
   SetVPos := Return;
  end else SetVPos := false;
end;

Function TScroller.SetXPos(aPos : LongInt) : Bool;
 begin
  SetXPos := SetHPos(aPos div XUnit);
end;

Function TScroller.SetYPos(aPos : LongInt) : Bool;
 begin
  SetYPos := SetVPos(aPos div YUnit);
end;

Procedure TScroller.ScrollHTo(X : SmallInt);
 var
  NewPos : SmallInt;
 begin
  if HasHScrollBar then
  begin
   NewPos := Max(0,Min(X,XRange));
   if AutoOrg then WinScrollWindow(Window^.ClientWnd^.HWindow,-(NewPos-XPos)*XUnit,0,nil,nil,0,nil,ScrollFlags)
   else WinInvalidateRect(Window^.ClientWnd^.HWindow,nil,True);
   SetHPos(NewPos);
  end;
end;

Procedure TScroller.ScrollVTo(Y : SmallInt);
 var
  NewPos : SmallInt;
 begin
  if HasVScrollBar then
  begin
   NewPos := Max(0,Min(Y,YRange));
   if AutoOrg then WinScrollWindow(Window^.ClientWnd^.HWindow,0,(NewPos-YPos)*YUnit,nil,nil,0,nil,ScrollFlags)
   else WinInvalidateRect(Window^.ClientWnd^.HWindow,nil,True);
   SetVPos(NewPos);
  end;
end;

Procedure TScroller.ScrollTo(X,Y : LongInt);
 var
  NewXPos,NewYPos : LongInt;
 begin
  NewXPos := Max(0,Min(X,XRange));
  NewYPos := Max(0,Min(Y,YRange));
  if (NewXPos <> XPos) or (NewYPos <> YPos) then
  begin
   if AutoOrg then WinScrollWindow(Window^.ClientWnd^.HWindow,-(NewXPos-XPos)*XUnit,(NewYPos-YPos)*YUnit,nil,nil,0,nil,ScrollFlags)
   else WinInvalidateRect(Window^.ClientWnd^.HWindow,nil,True);
   XPos := NewXPos;
   YPos := NewYPos;
   if HasHScrollBar then SetHPos(NewXPos);
   if HasVScrollBar then SetVPos(NewYPos);
  end;
end;

Procedure TScroller.ScrollHBy(Dx : SmallInt);
 begin
  ScrollHTo(XPos+Dx);
end;

Procedure TScroller.ScrollVBy(Dy : SmallInt);
 begin
  ScrollVTo(YPos+Dy);
end;

Procedure TScroller.ScrollBy(Dx,Dy : LongInt);
 begin
  ScrollTo(XPos+Dx,YPos+Dy);
end;

Procedure TScroller.HScroll(ScrollRequest,ThumbPos : SmallInt);
 begin
  Case ScrollRequest of
   sb_LineRight: ScrollHBy(XLine);
   sb_LineLeft: ScrollHBy(-XLine);
   sb_PageRight: ScrollHBy(XPage);
   sb_PageLeft: ScrollHBy(-XPage);
   sb_SliderTrack: if ThumbPos <> 0 then if TrackMode then ScrollHTo(ThumbPos);
   sb_SliderPosition: ScrollHTo(GetHPos);
  end;
end;

Procedure TScroller.VScroll(ScrollRequest,ThumbPos : SmallInt);
 begin
  Case ScrollRequest of
   sb_LineDown: ScrollVBy(YLine);
   sb_LineUp: ScrollVBy(-YLine);
   sb_PageDown: ScrollVBy(YPage);
   sb_PageUp: ScrollVBy(-YPage);
   sb_SliderTrack: if ThumbPos <> 0 then if TrackMode then ScrollVTo(ThumbPos);
   sb_SliderPosition: ScrollVTo(GetVPos);
  end;
end;

Function TScroller.IsVisibleRect(X,Y : LongInt;XExt,YExt : SmallInt) : Bool;
 begin
  IsVisibleRect := (X+XExt >= XPos) and (Y+YExt >= YPos) and (X < XPos+XPage) and (Y < YPos+YPage);
end;

Function TScroller.GetHRange : LongInt;
 begin
  GetHRange := XRange;
end;

Function TScroller.GetVRange : LongInt;
 begin
  GetVRange := YRange;
end;

Procedure TScroller.EnableHScroller;
 begin
  if not HasHScrollBar then
  begin
   HWindowHorz := WinCreateWindow(Window^.HWindow,wc_ScrollBar,nil,ws_Visible or sbs_Horz or sbs_AutoTrack or sbs_AutoSize,0,0,0,0,Window^.HWindow,HWnd_Top,fid_HorzScroll,nil,nil);
   if HWindowHorz <> 0 then
   begin
    Window^.flCreate := Window^.flCreate or fcf_HorzScroll;
    HasHScrollBar := True;
    WinSendMsg(Window^.HWindow,wm_UpdateFrame,fcf_HorzScroll,0);
    WinSendMsg(HWindowHorz,sbm_SetScrollBar,Max(0,Min(XPos,XRange)),mpFrom2Short(0,Min(XRange,MaxSmallInt)));
   end;
  end;
end;

Procedure TScroller.EnableVScroller;
 begin
  if not HasVScrollBar then
  begin
   HWindowVert := WinCreateWindow(Window^.HWindow,wc_ScrollBar,nil,ws_Visible or sbs_Vert or sbs_AutoTrack or sbs_AutoSize,0,0,0,0,Window^.HWindow,HWnd_Top,fid_VertScroll,nil,nil);
   if HWindowVert <> 0 then
   begin
    Window^.flCreate := Window^.flCreate or fcf_VertScroll;
    HasVScrollBar := True;
    WinSendMsg(Window^.HWindow,wm_UpdateFrame,fcf_VertScroll,0);
    WinSendMsg(HWindowVert,sbm_SetScrollBar,Max(0,Min(YPos,YRange)),mpFrom2Short(0,Min(YRange,MaxSmallInt)));
   end;
  end;
end;

Procedure TScroller.DisableHScroller;
 begin
  if HasHScrollBar then
  begin
   if WinDestroyWindow(HWindowHorz) then
   begin
    Window^.flCreate := Window^.flCreate and not fcf_HorzScroll;
    HWindowHorz := 0;
    HasHScrollBar := false;
    WinSendMsg(Window^.HWindow,wm_UpdateFrame,fcf_HorzScroll,0);
   end;
  end;
end;

Procedure TScroller.DisableVScroller;
 begin
  if HasVScrollBar then
  begin
   if WinDestroyWindow(HWindowVert) then
   begin
    Window^.flCreate := Window^.flCreate and not fcf_VertScroll;
    HWindowVert := 0;
    HasVScrollBar := false;
    WinSendMsg(Window^.HWindow,wm_UpdateFrame,fcf_VertScroll,0);
   end;
  end;
end;

Procedure TScroller.BeginView(PS : HPS;var Rect : RectL);
 var
  XOrg,YOrg : LongInt;
  ViewRect : RectL;
 begin
  XOrg := XPos*XUnit;
  YOrg := YPos*YUnit;
  if AutoOrg and (XOrg <= MaxSmallInt) and (YOrg <= MaxSmallInt) then
  begin
   GpiQueryPageViewPort(PS,ViewRect);
   with ViewRect do
   begin
    Dec(xLeft,XOrg);
    Dec(xRight,XOrg);
    Inc(yBottom,YOrg);
    Inc(yTop,YOrg);
   end;
   GpiSetPageViewPort(PS,ViewRect);
  end;
end;

Procedure TScroller.SetHLinePage(aLine,aPage : SmallInt);
 begin
  XLine := aLine;
  XPage := aPage;
end;

Procedure TScroller.SetVLinePage(aLine,aPage : SmallInt);
 begin
  YLine := aLine;
  YPage := aPage;
end;

Procedure TScroller.AutoLinePage;
 begin
  XLine := Max(1,XRange div 100);
  XPage := Max(1,XRange div 10);
  YLine := Max(1,YRange div 100);
  YPage := Max(1,YRange div 10);
end;

Procedure TScroller.AutoScroll;
 var
  Point : PointL;
  ClientRect : RectL;
  Dx,Dy : LongInt;
 begin
  if AutoMode then
  begin
   WinQueryPointerPos(HWnd_Desktop,Point);
   WinMapWindowPoints(HWnd_Desktop,Window^.ClientWnd^.HWindow,Point,1);
   WinQueryWindowRect(Window^.ClientWnd^.HWindow,ClientRect);
   Dx := 0;
   Dy := 0;
   if Point.Y > ClientRect.yTop then Dy := Min(-YLine,Max(-YPage,(Point.Y div 10)*YLine))
   else if Point.Y < 0 then Dy := Max(YLine,Min(YPage,((Point.Y-ClientRect.yBottom) div 10)*YLine));
   if Point.X < 0 then Dx := Min(-XLine,Max(-XPage,(Point.X div 10)*XLine))
   else if Point.X > ClientRect.xRight then Dx := Max(XLine,Min(XPage,((Point.X-ClientRect.xRight) div 10)*XLine));
   ScrollBy(Dx, Dy);
  end;
end;

{ TMenu }

Constructor TMenu.Init(TheWindow : PFrameWindow);
 begin
  inherited Init(TheWindow);
  HMenu := 0;
  HMainMenu := 0;
  OldPosList := nil;
end;

Constructor TMenu.InitHandle(Menu : HWnd);
 begin
  Window := nil;
  HMenu := Menu;
  HMainMenu := Menu;
  OldPosList := nil;
end;

Constructor TMenu.InitResource(TheWindow : PWindowsObject;ID : LongInt);
 begin
  inherited Init(PFrameWindow(TheWindow));
  HMenu :=  WinLoadMenu(TheWindow^.HWindow,Application^.Module,ID);
  if HMenu = 0 then fail;
  HMainMenu := HMenu;
  OldPosList := nil;
end;

Constructor TMenu.Load(var S : TStream);
 begin
  inherited Load(S);
  HMenu := 0;
  HMainMenu := 0;
  OldPosList := nil;
end;

Destructor TMenu.Done;
 begin
  FreeOldPosList;
  inherited Done;
end;

Procedure TMenu.InitMenu;
 begin
  if Window <> nil then
  begin
   HMenu := WinWindowFromID(Window^.HWindow,fid_Menu);
   HMainMenu := HMenu;
   FreeOldPosList;
  end;
end;

Procedure TMenu.InitSysMenu;
 begin
  if Window <> nil then
  begin
   HMenu := GetSysMenu(Window^.HWindow);
   HMainMenu := HMenu;
   FreeOldPosList;
  end;
end;

Function TMenu.Delete(ID : SmallWord;IncludeSub : Bool) : SmallInt;
 begin
  Delete := SmallInt(WinSendMsg(HMenu,mm_DeleteItem,mpFrom2Short(ID,SmallWord(IncludeSub)),0));
end;

Function TMenu.AtDelete(Index : SmallInt) : SmallInt;
 begin
  AtDelete := Delete(GetID(Index),false);
end;

Procedure TMenu.DeleteAll;
 var
  x : LongInt;
 begin
  for x := 0 to GetCount-1 do AtDelete(0);
end;

Function TMenu.Remove(ID : SmallWord;IncludeSub : Bool) : SmallInt;
 begin
  Remove := WinSendMsg(HMenu,mm_RemoveItem,mpFrom2Short(ID,SmallWord(IncludeSub)),0);
end;

Function TMenu.AtRemove(Index : SmallInt) : SmallInt;
 begin
  AtRemove := Remove(GetID(Index),false);
end;

Procedure TMenu.RemoveAll;
 var
  x : LongInt;
 begin
  for x := 0 to GetCount-1 do AtRemove(0);
end;

Function TMenu.Insert(Item : PMenuItem;aText : PChar) : SmallInt;
 begin
  Insert := WinSendMsg(HMenu,mm_InsertItem,LongInt(Item),LongInt(aText));
end;

Function TMenu.GetID(Index : SmallInt) : SmallWord;
 begin
  GetID := SmallWord(WinSendMsg(HMenu,mm_ItemIDFromPosition,Index,0));
end;

Function TMenu.GetPos(ID : SmallWord;IncludeSub : Bool) : SmallInt;
 begin
  GetPos := WinSendMsg(HMenu,mm_ItemPositionFromID,MPFrom2Short(ID,SmallWord(IncludeSub)),0);
end;

Function TMenu.GetMenu(ID : SmallWord;IncludeSub : Bool;Item : PMenuItem) : Bool;
 begin
  GetMenu := WinSendMsg(HMenu,mm_QueryItem,mpFrom2Short(ID,SmallWord(IncludeSub)),LongInt(Item)) = 1;
end;

Function TMenu.SetMenu(IncludeSub : Bool;Item : PMenuItem) : Bool;
 begin
  SetMenu := WinSendMsg(HMenu,mm_SetItem,mpFrom2Short(0,SmallWord(IncludeSub)),LongInt(Item)) = 1;
end;

Function TMenu.GetSubMenu(ID : SmallWord) : HWnd;
 var
  Item : MenuItem;
 begin
  if GetMenu(ID,True,@Item) then
  begin
   if Item.afStyle and mis_SubMenu = mis_SubMenu then GetSubMenu := Item.HWndSubMenu else GetSubMenu := 0;
  end else GetSubMenu := 0;
end;

Procedure TMenu.FreeOldPosList;
 begin
  if OldPosList <> nil then
  begin
   FreeMem(OldPosList,PLongArray(OldPosList)^[0]);
   OldPosList := nil;
  end;
end;

Procedure TMenu.AddToOldPosList(OldPos : HWnd);
 var
  P : Pointer;
  x : LongInt;
 begin
  if OldPos = 0 then Exit;
  if OldPosList = nil then
  begin
   GetMem(OldPosList,2*SizeOf(LongInt));
   PLongArray(OldPosList)^[0] := 2*SizeOf(LongInt);
   PLongArray(OldPosList)^[1] := OldPos;
  end else
  begin
   x := PLongArray(OldPosList)^[0];
   GetMem(P,x+SizeOf(LongInt));
   Move(OldPosList^,P^,x);
   FreeMem(OldPosList,x);
   OldPosList := P;
   PLongArray(OldPosList)^[0] := x+SizeOf(LongInt);
   PLongArray(OldPosList)^[x div SizeOf(LongInt)] := OldPos;
  end;
end;

Function TMenu.GetLastPos : HWnd;
 var
  P : Pointer;
  x : LongInt;
 begin
  if OldPosList = nil then GetLastPos := 0 else
  begin
   x := PLongArray(OldPosList)^[0];
   GetLastPos := PLongArray(OldPosList)^[(x div SizeOf(LongInt))-1];
   if x = 2*SizeOf(LongInt) then
   begin
    FreeMem(OldPosList,x);
    OldPosList := nil;
   end else
   begin
    GetMem(P,x-SizeOf(LongInt));
    Move(OldPosList^,P^,x-SizeOf(LongInt));
    FreeMem(OldPosList,x);
    OldPosList := P;
    PLongArray(OldPosList)^[0] := x-SizeOf(LongInt);
   end;
  end;
end;

Function TMenu.GoToSubMenu(ID : SmallWord) : Bool;
 var
  SubMenu : HWnd;
 begin
  SubMenu := GetSubMenu(ID);
  if SubMenu <> 0 then
  begin
   GoToSubMenu := True;
   AddToOldPosList(HMenu);
   HMenu := SubMenu;
  end else GotoSubMenu := false;
end;

Function TMenu.GoAtSubMenu(Index : SmallInt) : Bool;
 begin
  GoAtSubMenu := GoToSubMenu(GetID(Index));
end;

Function TMenu.GoBack : HWnd;
 var
  x : HWnd;
 begin
  GoBack := HMenu;
  x := GetLastPos;
  if x <> 0 then HMenu := x;
end;

Function TMenu.GoToRoot : HWnd;
 begin
  GoToRoot := HMenu;
  HMenu := HMainMenu;
end;

Function TMenu.SetMenuHandle(Menu : HWnd) : HWnd;
 begin
  SetMenuHandle := HMenu;
  HMenu := Menu;
end;

Function TMenu.AddText(ID : SmallWord;aText : PChar) : SmallInt;
 begin
  AddText := InsertText(ID,mit_End,aText);
end;

Function TMenu.InsertText(ID : SmallWord;Index : SmallInt;aText : PChar) : SmallInt;
 var
  Item : MenuItem;
 begin
  FillChar(Item,SizeOf(Item),0);
  Item.iPosition := Index;
  Item.ID := ID;
  InsertText := Insert(@Item,aText);
end;

Function TMenu.AddSeparator(ID : SmallWord) : SmallInt;
 begin
  AddSeparator := InsertSeparator(ID,mit_End);
end;

Function TMenu.InsertSeparator(ID : SmallWord;Index : SmallInt) : SmallInt;
 var
  Item : MenuItem;
 begin
  FillChar(Item,SizeOf(Item),0);
  Item.iPosition := Index;
  Item.afStyle := mis_Separator;
  Item.ID := ID;
  InsertSeparator := Insert(@Item,nil);
end;

Function TMenu.GetCount : SmallInt;
 begin
  GetCount := WinSendMsg(HMenu,mm_QueryItemCount,0,0);
end;

Function TMenu.GetAttribute(ID : SmallWord;IncludeSub : Bool;aMask : SmallWord) : SmallWord;
 begin
  GetAttribute := WinSendMsg(HMenu,mm_QueryItemAttr,mpFrom2Short(ID,SmallWord(IncludeSub)),aMask);
end;

Function TMenu.SetAttribute(ID : SmallWord;IncludeSub : Bool;aMask,aData : SmallWord) : Bool;
 begin
  SetAttribute := WinSendMsg(HMenu,mm_SetItemAttr,mpFrom2Short(ID,SmallWord(IncludeSub)),mpFrom2Short(aMask,aData)) = 1;
end;

Function TMenu.Check(ID : SmallWord) : Bool;
 begin
  Check := SetAttribute(ID,True,mia_Checked,mia_Checked);
end;

Function TMenu.UnCheck(ID : SmallWord) : Bool;
 begin
  UnCheck := SetAttribute(ID,True,mia_Checked,0);
end;

Function TMenu.Enable(ID : SmallWord) : Bool;
 begin
  Enable := SetAttribute(ID,True,mia_Disabled,0);
end;

Function TMenu.Disable(ID : SmallWord) : Bool;
 begin
  Disable := SetAttribute(ID,True,mia_Disabled,mia_Disabled);
end;

Function TMenu.StartMenuMode(ShowSubMenu,ResumeMenu : Bool) : Bool;
 begin
  StartMenuMode := WinSendMsg(HMenu,mm_StartMenuMode,mpFrom2Short(SmallWord(ShowSubMenu),SmallWord(ResumeMenu)),0) = 1;
end;

Function TMenu.EndMenuMode(Dismiss : Bool) : LongInt;
 begin
  EndMenuMode := WinSendMsg(HMenu,mm_EndMenuMode,LongInt(Dismiss),0);
end;

Function TMenu.IsIDValid(ID : SmallWord;IncludeSub : Bool) : Bool;
 begin
  IsIDValid := WinSendMsg(HMenu,mm_IsItemValid,MPFrom2Short(ID,SmallWord(IncludeSub)),0) = 1;
end;

Function TMenu.GetDefaultID : LongInt;
 begin
  GetDefaultID := WinSendMsg(HMenu,mm_QueryDefaultItemID,0,0);
end;

Function TMenu.SetDefaultID(ID : LongInt) : Bool;
 begin
  SetDefaultID := WinSendMsg(HMenu,mm_SetDefaultItemID,ID,0) = 1;
end;

Function TMenu.GetText(ID : SmallWord;MaxCount : SmallInt;Buffer : PChar) : SmallInt;
 begin
  GetText := WinSendMsg(HMenu,mm_QueryItemText,mpFrom2Short(ID,MaxCount),LongInt(Buffer));
end;

Function TMenu.SetText(ID : SmallWord;Buffer : PChar) : Bool;
 begin
  SetText := WinSendMsg(HMenu,mm_SetItemText,ID,LongInt(Buffer)) = 1;
end;

Function TMenu.GetTextLength(ID : SmallWord) : SmallInt;
 begin
  GetTextLength := WinSendMsg(HMenu,mm_QueryItemTextLength,ID,0);
end;

Function TMenu.GetSelID(IncludeSub : Bool) : SmallInt;
 begin
  GetSelID := WinSendMsg(HMenu,mm_QuerySelItemID,mpFrom2Short(0,SmallWord(IncludeSub)),0);
end;

Function TMenu.Select(ID : SmallWord;IncludeSub,Dismiss : Bool) : Bool;
 begin
  Select := WinSendMsg(HMenu,mm_SelectItem,mpFrom2Short(ID,SmallWord(IncludeSub)),mpFrom2Short(0,SmallWord(Dismiss))) = 1;
end;

Function TMenu.SetHandle(ID : SmallWord;Handle : LongInt) : Bool;
 begin
  SetHandle := WinSendMsg(HMenu,mm_SetItemHandle,ID,Handle) = 1;
end;

Function TMenu.GetRect(ID : SmallWord;IncludeSub : Bool;Rect : PRectl) : Bool;
 begin
  GetRect := WinSendMsg(HMenu,mm_QueryItemRect,mpFrom2Short(ID,SmallWord(IncludeSub)),LongInt(Rect)) = 1;
end;

Function TMenu.SetConditional(ID,DefaultID : SmallWord) : Bool;
 var
  Item : MenuItem;
 begin
  if GetMenu(ID,True,@Item) then
  begin
   SetConditional := True;
   WinSetWindowULong(Item.hwndSubMenu,qwl_Style,WinQueryWindowULong(Item.hwndSubMenu,qwl_Style) or ms_ConditionalCascade);
   if DefaultID <> 0 then WinSendMsg(Item.hwndSubMenu,mm_SetDefaultItemID,DefaultID,0);
  end else SetConditional := false;
end;

Function TMenu.SetConditionalAt(Pos,DefaultID : SmallWord) : Bool;
 begin
  SetConditionalAt := SetConditional(GetID(Pos),DefaultID);
end;

Function TMenu.CreatePopup(Item,Flags : LongInt) : Bool;
 begin
  CreatePopup := CreatePopupMenu2(Window,HMenu,Item,Flags);
end;

Function TMenu.DestroyMenu : Bool;
 begin
  if HMenu <> 0 then
  begin
   DestroyMenu := WinDestroyWindow(HMainMenu);
   HMenu := 0;
   HMainMenu := 0;
  end;
end;

Function TMenu.GetHeight : LongInt;
 var
  Swap : Swp;
 begin
  if WinQueryWindowPos(HMenu,Swap) then GetHeight := Swap.cY else GetHeight := 0;
end;

Function TMenu.GetWidth : LongInt;
 var
  Swap : Swp;
 begin
  if WinQueryWindowPos(HMenu,Swap) then GetWidth := Swap.cX else GetWidth := 0;
end;

Function TMenu.GetX : LongInt;
 var
  Swap : Swp;
 begin
  if WinQueryWindowPos(HMenu,Swap) then GetX := Swap.X else GetX := 0;
end;

Function TMenu.GetY : LongInt;
 var
  Swap : Swp;
 begin
  if WinQueryWindowPos(HMenu,Swap) then GetY := Swap.Y else GetY := 0;
end;

{ TPopupMenu }

Constructor TPopupMenu.Init(TheWindow : PWindowsObject;anID,aStyle : LongInt);
 var
  Owner : HWnd;
 begin
  Window := PFrameWindow(TheWindow);
  if Window = nil then Owner := HWnd_Desktop else Owner := Window^.HWindow;
  HMenu := WinCreateWindow(HWnd_Object,wc_Menu,nil,aStyle,0,0,0,0,Owner,HWnd_Top,anID,nil,nil);
  HMainMenu := HMenu;
end;

Destructor TPopupMenu.Done;
 begin
  if HMainMenu <> 0 then WinDestroyWindow(HMainMenu);
  inherited Done;
end;

{ TTitleBar }

Constructor TTitleBar.Init(TheWindow : PFrameWindow);
 begin
  inherited Init(TheWindow);
  HTitleBar := 0;
end;

Constructor TTitleBar.Load(var S : TStream);
 begin
  inherited Load(S);
  HTitleBar := 0;
end;

Procedure TTitleBar.InitTitleBar;
 begin
  if Window <> nil then HTitleBar := GetTitleBar(Window^.HWindow);
end;

Function TTitleBar.GetHilite : Bool;
 begin
  GetHilite := WinSendMsg(HTitleBar,tbm_QueryHilite,0,0) = 1;
end;

Function TTitleBar.SetHilite(SwitchOn : Bool) : Bool;
 begin
  SetHilite := WinSendMsg(HTitleBar,tbm_SetHilite,SmallWord(SwitchOn),0) = 1;
end;

{ TControl }

Constructor TControl.Init(aParent : PWindowsObject;anID : LongInt;aTitle : PChar;X,Y,W,H : LongInt);
 begin
  inherited Init(aParent,aTitle);
  OldWndProc := nil;
  Attr.ID := anID;
  Attr.X := X;
  Attr.Y := Y;
  Attr.W := W;
  Attr.H := H;
  Attr.Style := ws_Visible or ws_SyncPaint;
  EnableSubclass;
end;

Constructor TControl.InitResource(aParent : PWindowsObject;ResourceID : LongInt);
 begin
  inherited InitResource(aParent,ResourceID);
  EnableTransfer;
end;

Function TControl.Register : Bool;
 begin
  Register := True;
end;

Function TControl.GetClassName : PChar;
 begin
  Abstract;
end;

Procedure TControl.SetupWindow;
 begin
  TWindowsObject.SetupWindow;
  UpdateWindowRect;
end;

Procedure TControl.WMPaint(var Msg : TMessage);
 begin
  DefWndProc(Msg);
end;

{ TButton }

Constructor TButton.Init(aParent : PWindowsObject;anID : LongInt;aTitle : PChar;X,Y,W,H : LongInt;IsDefault : Bool);
 begin
  TControl.Init(aParent,anID,aTitle,X,Y,W,H);
  if IsDefault then Attr.Style := Attr.Style or bs_Default or ws_TabStop
  else Attr.Style := Attr.Style or bs_PushButton or ws_TabStop;
end;

Constructor TButton.InitResource(aParent : PWindowsObject;ResourceID : LongInt);
 begin
  inherited InitResource(aParent,ResourceID);
  DisableTransfer;
end;

Function TButton.GetClassName : PChar;
 begin
  GetClassName := wc_Button;
end;

Function TButton.SetDefault(SwitchOn : Bool) : Bool;
 begin
  SetDefault := WinSendMsg(HWindow,bm_SetDefault,LongInt(SwitchOn),0) = 1;
end;

Function TButton.GetHilite : Bool;
 begin
  GetHilite := WinSendMsg(HWindow,bm_QueryHilite,0,0) = 1;
end;

Function TButton.SetHilite(SwitchOn : Bool) : Bool;
 begin
  SetHilite := WinSendMsg(HWindow,bm_SetHilite,LongInt(SwitchOn),0) = 1;
end;

Procedure TButton.Click(Up : Bool);
 begin
  WinSendMsg(HWindow,bm_Click,LongInt(Up),0);
end;

{ TIconButton }

Constructor TIconButton.Init(aParent : PWindowsObject;anID : LongInt;aTitle : PChar;X,Y,W,H : LongInt);
 begin
  TControl.Init(aParent,anID,aTitle,X,Y,W,H);
  Attr.Style := Attr.Style or bs_PushButton or bs_Icon or ws_TabStop;
end;

{ TBitmapButton }

Constructor TBitmapButton.Init(aParent : PWindowsObject;anID : LongInt;aTitle : PChar;X,Y,W,H : LongInt;aFlat : Bool);
 begin
  TControl.Init(aParent,anID,aTitle,X,Y,W,H);
  Flat := aFlat;
  if Flat then Attr.Style := Attr.Style or bs_NoPointerFocus or bs_Bitmap or bs_UserButton or ws_TabStop
  else Attr.Style := Attr.Style or bs_PushButton or bs_Bitmap or ws_TabStop;
  Bmp := 0;
  MouseIn := false;
  NoFocus := false;
  Highlighted := false;
  Bmp2ID := 0;
  Bmp2 := 0;
  BitmapVisible := 0;
end;

Constructor TBitmapButton.InitResource(aParent : PWindowsObject;ResourceID : LongInt;aFlat : Bool);
 begin
  inherited InitResource(aParent,ResourceID);
  Flat := aFlat;
  Bmp := 0;
  MouseIn := false;
  NoFocus := false;
  Highlighted := false;
  Bmp2ID := 0;
  Bmp2 := 0;
  BitmapVisible := 0;
end;

Destructor TBitmapButton.Done;
 begin
  if Bmp <> 0 then GpiDeleteBitmap(Bmp);
  if Bmp2 <> 0 then GpiDeleteBitmap(Bmp2);
  inherited Done;
end;

Constructor TBitmapButton.Load(var S : TStream);
 var
  PS : HPS;
 begin
  inherited Load(S);
  S.Read(Flat,SizeOf(Flat));
  Bmp := 0;
  MouseIn := false;
  S.Read(Highlighted,SizeOf(Highlighted));
  S.Read(Bmp2ID,SizeOf(Bmp2ID));
  if Bmp2ID <> 0 then
  begin
   PS := WinGetPS(HWnd_Desktop);
   Bmp2 := GpiLoadBitmap(PS,Application^.Module,Bmp2ID,0,0);
   WinReleasePS(PS);
  end;
  BitmapVisible := 0;
end;

Procedure TBitmapButton.Store(var S : TStream);
 begin
  inherited Store(S);
  S.Write(Flat,SizeOf(Flat));
  S.Write(Highlighted,SizeOf(Highlighted));
  S.Write(Bmp2ID,SizeOf(Bmp2ID));
end;

Procedure TBitmapButton.EnableFlat;
 var
  x : LongInt;
 begin
  if not Flat then
  begin
   Flat := True;
   x := WinQueryWindowULong(HWindow,qwl_Style);
   NoFocus := x and bs_NoPointerFocus = bs_NoPointerFocus;
   x := (x and not bs_Default) or bs_UserButton;
   WinSetWindowULong(HWindow,qwl_Style,x);
   WinInvalidateRect(HWindow,nil,True);
  end;
end;

Procedure TBitmapButton.DisableFlat;
 var
  x : LongInt;
 begin
  if Flat then
  begin
   Flat := false;
   x := WinQueryWindowULong(HWindow,qwl_Style) or bs_PushButton or bs_Bitmap;
   x := x and (not bs_UserButton);
   if not NoFocus then x := x and not bs_NoPointerFocus;
   WinSetWindowULong(HWindow,qwl_Style,x);
   WinInvalidateRect(HWindow,nil,True);
  end;
end;

Function TBitmapButton.GetFlat : Bool;
 begin
  GetFlat := Flat;
end;

Function TBitmapButton.SetFlat(aFlat : Bool) : Bool;
 begin
  SetFlat := Flat;
  if Flat <> aFlat then if aFlat then EnableFlat else DisableFlat;
end;

Procedure TBitmapButton.EnableHighlight;
 begin
  if not Highlighted then
  begin
   Highlighted := True;
   if (HWindow <> 0) and Flat and WinIsWindowEnabled(HWindow) then DrawRect(True);
  end;
end;

Procedure TBitmapButton.DisableHighlight;
 begin
  if Highlighted then
  begin
   Highlighted := false;
   if (HWindow <> 0) and Flat and (not MouseIn) and WinIsWindowEnabled(HWindow) then DrawRect(false);
  end;
end;

Function TBitmapButton.GetHighlight : Bool;
 begin
  GetHighlight := Highlighted;
end;

Function TBitmapButton.SetHighlight(SwitchOn : Bool) : Bool;
 begin
  SetHighlight := Highlighted;
  if SwitchOn <> Highlighted then if Highlighted then DisableHighlight else EnableHighlight;
end;

Function TBitmapButton.GetBmp2ID : LongInt;
 begin
  GetBmp2ID := Bmp2ID;
end;

Function TBitmapButton.SetBmp2ID(anID : LongInt) : LongInt;
 var
  PS : HPS;
 begin
  SetBmp2ID := Bmp2ID;
  if Bmp2ID <> anID then
  begin
   if Bmp2 <> 0 then GpiDeleteBitmap(Bmp2);
   Bmp2ID := anID;
   if Bmp2ID <> 0 then
   begin
    if HWindow <> 0 then PS := WinGetPS(HWindow) else PS := WinGetPS(HWnd_Desktop);
    Bmp2 := GpiLoadBitmap(PS,Application^.Module,Bmp2ID,0,0);
    if MouseIn and (HWindow <> 0) then RepaintBitmap(PS,True);
    WinReleasePS(PS);
   end;
  end;
end;

Procedure TBitmapButton.RepaintBitmap(PS : HPS;UseBmp2 : Bool);
 var
  Header : BitmapInfoHeader;
  Point : PointL;
 begin
  if WinIsWindowEnabled(HWindow) then if UseBmp2 then
  begin
   if Bmp2 <> 0 then
   begin
    GpiQueryBitmapParameters(Bmp2,Header);
    Point.X := (Attr.W-Header.cx) div 2;
    Point.Y := (Attr.H-Header.cy) div 2;
    WinDrawBitmap(PS,Bmp2,nil,@Point,0,0,dbm_Normal);
    BitmapVisible := Bmp2;
   end;
  end else
  begin
   if Bmp <> 0 then
   begin
    GpiQueryBitmapParameters(Bmp,Header);
    Point.X := (Attr.W-Header.cx) div 2;
    Point.Y := (Attr.H-Header.cy) div 2;
    WinDrawBitmap(PS,Bmp,nil,@Point,0,0,dbm_Normal);
    BitmapVisible := Bmp;
   end;
  end;
end;

Procedure TBitmapButton.DrawRect2(PS : HPS;Enabled : Bool);
 var
  Point : PointL;
 begin
  if Enabled then
  begin
   GpiSetColor(PS,sysclr_ButtonLight);
   Point.X := 0;
   Point.Y := 0;
   GpiMove(PS,Point);
   Point.Y := Attr.H-1;
   GpiLine(PS,Point);
   Point.X := Attr.W-1;
   GpiLine(PS,Point);
   GpiSetColor(PS,sysclr_ButtonDark);
   Point.Y := 0;
   GpiLine(PS,Point);
   Point.X := 1;
   GpiLine(PS,Point);
  end else
  begin
   GpiSetColor(PS,sysclr_ButtonMiddle);
   Point.X := 0;
   Point.Y := 0;
   GpiMove(PS,Point);
   Point.Y := Attr.H-1;
   GpiLine(PS,Point);
   Point.X := Attr.W-1;
   GpiLine(PS,Point);
   Point.Y := 0;
   GpiLine(PS,Point);
   Point.X := 1;
   GpiLine(PS,Point);
  end;
end;

Procedure TBitmapButton.DrawRect(Enabled : Bool);
 var
  PS : HPS;
 begin
  PS := WinGetPS(HWindow);
  DrawRect2(PS,Enabled);
  WinReleasePS(PS);
end;

Procedure TBitmapButton.WMMouseEnter(var Msg : TMessage);
 var
  PS : HPS;
 begin
  MouseIn := True;
  if Flat and WinIsWindowEnabled(HWindow) then
  begin
   if (Bmp2 <> 0) and (BitmapVisible <> Bmp2) then
   begin
    PS := WinGetPS(HWindow);
    RepaintBitmap(PS,True);
    DrawRect2(PS,True);
    WinReleasePS(PS);
   end else if not Highlighted then DrawRect(True);
  end;
  inherited WMMouseEnter(Msg);
end;

Procedure TBitmapButton.WMMouseLeave(var Msg : TMessage);
 var
  PS : HPS;
 begin
  MouseIn := false;
  if Flat and WinIsWindowEnabled(HWindow) then
  begin
   if (Bmp <> 0) and (BitmapVisible <> Bmp) then
   begin
    PS := WinGetPS(HWindow);
    RepaintBitmap(PS,false);
    if not Highlighted then DrawRect2(PS,false) else DrawRect2(PS,True);
    WinReleasePS(PS);
   end else if not Highlighted then DrawRect(false);
  end;
  inherited WMMouseLeave(Msg);
end;

Procedure TBitmapButton.WMFocusChange(var Msg : TMessage);
 begin
  if Flat or NoFocus then DefSysWndProc(Msg) else DefWndProc(Msg);
end;

Procedure TBitmapButton.LoadBitmap(PS : HPS);
 var
  Char20 : array[0..20]of Char;
  x,Code : LongInt;
  P : PChar;
 begin
  if Attr.Title <> nil then
  begin
   P := Attr.Title;
   while (P[0] <> #0) and (P[0] <> '#') do Inc(P);
   if P[0] = '#' then
   begin
    x := 0;
    Inc(P);
    while P[0] in ['0'..'9'] do
    begin
     Char20[x] := P[0];
     Inc(P);
     Inc(x);
    end;
    if x > 0 then
    begin
     Char20[x] := #0;
     Val(Char20,x,Code);
     if Code = 0 then Bmp := GpiLoadBitmap(PS,Application^.Module,x,0,0);
    end;
   end;
  end;
end;

Procedure TBitmapButton.BNPaint(var Msg : TMessage);
 var
  User : PUserButton;
 Procedure GetBitmapSize(var W,H : LongInt);
  var
   Header : BitmapInfoHeader;
  begin
   GpiQueryBitmapParameters(Bmp,Header);
   W := Header.cx;
   H := Header.cy;
 end;
 Procedure GetBitmap2Size(var W,H : LongInt);
  var
   Header : BitmapInfoHeader;
  begin
   GpiQueryBitmapParameters(Bmp2,Header);
   W := Header.cx;
   H := Header.cy;
 end;
 var
  Rect : RectL;
 Procedure DrawNormal;
  var
   W,H : LongInt;
   Point : PointL;
  begin
   WinFillRect(User^.HPS,Rect,sysclr_ButtonMiddle);
   if Bmp <> 0 then
   begin
    if MouseIn and (Bmp2 <> 0) then
    begin
     GetBitmap2Size(W,H);
     Point.X := (Attr.W-W) div 2;
     Point.Y := (Attr.H-H) div 2;
     WinDrawBitmap(User^.HPS,Bmp2,nil,@Point,0,0,dbm_Normal);
     BitmapVisible := Bmp2;
    end else
    begin
     GetBitmapSize(W,H);
     Point.X := (Attr.W-W) div 2;
     Point.Y := (Attr.H-H) div 2;
     WinDrawBitmap(User^.HPS,Bmp,nil,@Point,0,0,dbm_Normal);
     BitmapVisible := Bmp;
    end;
   end else if Bmp2 <> 0 then
   begin
    GetBitmap2Size(W,H);
    Point.X := (Attr.W-W) div 2;
    Point.Y := (Attr.H-H) div 2;
    WinDrawBitmap(User^.HPS,Bmp2,nil,@Point,0,0,dbm_Normal);
    BitmapVisible := Bmp2;
   end;
 end;
 Procedure DrawPushed;
  var
   W,H : LongInt;
   Point : PointL;
  begin
   WinFillRect(User^.HPS,Rect,sysclr_ButtonMiddle);
   if Bmp <> 0 then
   begin
    if MouseIn and (Bmp2 <> 0) then
    begin
     GetBitmap2Size(W,H);
     Point.X := (Attr.W-W) div 2 +2;
     Point.Y := (Attr.H-H) div 2 -2;
     WinDrawBitmap(User^.HPS,Bmp2,nil,@Point,0,0,dbm_Normal);
     BitmapVisible := Bmp2;
    end else
    begin
     GetBitmapSize(W,H);
     Point.X := (Attr.W-W) div 2 +2;
     Point.Y := (Attr.H-H) div 2 -2;
     WinDrawBitmap(User^.HPS,Bmp,nil,@Point,0,0,dbm_Normal);
    end;
   end else if Bmp2 <> 0 then
   begin
    GetBitmap2Size(W,H);
    Point.X := (Attr.W-W) div 2 +2;
    Point.Y := (Attr.H-H) div 2 -2;
    WinDrawBitmap(User^.HPS,Bmp2,nil,@Point,0,0,dbm_Normal);
    BitmapVisible := Bmp2;
   end;
 end;
 Procedure DrawDisabled;
  var
   W,H : LongInt;
   Point : array[0..3]of PointL;
  begin
   WinFillRect(User^.HPS,Rect,sysclr_ButtonMiddle);
   if Bmp <> 0 then
   begin
    GetBitmapSize(W,H);
    Point[0].X := (Attr.W-W) div 2;
    Point[0].Y := (Attr.H-H) div 2;
    Point[1].X := Point[0].X+W;
    Point[1].Y := Point[0].Y+H;
    Point[2].X := 0;
    Point[2].Y := 0;
    Point[3].X := W;
    Point[3].Y := H;
    GpiSetBackColor(User^.HPS,sysclr_ButtonMiddle);
    GpiSetPattern(User^.HPS,patsym_Halftone);
    GpiWcBitBlt(User^.HPS,Bmp,4,Point[0],rop_SrcCopy or rop_PatInvert,bbo_Ignore);
    BitmapVisible := Bmp;
   end else if Bmp2 <> 0 then
   begin
    GetBitmap2Size(W,H);
    Point[0].X := (Attr.W-W) div 2;
    Point[0].Y := (Attr.H-H) div 2;
    Point[1].X := Point[0].X+W;
    Point[1].Y := Point[0].Y+H;
    Point[2].X := 0;
    Point[2].Y := 0;
    Point[3].X := W;
    Point[3].Y := H;
    GpiSetBackColor(User^.HPS,sysclr_ButtonMiddle);
    GpiSetPattern(User^.HPS,patsym_Halftone);
    GpiWcBitBlt(User^.HPS,Bmp2,4,Point[0],rop_SrcCopy or rop_PatInvert,bbo_Ignore);
    BitmapVisible := Bmp2;
   end;
 end;
 Procedure DoDrawRect;
  var
   Point : PointL;
  begin
   GpiSetColor(User^.HPS,sysclr_ButtonLight);
   Point.X := 0;
   Point.Y := 0;
   GpiMove(User^.HPS,Point);
   Point.Y := Attr.H-1;
   GpiLine(User^.HPS,Point);
   Point.X := Attr.W-1;
   GpiLine(User^.HPS,Point);
   GpiSetColor(User^.HPS,sysclr_ButtonDark);
   Point.Y := 0;
   GpiLine(User^.HPS,Point);
   Point.X := 1;
   GpiLine(User^.HPS,Point);
 end;
 begin
  User := PUserButton(Msg.Param2);
  if Bmp = 0 then LoadBitmap(User^.HPS);
  WinQueryWindowRect(HWindow,Rect);
  Case User^.fsState of
   bds_Hilited: DrawPushed;
   bds_Disabled: DrawDisabled;
   else DrawNormal;
  end;
  if (Highlighted or MouseIn) and (User^.fsState <> bds_Disabled) then DoDrawRect;
  Msg.Result := 0;
end;

{ TNotifyBitmapButton }

Constructor TNotifyBitmapButton.Init(aParent : PWindowsObject;anID : LongInt;aTitle : PChar;X,Y,W,H : LongInt;aFlat : Bool;aNotifyWindow : PWindowsObject);
 begin
  inherited Init(aParent,anID,aTitle,X,Y,W,H,aFlat);
  TimerInterval := 500;
  TimerRunning := false;
  NotifyWindow := aNotifyWindow;
  Btn1Down := false;
end;

Procedure TNotifyBitmapButton.StartPushTimer;
 begin
  StopPushTimer;
  WinStartTimer(HAnchor,HWindow,1,TimerInterval);
  TimerRunning := True;
end;

Procedure TNotifyBitmapButton.StopPushTimer;
 begin
  if TimerRunning then
  begin
   WinStopTimer(HAnchor,HWindow,1);
   TimerRunning := false;
  end;
end;

Procedure TNotifyBitmapButton.PushNotify;
 begin
  if NotifyWindow <> nil then WinSendMsg(NotifyWindow^.HWindow,wm_Control,mpFrom2Short(SmallWord(Attr.ID),nbn_Push),LongInt(@Self));
end;

Procedure TNotifyBitmapButton.ContextNotify;
 begin
  if NotifyWindow <> nil then WinSendMsg(NotifyWindow^.HWindow,wm_Control,mpFrom2Short(SmallWord(Attr.ID),nbn_Context),LongInt(@Self));
end;

Procedure TNotifyBitmapButton.WMButton1Down(var Msg : TMessage);
 begin
  if WinIsWindowEnabled(HWindow) then
  begin
   Btn1Down := True;
   StartPushTimer;
  end;
  inherited WMButton1Down(Msg);
end;

Procedure TNotifyBitmapButton.WMButton1Up(var Msg : TMessage);
 begin
  if WinIsWindowEnabled(HWindow) then
  begin
   Btn1Down := false;
   StopPushTimer;
  end;
  DefWndProc(Msg);
end;

Procedure TNotifyBitmapButton.WMMouseMove(var Msg : TMessage);
 var
  Point : PointL;
 begin
  if Btn1Down and TimerRunning then
  begin
   Point.X := SmallInt(Points(Msg.Param1).X);
   Point.Y := SmallInt(Points(Msg.Param1).Y);
   if (Point.X < 0) or (Point.Y < 0) or (Point.X >= Attr.W) or (Point.Y >= Attr.H) then StopPushTimer;
  end;
  DefWndProc(Msg);
end;

Procedure TNotifyBitmapButton.WMContextMenu(var Msg : TMessage);
 begin
  if WinIsWindowEnabled(HWindow) then ContextNotify;
  DefWndProc(Msg);
end;

Procedure TNotifyBitmapButton.WMTimer(var Msg : TMessage);
 var
  M : TMessage;
 begin
  M.Receiver := HWindow;
  M.Param1 := $FFFFFFFF;
  M.Param2 := mpFrom2Short(ht_Normal,kc_None);
  M.Message := wm_MouseMove;
  DefWndProc(M);
  M.Message := wm_Button1Up;
  WMButton1Up(M);
  PushNotify;
  StopPushTimer;
  Btn1Down := false;
end;

{ TTextButton }

Constructor TTextButton.Init(aParent : PWindowsObject;anID : LongInt;aTitle : PChar;X,Y,W,H : LongInt;aFlat : Bool);
 begin
  TControl.Init(aParent,anID,aTitle,X,Y,W,H);
  Flat := aFlat;
  if Flat then Attr.Style := Attr.Style or bs_NoPointerFocus or bs_UserButton or ws_TabStop else Attr.Style := Attr.Style or bs_PushButton or ws_TabStop;
  MouseIn := false;
  NoFocus := false;
  Highlighted := false;
end;

Constructor TTextButton.InitResource(aParent : PWindowsObject;ResourceID : LongInt;aFlat : Bool);
 begin
  inherited InitResource(aParent,ResourceID);
  Flat := aFlat;
  MouseIn := false;
  NoFocus := false;
  Highlighted := false;
end;

Constructor TTextButton.Load(var S : TStream);
 begin
  inherited Load(S);
  S.Read(Flat,SizeOf(Flat));
  MouseIn := false;
  S.Read(Highlighted,SizeOf(Highlighted));
end;

Procedure TTextButton.Store(var S : TStream);
 begin
  inherited Store(S);
  S.Write(Flat,SizeOf(Flat));
  S.Write(Highlighted,SizeOf(Highlighted));
end;

Procedure TTextButton.EnableFlat;
 var
  x : LongInt;
 begin
  if not Flat then
  begin
   Flat := True;
   x := WinQueryWindowULong(HWindow,qwl_Style);
   NoFocus := x and bs_NoPointerFocus = bs_NoPointerFocus;
   x := (x and not bs_Default) or bs_UserButton;
   WinSetWindowULong(HWindow,qwl_Style,x);
   WinInvalidateRect(HWindow,nil,True);
  end;
end;

Procedure TTextButton.DisableFlat;
 var
  x : LongInt;
 begin
  if Flat then
  begin
   Flat := false;
   x := WinQueryWindowULong(HWindow,qwl_Style) or bs_PushButton or bs_Bitmap;
   x := x and (not bs_UserButton);
   if not NoFocus then x := x and not bs_NoPointerFocus;
   WinSetWindowULong(HWindow,qwl_Style,x);
   WinInvalidateRect(HWindow,nil,True);
  end;
end;

Function TTextButton.GetFlat : Bool;
 begin
  GetFlat := Flat;
end;

Function TTextButton.SetFlat(aFlat : Bool) : Bool;
 begin
  SetFlat := Flat;
  if Flat <> aFlat then if aFlat then EnableFlat else DisableFlat;
end;

Procedure TTextButton.EnableHighlight;
 begin
  if not Highlighted then
  begin
   Highlighted := True;
   if (HWindow <> 0) and Flat and WinIsWindowEnabled(HWindow) then DrawRect(True);
  end;
end;

Procedure TTextButton.DisableHighlight;
 begin
  if Highlighted then
  begin
   Highlighted := false;
   if (HWindow <> 0) and Flat and (not MouseIn) and WinIsWindowEnabled(HWindow) then DrawRect(false);
  end;
end;

Function TTextButton.GetHighlight : Bool;
 begin
  GetHighlight := Highlighted;
end;

Function TTextButton.SetHighlight(SwitchOn : Bool) : Bool;
 begin
  SetHighlight := Highlighted;
  if SwitchOn <> Highlighted then if Highlighted then DisableHighlight else EnableHighlight;
end;

Procedure TTextButton.RepaintText(PS : HPS);
 var
  Rect : RectL;
  W,H : LongInt;
 begin
  if WinIsWindowEnabled(HWindow) then
  begin
   if Attr.Title <> nil then
   begin
    GetTextWH(PS,Attr.Title,StrLen(Attr.Title),W,H);
    W := (Attr.W-W) div 2;
    H := (Attr.H-H) div 2;
    with Rect do
    begin
     xLeft := W;
     xRight := Attr.W-W;
     yBottom := H;
     yTop := Attr.H-H;
    end;
    GpiSetColor(PS,clr_Black);
    WinDrawText(PS,StrLen(Attr.Title),Attr.Title,Rect,0,0,dt_Left or dt_Bottom or dt_Mnemonic or dt_TextAttrs);
   end;
  end;
end;

Procedure TTextButton.DrawRect2(PS : HPS;Enabled : Bool);
 var
  Point : PointL;
 begin
  if Enabled then
  begin
   GpiSetColor(PS,sysclr_ButtonLight);
   Point.X := 0;
   Point.Y := 0;
   GpiMove(PS,Point);
   Point.Y := Attr.H-1;
   GpiLine(PS,Point);
   Point.X := Attr.W-1;
   GpiLine(PS,Point);
   GpiSetColor(PS,sysclr_ButtonDark);
   Point.Y := 0;
   GpiLine(PS,Point);
   Point.X := 1;
   GpiLine(PS,Point);
  end else
  begin
   GpiSetColor(PS,sysclr_ButtonMiddle);
   Point.X := 0;
   Point.Y := 0;
   GpiMove(PS,Point);
   Point.Y := Attr.H-1;
   GpiLine(PS,Point);
   Point.X := Attr.W-1;
   GpiLine(PS,Point);
   Point.Y := 0;
   GpiLine(PS,Point);
   Point.X := 1;
   GpiLine(PS,Point);
  end;
end;

Procedure TTextButton.DrawRect(Enabled : Bool);
 var
  PS : HPS;
 begin
  PS := WinGetPS(HWindow);
  DrawRect2(PS,Enabled);
  WinReleasePS(PS);
end;

Procedure TTextButton.WMMouseEnter(var Msg : TMessage);
 var
  PS : HPS;
 begin
  MouseIn := True;
  if Flat and WinIsWindowEnabled(HWindow) then
  begin
   if not Highlighted then DrawRect(True);
  end;
  inherited WMMouseEnter(Msg);
end;

Procedure TTextButton.WMMouseLeave(var Msg : TMessage);
 var
  PS : HPS;
 begin
  MouseIn := false;
  if Flat and WinIsWindowEnabled(HWindow) then
  begin
   if not Highlighted then DrawRect(false);
  end;
  inherited WMMouseLeave(Msg);
end;

Procedure TTextButton.WMFocusChange(var Msg : TMessage);
 begin
  if Flat or NoFocus then DefSysWndProc(Msg) else DefWndProc(Msg);
end;

Procedure TTextButton.BNPaint(var Msg : TMessage);
 var
  User : PUserButton;
 Procedure DrawNormal;
  var
   W,H : LongInt;
   Rect : RectL;
  begin
   WinQueryWindowRect(HWindow,Rect);
   WinFillRect(User^.HPS,Rect,sysclr_ButtonMiddle);
   if Attr.Title <> nil then
   begin
    GetTextWH(User^.HPS,Attr.Title,StrLen(Attr.Title),W,H);
    W := (Attr.W-W) div 2;
    H := (Attr.H-H) div 2;
    with Rect do
    begin
     xLeft := W;
     xRight := Attr.W-W;
     yBottom := H;
     yTop := Attr.H-H;
    end;
    GpiSetColor(User^.HPS,clr_Black);
    WinDrawText(User^.HPS,StrLen(Attr.Title),Attr.Title,Rect,0,0,dt_Left or dt_Bottom or dt_Mnemonic or dt_TextAttrs);
   end;
 end;
 Procedure DrawPushed;
  var
   W,H : LongInt;
   Rect : RectL;
  begin
   WinQueryWindowRect(HWindow,Rect);
   WinFillRect(User^.HPS,Rect,sysclr_ButtonMiddle);
   if Attr.Title <> nil then
   begin
    GetTextWH(User^.HPS,Attr.Title,StrLen(Attr.Title),W,H);
    W := (Attr.W-W) div 2;
    H := (Attr.H-H) div 2;
    with Rect do
    begin
     xLeft := W+2;
     xRight := Attr.W-W+2;
     yBottom := H-2;
     yTop := Attr.H-H-2;
    end;
    GpiSetColor(User^.HPS,clr_Black);
    WinDrawText(User^.HPS,StrLen(Attr.Title),Attr.Title,Rect,0,0,dt_Left or dt_Bottom or dt_Mnemonic or dt_TextAttrs);
   end;
 end;
 Procedure DrawDisabled;
  var
   W,H : LongInt;
   Rect : RectL;
  begin
   WinQueryWindowRect(HWindow,Rect);
   WinFillRect(User^.HPS,Rect,sysclr_ButtonMiddle);
   if Attr.Title <> nil then
   begin
    GetTextWH(User^.HPS,Attr.Title,StrLen(Attr.Title),W,H);
    W := (Attr.W-W) div 2;
    H := (Attr.H-H) div 2;
    with Rect do
    begin
     xLeft := W;
     xRight := Attr.W-W;
     yBottom := H;
     yTop := Attr.H-H;
    end;
    GpiSetColor(User^.HPS,clr_DarkGray);
    WinDrawText(User^.HPS,StrLen(Attr.Title),Attr.Title,Rect,0,0,dt_Left or dt_Bottom or dt_Mnemonic or dt_TextAttrs);
   end;
 end;
 Procedure DoDrawRect;
  var
   Point : PointL;
  begin
   GpiSetColor(User^.HPS,sysclr_ButtonLight);
   Point.X := 0;
   Point.Y := 0;
   GpiMove(User^.HPS,Point);
   Point.Y := Attr.H-1;
   GpiLine(User^.HPS,Point);
   Point.X := Attr.W-1;
   GpiLine(User^.HPS,Point);
   GpiSetColor(User^.HPS,sysclr_ButtonDark);
   Point.Y := 0;
   GpiLine(User^.HPS,Point);
   Point.X := 1;
   GpiLine(User^.HPS,Point);
 end;
 begin
  User := PUserButton(Msg.Param2);
  Case User^.fsState of
   bds_Hilited: DrawPushed;
   bds_Disabled: DrawDisabled;
   else DrawNormal;
  end;
  if (Highlighted or MouseIn) and (USer^.fsState <> bds_Disabled) then DoDrawRect;
  Msg.Result := 0;
end;

{ THelpButton }

Constructor THelpButton.Init(aParent : PWindowsObject;anID : LongInt;aTitle : PChar;X,Y,W,H : LongInt);
 begin
  TControl.Init(aParent,anID,aTitle,X,Y,W,H);
  Attr.Style := Attr.Style or bs_Help or bs_NoPointerFocus or ws_TabStop;
end;

{ TBmpButton }

Constructor TBmpButton.Init(aParent : PWindowsObject;anID : LongInt;X,Y : LongInt);
 begin
  TControl.Init(aParent,anID,nil,X,Y,63,39);
  Attr.Style := Attr.Style or bs_UserButton or ws_TabStop;
  if not LoadBitmaps then
  begin
   Done;
   fail;
  end;
end;

Destructor TBmpButton.Done;
 begin
  GpiDeleteBitmap(BmpFocus);
  GpiDeleteBitmap(BmpDown);
  GpiDeleteBitmap(BmpNoFocus);
  inherited Done;
end;

Constructor TBmpButton.Load(var S : TStream);
 begin
  inherited Load(S);
  LoadBitmaps;
end;

Function TBmpButton.LoadBitmaps : Bool;
 var
  PS : HPS;
 begin
  PS := WinGetPS(HWnd_Desktop);
  BmpFocus := GpiLoadBitmap(PS,Attr.Module,Attr.ID+1000,0,0);
  BmpDown := GpiLoadBitmap(PS,Attr.Module,Attr.ID+3000,0,0);
  BmpNoFocus := GpiLoadBitmap(PS,Attr.Module,Attr.ID+5000,0,0);
  WinReleasePS(PS);
  LoadBitmaps := (BmpFocus <> 0) and (BmpDown <> 0) and (BmpNoFocus <> 0);
end;

Procedure TBmpButton.BNPaint(var Msg : TMessage);
 var
  User : PUserButton;
  Point : PointL;
 begin
  User := PUserButton(Msg.Param2);
  Point.X := 0;
  Point.Y := 0;
  Case User^.fsState and $FFFF of
{} {which constants???}
{   $00: WinDrawBitmap(User^.HPS,BmpFocus,nil,@Point,0,0,dbm_Normal);
   $500: WinDrawBitmap(User^.HPS,BmpDown,nil,@Point,0,0,dbm_Normal);
   $400: WinDrawBitmap(User^.HPS,BmpNoFocus,nil,@Point,0,0,dbm_Normal);
   bds_Hilited: WinDrawBitmap(User^.HPS,BmpDown,nil,@Point,0,0,dbm_Normal);}
   bds_Default: WinDrawBitmap(User^.HPS,BmpNoFocus,nil,@Point,0,0,dbm_Normal);
   bds_Hilited: WinDrawBitmap(User^.HPS,BmpDown,nil,@Point,0,0,dbm_Normal);
   else WinDrawBitmap(User^.HPS,BmpFocus,nil,@Point,0,0,dbm_Normal);
  end;
end;

{ TStatic }

Constructor TStatic.Init(aParent : PWindowsObject;anID : LongInt;aTitle : PChar;X,Y,W,H : LongInt;aTextLen : LongInt);
 begin
  inherited Init(aParent,anID,aTitle,X,Y,W,H);
  TextLen := aTextLen;
  Attr.Style := Attr.Style or ss_Text or dt_Left or dt_Bottom;
end;

Constructor TStatic.InitResource(aParent : PWindowsObject;ResourceID : LongInt;aTextLen : LongInt);
 begin
  inherited InitResource(aParent,ResourceID);
  TextLen := aTextLen;
end;

Constructor TStatic.Load(var S : TStream);
 begin
  inherited Load(S);
  S.Read(TextLen,SizeOf(TextLen));
end;

Procedure TStatic.Store(var S : TStream);
 begin
  inherited Store(S);
  S.Write(TextLen,SizeOf(TextLen));
end;

Function TStatic.GetClassName : PChar;
 begin
  GetClassName := wc_Static;
end;

Function TStatic.GetText(aTextString : PChar;MaxChars : LongInt) : LongInt;
 begin
  GetText := WinQueryWindowText(HWindow,MaxChars,aTextString);
end;

Function TStatic.SetText(aTextString : PChar) : Bool;
 begin
  SetText := WinSetWindowText(HWindow,aTextString);
end;

Function TStatic.GetTextLen : LongInt;
 begin
  GetTextLen := WinQueryWindowTextLength(HWindow);
end;

Function TStatic.Clear : Bool;
 begin
  Clear := SetText('');
end;

Function TStatic.GetHandle : HBitmap;
 begin
  GetHandle := WinSendMsg(HWindow,sm_QueryHandle,0,0);
end;

Function TStatic.SetHandle(aHandle : HBitmap) : HBitmap;
 begin
  SetHandle := WinSendMsg(HWindow,sm_SetHandle,aHandle,0);
end;

Function TStatic.Transfer(DataPtr : Pointer;TransferFlag : LongInt) : LongInt;
 begin
  if TransferFlag = tf_GetData then GetText(DataPtr,TextLen)
  else if TransferFlag = tf_SetData then SetText(DataPtr);
  Transfer := TextLen;
end;

{ TGroupBox }

Constructor TGroupBox.Init(aParent : PWindowsObject;anID : LongInt;aTitle : PChar;X,Y,W,H : LongInt);
 begin
  inherited Init(aParent,anID,aTitle,X,Y,W,H);
  NotifyParent := True;
  Attr.Style := Attr.Style or ss_GroupBox;
end;

Constructor TGroupBox.InitResource(aParent : PWindowsObject;ResourceID : LongInt);
 begin
  inherited InitResource(aParent,ResourceID);
  NotifyParent := True;
  DisableTransfer;
end;

Constructor TGroupBox.Load(var S : TStream);
 begin
  inherited Load(S);
  S.Read(NotifyParent,SizeOf(NotifyParent));
end;

Procedure TGroupBox.Store(var S : TStream);
 begin
  inherited Store(S);
  S.Write(NotifyParent,SizeOf(NotifyParent));
end;

Function TGroupBox.GetClassName : PChar;
 begin
  GetClassName := wc_Static;
end;

Procedure TGroupBox.SelectionChanged(ControlID : SmallWord);
 begin
  if NotifyParent then WinSendMsg(GetHParent,wm_Control,mpFrom2Short(Attr.ID,ControlID),HWindow);
end;

{ TCheckBox }

Constructor TCheckBox.Init(aParent : PWindowsObject;anID : LongInt;aTitle : PChar;X,Y,W,H : LongInt;aGroup : PGroupBox);
 begin
  TControl.Init(aParent,anID,aTitle,X,Y,W,H);
  Group := aGroup;
  Attr.Style := Attr.Style or bs_AutoCheckBox or ws_TabStop;
end;

Constructor TCheckBox.InitResource(aParent : PWindowsObject;ResourceID : LongInt);
 begin
  inherited InitResource(aParent,ResourceID);
  EnableTransfer;
  Group := nil;
end;

Constructor TCheckBox.Load(var S : TStream);
 begin
  inherited Load(S);
  GetSiblingPtr(S,Group);
end;

Procedure TCheckBox.Store(var S : TStream);
 begin
  inherited Store(S);
  PutSiblingPtr(S,Group);
end;

Function TCheckBox.Check : SmallWord;
 begin
  Check := SetCheck(bf_Checked);
end;

Function TCheckBox.Uncheck : SmallWord;
 begin
  Uncheck := SetCheck(bf_UnChecked);
end;

Function TCheckBox.Toggle : SmallWord;
 begin
  Toggle := SetCheck(LongInt(GetCheck = bf_UnChecked));
end;

Function TCheckBox.GetCheck : SmallWord;
 begin
  GetCheck := WinSendMsg(HWindow,bm_QueryCheck,0,0);
end;

Function TCheckBox.SetCheck(CheckFlag : SmallWord) : SmallWord;
 begin
  SetCheck := WinSendMsg(HWindow,bm_SetCheck,CheckFlag,0);
  if Group <> nil then  Group^.SelectionChanged(Attr.ID);
end;

Function TCheckBox.GetCheckIndex : SmallInt;
 begin
  GetCheckIndex := WinSendMsg(HWindow,bm_QueryCheckIndex,0,0);
end;

Function TCheckBox.Transfer(DataPtr : Pointer;TransferFlag : LongInt) : LongInt;
 var
  CheckFlag : SmallWord;
 begin
  if TransferFlag = tf_GetData then
  begin
   CheckFlag := GetCheck;
   Move(CheckFlag,DataPtr^,SizeOf(CheckFlag));
  end else if TransferFlag = tf_SetData then SetCheck(SmallWord(DataPtr^));
  Transfer := SizeOf(CheckFlag);
end;

Procedure TCheckBox.BNClicked(var Msg : TMessage);
 begin
  DefWndProc(Msg);
  if Group <> nil then Group^.SelectionChanged(Attr.ID);
  DefNotificationProc(Msg);
end;

{ TRadioButton }

Constructor TRadioButton.Init(aParent : PWindowsObject;anID : LongInt;aTitle : PChar;X,Y,W,H : LongInt;aGroup : PGroupBox);
 begin
  TControl.Init(aParent,anID,aTitle,X,Y,W,H);
  Group := aGroup;
  Attr.Style := Attr.Style or bs_AutoRadioButton or ws_TabStop;
end;

{ T3State }

Constructor T3State.Init(aParent : PWindowsObject;anID : LongInt;aTitle : PChar;X,Y,W,H : LongInt;aGroup : PGroupBox);
 begin
  TControl.Init(aParent,anID,aTitle,X,Y,W,H);
  Group := aGroup;
  Attr.Style := Attr.Style or bs_Auto3State or ws_TabStop;
end;

Function T3State.Gray : SmallWord;
 begin
  Gray := SetCheck(bf_Grayed);
end;

Function T3State.Toggle : SmallWord;
 begin
  Toggle := SetCheck((GetCheck+1) mod 3);
end;

{ TEntryField }

Constructor TEntryField.Init(aParent : PWindowsObject;anID : LongInt;aTitle : PChar;X,Y,W,H : LongInt;aTextLen : SmallInt);
 begin
  TControl.Init(aParent,anID,aTitle,X,Y,W,H);
  TextLen := aTextLen;
  Attr.Style := Attr.Style or es_Left or es_AutoScroll or es_Margin or ws_TabStop;
  Validator := nil;
end;

Constructor TEntryField.InitResource(aParent : PWindowsObject;ResourceID : LongInt;aTextLen : SmallInt);
 begin
  inherited InitResource(aParent,ResourceID,aTextLen);
  Validator := nil;
end;

Destructor TEntryField.Done;
 begin
  SetValidator(nil);
  inherited Done;
end;

Constructor TEntryField.Load(var S : TStream);
 begin
  inherited Load(S);
  Validator := PValidator(S.Get);
end;

Procedure TEntryField.Store(var S : TStream);
 begin
  inherited Store(S);
  S.Put(Validator);
end;

Procedure TEntryField.SetupWindow;
 begin
  inherited SetupWindow;
  SetTextLimit(TextLen);
end;

Function TEntryField.GetClassName : PChar;
 begin
  GetClassName := wc_EntryField;
end;

Function TEntryField.CanClose : Bool;
 var
  OkToClose : Bool;
 begin
  OkToClose := inherited CanClose;
  if OkToClose then if WinIsWindowEnabled(HWindow) and not IsValid(True) then
  begin
   OkToClose := false;
   WinSetFocus(HWnd_Desktop,HWindow);
  end;
  CanClose := OkToClose;
end;

Function TEntryField.Delete : Bool;
 begin
  Delete := WinSendMsg(HWindow,em_Clear,0,0) = 1;
end;

Function TEntryField.Copy : Bool;
 begin
  Copy := WinSendMsg(HWindow,em_Copy,0,0) = 1;
end;

Function TEntryField.Cut : Bool;
 begin
  Cut := WinSendMsg(HWindow,em_Cut,0,0) = 1;
end;

Function TEntryField.Paste : Bool;
 begin
  Paste := WinSendMsg(HWindow,em_Paste,0,0) = 1;
end;

Function TEntryField.IsModified : Bool;
 begin
  IsModified := WinSendMsg(HWindow,em_QueryChanged,0,0) = 1;
end;

Function TEntryField.GetFirstChar : SmallInt;
 begin
  GetFirstChar := WinSendMsg(HWindow,em_QueryFirstChar,0,0);
end;

Function TEntryField.SetFirstChar(anOffset : SmallInt) : Bool;
 begin
  SetFirstChar := WinSendMsg(HWindow,em_SetFirstChar,anOffset,0) = 1;
end;

Procedure TEntryField.EnableReadOnly;
 begin
  SetReadOnly(True);
end;

Procedure TEntryField.DisableReadOnly;
 begin
  SetReadOnly(false);
end;

Function TEntryField.GetReadOnly : Bool;
 begin
  GetReadOnly := WinSendMsg(HWindow,em_QueryReadOnly,0,0) = 1;
end;

Function TEntryField.SetReadOnly(aReadOnly : Bool) : Bool;
 begin
  SetReadOnly := WinSendMsg(HWindow,em_SetReadOnly,LongInt(aReadOnly),0) = 1;
end;

Function TEntryField.IsSelected : Bool;
 var
  StartPos,EndPos : SmallInt;
 begin
  GetSelection(StartPos,EndPos);
  IsSelected := EndPos > StartPos;
end;

Procedure TEntryField.GetSelection(var StartPos,EndPos : SmallInt);
 var
  Sel : MResult;
 begin
  Sel := WinSendMsg(HWindow,em_QuerySel,0,0);
  StartPos := Short1FromMR(Sel);
  EndPos := Short2FromMR(Sel);
end;

Function TEntryField.SetSelection(StartPos,EndPos : SmallInt) : Bool;
 begin
  SetSelection := WinSendMsg(HWindow,em_SetSel,mpFrom2Short(StartPos,EndPos),0) = 1;
end;

Function TEntryField.SetInsertMode(SwitchOn : Bool) : Bool;
 begin
  SetInsertMode := WinSendMsg(HWindow,em_SetInsertMode,LongInt(SwitchOn),0) = 1;
end;

Function TEntryField.SetTextLimit(aLimit : SmallInt) : Bool;
 begin
  SetTextLimit := WinSendMsg(HWindow,em_SetTextLimit,aLimit,0) = 1;
end;

Procedure TEntryField.GetSubText(aTextString : PChar;StartPos,EndPos : SmallInt);
 var
  Text : PChar;
  TextSize : SmallInt;
 begin
  TextSize := GetTextLen+1;
  GetMem(Text,TextSize);
  GetText(Text,TextSize);
  StrLCopy(aTextString,@Text[StartPos],EndPos-StartPos);
  FreeMem(Text,TextSize);
end;

Function TEntryField.IsValid(ReportError : Bool) : Bool;
 var
  Text : PChar;
  TextSize : LongInt;
 begin
  IsValid := True;
  if Validator <> nil then
  begin
   TextSize := GetTextLen;
   GetMem(Text,TextSize+1);
   GetText(Text,TextSize+1);
   if ReportError then IsValid := Validator^.Valid(Text)
   else IsValid := Validator^.IsValid(Text);
   FreeMem(Text,TextSize+1);
  end;
end;

Procedure TEntryField.SetValidator(aValid : PValidator);
 begin
  if Validator <> nil then Validator^.Free;
  Validator := aValid;
end;

Function TEntryField.Transfer(DataPtr : Pointer;TransferFlag : LongInt) : LongInt;
 var
  Text : PChar;
  Trans : LongInt;
 begin
  if Validator <> nil then
  begin
   GetMem(Text,TextLen);
   GetText(Text,TextLen);
   Trans := Validator^.Transfer(Text,DataPtr,TransferFlag);
   if Trans = 0 then Trans := inherited Transfer(DataPtr,TransferFlag)
   else if TransferFlag = tf_SetData then SetText(Text);
   Transfer := Trans;
   FreeMem(Text,TextLen);
  end else Transfer := inherited Transfer(DataPtr,TransferFlag);
end;

Function TEntryField.SelectAll : Bool;
 begin
  SelectAll := SetSelection(0,GetTextLen);
end;

Procedure TEntryField.CMCut(var Msg : TMessage);
 begin
  Cut;
end;

Procedure TEntryField.CMCopy(var Msg : TMessage);
 begin
  Copy;
end;

Procedure TEntryField.CMPaste(var Msg : TMessage);
 begin
  Paste;
end;

Procedure TEntryField.CMDelete(var Msg : TMessage);
 begin
  Delete;
end;

Procedure TEntryField.CMClear(var Msg : TMessage);
 begin
  Clear;
end;

Procedure TEntryField.CMSelectAll(var Msg : TMessage);
 begin
  SelectAll;
end;

Procedure TEntryField.WMChar(var Msg : TMessage);
 var
  OldText,Text : PChar;
  OldTextSize,TextSize : LongInt;
 begin
  if (Validator <> nil) and (Msg.Param2Hi <> vk_BackSpace) then
  begin
   OldTextSize := GetTextLen;
   GetMem(OldText,OldTextSize+1);
   GetText(OldText,OldTextSize+1);
   DefWndProc(Msg);
   TextSize := GetTextLen;
   GetMem(Text,TextSize+1);
   GetText(Text,TextSize+1);
   if StrComp(OldText,Text) <> 0 then
   begin
    if not Validator^.IsValid(Text) then
    begin
     SetText(OldText);
     WinAlarm(HWnd_Desktop,wa_Error);
    end;
   end;
   FreeMem(OldText,OldTextSize+1);
   FreeMem(Text,TextSize+1);
  end else DefWndProc(Msg);
end;

{ TDropEntryField }

Procedure TDropEntryField.DMDragOver(var Msg : TMessage);
 var
  DragInfo : PDragInfo;
  DragData : DragItem;
 begin
  DragInfo := PDragInfo(Msg.Param1);
  if DrgAccessDragInfo(DragInfo^) then
  begin
   if DrgQueryDragItemCount(DragInfo^) > 1 then Msg.Result := mrFrom2Short(dor_NeverDrop,0) else
   begin
    DrgQueryDragItem(DragInfo^,SizeOf(DragItem),DragData,0);
    if DrgVerifyRMF(DragData,'DRM_OS2FILE',nil) then Msg.Result := mrFrom2Short(dor_Drop,do_Move) else Msg.Result := mrFrom2Short(dor_NeverDrop,0);
   end;
  end;
end;

Procedure TDropEntryField.DMDrop(var Msg : TMessage);
 var
  DragInfo : PDragInfo;
  DragData : DragItem;
  Len1,Len2 : LongInt;
  FileNameSize : LongInt;
  FileName : PChar;
 begin
  DragInfo := PDragInfo(Msg.Param1);
  if DrgAccessDragInfo(DragInfo^) then
  begin
   DrgQueryDragItem(DragInfo^,SizeOf(DragItem),DragData,0);
   if DrgVerifyRMF(DragData,'DRM_OS2FILE',nil) then
   begin
    Len1 := DrgQueryStrNameLen(DragData.hstrContainerName)+1;
    Len2 := DrgQueryStrNameLen(DragData.hstrTargetName)+1;
    FileNameSize := Len1+Len2;
    GetMem(FileName,FileNameSize);
    DrgQueryStrName(DragData.hstrContainerName,Len1,FileName);
    DrgQueryStrName(DragData.hstrTargetName,Len2,@FileName[Len1-1]);
    SetText(FileName);
    FreeMem(FileName,FileNameSize);
    WinSendMsg(DragInfo^.hwndSource,dm_EndConversation,0,dmfl_TargetSuccessful);
   end;
   Msg.Result := 0;
  end;
end;

{ TMLE }

Constructor TMLE.Init(aParent : PWindowsObject;anID : LongInt;aTitle : PChar;X,Y,W,H : LongInt;aTextLen : LongInt);
 begin
  TControl.Init(aParent,anID,aTitle,X,Y,W,H);
  Attr.Style := Attr.Style or ws_TabStop or mls_IgnoreTab or mls_Border or mls_HScroll or mls_VScroll;
  TextLen := aTextLen;
end;

Constructor TMLE.Load(var S : TStream);
 begin
  inherited Load(S);
  Validator := PValidator(S.Get);
end;

Procedure TMLE.Store(var S : TStream);
 begin
  inherited Store(S);
  S.Put(Validator);
end;

Procedure TMLE.SetupWindow;
 begin
  inherited SetupWindow;
  WinSendMsg(HWindow,mlm_SetTextLimit,TextLen,0);
end;

Function TMLE.GetClassName : PChar;
 begin
  GetClassName := wc_Mle;
end;

Function TMLE.Delete : LongInt;
 begin
  Delete := WinSendMsg(HWindow,mlm_Clear,0,0);
end;

Function TMLE.Copy : LongInt;
 begin
  Copy := WinSendMsg(HWindow,mlm_Copy,0,0);
end;

Function TMLE.Cut : LongInt;
 begin
  Cut := WinSendMsg(HWindow,mlm_Cut,0,0);
end;

Function TMLE.Paste : LongInt;
 begin
  Paste := WinSendMsg(HWindow,mlm_Paste,0,0);
end;

Function TMLE.GetLineIndex(LineNumber : LongInt) : IPT;
 begin
  GetLineIndex := WinSendMsg(HWindow,mlm_CharFromLine,LineNumber,0);
end;

Function TMLE.DeleteText(StartPos : IPT;Chars : LongInt) : LongInt;
 begin
  DeleteText := WinSendMsg(HWindow,mlm_Delete,StartPos,Chars);
end;

Function TMLE.DisableRefresh : Bool;
 begin
  DisableRefresh := WinSendMsg(HWindow,mlm_DisableRefresh,0,0) = 1;
end;

Function TMLE.EnableRefresh : Bool;
 begin
  EnableRefresh := WinSendMsg(HWindow,mlm_EnableRefresh,0,0) = 1;
end;

Function TMLE.GetImportExport(var aBuffer : PChar;aSize : PLongInt) : LongInt;
 begin
  GetImportExport := WinSendMsg(HWindow,mlm_QueryImportExport,LongInt(aBuffer),LongInt(aSize));
end;

Function TMLE.SetImportExport(aBuffer : PChar;aSize : LongInt) : Bool;
 begin
  SetImportExport := WinSendMsg(HWindow,mlm_SetImportExport,LongInt(aBuffer),aSize) = 1;
end;

Function TMLE.Export(StartPos : PIPT;Chars : PLongInt) : LongInt;
 begin
  Export := WinSendMsg(HWindow,mlm_Export,LongInt(StartPos),LongInt(Chars));
end;

Function TMLE.Import(StartPos : PIPT;Chars : LongInt) : LongInt;
 begin
  Import := WinSendMsg(HWindow,mlm_Import,LongInt(StartPos),Chars);
end;

Function TMLE.SetFormat(aFormat : SmallWord) : SmallWord;
 begin
  SetFormat := WinSendMsg(HWindow,mlm_Format,aFormat,0);
end;

Function TMLE.Insert(aTextString : PChar) : LongInt;
 begin
  Insert := WinSendMsg(HWindow,mlm_Insert,LongInt(aTextString),0);
end;

Function TMLE.GetLineFromPos(CharPos : IPT) : LongInt;
 begin
  GetLineFromPos := WinSendMsg(HWindow,mlm_LineFromChar,CharPos,0);
end;

Function TMLE.GetBackColor : LongInt;
 begin
  GetBackColor := WinSendMsg(HWindow,mlm_QueryBackColor,0,0);
end;

Function TMLE.SetBackColor(aColor : LongInt) : LongInt;
 begin
  SetBackColor := WinSendMsg(HWindow,mlm_SetBackColor,aColor,0);
end;

Function TMLE.IsModified : Bool;
 begin
  IsModified := WinSendMsg(HWindow,mlm_QueryChanged,0,0) = 1;
end;

Function TMLE.SetModified(Modified : Bool) : Bool;
 begin
  SetModified := WinSendMsg(HWindow,mlm_SetChanged,LongInt(Modified),0) = 1;
end;

Procedure TMLE.ClearModify;
 begin
  SetModified(false);
end;

Function TMLE.GetFirstChar : IPT;
 begin
  GetFirstChar := WinSendMsg(HWindow,mlm_QueryFirstChar,0,0);
end;

Function TMLE.SetFirstChar(anOffset : IPT) : Bool;
 begin
  SetFirstChar := WinSendMsg(HWindow,mlm_SetFirstChar,anOffset,0) = 1;
end;

Function TMLE.GetFont(aFont : PFAttrs) : Bool;
 begin
  GetFont := WinSendMsg(HWindow,mlm_QueryFont,LongInt(aFont),0) = 1;
end;

Function TMLE.SetFont(aFont : FAttrs) : Bool;
 begin
  SetFont := WinSendMsg(HWindow,mlm_SetFont,LongInt(@aFont),0) = 1;
end;

Function TMLE.GetFormatLineLength(StartPos : IPT) : IPT;
 begin
  GetFormatLineLength := WinSendMsg(HWindow,mlm_QueryFormatLineLength,StartPos,0);
end;

Function TMLE.GetFormatTextLength(StartPos : IPT;Chars : LongInt) : LongInt;
 begin
  GetFormatTextLength := WinSendMsg(HWindow,mlm_QueryFormatTextLength,StartPos,Chars);
end;

Function TMLE.GetFormatRect(aRect : PPointL;flFlags : LongInt) : LongInt;
 begin
  GetFormatRect := WinSendMsg(HWindow,mlm_QueryFormatRect,LongInt(aRect),flFlags);
end;

Function TMLE.SetFormatRect(aRect : PointL;flFlags : LongInt) : Bool;
 begin
  SetFormatRect := WinSendMsg(HWindow,mlm_SetFormatRect,LongInt(@aRect),flFlags) = 1;
end;

Function TMLE.GetNumLines : LongInt;
 begin
  GetNumLines := WinSendMsg(HWindow,mlm_QueryLineCount,0,0);
end;

Function TMLE.GetLineLength(StartPos : IPT) : IPT;
 begin
  GetLineLength := WinSendMsg(HWindow,mlm_QueryLineLength,StartPos,0);
end;

Procedure TMLE.EnableReadOnly;
 begin
  SetReadOnly(True);
end;

Procedure TMLE.DisableReadOnly;
 begin
  SetReadOnly(false);
end;

Function TMLE.GetReadOnly : Bool;
 begin
  GetReadOnly := WinSendMsg(HWindow,mlm_QueryReadOnly,0,0) = 1;
end;

Function TMLE.SetReadOnly(aReadOnly : Bool) : Bool;
 begin
  SetReadOnly := WinSendMsg(HWindow,mlm_SetReadOnly,LongInt(aReadOnly),0) = 1;
end;

Function TMLE.GetSelection(SelMode : LongInt) : IPT;
 begin
  GetSelection := WinSendMsg(HWindow,mlm_QuerySel,SelMode,0);
end;

Function TMLE.SetSelection(StartPos,EndPos : IPT) : Bool;
 begin
  SetSelection := WinSendMsg(HWindow,mlm_SetSel,StartPos,EndPos) = 1;
end;

Function TMLE.GetSelText(aBuffer : PChar) : LongInt;
 begin
  GetSelText := WinSendMsg(HWindow,mlm_QuerySelText,LongInt(aBuffer),0);
end;

Function TMLE.GetTabStop : PIX;
 begin
  GetTabStop := WinSendMsg(HWindow,mlm_QueryTabStop,0,0);
end;

Function TMLE.SetTabStop(aTabStop : PIX) : PIX;
 begin
  SetTabStop := WinSendMsg(HWindow,mlm_SetTabStop,aTabStop,0);
end;

Function TMLE.GetTextColor : LongInt;
 begin
  GetTextColor := WinSendMsg(HWindow,mlm_QueryTextColor,0,0);
end;

Function TMLE.SetTextColor(aColor : LongInt) : LongInt;
 begin
  SetTextColor := WinSendMsg(HWindow,mlm_SetTextColor,aColor,0);
end;

Function TMLE.GetTextLen : LongInt;
 begin
  GetTextLen := WinSendMsg(HWindow,mlm_QueryTextLength,0,0);
end;

Function TMLE.GetTextLimit : LongInt;
 begin
  GetTextLimit := WinSendMsg(HWindow,mlm_QueryTextLimit,0,0);
end;

Function TMLE.SetTextLimit(aLimit : LongInt) : LongInt;
 var
  Return : LongInt;
 begin
  Return := WinSendMsg(HWindow,mlm_SetTextLimit,aLimit,0);
  if Return = 0 then TextLen := aLimit;
  SetTextLimit := Return;
end;

Function TMLE.GetUndo : LongInt;
 begin
  GetUndo := WinSendMsg(HWindow,mlm_QueryUndo,0,0);
end;

Function TMLE.CanUndo : Bool;
 begin
  CanUndo := GetUndo <> 0;
end;

Function TMLE.Undo : Bool;
 begin
  Undo := WinSendMsg(HWindow,mlm_Undo,0,0) = 1;
end;

Function TMLE.ResetUndo : SmallWord;
 begin
  ResetUndo := WinSendMsg(HWindow,mlm_ResetUndo,0,0);
end;

Function TMLE.CanPaste : Bool;
 var
  Info : ULong;
 begin
  CanPaste := WinQueryClipbrdFmtInfo(HAnchor,cf_Text,Info);
end;

Function TMLE.CanDelete : Bool;
 var
  StartPos,EndPos : SmallInt;
 begin
  StartPos := GetSelection(mlfqs_MinSel);
  EndPos := GetSelection(mlfqs_MaxSel);
  CanDelete := StartPos <> EndPos;
end;

Function TMLE.CanCopy : Bool;
 begin
  CanCopy := CanDelete;
end;

Function TMLE.CanCut : Bool;
 begin
  CanCut := CanDelete;
end;

Function TMLE.CanClear : Bool;
 begin
  CanClear := GetTextLen > 0;
end;

Function TMLE.GetWrap : Bool;
 begin
  GetWrap := WinSendMsg(HWindow,mlm_QueryWrap,0,0) = 1;
end;

Function TMLE.SetWrap(aWrap : Bool) : Bool;
 begin
  SetWrap := WinSendMsg(HWindow,mlm_SetWrap,LongInt(aWrap),0) = 1;
end;

Function TMLE.Search(aStyle : LongInt;SearchData : PMLE_SearchData) : Bool;
 begin
  Search := WinSendMsg(HWindow,mlm_Search,aStyle,LongInt(SearchData)) = 1;
end;

Function TMLE.GetLine(aTextString : PChar;StrSize,LineNumber : LongInt) : Bool;
 var
  Pos,Length,Chars : LongInt;
 begin
  GetLine := True;
  Pos := GetLineIndex(LineNumber);
  Length := GetLineLength(Pos);
  SetFormat(mlfie_cfText);
  SetImportExport(aTextString,StrSize-1);
  Chars := Export(@Pos,@Length);
  aTextString[Chars] := #0;
  if Chars > 0 then
  begin
   if aTextString[Chars-1] in [#10,#13] then
   begin
    aTextString[Chars-1] := #0;
    if Chars > 1 then if aTextString[Chars-2] in [#10,#13] then aTextString[Chars-2] := #0;
   end;
  end;
end;

Function TMLE.GetSubText(aTextString : PChar;StartPos,EndPos : IPT) : Bool;
 var
  Start,Length,Chars : LongInt;
 begin
  if Endpos < StartPos then GetSubText := false else
  begin
   SetFormat(mlfie_cfText);
   SetImportExport(aTextString,EndPos-StartPos);
   Start := StartPos;
   Length := EndPos-StartPos;
   Chars := Export(@Start,@Length);
   aTextString[Chars] := #0;
  end;
  GetSubText := True;
end;

Function TMLE.DeleteSubText(StartPos,EndPos : LongInt) : Bool;
 begin
  if EndPos < StartPos then DeleteSubText := false else DeleteText(StartPos,EndPos-StartPos);
  DeleteSubText := True;
end;

Function TMLE.DeleteLine(LineNumber : LongInt) : Bool;
 var
  Pos,Length : LongInt;
 begin
  DeleteLine := True;
  Pos := GetLineIndex(LineNumber);
  Length := GetLineLength(Pos);
  DeleteSubText(Pos,Length);
end;

Function TMLE.DeleteSelection : Bool;
 var
  StartPos,EndPos : LongInt;
 begin
  DeleteSelection := True;
  StartPos := GetSelection(mlfqs_MinSel);
  EndPos := GetSelection(mlfqs_MaxSel);
  DeleteSubText(StartPos,EndPos-StartPos);
end;

Procedure TMLE.Scroll(HorizontalUnit,VerticalUnit : LongInt);
 var
  Pos,LinePos,NewPos : IPT;
  Line,Len : LongInt;
 begin
  Pos := GetFirstChar;
  Line := GetLineFromPos(Pos);
  LinePos := GetLineIndex(Line);
  Inc(Line,HorizontalUnit);
  if Line > GetNumLines-1 then Line := GetNumLines-1;
  NewPos := GetLineIndex(Line);
  Len := GetLineLength(NewPos);
  if Pos-LinePos+VerticalUnit < LinePos then NewPos := GetLineIndex(Line)
  else if Pos-LinePos+VerticalUnit > LinePos then NewPos := GetLineIndex(Line)+Len
  else NewPos := GetLineIndex(Line)+Pos-LinePos+VerticalUnit;
  SetFirstChar(NewPos);
end;

Function TMLE.Transfer(DataPtr : Pointer;TransferFlag : LongInt) : LongInt;
 var
  Text : PChar;
  Trans : LongInt;
 begin
  if Validator <> nil then
  begin
   GetMem(Text,TextLen);
   GetText(Text,TextLen);
   Trans := Validator^.Transfer(Text,DataPtr,TransferFlag);
   if Trans = 0 then Trans := inherited Transfer(DataPtr,TransferFlag)
   else if TransferFlag = tf_SetData then SetText(Text);
   Transfer := Trans;
   FreeMem(Text,TextLen);
  end else Transfer := inherited Transfer(DataPtr,TransferFlag);
end;

Function TMLE.ChangeFont : Bool;
 var
  Font : FAttrs;
 begin
  GetFont(@Font);
  if GetFontName(HWindow,Font) then ChangeFont := SetFont(Font) else ChangeFont := false;
end;

Function TMLE.SelectAll : Bool;
 begin
  SelectAll := SetSelection(0,GetTextLen);
end;

Procedure TMLE.CMCut(var Msg : TMessage);
 begin
  Cut;
end;

Procedure TMLE.CMCopy(var Msg : TMessage);
 begin
  Copy;
end;

Procedure TMLE.CMPaste(var Msg : TMessage);
 begin
  Paste;
end;

Procedure TMLE.CMDelete(var Msg : TMessage);
 begin
  Delete;
end;

Procedure TMLE.CMClear(var Msg : TMessage);
 begin
  Clear;
end;

Procedure TMLE.CMUndo(var Msg : TMessage);
 begin
  Undo;
end;

Procedure TMLE.CMSelectAll(var Msg : TMessage);
 begin
  SelectAll;
end;

Procedure TMLE.WMBeginSelect(var Msg : TMessage);
 begin
  DefWndProc(Msg);
  SendControl(mln_BeginSelect,0);
end;

Procedure TMLE.WMEndSelect(var Msg : TMessage);
 begin
  DefWndProc(Msg);
  SendControl(mln_EndSelect,0);
end;

Procedure TMLE.WMButton1Down(var Msg : TMessage);
 begin
  inherited WMButton1Down(Msg);
  SendControl(mln_ButtonDown,0);
end;

Procedure TMLE.WMButton1DblClk(var Msg : TMessage);
 begin
  DefWndProc(Msg);
  SendControl(mln_DblClk,0);
end;

Procedure TMLE.WMButton1Up(var Msg : TMessage);
 begin
  DefWndProc(Msg);
  SendControl(mln_ButtonUp,0);
end;

Procedure TMLE.MLMCut(var Msg : TMessage);
 begin
  DefWndProc(Msg);
  SendControl(mln_Cut,0);
end;

Procedure TMLE.MLMCopy(var Msg : TMessage);
 begin
  DefWndProc(Msg);
  SendControl(mln_Copy,0);
end;

Procedure TMLE.MLMPaste(var Msg : TMessage);
 begin
  DefWndProc(Msg);
  SendControl(mln_Paste,0);
end;

Procedure TMLE.WMChar(var Msg : TMessage);
 begin
  DefWndProc(Msg);
  SendControl(mln_Char,0);
end;

{ TIcon }

Constructor TIcon.Init(aParent : PWindowsObject;anID : LongInt;aTitle : PChar;X,Y,W,H : LongInt);
 begin
  TControl.Init(aParent,anID,aTitle,X,Y,W,H);
  Attr.Style := Attr.Style or ss_Icon;
end;

Function TIcon.GetBitmap : HBitmap;
 begin
  GetBitmap := WinSendMsg(HWindow,sm_QueryHandle,0,0);
end;

Function TIcon.SetBitmap(aBitmap : HBitmap) : HBitmap;
 begin
  SetBitmap := WinSendMsg(HWindow,sm_SetHandle,aBitmap,0);
end;

{ TSysIcon }

Constructor TSysIcon.Init(aParent : PWindowsObject;anID : LongInt;aTitle : PChar;X,Y,W,H : LongInt);
 begin
  TControl.Init(aParent,anID,aTitle,X,Y,W,H);
  Attr.Style := Attr.Style or ss_SysIcon;
end;

{ TBitmap }

Constructor TBitmap.Init(aParent : PWindowsObject;anID : LongInt;aTitle : PChar;X,Y,W,H : LongInt);
 begin
  TControl.Init(aParent,anId,aTitle,X,Y,W,H);
  Attr.Style := Attr.Style or ss_Bitmap;
end;

{ Listbox Multiple Selection Help Functions }

Function AllocMultiSel(Size : SmallInt) : PMultiSelRec;
 var
  P : PMultiSelRec;
 begin
  AllocMultiSel := nil;
  if Size <> 0 then
  begin
   GetMem(P,(Size+1)*SizeOf(SmallInt));
   if P <> nil then
   begin
    P^.Count := Size;
    AllocMultiSel := P;
   end;
  end;
end;

Procedure FreeMultiSel(P : PMultiSelRec);
 begin
  if P <> nil then FreeMem(P,(P^.Count+1)*SizeOf(SmallInt));
end;

{ TListBox }

Constructor TListBox.Init(aParent : PWindowsObject;anID : LongInt;X,Y,W,H : LongInt);
 begin
  TControl.Init(aParent,anID,nil,X,Y,W,H);
  Attr.Style := Attr.Style or ws_TabStop;
  AddPos := lit_End;
end;

Constructor TListBox.InitResource(aParent : PWindowsObject;ResourceID : LongInt);
 begin
  inherited InitResource(aParent,ResourceID);
  AddPos := lit_End;
end;

Constructor TListBox.Load(var S : TStream);
 begin
  inherited Load(S);
  S.Read(AddPos,SizeOf(AddPos));
end;

Procedure TListBox.Store(var S : TStream);
 begin
  inherited Store(S);
  S.Write(AddPos,SizeOf(AddPos));
end;

Function TListBox.GetClassName : PChar;
 begin
  GetClassName := wc_ListBox;
end;

Procedure TListBox.SetAddPos(aPos : LongInt);
 begin
  AddPos := aPos;
end;

Function TListBox.GetAddPos : LongInt;
 begin
  GetAddPos := AddPos;
end;

Function TListBox.AddString(aString : PChar) : LongInt;
 begin
  AddString := WinSendMsg(HWindow,lm_InsertItem,AddPos,LongInt(aString));
end;

Function TListBox.InsertString(aString : PChar;Index : SmallInt) : SmallInt;
 begin
  InsertString := WinSendMsg(HWindow,lm_InsertItem,Index,LongInt(aString));
end;

Function TListBox.InsertMulti(Strings : Pointer;Count : LongInt;Index : SmallInt) : LongInt;
 var
  Info : LBoxInfo;
 begin
  with Info do
  begin
   lItemIndex := Index;
   ulItemCount := Count;
   reserved := 0;
   reserved2 := 0;
  end;
  InsertMulti := WinSendMsg(HWindow,lm_InsertMultItems,LongInt(@Info),LongInt(Strings));
end;

Function TListBox.DeleteString(Index : SmallInt) : SmallInt;
 begin
  DeleteString := WinSendMsg(HWindow,lm_DeleteItem,Index,0);
end;

Function TListBox.ClearList : Bool;
 begin
  ClearList := WinSendMsg(HWindow,lm_DeleteAll,0,0) = 1;
end;

Function TListBox.GetCount : SmallInt;
 begin
  GetCount := WinSendMsg(HWindow,lm_QueryItemCount,0,0);
end;

Function TListBox.GetString(aString : PChar;Index,MaxChars : SmallInt) : SmallInt;
 begin
  GetString := WinSendMsg(HWindow,lm_QueryItemText,mpFrom2Short(SmallWord(Index),MaxChars),LongInt(aString));
end;

Function TListBox.SetString(aString : PChar;Index : SmallInt) : Bool;
 begin
  SetString := WinSendMsg(HWindow,lm_SetItemText,Index,LongInt(aString)) = 1;
end;

Function TListBox.GetStringLen(Index : SmallInt) : SmallInt;
 begin
  GetStringLen := WinSendMsg(HWindow,lm_QueryItemTextLength,Index,0);
end;

Function TListBox.GetSelString(aString : PChar;MaxChars : SmallInt) : SmallInt;
 begin
  GetSelString := GetString(aString,GetSelIndex,MaxChars);
end;

Function TListBox.SetSelString(aString : PChar;Index : SmallInt) : Bool;
 begin
  SetSelString := SetSelIndex(SearchString(aString,Index));
end;

Function TListBox.GetSelIndex : SmallInt;
 begin
  GetSelIndex := WinSendMsg(HWindow,lm_QuerySelection,lit_First,0);
end;

Function TListBox.GetSelIndexAt(Index : SmallInt) : SmallInt;
 begin
  GetSelIndexAt := WinSendMsg(HWindow,lm_QuerySelection,Index,0);
end;

Function TListBox.SetSelIndex(Index : SmallInt) : Bool;
 begin
  SetSelIndex := WinSendMsg(HWindow,lm_SelectItem,Index,1) = 1;
end;

Function TListBox.SearchString(aString : PChar;Index : SmallInt) : SmallInt;
 begin
  SearchString := WinSendMsg(HWindow,lm_SearchString,mpFrom2Short(lss_CaseSensitive,SmallWord(Index)),LongInt(aString));
end;

Function TListBox.GetHandle(Index : SmallInt) : LongInt;
 begin
  GetHandle := WinSendMsg(HWindow,lm_QueryItemHandle,Index,0);
end;

Function TListBox.SetHandle(aHandle : LongInt;Index : SmallInt) : Bool;
 begin
  SetHandle := WinSendMsg(HWindow,lm_SetItemHandle,Index,aHandle) = 1;
end;

Function TListBox.SetHeight(aHeight : LongInt) : Bool;
 begin
  SetHeight := WinSendMsg(HWindow,lm_SetItemHeight,aHeight,0) = 1;
end;

Function TListBox.GetTopIndex : LongInt;
 begin
  GetTopIndex := WinSendMsg(HWindow,lm_QueryTopIndex,0,0);
end;

Function TListBox.SetTopIndex(Index : LongInt) : Bool;
 begin
  SetTopIndex := WinSendMsg(HWindow,lm_SetTopIndex,Index,0) = 1;
end;

Function TListBox.SetWidth(Width : LongInt) : Bool;
 begin
  SetWidth := WinSendMsg(HWindow,lm_SetItemWidth,Width,0) = 1;
end;

Function TListBox.Transfer(DataPtr : Pointer;TransferFlag : LongInt) : LongInt;
 type
  PSingleRec = ^TSingleRec;
  TSingleRec = record
   Strings : PStrCollection;
   Selection : SmallInt;
  end;
  PMultiRec = ^TMultiRec;
  TMultiRec = record
   Strings : PStrCollection;
   Selections : PMultiSelRec;
  end;
 Procedure DoAdd(P : PChar);
  begin
   AddString(P);
 end;
 var
  Style,SelNr,Pos : LongInt;
  ItemLen,x : LongInt;
  Item : PChar;
 begin
  Style :=  WinQueryWindowULong(HWindow,qwl_Style);
  if TransferFlag = tf_GetData then
  begin
   if Style and ls_MultipleSel <> ls_MultipleSel then with PSingleRec(DataPtr)^ do
   begin
    Strings^.FreeAll;
    for x := 0 to GetCount-1 do
    begin
     ItemLen := GetStringLen(x)+1;
     GetMem(Item,ItemLen);
     GetString(Item,x,ItemLen);
     Strings^.Insert(Item);
    end;
    Selection := GetSelIndex
   end else with PMultiRec(DataPtr)^ do
   begin
    Strings^.FreeAll;
    for x := 0 to GetCount-1 do
    begin
     ItemLen := GetStringLen(x)+1;
     GetMem(Item,ItemLen);
     GetString(Item,x,ItemLen);
     Strings^.Insert(Item);
    end;
    FreeMultiSel(Selections);
    SelNr := 0;
    Pos := lit_First;
    repeat
     Pos := GetSelIndexAt(Pos);
     if Pos <> lit_None then Inc(SelNr);
    until Pos = lit_None;
    Selections := AllocMultiSel(SelNr);
    if Selections <> nil then
    begin
     Pos := lit_First;
     SelNr := 0;
     repeat
      Pos := GetSelIndexAt(Pos);
      if Pos <> lit_None then
      begin
       Selections^.Selections[SelNr] := Pos;
       Inc(SelNr)
      end;
     until Pos = lit_None;
    end;
   end;
  end else if TransferFlag = tf_SetData then
  begin
   if Style and ls_MultipleSel <> ls_MultipleSel then
   with PSingleRec(DataPtr)^ do
   begin
    ClearList;
    Strings^.ForEach(@DoAdd);
    SetSelIndex(Selection);
   end else with PMultiRec(DataPtr)^ do
   begin
    ClearList;
    Strings^.ForEach(@DoAdd);
    SetSelIndex(lit_None);
    if Selections <> nil then with Selections^ do
    for SelNr := 0 to Count-1  do SetSelIndex(Selections[SelNr]);
   end;
  end;
  if Style and ls_MultipleSel <> ls_MultipleSel then
  Transfer := SizeOf(TSingleRec) else Transfer := SizeOf(TMultiRec);
end;

{ TComboBox }

Constructor TComboBox.Init(aParent : PWindowsObject;anID : LongInt;X,Y,W,H : LongInt;aStyle : LongInt;aTextLen : SmallInt);
 begin
  inherited Init(aParent,anID,X,Y,W,H);
  TextLen := aTextLen;
  Attr.Style := Attr.Style or aStyle or ws_TabStop;
  Validator := nil;
end;

Constructor TComboBox.InitResource(aParent : PWindowsObject;ResourceID : LongInt;aTextLen : SmallInt);
 begin
  inherited InitResource(aParent,ResourceID);
  TextLen := aTextLen;
  Validator := nil;
end;

Destructor TComboBox.Done;
 begin
  SetValidator(nil);
  inherited Done;
end;

Constructor TComboBox.Load(var S : TStream);
 begin
  inherited Load(S);
  S.Read(TextLen,SizeOf(TextLen));
  Validator := PValidator(S.Get);
end;

Procedure TComboBox.Store(var S : TStream);
 begin
  inherited Store(S);
  S.Write(TextLen,SizeOf(TextLen));
  S.Put(Validator);
end;

Procedure TComboBox.SetupWindow;
 begin
  inherited SetupWindow;
  if TextLen <> 0 then SetTextLimit(TextLen-1);
end;

Function TComboBox.GetClassName : PChar;
 begin
  GetClassName := wc_ComboBox;
end;

Function TComboBox.CanClose : Bool;
 var
  OkToClose : Bool;
 begin
  OkToClose := inherited CanClose;
  if OkToClose then if WinIsWindowEnabled(HWindow) and not IsValid(True) then
  begin
   OkToClose := false;
   WinSetFocus(HWnd_Desktop,HWindow);
  end;
  CanClose := OkToClose;
end;

Function TComboBox.ShowList : Bool;
 begin
  ShowList := WinSendMsg(HWindow,cbm_ShowList,1,0) = 1;
end;

Function TComboBox.HideList : Bool;
 begin
  HideList := WinSendMsg(HWindow,cbm_ShowList,0,0) = 1;
end;

Function TComboBox.IsListShowing : Bool;
 begin
  IsListShowing := WinSendMsg(HWindow,cbm_IsListShowing,0,0) = 1;
end;

Function TComboBox.Hilite(SwitchOn : Bool) : Bool;
 begin
  Hilite := WinSendMsg(HWindow,cbm_Hilite,LongInt(SwitchOn),0) = 1;
end;

Function TComboBox.GetFirstChar : SmallInt;
 begin
  GetFirstChar := WinSendMsg(HWindow,em_QueryFirstChar,0,0);
end;

Function TComboBox.SetFirstChar(anOffset : SmallInt) : Bool;
 begin
  SetFirstChar := WinSendMsg(HWindow,em_SetFirstChar,anOffset,0) = 1;
end;

Procedure TComboBox.EnableReadOnly;
 begin
  SetReadOnly(True);
end;

Procedure TComboBox.DisableReadOnly;
 begin
  SetReadOnly(false);
end;

Function TComboBox.GetReadOnly : Bool;
 begin
  GetReadOnly := WinSendMsg(HWindow,em_QueryReadOnly,0,0) = 1;
end;

Function TComboBox.SetReadOnly(aReadOnly : Bool) : Bool;
 begin
  SetReadOnly := WinSendMsg(HWindow,em_SetReadOnly,LongInt(aReadOnly),0) = 1;
end;

Function TComboBox.IsModified : Bool;
 begin
  IsModified := WinSendMsg(HWindow,em_QueryChanged,0,0) = 1;
end;

Function TComboBox.GetText(aTextString : PChar;MaxChars : LongInt) : LongInt;
 begin
  GetText := WinQueryWindowText(HWindow,MaxChars,aTextString);
end;

Function TComboBox.SetText(aTextString : PChar) : Bool;
 begin
  SetText := WinSetWindowText(HWindow,aTextString);
end;

Function TComboBox.GetTextLen : LongInt;
 begin
  GetTextLen := WinQueryWindowTextLength(HWindow);
end;

Procedure TComboBox.GetEditSel(var StartPos,EndPos : SmallInt);
 var
  Sel : MResult;
 begin
  Sel := WinSendMsg(HWindow,em_QuerySel,0,0);
  StartPos := Short1FromMR(Sel);
  EndPos := Short2FromMR(Sel);
end;

Function TComboBox.SetEditSel(StartPos,EndPos : SmallInt) : Bool;
 begin
  SetEditSel := WinSendMsg(HWindow,em_SetSel,mpFrom2Short(StartPos,EndPos),0) = 1;
end;

Function TComboBox.SetTextLimit(aLimit : SmallInt) : Bool;
 begin
  SetTextLimit := WinSendMsg(HWindow,em_SetTextLimit,aLimit,0) = 1;
end;

Function TComboBox.SetInsertMode(SwitchOn : Bool) : Bool;
 begin
  SetInsertMode := WinSendMsg(HWindow,em_SetInsertMode,LongInt(SwitchOn),0) = 1;
end;

Procedure TComboBox.GetSubText(aTextString : PChar;StartPos,EndPos : SmallInt);
 var
  Text : PChar;
  TextSize : SmallInt;
 begin
  TextSize := GetTextLen+1;
  GetMem(Text,TextSize);
  GetText(Text,TextSize);
  StrLCopy(aTextString,@Text[StartPos],EndPos-StartPos);
  FreeMem(Text,TextSize);
end;

Function TComboBox.Clear : Bool;
 begin
  Clear := SetText('');
end;

Function TComboBox.Delete : Bool;
 begin
  Delete := WinSendMsg(HWindow,em_Clear,0,0) = 1;
end;

Function TComboBox.Copy : Bool;
 begin
  Copy := WinSendMsg(HWindow,em_Copy,0,0) = 1;
end;

Function TComboBox.Cut : Bool;
 begin
  Cut := WinSendMsg(HWindow,em_Cut,0,0) = 1;
end;

Function TComboBox.Paste : Bool;
 begin
  Paste := WinSendMsg(HWindow,em_Paste,0,0) = 1;
end;

Function TComboBox.IsValid(ReportError : Bool) : Bool;
 var
  Text : PChar;
  TextSize : LongInt;
 begin
  IsValid := True;
  if Validator <> nil then
  begin
   TextSize := GetTextLen;
   GetMem(Text,TextSize+1);
   GetText(Text,TextSize+1);
   if ReportError then IsValid := Validator^.Valid(Text)
   else IsValid := Validator^.IsValid(Text);
   FreeMem(Text,TextSize+1);
  end;
end;

Procedure TComboBox.SetValidator(aValid : PValidator);
 begin
  if Validator <> nil then Validator^.Free;
  Validator := aValid;
end;

Function TComboBox.Transfer(DataPtr : Pointer;TransferFlag : LongInt) : LongInt;
 type
  PTranRec = ^TTranRec;
  TTranRec = record
   Strings : PStrCollection;
   Selection : array[0..32767] of Char;
  end;
 Procedure DoAdd(P : PChar);
  begin
   AddString(P);
 end;
 var
  ItemLen,x : LongInt;
  Item : PChar;
 begin
  if TransferFlag = tf_GetData then with PTranRec(DataPtr)^ do
  begin
   WinQueryWindowText(HWindow,TextLen,Selection);
   Strings^.FreeAll;
   for x := 0 to GetCount-1 do
   begin
    ItemLen := GetStringLen(x)+1;
    GetMem(Item,ItemLen);
    GetString(Item,x,ItemLen);
    Strings^.Insert(Item);
   end;
  end else if TransferFlag = tf_SetData then with PTranRec(DataPtr)^ do
  begin
   ClearList;
   Strings^.ForEach(@DoAdd);
   SetSelString(Selection,-1);
   WinSetWindowText(HWindow,Selection);
  end;
  Transfer := SizeOf(Pointer)+TextLen;
end;

Function TComboBox.SelectAll : Bool;
 begin
  SelectAll := SetEditSel(0,GetTextLen);
end;

Procedure TComboBox.WMChar(var Msg : TMessage);
 var
  OldText,Text : PChar;
  OldTextSize,TextSize : LongInt;
 begin
  if (Validator <> nil) and (Msg.Param2Hi <> vk_BackSpace) then
  begin
   OldTextSize := GetTextLen;
   GetMem(OldText,OldTextSize+1);
   GetText(OldText,OldTextSize+1);
   DefWndProc(Msg);
   TextSize := GetTextLen;
   GetMem(Text,TextSize+1);
   GetText(Text,TextSize+1);
   if StrComp(OldText,Text) <> 0 then
   begin
    if not Validator^.IsValid(Text) then
    begin
     SetText(OldText);
     WinAlarm(HWnd_Desktop,wa_Error);
    end;
   end;
   FreeMem(OldText,OldTextSize+1);
   FreeMem(Text,TextSize+1);
  end else DefWndProc(Msg);
end;

Procedure TComboBox.CMCut(var Msg : TMessage);
 begin
  Cut;
end;

Procedure TComboBox.CMCopy(var Msg : TMessage);
 begin
  Copy;
end;

Procedure TComboBox.CMPaste(var Msg : TMessage);
 begin
  Paste;
end;

Procedure TComboBox.CMDelete(var Msg : TMessage);
 begin
  Delete;
end;

Procedure TComboBox.CMClear(var Msg : TMessage);
 begin
  Clear;
end;

Procedure TComboBox.CMSelectAll(var Msg : TMessage);
 begin
  SelectAll;
end;

{ TComboEntryField }

Constructor TComboEntryField.Init(aParent : PWindowsObject;anID : LongInt;aTitle : PChar;X,Y,W,H : LongInt;aTextLen : SmallInt);
 begin
  inherited Init(aParent,anID,aTitle,X,Y,W,H,aTextLen);
  Attr.Style := ws_Visible or es_Left or es_AutoScroll;
end;

Procedure TComboEntryField.WMChar(var Msg : TMessage);
 var
  Ctrl,Alt,Shift,VirtualKey : Bool;
 begin
  if Msg.Param1Lo and kc_KeyUp = kc_KeyUp then
  begin
   DefWndProc(Msg);
   Exit;
  end;
  Ctrl := Msg.Param1Lo and kc_Ctrl = kc_Ctrl;
  Shift := Msg.Param1Lo and kc_Shift = kc_Shift;
  Alt := Msg.Param1Lo and kc_Alt = kc_Alt;
  VirtualKey := Msg.Param1Lo and kc_VirtualKey = kc_VirtualKey;
  if VirtualKey and (not Ctrl) and (not Shift) and (not Alt) then
  begin
   Case Msg.Param2Hi of
    vk_Enter,vk_NewLine: begin
                          PNewComboBox(Parent)^.EntryEnter;
                          Msg.Result := 1;
                         end;
    vk_Up: begin
            PNewComboBox(Parent)^.EntryUp;
            Msg.Result := 1;
           end;
    vk_Down: begin
              PNewComboBox(Parent)^.EntryDown;
              Msg.Result := 1;
             end;
    vk_PageUp: begin
                PNewComboBox(Parent)^.EntryPageUp;
                Msg.Result := 1;
               end;
    vk_PageDown: begin
                  PNewComboBox(Parent)^.EntryPageDown;
                  Msg.Result := 1;
                 end;
    else DefWndProc(Msg);
   end;
  end else DefWndProc(Msg);
end;

Procedure TComboEntryField.WMButton1DblClk(var Msg : TMessage);
 begin
  DefWndProc(Msg);
  SelectAll;
end;

Procedure TComboEntryField.WMPaint(var Msg : TMessage);
 var
  PS : HPS;
  Point : PointL;
 begin
  DefWndProc(Msg);
  PS := WinGetPS(HWindow); // Warp 4 bug fix
  Point.X := Attr.W-1;
  Point.Y := Attr.H;
  GpiSetColor(PS,sysclr_ButtonMiddle);
  GpiMove(PS,Point);
  Point.Y := 0;
  GpiLine(PS,Point);
  WinReleasePS(PS);
end;

{ TComboListBox }

Constructor TComboListBox.Init(aParent : PWindowsObject;anID : LongInt;X,Y,W,H : LongInt);
 begin
  inherited Init(aParent,anID,X,Y,W,H);
  Attr.Style := Attr.Style or ws_SaveBits;
  Visible := false;
end;

Function TComboListBox.GetHParent : HWnd;
 begin
  if Visible then GetHParent := HWnd_Desktop else GetHParent := HWnd_Object;
end;

Function TComboListBox.GetHOwner : HWnd;
 begin
  if Visible then GetHOwner := HWnd_Desktop else GetHOwner := HWnd_Object;
end;

Procedure TComboListBox.WMFocusChange(var Msg : TMessage);
 begin
  if (Msg.Param2Lo = 0) and (Msg.Param1 <> HWindow) then
  begin
   if Msg.Param1 <> Parent^.HWindow then
   begin
    if WinQueryWindow(Msg.Param1,qw_Parent) <> HWindow then
    begin
     PNewComboBox(Parent)^.ListKillFocus;
    end;
   end else
   begin
    WinFocusChange(HWnd_Desktop,HWindow,fc_NoLoseActive or fc_NoLoseSelection);
   end;
 end;
end;

{ TNewComboBox }

Constructor TNewComboBox.Init(aParent : PWindowsObject;anID : LongInt;aX,aY,aW,aH : LongInt;aStyle : LongInt;aTextLen : SmallInt;aListHeight : LongInt);
 var
  Header : BitmapInfoHeader2;
 begin
  inherited Init(aParent,nil);
  with Attr do
  begin
   Style := Style or ws_ClipChildren or ws_TabStop;
   ID := anID;
   X := aX;
   Y := aY;
   W := aW;
   H := aH;
  end;
  ComboStyle := aStyle;
  DownBmp := WinGetSysBitmap(HWnd_Desktop,sbmp_ComboDown);
  Header.cbFix := SizeOf(Header);
  if GpiQueryBitmapInfoHeader(DownBmp,Header) then
  begin
   DownSize.X := Header.cx;
   DownSize.Y := Header.cy;
  end else
  begin
   DownSize.X := 0;
   DownSize.Y := 0;
  end;
  Entry := New(PComboEntryField,Init(@Self,id_NewComboEntry,nil,2,2,Attr.W-DownSize.X-4-6,Attr.H-4,aTextLen-1));
  ListBox := New(PComboListBox,Init(@Self,id_NewComboList,0,0,0,0));
  ListShowing := false;
  ListHeight := aListHeight;
  LBtnDown := false;
  SetupWindowDone := false;
  InBtn1Down := false;
end;

Destructor TNewComboBox.Done;
 begin
  if DownBmp <> 0 then GpiDeleteBitmap(DownBmp);
  inherited Done;
end;

Procedure TNewComboBox.SetupWindow;
 begin
  inherited SetupWindow;
  SetupWindowDone := True;
end;

Procedure TNewComboBox.DefCommandProc(var Msg : TMessage);
 var
  Target : PWindowsObject;
 begin
  if Msg.Receiver = HWindow then Target := nil else Target := GetObjectPtr(Msg.Receiver);
  if Target = nil then DefWndProc(Msg) else MsgPerform(Target,Msg,cm_First+Msg.Param1Lo,TWindowsObject_DefCommandProc);
end;

Function TNewComboBox.GetClassName : PChar;
 begin
  GetClassName := 'CB ComboBox';
end;

Procedure TNewComboBox.Paint(PS : HPS;var Rect : RectL);
 Procedure DrawFrame;
  var
   Point : PointL;
  begin
   Point.X := 0;
   Point.Y := 0;
   GpiMove(PS,Point);
   GpiSetColor(PS,clr_DarkGray);
   Point.Y := Attr.H-1;
   GpiLine(PS,Point);
   Point.X := Attr.W-2;
   GpiLine(PS,Point);
   Inc(Point.X);
   GpiSetColor(PS,clr_White);
   GpiMove(PS,Point);
   Point.Y := 0;
   GpiLine(PS,Point);
   Point.X := 1;
   GpiLine(PS,Point);
   GpiSetColor(PS,clr_Black);
   Inc(Point.Y);
   GpiMove(PS,Point);
   Point.Y := Attr.H-2;
   GpiLine(PS,Point);
   Point.X := Attr.W-3;
   GpiLine(PS,Point);
   GpiSetColor(PS,clr_PaleGray);
   Inc(Point.X);
   GpiMove(PS,Point);
   Point.Y := 1;
   GpiLine(PS,Point);
   Point.X := 2;
   GpiLine(PS,Point);
   GpiSetColor(PS,clr_DarkGray);
   Point.X := Attr.W-4-DownSize.X-2-1;
   Point.Y := 2;
   GpiMove(PS,Point);
   Point.Y := Attr.H-3;
   GpiLine(PS,Point);
   GpiSetColor(PS,clr_PaleGray);
   Dec(Point.X);
   GpiMove(PS,Point);
   Point.Y := 2;
   GpiLine(PS,Point);
   Dec(Point.X);
   GpiMove(PS,Point);
   Point.Y := Attr.H-3;
   GpiLine(PS,Point);
   //Button
   GpiSetColor(PS,clr_PaleGray);
   Point.X := Attr.W-3;
   Point.Y := Attr.H-3;
   GpiMove(PS,Point);
   GpiLine(PS,Point);
   Dec(Point.X);
   Dec(Point.Y);
   GpiMove(PS,Point);
   GpiLine(PS,Point);
   Point.Y := 2;
   Point.X := Attr.W-4-DownSize.X-2;
   GpiMove(PS,Point);
   GpiLine(PS,Point);
   Inc(Point.X);
   Inc(Point.Y);
   GpiMove(PS,Point);
   GpiLine(PS,Point);
   if ListShowing then GpiSetColor(PS,clr_White) else GpiSetColor(PS,clr_DarkGray);
   Point.Y := Attr.H-4;
   Point.X := Attr.W-3;
   GpiMove(PS,Point);
   Point.Y := 2;
   GpiLine(PS,Point);
   Point.X := Attr.W-4-DownSize.X-1;
   GpiLine(PS,Point);
   Point.Y := Attr.H-5;
   Point.X := Attr.W-4;
   GpiMove(PS,Point);
   Point.Y := 3;
   GpiLine(PS,Point);
   Point.X := Attr.W-4-DownSize.X;
   GpiLine(PS,Point);
   if ListShowing then GpiSetColor(PS,clr_DarkGray) else GpiSetColor(PS,clr_White);
   Inc(Point.Y);
   Dec(Point.X);
   GpiMove(PS,Point);
   Point.Y := Attr.H-4;
   GpiLine(PS,Point);
   Point.X := Attr.W-5;
   GpiLine(PS,Point);
   Point.X := Attr.W-4-DownSize.X-2;
   Point.Y := 3;
   GpiMove(PS,Point);
   Point.Y := Attr.H-3;
   GpiLine(PS,Point);
   Point.X := Attr.W-4;
   GpiLine(PS,Point);
 end;
 var
  Point : PointL;
 begin
  WinFillRect(PS,Rect,sysclr_ButtonMiddle);
  Point.X := Attr.W-DownSize.X-2-2;
  Point.Y := (Attr.H-DownSize.X) div 2;
  if ListShowing then
  begin
   Inc(Point.X);
   Dec(Point.Y);
  end;
  WinDrawBitmap(PS,DownBmp,nil,@Point,0,0,dbm_Normal);
  DrawFrame;
end;

Procedure TNewComboBox.Focus;
 begin
  Entry^.Focus;
end;

Function TNewComboBox.ShowList : Bool;
 var
  Point : PointL;
  ScreenH : LongInt;
  Text : PChar;
  TextSize : LongInt;
  Char200 : array[0..200]of Char;
  ID : LongInt;
 begin
  ShowList := True;
  if not ListShowing then
  begin
   ListBox^.Hide;
   WinQueryPresParam(HWindow,pp_FontNameSize,pp_FontNameSize,@ID,SizeOf(Char200),@Char200,0);
   WinSetPresParam(ListBox^.HWindow,pp_FontNameSize,StrLen(Char200)+1,@Char200);
   TextSize := Entry^.GetTextLen+1;
   GetMem(Text,TextSize);
   Entry^.GetText(Text,TextSize);
   ListBox^.SetSelString(Text,lit_First);
   FreeMem(Text,TextSize);
   ListShowing := True;
   WinInvalidateRect(HWindow,nil,false);
   WinSetParent(ListBox^.HWindow,HWnd_Desktop,false);
   WinSetOwner(ListBox^.HWindow,HWindow);
   Point.X := 0;
   Point.Y := 0;
   WinMapWindowPoints(HWindow,HWnd_Desktop,Point,1);
   WinSetWindowPos(ListBox^.HWindow,0,0,0,100,ListHeight,swp_Size);
   if Point.Y-ListBox^.Attr.H < 0 then
   begin
    ScreenH := WinQuerySysValue(HWnd_Desktop,sv_cyScreen);
    if Point.Y+Attr.H+ListBox^.Attr.H <= ScreenH then
    begin
     WinSetWindowPos(ListBox^.HWindow,0,Point.X+1,Point.Y+Attr.H,Attr.W-4,ListBox^.Attr.H,swp_Show or swp_Move or swp_Size);
    end else WinSetWindowPos(ListBox^.HWindow,0,Point.X+1,Point.Y-ListBox^.Attr.H,Attr.W-4,ListBox^.Attr.H,swp_Show or swp_Move or swp_Size);
   end else WinSetWindowPos(ListBox^.HWindow,0,Point.X+1,Point.Y-ListBox^.Attr.H,Attr.W-4,ListBox^.Attr.H,swp_Show or swp_Move or swp_Size);
   WinFocusChange(HWnd_Desktop,ListBox^.HWindow,fc_NoLoseActive or fc_NoLoseSelection);
  end;
end;

Function TNewComboBox.HideList : Bool;
 begin
  HideList := True;
  if ListShowing then
  begin
   ListShowing := false;
   ListBox^.Visible := false;
   ListBox^.Hide;
   WinSetParent(ListBox^.HWindow,HWnd_Object,True);
   WinSetOwner(ListBox^.HWindow,HWnd_Desktop);
   WinInvalidateRect(HWindow,nil,false);
  end;
end;

Function TNewComboBox.IsListShowing : Bool;
 begin
  IsListShowing := ListShowing;
end;

Function TNewComboBox.GetFirstChar : SmallInt;
 begin
  GetFirstChar := Entry^.GetFirstChar;
end;

Function TNewComboBox.SetFirstChar(anOffset : SmallInt) : Bool;
 begin
  SetFirstChar := Entry^.SetFirstChar(anOffset);
end;

Procedure TNewComboBox.EnableReadOnly;
 begin
  SetReadOnly(True);
end;

Procedure TNewComboBox.DisableReadOnly;
 begin
  SetReadOnly(false);
end;

Function TNewComboBox.GetReadOnly : Bool;
 begin
  GetReadOnly := Entry^.GetReadOnly;
end;

Function TNewComboBox.SetReadOnly(aReadOnly : Bool) : Bool;
 begin
  SetReadOnly := Entry^.SetReadOnly(aReadOnly);
end;

Function TNewComboBox.IsModified : Bool;
 begin
  IsModified := Entry^.IsModified;
end;

Function TNewComboBox.GetText(aTextString : PChar;MaxChars : LongInt) : LongInt;
 begin
  GetText := Entry^.GetText(aTextString,MaxChars);
end;

Function TNewComboBox.SetText(aTextString : PChar) : Bool;
 begin
  SetText := Entry^.SetText(aTextString);
end;

Function TNewComboBox.GetTextLen : LongInt;
 begin
  GetTextLen := Entry^.GetTextLen;
end;

Procedure TNewComboBox.GetEditSel(var StartPos,EndPos : SmallInt);
 begin
  Entry^.GetSelection(StartPos,EndPos);
end;

Function TNewComboBox.SetEditSel(StartPos,EndPos : SmallInt) : Bool;
 begin
  SetEditSel := Entry^.SetSelection(StartPos,EndPos);
end;

Function TNewComboBox.SetTextLimit(aLimit : SmallInt) : Bool;
 begin
  SetTextLimit := Entry^.SetTextLimit(aLimit);
end;

Function TNewComboBox.SetInsertMode(SwitchOn : Bool) : Bool;
 begin
  SetInsertMode := Entry^.SetInsertMode(SwitchOn);
end;

Procedure TNewComboBox.GetSubText(aTextString : PChar;StartPos,EndPos : SmallInt);
 begin
  Entry^.GetSubText(aTextString,StartPos,EndPos);
end;

Function TNewComboBox.Clear : Bool;
 begin
  Clear := Entry^.Clear;
end;

Function TNewComboBox.Delete : Bool;
 begin
  Delete := Entry^.Delete;
end;

Function TNewComboBox.Copy : Bool;
 begin
  Copy := Entry^.Copy;
end;

Function TNewComboBox.Cut : Bool;
 begin
  Cut := Entry^.Cut;
end;

Function TNewComboBox.Paste : Bool;
 begin
  Paste := Entry^.Paste;
end;

Function TNewComboBox.IsValid(ReportError : Bool) : Bool;
 begin
  IsValid := Entry^.IsValid(ReportError);
end;

Procedure TNewComboBox.SetValidator(aValid : PValidator);
 begin
  Entry^.SetValidator(aValid);
end;

Function TNewComboBox.SelectAll : Bool;
 begin
  SelectAll := Entry^.SelectAll;
end;

Procedure TNewComboBox.SetAddPos(aPos : LongInt);
 begin
  ListBox^.SetAddPos(aPos);
end;

Function TNewComboBox.GetAddPos : LongInt;
 begin
  GetAddPos := ListBox^.GetAddPos;
end;

Function TNewComboBox.AddString(aString : PChar) : LongInt;
 begin
  AddString := ListBox^.AddString(aString);
end;

Function TNewComboBox.InsertString(aString : PChar;Index : SmallInt) : SmallInt;
 begin
  InsertString := ListBox^.InsertString(aString,Index);
end;

Function TNewComboBox.InsertMulti(Strings : Pointer;Count : LongInt;Index : SmallInt) : LongInt;
 begin
  InsertMulti := ListBox^.InsertMulti(Strings,Count,Index);
end;

Function TNewComboBox.DeleteString(Index : SmallInt) : SmallInt;
 begin
  DeleteString := ListBox^.DeleteString(Index);
end;

Function TNewComboBox.ClearList : Bool;
 begin
  ClearList := ListBox^.ClearList;
end;

Function TNewComboBox.GetCount : SmallInt;
 begin
  GetCount := ListBox^.GetCount;
end;

Function TNewComboBox.GetString(aString : PChar;Index,MaxChars : SmallInt) : SmallInt;
 begin
  GetString := ListBox^.GetString(aString,Index,MaxChars);
end;

Function TNewComboBox.SetString(aString : PChar;Index : SmallInt) : Bool;
 begin
  SetString := ListBox^.SetString(aString,Index);
end;

Function TNewComboBox.GetStringLen(Index : SmallInt) : SmallInt;
 begin
  GetStringLen := ListBox^.GetStringLen(Index);
end;

Function TNewComboBox.GetSelString(aString : PChar;MaxChars : SmallInt) : SmallInt;
 begin
  GetSelString := ListBox^.GetSelString(aString,MaxChars);
end;

Function TNewComboBox.SetSelString(aString : PChar;Index : SmallInt) : Bool;
 begin
  SetSelString := ListBox^.SetSelString(aString,Index);
end;

Function TNewComboBox.GetSelIndex : SmallInt;
 begin
  GetSelIndex := ListBox^.GetSelIndex;
end;

Function TNewComboBox.GetSelIndexAt(Index : SmallInt) : SmallInt;
 begin
  GetSelIndexAt := ListBox^.GetSelIndexAt(Index);
end;

Function TNewComboBox.SetSelIndex(Index : SmallInt) : Bool;
 begin
  SetSelIndex := ListBox^.SetSelIndex(Index);
end;

Function TNewComboBox.SearchString(aString : PChar;Index : SmallInt) : SmallInt;
 begin
  SearchString := ListBox^.SearchString(aString,Index);
end;

Function TNewComboBox.GetHandle(Index : SmallInt) : LongInt;
 begin
  GetHandle := ListBox^.GetHandle(Index);
end;

Function TNewComboBox.SetHandle(aHandle : LongInt;Index : SmallInt) : Bool;
 begin
  SetHandle := ListBox^.SetHandle(aHandle,Index);
end;

Function TNewComboBox.SetHeight(aHeight : LongInt) : Bool;
 begin
  SetHeight := ListBox^.SetHeight(aHeight);
end;

Function TNewComboBox.GetTopIndex : LongInt;
 begin
  GetTopIndex := ListBox^.GetTopIndex;
end;

Function TNewComboBox.SetTopIndex(Index : LongInt) : Bool;
 begin
  SetTopIndex := ListBox^.SetTopIndex(Index);
end;

Function TNewComboBox.SetWidth(Width : LongInt) : Bool;
 begin
  SetWidth := ListBox^.SetWidth(Width);
end;

Procedure TNewComboBox.EntryEnter;
 begin
  SendControl(cbn_Enter,0);
end;

Procedure TNewComboBox.EntryUp;
 var
  Text : PChar;
  TextSize : LongInt;
  Sel : LongInt;
  Count : LongInt;
 begin
  Count := ListBox^.GetCount;
  Entry^.Focus;
  if Count = 0 then Exit;
  TextSize := Entry^.GetTextLen+1;
  GetMem(Text,TextSize);
  Entry^.GetText(Text,TextSize);
  Sel := ListBox^.SearchString(Text,lit_First);
  FreeMem(Text,TextSize);
  if Sel = lit_None then
  begin
   ListBox^.SetSelIndex(0);
   TextSize := ListBox^.GetStringLen(0)+1;
   GetMem(Text,TextSize);
   ListBox^.GetString(Text,0,TextSize);
   Entry^.SetText(Text);
   Entry^.SelectAll;
   FreeMem(Text,TextSize);
  end else if Sel > 0 then
  begin
   Dec(Sel);
   ListBox^.SetSelIndex(Sel);
   TextSize := ListBox^.GetStringLen(Sel)+1;
   GetMem(Text,TextSize);
   ListBox^.GetString(Text,Sel,TextSize);
   Entry^.SetText(Text);
   Entry^.SelectAll;
   FreeMem(Text,TextSize);
  end;
end;

Procedure TNewComboBox.EntryDown;
 var
  Text : PChar;
  TextSize : LongInt;
  Sel : LongInt;
  Count : LongInt;
 begin
  Count := ListBox^.GetCount;
  Entry^.Focus;
  if Count = 0 then Exit;
  TextSize := Entry^.GetTextLen+1;
  GetMem(Text,TextSize);
  Entry^.GetText(Text,TextSize);
  Sel := ListBox^.SearchString(Text,lit_First);
  FreeMem(Text,TextSize);
  if Sel = lit_None then
  begin
   ListBox^.SetSelIndex(0);
   TextSize := ListBox^.GetStringLen(0)+1;
   GetMem(Text,TextSize);
   ListBox^.GetString(Text,0,TextSize);
   Entry^.SetText(Text);
   Entry^.SelectAll;
   FreeMem(Text,TextSize);
  end else if Sel < Count-1 then
  begin
   Inc(Sel);
   ListBox^.SetSelIndex(Sel);
   TextSize := ListBox^.GetStringLen(Sel)+1;
   GetMem(Text,TextSize);
   ListBox^.GetString(Text,Sel,TextSize);
   Entry^.SetText(Text);
   Entry^.SelectAll;
   FreeMem(Text,TextSize);
  end;
end;

Procedure TNewComboBox.EntryPageUp;
 var
  Text : PChar;
  TextSize : LongInt;
  Count : LongInt;
 begin
  Count := ListBox^.GetCount;
  Entry^.Focus;
  if (Count = 0) or (ListBox^.GetSelIndex = 0) then Exit;
  ListBox^.SetSelIndex(0);
  TextSize := ListBox^.GetStringLen(0)+1;
  GetMem(Text,TextSize);
  ListBox^.GetString(Text,0,TextSize);
  Entry^.SetText(Text);
  Entry^.SelectAll;
  FreeMem(Text,TextSize);
end;

Procedure TNewComboBox.EntryPageDown;
 var
  Text : PChar;
  TextSize : LongInt;
  Count : LongInt;
 begin
  Count := ListBox^.GetCount;
  Entry^.Focus;
  if (Count = 0) or (ListBox^.GetSelIndex = Count-1) then Exit;
  ListBox^.SetSelIndex(Count-1);
  TextSize := ListBox^.GetStringLen(Count-1)+1;
  GetMem(Text,TextSize);
  ListBox^.GetString(Text,Count-1,TextSize);
  Entry^.SetText(Text);
  Entry^.SelectAll;
  FreeMem(Text,TextSize);
end;

Procedure TNewComboBox.ListKillFocus;
 begin
  if not InBtn1Down then
  begin
   HideList;
   Entry^.Focus;
  end;
end;

Procedure TNewComboBox.SizeChanged(OldW,OldH : LongInt);
 begin
  inherited SizeChanged(OldW,OldH);
  if SetupWindowDone then
  begin
   WinSetWindowPos(Entry^.HWindow,0,Entry^.Attr.X,Entry^.Attr.Y,Entry^.Attr.W+Attr.W-OldW,Entry^.Attr.H+Attr.H-OldH,swp_Move or swp_Size);
  end;
end;

Procedure TNewComboBox.IDEntry(var Msg : TMessage);
 begin
end;

Procedure TNewComboBox.IDListBox(var Msg : TMessage);
 Procedure CloseList;
  var
   Sel : LongInt;
   Text : PChar;
   TextSize : LongInt;
  begin
   if ListShowing then
   begin
    HideList;
    Entry^.Focus;
    Sel := ListBox^.GetSelIndex;
    if Sel <> lit_None then
    begin
     TextSize := ListBox^.GetStringLen(Sel)+1;
     GetMem(Text,TextSize);
     ListBox^.GetString(Text,Sel,TextSize);
     Entry^.SetText(Text);
     FreeMem(Text,TextSize);
     SendControl(cbn_Enter,0);
    end;
   end;
 end;
 begin
  Case Msg.Param1Hi of
   ln_Enter: CloseList;
   ln_Select: CloseList;
  end;
end;

Procedure TNewComboBox.WMButton1Down(var Msg : TMessage);
 var
  Point : PointL;
 begin
  InBtn1Down := True;
  DefWndProc(Msg);
  InBtn1Down := false;
  if LBtnDown then Exit;
  Point.X := SmallInt(Points(Msg.Param1).X);
  Point.Y := SmallInt(Points(Msg.Param1).Y);
  if (not ListShowing) and (Point.Y >= 2) and (Point.Y <= Attr.H-2) and (Point.X <= Attr.W-2) and (Point.X >= Attr.W-2-2-DownSize.X-2) then
  begin
   ShowList;
  end else
  begin
   LBtnDown := True;
   WinSetCapture(HWnd_Desktop,HWindow);
  end;
end;

Procedure TNewComboBox.WMButton1Up(var Msg : TMessage);
 var
  Point : PointL;
 begin
  DefWndProc(Msg);
  if LBtnDown then
  begin
   LBtnDown := false;
   WinSetCapture(HWnd_Desktop,0);
   Point.X := SmallInt(Points(Msg.Param1).X);
   Point.Y := SmallInt(Points(Msg.Param1).Y);
   if ListShowing and (Point.Y >= 2) and (Point.Y <= Attr.H-2) and (Point.X <= Attr.W-2) and (Point.X >= Attr.W-2-2-DownSize.X-2) then
   begin
    HideList;
    Entry^.Focus;
   end else if ListShowing then WinFocusChange(HWnd_Desktop,ListBox^.HWindow,fc_NoLoseActive or fc_NoLoseSelection);
  end;
end;

Procedure TNewComboBox.WMButton1DblClk(var Msg : TMessage);
 var
  Point : PointL;
 begin
  DefWndProc(Msg);
  Point.X := SmallInt(Points(Msg.Param1).X);
  Point.Y := SmallInt(Points(Msg.Param1).Y);
  if (Point.Y >= 2) and (Point.Y <= Attr.H-2) and (Point.X <= Attr.W-2) and (Point.X >= Attr.W-2-2-DownSize.X-2) then
  begin
   if ListShowing then
   begin
    HideList;
    Entry^.Focus;
   end else ShowList;
  end;
end;

{ TSlider }

Constructor TSlider.Init(aParent : PWindowsObject;anID : LongInt;X,Y,W,H,Increments,Spacing : LongInt;Scale1,IsHSlider : Bool);
 begin
  inherited Init(aParent,anID,nil,X,Y,W,H);
  if IsHSlider then Attr.Style := Attr.Style or sls_Horizontal or ws_TabStop
  else Attr.Style := Attr.Style or sls_Vertical or ws_TabStop;
  FillChar(Data,SizeOf(Data),0);
  Data.cbSize := SizeOf(SldcData);
  if Scale1 then
  begin
   Attr.Style := Attr.Style or sls_PrimaryScale1;
   with Data do
   begin
    usScale1Increments := Increments;
    usScale1Spacing := Spacing;
   end;
  end else
  begin
   Attr.Style := Attr.Style or sls_PrimaryScale2;
   with data do
   begin
    usScale2Increments := Increments;
    usScale2Spacing := Spacing;
   end;
  end;
  Attr.Data := @Data;
end;

Constructor TSlider.Load(var S : TStream);
 begin
  inherited Load(S);
  S.Read(Data,SizeOf(Data));
  Attr.Data := @Data;
end;

Procedure TSlider.Store(var S : TStream);
 begin
  inherited Store(S);
  S.Write(Data,SizeOf(Data));
end;

Function TSlider.GetClassName : PChar;
 begin
  GetClassName := wc_Slider;
end;

Function TSlider.AddDetent(aPos : SmallWord) : LongInt;
 begin
  AddDetent := WinSendMsg(HWindow,slm_AddDetent,aPos,0);
end;

Function TSlider.RemoveDetent(ID : LongInt) : Bool;
 begin
  RemoveDetent := WinSendMsg(HWindow,slm_RemoveDetent,ID,0) = 1;
end;

Procedure TSlider.GetDetentPos(ID : LongInt;var aPos,aLocation : SmallWord);
 var
  x : MResult;
 begin
  x := WinSendMsg(HWindow,slm_QueryDetentPos,ID,0);
  aPos := Short1FromMR(x);
  aLocation := Short2FromMR(x);
end;

Function TSlider.GetScaleText(aLocation,aTextLen : SmallWord;Text : PChar) : SmallInt;
 begin
  GetScaleText := WinSendMsg(HWindow,slm_QueryScaleText,mpFrom2Short(aLocation,aTextLen),LongInt(Text));
end;

Function TSlider.SetScaleText(aLocation : SmallWord;Text : PChar) : Bool;
 begin
  SetScaleText := WinSendMsg(HWindow,slm_SetScaleText,aLocation,LongInt(Text)) = 1;
end;

Function TSlider.GetSliderInfo(aType,aFormat : SmallWord) : LongInt;
 begin
  GetSliderInfo := WinSendMsg(HWindow,slm_QuerySliderInfo,mpFrom2Short(aType,aFormat),0);
end;

Function TSlider.SetSliderInfo(aType,aFormat : SmallWord;aValue : LongInt) : Bool;
 begin
  SetSliderInfo := WinSendMsg(HWindow,slm_SetSliderInfo,mpFrom2Short(aType,aFormat),aValue) = 1;
end;

Procedure TSlider.GetTickPos(aLocation : SmallWord;var aX,aY : SmallWord);
 var
  x : MResult;
 begin
  x := WinSendMsg(HWindow,slm_QueryTickPos,aLocation,0);
  aX := Short1FromMR(x);
  aY := Short2FromMR(x);
end;

Function TSlider.GetTickSize(aLocation : SmallWord) : SmallWord;
 begin
  GetTickSize := WinSendMsg(HWindow,slm_QueryTickSize,aLocation,0);
end;

Function TSlider.SetTickSize(aLocation,aSize : SmallWord) : Bool;
 begin
  SetTickSize := WinSendMsg(HWindow,slm_SetTickSize,mpFrom2Short(aLocation,aSize),0) = 1;
end;

{ TScrollBar }

Constructor TScrollBar.Init(aParent : PWindowsObject;anID : LongInt;X,Y,W,H : LongInt;IsHScrollBar : Bool);
 begin
  inherited Init(aParent,anID,nil,X,Y,W,H);
  LineMagnitude := 1;
  PageMagnitude := 10;
  if IsHScrollBar then
  begin
   Attr.Style := Attr.Style or sbs_Horz or ws_TabStop;
   if Attr.H = 0 then Attr.H := WinQuerySysValue(HWnd_Desktop,sv_CYHScroll);
  end else
  begin
   Attr.Style := Attr.Style or sbs_Vert or ws_TabStop;
   if Attr.W = 0 then Attr.W := WinQuerySysValue(HWnd_Desktop,sv_CXVScroll);
  end;
end;

Constructor TScrollBar.InitResource(aParent : PWindowsObject;ResourceID : LongInt);
 begin
  inherited InitResource(aParent,ResourceID);
  LineMagnitude := 1;
  PageMagnitude := 10;
end;

Constructor TScrollBar.Load(var S : TStream);
 begin
  inherited Load(S);
  S.Read(LineMagnitude,SizeOf(LineMagnitude));
  S.Read(PageMagnitude,SizeOf(PageMagnitude));
end;

Procedure TScrollBar.Store(var S : TStream);
 begin
  inherited Store(S);
  S.Write(LineMagnitude,SizeOf(LineMagnitude));
  S.Write(PageMagnitude,SizeOf(PageMagnitude));
end;

Procedure TScrollBar.SetupWindow;
 begin
  inherited SetupWindow;
  SetRange(0,100);
end;

Function TScrollBar.GetClassName : PChar;
 begin
  GetClassName := wc_ScrollBar;
end;

Procedure TScrollBar.GetRange(var LoVal,HiVal : SmallInt);
 var
  x : LongInt;
 begin
  x := WinSendMsg(HWindow,sbm_QueryRange,0,0);
  LoVal := Short1FromMR(x);
  HiVal := Short2FromMR(x);
end;

Function TScrollBar.GetPosition : SmallInt;
 begin
  GetPosition := WinSendMsg(HWindow,sbm_QueryPos,0,0);
end;

Function TScrollBar.SetRange(LoVal,HiVal : SmallInt) : Bool;
 begin
  SetRange := WinSendMsg(HWindow,sbm_SetScrollBar,GetPosition,mpFrom2Short(LoVal,HiVal)) = 1;
end;

Procedure TScrollBar.SetPositionCall(ThumbPos : LongInt);
 begin
end;

Function TScrollBar.SetPosition(ThumbPos : SmallInt) : Bool;
 var
  Res : Bool;
  MinVal,MaxVal : LongInt;
 begin
  Res := WinSendMsg(HWindow,sbm_SetPos,ThumbPos,0) = 1;
  if Res then SetPositionCall(GetPosition);
  SetPosition := Res;
end;

//prevent exception ERangeError
Function mpFrom2ShortInt(s1,s2 : SmallInt) : MParam; inline;
 begin
  mpFrom2ShortInt := s1 or (s2 shl 16);
end;

Function TScrollBar.SetThumb(aVisible,anEntire : SmallInt) : Bool;
 begin
  SetThumb := WinSendMsg(HWindow,sbm_SetThumbSize,mpFrom2ShortInt(aVisible,anEntire),0) = 1;
end;

Function TScrollBar.DeltaPos(Delta : SmallInt) : SmallInt;
 begin
  if Delta <> 0 then SetPosition(GetPosition+Delta);
  DeltaPos := GetPosition;
end;

Function TScrollBar.GetLineMagnitude : SmallInt;
 begin
  GetLineMagnitude := LineMagnitude;
end;

Procedure TScrollBar.SetLineMagnitude(aLineMagnitude : SmallInt);
 begin
  LineMagnitude := aLineMagnitude;
end;

Function TScrollBar.GetPageMagnitude : SmallInt;
 begin
  GetPageMagnitude := PageMagnitude;
end;

Procedure TScrollBar.SetPageMagnitude(aPageMagnitude : SmallInt);
 begin
  PageMagnitude := aPageMagnitude;
end;

Function TScrollBar.Transfer(DataPtr : Pointer;TransferFlag : LongInt) : LongInt;
 var
  LoVal,HiVal,Pos : SmallInt;
  NewPtr : Pointer;
 begin
  NewPtr := DataPtr;
  Case TransferFlag of
   tf_GetData: begin
                GetRange(LoVal,HiVal);
                Pos := GetPosition;
                Move(LoVal,NewPtr^,SizeOf(SmallInt));
                Inc(LongInt(NewPtr),SizeOf(SmallInt));
                Move(HiVal,NewPtr^,SizeOf(SmallInt));
                Inc(LongInt(NewPtr),SizeOf(SmallInt));
                Move(Pos,NewPtr^,SizeOf(SmallInt));
               end;
   tf_SetData: begin
                LoVal := SmallInt(NewPtr^);
                Inc(LongInt(NewPtr),SizeOf(SmallInt));
                HiVal := SmallInt(NewPtr^);
                Inc(LongInt(NewPtr),SizeOf(SmallInt));
                Pos := SmallInt(NewPtr^);
                SetRange(LoVal,HiVal);
                SetPosition(Pos);
               end;
  end;
  Transfer := (SizeOf(SmallInt)*3);
end;

Procedure TScrollBar.SBLineUp(var Msg : TMessage);
 begin
  DeltaPos(0-LineMagnitude);
  DefNotificationProc(Msg);
end;

Procedure TScrollBar.SBLineDown(var Msg : TMessage);
 begin
  DeltaPos(LineMagnitude);
  DefNotificationProc(Msg);
end;

Procedure TScrollBar.SBPageUp(var Msg : TMessage);
 begin
  DeltaPos(0-PageMagnitude);
  DefNotificationProc(Msg);
end;

Procedure TScrollBar.SBPageDown(var Msg : TMessage);
 begin
  DeltaPos(PageMagnitude);
  DefNotificationProc(Msg);
end;

Procedure TScrollBar.SBSliderTrack(var Msg : TMessage);
 begin
  SetPosition(Msg.Param2Lo);
  DefNotificationProc(Msg);
end;

Procedure TScrollBar.SBSliderPosition(var Msg : TMessage);
 begin
  SetPosition(Msg.Param2Lo);
  DefNotificationProc(Msg);
end;

Procedure TScrollBar.SBEndScroll(var Msg : TMessage);
 begin
end;

{ TNewSlider }

Constructor TNewSlider.Init(aParent : PWindowsObject;anID : LongInt;X,Y,W,H : LongInt;IsHScrollBar : Bool);
 begin
  inherited Init(aParent,anID,X,Y,W,H,IsHScrollBar);
  Attr.Style := Attr.Style or ws_TabStop;
  Horizontal := IsHScrollBar;
  ColorMode := clrm_GreenL;
  DrawFrame := True;
  NewStyle := false;
  Invert := True;
  BtnDown := 0;
  Visible := 0;
  Entire := 0;
  Position := 0;
  LoValue := 0;
  HiValue := 100;
  SwitchSide := false;
end;

Constructor TNewSlider.InitResource(aParent : PWindowsObject;ResourceID : LongInt;IsHScrollBar : Bool);
 begin
  inherited InitResource(aParent,ResourceID);
  Horizontal := IsHScrollBar;
  ColorMode := clrm_GreenL;
  DrawFrame := True;
  NewStyle := false;
  Invert := True;
  BtnDown := 0;
  Visible := 0;
  Entire := 0;
  Position := 0;
  LoValue := 0;
  HiValue := 100;
  SwitchSide := false;
end;

Function TNewSlider.GetNewStyle : Bool;
 begin
  GetNewStyle := NewStyle;
end;

Function TNewSlider.SetNewStyle(SwitchOn : Bool) : Bool;
 begin
  SetNewStyle := NewStyle;
  if NewStyle <> SwitchOn then if SwitchOn then EnableNewStyle else DisableNewStyle;
end;

Procedure TNewSlider.EnableNewStyle;
 begin
  if not NewStyle then
  begin
   NewStyle := True;
   if HWindow <> 0 then
   begin
    inherited GetRange(LoValue,HiValue);
    Position := inherited GetPosition;
    if HWindow <> 0 then WinInvalidateRect(HWindow,nil,false);
   end;
  end;
end;

Procedure TNewSlider.DisableNewStyle;
 begin
  if NewStyle then
  begin
   NewStyle := false;
   if HWindow <> 0 then
   begin
    inherited SetRange(LoValue,HiValue);
    inherited SetPosition(Position);
    if (Entire <> 0) or (Visible <> 0) then SetThumb(Visible,Entire);
    WinInvalidateRect(HWindow,nil,false);
   end;
  end;
end;

Procedure TNewSlider.EnableSwitchSide;
 begin
  if not SwitchSide then
  begin
   SwitchSide := True;
   if (HWindow <> 0) and NewStyle then WinInvalidateRect(HWindow,nil,True);
  end;
end;

Procedure TNewSlider.DisableSwitchSide;
 begin
  if SwitchSide then
  begin
   SwitchSide := false;
   if (HWindow <> 0) and NewStyle then WinInvalidateRect(HWindow,nil,True);
  end;
end;

Function TNewSlider.GetSwitchSide : Bool;
 begin
  GetSwitchSide := SwitchSide;
end;

Function TNewSlider.SetSwitchSide(SwitchOn : Bool) : Bool;
 begin
  SetSwitchSide := SwitchSide;
  if SwitchSide <> SwitchOn then if SwitchOn then EnableSwitchSide else DisableSwitchSide;
end;

Function TNewSlider.GetColorMode : LongInt;
 begin
  GetColorMode := ColorMode;
end;

Function TNewSlider.SetColorMode(aColorMode : LongInt) : LongInt;
 begin
  SetColorMode := ColorMode;
  if ColorMode <> aColorMode then
  begin
   ColorMode := aColorMode;
   if (HWindow <> 0) and NewStyle then WinInvalidateRect(HWindow,nil,false);
  end;
end;

Function TNewSlider.GetDrawFrame : Bool;
 begin
  GetDrawFrame := DrawFrame;
end;

Function TNewSlider.SetDrawFrame(SwitchOn : Bool) : Bool;
 begin
  SetDrawFrame := DrawFrame;
  if DrawFrame <> SwitchOn then
  begin
   DrawFrame := SwitchOn;
   if (HWindow <> 0) and NewStyle then WinInvalidateRect(HWindow,nil,false);
  end;
end;

Procedure TNewSlider.GetRange(var LoVal,HiVal : SmallInt);
 begin
  if NewStyle then
  begin
   LoVal := LoValue;
   HiVal := HiValue;
  end else inherited GetRange(LoVal,HiVal);
end;

Function TNewSlider.GetPosition : SmallInt;
 begin
  if NewStyle then GetPosition := Position else GetPosition := inherited GetPosition;
end;

Function TNewSlider.SetRange(LoVal,HiVal : SmallInt) : Bool;
 begin
  if NewStyle then
  begin
   if (LoValue <> LoVal) or (HiValue <> HiVal) then
   begin
    LoValue := LoVal;
    HiValue := HiVal;
    if Position < LoValue then Position := LoValue;
    if Position > HiValue then Position := HiValue;
    WinInvalidateRect(HWindow,nil,false);
   end;
   SetRange := True;
  end else SetRange := inherited SetRange(LoVal,HiVal);
end;

Function TNewSlider.SetPosition(ThumbPos : SmallInt) : Bool;
 begin
  if NewStyle then
  begin
   if ThumbPos < LoValue then ThumbPos := LoValue;
   if ThumbPos > HiValue then ThumbPos := HiValue;
   SetPosition := True;
   if Position <> ThumbPos then
   begin
    UpdatePosition(Position,ThumbPos);
    Position := ThumbPos;
    SetPositionCall(Position);
   end;
  end else SetPosition := inherited SetPosition(ThumbPos);
end;

Function TNewSlider.SetThumb(aVisible,anEntire : SmallInt) : Bool;
 begin
  Visible := aVisible;
  Entire := anEntire;
  if not NewStyle then SetThumb := inherited SetThumb(aVisible,anEntire) else SetThumb := True;
end;

Procedure TNewSlider.InitColor(PS : HPS;var Color : LongInt);
 begin
  Case ColorMode of
   clrm_Green,clrm_GYR,clrm_GBRY: Color := clr_Green;
   clrm_Red: Color := clr_Red;
   clrm_Blue: Color := clr_Blue;
   clrm_White: Color := clr_White;
   clrm_Pink: Color := clr_Pink;
   clrm_Cyan: Color := clr_Cyan;
   clrm_Yellow: Color := clr_Yellow;
   clrm_DarkGray: Color := clr_DarkGray;
   clrm_DarkBlue: Color := clr_DarkBlue;
   clrm_DarkRed: Color := clr_DarkRed;
   clrm_DarkPink: Color := clr_DarkPink;
   clrm_DarkGreen: Color := clr_DarkGreen;
   clrm_DarkCyan: Color := clr_DarkCyan;
   clrm_Brown: Color := clr_Brown;
   clrm_PaleGray: Color := clr_PaleGray;
   clrm_GreenL,clrm_GreenR,clrm_GreenM1,clrm_GreenM2,
   clrm_RedL,clrm_RedR,clrm_RedM1,clrm_RedM2,
   clrm_BlueL,clrm_BlueR,clrm_BlueM1,clrm_BlueM2,
   clrm_CyanL,clrm_CyanR,clrm_CyanM1,clrm_CyanM2,
   clrm_PinkL,clrm_PinkR,clrm_PinkM1,clrm_PinkM2,
   clrm_YellowL,clrm_YellowR,clrm_YellowM1,clrm_YellowM2,
   clrm_WhiteL,clrm_WhiteR,clrm_WhiteM1,clrm_WhiteM2:
     begin
      GpiCreateLogColorTable(PS,lcol_PureColor,lcolf_RGB,0,0,nil);
      Color := 0;
     end;
  end;
end;

Procedure TNewSlider.GetRectWColor(Rect : RectL;var Color : LongInt);
 var
  ClrPos : LongInt;
 begin
  Case ColorMode of
   clrm_GYR: if Rect.xRight > Trunc(Attr.W /3*2) then Color := clr_Red
             else if Rect.xRight > Trunc(Attr.W /3) then Color := clr_Yellow;
   clrm_GBRY: if Rect.xRight > Trunc(Attr.W /4*3) then Color := clr_Yellow
              else if Rect.xRight > Trunc(Attr.W /4*2) then Color := clr_Red
              else if Rect.xRight > Trunc(Attr.W /4) then Color := clr_Blue;
   clrm_GreenL: RGB2(Color).bGreen := 255-Trunc(1.5*Rect.xLeft*100/Attr.W);
   clrm_GreenR: RGB2(Color).bGreen := 105+Trunc(1.5*Rect.xLeft*100/Attr.W);
   clrm_GreenM1: begin
                  ClrPos := Trunc(3*Rect.xLeft*100/Attr.W);
                  if ClrPos < 150 then RGB2(Color).bGreen := 255-ClrPos else
                  begin
                   Dec(ClrPos,150);
                   RGB2(Color).bGreen := 105+ClrPos;
                  end;
                 end;
   clrm_GreenM2: begin
                  ClrPos := Trunc(3*Rect.xLeft*100/Attr.W);
                  if ClrPos < 150 then RGB2(Color).bGreen := 105+ClrPos else
                  begin
                   Dec(ClrPos,150);
                   RGB2(Color).bGreen := 255-ClrPos;
                  end;
                 end;
   clrm_RedL: RGB2(Color).bRed := 255-Trunc(1.5*Rect.xLeft*100/Attr.W);
   clrm_RedR: RGB2(Color).bRed := 105+Trunc(1.5*Rect.xLeft*100/Attr.W);
   clrm_RedM1: begin
                ClrPos := Trunc(3*Rect.xLeft*100/Attr.W);
                if ClrPos < 150 then RGB2(Color).bRed := 255-ClrPos else
                begin
                 Dec(ClrPos,150);
                 RGB2(Color).bRed := 105+ClrPos;
                end;
               end;
   clrm_RedM2: begin
                ClrPos := Trunc(3*Rect.xLeft*100/Attr.W);
                if ClrPos < 150 then RGB2(Color).bRed := 105+ClrPos else
                begin
                 Dec(ClrPos,150);
                 RGB2(Color).bRed := 255-ClrPos;
                end;
               end;
   clrm_BlueL: RGB2(Color).bBlue := 255-Trunc(1.5*Rect.xLeft*100/Attr.W);
   clrm_BlueR: RGB2(Color).bBlue := 105+Trunc(1.5*Rect.xLeft*100/Attr.W);
   clrm_BlueM1: begin
                 ClrPos := Trunc(3*Rect.xLeft*100/Attr.W);
                 if ClrPos < 150 then RGB2(Color).bBlue := 255-ClrPos else
                 begin
                  Dec(ClrPos,150);
                  RGB2(Color).bBlue := 105+ClrPos;
                 end;
                end;
   clrm_BlueM2: begin
                 ClrPos := Trunc(3*Rect.xLeft*100/Attr.W);
                 if ClrPos < 150 then RGB2(Color).bBlue := 105+ClrPos else
                 begin
                  Dec(ClrPos,150);
                  RGB2(Color).bBlue := 255-ClrPos;
                 end;
                end;
   clrm_CyanL: begin
                RGB2(Color).bGreen := 255-Trunc(1.5*Rect.xLeft*100/Attr.W);
                RGB2(Color).bBlue := RGB2(Color).bGreen;
               end;
   clrm_CyanR: begin
                RGB2(Color).bGreen := 105+Trunc(1.5*Rect.xLeft*100/Attr.W);
                RGB2(Color).bBlue := RGB2(Color).bGreen;
               end;
   clrm_CyanM1: begin
                 ClrPos := Trunc(3*Rect.xLeft*100/Attr.W);
                 if ClrPos < 150 then
                 begin
                  RGB2(Color).bBlue := 255-ClrPos;
                  RGB2(Color).bGreen := RGB2(Color).bBlue;
                 end else
                 begin
                  Dec(ClrPos,150);
                  RGB2(Color).bBlue := 105+ClrPos;
                  RGB2(Color).bGreen := RGB2(Color).bBlue;
                 end;
                end;
   clrm_CyanM2: begin
                 ClrPos := Trunc(3*Rect.xLeft*100/Attr.W);
                 if ClrPos < 150 then
                 begin
                  RGB2(Color).bBlue := 105+ClrPos;
                  RGB2(Color).bGreen := RGB2(Color).bBlue;
                 end else
                 begin
                  Dec(ClrPos,150);
                  RGB2(Color).bBlue := 255-ClrPos;
                  RGB2(Color).bGreen := RGB2(Color).bBlue;
                 end;
                end;
   clrm_PinkL: begin
                RGB2(Color).bBlue := 255-Trunc(1.5*Rect.xLeft*100/Attr.W);
                RGB2(Color).bRed := RGB2(Color).bBlue;
               end;
   clrm_PinkR: begin
                RGB2(Color).bBlue := 105+Trunc(1.5*Rect.xLeft*100/Attr.W);
                RGB2(Color).bRed := RGB2(Color).bBlue;
               end;
   clrm_PinkM1: begin
                 ClrPos := Trunc(3*Rect.xLeft*100/Attr.W);
                 if ClrPos < 150 then
                 begin
                  RGB2(Color).bBlue := 255-ClrPos;
                  RGB2(Color).bRed := RGB2(Color).bBlue;
                 end else
                 begin
                  Dec(ClrPos,150);
                  RGB2(Color).bBlue := 105+ClrPos;
                  RGB2(Color).bRed := RGB2(Color).bBlue;
                 end;
                end;
   clrm_PinkM2: begin
                 ClrPos := Trunc(3*Rect.xLeft*100/Attr.W);
                 if ClrPos < 150 then
                 begin
                  RGB2(Color).bBlue := 105+ClrPos;
                  RGB2(Color).bRed := RGB2(Color).bBlue;
                 end else
                 begin
                  Dec(ClrPos,150);
                  RGB2(Color).bBlue := 255-ClrPos;
                  RGB2(Color).bRed := RGB2(Color).bBlue;
                 end;
                end;
   clrm_YellowL: begin
                  RGB2(Color).bGreen := 255-Trunc(1.5*Rect.xLeft*100/Attr.W);
                  RGB2(Color).bRed := RGB2(Color).bGreen;
                 end;
   clrm_YellowR: begin
                  RGB2(Color).bGreen := 105+Trunc(1.5*Rect.xLeft*100/Attr.W);
                  RGB2(Color).bRed := RGB2(Color).bGreen;
                 end;
   clrm_YellowM1: begin
                   ClrPos := Trunc(3*Rect.xLeft*100/Attr.W);
                   if ClrPos < 150 then
                   begin
                    RGB2(Color).bRed := 255-ClrPos;
                    RGB2(Color).bGreen := RGB2(Color).bRed;
                   end else
                   begin
                    Dec(ClrPos,150);
                    RGB2(Color).bRed := 105+ClrPos;
                    RGB2(Color).bGreen := RGB2(Color).bRed;
                   end;
                  end;
   clrm_YellowM2: begin
                   ClrPos := Trunc(3*Rect.xLeft*100/Attr.W);
                   if ClrPos < 150 then
                   begin
                    RGB2(Color).bRed := 105+ClrPos;
                    RGB2(Color).bGreen := RGB2(Color).bRed;
                   end else
                   begin
                    Dec(ClrPos,150);
                    RGB2(Color).bRed := 255-ClrPos;
                    RGB2(Color).bGreen := RGB2(Color).bRed;
                   end;
                  end;
   clrm_WhiteL: begin
                  RGB2(Color).bGreen := 255-Trunc(1.5*Rect.xLeft*100/Attr.W);
                  RGB2(Color).bRed := RGB2(Color).bGreen;
                  RGB2(Color).bBlue := RGB2(Color).bGreen;
                 end;
   clrm_WhiteR: begin
                 RGB2(Color).bGreen := 105+Trunc(1.5*Rect.xLeft*100/Attr.W);
                 RGB2(Color).bRed := RGB2(Color).bGreen;
                 RGB2(Color).bBlue := RGB2(Color).bGreen;
                end;
   clrm_WhiteM1: begin
                  ClrPos := Trunc(3*Rect.xLeft*100/Attr.W);
                  if ClrPos < 150 then
                  begin
                   RGB2(Color).bRed := 255-ClrPos;
                   RGB2(Color).bGreen := RGB2(Color).bRed;
                   RGB2(Color).bBlue := RGB2(Color).bRed;
                  end else
                  begin
                   Dec(ClrPos,150);
                   RGB2(Color).bRed := 105+ClrPos;
                   RGB2(Color).bGreen := RGB2(Color).bRed;
                   RGB2(Color).bBlue := RGB2(Color).bRed;
                  end;
                 end;
   clrm_WhiteM2: begin
                  ClrPos := Trunc(3*Rect.xLeft*100/Attr.W);
                  if ClrPos < 150 then
                  begin
                   RGB2(Color).bRed := 105+ClrPos;
                   RGB2(Color).bGreen := RGB2(Color).bRed;
                   RGB2(Color).bBlue := RGB2(Color).bRed;
                  end else
                  begin
                   Dec(ClrPos,150);
                   RGB2(Color).bRed := 255-ClrPos;
                   RGB2(Color).bGreen := RGB2(Color).bRed;
                   RGB2(Color).bBlue := RGB2(Color).bRed;
                  end;
                 end;
  end;
end;

Procedure TNewSlider.GetRectHColor(Rect : RectL;var Color : LongInt);
 var
  ClrPos : LongInt;
 begin
  Case ColorMode of
   clrm_GYR: if Rect.yTop > Trunc(Attr.H /3*2) then Color := clr_Red
             else if Rect.yTop > Trunc(Attr.H /3) then Color := clr_Yellow;
   clrm_GBRY: if Rect.yTop > Trunc(Attr.H /4*3) then Color := clr_Yellow
              else if Rect.yTop > Trunc(Attr.H /4*2) then Color := clr_Red
              else if Rect.yTop > Trunc(Attr.H /4) then Color := clr_Blue;
   clrm_GreenL: RGB2(Color).bGreen := 255-Trunc(1.5*Rect.yBottom*100/Attr.H);
   clrm_GreenR: RGB2(Color).bGreen := 105+Trunc(1.5*Rect.yBottom*100/Attr.H);
   clrm_GreenM1: begin
                  ClrPos := Trunc(3*Rect.yBottom*100/Attr.H);
                  if ClrPos < 150 then RGB(Color).bGreen := 255-ClrPos else
                  begin
                   Dec(ClrPos,150);
                   RGB(Color).bGreen := 105+ClrPos;
                  end;
                 end;
   clrm_GreenM2: begin
                  ClrPos := Trunc(3*Rect.yBottom*100/Attr.H);
                  if ClrPos < 150 then RGB(Color).bGreen := 105+ClrPos else
                  begin
                   Dec(ClrPos,150);
                   RGB(Color).bGreen := 255-ClrPos;
                  end;
                 end;
   clrm_RedL: RGB2(Color).bRed := 255-Trunc(1.5*Rect.yBottom*100/Attr.H);
   clrm_RedR: RGB2(Color).bRed := 105+Trunc(1.5*Rect.yBottom*100/Attr.H);
   clrm_RedM1: begin
                ClrPos := Trunc(3*Rect.yBottom*100/Attr.H);
                if ClrPos < 150 then RGB(Color).bRed := 255-ClrPos else
                begin
                 Dec(ClrPos,150);
                 RGB(Color).bRed := 105+ClrPos;
                end;
               end;
   clrm_RedM2: begin
                ClrPos := Trunc(3*Rect.yBottom*100/Attr.H);
                if ClrPos < 150 then RGB(Color).bRed := 105+ClrPos else
                begin
                 Dec(ClrPos,150);
                 RGB(Color).bRed := 255-ClrPos;
                end;
               end;
   clrm_BlueL: RGB2(Color).bBlue := 255-Trunc(1.5*Rect.yBottom*100/Attr.H);
   clrm_BlueR: RGB2(Color).bBlue := 105+Trunc(1.5*Rect.yBottom*100/Attr.H);
   clrm_BlueM1: begin
                 ClrPos := Trunc(3*Rect.yBottom*100/Attr.H);
                 if ClrPos < 150 then RGB(Color).bBlue := 255-ClrPos else
                 begin
                  Dec(ClrPos,150);
                  RGB(Color).bBlue := 105+ClrPos;
                 end;
                end;
   clrm_BlueM2: begin
                 ClrPos := Trunc(3*Rect.yBottom*100/Attr.H);
                 if ClrPos < 150 then RGB(Color).bBlue := 105+ClrPos else
                 begin
                  Dec(ClrPos,150);
                  RGB(Color).bBlue := 255-ClrPos;
                 end;
                end;
   clrm_CyanL: begin
                RGB2(Color).bGreen := 255-Trunc(1.5*Rect.yBottom*100/Attr.H);
                RGB2(Color).bBlue := RGB2(Color).bGreen;
               end;
   clrm_CyanR: begin
                RGB2(Color).bGreen := 105+Trunc(1.5*Rect.yBottom*100/Attr.H);
                RGB2(Color).bBlue := RGB2(Color).bGreen;
               end;
   clrm_CyanM1: begin
                 ClrPos := Trunc(3*Rect.yBottom*100/Attr.H);
                 if ClrPos < 150 then
                 begin
                  RGB2(Color).bBlue := 255-ClrPos;
                  RGB2(Color).bGreen := RGB2(Color).bBlue;
                 end else
                 begin
                  Dec(ClrPos,150);
                  RGB2(Color).bBlue := 105+ClrPos;
                  RGB2(Color).bGreen := RGB2(Color).bBlue;
                 end;
                end;
   clrm_CyanM2: begin
                 ClrPos := Trunc(3*Rect.yBottom*100/Attr.H);
                 if ClrPos < 150 then
                 begin
                  RGB2(Color).bBlue := 105+ClrPos;
                  RGB2(Color).bGreen := RGB2(Color).bBlue;
                 end else
                 begin
                  Dec(ClrPos,150);
                  RGB2(Color).bBlue := 255-ClrPos;
                  RGB2(Color).bGreen := RGB2(Color).bBlue;
                 end;
                end;
   clrm_PinkL: begin
                RGB2(Color).bBlue := 255-Trunc(1.5*Rect.yBottom*100/Attr.H);
                RGB2(Color).bRed := RGB2(Color).bBlue;
               end;
   clrm_PinkR: begin
                RGB2(Color).bBlue := 105+Trunc(1.5*Rect.yBottom*100/Attr.H);
                RGB2(Color).bRed := RGB2(Color).bBlue;
               end;
   clrm_PinkM1: begin
                 ClrPos := Trunc(3*Rect.yBottom*100/Attr.H);
                 if ClrPos < 150 then
                 begin
                  RGB2(Color).bBlue := 255-ClrPos;
                  RGB2(Color).bRed := RGB2(Color).bBlue;
                 end else
                 begin
                  Dec(ClrPos,150);
                  RGB2(Color).bBlue := 105+ClrPos;
                  RGB2(Color).bRed := RGB2(Color).bBlue;
                 end;
                end;
   clrm_PinkM2: begin
                 ClrPos := Trunc(3*Rect.yBottom*100/Attr.H);
                 if ClrPos < 150 then
                 begin
                  RGB2(Color).bBlue := 105+ClrPos;
                  RGB2(Color).bRed := RGB2(Color).bBlue;
                 end else
                 begin
                  Dec(ClrPos,150);
                  RGB2(Color).bBlue := 255-ClrPos;
                  RGB2(Color).bRed := RGB2(Color).bBlue;
                 end;
                end;
   clrm_YellowL: begin
                  RGB2(Color).bGreen := 255-Trunc(1.5*Rect.yBottom*100/Attr.H);
                  RGB2(Color).bRed := RGB2(Color).bGreen;
                 end;
   clrm_YellowR: begin
                  RGB2(Color).bGreen := 105+Trunc(1.5*Rect.yBottom*100/Attr.H);
                  RGB2(Color).bRed := RGB2(Color).bGreen;
                 end;
   clrm_YellowM1: begin
                   ClrPos := Trunc(3*Rect.yBottom*100/Attr.H);
                   if ClrPos < 150 then
                   begin
                    RGB2(Color).bRed := 255-ClrPos;
                    RGB2(Color).bGreen := RGB2(Color).bRed;
                   end else
                   begin
                    Dec(ClrPos,150);
                    RGB2(Color).bRed := 105+ClrPos;
                    RGB2(Color).bGreen := RGB2(Color).bRed;
                   end;
                  end;
   clrm_YellowM2: begin
                   ClrPos := Trunc(3*Rect.yBottom*100/Attr.H);
                   if ClrPos < 150 then
                   begin
                    RGB2(Color).bRed := 105+ClrPos;
                    RGB2(Color).bGreen := RGB2(Color).bRed;
                   end else
                   begin
                    Dec(ClrPos,150);
                    RGB2(Color).bRed := 255-ClrPos;
                    RGB2(Color).bGreen := RGB2(Color).bRed;
                   end;
                  end;
   clrm_WhiteL: begin
                 RGB2(Color).bGreen := 255-Trunc(1.5*Rect.yBottom*100/Attr.H);
                 RGB2(Color).bRed := RGB2(Color).bGreen;
                 RGB2(Color).bBlue := RGB2(Color).bGreen;
                end;
   clrm_WhiteR: begin
                 RGB2(Color).bGreen := 105+Trunc(1.5*Rect.yBottom*100/Attr.H);
                 RGB2(Color).bRed := RGB2(Color).bGreen;
                 RGB2(Color).bBlue := RGB2(Color).bGreen;
                end;
   clrm_WhiteM1: begin
                  ClrPos := Trunc(3*Rect.yBottom*100/Attr.H);
                  if ClrPos < 150 then
                  begin
                   RGB2(Color).bRed := 255-ClrPos;
                   RGB2(Color).bGreen := RGB2(Color).bRed;
                   RGB2(Color).bBlue := RGB2(Color).bRed;
                  end else
                  begin
                   Dec(ClrPos,150);
                   RGB2(Color).bRed := 105+ClrPos;
                   RGB2(Color).bGreen := RGB2(Color).bRed;
                   RGB2(Color).bBlue := RGB2(Color).bRed;
                  end;
                 end;
   clrm_WhiteM2: begin
                  ClrPos := Trunc(3*Rect.yBottom*100/Attr.H);
                  if ClrPos < 150 then
                  begin
                   RGB2(Color).bRed := 105+ClrPos;
                   RGB2(Color).bGreen := RGB2(Color).bRed;
                   RGB2(Color).bBlue := RGB2(Color).bRed;
                  end else
                  begin
                   Dec(ClrPos,150);
                   RGB2(Color).bRed := 255-ClrPos;
                   RGB2(Color).bGreen := RGB2(Color).bRed;
                   RGB2(Color).bBlue := RGB2(Color).bRed;
                  end;
                 end;
  end;
end;

Procedure TNewSlider.DrawValue(PS : HPS);
 var
  x,y,z,Lastx : LongInt;
  Rect2 : RectL;
  Color : LongInt;
  IsEnabled : Bool;
 begin
  IsEnabled := WinIsWindowEnabled(HWindow);
  if IsEnabled then InitColor(PS,Color) else Color := clr_PaleGray;
  if HiValue-LoValue <> 0 then
  begin
   if SwitchSide then
   begin
    if Horizontal then
    begin
     y := Attr.W-2;
     Lastx := Round(((Attr.W-4)/2)*Position/(Abs(HiValue-LoValue)));
     for x := LastX downto 1 do if Odd(x) then
     begin
      Rect2.xLeft := y-2;
      Rect2.xRight := y;
      Rect2.yBottom := 2;
      Rect2.yTop := Attr.H-2;
      if IsEnabled then GetRectWColor(Rect2,Color);
      WinFillRect(PS,Rect2,Color);
      Dec(y,4);
     end;
    end else
    begin
     y := Attr.H-2;
     if Invert then z := HiValue-Position else z := Position;
     Lastx := Round(((Attr.H-4)/2)*z/(Abs(HiValue-LoValue)));
     for x := Lastx downto 1 do if Odd(x) then
     begin
      Rect2.yBottom := y-2;
      Rect2.yTop := y;
      Rect2.xLeft := 2;
      Rect2.xRight := Attr.W-2;
      if IsEnabled then GetRectHColor(Rect2,Color);
      WinFillRect(PS,Rect2,Color);
      Dec(y,4);
     end;
    end;
   end else
   begin
    y := 2;
    if Horizontal then
    begin
     Lastx := Round(((Attr.W-4)/2)*Position/(Abs(HiValue-LoValue)));
     for x := 1 to Lastx do if Odd(x) then
     begin
      Rect2.xLeft := y;
      Rect2.xRight := Rect2.xLeft+2;
      Rect2.yBottom := 2;
      Rect2.yTop := Attr.H-2;
      if IsEnabled then GetRectWColor(Rect2,Color);
      WinFillRect(PS,Rect2,Color);
      Inc(y,4);
     end;
    end else
    begin
     if Invert then z := HiValue-Position else z := Position;
     Lastx := Round(((Attr.H-4)/2)*z/(Abs(HiValue-LoValue)));
     for x := 1 to Lastx do if Odd(x) then
     begin
      Rect2.yBottom := y;
      Rect2.yTop := Rect2.yBottom+2;
      Rect2.xLeft := 2;
      Rect2.xRight := Attr.W-2;
      if IsEnabled then GetRectHColor(Rect2,Color);
      WinFillRect(PS,Rect2,Color);
      Inc(y,4);
     end;
    end;
   end;
  end;
end;

Procedure TNewSlider.Paint(PS : HPS;var Rect : RectL);
 var
  Point : PointL;
 begin
  Rect.xLeft := 0;
  Rect.xRight := Attr.W;
  Rect.yBottom := 0;
  Rect.yTop := Attr.H;
  WinFillRect(PS,Rect,clr_Black);
  if DrawFrame then
  begin
   GpiSetColor(PS,sysclr_ButtonDark);
   Point.X := 0;
   Point.Y := 0;
   GpiMove(PS,Point);
   Point.Y := Attr.H-1;
   GpiLine(PS,Point);
   Point.X := Attr.W-1;
   GpiLine(PS,Point);
   GpiSetColor(PS,sysclr_ButtonLight);
   Point.Y := 0;
   GpiLine(PS,Point);
   Point.X := 1;
   GpiLine(PS,Point);
  end;
  DrawValue(PS);
end;

Procedure TNewSlider.WMPaint(var Msg : TMessage);
 begin
  if NewStyle then TWindow.WMPaint(Msg) else DefWndProc(Msg);
end;

Procedure TNewSlider.UpdatePosition(OldPos,NewPos : LongInt);
 var
  PS : HPS;
  Rect : RectL;
  x,y,z : LongInt;
  Color,ClrPos : LongInt;
 begin
  if (not Horizontal) and Invert then
  begin
   NewPos := HiValue-NewPos;
   OldPos := HiValue-OldPos;
  end;
  if NewPos > OldPos then
  begin
   PS := WinGetPS(HWindow);
   if HiValue-LoValue <> 0 then
   begin
    if Horizontal then
    begin
     x := Round(((Attr.W-4)/2*OldPos/Abs(HiValue-loValue)));
     if not Odd(x) then Inc(x);
     InitColor(PS,Color);
     if SwitchSide then
     begin
      y := Attr.W-x*2;
      z := x;
      for x := Round(((Attr.W-4)/2)*NewPos/Abs(HiValue-LoValue)) downto z do if Odd(x) then
      begin
       Rect.xLeft := y-2;
       Rect.xRight := y;
       Rect.yBottom := 2;
       Rect.yTop := Attr.H-2;
       GetRectWColor(Rect,Color);
       WinFillRect(PS,Rect,Color);
       Dec(y,4);
      end;
     end else
     begin
      y := x*2;
      for x := x to Round(((Attr.W-4)/2)*NewPos/Abs(HiValue-LoValue)) do if Odd(x) then
      begin
       Rect.xLeft := y;
       Rect.xRight := Rect.xLeft+2;
       Rect.yBottom := 2;
       Rect.yTop := Attr.H-2;
       GetRectWColor(Rect,Color);
       WinFillRect(PS,Rect,Color);
       Inc(y,4);
      end;
     end;
    end else
    begin
     x := Round(((Attr.H-4)/2)*OldPos/Abs(HiValue-LoValue));
     if not Odd(x) then Inc(x);
     InitColor(PS,Color);
     if SwitchSide then
     begin
      y := Attr.H-x*2;
      z := x;
      for x := Round(((Attr.H-4)/2)*NewPos/Abs(HiValue-LoValue)) downto z do if Odd(x) then
      begin
       Rect.yBottom := y-2;
       Rect.yTop := y;
       Rect.xLeft := 2;
       Rect.xRight := Attr.W-2;
       GetRectHColor(Rect,Color);
       WinFillRect(PS,Rect,Color);
       Dec(y,4);
      end;
     end else
     begin
      y := x*2;
      for x := x to Round(((Attr.H-4)/2)*NewPos/Abs(HiValue-LoValue)) do if Odd(x) then
      begin
       Rect.yBottom := y;
       Rect.yTop := Rect.yBottom+2;
       Rect.xLeft := 2;
       Rect.xRight := Attr.W-2;
       GetRectHColor(Rect,Color);
       WinFillRect(PS,Rect,Color);
       Inc(y,4);
      end;
     end;
    end;
   end;
   WinReleasePS(PS);
  end else if NewPos < OldPos then
  begin
   if Horizontal then
   begin
    PS := WinGetPS(HWindow);
    if HiValue-LoValue <> 0 then
    begin
     if SwitchSide then
     begin
      Rect.xLeft := Round(((Attr.W-4)/2*OldPos/Abs(HiValue-LoValue)));
      if Odd(Rect.xLeft) then Inc(Rect.xLeft);
      Rect.xLeft := Rect.xLeft*2;
      Rect.xLeft := Attr.W-Rect.xLeft;
      if Rect.xLeft < 2 then Rect.xLeft := 2;
      Rect.xRight := Round(((Attr.W-4)/2*NewPos/Abs(HiValue-LoValue)));
      if Odd(Rect.xRight) then Inc(Rect.xRight);
      Rect.xRight:= Rect.xRight*2;
      Rect.xRight := Attr.W-Rect.xRight;
      if Rect.xRight < 2 then Rect.xRight := 2;
      if Rect.xRight > Attr.W-2 then Rect.xRight := Attr.W-2;
     end else
     begin
      Rect.xLeft := Round(((Attr.W-4)/2*NewPos/Abs(HiValue-LoValue)));
      if Odd(Rect.xLeft) then Inc(Rect.xLeft);
      Rect.xLeft := Rect.xLeft*2;
      if Rect.xLeft < 2 then Rect.xLeft := 2;
      Rect.xRight := Round(((Attr.W-4)/2*OldPos/Abs(HiValue-LoValue)));
      if Odd(Rect.xRight) then Inc(Rect.xRight);
      Rect.xRight:= Rect.xRight*2;
      if Rect.xRight < 2 then Rect.xRight := 2;
      if Rect.xRight > Attr.W-2 then Rect.xRight := Attr.W-2;
     end;
     Rect.yBottom := 2;
     Rect.yTop := Attr.H-2;
     WinFillRect(PS,Rect,clr_Black);
    end;
    WinReleasePS(PS);
   end else
   begin
    PS := WinGetPS(HWindow);
    if HiValue-LoValue <> 0 then
    begin
     if SwitchSide then
     begin
      Rect.yBottom := Round(((Attr.H-4)/2*OldPos/Abs(HiValue-LoValue)));
      if Odd(Rect.yBottom) then Inc(Rect.yBottom);
      Rect.yBottom := Rect.yBottom*2;
      Rect.yBottom := Attr.H-Rect.yBottom;
      if Rect.yBottom < 2 then Rect.yBottom := 2;
      Rect.yTop := Round(((Attr.H-4)/2*NewPos/Abs(HiValue-LoValue)));
      if Odd(Rect.yTop) then Inc(Rect.yTop);
      Rect.yTop:= Rect.yTop*2;
      Rect.yTop := Attr.H-Rect.yTop;
      if Rect.yTop < 2 then Rect.yTop := 2;
      if Rect.yTop > Attr.H-2 then Rect.yTop := Attr.H-2;
     end else
     begin
      Rect.yBottom := Round(((Attr.H-4)/2*NewPos/Abs(HiValue-LoValue)));
      if Odd(Rect.yBottom) then Inc(Rect.yBottom);
      Rect.yBottom := Rect.yBottom*2;
      if Rect.yBottom < 2 then Rect.yBottom := 2;
      Rect.yTop := Round(((Attr.H-4)/2*OldPos/Abs(HiValue-LoValue)));
      if Odd(Rect.yTop) then Inc(Rect.yTop);
      Rect.yTop:= Rect.yTop*2;
      if Rect.yTop < 2 then Rect.yTop := 2;
      if Rect.yTop > Attr.H-2 then Rect.yTop := Attr.H-2;
     end;
     Rect.xLeft := 2;
     Rect.xRight := Attr.W-2;
     WinFillRect(PS,Rect,clr_Black);
    end;
    WinReleasePS(PS);
   end;
  end;
end;

Function TNewSlider.Pos2Position(Pos : LongInt) : LongInt;
 var
  x : LongInt;
 begin
  if Horizontal then
  begin
   if SwitchSide then
   begin
    if (Pos = Attr.W) or (Attr.W-4 = 0) then Pos2Position := LoValue
    else Pos2Position := Round(Abs(HiValue-LoValue)/((Attr.W-4)/(Attr.W-Pos)));
   end else
   begin
    if (Pos = 0) or (Attr.W-4 = 0) then Pos2Position := LoValue
    else Pos2Position := Round(Abs(HiValue-LoValue)/((Attr.W-4)/Pos));
   end;
  end else
  begin
   if SwitchSide then
   begin
    if (Pos = Attr.H) or (Attr.H-4 = 0) then
    begin
     if Invert then Pos2Position := HiValue else Pos2Position := LoValue;
    end else
    begin
     x := Round(Abs(HiValue-LoValue)/((Attr.H-4)/(Attr.H-Pos)));
     if Invert then x := HiValue-x;
     Pos2Position := x;
    end;
   end else
   begin
    if (Pos = 0) or (Attr.H-4 = 0) then
    begin
     if Invert then Pos2Position := HiValue else Pos2Position := LoValue;
    end else
    begin
     x := Round(Abs(HiValue-LoValue)/((Attr.H-4)/Pos));
     if Invert then x := HiValue-x;
     Pos2Position := x;
    end;
   end;
  end;
end;

Procedure TNewSlider.ButtonDown(var Msg : TMessage);
 var
  x : LongInt;
 begin
  if BtnDown = 0 then
  begin
   if Horizontal then x := SmallInt(Points(Msg.Param1).X) else x := SmallInt(Points(Msg.Param1).Y);
   x := Pos2Position(x);
   if x <> Position then SendControl(sb_SliderPosition,x);
   WinSetCapture(HWnd_Desktop,HWindow);
  end;
end;

Procedure TNewSlider.ButtonMove(var Msg : TMessage);
 var
  x : LongInt;
 begin
  if BtnDown <> 0 then
  begin
   if Horizontal then x := SmallInt(Points(Msg.Param1).X) else x := SmallInt(Points(Msg.Param1).Y);
   x := Pos2Position(x);
   if x <> Position then SendControl(sb_SliderPosition,x);
  end;
end;

Procedure TNewSlider.ButtonUp(var Msg : TMessage);
 begin
  if BtnDown <> 0 then
  begin
   BtnDown := 0;
   WinSetCapture(HWnd_Desktop,0);
  end;
end;

Procedure TNewSlider.WMButton1Down(var Msg : TMessage);
 begin
  if NewStyle then
  begin
   if BtnDown = 0 then if not WinIsWindowEnabled(HWindow) then WinAlarm(HWnd_Desktop,wa_Warning)
   else if not (WinGetKeyState(HWnd_Desktop,vk_Shift) and $8000 = $8000) then
   begin
    ButtonDown(Msg);
    BtnDown := 1;
   end;
   DefSysWndProc(Msg);
  end else DefWndProc(Msg);
end;

Procedure TNewSlider.WMButton2Down(var Msg : TMessage);
 begin
  if NewStyle then
  begin
   if BtnDown = 0 then if not WinIsWindowEnabled(HWindow) then WinAlarm(HWnd_Desktop,wa_Warning)
   else if not (WinGetKeyState(HWnd_Desktop,vk_Shift) and $8000 = $8000) then
   begin
    ButtonDown(Msg);
    BtnDown := 2;
   end;
   DefSysWndProc(Msg);
  end else DefWndProc(Msg);
end;

Procedure TNewSlider.WMButton3Down(var Msg : TMessage);
 begin
  if NewStyle then
  begin
   if BtnDown = 0 then if not WinIsWindowEnabled(HWindow) then WinAlarm(HWnd_Desktop,wa_Warning)
   else if not (WinGetKeyState(HWnd_Desktop,vk_Shift) and $8000 = $8000) then
   begin
    ButtonDown(Msg);
    BtnDown := 3;
   end;
   DefSysWndProc(Msg);
  end else DefWndProc(Msg);
end;

Procedure TNewSlider.WMButton1DblClk(var Msg : TMessage);
 begin
  if NewStyle then DefSysWndProc(Msg) else DefWndProc(Msg);
end;

Procedure TNewSlider.WMButton2DblClk(var Msg : TMessage);
 begin
  if NewStyle then DefSysWndProc(Msg) else DefWndProc(Msg);
end;

Procedure TNewSlider.WMButton3DblClk(var Msg : TMessage);
 begin
  if NewStyle then DefSysWndProc(Msg) else DefWndProc(Msg);
end;

Procedure TNewSlider.WMButton1Up(var Msg : TMessage);
 begin
  if NewStyle then
  begin
   if BtnDown = 1 then ButtonUp(Msg);
   DefSysWndProc(Msg);
  end else DefWndProc(Msg);
end;

Procedure TNewSlider.WMButton2Up(var Msg : TMessage);
 begin
  if NewStyle then
  begin
   if BtnDown = 2 then ButtonUp(Msg);
   DefSysWndProc(Msg);
  end else DefWndProc(Msg);
end;

Procedure TNewSlider.WMButton3Up(var Msg : TMessage);
 begin
  if NewStyle then
  begin
   if BtnDown = 3 then ButtonUp(Msg);
   DefSysWndProc(Msg);
  end else DefWndProc(Msg);
end;

Procedure TNewSlider.WMMouseMove(var Msg : TMessage);
 begin
  if NewStyle then
  begin
   ButtonMove(Msg);
   DefSysWndProc(Msg);
  end else DefWndProc(Msg);
end;

Procedure TNewSlider.WMChar(var Msg : TMessage);
 begin
  if NewStyle then
  begin
   if Msg.Param1Lo and kc_KeyUp = kc_KeyUp then Exit;
   if Msg.Param1Lo and kc_VirtualKey <> kc_VirtualKey then Exit;
   if Horizontal then
   begin
    if SwitchSide then
    begin
     Case Msg.Param2Hi of
      vk_Right: SendControl(sb_LineUp,0);
      vk_Left: SendControl(sb_LineDown,0);
      vk_PageDown: SendControl(sb_PageUp,0);
      vk_PageUp: SendControl(sb_PageDown,0);
     end;
    end else
    begin
     Case Msg.Param2Hi of
      vk_Right: SendControl(sb_LineDown,0);
      vk_Left: SendControl(sb_LineUp,0);
      vk_PageDown: SendControl(sb_PageUp,0);
      vk_PageUp: SendControl(sb_PageDown,0);
     end;
    end;
   end else
   begin
    if SwitchSide then
    begin
     Case Msg.Param2Hi of
      vk_Up: SendControl(sb_LineDown,0);
      vk_Down: SendControl(sb_LineUp,0);
      vk_PageUp: SendControl(sb_PageDown,0);
      vk_PageDown: SendControl(sb_PageUp,0);
     end;
    end else
    begin
     Case Msg.Param2Hi of
      vk_Up: SendControl(sb_LineUp,0);
      vk_Down: SendControl(sb_LineDown,0);
      vk_PageUp: SendControl(sb_PageUp,0);
      vk_PageDown: SendControl(sb_PageDown,0);
     end;
    end;
   end;
  end else DefWndProc(Msg);
end;

Procedure TNewSlider.WMFocusChange(var Msg : TMessage);
 begin
  if NewStyle then DefSysWndProc(Msg) else DefWndProc(Msg);
end;

Procedure TNewSlider.WMEnable(var Msg : TMessage);
 var
  PS : HPS;
 begin
  if NewStyle then
  begin
   DefSysWndProc(Msg);
   PS := WinGetPS(HWindow);
   DrawValue(PS);
   WinReleasePS(PS);
  end else DefWndProc(Msg);
end;

Function TNewSlider.DeltaPos(Delta : SmallInt) : SmallInt;
 begin
  if Delta <> 0 then SetPosition(GetPosition+Delta);
  DeltaPos := GetPosition;
end;

Procedure TNewSlider.SBLineUp(var Msg : TMessage);
 begin
  DeltaPos(0-LineMagnitude);
  DefNotificationProc(Msg);
end;

Procedure TNewSlider.SBLineDown(var Msg : TMessage);
 begin
  DeltaPos(LineMagnitude);
  DefNotificationProc(Msg);
end;

Procedure TNewSlider.SBPageUp(var Msg : TMessage);
 begin
  DeltaPos(0-PageMagnitude);
  DefNotificationProc(Msg);
end;

Procedure TNewSlider.SBPageDown(var Msg : TMessage);
 begin
  DeltaPos(PageMagnitude);
  DefNotificationProc(Msg);
end;

Procedure TNewSlider.SBSliderPosition(var Msg : TMessage);
 begin
  SetPosition(SmallInt(Msg.Param2Lo));
  DefNotificationProc(Msg);
end;

{ TExtScrollBar }

Constructor TExtScrollBar.Init(aParent : PWindowsObject;anID : LongInt;X,Y,W,H : LongInt;IsHScrollBar : Bool);
 begin
  inherited Init(aParent,anID,X,Y,W,H,IsHScrollBar);
  LoValue := 0;
  HiValue := 100;
  Position := 0;
end;

Constructor TExtScrollBar.InitResource(aParent : PWindowsObject;ResourceID : LongInt);
 begin
  inherited InitResource(aParent,ResourceID);
  LoValue := 0;
  HiValue := 100;
  Position := 0;
end;

Constructor TExtScrollBar.Load(var S : TStream);
 begin
  inherited Load(S);
  S.Read(LoValue,SizeOf(LoValue));
  S.Read(HiValue,SizeOf(HiValue));
  Position := LoValue;
end;

Procedure TExtScrollBar.Store(var S : TStream);
 begin
  inherited Store(S);
  S.Write(LoValue,SizeOf(LoValue));
  S.Write(HiValue,SizeOf(HiValue));
end;

Procedure TExtScrollBar.SetupWindow;
 begin
  TControl.SetupWindow;
  SetRange(LoValue,HiValue);
end;

Function TExtScrollBar.Small2Long(Small : SmallInt) : LongInt;
 var
  Lo,Hi : SmallInt;
  Pos : LongInt;
 begin
  inherited GetRange(Lo,Hi);
  if Abs(Lo) = MaxSmallInt then Pos := Round(Small*(LoValue/(-MaxSmallInt))) else if Hi = MaxSmallInt then Pos := Round(Small*(HiValue/MaxSmallInt)) else Pos := Small;
  if Pos > HiValue then Pos := HiValue;
  if Pos < LoValue then Pos := LoValue;
  Small2Long := Pos;
end;

Function TExtScrollBar.Long2Small(Long : LongInt) : SmallInt;
 var
  Lo,Hi : SmallInt;
  Pos : LongInt;
 begin
  inherited GetRange(Lo,Hi);
  if Abs(Lo) = MaxSmallInt then Pos := Round(Long/(LoValue/(-MaxSmallInt))) else if Hi = MaxSmallInt then Pos := Round(Long/(HiValue/MaxSmallInt)) else Pos := Min(MaxSmallInt,Long);
  if Abs(Pos) > MaxSmallInt then if Pos < 0 then Pos := -MaxSmallInt else Pos := MaxSmallInt;
  Long2Small := Pos;
end;

Procedure TExtScrollBar.GetRange(var LoVal,HiVal : LongInt);
 begin
  LoVal := LoValue;
  HiVal := HiValue;
end;

Function TExtScrollBar.GetPosition : LongInt;
 begin
  GetPosition := Position;
end;

Function TExtScrollBar.SetRange(LoVal,HiVal : LongInt) : Bool;
 var
  Lo,Hi : SmallInt;
 begin
  if HiVal < LoVal then SetRange := false else
  begin
   LoValue := LoVal;
   HiValue := HiVal;
   if (Abs(LoValue) > MaxSmallInt) or (Abs(HiValue) > MaxSmallInt) then
   begin
    if Abs(HiValue) > Abs(LoValue) then
    begin
     Hi := MaxSmallInt;
     Lo := Round(LoValue/(HiValue/MaxSmallInt));
    end else
    begin
     Lo := -MaxSmallInt;
     Hi := Round(HiValue/(LoValue/(-MaxSmallInt)));
    end;
    SetRange := inherited SetRange(Lo,Hi);
   end else SetRange := inherited SetRange(LoValue,HiValue);
  end;
end;

Function TExtScrollBar.SetPosition(ThumbPos : LongInt) : Bool;
 begin
  if ThumbPos < LoValue then ThumbPos := LoValue else if ThumbPos > HiValue then ThumbPos := HiValue;
  inherited SetPosition(Long2Small(ThumbPos));
  Position := ThumbPos;
end;

Function TExtScrollBar.SetThumb(aVisible,anEntire : LongInt) : Bool;
 var
  Visible,Entire : LongInt;
 begin
  if anEntire > MaxSmallInt then
  begin
   Entire := MaxSmallInt;
   Visible := Round(aVisible/(anEntire/MaxSmallInt));
   inherited SetThumb(Visible,Entire);
  end else inherited SetThumb(aVisible,anEntire);
end;

Function TExtScrollBar.DeltaPos(Delta : LongInt) : LongInt;
 begin
  if Delta <> 0 then SetPosition(GetPosition+Delta);
  DeltaPos := GetPosition;
end;

Function TExtScrollBar.Transfer(DataPtr : Pointer;TransferFlag : LongInt) : LongInt;
 var
  LoVal,HiVal,Pos : LongInt;
  NewPtr : Pointer;
 begin
  NewPtr := DataPtr;
  Case TransferFlag of
   tf_GetData: begin
                GetRange(LoVal,HiVal);
                Pos := GetPosition;
                Move(LoVal,NewPtr^,SizeOf(LongInt));
                Inc(LongInt(NewPtr),SizeOf(LongInt));
                Move(HiVal,NewPtr^,SizeOf(LongInt));
                Inc(LongInt(NewPtr),SizeOf(LongInt));
                Move(Pos,NewPtr^,SizeOf(LongInt));
               end;
   tf_SetData: begin
                LoVal := LongInt(NewPtr^);
                Inc(LongInt(NewPtr),SizeOf(LongInt));
                HiVal := LongInt(NewPtr^);
                Inc(LongInt(NewPtr),SizeOf(LongInt));
                Pos := LongInt(NewPtr^);
                SetRange(LoVal,HiVal);
                SetPosition(Pos);
               end;
  end;
  Transfer := (SizeOf(LongInt)*3);
end;

Procedure TExtScrollBar.SBLineUp(var Msg : TMessage);
 begin
  DeltaPos(0-LineMagnitude);
  DefNotificationProc(Msg);
end;

Procedure TExtScrollBar.SBLineDown(var Msg : TMessage);
 begin
  DeltaPos(LineMagnitude);
  DefNotificationProc(Msg);
end;

Procedure TExtScrollBar.SBPageUp(var Msg : TMessage);
 begin
  DeltaPos(0-PageMagnitude);
  DefNotificationProc(Msg);
end;

Procedure TExtScrollBar.SBPageDown(var Msg : TMessage);
 begin
  DeltaPos(PageMagnitude);
  DefNotificationProc(Msg);
end;

Procedure TExtScrollBar.SBSliderTrack(var Msg : TMessage);
 begin
  SetPosition(Small2Long(Msg.Param2Lo));
  DefNotificationProc(Msg);
end;

Procedure TExtScrollBar.SBSliderPosition(var Msg : TMessage);
 begin
  SetPosition(Small2Long(Msg.Param2Lo));
  DefNotificationProc(Msg);
end;

Procedure TExtScrollBar.SBEndScroll(var Msg : TMessage);
 begin
  inherited SBEndScroll(Msg);
end;

{ TMenuBar }

Function TMenuBar.GetClassName : PChar;
 begin
  GetClassName := wc_Menu;
end;

Function TMenuBar.DeleteItem(ID : SmallWord;IncludeSub : Bool) : SmallInt;
 begin
  DeleteItem := WinSendMsg(HWindow,mm_DeleteItem,mpFrom2Short(ID,SmallWord(IncludeSub)),0);
end;

Function TMenuBar.RemoveItem(ID : SmallWord;IncludeSub : Bool) : SmallInt;
 begin
  RemoveItem := WinSendMsg(HWindow,mm_RemoveItem,mpFrom2Short(ID,SmallWord(IncludeSub)),0);
end;

Function TMenuBar.InsertItem(Item : PMenuItem;aText : PChar) : SmallInt;
 begin
  InsertItem := WinSendMsg(HWindow,mm_InsertItem,LongInt(Item),LongInt(aText));
end;

Function TMenuBar.StartMenuMode(ShowSubMenu,ResumeMenu : Bool) : Bool;
 begin
  StartMenuMode := WinSendMsg(HWindow,mm_StartMenuMode,mpFrom2Short(SmallWord(ShowSubMenu),SmallWord(ResumeMenu)),0) = 1;
end;

Function TMenuBar.EndMenuMode(Dismiss : Bool) : LongInt;
 begin
  EndMenuMode := WinSendMsg(HWindow,mm_EndMenuMode,LongInt(Dismiss),0);
end;

Function TMenuBar.IsItemValid(ID : SmallWord;IncludeSub : Bool) : Bool;
 begin
  IsItemValid := WinSendMsg(HWindow,mm_IsItemValid,MPFrom2Short(ID,SmallWord(IncludeSub)),0) = 1;
end;

Function TMenuBar.GetIDFromPosition(aPos : SmallInt) : SmallInt;
 begin
  GetIDFromPosition := WinSendMsg(HWindow,mm_ItemIDFromPosition,aPos,0);
end;

Function TMenuBar.GetPositionFromID(ID : SmallWord;IncludeSub : Bool) : SmallInt;
 begin
  GetPositionFromID := WinSendMsg(HWindow,mm_ItemPositionFromID,mpFrom2Short(ID,SmallWord(IncludeSub)),0);
end;

Function TMenuBar.GetDefaultItemID : LongInt;
 begin
  GetDefaultItemID := WinSendMsg(HWindow,mm_QueryDefaultItemID,0,0);
end;

Function TMenuBar.SetDefaultItemID(ID : LongInt) : Bool;
 begin
  SetDefaultItemID := WinSendMsg(HWindow,mm_SetDefaultItemID,ID,0) = 1;
end;

Function TMenuBar.GetItem(ID : SmallWord;IncludeSub : Bool;Item : PMenuItem) : Bool;
 begin
  GetItem := WinSendMsg(HWindow,mm_QueryItem,mpFrom2Short(ID,SmallWord(IncludeSub)),LongInt(Item)) = 1;
end;

Function TMenuBar.SetItem(IncludeSub : Bool;Item : PMenuItem) : Bool;
 begin
  SetItem := WinSendMsg(HWindow,mm_SetItem,mpFrom2Short(0,SmallWord(IncludeSub)),LongInt(Item)) = 1;
end;

Function TMenuBar.GetItemAttr(ID : SmallWord;IncludeSub : Bool;aMask : SmallWord) : SmallWord;
 begin
  GetItemAttr := WinSendMsg(HWindow,mm_QueryItemAttr,mpFrom2Short(ID,SmallWord(IncludeSub)),aMask);
end;

Function TMenuBar.SetItemAttr(ID : SmallWord;IncludeSub : Bool;aMask,aData : SmallWord) : Bool;
 begin
  SetItemAttr := WinSendMsg(HWindow,mm_SetItemAttr,mpFrom2Short(ID,SmallWord(IncludeSub)),mpFrom2Short(aMask,aData)) = 1;
end;

Function TMenuBar.GetItemCount : SmallInt;
 begin
  GetItemCount := WinSendMsg(HWindow,mm_QueryItemCount,0,0);
end;

Function TMenuBar.GetItemText(ID : SmallWord;MaxCount : SmallInt;Buffer : PChar) : SmallInt;
 begin
  GetItemText := WinSendMsg(HWindow,mm_QueryItemText,mpFrom2Short(ID,MaxCount),LongInt(Buffer));
end;

Function TMenuBar.SetItemText(ID : SmallWord;Buffer : PChar) : Bool;
 begin
  SetItemText := WinSendMsg(HWindow,mm_SetItemText,ID,LongInt(Buffer)) = 1;
end;

Function TMenuBar.GetItemTextLength(ID : SmallWord) : SmallInt;
 begin
  GetItemTextLength := WinSendMsg(HWindow,mm_QueryItemTextLength,ID,0);
end;

Function TMenuBar.GetSelItemID(IncludeSub : Bool) : SmallInt;
 begin
  GetSelItemID := WinSendMsg(HWindow,mm_QuerySelItemID,mpFrom2Short(0,SmallWord(IncludeSub)),0);
end;

Function TMenuBar.SelectItem(ID : SmallWord;IncludeSub,Dismiss : Bool) : Bool;
 begin
  SelectItem := WinSendMsg(HWindow,mm_SelectItem,mpFrom2Short(ID,SmallWord(IncludeSub)),mpFrom2Short(0,SmallWord(Dismiss))) = 1;
end;

Function TMenuBar.SetItemHandle(ID : SmallWord;Handle : LongInt) : Bool;
 begin
  SetItemHandle := WinSendMsg(HWindow,mm_SetItemHandle,ID,Handle) = 1;
end;

Function TMenuBar.GetItemRect(ID : SmallWord;IncludeSub : Bool;Rect : PRectl) : Bool;
 begin
  GetItemRect := WinSendMsg(HWindow,mm_QueryItemRect,mpFrom2Short(ID,SmallWord(IncludeSub)),LongInt(Rect)) = 1;
end;

Function TMenuBar.AddText(ID : SmallWord;aText : PChar) : SmallInt;
 begin
  AddText := InsertText(ID,mit_End,aText);
end;

Function TMenuBar.InsertText(ID : SmallWord;Index : SmallInt;aText : PChar) : SmallInt;
 var
  Item : MenuItem;
 begin
  FillChar(Item,SizeOf(Item),0);
  Item.iPosition := Index;
  Item.ID := ID;
  InsertText := InsertItem(@Item,aText);
end;

Function TMenuBar.AddSeparator(ID : SmallWord) : SmallInt;
 begin
  AddSeparator := InsertSeparator(ID,mit_End);
end;

Function TMenuBar.InsertSeparator(ID : SmallWord;Index : SmallInt) : SmallInt;
 var
  Item : MenuItem;
 begin
  FillChar(Item,SizeOf(Item),0);
  Item.iPosition := Index;
  Item.afStyle := mis_Separator;
  Item.ID := ID;
  InsertSeparator := InsertItem(@Item,nil);
end;

{ TNotebook }

Constructor TNotebook.Init(aParent : PWindowsObject;anID : LongInt;X,Y,W,H,aPageStyle : LongInt);
 begin
  inherited Init(aParent,anID,nil,X,Y,W,H);
  Attr.Style := Attr.Style or ws_TabStop;
  PageStyle := aPageStyle;
end;

Constructor TNotebook.InitResource(aParent : PWindowsObject;ResourceID : LongInt;aPageStyle : LongInt);
 begin
  inherited InitResource(aParent,ResourceID);
  PageStyle := aPageStyle;
end;

Constructor TNotebook.Load(var S : TStream);
 begin
  inherited Load(S);
  S.Read(PageStyle,SizeOf(PageStyle));
end;

Procedure TNotebook.Store(var S : TStream);
 begin
  inherited Store(S);
  S.Write(PageStyle,SizeOf(PageStyle));
end;

Function TNotebook.GetClassName : PChar;
 begin
  GetClassName := wc_NoteBook;
end;

Function TNotebook.CalcPageSize(aRect : PRectL;CalcPage : Bool) : Bool;
 begin
  CalcPageSize := WinSendMsg(HWindow,bkm_CalcPageRect,LongInt(aRect),LongInt(CalcPage)) = 1;
end;

Function TNotebook.DeletePage(ID : LongInt;DeleteFlags : SmallWord) : Bool;
 begin
  DeletePage := WinSendMsg(HWindow,bkm_DeletePage,ID,DeleteFlags) = 1;
end;

Function TNotebook.InsertPage(ID : LongInt;Style,Order : SmallWord) : LongInt;
 begin
  InsertPage := WinSendMsg(HWindow,bkm_InsertPage,ID,mpFrom2Short(Style,Order));
end;

Function TNotebook.InvalidateTabs : Bool;
 begin
  InvalidateTabs := WinSendMsg(HWindow,bkm_InvalidateTabs,0,0) = 1;
end;

Function TNotebook.GetPageCount(ID : LongInt;EndPos : SmallWord) : SmallInt;
 begin
  GetPageCount := WinSendMsg(HWindow,bkm_QueryPageCount,ID,EndPos);
end;

Function TNotebook.GetPageData(ID : LongInt) : LongInt;
 begin
  GetPageData := WinSendMsg(HWindow,bkm_QueryPageData,ID,0);
end;

Function TNotebook.SetPageData(ID,Data : LongInt) : Bool;
 begin
  SetPageData := WinSendMsg(HWindow,bkm_SetPageData,ID,Data) = 1;
end;

Function TNotebook.GetPageID(ID : LongInt;Order,Style : SmallWord) : LongInt;
 begin
  GetPageID := WinSendMsg(HWindow,bkm_QueryPageID,ID,mpFrom2Short(Order,Style));
end;

Function TNotebook.GetPageIDAt(Pos : LongInt) : LongInt;
 var
  ID,x : LongInt;
 begin
  if Pos < 0 then GetPageIDAt := 0 else
  begin
   ID := GetPageID(0,bka_First,0);
   for x := 1 to Pos do ID := GetPageID(ID,bka_Next,0);
   GetPageIDAt := ID;
  end;
end;

Function TNotebook.GetPageInfo(ID : LongInt;Info : PBookPageInfo) : Bool;
 begin
  GetPageInfo := WinSendMsg(HWindow,bkm_QueryPageInfo,ID,LongInt(Info)) = 1;
end;

Function TNotebook.SetPageInfo(ID : LongInt;Info : PBookPageInfo) : Bool;
 begin
  SetPageInfo := WinSendMsg(HWindow,bkm_SetPageInfo,ID,LongInt(Info)) = 1;
end;

Function TNotebook.GetPageStyle(ID : LongInt) : SmallWord;
 begin
  GetPageStyle := WinSendMsg(HWindow,bkm_QueryPageStyle,ID,0);
end;

Function TNotebook.GetPageWindow(ID : LongInt) : HWnd;
 begin
  GetPageWindow := WinSendMsg(HWindow,bkm_QueryPageWindowHWnd,ID,0);
end;

Function TNotebook.SetPageWindow(ID : LongInt;Window : HWnd) : Bool;
 begin
  SetPageWindow := WinSendMsg(HWindow,bkm_SetPageWindowHWnd,ID,Window) = 1;
end;

Function TNotebook.GetStatusLineText(ID : LongInt;BkText : PBookText) : SmallWord;
 begin
  GetStatusLineText := WinSendMsg(HWindow,bkm_QueryStatusLineText,ID,LongInt(BkText));
end;

Function TNotebook.SetStatusLineText(ID : LongInt;Text : PChar) : Bool;
 begin
  SetStatusLineText := WinSendMsg(HWindow,bkm_SetStatusLineText,ID,LongInt(Text)) = 1;
end;

Function TNotebook.GetTabBitmap(ID : LongInt) : HBitmap;
 begin
  GetTabBitmap := WinSendMsg(HWindow,bkm_QueryTabBitmap,ID,0);
end;

Function TNotebook.SetTabBitmap(ID : LongInt;Bitmap : HBitmap) : Bool;
 begin
  SetTabBitmap := WinSendMsg(HWindow,bkm_SetTabBitmap,ID,Bitmap) = 1;
end;

Function TNotebook.GetTabText(ID : LongInt;BkText : PBookText) : LongInt;
 begin
  GetTabText := WinSendMsg(HWindow,bkm_QueryTabText,ID,LongInt(BkText));
end;

Function TNotebook.SetTabText(ID : LongInt;Text : PChar) : Bool;
 begin
  SetTabText := WinSendMsg(HWindow,bkm_SetTabText,ID,LongInt(Text)) = 1;
end;

Function TNotebook.SetDimensions(W,H,aType : SmallWord) : Bool;
 begin
  SetDimensions := WinSendMsg(HWindow,bkm_SetDimensions,mpFrom2Short(W,H),aType) = 1;
end;

Function TNotebook.SetColors(Color : LongInt;ColorAttr : SmallWord) : Bool;
 begin
  SetColors := WinSendMsg(HWindow,bkm_SetNotebookColors,Color,ColorAttr) = 1;
end;

Function TNoteBook.TurnToPage(ID : LongInt) : Bool;
 begin
  TurnToPage := WinSendMsg(HWindow,bkm_TurnToPage,ID,0) = 1;
end;

Function TNotebook.TurnToPageAt(Pos : LongInt) : Bool;
 begin
  TurnToPageAt := TurnToPage(GetPageIDAt(Pos));
end;

Function TNotebook.InsertWindow(Window : PWindowsObject) : LongInt;
 var
  NewPage,Style : LongInt;
  ID : LongInt;
 begin
  if Window^.IsFlagSet(wf_NotebookMinor) then Style := (PageStyle and not bka_Major) or bka_Minor
  else Style := PageStyle;
  NewPage := InsertPage(0,Style,bka_Last);
  SetPageWindow(NewPage,Window^.HWindow);
  InsertWindow := NewPage;
end;

Procedure TNotebook.CreateChildren;
 Procedure CreateChild(aChild : PWindowsObject);
  begin
   if Application^.MakeWindow(aChild) <> nil then InsertWindow(aChild);
 end;
 begin
  ForEach(@CreateChild);
end;

{ TSpinButton }

Constructor TSpinButton.Init(aParent : PWindowsObject;anID : LongInt;X,Y,W,H,aStyle : LongInt);
 begin
  inherited Init(aParent,anID,nil,X,Y,W,H);
  Attr.Style := Attr.Style or aStyle or ws_TabStop;
end;

Function TSpinButton.GetClassName : PChar;
 begin
  GetClassName := wc_SpinButton;
end;

Function TSpinButton.GetLimits(aUp,aDown : PLongInt) : Bool;
 begin
  GetLimits := WinSendMsg(HWindow,spbm_QueryLimits,LongInt(aUp),LongInt(aDown)) = 1;
end;

Function TSpinButton.SetLimits(aUp,aDown : LongInt) : Bool;
 begin
  SetLimits := WinSendMsg(HWindow,spbm_SetLimits,aUp,aDown) = 1;
end;

Function TSpinButton.SetOverrideLimits(aUp,aDown : LongInt) : Bool;
 begin
  SetOverrideLimits := WinSendMsg(HWindow,spbm_OverrideSetLimits,aUp,aDown) = 1;
end;

Function TSpinButton.GetValue(aBuffer : PChar;aBufferSize,aMode : SmallWord) : Bool;
 begin
  GetValue := WinSendMsg(HWindow,spbm_QueryValue,LongInt(aBuffer),mpFrom2Short(aBufferSize,aMode)) = 1;
end;

Function TSpinButton.SetCurrentValue(aValue : LongInt) : Bool;
 begin
  SetCurrentValue := WinSendMsg(HWindow,spbm_SetCurrentValue,aValue,0) = 1;
end;

Function TSpinButton.SetArray(aArray : PChar;Items : SmallWord) : Bool;
 begin
  SetArray := WinSendMsg(HWindow,spbm_SetArray,LongInt(aArray),Items) = 1;
end;

Function TSpinButton.SetMaster(aComponent : HWnd) : Bool;
 begin
  SetMaster := WinSendMsg(HWindow,spbm_SetMaster,aComponent,0) = 1;
end;

Function TSpinButton.SetTextLimit(aLimit : SmallWord) : Bool;
 begin
   SetTextLimit := WinSendMsg(HWindow,spbm_SetTextLimit,aLimit,0) = 1;
end;

Function TSpinButton.SpinDown(Item : LongInt) : Bool;
 begin
  SpinDown := WinSendMsg(HWindow,spbm_SpinDown,Item,0) = 1;
end;

Function TSpinButton.SpinUp(Item : LongInt) : Bool;
 begin
  SpinUp := WinSendMsg(HWindow,spbm_SpinUp,Item,0) = 1;
end;

{ TContainer }

Constructor TContainer.Init(aParent : PWindowsObject;anID : LongInt;aTitle : PChar;X,Y,W,H : LongInt);
 begin
  inherited Init(aParent,anID,aTitle,X,Y,W,H);
  Attr.Style := Attr.Style or ws_TabStop;
end;

Procedure TContainer.SetupWindow;
 begin
  inherited SetupWindow;
  SetTitle(Attr.Title);
end;

Function TContainer.GetClassName : PChar;
 begin
  GetClassName := wc_Container;
end;

Function TContainer.AllocDetailFieldInfo(FieldNr : SmallWord) : PFieldInfo;
 begin
  AllocDetailFieldInfo := PFieldInfo(WinSendMsg(HWindow,cm_AllocDetailFieldInfo,FieldNr,0));
end;

Function TContainer.AllocRecord(RecordData : LongInt;RecordNr : SmallWord) : PRecordCore;
 begin
  AllocRecord := PRecordCore(WinSendMsg(HWindow,cm_AllocRecord,RecordData,RecordNr));
end;

Function TContainer.Arrange : Bool;
 begin
  Arrange := WinSendMsg(HWindow,cm_Arrange,0,0) = 1;
end;

Function TContainer.CloseEdit : Bool;
 begin
  CloseEdit := WinSendMsg(HWindow,cm_CloseEdit,0,0) = 1;
end;

Function TContainer.CollapseTree(RecordCore : PRecordCore) : Bool;
 begin
  CollapseTree := WinSendMsg(HWindow,cm_CollapseTree,LongInt(RecordCore),0) = 1;
end;

Function TContainer.EraseRecord(RecordCore : PRecordCore) : Bool;
 begin
  EraseRecord := WinSendMsg(HWindow,cm_EraseRecord,LongInt(RecordCore),0) = 1;
end;

Function TContainer.ExpandTree(RecordCore : PRecordCore) : Bool;
 begin
  ExpandTree := WinSendMSg(HWindow,cm_ExpandTree,LongInt(RecordCore),0) = 1;
end;

Function TContainer.Filter(FilterProc : PFN;Storage : Pointer) : Bool;
 begin
  Filter := WinSendMsg(HWindow,cm_Filter,LongInt(FilterProc),LongInt(Storage)) = 1;
end;

Function TContainer.FreeDetailFieldInfo(FieldArray : Pointer;FieldNr : SmallWord) : Bool;
 begin
  FreeDetailFieldInfo := WinSendMsg(HWindow,cm_FreeDetailFieldInfo,LongInt(FieldArray),FieldNr) = 1;
end;

Function TContainer.FreeRecord(RecordArray : Pointer;RecordNr : SmallWord) : Bool;
 begin
  FreeRecord := WinSendMsg(HWindow,cm_FreeRecord,LongInt(RecordArray),RecordNr) = 1;
end;

Function TContainer.HorzScrollSplitWindow(Window : SmallWord;DeltaPos : LongInt) : Bool;
 begin
  HorzScrollSplitWindow := WinSendMsg(HWindow,cm_HorzScrollSplitWindow,Window,DeltaPos) = 1;
end;

Function TContainer.InsertDetailFieldInfo(FieldInfo : PFieldInfo;FieldInfoInsert : PFieldInfoInsert) : SmallWord;
 begin
  InsertDetailFieldInfo := WinSendMsg(HWindow,cm_InsertDetailFieldInfo,LongInt(FieldInfo),LongInt(FieldInfoInsert));
end;

Function TContainer.InsertRecord(RecordCore : PRecordCore;RecordInsert : PRecordInsert) : LongInt;
 begin
  InsertRecord := WinSendMsg(HWindow,cm_InsertRecord,LongInt(RecordCore),LongInt(RecordInsert));
end;

Function TContainer.InsertRecordArray(RecordArray : Pointer;RecordInsert : PRecordInsert) : LongInt;
 begin
  InsertRecordArray := WinSendMsg(HWindow,cm_InsertRecordArray,LongInt(RecordArray),LongInt(RecordInsert));
end;

Function TContainer.InvalidateDetailFieldInfo : Bool;
 begin
  InvalidateDetailFieldInfo := WinSendMsg(HWindow,cm_InvalidateDetailFieldInfo,0,0) = 1;
end;

Function TContainer.InvalidateRecord(RecordArray : Pointer;RecordNr,Options : SmallWord) : Bool;
 begin
  InvalidateRecord := WinSendMsg(HWindow,cm_InvalidateRecord,LongInt(RecordArray),mpFrom2Short(RecordNr,Options)) = 1;
end;

Function TContainer.MoveTree(TreeMove : PTreeMove) : Bool;
 begin
  MoveTree := WinSendMsg(HWindow,cm_MoveTree,LongInt(TreeMove),0) = 1;
end;

Function TContainer.OpenEdit(CnrEditData : PCnrEditData) : Bool;
 begin
  OpenEdit := WinSendMsg(HWindow,cm_OpenEdit,LongInt(CnrEditData),0) = 1;
end;

Function TContainer.PaintBackground(OwnerBackground : POwnerBackground) : Bool;
 begin
  PaintBackground := WinSendMsg(HWindow,cm_PaintBackground,LongInt(OwnerBackground),0) = 1;
end;

Function TContainer.GetCnrInfo(CnrInfo : PCnrInfo;BufferSize : SmallWord) : SmallWord;
 begin
  GetCnrInfo := WinSendMsg(HWindow,cm_QueryCnrInfo,LongInt(CnrInfo),BufferSize);
end;

Function TContainer.SetCnrInfo(CnrInfo : PCnrInfo;Options : LongInt) : Bool;
 begin
  SetCnrInfo := WinSendMsg(HWindow,cm_SetCnrInfo,LongInt(CnrInfo),Options) = 1;
end;

Function TContainer.GetDetailFieldInfo(FieldInfo : PFieldInfo;Cmd : SmallWord) : PFieldInfo;
 begin
  GetDetailFieldInfo := PFieldInfo(WinSendMsg(HWindow,cm_QueryDetailFieldInfo,LongInt(FieldInfo),Cmd));
end;

Function TContainer.GetDragImage(RecordCore : PRecordCore) : LHandle;
 begin
  GetDragImage := WinSendMsg(HWindow,cm_QueryDragImage,LongInt(RecordCore),0);
end;

Function TContainer.GetRecord(RecordCore : PRecordCore;Cmd,Order : SmallWord) : PRecordCore;
 begin
  GetRecord := PRecordCore(WinSendMsg(HWindow,cm_QueryRecord,LongInt(RecordCore),mpFrom2Short(Cmd,Order)));
end;

Function TContainer.GetRecordEmphasis(RecordCore : PRecordCore;Mask : SmallWord) : PRecordCore;
 begin
  GetRecordEmphasis := PRecordCore(WinSendMsg(HWindow,cm_QueryRecordEmphasis,LongInt(RecordCore),Mask));
end;

Function TContainer.SetRecordEmphasis(RecordCore : PRecordCore;Options : Bool;Attribute : SmallWord) : Bool;
 begin
  SetRecordEmphasis := WinSendMsg(HWindow,cm_SetRecordEmphasis,LongInt(RecordCore),mpFrom2Short(SmallWord(Options),Attribute)) = 1;
end;

Function TContainer.GetRecordFromRect(RecordCore : PRecordCore;RecRect : PQueryRecFromRect) : PRecordCore;
 begin
  GetRecordFromRect := PRecordCore(WinSendMsg(HWindow,cm_QueryRecordFromRect,LongInt(RecordCore),LongInt(RecRect)));
end;

Function TContainer.GetRecordInfo(RecordArray : Pointer;RecordNr :SmallWord) : Bool;
 begin
  GetRecordInfo := WinSendMsg(HWindow,cm_QueryRecordInfo,LongInt(RecordArray),RecordNr) = 1;
end;

Function TContainer.GetRecordRect(Rect : PRectL;RecordRect : PQueryRecordRect) : Bool;
 begin
  GetRecordRect := WinSendMsg(HWindow,cm_QueryRecordRect,LongInt(Rect),LongInt(RecordRect)) = 1;
end;

Function TContainer.GetViewportRect(Rect : PRectL;Indicator : SmallWord;RightSplitWindow : Bool) : Bool;
 begin
  GetViewportRect := WinSendMsg(HWindow,cm_QueryViewportRect,LongInt(Rect),mpFrom2Short(Indicator,SmallWord(RightSplitWindow))) = 1;
end;

Function TContainer.RemoveDetailFieldInfo(InfoArray : Pointer;FieldNr,Options : SmallWord) : SmallInt;
 begin
  RemoveDetailFieldInfo := WinSendMsg(HWindow,cm_RemoveDetailFieldInfo,LongInt(InfoArray),mpFrom2Short(FieldNr,Options));
end;

Function TContainer.RemoveRecord(RecordArray : Pointer;RecordNr,Options : SmallWord) : LongInt;
 begin
  RemoveRecord := WinSendMsg(HWindow,cm_RemoveRecord,LongInt(RecordArray),mpFrom2Short(RecordNr,Options));
end;

Function TContainer.RemoveAll : LongInt;
 begin
  RemoveAll := RemoveRecord(nil,0,cma_Invalidate or cma_Free);
end;

Function TContainer.ScrollWindow(Direction : SmallWord;DeltaPos : LongInt) : Bool;
 begin
  ScrollWindow := WinSendMsg(HWindow,cm_ScrollWindow,Direction,DeltaPos) = 1;
end;

Function TContainer.SearchString(SearchStr : PSearchString;RecordCore : PRecordCore) : PRecordCore;
 begin
  SearchString := PRecordCore(WinSendMsg(HWindow,cm_SearchString,LongInt(SearchStr),LongInt(RecordCore)));
end;

Function TContainer.SortRecord(CompareProc : PFN;Storage : Pointer) : Bool;
 begin
  SortRecord := WinSendMsg(HWindow,cm_SortRecord,LongInt(CompareProc),LongInt(Storage)) = 1;
end;

Function TContainer.SetTitle(Title : PChar) : Bool;
 var
  Info : CnrInfo;
 begin
  GetCnrInfo(@Info,SizeOf(CnrInfo));
  Info.flWindowAttr := Info.flWindowAttr and not (ca_ContainerTitle or ca_TitleReadOnly or ca_TitleSeparator or ca_TitleCenter or ca_TitleLeft or ca_TitleRight);
  with Info do
  begin
   cb := SizeOf(CnrInfo);
   pszCnrTitle := Title;
   flWindowAttr := flWindowAttr or ca_ContainerTitle or ca_TitleReadOnly or ca_TitleSeparator;
  end;
  SetTitle := SetCnrInfo(@Info,cma_FlWindowAttr or cma_CnrTitle);
end;

Function TContainer.GetTitle(var Title : PChar) : Bool;
 var
  Info : CnrInfo;
 begin
  GetCnrInfo(@Info,SizeOf(CnrInfo));
  if Info.flWindowAttr and ca_ContainerTitle = ca_ContainerTitle then
  begin
   GetTitle := True;
   Title := Info.pszCnrTitle;
  end else
  begin
   GetTitle := false;
   Title := nil;
  end;
end;

Function TContainer.ShowTitle : Bool;
 var
  Info : CnrInfo;
 begin
  GetCnrInfo(@Info,SizeOf(CnrInfo));
  Info.flWindowAttr := Info.flWindowAttr or ca_ContainerTitle;
  ShowTitle := SetCnrInfo(@Info,cma_FlWindowAttr);
end;

Function TContainer.HideTitle : Bool;
 var
  Info : CnrInfo;
 begin
  GetCnrInfo(@Info,SizeOf(CnrInfo));
  Info.flWindowAttr := Info.flWindowAttr and not ca_ContainerTitle;
  HideTitle := SetCnrInfo(@Info,cma_FlWindowAttr);
end;

Function TContainer.SetOwnerDraw(OwnerDraw : Bool) : Bool;
 var
  Info : CnrInfo;
 begin
  GetCnrInfo(@Info,SizeOf(CnrInfo));
  with Info do
  begin
   cb := SizeOf(CnrInfo);
   if OwnerDraw then flWindowAttr := flWindowAttr or ca_OwnerDraw else flWindowAttr := flWindowAttr and not ca_OwnerDraw;
  end;
  SetOwnerDraw := SetCnrInfo(@Info,cma_FlWindowAttr);
end;

Function TContainer.SetOwnerPaintBackground(OwnerPaintBackground : Bool) : Bool;
 var
  Info : CnrInfo;
 begin
  GetCnrInfo(@Info,SizeOf(CnrInfo));
  with Info do
  begin
   cb := SizeOf(CnrInfo);
   if OwnerPaintBackground then flWindowAttr := flWindowAttr or ca_OwnerPaintBackground else flWindowAttr := flWindowAttr and not ca_OwnerPaintBackground;
  end;
  SetOwnerPaintBackground := SetCnrInfo(@Info,cma_FlWindowAttr);
end;

Function TContainer.SetView(Attrs : LongInt) : Bool;
 var
  Info : CnrInfo;
 begin
  GetCnrInfo(@Info,SizeOf(CnrInfo));
  with Info do
  begin
   cb := SizeOf(CnrInfo);
   flWindowAttr := (flWindowAttr and not (cv_Icon or cv_Name or cv_Text or cv_Tree or cv_Mini or cv_Flow or cv_Detail or ca_DetailsViewTitles)) or Attrs;
  end;
  SetView := SetCnrInfo(@Info,cma_FlWindowAttr);
end;

Function TContainer.SetIconView(MiniIcons,Tree : Bool) : Bool;
 var
  Attrs : LongInt;
 begin
  Attrs := cv_Icon;
  if MiniIcons then Attrs := Attrs or cv_Mini;
  if Tree then Attrs := Attrs or cv_Tree;
  SetIconView := SetView(Attrs);
end;

Function TContainer.SetTextView(Flow,Tree : Bool) : Bool;
 var
  Attrs : LongInt;
 begin
  Attrs := cv_Text;
  if Flow then Attrs := Attrs or cv_Flow;
  if Tree then Attrs := Attrs or cv_Tree;
  SetTextView := SetView(Attrs);
end;

Function TContainer.SetTreeView(Icons,Line : Bool) : Bool;
 var
  Attrs : LongInt;
 begin
  Attrs := cv_Tree or cv_Text;
  if Icons then Attrs := Attrs or cv_Icon;
  if Line then Attrs := Attrs or ca_TreeLine;
  SetTreeView := SetView(Attrs);
end;

Function TContainer.EnableTreeLine : Bool;
 var
  Info : CnrInfo;
 begin
  GetCnrInfo(@Info,SizeOf(CnrInfo));
  Info.flWindowAttr := Info.flWindowAttr and ca_TreeLine;
  EnableTreeLine := SetCnrInfo(@Info,cma_FlWindowAttr);
end;

Function TContainer.DisableTreeLine : Bool;
 var
  Info : CnrInfo;
 begin
  GetCnrInfo(@Info,SizeOf(CnrInfo));
  Info.flWindowAttr := Info.flWindowAttr and not ca_ContainerTitle;
  DisableTreeLine := SetCnrInfo(@Info,cma_FlWindowAttr);
end;

Function TContainer.SetTextVisibility(Visible : Bool) : Bool;
 begin
  SetTextVisibility := WinSendMsg(HWindow,cm_SetTextVisibility,LongInt(Visible),0) = 1;
end;

Function TContainer.SetNameView(MiniIcons,Flow : Bool) : Bool;
 var
  Attrs : LongInt;
 begin
  Attrs := cv_Name;
  if MiniIcons then Attrs := Attrs or cv_Mini;
  if Flow then Attrs := Attrs or cv_Flow;
  SetNameView := SetView(Attrs);
end;

Function TContainer.SetDetailView(Titles : Bool) : Bool;
 var
  Attrs : LongInt;
 begin
  Attrs := cv_Detail;
  if Titles then Attrs := Attrs or ca_DetailsViewTitles;
  SetDetailView := SetView(Attrs);
end;

Function TContainer.GetOrigin : PointL;
 var
  Info : CnrInfo;
 begin
  GetCnrInfo(@Info,SizeOf(Info));
  GetOrigin := Info.ptlOrigin;
end;

Function TContainer.SetOrigin(Origin : PointL) : Bool;
 var
  Info : CnrInfo;
 begin
  Info.ptlOrigin := Origin;
  SetOrigin := SetCnrInfo(@Info,cma_ptlOrigin);
end;

Function TContainer.GetBitmapSize : SizeL;
 var
  Info : CnrInfo;
 begin
  GetCnrInfo(@Info,SizeOf(Info));
  GetBitmapSize := Info.slBitmapOrIcon;
end;

Function TContainer.SetBitmapSize(Size : SizeL) : Bool;
 var
  Info : CnrInfo;
 begin
  Info.slBitmapOrIcon := Size;
  SetBitmapSize := SetCnrInfo(@Info,cma_slBitmapOrIcon);
end;

Function TContainer.GetTreeBitmapSize : SizeL;
 var
  Info : CnrInfo;
 begin
  GetCnrInfo(@Info,SizeOf(Info));
  GetTreeBitmapSize := Info.slTreeBitmapOrIcon;
end;

Function TContainer.SetTreeBitmapSize(Size : SizeL) : Bool;
 var
  Info : CnrInfo;
 begin
  Info.slTreeBitmapOrIcon := Size;
  SetTreeBitmapSize := SetCnrInfo(@Info,cma_slTreeBitmapOrIcon);
end;

Function TContainer.GetTreeBitmapExpanded : HBitmap;
 var
  Info : CnrInfo;
 begin
  GetCnrInfo(@Info,SizeOf(Info));
  GetTreeBitmapExpanded := Info.hbmExpanded;
end;

Function TContainer.GetTreeBitmapCollapsed : HBitmap;
 var
  Info : CnrInfo;
 begin
  GetCnrInfo(@Info,SizeOf(Info));
  GetTreeBitmapCollapsed := Info.hbmCollapsed;
end;

Function TContainer.SetTreeBitmap(Expanded,Collapsed : HBitmap) : Bool;
 var
  Info : CnrInfo;
 begin
  Info.hbmExpanded := Expanded;
  Info.hbmCollapsed := Collapsed;
  SetTreeBitmap := SetCnrInfo(@Info,cma_TreeBitmap);
end;


Function TContainer.GetTreeIconExpanded : HPointer;
 var
  Info : CnrInfo;
 begin
  GetCnrInfo(@Info,SizeOf(Info));
  GetTreeIconExpanded := Info.hptrExpanded;
end;

Function TContainer.GetTreeIconCollapsed : HPointer;
 var
  Info : CnrInfo;
 begin
  GetCnrInfo(@Info,SizeOf(Info));
  GetTreeIconCollapsed := Info.hptrCollapsed;
end;

Function TContainer.SetTreeIcon(Expanded,Collapsed : HPointer) : Bool;
 var
  Info : CnrInfo;
 begin
  Info.hptrExpanded := Expanded;
  Info.hptrCollapsed := Collapsed;
  SetTreeIcon := SetCnrInfo(@Info,cma_TreeIcon);
end;

Function TContainer.GetLineSpacing : LongInt;
 var
  Info : CnrInfo;
 begin
  GetCnrInfo(@Info,SizeOf(Info));
  GetLineSpacing := Info.cyLineSpacing;
end;

Function TContainer.SetLineSpacing(Spacing : LongInt) : Bool;
 var
  Info : CnrInfo;
 begin
  Info.cyLineSpacing := Spacing;
  SetLineSpacing := SetCnrInfo(@Info,cma_LineSpacing);
end;

Function TContainer.GetTreeIndent : LongInt;
 var
  Info : CnrInfo;
 begin
  GetCnrInfo(@Info,SizeOf(Info));
  GetTreeIndent := Info.cxTreeIndent;
end;

Function TContainer.SetTreeIndent(Indent : LongInt) : Bool;
 var
  Info : CnrInfo;
 begin
  Info.cxTreeIndent := Indent;
  SetTreeIndent := SetCnrInfo(@Info,cma_cxTreeIndent);
end;

Function TContainer.GetTreeLine : LongInt;
 var
  Info : CnrInfo;
 begin
  GetCnrInfo(@Info,SizeOf(Info));
  GetTreeLine :=  Info.cxTreeLine;
end;

Function TContainer.SetTreeLine(Line : LongInt) : Bool;
 var
  Info : CnrInfo;
 begin
  Info.cxTreeLine := Line;
  SetTreeLine := SetCnrInfo(@Info,cma_cxTreeLine);
end;

Function TContainer.GetVertSplitBar : LongInt;
 var
  Info : CnrInfo;
 begin
  GetCnrInfo(@Info,SizeOf(Info));
  GetVertSplitBar := Info.xVertSplitBar;
end;

Function TContainer.SetVertSplitBar(LastInfo : PFieldInfo;VertPos : LongInt) : Bool;
 var
  Info : CnrInfo;
 begin
  Info.PFieldInfoLast := LastInfo;
  Info.xVertSplitBar := VertPos;
  SetVertSplitBar := SetCnrInfo(@Info,cma_PFieldInfoLast or cma_xVertSplitBar);
end;

Function TContainer.SetCursored(RecordCore : PRecordCore;SwitchOn : Bool) : Bool;
 begin
  SetCursored := SetRecordEmphasis(RecordCore,SwitchOn,cra_Cursored);
end;

Function TContainer.SetDisabled(RecordCore : PRecordCore;SwitchOn : Bool) : Bool;
 begin
  SetDisabled := SetRecordEmphasis(RecordCore,SwitchOn,cra_Disabled);
end;

Function TContainer.SetInUse(RecordCore : PRecordCore;SwitchOn : Bool) : Bool;
 begin
  SetInUse := SetRecordEmphasis(RecordCore,SwitchOn,cra_InUse);
end;

Function TContainer.SetSelected(RecordCore : PRecordCore;SwitchOn : Bool) : Bool;
 begin
  SetSelected := SetRecordEmphasis(RecordCore,SwitchOn,cra_Selected);
end;

Function TContainer.SetSource(RecordCore : PRecordCore;SwitchOn : Bool) : Bool;
 begin
  SetSource := SetRecordEmphasis(RecordCore,SwitchOn,cra_Source);
end;

{ TValueSet }

Function AllocMultiAttr(Size : SmallInt) : PMultiAttrRec;
 var
  P : PMultiAttrRec;
 begin
  AllocMultiAttr := nil;
  if Size <> 0 then
  begin
   GetMem(P,(Size+1)*SizeOf(SmallInt));
   if P <> nil then
   begin
    P^.Count := Size;
    AllocMultiAttr := P;
   end;
  end;
end;

Procedure FreeMultiAttr(P : PMultiAttrRec);
 begin
  if P <> nil then FreeMem(P,(P^.Count+1)*SizeOf(SmallInt));
end;

Function AllocMultiLong(Size : SmallInt) : PMultiLongRec;
 var
  P : PMultiLongRec;
 begin
  AllocMultiLong := nil;
  if Size <> 0 then
  begin
   GetMem(P,(Size+1)*SizeOf(SmallInt));
   if P <> nil then
   begin
    P^.Count := Size;
    AllocMultiLong := P;
   end;
  end;
end;

Procedure FreeMultiLong(P : PMultiLongRec);
 begin
  if P <> nil then FreeMem(P,(P^.Count+1)*SizeOf(SmallInt));
end;

Constructor TValueSet.Init(aParent : PWindowsObject;anID : LongInt;X,Y,W,H : LongInt;aRow,aColumn : SmallWord;aStyle : LongInt);
 begin
  inherited Init(aParent,anID,nil,X,Y,W,H);
  with Data do
  begin
   cbSize := SizeOf(VscData);
   usRowCount := aRow;
   usColumnCount := aColumn;
  end;
  Attr.Style := Attr.Style or aStyle or ws_TabStop;
  Attr.Data := @Data;
end;

Constructor TValueSet.Load(var S : TStream);
 begin
  inherited Load(S);
  S.Read(Data,SizeOf(Data));
end;

Procedure TValueSet.Store(var S : TStream);
 begin
  inherited Store(S);
  S.Write(Data,SizeOf(Data));
end;

Function TValueSet.GetClassName : PChar;
 begin
  GetClassName := wc_ValueSet;
end;

Function TValueSet.GetItem(RowIndex,ColumnIndex : SmallWord;Item : PVsText) : LongInt;
 begin
  GetItem := WinSendMsg(HWindow,vm_QueryItem,mpFrom2Short(RowIndex,ColumnIndex),LongInt(Item));
end;

Function TValueSet.SetItem(RowIndex,ColumnIndex : SmallWord;Item : LongInt) : Bool;
 begin
  SetItem := WinSendMsg(HWindow,vm_SetItem,mpFrom2Short(RowIndex,ColumnIndex),Item) = 1;
end;

Function TValueSet.GetItemAttr(RowIndex,ColumnIndex : SmallWord) : SmallWord;
 begin
  GetItemAttr := WinSendMsg(HWindow,vm_QueryitemAttr,mpFrom2Short(RowIndex,ColumnIndex),0);
end;

Function TValueSet.SetItemAttr(RowIndex,ColumnIndex,ItemAttr : SmallWord;DoSet : Bool) : Bool;
 begin
  SetItemAttr := WinSendMsg(HWindow,vm_SetItemAttr,mpFrom2Short(RowIndex,ColumnIndex),mpFrom2Short(ItemAttr,SmallWord(DoSet))) = 1;
end;

Function TValueSet.GetMetrics(Metric : SmallWord) : LongInt;
 begin
  GetMetrics := WinSendMsg(HWindow,vm_QueryMetrics,Metric,0);
end;

Function TValueSet.SetMetrics(Metric : SmallWord;IndexID : LongInt) : Bool;
 begin
  SetMetrics := WinSendMsg(HWindow,vm_SetMetrics,Metric,IndexID) = 1;
end;

Function TValueSet.GetSelIndex(var RowIndex,ColumnIndex : SmallWord) : Bool;
 var
  x : MResult;
 begin
  x := WinSendMsg(HWindow,vm_QuerySelectedItem,0,0);
  if x = 0 then GetSelIndex := false else
  begin
   RowIndex := Short1FromMR(x);
   ColumnIndex := Short2FromMR(x);
   GetSelIndex := True;
  end;
end;

Function TValueSet.SetSelIndex(RowIndex,ColumnIndex : SmallWord) : Bool;
 begin
  SetSelIndex := WinSendMsg(HWindow,vm_SelectItem,MPFrom2Short(RowIndex,ColumnIndex),0) = 1;
end;

Function TValueSet.Transfer(DataPtr : Pointer;TransferFlag : LongInt) : LongInt;
 var
  x,y,Pos : LongInt;
  Text : VsText;
  ItemText : PChar;
 Procedure DoAdd(P : PChar);
  begin
   SetItem(x,y,LongInt(P));
 end;
 begin
  with Attr do if (Style and vs_RGB <> vs_RGB) and (Style and vs_ColorIndex <> vs_ColorIndex) and (Style and vs_Text <> vs_Text) then
  begin
   Transfer := 0;
   Exit;
  end;
  if TransferFlag = tf_GetData then
  begin
   with PValueSetTransferRec(DataPtr)^ do
   begin
    Size := GetMetrics(vma_ItemSize);
    Spacing := GetMetrics(vma_ItemSpacing);
    FreeMultiAttr(Attr);
    Attr := AllocMultiAttr(Data.usRowCount*Data.usColumnCount);
    Pos := 0;
    for x := 1 to Data.usRowCount do for y := 1 to Data.usColumnCount do
    begin
     Attr^.Attr[Pos] := GetItemAttr(x,y);
     Inc(Pos);
    end;
   end;
   if Attr.Style and vs_RGB = vs_RGB then with PValueSetTransferRec(DataPtr)^ do
   begin
    FreeMultiLong(RGB);
    RGB := AllocMultiLong(x*y);
    Pos := 0;
    for x := 1 to Data.usRowCount do for y := 1 to Data.usColumnCount do
    begin
     RGB^.Item[Pos] := GetItem(x,y,nil);
     Inc(Pos);
    end;
   end else if Attr.Style and vs_ColorIndex = vs_ColorIndex then with PValueSetTransferRec(DataPtr)^ do
   begin
    FreeMultiLong(ColorIndex);
    ColorIndex := AllocMultiLong(x*y);
    Pos := 0;
    for x := 1 to Data.usRowCount do for y := 1 to Data.usColumnCount do
    begin
     ColorIndex^.Item[Pos] := GetItem(x,y,nil);
     Inc(Pos);
    end;
   end else if Attr.Style and vs_Text = vs_Text then with PValueSetTransferRec(DataPtr)^ do
   begin
    Strings^.FreeAll;
    with Text do
    begin
     ulBufLen := 200;
     GetMem(pszItemText,ulBufLen);
    end;
    for x := 1 to Data.usRowCount do for y := 1 to Data.usColumnCount do
    begin
     GetItem(x,y,@Text);
     ItemText := StrNew(Text.pszItemText);
     Strings^.Insert(ItemText);
    end;
    with Text do FreeMem(pszItemText,ulBufLen);
   end;
  end else if TransferFlag = tf_SetData then
  begin
   with PValueSetTransferRec(DataPtr)^ do
   begin
    SetMetrics(vma_ItemSize,Size);
    SetMetrics(vma_ItemSpacing,Spacing);
    Pos := 0;
    for x := 1 to Data.usRowCount do for y := 1 to Data.usColumnCount do
    begin
     SetItemAttr(x,y,Attr^.Attr[Pos],True);
     Inc(Pos);
    end;
   end;
   if Attr.Style and vs_RGB = vs_RGB then with PValueSetTransferRec(DataPtr)^ do
   begin
    Pos := 0;
    for x := 1 to Data.usRowCount do for y := 1 to Data.usColumnCount do
    begin
     SetItem(x,y,RGB^.Item[Pos]);
     Inc(Pos);
    end;
   end else if Attr.Style and vs_ColorIndex = vs_ColorIndex then with PValueSetTransferRec(DataPtr)^ do
   begin
    Pos := 0;
    for x := 1 to Data.usRowCount do for y := 1 to Data.usColumnCount do
    begin
     SetItem(x,y,ColorIndex^.Item[Pos]);
     Inc(Pos);
    end;
   end else if Attr.Style and vs_Text = vs_Text then PValueSetTransferRec(DataPtr)^.Strings^.ForEach(@DoAdd);
  end;
  Transfer := SizeOf(TValueSetTransferRec);
end;

{ TCircularSlider }

Function TCircularSlider.GetClassName : PChar;
 begin
  GetClassName := wc_CircularSlider;
end;

Function TCircularSlider.GetIncrement(Scroll,Tick : PSmallWord) : Bool;
 begin
  GetIncrement := WinSendMsg(HWindow,csm_QueryIncrement,LongInt(Scroll),LongInt(Tick)) = 1;
end;

Function TCircularSlider.SetIncrement(Scroll,Tick : SmallWord) : Bool;
 begin
  SetIncrement := WinSendMsg(HWindow,csm_SetIncrement,Scroll,Tick) = 1;
end;

Function TCircularSlider.GetRadius(Radius : PSmallWord) : Bool;
 begin
  GetRadius := WinSendMsg(HWindow,csm_QueryRadius,LongInt(Radius),0) = 1;
end;

Function TCircularSlider.GetRange(Low,High : PSmallWord) : Bool;
 begin
  GetRange := WinSendMsg(HWindow,csm_QueryRange,LongInt(Low),LongInt(High)) = 1;
end;

Function TCircularSlider.SetRange(Low,High : SmallInt) : Bool;
 begin
  SetRange := WinSendMsg(HWindow,csm_SetRange,Low,High) = 1;
end;

Function TCircularSlider.GetValue(Value : PSmallInt) : Bool;
 begin
  GetValue := WinSendMsg(HWindow,csm_QueryValue,LongInt(Value),0) = 1;
end;

Function TCircularSlider.SetValue(Value : SmallInt) : Bool;
 begin
  SetValue := WinSendMsg(HWindow,csm_SetValue,LongInt(Value),0) = 1;
end;

Function TCircularSlider.SetBitmapData(Data : PCSBitmapData) : Bool;
 begin
  SetBitmapData := WinSendMsg(HWindow,csm_SetBitmapData,LongInt(Data),0) = 1;
end;

Function TCircularSlider.Transfer(DataPtr : Pointer;TransferFlag : LongInt) : LongInt;
 var
  Scroll,Tick : SmallWord;
  Low,High,Value : SmallInt;
  NewPtr : Pointer;
 begin
  NewPtr := DataPtr;
  Case TransferFlag of
   tf_GetData: begin
                GetIncrement(@Scroll,@Tick);
                GetRange(@Low,@High);
                GetValue(@Value);
                Move(Scroll,NewPtr^,SizeOf(Scroll));
                Inc(LongInt(NewPtr),SizeOf(Scroll));
                Move(Tick,NewPtr^,SizeOf(Tick));
                Inc(LongInt(NewPtr),SizeOf(Tick));
                Move(Low,NewPtr^,SizeOf(Low));
                Inc(LongInt(NewPtr),SizeOf(Low));
                Move(High,NewPtr^,SizeOf(High));
                Inc(LongInt(NewPtr),SizeOf(High));
                Move(Value,NewPtr^,SizeOf(Value));
               end;
   tf_SetData: begin
                Scroll := SmallWord(NewPtr^);
                Inc(LongInt(NewPtr),SizeOf(Scroll));
                Tick := SmallWord(NewPtr^);
                Inc(LongInt(NewPtr),SizeOf(Tick));
                Low := SmallInt(NewPtr^);
                Inc(LongInt(NewPtr),SizeOf(Low));
                High := SmallInt(NewPtr^);
                Inc(LongInt(NewPtr),SizeOf(High));
                Value := SmallInt(NewPtr^);
                SetIncrement(Scroll,Tick);
                SetRange(Low,High);
                SetValue(Value);
               end;
  end;
  Transfer := SizeOf(TCircularSliderTransferRec);
end;


{ TEditWindow }

Constructor TEditWindow.Init(aParent : PWindowsObject;aTitle : PChar);
 begin
  MLE := nil;
  inherited Init(aParent,aTitle);
  Attr.ID := id_EditWindow;
  with SearchData do
  begin
   cb := SizeOf(MLE_SearchData);
   GetMem(pchFind,101);
   pchFind[0] := #0;
   GetMem(pchReplace,101);
   pchReplace[0] := #0;
   cchFind := 0;
   cchReplace := 0;
   iptStart := 0;
   iptStop := -1;
   cchFound := 0;
  end;
  Style := mlfSearch_SelectMatch;
  CanSearch := false;
end;

Destructor TEditWindow.Done;
 begin
  FreeMem(SearchData.pchFind,101);
  FreeMem(SearchData.pchReplace,101);
  inherited Done;
end;

Constructor TEditWindow.Load(var S : TStream);
 begin
  inherited Load(S);
  GetChildPtr(S,MLE);
  with SearchData do
  begin
   cb := SizeOf(MLE_SearchData);
   GetMem(pchFind,101);
   pchFind[0] := #0;
   GetMem(pchReplace,101);
   pchReplace[0] := #0;
   cchFind := 0;
   cchReplace := 0;
   iptStart := 0;
   iptStop := -1;
   cchFound := 0;
  end;
  Style := mlfSearch_SelectMatch;
  CanSearch := false;
end;

Procedure TEditWindow.Store(var S : TStream);
 begin
  inherited Store(S);
  PutChildPtr(S,MLE);
end;

Procedure TEditWindow.SetupWindow;
 begin
  inherited SetupWindow;
  MLE^.Focus;
end;

Procedure TEditWindow.InitClientWindow;
 begin
  ClientWnd := New(PMLE,Init(@Self,fid_Client,nil,0,0,0,0,-1));
  if ClientWnd <> nil then
  begin
   MLE := PMLE(ClientWnd);
   MLE^.Attr.Style := MLE^.Attr.Style or mls_HScroll or mls_VScroll;
  end;
end;

Procedure TEditWindow.NotFound;
 var
  Char50 : array[0..50]of Char;
  Char150 : array[0..150]of Char;
 begin
  Application^.LoadString(rs_SearchNotFound,Char50,SizeOf(Char50));
  FormatStr(Char150,Char50,SearchData.pchFind);
  CanSearch := false;
  Application^.LoadString(rs_SearchError,Char50,SizeOf(Char50));
  ShowMessage(HWindow,Char150,Char50);
end;

Procedure TEditWindow.DoSearch;
 begin
  Inc(SearchData.iptStart,SearchData.cchFound);
  if SearchData.iptStart >= WinQueryWindowTextLength(MLE^.HWindow) then
  begin
   NotFound;
   Exit;
  end;
  if not MLE^.Search(Style,@SearchData) then NotFound;
end;

Function TEditWindow.CanFindNext : Bool;
 begin
  CanFindNext := CanSearch;
end;

Procedure TEditWindow.CMFind(var Msg : TMessage);
 begin
  if Application^.ExecDialog(New(PSearchDialog,Init(@Self,id_SearchDialog,false,MLE,@SearchData,@Style))) = id_Ok
  then if not MLE^.Search(Style,@SearchData) then NotFound else CanSearch := True;
end;

Procedure TEditWindow.CMFindNext(var Msg : TMessage);
 begin
  DoSearch;
end;

Procedure TEditWindow.CMReplace(var Msg : TMessage);
 begin
  if Application^.ExecDialog(New(PSearchDialog,Init(@Self,id_ReplaceDialog,True,MLE,@SearchData,@Style))) = id_Ok
  then if not MLE^.Search(Style,@SearchData) then NotFound else CanSearch := True;
end;

{ TFileWindow }

Constructor TFileWindow.Init(aParent : PWindowsObject;aTitle,aFileName : PChar);
 begin
  inherited Init(aParent,nil);
  Attr.ID := id_FileWindow;
  Title := StrNew(aTitle);
  IsNewFile := True;
  FileName := StrNew(aFileName);
  LastError := 0;
end;

Destructor TFileWindow.Done;
 begin
  if Title <> nil then StrDispose(Title);
  if FileName <> nil then StrDispose(FileName);
  inherited Done;
end;

Constructor TFileWindow.Load(var S : TStream);
 begin
  inherited Load(S);
  Title := S.StrRead;
  FileName := S.StrRead;
  IsNewFile := FileName = nil;
  LastError := 0;
end;

Procedure TFileWindow.Store(var S : TStream);
 begin
  inherited Store(S);
  S.StrWrite(Title);
  S.StrWrite(FileName);
end;

Procedure TFileWindow.SetupWindow;
 begin
  inherited SetupWindow;
  SetFileName(FileName);
  if FileName <> nil then Read;
end;

Procedure TFileWindow.SetFileName(aFileName : PChar);
 var
  Char50 : array[0..50]of Char;
  P : array[0..1]of PChar;
  NewCaption : array[0..100]of Char;
 begin
  if FileName <> aFileName then
  begin
   if FileName <> nil then StrDispose(FileName);
   FileName := StrNew(aFileName);
  end;
  if FileName = nil then
  begin
   Application^.LoadString(rs_FWUntitled,Char50,SizeOf(Char50));
   P[1] := Char50;
  end else P[1] := FileName;
  if Title = nil then SetCaption(P[1]) else
  begin
   P[0] := Title;
   FormatStr(NewCaption,'%0.50s - %0.47s',P);
   SetCaption(NewCaption);
  end;
end;

Procedure TFileWindow.NewFile;
 begin
  if CanClear then
  begin
   MLE^.Clear;
   MLE^.ClearModify;
   IsNewFile := True;
   SetFileName(nil);
  end;
end;

Procedure TFileWindow.ReplaceWith(aFileName : PChar);
 begin
  SetFileName(aFileName);
  Read;
end;

Procedure TFileWindow.Open;
 var
  Data : FileDlg;
 begin
  if CanClear then
  begin
   FillChar(Data,SizeOf(Data),0);
   with Data do
   begin
    cbSize := SizeOf(Data);
    fl := fds_Center or fds_Open_Dialog;
    StrCopy(szFullFile,'*.*');
   end;
   if (WinFileDlg(HWnd_Desktop,HWindow,Data) <> 0) and (Data.lReturn = did_Ok) then ReplaceWith(Data.szFullFile);
  end;
end;

Procedure TFileWindow.FileError(ErrorNr : LongInt);
 var
  Caption,Char50 : array[0..50]of Char;
  Error : array[0..cchMaxPath+50]of Char;
 begin
  LastError := ErrorNr;
  Application^.LoadString(rs_FileError,Caption,SizeOf(Caption));
  Application^.LoadString(ErrorNr,Char50,SizeOf(Char50));
  FormatStr(Error,Char50,FileName);
  WinMessageBox(HWnd_Desktop,HWindow,Error,Caption,0,mb_Ok or mb_Moveable or mb_Error);
end;

Function TFileWindow.Read : Bool;
 var
  Buffer : PChar;
  BufferSize,Size,Bytes,Pos : LongInt;
  f : File;
  Error : Bool;
 begin
  Read := false;
  {$I-}
  Assign(f,FileName);
  Reset(f,1);
  {$I+}
  if IOResult <> 0 then
  begin
   FileError(rs_FileOpen);
   Exit;
  end;
  Size := FileSize(f);
  BufferSize := 16*1024;
  GetMem(Buffer,BufferSize);
  MLE^.Clear;
  MLE^.SetImportExport(Buffer,BufferSize);
  MLE^.SetFormat(mlfie_cfText);
  Pos := -1;
  MLE^.DisableRefresh;
  Error := false;
  repeat
   {$I-}
   BlockRead(f,Buffer^,BufferSize,Bytes);
   {$I+}
   if IOResult <> 0 then
   begin
    FileError(rs_FileRead);
    Error := True;
    Break;
   end;
   MLE^.Import(@Pos,Bytes);
   Dec(Size,Bytes);
  until Size <= 0;
  MLE^.EnableRefresh;
  FreeMem(Buffer,BufferSize);
  {$I-}
  Close(f);
  {$I+}
  if Error or (IOResult <> 0) then
  begin
   FileError(rs_FileClose);
   Exit;
  end;
  IsNewFile := false;
  MLE^.ClearModify;
  MLE^.SetSelection(0,0);
  Read := True;
  LastError := 0;
end;

Function TFileWindow.Save : Bool;
 begin
  Save := True;
  if MLE^.IsModified then if IsNewFile then Save := SaveAs else Write;
end;

Function TFileWindow.SaveAs : Bool;
 var
  Data : FileDlg;
 begin
  SaveAs := false;
  FillChar(Data,SizeOf(Data),0);
  with Data do
  begin
   cbSize := SizeOf(Data);
   fl := fds_Center or fds_SaveAs_Dialog;
   if FileName <> nil then StrCopy(szFullFile,FileName);
  end;
  if (WinFileDlg(HWnd_Desktop,HWindow,Data) <> 0) and (Data.lReturn = did_Ok) then
  begin
   SetFileName(Data.szFullFile);
   Write;
   SaveAs := True;
  end;
end;

Function TFileWindow.Write : Bool;
 var
  Buffer : PChar;
  BufferSize,Pos,Bytes,Chars : LongInt;
  f : File;
  Error : Bool;
 begin
  Write := false;
  {$I-}
  Assign(f,FileName);
  ReWrite(f,1);
  {$I+}
  if IOResult <> 0 then
  begin
   FileError(rs_FileCreate);
   Exit;
  end;
  BufferSize := 16*1024;
  GetMem(Buffer,BufferSize);
  MLE^.SetImportExport(Buffer,BufferSize);
  MLE^.SetFormat(mlfie_cfText);
  Pos := 0;
  Error := false;
  repeat
   Bytes := BufferSize;
   Chars := MLE^.Export(@Pos,@Bytes);
   {$I-}
   BlockWrite(f,Buffer^,Chars);
   {$I+}
   if IOResult <> 0 then
   begin
    FileError(rs_FileWrite);
    Error := True;
    Break;
   end;
  until Chars = 0;
  {$I-}
  Close(f);
  {$I+}
  if Error or (IOResult <> 0) then
  begin
   FileError(rs_FileClose);
   Exit;
  end;
  FreeMem(Buffer,BufferSize);
  IsNewFile := false;
  MLE^.ClearModify;
  Write := True;
  LastError := 0;
end;

Function TFileWindow.CanClear : Bool;
 var
  S : array[0..cchMaxPath+27]of Char;
  Char50 : array[0..50]of Char;
  Return : LongInt;
  OldColor : LongInt;
 begin
  CanClear := True;
  if MLE^.IsModified then
  begin
   if FileName = nil then Application^.LoadString(rs_FWChanged,S,SizeOf(S)) else
   begin
    Application^.LoadString(rs_FWChanged2,Char50,SizeOf(Char50));
    FormatStr(S,Char50,FileName);
   end;
   Application^.LoadString(rs_FWFileChanged,Char50,SizeOf(Char50));
   if IsNewFile and IsFlagSet(wf_MDIChild) then
   begin
    OldColor := MLE^.GetBackColor;
    MLE^.SetBackColor(clr_Red);
    MLE^.ResetUndo;
    Return := WinMessageBox(HWnd_Desktop,HWindow,S,Char50,0,mb_YesNoCancel or mb_Moveable or mb_IconQuestion);
    MLE^.SetBackColor(OldColor);
    MLE^.ResetUndo;
   end else Return := WinMessageBox(HWnd_Desktop,HWindow,S,Char50,0,mb_YesNoCancel or mb_Moveable);
   if Return = mbid_Yes then CanClear := Save and (LastError = 0) else CanClear := Return <> mbid_Cancel;
  end;
end;

Function TFileWindow.CanClose : Bool;
 begin
  CanClose := CanClear;
end;

Procedure TFileWindow.CMFileNew(var Msg : TMessage);
 begin
  NewFile;
end;

Procedure TFileWindow.CMFileOpen(var Msg : TMessage);
 begin
  Open;
end;

Procedure TFileWindow.CMFileSave(var Msg : TMessage);
 begin
  Save;
end;

Procedure TFileWindow.CMFileSaveAs(var Msg : TMessage);
 begin
  SaveAs;
end;

{ TToolComboBox }

Procedure TToolComboBox.WMButton1DblClk(var Msg : TMessage);
 begin
  DefWndProc(Msg);
  SelectAll;
end;

{ TToolStatic }

Procedure TToolStatic.WMQueryDlgCode(var Msg : TMessage);
 begin
  Msg.Result := dlgc_Static;
end;

{ TTipWindow }

Constructor TTipWindow.Init(aText : PChar;aWindow : PWindowsObject;aPosX,aPosY,aPosW,aPosH : LongInt;aPosInfo : LongInt);
 var
  PS : HPS;
  Old : LongInt;
  Point : PointL;
  ScreenW,ScreenH : LongInt;
  Len : LongInt;
 begin
  inherited Init(nil,aText);
  Window := aWindow;
  if Window <> nil then WindowHandle := Window^.HWindow else WindowHandle := 0;
  PosX := aPosX;
  PosY := aPosY;
  PosW := aPosW;
  PosH := aPosH;
  PosInfo := aPosInfo;
  ParentFont := PosInfo and tip_ParentFont = tip_ParentFont;
  if not ParentFont then
  begin
   FillChar(Font,SizeOf(Font),0);
   with Font do
   begin
    usRecordLength := SizeOf(Font);
    lMatch := 0;
    fsFontUse := fattr_FontUse_Outline;
    StrCopy(szFaceName,'Helv');
    lMaxBaselineExt := 8;
    lAveCharWidth := 8;
   end;
  end;
  if Window <> nil then PS := WinGetPS(Window^.HWindow) else PS := WinGetPS(HWnd_Desktop);
  if not ParentFont then
  begin
   GpiCreateLogFont(PS,nil,1,Font);
   Old := GpiQueryCharSet(PS);
   GpiSetCharSet(PS,1);
  end;
  Len := StrLen(aText);
  Attr.W := GetTextWidth(PS,aText,Len)+2+4;
  Attr.H := GetTextHeight(PS,aText,Len)+2;
  if not ParentFont then GpiSetCharSet(PS,Old);
  WinReleasePS(PS);
  Point.X := PosX;
  Point.Y := PosY;
  if Window <> nil then WinMapWindowPoints(Window^.HWindow,HWnd_Desktop,Point,1);
  if (PosInfo and tip_Bottom = tip_Bottom) or (PosInfo and tip_Top = tip_Top) then
  begin
   if PosInfo and tip_Center = tip_Center then Attr.X := Point.X+(PosW-Attr.W) div 2
   else if PosInfo and tip_xLeft = tip_xLeft then Attr.X := Point.X
   else if PosInfo and tip_xRight = tip_xRight then Attr.X := Point.X+PosW-Attr.W;
   ScreenW := WinQuerySysValue(HWnd_Desktop,sv_cxScreen);
   if Attr.X+Attr.W > ScreenW then Attr.X := ScreenW-Attr.W else if Attr.X < 0 then Attr.X := 0;
   if PosInfo and tip_Bottom = tip_Bottom then
   begin
    Attr.Y := Point.Y-5-Attr.H;
    if Attr.Y < 0 then
    begin
     Attr.Y := Point.Y+PosH+5;
     ScreenH := WinQuerySysValue(HWnd_Desktop,sv_cyScreen);
     if Attr.Y+Attr.H > ScreenH then Attr.Y := 0;
    end;
   end else
   begin
    Attr.Y := Point.Y+PosH+5;
    ScreenH := WinQuerySysValue(HWnd_Desktop,sv_cyScreen);
    if Attr.Y+Attr.H > ScreenH then
    begin
     Attr.Y := Point.Y-5-Attr.H;
     if Attr.Y < 0 then Attr.Y := ScreenH-Attr.H;
    end;
   end;
  end else if (PosInfo and tip_Left = tip_Left) or (PosInfo and tip_Right = tip_Right) then
  begin
   if PosInfo and tip_Center = tip_Center then Attr.Y := Point.Y+(PosH-Attr.H) div 2
   else if PosInfo and tip_yBottom = tip_yBottom then Attr.Y := Point.Y
   else if PosInfo and tip_yTop = tip_yTop then Attr.Y := Point.Y+PosH-Attr.H;
   ScreenH := WinQuerySysValue(HWnd_Desktop,sv_cyScreen);
   if Attr.Y+Attr.H > ScreenH then Attr.Y := ScreenH-Attr.H else if Attr.Y < 0 then Attr.Y := 0;
   if PosInfo and tip_Right = tip_Right then
   begin
    Attr.X := Point.X+PosW+5;
    ScreenW := WinQuerySysValue(HWnd_Desktop,sv_cxScreen);
    if Attr.X+Attr.W > ScreenW then
    begin
     Attr.X := Point.X-Attr.W-5;
     if Attr.X < 0 then Attr.X := ScreenW-Attr.W;
    end;
   end else
   begin
    Attr.X := Point.X-Attr.W-5;
    if Attr.X < 0 then
    begin
     Attr.X := Point.X+PosW+5;
     ScreenW := WinQuerySysValue(HWnd_Desktop,sv_cxScreen);
     if Attr.X+Attr.W > ScreenW then Attr.X := 0;
    end;
   end;
  end;
  Attr.Style := Attr.Style or fs_NoByteAlign;
  InAdjust := false;
  SetupWindowDone := false;
end;

Constructor TTipWindow.Init2(aText : PChar;aWindow : HWnd;aPosX,aPosY,aPosW,aPosH : LongInt;aPosInfo : LongInt);
 var
  PS : HPS;
  Old : LongInt;
  Point : PointL;
  ScreenW,ScreenH : LongInt;
  Len : LongInt;
 begin
  inherited Init(nil,aText);
  Window := nil;
  WindowHandle := aWindow;
  PosX := aPosX;
  PosY := aPosY;
  PosW := aPosW;
  PosH := aPosH;
  PosInfo := aPosInfo;
  ParentFont := PosInfo and tip_ParentFont = tip_ParentFont;
  if not ParentFont then
  begin
   FillChar(Font,SizeOf(Font),0);
   with Font do
   begin
    usRecordLength := SizeOf(Font);
    lMatch := 0;
    fsFontUse := fattr_FontUse_Outline;
    StrCopy(szFaceName,'Helv');
    lMaxBaselineExt := 8;
    lAveCharWidth := 8;
   end;
   PS := WinGetPS(WindowHandle);
   GpiCreateLogFont(PS,nil,1,Font);
   Old := GpiQueryCharSet(PS);
   GpiSetCharSet(PS,1);
  end else PS := WinGetPS(WindowHandle);
  Len := StrLen(aText);
  Attr.W := GetTextWidth(PS,aText,Len)+2+4;
  Attr.H := GetTextHeight(PS,aText,Len)+2;
  if not ParentFont then GpiSetCharSet(PS,Old);
  WinReleasePS(PS);
  Point.X := PosX;
  Point.Y := PosY;
  WinMapWindowPoints(WindowHandle,HWnd_Desktop,Point,1);
  if (PosInfo and tip_Bottom = tip_Bottom) or (PosInfo and tip_Top = tip_Top) then
  begin
   if PosInfo and tip_Center = tip_Center then Attr.X := Point.X+(PosW-Attr.W) div 2
   else if PosInfo and tip_xLeft = tip_xLeft then Attr.X := Point.X
   else if PosInfo and tip_xRight = tip_xRight then Attr.X := Point.X+PosW-Attr.W;
   ScreenW := WinQuerySysValue(HWnd_Desktop,sv_cxScreen);
   if Attr.X+Attr.W > ScreenW then Attr.X := ScreenW-Attr.W else if Attr.X < 0 then Attr.X := 0;
   if PosInfo and tip_Bottom = tip_Bottom then
   begin
    Attr.Y := Point.Y-5-Attr.H;
    if Attr.Y < 0 then
    begin
     Attr.Y := Point.Y+PosH+5;
     ScreenH := WinQuerySysValue(HWnd_Desktop,sv_cyScreen);
     if Attr.Y+Attr.H > ScreenH then Attr.Y := 0;
    end;
   end else
   begin
    Attr.Y := Point.Y+PosH+5;
    ScreenH := WinQuerySysValue(HWnd_Desktop,sv_cyScreen);
    if Attr.Y+Attr.H > ScreenH then
    begin
     Attr.Y := Point.Y-5-Attr.H;
     if Attr.Y < 0 then Attr.Y := ScreenH-Attr.H;
    end;
   end;
  end else if (PosInfo and tip_Left = tip_Left) or (PosInfo and tip_Right = tip_Right) then
  begin
   if PosInfo and tip_Center = tip_Center then Attr.Y := Point.Y+(PosH-Attr.H) div 2
   else if PosInfo and tip_yBottom = tip_yBottom then Attr.Y := Point.Y
   else if PosInfo and tip_yTop = tip_yTop then Attr.Y := Point.Y+PosH-Attr.H;
   ScreenH := WinQuerySysValue(HWnd_Desktop,sv_cyScreen);
   if Attr.Y+Attr.H > ScreenH then Attr.Y := ScreenH-Attr.H else if Attr.Y < 0 then Attr.Y := 0;
   if PosInfo and tip_Right = tip_Right then
   begin
    Attr.X := Point.X+PosW+5;
    ScreenW := WinQuerySysValue(HWnd_Desktop,sv_cxScreen);
    if Attr.X+Attr.W > ScreenW then
    begin
     Attr.X := Point.X-Attr.W-5;
     if Attr.X < 0 then Attr.X := ScreenW-Attr.W;
    end;
   end else
   begin
    Attr.X := Point.X-Attr.W-5;
    if Attr.X < 0 then
    begin
     Attr.X := Point.X+PosW+5;
     ScreenW := WinQuerySysValue(HWnd_Desktop,sv_cxScreen);
     if Attr.X+Attr.W > ScreenW then Attr.X := 0;
    end;
   end;
  end;
  Attr.Style := Attr.Style or fs_NoByteAlign;
  InAdjust := false;
  SetupWindowDone := false;
end;

Procedure TTipWindow.SetupWindow;
 Procedure SetParentFont;
  var
   ID : LongInt;
   Char100 : array[0..100]of Char;
  begin
   if WindowHandle = 0 then Exit;
   WinQueryPresParam(WindowHandle,pp_FontNameSize,pp_FontNameSize,@ID,SizeOf(Char100),@Char100,0);
   WinSetPresParam(HWindow,pp_FontNameSize,StrLen(Char100)+1,@Char100);
 end;
 begin
  if ParentFont then SetParentFont;
  inherited SetupWindow;
  SetZOrderTop;
  SetupWindowDone := True;
  WinStartTimer(HAnchor,HWindow,100,100);
end;

Procedure TTipWindow.SaveWindow;
 begin
  WinStopTimer(HAnchor,HWindow,100);
  inherited SaveWindow;
end;

Procedure TTipWindow.SetText(aText : PChar);
 var
  PS : HPS;
  Point : PointL;
  FM : FontMetrics;
 begin
  if ((Attr.Title = nil) and (aText <> nil)) or ((aText = nil) and (Attr.Title <> nil)) or (StrComp(Attr.Title,aText) <> 0) then
  begin
   if HWindow <> 0 then
   begin
    PS := WinGetPS(HWindow);
    if not ParentFont then
    begin
     if GpiSetCharSet(PS,1) then
     begin
      GpiSetCharSet(PS,0);
      GpiDeleteSetID(PS,1);
     end;
     GpiCreateLogFont(PS,nil,1,Font);
     GpiSetCharSet(PS,1);
    end;
    GpiQueryFontMetrics(PS,SizeOf(FM),FM);
    if Attr.Title <> nil then
    begin
     if PosInfo and tip_TextCenter = tip_TextCenter then
     begin
      Point.X := 2+(Attr.W-4-GetTextWidth(PS,Attr.Title,StrLen(Attr.Title))) div 2;
      Point.Y := 1+FM.lXHeight div 2;
     end else if PosInfo and tip_TextRight = tip_TextRight then
     begin
      Point.X := Attr.W-GetTextWidth(PS,Attr.Title,StrLen(Attr.Title))-2;
      Point.Y := 1+FM.lXHeight div 2;
     end else
     begin
      Point.X := 2;
      Point.Y := 1+FM.lXHeight div 2;
     end;
     GpiSetColor(PS,clr_Yellow);
     GpiCharStringAt(PS,Point,StrLen(Attr.Title),Attr.Title);
    end;
    SetCaption(aText);
    if aText <> nil then
    begin
     GpiSetColor(PS,clr_Black);
     if PosInfo and tip_TextCenter = tip_TextCenter then
     begin
      Point.X := 2+(Attr.W-4-GetTextWidth(PS,Attr.Title,StrLen(Attr.Title))) div 2;
      Point.Y := 1+FM.lXHeight div 2;
     end else if PosInfo and tip_TextRight = tip_TextRight then
     begin
      Point.X := Attr.W-GetTextWidth(PS,Attr.Title,StrLen(Attr.Title))-2;
      Point.Y := 1+FM.lXHeight div 2;
     end else
     begin
      Point.X := 2;
      Point.Y := 1+FM.lXHeight div 2;
     end;
     GpiCharStringAt(PS,Point,StrLen(Attr.Title),Attr.Title);
    end;
    WinReleasePS(PS);
   end else SetCaption(aText);
  end;
end;

Function TTipWindow.GetText : PChar;
 begin
  GetText := Text;
end;

Procedure TTipWindow.Paint(PS : HPS;var Rect : RectL);
 var
  Point : PointL;
  FM : FontMetrics;
 begin
  WinFillRect(PS,Rect,clr_Yellow);
  GpiSetColor(PS,clr_Black);
  Point.X := 0;
  Point.Y := 0;
  GpiMove(PS,Point);
  Point.X := Attr.W-1;
  GpiLine(PS,Point);
  Point.Y := Attr.H-1;
  GpiLine(PS,Point);
  Point.X := 0;
  GpiLine(PS,Point);
  Point.Y := 0;
  GpiLine(PS,Point);
  if not ParentFont then
  begin
   if GpiSetCharSet(PS,1) then
   begin
    GpiSetCharSet(PS,0);
    GpiDeleteSetID(PS,1);
   end;
   GpiCreateLogFont(PS,nil,1,Font);
   GpiSetCharSet(PS,1);
  end;
  GpiQueryFontMetrics(PS,SizeOf(FM),FM);
  if PosInfo and tip_TextCenter = tip_TextCenter then
  begin
   Point.X := 2+(Attr.W-4-GetTextWidth(PS,Attr.Title,StrLen(Attr.Title))) div 2;
   Point.Y := 1+FM.lXHeight div 2;
  end else if PosInfo and tip_TextRight = tip_TextRight then
  begin
   Point.X := Attr.W-GetTextWidth(PS,Attr.Title,StrLen(Attr.Title))-2;
   Point.Y := 1+FM.lXHeight div 2;
  end else
  begin
   Point.X := 2;
   Point.Y := 1+FM.lXHeight div 2;
  end;
  GpiCharStringAt(PS,Point,StrLen(Attr.Title),Attr.Title);
end;

Procedure TTipWindow.WMTimer(var Msg : TMessage);
 begin
  SetZOrderTop;
end;

{ TToolInfo }

Constructor TToolInfo.Init(acbSize : LongInt;aWindow : HWnd;aPointer : PWindow;aPos1,aPos2,aW,aH : LongInt;aTouch,aVisible : Bool;aInfoText : PChar);
 begin
  Inherited Init;
  cbSize := acbSize;
  Window := aWindow;
  Pointer := aPointer;
  Pos1 := aPos1;
  Pos2 := aPos2;
  W := aW;
  H := aH;
  Touch := aTouch;
  Visible := aVisible;
  InfoText := aInfoText;
  Sizeable := false;
  Direction := 0;
  OldSize.X := 0;
  OldSize.Y := 0;
end;

Destructor TToolInfo.Done;
 begin
  if InfoText <> nil then StrDispose(InfoText);
  inherited Done;
end;

Function TToolInfo.GetInfoText : PChar;
 begin
  GetInfoText := InfoText;
end;

Procedure TToolInfo.SetInfoText(aInfoText : PChar);
 begin
  if InfoText <> nil then StrDispose(InfoText);
  InfoText := aInfoText;
end;

Function TToolInfo.GetSizeable : Bool;
 begin
  GetSizeable := Sizeable;
end;

Procedure TToolInfo.SetSizeable(aSizeable : Bool);
 begin
  Sizeable := aSizeable;
end;

Procedure TToolInfo.EnableSizeable(aDirection : LongInt;aMinSize : PointL);
 begin
  Sizeable := True;
  Direction := aDirection;
  MinSize := aMinSize;
end;

Procedure TToolInfo.DisableSizeable;
 begin
  Sizeable := false;
end;

{ TToolBar }

Constructor TToolBar.Init(aParent : PWindowsObject;aMode : LongInt);
 begin
  inherited Init(aParent,nil);
  Mode := aMode;
  Attr.ID := fid_ToolBar;
  Attr.Style := ws_Visible or ws_ClipChildren or ws_SyncPaint;
  Distance := 6;
  Space := 10;
  LastPos := 0;
  Align := tba_Bottom;
  Tools := New(PCollection,Init(10,10));
  RBtnDrag := false;
  DrawFrame := True;
  DrawInvertedFrame := false;
  MouseEnter := false;
  DrawSeparators := false;
  ToolBarUpdate := True;
  InSize := false;
  SizePoint.X := 0;
  SizePoint.Y := 0;
  LastSizePoint := SizePoint;
  SizeTool := nil;
  SizeNr := 0;
  HorzPtr := 0;
  VertPtr := 0;
end;

Constructor TToolBar.InitResource(aParent : PWindowsObject;anID,aMode : LongInt);
 begin
  inherited InitResource(aParent,anID);
  Mode := aMode;
  Distance := 6;
  Space := 10;
  LastPos := 0;
  Align := tba_Bottom;
  Tools := New(PCollection,Init(10,10));
  RBtnDrag := false;
  DrawFrame := True;
  DrawInvertedFrame := false;
  MouseEnter := false;
  DrawSeparators := false;
  ToolBarUpdate := True;
  InSize := false;
  SizePoint.X := 0;
  SizePoint.Y := 0;
  LastSizePoint := SizePoint;
  SizeTool := nil;
  SizeNr := 0;
  HorzPtr := 0;
  VertPtr := 0;
end;

Destructor TToolBar.Done;
 begin
  Dispose(Tools,Done);
  inherited Done;
end;

Constructor TToolBar.Load(var S : TStream);
 begin
  inherited Load(S);
  S.Read(Mode,SizeOf(Mode));
  S.Read(Distance,SizeOf(Distance));
  S.Read(Space,SizeOf(Space));
  LastPos := 0;
  S.Read(Align,SizeOf(Align));
  Tools := New(PCollection,Init(10,10));
  RBtnDrag := false;
  S.Read(DrawFrame,SizeOf(DrawFrame));
  S.Read(DrawInvertedFrame,SizeOf(DrawInvertedFrame));
  MouseEnter := false;
  S.Read(DrawSeparators,SizeOf(DrawSeparators));
  ToolBarUpdate := True;
  InSize := false;
  SizePoint.X := 0;
  SizePoint.Y := 0;
  LastSizePoint := SizePoint;
  SizeTool := nil;
  SizeNr := 0;
  HorzPtr := 0;
  VertPtr := 0;
end;

Procedure TToolBar.Store(var S : TStream);
 begin
  inherited Store(S);
  S.Write(Mode,SizeOf(Mode));
  S.Write(Distance,SizeOf(Distance));
  S.Write(Space,SizeOf(Space));
  S.Write(Align,SizeOf(Align));
  S.Write(DrawFrame,SizeOf(DrawFrame));
  S.Write(DrawInvertedFrame,SizeOf(DrawInvertedFrame));
  S.write(DrawSeparators,SizeOf(DrawSeparators));
end;

Function TToolBar.GetClassName : PChar;
 begin
  GetClassName := 'CB ToolBar';
end;

Procedure TToolBar.PutChildren(var S : TStream);
 var
  x : LongInt;
 begin
  x := 0;
  S.Write(x,SizeOf(x));
end;

Function TToolBar.Format(Param : Pointer;Items : SmallWord;Client,Control : PSwp;ClientRect : PRectL) : Bool;
 var
  x : LongInt;
  Swap : PSwp;
  ScrollBar : HWnd;
  BothScroller : Bool;
  aSize : LongInt;
 begin
  inherited Format(Param,Items,Client,Control,ClientRect);
  if not WinIsWindowVisible(HWindow) then
  begin
   Format := false;
   Exit;
  end else Format := True;
  if Mode = tm_Top then
  begin
   Control^.X := Client^.X;
   Control^.cX := Client^.cX;
   Control^.Y := Client^.Y+Client^.cY-Attr.H;
   Control^.cY := Attr.H;
   Dec(Client^.cY,Attr.H);
   if ClientRect <> nil then Dec(ClientRect^.yTop,Attr.H);
   if (PFrameWindow(Parent)^.flCreate and fcf_VertScroll) = fcf_VertScroll then
   begin
    ScrollBar := GetVertScroll(GetHParent);
    for x := 0 to Items-2 do
    begin
     Swap := @PSwpArray(Param)^[x];
     if Swap^.Wnd = ScrollBar then
     begin
      Inc(Control^.cX,Swap^.cX-1);
      Dec(Swap^.cY,Control^.cY);
     end;
    end;
   end;
  end else if Mode = tm_Bottom then
  begin
   Control^.X := Client^.X;
   Control^.cX := Client^.cX;
   Control^.Y := Client^.Y;
   Control^.cY := Attr.H;
   Inc(Client^.Y,Attr.H);
   Dec(Client^.cY,Attr.H);
   if ClientRect <> nil then Inc(ClientRect^.yBottom,Attr.H);
   if (PFrameWindow(Parent)^.flCreate and fcf_HorzScroll) = fcf_HorzScroll then
   begin
    BothScroller := True;
    ScrollBar := GetHorzScroll(GetHParent);
    for x := 0 to Items-2 do
    begin
     Swap := @PSwpArray(Param)^[x];
     if Swap^.Wnd = ScrollBar then
     begin
      Dec(Control^.Y,Swap^.cY-1);
      Inc(Swap^.Y,Control^.cY);
      aSize := Swap^.cY;
     end;
    end;
   end else BothScroller := false;
   if (PFrameWindow(Parent)^.flCreate and fcf_VertScroll) = fcf_VertScroll then
   begin
    ScrollBar := GetVertScroll(GetHParent);
    for x := 0 to Items-2 do
    begin
     Swap := @PSwpArray(Param)^[x];
     if Swap^.Wnd = ScrollBar then
     begin
      Inc(Control^.cX,Swap^.cX-1);
      Inc(Swap^.Y,Control^.cY);
      Dec(Swap^.cY,Control^.cY);
      if BothScroller then
      begin
       Dec(Swap^.Y,aSize-1);
       Inc(Swap^.cY,aSize-1);
      end;
     end;
    end;
   end;
  end else if Mode = tm_Left then
  begin
   Control^.X := Client^.X;
   Control^.cX := Attr.W;
   Control^.Y := Client^.Y;
   Control^.cY := Client^.cY;
   Inc(Client^.X,Control^.cX);
   Dec(Client^.cX,Control^.cX);
   if ClientRect <> nil then Inc(ClientRect^.xLeft,Control^.cX);
   if (PFrameWindow(Parent)^.flCreate and fcf_HorzScroll) = fcf_HorzScroll then
   begin
    ScrollBar := GetHorzScroll(GetHParent);
    for x := 0 to Items-2 do
    begin
     Swap := @PSwpArray(Param)^[x];
     if Swap^.Wnd = ScrollBar then
     begin
      Dec(Control^.Y,Swap^.cY-1);
      Inc(Control^.cY,Swap^.cY-1);
      Inc(Swap^.X,Control^.cX);
      Dec(Swap^.cX,Control^.cX);
     end;
    end;
   end;
  end else if Mode = tm_Right then
  begin
   Control^.X := Client^.X+Client^.cX-Attr.W;
   Control^.cX := Attr.W;
   Control^.Y := Client^.Y;
   Control^.cY := Client^.cY;
   Dec(Client^.cX,Control^.cX);
   if ClientRect <> nil then Dec(ClientRect^.xRight,Control^.cX);
   if (PFrameWindow(Parent)^.flCreate and fcf_HorzScroll) = fcf_HorzScroll then
   begin
    BothScroller := True;
    ScrollBar := GetHorzScroll(GetHParent);
    for x := 0 to Items-2 do
    begin
     Swap := @PSwpArray(Param)^[x];
     if Swap^.Wnd = ScrollBar then
     begin
      Dec(Control^.Y,Swap^.cY-1);
      Inc(Control^.cY,Swap^.cY-1);
      Dec(Swap^.cX,Control^.cX);
      aSize :=Swap^.cY;
      Break;
     end;
    end;
   end else BothScroller := false;
   if (PFrameWindow(Parent)^.flCreate and fcf_VertScroll) = fcf_VertScroll then
   begin
    ScrollBar := GetVertScroll(GetHParent);
    for x := 0 to Items-2 do
    begin
     Swap := @PSwpArray(Param)^[x];
     if Swap^.Wnd = ScrollBar then
     begin
      Inc(Control^.X,Swap^.cX-1);
      Dec(Swap^.X,Control^.cX);
      if BothScroller then
      begin
       Dec(Swap^.Y,aSize-1);
       Inc(Swap^.cY,aSize-1);
      end;
     end;
    end;
   end;
  end else Format := false;
end;

Function TToolBar.CalcFrameRect(Rect : PRectL;IsFrame : Bool) : Bool;
 begin
  if IsFrame then
  begin
   CalcFrameRect := True;
   Case Mode of
    tm_Top: Inc(Rect^.yTop,Attr.H);
    tm_Right: Inc(Rect^.xRight,Attr.W);
    tm_Bottom: Dec(Rect^.yBottom,Attr.H);
    tm_Left: Dec(Rect^.xLeft,Attr.W);
    else CalcFrameRect := false;
   end;
  end else
  begin
   CalcFrameRect := True;
   Case Mode of
    tm_Top: Dec(Rect^.yTop,Attr.H);
    tm_Right: Dec(Rect^.xRight,Attr.W);
    tm_Bottom: Inc(Rect^.yBottom,Attr.H);
    tm_Left: Inc(Rect^.xLeft,Attr.W);
    else CalcFrameRect := false;
   end;
  end;
end;

Function TToolBar.GetMinHeight : LongInt;
 begin
  if (Mode = tm_Top) or (Mode = tm_Bottom) then GetMinHeight := Attr.H else GetMinHeight := 0;
end;

Function TToolBar.GetMinWidth : LongInt;
 begin
  if (Mode = tm_Right) or (Mode = tm_Left) then GetMinWidth := Attr.W else GetMinWidth := 0;
end;

Procedure TToolBar.EnableDrawFrame;
 begin
  if not DrawFrame then
  begin
   DrawFrame := True;
   if HWindow <> 0 then WinInvalidateRect(HWindow,nil,True);
  end;
end;

Procedure TToolBar.DisableDrawFrame;
 begin
  if DrawFrame then
  begin
   DrawFrame := false;
   if HWindow <> 0 then WinInvalidateRect(HWindow,nil,True);
  end;
end;

Function TToolBar.GetDrawFrame : Bool;
 begin
  GetDrawFrame := DrawFrame;
end;

Function TToolBar.SetDrawFrame(SwitchOn : Bool) : Bool;
 begin
  SetDrawFrame := DrawFrame;
  if DrawFrame <> SwitchOn then
  begin
   DrawFrame := SwitchOn;
   if HWindow <> 0 then WinInvalidateRect(HWindow,nil,True);
  end;
end;

Procedure TToolBar.EnableDrawInvertedFrame;
 begin
  if not DrawInvertedFrame then
  begin
   DrawInvertedFrame := True;
   if DrawFrame and (HWindow <> 0) then WinInvalidateRect(HWindow,nil,True);
  end;
end;

Procedure TToolBar.DisableDrawInvertedFrame;
 begin
  if DrawInvertedFrame then
  begin
   DrawInvertedFrame := false;
   if DrawFrame and (HWindow <> 0) then WinInvalidateRect(HWindow,nil,True);
  end;
end;

Function TToolBar.GetDrawInvertedFrame : Bool;
 begin
  GetDrawInvertedFrame := DrawInvertedFrame;
end;

Function TToolBar.SetDrawInvertedFrame(SwitchOn : Bool) : Bool;
 begin
  SetDrawInvertedFrame := DrawInvertedFrame;
  if DrawInvertedFrame <> SwitchOn then
  begin
   DrawInvertedFrame := SwitchOn;
   if DrawFrame and (HWindow <> 0) then WinInvalidateRect(HWindow,nil,True);
  end;
end;

Procedure TToolBar.EnableDrawSeparators;
 begin
  if not DrawSeparators then
  begin
   DrawSeparators := True;
   if HWindow <> 0 then WinInvalidateRect(HWindow,nil,True);
  end;
end;

Procedure TToolBar.DisableDrawSeparators;
 begin
  if DrawSeparators then
  begin
   DrawSeparators := false;
   if HWindow <> 0 then WinInvalidateRect(HWindow,nil,True);
  end;
end;

Function TToolBar.GetDrawSeparators : Bool;
 begin
  GetDrawSeparators := DrawSeparators;
end;

Function TToolBar.SetDrawSeparators(SwitchOn : Bool) : Bool;
 begin
  SetDrawSeparators := DrawSeparators;
  if DrawSeparators <> SwitchOn then
  begin
   DrawSeparators := SwitchOn;
   if HWindow <> 0 then WinInvalidateRect(HWindow,nil,True);
  end;
end;

Procedure TToolBar.SetPointers(aHorzPtr,aVertPtr : HPointer);
 begin
  HorzPtr := aHorzPtr;
  VertPtr := aVertPtr;
end;

Procedure TToolBar.Paint(PS : HPS;var Rect : RectL);
 var
  Point : Pointl;
 Procedure DoDrawSeparators;
  var
   x : LongInt;
  Procedure DrawHorz(Tool : PToolInfo);
   var
    Point : PointL;
   begin
    if (x > 0) and not Tool^.Touch then
    begin
     Point.X := Tool^.Pointer^.Attr.X-Space+(Space-2) div 2;
     if DrawFrame or (Mode = tm_Top) then Point.Y := 1+Distance else Point.Y := Distance;
     GpiSetColor(PS,clr_DarkGray);
     GpiMove(PS,Point);
     if DrawFrame or (Mode = tm_Bottom) then Point.Y := Attr.H-2-Distance else Point.Y := Attr.H-1-Distance;
     GpiLine(PS,Point);
     Inc(Point.X);
     GpiSetColor(PS,clr_White);
     GpiMove(PS,Point);
     if DrawFrame or (Mode = tm_Top) then Point.Y := 1+Distance else Point.Y := Distance;
     GpiLine(PS,Point);
    end;
    Inc(x);
  end;
  Procedure DrawVert(Tool : PToolInfo);
   var
    Point : PointL;
   begin
    if (x > 0) and not Tool^.Touch then
    begin
     Point.Y := Tool^.Pointer^.Attr.Y+Tool^.Pointer^.Attr.H+Space-(Space+2) div 2;
     if DrawFrame or (Mode = tm_Right) then Point.X := 1+Distance else Point.X := Distance;
     GpiSetColor(PS,clr_White);
     GpiMove(PS,Point);
     if DrawFrame or (Mode = tm_Left) then Point.X := Attr.W-2-Distance else Point.X := Attr.W-1-Distance;
     GpiLine(PS,Point);
     Inc(Point.Y);
     GpiSetColor(PS,clr_DarkGray);
     GpiMove(PS,Point);
     if DrawFrame or (Mode = tm_Right) then Point.X := 1+Distance else Point.X := Distance;
     GpiLine(PS,Point);
    end;
    Inc(x);
  end;
  begin
   x := 0;
   Case Mode of
    tm_Top,tm_Bottom: Tools^.ForEach(@DrawHorz);
    tm_Left,tm_Right: Tools^.ForEach(@DrawVert);
   end;
 end;
 begin
  WinFillRect(PS,Rect,sysclr_DialogBackGround);
  if DrawFrame then
  begin
   if DrawInvertedFrame then GpiSetColor(PS,clr_White) else GpiSetColor(PS,clr_DarkGray);
   Point.X := 0;
   Point.Y := 0;
   GpiMove(PS,Point);
   Point.X := Attr.W-1;
   GpiLine(PS,Point);
   Point.Y := Attr.H-2;
   GpiLine(PS,Point);
   Point.Y := Attr.H-1;
   GpiMove(PS,Point);
   if DrawInvertedFrame then GpiSetColor(PS,clr_DarkGray) else GpiSetColor(PS,clr_White);
   Point.X := 0;
   GpiLine(PS,Point);
   Point.Y := 0;
   GpiLine(PS,Point);
  end else
  Case Mode of
   tm_Top: begin
            GpiSetColor(PS,clr_DarkGray);
            Point.X := 0;
            Point.Y := 0;
            GpiMove(PS,Point);
            Point.X := Attr.W;
            GpiLine(PS,Point);
           end;
   tm_Bottom: begin
               GpiSetColor(PS,clr_DarkGray);
               Point.X := 0;
               Point.Y := Attr.H-1;
               GpiMove(PS,Point);
               Point.X := Attr.W;
               GpiLine(PS,Point);
              end;
   tm_Left: begin
             GpiSetColor(PS,clr_DarkGray);
             Point.X := Attr.W-1;
             Point.Y := 0;
             GpiMove(PS,Point);
             Point.Y := Attr.H-1;
             GpiLine(PS,Point);
            end;
   tm_Right: begin
              GpiSetColor(PS,clr_DarkGray);
              Point.X := 0;
              Point.Y := 0;
              GpiMove(PS,Point);
              Point.Y := Attr.H-1;
              GpiLine(PS,Point);
             end;
  end;
  if DrawSeparators then DoDrawSeparators;
end;

Procedure TToolBar.EnableToolBarUpdate;
 begin
  if not ToolBarUpdate then
  begin
   ToolBarUpdate := True;
   MoveTools(false);
  end;
end;

Procedure TToolBar.DisableToolBarUpdate;
 begin
  ToolBarUpdate := false;
end;

Function TToolBar.AddTool(aTool : PWindow;Touch : Bool) : Bool;
 const
  NullPoint : PointL = (X:0;Y:0);
 begin
  AddTool := AddTool2(aTool,aTool^.Attr.W,aTool^.Attr.H,Touch,True,nil,false,0,NullPoint);
end;

Function TToolBar.AddTool2(aTool : PWindow;aWidth,aHeight : LongInt;aTouch,aVisible : Bool;aInfoText : PChar;aSizeable : Bool;aDirection : LongInt;aMinSize : PointL) : Bool;
 var
  aPos1,aPos2 : LongInt;
  MustAlign : Bool;
 Procedure AddToolInfo;
  var
   Tool : PToolInfo;
  begin
   Tool := New(PToolInfo,Init(SizeOf(TToolInfo),aTool^.HWindow,aTool,aPos1,aPos2,aWidth,aHeight,aTouch,aVisible,aInfoText));
   if aSizeable then Tool^.EnableSizeable(aDirection,aMinSize);
   Tools^.Insert(Tool);
   if Tools^.GetCount = 1 then Tool^.Touch := True;
 end;
 begin
  AddTool2 := false;
  if aTool = nil then Exit;
  if ToolBarUpdate then
  begin
   if ChildNr = 1 then aPos1 := Distance else if aTouch then aPos1 := LastPos else aPos1 := LastPos+Space;
   aPos2 := Distance;
   MustAlign := false;
   if (Mode = tm_Top) or (Mode = tm_Bottom) then
   begin
    LastPos := aPos1+aWidth;
    if aHeight+2*Distance > Attr.H then
    begin
     Attr.H := aHeight+2*Distance;
     aTool^.Attr.X := aPos1;
     aTool^.Attr.Y := aPos2-aTool^.Attr.H+aHeight;
     MustAlign := True;
    end else
    begin
     aTool^.Attr.X := aPos1;
     Case Align of
      tba_Bottom: aTool^.Attr.Y := aPos2-aTool^.Attr.H+aHeight;
      tba_Top: aTool^.Attr.Y := Attr.H-aPos2-aTool^.Attr.H;
      tba_Center: aTool^.Attr.Y :=aPos2-aTool^.Attr.H+aHeight+(Attr.H-2*aPos2-aHeight) div 2;
     end;
    end;
   end else
   begin
    LastPos := aPos1+aHeight;
    if aWidth+2*Distance > Attr.W then
    begin
     Attr.W := aWidth+2*Distance;
     aTool^.Attr.X := aPos2;
     aTool^.Attr.Y := Attr.H-aPos1-aTool^.Attr.H;
     MustAlign := True;
    end else
    begin
     aTool^.Attr.Y := Attr.H-aPos1-aTool^.Attr.H;
     Case Align of
      tba_Left: aTool^.Attr.X := aPos2;
      tba_Right: aTool^.Attr.X := Attr.W-aPos2-aWidth;
      tba_Center: aTool^.Attr.X := aPos2+(Attr.W-2*aPos2-aWidth) div 2;
     end;
    end;
   end;
  end else
  begin
   aPos1 := 0;
   aPos2 := 0;
   aTool^.Attr.Style := aTool^.Attr.Style and not ws_Visible;
   aTool^.Attr.Y := -aTool^.Attr.H-10;
  end;
  aTool^.Attr.Style := aTool^.Attr.Style or ws_ClipSiblings;
  if Application^.MakeWindow(aTool) = nil then Exit;
  aTool^.EnableMouseEnterLeave;
  AddToolInfo;
  if ToolBarUpdate then
  begin
   if MustAlign then
   begin
    UpdateFrame;
    DoAlign;
   end else WinInvalidateRect(HWindow,nil,false);
  end;
  AddTool2 := True;
end;

Procedure TToolBar.MoveTools(NewPosition : Bool);
 var
  First : Bool;
  NewW : LongInt;
  NewH : LongInt;
 Procedure MoveTool(aTool : PToolInfo);
  var
   x : LongInt;
  begin
   if not aTool^.Touch and not First then Inc(LastPos,Space);
   First := false;
   aTool^.Pos1 := LastPos;
   if (Mode = tm_Left) or (Mode = tm_Right) then
   begin
    x := aTool^.W+2*Distance;
    if x > NewW then NewW := x;
    LastPos := aTool^.Pos1+aTool^.H;
   end else
   begin
    x := aTool^.H+2*Distance;
    if x > NewH then NewH := x;
    LastPos := aTool^.Pos1+aTool^.W;
   end;
 end;
 var
  MustRedraw : Bool;
 begin
  if not ToolBarUpdate then Exit;
  NewW := 0;
  NewH := 0;
  LastPos := Distance;
  First := True;
  Tools^.ForEach(@MoveTool);
  if NewPosition then
  begin
   Attr.W := NewW;
   Attr.H := NewH;
   UpdateFrame;
   DoAlign;
   Exit;
  end;
  MustRedraw := false;
  if (Mode = tm_Left) or (Mode = tm_Right) then
  begin
   if NewW <> Attr.W then
   begin
    Attr.W := NewW;
    UpdateFrame;
   end else MustRedraw := True;
  end else if (Mode = tm_Top) or (Mode = tm_Bottom) then
  begin
   if NewH <> Attr.H then
   begin
    Attr.H := NewH;
    UpdateFrame;
   end else MustRedraw := True;
  end;
{  if MustUpdateFrame and MustRedraw then
  begin
shownr(hwindow,1);
   UpdateFrame;
shownr(hwindow,2);
   DoAlign;
shownr(hwindow,3);
   WinInvalidateRect(HWindow,nil,false);
   Exit;
  end;}
  DoAlign;
  if MustRedraw then WinInvalidateRect(HWindow,nil,false);
end;

Function TToolBar.InsertTool(aTool : PWindow;Touch : Bool;Pos : LongInt) : Bool;
 begin
  InsertTool := InsertTool2(aTool,aTool^.Attr.W,aTool^.Attr.H,Touch,True,nil,Pos);
end;

Function TToolBar.InsertTool2(aTool : PWindow;aWidth,aHeight : LongInt;aTouch,aVisible : Bool;aInfoText : PChar;Pos : LongInt) : Bool;
 var
  PrevTool,Tool : PToolInfo;
  aPos1,aPos2 : LongInt;
 begin
  InsertTool2 := false;
  if aTool = nil then Exit;
  if ToolBarUpdate then
  begin
   PrevTool := Tools^.At(Pos);
   aPos1 := PrevTool^.Pos1;
   aPos2 := Distance;
   if (Mode = tm_Top) or (Mode = tm_Bottom) then Inc(aPos1,PrevTool^.W) else Inc(aPos1,PrevTool^.H);
   if aTouch then Inc(aPos1,Space);
  end else
  begin
   aPos1 := 0;
   aPos2 := 0;
   aTool^.Attr.Style := aTool^.Attr.Style and not ws_Visible;
   aTool^.Attr.Y := -aTool^.Attr.H-10;
  end;
  aTool^.Attr.Style := aTool^.Attr.Style or ws_ClipSiblings;
  if Application^.MakeWindow(aTool) = nil then Exit;
  aTool^.EnableMouseEnterLeave;
  Tool := New(PToolInfo,Init(SizeOf(TToolInfo),aTool^.HWindow,aTool,aPos1,aPos2,aWidth,aHeight,aTouch,True,nil));
  Tools^.AtInsert(Pos-1,Tool);
  MoveTools(false);
  InsertTool2 := True;
end;

Function TToolBar.DeleteTool(ID : LongInt) : Bool;
 var
  Pos : LongInt;
 Function FindID(aTool : PToolInfo) : Bool;
  begin
   Inc(Pos);
   FindID := aTool^.Pointer^.GetID = ID;
 end;
 begin
  Pos := 0;
  if Tools^.FirstThat(@FindID) <> nil then
  begin
   DeleteToolAt(Pos);
   DeleteTool := True;
  end else DeleteTool := false;
end;

Function TToolBar.DeleteToolAt(Pos : LongInt) : Bool;
 var
  Tool : PToolInfo;
 begin
  Tool := Tools^.At(Pos-1);
  Tool^.Pointer^.CloseWindow;
  Tools^.AtFree(Pos-1);
  MoveTools(false);
end;

Procedure TToolBar.DeleteAllTools;
 Procedure CloseTool(aTool : PToolInfo);
  begin
   aTool^.Pointer^.CloseWindow;
 end;
 begin
  Tools^.ForEach(@CloseTool);
  Tools^.FreeAll;
  LastPos := 0;
  if (Mode = tm_Top) or (Mode = tm_Bottom) then Attr.H := 0 else Attr.W := 0;
  UpdateFrame;
end;

Function TToolBar.AddButton(ID : LongInt;aTitle : PChar;aWidth,aHeight : LongInt;Touch : Bool) : Bool;
 var
  Button : PButton;
 begin
  Button := New(PButton,Init(@Self,ID,aTitle,0,0,aWidth,aHeight,false));
  Button^.Attr.Style := Button^.Attr.Style or bs_NoPointerFocus;
  AddButton := AddTool(Button,Touch);
end;

Function TToolBar.InsertButton(ID : LongInt;aTitle : PChar;aWidth,aHeight : LongInt;Touch : Bool;Pos : LongInt) : Bool;
 var
  Button : PButton;
 begin
  Button := New(PButton,Init(@Self,ID,aTitle,0,0,aWidth,aHeight,false));
  Button^.Attr.Style := Button^.Attr.Style or bs_NoPointerFocus;
  InsertButton := InsertTool(Button,Touch,Pos);
end;

Function TToolBar.AddIconButton(ID : LongInt;aTitle : PChar;aWidth,aHeight : LongInt;Touch : Bool) : Bool;
 var
  Button : PIconButton;
 begin
  Button := New(PIconButton,Init(@Self,ID,aTitle,0,0,aWidth,aHeight));
  Button^.Attr.Style := Button^.Attr.Style or bs_NoPointerFocus;
  AddIconButton := AddTool(Button,Touch);
end;

Function TToolBar.InsertIconButton(ID : LongInt;aTitle : PChar;aWidth,aHeight : LongInt;Touch : Bool;Pos : LongInt) : Bool;
 var
  Button : PIconButton;
 begin
  Button := New(PIconButton,Init(@Self,ID,aTitle,0,0,aWidth,aHeight));
  Button^.Attr.Style := Button^.Attr.Style or bs_NoPointerFocus;
  InsertIconButton := InsertTool(Button,Touch,Pos);
end;

Function TToolBar.AddBitmapButton(ID : LongInt;aTitle : PChar;aWidth,aHeight : LongInt;aFlat,Touch : Bool) : Bool;
 var
  Button : PBitmapButton;
 begin
  Button := New(PBitmapButton,Init(@Self,ID,aTitle,0,0,aWidth,aHeight,aFlat));
  Button^.Attr.Style := Button^.Attr.Style or bs_NoPointerFocus;
  AddBitmapButton := AddTool(Button,Touch);
end;

Function TToolBar.InsertBitmapButton(ID : LongInt;aTitle : PChar;aWidth,aHeight : LongInt;aFlat,Touch : Bool;Pos : LongInt) : Bool;
 var
  Button : PBitmapButton;
 begin
  Button := New(PBitmapButton,Init(@Self,ID,aTitle,0,0,aWidth,aHeight,aFlat));
  Button^.Attr.Style := Button^.Attr.Style or bs_NoPointerFocus;
  InsertBitmapButton := InsertTool(Button,Touch,Pos);
end;

Function TToolBar.AddNotifyBitmapButton(ID : LongInt;aTitle : PChar;aWidth,aHeight : LongInt;aFlat,Touch : Bool) : Bool;
 var
  Button : PNotifyBitmapButton;
 begin
  Button := New(PnotifyBitmapButton,Init(@Self,ID,aTitle,0,0,aWidth,aHeight,aFlat,Parent));
  Button^.Attr.Style := Button^.Attr.Style or bs_NoPointerFocus;
  AddNotifyBitmapButton := AddTool(Button,Touch);
end;

Function TToolBar.InsertNotifyBitmapButton(ID : LongInt;aTitle : PChar;aWidth,aHeight : LongInt;aFlat,Touch : Bool;Pos : LongInt) : Bool;
 var
  Button : PnotifyBitmapButton;
 begin
  Button := New(PNotifyBitmapButton,Init(@Self,ID,aTitle,0,0,aWidth,aHeight,aFlat,Parent));
  Button^.Attr.Style := Button^.Attr.Style or bs_NoPointerFocus;
  InsertNotifyBitmapButton := InsertTool(Button,Touch,Pos);
end;

Function TToolBar.AddTextButton(ID : LongInt;aTitle : PChar;aWidth,aHeight : LongInt;aFlat,Touch : Bool) : Bool;
 var
  Button : PTextButton;
 begin
  Button := New(PTextButton,Init(@Self,ID,aTitle,0,0,aWidth,aHeight,aFlat));
  Button^.Attr.Style := Button^.Attr.Style or bs_NoPointerFocus;
  AddTextButton := AddTool(Button,Touch);
end;

Function TToolBar.InsertTextButton(ID : LongInt;aTitle : PChar;aWidth,aHeight : LongInt;aFlat,Touch : Bool;Pos : LongInt) : Bool;
 var
  Button : PTextButton;
 begin
  Button := New(PTextButton,Init(@Self,ID,aTitle,0,0,aWidth,aHeight,aFlat));
  Button^.Attr.Style := Button^.Attr.Style or bs_NoPointerFocus;
  InsertTextButton := InsertTool(Button,Touch,Pos);
end;

Function TToolBar.AddComboBox(ID : LongInt;aWidth,aHeight : LongInt;DropDownList,Touch : Bool;Sizeable : Bool;Direction : LongInt;MinSize : PointL) : Bool;
 var
  Combo : PToolComboBox;
  Style : LongInt;
  Point : PointL;
 begin
  if DropDownList then Style := cbs_DropDownList else Style := cbs_DropDown;
  Combo := New(PToolComboBox,Init(@Self,ID,0,0,aWidth,aHeight,Style,0));
  Point.X := 0;
  Point.Y := 12;
  WinMapDlgPoints(HWindow,Point,1,True);
  AddComboBox := AddTool2(Combo,aWidth,Point.Y,Touch,True,nil,Sizeable,Direction,MinSize);
end;

Function TToolBar.AddComboBox2(ID : LongInt;aWidth,aHeight : LongInt;DropDownList,Touch : Bool;Sizeable : Bool;Direction : LongInt;MinSize : PointL;EntryHeight,TextLength : LongInt) : Bool;
 var
  Combo : PToolComboBox;
  Style : LongInt;
 begin
  if DropDownList then Style := cbs_DropDownList else Style := cbs_DropDown;
  Combo := New(PToolComboBox,Init(@Self,ID,0,0,aWidth,aHeight,Style,TextLength));
  AddComboBox2 := AddTool2(Combo,aWidth,EntryHeight,Touch,True,nil,Sizeable,Direction,MinSize);
end;

Procedure GetTextSize(Window : HWnd;aText : PChar;var W,H : LongInt);
 var
  PS : HPS;
  Point : array[0..TxtBox_Count]of PointL;
 begin
  PS := WinGetPS(Window);
  GpiQueryTextBox(PS,StrLen(aText),aText,TxtBox_Count,Point[0]);
  WinReleasePS(PS);
  W := Point[TxtBox_TopRight].X-Point[TxtBox_BottomLeft].X;
  H := Point[TxtBox_TopRight].Y-Point[TxtBox_BottomLeft].Y
end;

Function TToolBar.AddText(ID : LongInt;aText : PChar;Touch : Bool) : Bool;
 var
  Static : PToolStatic;
  W,H,Color : LongInt;
 begin
  GetTextSize(HWindow,aText,W,H);
  Static := New(PToolStatic,Init(@Self,ID,aText,0,0,W,H,StrLen(aText)+1));
  AddText := AddTool(Static,Touch);
  Color := sysclr_DialogBackGround;
  Static^.SetPresParam(pp_BackgroundColor,SizeOf(Color),@Color);
end;

Function TToolBar.InsertText(ID : LongInt;aText : PChar;Touch : Bool;Pos : LongInt) : Bool;
 var
  Static : PToolStatic;
  W,H,Color : LongInt;
 begin
  GetTextSize(HWindow,aText,W,H);
  Static := New(PToolStatic,Init(@Self,ID,aText,0,0,W,H,StrLen(aText)+1));
  InsertText := InsertTool(Static,Touch,Pos);
  Color := sysclr_DialogBackGround;
  Static^.SetPresParam(pp_BackgroundColor,SizeOf(Color),@Color);
end;

Function TToolBar.EnableTool(ID : LongInt) : Bool;
 var
  Tool : PWindowsObject;
 begin
  Tool := ChildWithID(ID);
  if Tool <> nil then EnableTool := Tool^.Enable else EnableTool := false;
end;

Function TToolBar.DisableTool(ID : LongInt) : Bool;
 var
  Tool : PWindowsObject;
 begin
  Tool := ChildWithID(ID);
  if Tool <> nil then DisableTool := Tool^.Disable else DisableTool := false;
end;

Function TToolBar.EnableToolAt(Pos : LongInt) : Bool;
 var
  Tool : PWindowsObject;
 begin
  Tool := GetToolAt(Pos);
  if Tool <> nil then EnableToolAt := Tool^.Enable else EnableToolAt := false;
end;

Function TToolBar.DisableToolAt(Pos : LongInt) : Bool;
 var
  Tool : PWindowsObject;
 begin
  Tool := GetToolAt(Pos);
  if Tool <> nil then DisableToolAt := Tool^.Disable else DisableToolAt := false;
end;

Procedure TToolBar.EnableAllTools;
 Procedure DoEnable(Info : PToolInfo);
  begin
   Info^.Pointer^.Enable;
 end;
 begin
  Tools^.ForEach(@DoEnable);
end;

Procedure TToolBar.DisableAllTools;
 Procedure DoDisable(Info : PToolInfo);
  begin
   Info^.Pointer^.Disable;
 end;
 begin
  Tools^.ForEach(@DoDisable);
end;

Function TToolBar.GetToolInfo(ID : LongInt) : PToolInfo;
 Function DoSearch(Info : PToolInfo) : Bool;
  begin
   DoSearch := ID = Info^.Pointer^.GetID;
 end;
 begin
  GetToolInfo := Tools^.FirstThat(@DoSearch);
end;

Function TToolBar.GetToolInfoAt(Pos : LongInt) : PToolInfo;
 begin
  GetToolInfoAt := Tools^.At(Pos);
end;

Function TToolBar.IsToolVisible(ID : LongInt) : Bool;
 var
  Tool : PToolInfo;
 begin
  Tool := GetToolInfo(ID);
  if Tool <> nil then IsToolVisible := Tool^.Visible else IsToolVisible := false;
end;

Function TToolBar.SetToolVisible(ID : LongInt;IsVisible : Bool) : Bool;
 var
  Tool : PToolInfo;
 begin
  Tool := GetToolInfo(ID);
  if Tool <> nil then
  begin
   SetToolVisible := Tool^.Visible;
   Tool^.Visible := IsVisible;
  end else SetToolVisible := false;
end;

Function TToolBar.IsToolVisibleAt(Pos : LongInt) : Bool;
 var
  Tool : PToolInfo;
 begin
  Tool := GetToolInfoAt(Pos);
  if Tool <> nil then IsToolVisibleAt := Tool^.Visible else IsToolVisibleAt := false;
end;

Function TToolBar.SetToolVisibleAt(Pos : LongInt;IsVisible : Bool) : Bool;
 var
  Tool : PToolInfo;
 begin
  Tool := GetToolInfoAt(Pos);
  if Tool <> nil then
  begin
   SetToolVisibleAt := Tool^.Visible;
   Tool^.Visible := IsVisible;
  end else SetToolVisibleAt := false;
end;

Function TToolBar.GetInfoText(ID : LongInt) : PChar;
 var
  Tool : PToolInfo;
 begin
  Tool := GetToolInfo(ID);
  if Tool <> nil then GetInfoText := Tool^.InfoText else GetInfoText := nil;
end;

Function TToolBar.SetInfoText(ID : LongInt;aInfoText : PChar) : Bool;
 var
  Tool : PToolInfo;
 begin
  Tool := GetToolInfo(ID);
  if Tool <> nil then
  begin
   SetInfoText := True;
   Tool^.SetInfoText(aInfoText);
  end else SetInfoText := false;
end;

Function TToolBar.GetInfoTextAt(Pos : LongInt) : PChar;
var
  Tool : PToolInfo;
 begin
  Tool := GetToolInfoAt(Pos);
  if Tool <> nil then GetInfoTextAt := Tool^.InfoText else GetInfoTextAt := nil;
end;

Function TToolBar.SetInfoTextAt(Pos : LongInt;aInfoText : PChar) : Bool;
 var
  Tool : PToolInfo;
 begin
  Tool := GetToolInfoAt(Pos);
  if Tool <> nil then
  begin
   SetInfoTextAt := True;
   Tool^.SetInfoText(aInfoText);
  end else SetInfoTextAt := false;
end;

Function TToolBar.SetToolSize(ID,W,H : LongInt) : Bool;
 var
  Tool : PToolInfo;
 begin
  Tool := GetToolInfo(ID);
  if Tool <> nil then
  begin
   SetToolSize := True;
   if W <> 0 then Tool^.W := W else W := Tool^.W;
   if H <> 0 then Tool^.H := H else H := Tool^.H;
   WinSetWindowPos(Tool^.Pointer^.HWindow,0,0,0,W,H,swp_Hide or swp_Size);
   MoveTools(false);
  end else SetToolSize := false;
end;

Function TToolBar.GetMode : LongInt;
 begin
  GetMode := Mode;
end;

Function TToolBar.SetMode(aMode : LongInt) : Bool;
 begin
  if (aMode = tm_Top) or (aMode = tm_Right) or (aMode = tm_Bottom) or (aMode = tm_Left) then SetMode := True else
  begin
   SetMode := false;
   Exit;
  end;
  if Mode <> aMode then
  begin
   if ((aMode = tm_Right) and (Mode = tm_Left)) or ((aMode = tm_Left) and (Mode = tm_Right))
   or ((aMode = tm_Top) and (Mode = tm_Bottom)) or ((aMode = tm_Bottom) and (Mode = tm_Top)) then
   begin
    Mode := aMode;
    UpdateFrame;
   end else
   begin
    Mode := aMode;
    MoveTools(True);
   end;
   SendControl(tbn_ModeChanged,Mode);
  end;
end;

Function TToolBar.GetTool(ID : LongInt) : PWindow;
 begin
  GetTool := PWindow(ChildWithID(ID));
end;

Function TToolBar.GetToolAt(Pos : LongInt) : PWindow;
 begin
  if (Pos <= 0) or (Pos > Tools^.GetCount) then GetToolAt := nil
  else GetToolAt := PToolInfo(Tools^.At(Pos-1))^.Pointer;
end;

Function TToolBar.GetToolPos(ID : LongInt) : LongInt;
 var
  Pos : LongInt;
  Tool : PToolInfo;
 Function CheckToolID(aTool : PToolInfo) : Bool;
  begin
   Inc(Pos);
   CheckToolID := aTool^.Pointer^.GetID = ID;
 end;
 begin
  Pos := 0;
  Tool := Tools^.FirstThat(@CheckToolID);
  if Tool <> nil then GetToolPos := Pos else GetToolPos := 0;
end;

Function TToolBar.GetToolNr : LongInt;
 begin
  GetToolNr := Tools^.GetCount;
end;

Procedure TToolBar.SetDistance(aDistance : LongInt);
 begin
  if aDistance <> Distance then
  begin
   Distance := aDistance;
   MoveTools(false);
  end;
end;

Function TToolBar.GetDistance : LongInt;
 begin
  GetDistance := Distance;
end;

Procedure TToolBar.SetSpace(aSpace : LongInt);
 begin
  if aSpace <> Space then
  begin
   Space := aSpace;
   MoveTools(false);
  end;
end;

Function TToolBar.GetSpace : LongInt;
 begin
  GetSpace := Space;
end;

Procedure TToolBar.DoAlign;
 Procedure AlignBottom(aTool : PToolInfo);
  var
   MoveFlag : LongInt;
  begin
   if aTool^.Visible then MoveFlag := swp_Show else MoveFlag := 0;
   WinSetWindowPos(aTool^.Window,0,aTool^.Pos1,aTool^.Pos2-aTool^.Pointer^.Attr.H+aTool^.H,0,0,swp_Move or MoveFlag);
 end;
 Procedure AlignLeft(aTool : PToolInfo);
  var
   MoveFlag : LongInt;
  begin
   if aTool^.Visible then MoveFlag := swp_Show else MoveFlag := 0;
   WinSetWindowPos(aTool^.Window,0,aTool^.Pos2,Attr.H-aTool^.Pos1-aTool^.Pointer^.Attr.H,0,0,swp_Move or MoveFlag);
 end;
 Procedure AlignTop(aTool : PToolInfo);
  var
   MoveFlag : LongInt;
  begin
   if aTool^.Visible then MoveFlag := swp_Show else MoveFlag := 0;
   WinSetWindowPos(aTool^.Window,0,aTool^.Pos1,Attr.H-aTool^.Pos2-aTool^.Pointer^.Attr.H,0,0,swp_Move or MoveFlag);
 end;
 Procedure AlignVertCenter(aTool : PToolInfo);
  var
   MoveFlag : LongInt;
  begin
   if aTool^.Visible then MoveFlag := swp_Show else MoveFlag := 0;
   WinSetWindowPos(aTool^.Window,0,aTool^.Pos1,aTool^.Pos2-aTool^.Pointer^.Attr.H+aTool^.H+(Attr.H-2*aTool^.Pos2-aTool^.H) div 2,0,0,swp_Move or MoveFlag);
 end;
 Procedure AlignRight(aTool : PToolInfo);
  var
   MoveFlag : LongInt;
  begin
   if aTool^.Visible then MoveFlag := swp_Show else MoveFlag := 0;
   WinSetWindowPos(aTool^.Window,0,Attr.W-aTool^.Pos2-aTool^.W,Attr.H-aTool^.Pos1-aTool^.Pointer^.Attr.H,0,0,swp_Move or MoveFlag);
 end;
 Procedure AlignHorzCenter(aTool : PToolInfo);
  var
   MoveFlag : LongInt;
  begin
   if aTool^.Visible then MoveFlag := swp_Show else MoveFlag := 0;
   WinSetWindowPos(aTool^.Window,0,aTool^.Pos2+(Attr.W-2*aTool^.Pos2-aTool^.W) div 2 ,Attr.H-aTool^.Pos1-aTool^.Pointer^.Attr.H,0,0,swp_Move or MoveFlag);
 end;
 begin
  if (Mode = tm_Top) or (Mode = tm_Bottom) then
  begin
   Case Align of
    tba_Bottom: Tools^.ForEach(@AlignBottom);
    tba_Top: Tools^.ForEach(@AlignTop);
    tba_Center: Tools^.ForEach(@AlignVertCenter);
   end;
  end else
  begin
   Case Align of
    tba_Left: Tools^.ForEach(@AlignLeft);
    tba_Right: Tools^.ForEach(@AlignRight);
    tba_Center: Tools^.ForEach(@AlignHorzCenter);
   end;
  end;
  WinInvalidateRect(HWindow,nil,false);
end;

Function TToolBar.SetAlign(anAlign : LongInt) : Bool;
 begin
  if (anAlign = tba_Bottom) or (anAlign = tba_Center) or (anAlign = tba_Top) then
  begin
   SetAlign := True;
   if Align <> anAlign then
   begin
    Align := anAlign;
    DoAlign;
   end;
  end else SetAlign := false;
end;

Function TToolBar.GetAlign : LongInt;
 begin
  GetAlign := Align;
end;

Procedure TToolBar.MouseEnterLeave(Enter : Bool;Child : PWindowsObject);
 begin
  if WinIsWindowEnabled(Child^.HWindow) then if Enter then
  begin
   SendControl(tbn_MouseEnter,GetToolPos(WinQueryWindowUShort(Child^.HWindow,qws_ID)));
   MouseEnter := True;
  end else
  begin
   SendControl(tbn_MouseLeave,GetToolPos(WinQueryWindowUShort(Child^.HWindow,qws_ID)));
   MouseEnter := false;
  end else if (not Enter) and MouseEnter then
  begin
   SendControl(tbn_MouseLeave,GetToolPos(WinQueryWindowUShort(Child^.HWindow,qws_ID)));
   MouseEnter := false;
  end;
end;

Procedure TToolBar.NotifyParent(var Msg : TMessage);
 begin
  Msg.Result := WinSendMsg(GetHParent,Msg.Message,Msg.Param1,Msg.Param2);
end;

Procedure TToolBar.WMCommand(var Msg : TMessage);
 begin
  Case Msg.Param2Lo  of
   cmdsrc_Menu,cmdsrc_Accelerator: MsgPerform(@Self,Msg,cm_First+Msg.Param1Lo,TWindowsObject_DefCommandProc);
   else NotifyParent(Msg);
  end;
end;

Procedure TToolBar.WMControl(var Msg : TMessage);
 var
  Buffer : array[0..20]of Char;
 begin
  WinQueryClassName(WinWindowFromID(HWindow,Msg.Param1Lo),SizeOf(Buffer),Buffer);
  if StrComp(Buffer,'#3') = 0 then inherited WMControl(Msg) else
  begin
   Msg.Receiver := -1;
   NotifyParent(Msg);
  end;
end;

Procedure TToolBar.SizeChanged(OldW,OldH : LongInt);
 var
  DeltaPos : LongInt;
  aChild : PWindow;
 Procedure MoveTool(aTool : PToolInfo);
  begin
   WinSetWindowPos(aTool^.Window,0,aTool^.Pointer^.Attr.X,Attr.H-aTool^.Pos1-aTool^.Pointer^.Attr.H,0,0,swp_Move);
 end;
 begin
  inherited SizeChanged(OldW,OldH);
  if (ChildNr <> 0) and ((Mode = tm_Left) or (Mode = tm_Right)) then Tools^.ForEach(@MoveTool);
end;

Procedure TToolBar.WMButton2MotionStart(var Msg : TMessage);
 var
  MaxW,MaxH : LongInt;
  ClientAttr : PWindowAttr;
 Procedure GetMaxW(aTool : PToolInfo);
  begin
   if aTool^.W > MaxW then MaxW := aTool^.W;
 end;
 Procedure GetMaxH(aTool : PToolInfo);
  begin
   if aTool^.H > MaxH then MaxH := aTool^.H;
 end;
 Procedure RectTop(Pos : LongInt);
  begin
   with DragRect[Pos] do
   begin
    xLeft := 0;
    yBottom := ClientAttr^.H-MaxH;
    xRight := ClientAttr^.W;
    yTop := ClientAttr^.H;
   end;
 end;
 Procedure RectRight(Pos : LongInt);
  begin
   with DragRect[Pos] do
   begin
    xLeft := ClientAttr^.W-MaxW;
    yBottom := 0;
    xRight := ClientAttr^.W;
    yTop := ClientAttr^.H;
   end;
 end;
 Procedure RectBottom(Pos : LongInt);
  begin
   with DragRect[Pos] do
   begin
    xLeft := 0;
    yBottom := 0;
    xRight := ClientAttr^.W;
    yTop := MaxH;
   end;
 end;
 Procedure RectLeft(Pos : LongInt);
  begin
   with DragRect[Pos] do
   begin
    xLeft := 0;
    yBottom := 0;
    xRight := MaxW;
    yTop := ClientAttr^.H;
   end;
 end;
 var
  x : LongInt;
 begin
  RBtnDrag := True;
  DragMode := 0;
  WinLockWindowUpdate(HWnd_Desktop,Parent^.HWindow);
  if (Mode = tm_Top) or (Mode = tm_Bottom) then
  begin
   MaxH := Attr.H;
   MaxW := 0;
   Tools^.ForEach(@GetMaxW);
   Inc(MaxW,2*Distance);
  end else
  begin
   MaxW := Attr.W;
   MaxH := 0;
   Tools^.ForEach(@GetMaxH);
   Inc(MaxH,2*Distance);
  end;
  ClientAttr := @PFrameWindow(Parent)^.ClientWnd^.Attr;
  Case Mode of
   tm_Top: begin
            RectLeft(1);
            RectBottom(2);
            RectRight(3);
           end;
   tm_Right: begin
              RectTop(1);
              RectLeft(2);
              RectBottom(3);
             end;
   tm_Bottom: begin
               RectLeft(1);
               RectTop(2);
               RectRight(3);
              end;
   tm_Left: begin
             RectTop(1);
             RectRight(2);
             RectBottom(3);
            end;
  end;
  for x := 1 to 3 do WinMapWindowPoints(PFrameWindow(Parent)^.ClientWnd^.HWindow,HWnd_Desktop,PPointL(@DragRect[x])^,2);
  WinSetCapture(HWnd_Desktop,HWindow);
end;

Function TToolBar.IsSizeablePoint(Point : PointL;var FirstTool : PToolInfo) : Bool;
 var
  x : LongInt;
  Sizeable : Bool;
 Function CheckHorz(Tool : PToolInfo) : Bool;
  var
   Point2 : PointL;
  begin
   if (x > 0) and not Tool^.Touch then
   begin
    Point2.X := Tool^.Pointer^.Attr.X-Space+(Space-2) div 2;
    if Sizeable then
    begin
     CheckHorz := (Point.X = Point2.X) or (Point.X = Point2.X+1);
     if not Result then
     begin
      if Point.X < Point2.X then CheckHorz := True;
      Sizeable := false;
      FirstTool := nil;
     end else IsSizeablePoint := Result;
    end else CheckHorz := Point.X < Point2.X;
   end else
   begin
    CheckHorz := false;
    if not Sizeable then
    begin
     Sizeable := Tool^.Sizeable and (Tool^.Direction and Mode = Mode);
     if Sizeable then FirstTool := Tool;
    end;
   end;
   Inc(x);
 end;
 Function CheckVert(Tool : PToolInfo) : Bool;
  var
   Point2 : PointL;
  begin
   if (x > 0) and not Tool^.Touch then
   begin
    Point2.Y := Tool^.Pointer^.Attr.Y+Tool^.Pointer^.Attr.H+Space-(Space+2) div 2;
    if Sizeable then
    begin
     CheckVert := (Point.Y = Point2.Y) or (Point.Y = Point2.Y+1);
     if not Result then
     begin
      if Point.Y > Point2.Y then CheckVert := True;
      Sizeable := false;
      FirstTool := nil;
     end else IsSizeablePoint := Result;
    end else CheckVert := Point.Y > Point2.Y;
   end else
   begin
    CheckVert := false;
    if not Sizeable then
    begin
     Sizeable := Tool^.Sizeable and (Tool^.Direction and Mode = Mode);
     if Sizeable then FirstTool := Tool;
    end;
   end;
   Inc(x);
  end;
 begin
  IsSizeablePoint := false;
  FirstTool := nil;
  if (Mode = tm_Top) or (Mode = tm_Bottom) then
  begin
   if ((DrawFrame or (Mode = tm_Top)) and (Point.Y < 1+Distance)) or (Point.Y < Distance) then Exit;
   if ((DrawFrame or (Mode = tm_Bottom)) and (Point.Y > Attr.H-2-Distance)) or (Point.Y > Attr.H-1-Distance) then Exit;
   x := 0;
   Sizeable := false;
   Tools^.FirstThat(@CheckHorz);
  end else
  begin
   if ((DrawFrame or (Mode = tm_Right)) and (Point.X < 1+Distance)) or (Point.X < Distance) then Exit;
   if ((DrawFrame or (Mode = tm_Left)) and (Point.X > Attr.W-2-Distance)) or (Point.X > Attr.W-1-Distance) then Exit;
   x := 0;
   Sizeable := false;
   Tools^.FirstThat(@CheckVert);
  end;
end;

Procedure TToolBar.UpdateSizePoint(Point : PointL);
 var
  Offset : LongInt;
  x : LongInt;
  Tool : PToolInfo;
  First : Bool;
  NewW,NewH : LongInt;
  Changed : Bool;
 begin
  if (Mode = tm_Bottom) or (Mode = tm_Top) then
  begin
   if Point.X = LastSizePoint.X then Exit;
   LastSizePoint := Point;
   Offset := (Point.X-SizePoint.X) div SizeNr;
   x := Tools^.IndexOf(SizeTool);
   First := True;
   Changed := false;
   repeat
    Tool := Tools^.At(x);
    if (not Tool^.Touch) and (not First) then Break;
    First := false;
    if Tool^.Sizeable and (Tool^.Direction and Mode = Mode) then
    begin
     NewW := Max(Tool^.MinSize.X,Tool^.OldSize.X+Offset);
     if NewW <> Tool^.W then
     begin
      Tool^.W := NewW;
      WinSetWindowPos(Tool^.Pointer^.HWindow,0,0,0,Tool^.W,Tool^.Pointer^.Attr.H,swp_Size or swp_Hide);
      Changed := True;
     end;
    end;
    Inc(x);
   until x = Tools^.GetCount;
   if Changed then
   begin
    MoveTools(false);
    WinInvalidateRect(HWindow,nil,false);
   end;
  end else
  begin
   if Point.Y = LastSizePoint.Y then Exit;
   LastSizePoint := Point;
   Offset := (Point.Y-SizePoint.Y) div SizeNr;
   x := Tools^.IndexOf(SizeTool);
   First := True;
   Changed := false;
   repeat
    Tool := Tools^.At(x);
    if (not Tool^.Touch) and (not First) then Break;
    First := false;
    if Tool^.Sizeable and (Tool^.Direction and Mode = Mode) then
    begin
     NewH := Max(Tool^.MinSize.Y,Tool^.OldSize.Y+Offset);
     if NewH <> Tool^.H then
     begin
      Tool^.H := NewH;
      WinSetWindowPos(Tool^.Pointer^.HWindow,0,0,0,Tool^.Pointer^.Attr.W,Tool^.H,swp_Size or swp_Hide);
      Changed := True;
     end;
    end;
    Inc(x);
   until x = Tools^.GetCount;
   if Changed then
   begin
    MoveTools(false);
    WinInvalidateRect(HWindow,nil,false);
   end;
  end;
end;

Procedure TToolBar.WMMouseMove(var Msg : TMessage);
 Procedure SetArrow;
  begin
   WinSetPointer(HWnd_Desktop,WinQuerySysPointer(HWnd_Desktop,sptr_Arrow,false));
 end;
 Procedure SetSize;
  begin
   if (Mode = tm_Bottom) or (Mode = tm_Top) then
   begin
    if HorzPtr <> 0 then WinSetPointer(HWnd_Desktop,HorzPtr)
    else WinSetPointer(HWnd_Desktop,WinQuerySysPointer(HWnd_Desktop,sptr_SizeWE,false));
   end else
   begin
    if VertPtr <> 0 then WinSetPointer(HWnd_Desktop,VertPtr)
    else WinSetPointer(HWnd_Desktop,WinQuerySysPointer(HWnd_Desktop,sptr_SizeNS,false));
   end;
 end;
 var
  PS : HPS;
  NewDragMode : LongInt;
  Point : PointL;
  FirstTool : PToolInfo;
 begin
  SendControl(tbn_MouseMove,LongInt(@Msg));
  if InSize then
  begin
   Point.X := SmallInt(Points(Msg.Param1).X);
   Point.Y := SmallInt(Points(Msg.Param1).Y);
   UpdateSizePoint(Point);
   Exit;
  end;
  if RBtnDrag then
  begin
   DefWndProc(Msg);
   Point.X := SmallInt(Points(Msg.Param1).X);
   Point.Y := SmallInt(Points(Msg.Param1).Y);
   WinMapWindowPoints(HWindow,HWnd_Desktop,Point,1);
   if WinPtInRect(HAnchor,DragRect[1],Point) then NewDragMode := 1
   else if WinPtInRect(HAnchor,DragRect[2],Point) then NewDragMode := 2
   else if WinPtInRect(HAnchor,DragRect[3],Point) then NewDragMode := 3
   else NewDragMode := 0;
   if (NewDragMode <> DragMode) and (NewDragMode <> 0) then
   begin
    WinLockWindowUpdate(HWnd_Desktop,0);
    PS := WinGetScreenPS(HWnd_Desktop);
    if DragMode <> 0 then WinInvertRect(PS,@DragRect[DragMode]);
    DragMode := NewDragMode;
    WinInvertRect(PS,@DragRect[DragMode]);
    WinReleasePS(PS);
    WinLockWindowUpdate(HWnd_Desktop,Parent^.HWindow);
   end else if (NewDragMode = 0) and (DragMode <> 0) then
   begin
    WinLockWindowUpdate(HWnd_Desktop,0);
    PS := WinGetScreenPS(HWnd_Desktop);
    WinInvertRect(PS,@DragRect[DragMode]);
    WinReleasePS(PS);
    WinLockWindowUpdate(HWnd_Desktop,Parent^.HWindow);
    DragMode := 0;
   end;
  end else
  begin
   Point.X := SmallInt(Points(Msg.Param1).X);
   Point.Y := SmallInt(Points(Msg.Param1).Y);
   if IsSizeablePoint(Point,FirstTool) then SetSize else SetArrow;
  end;
end;

Procedure TToolBar.WMButton2MotionEnd(var Msg : TMessage);
 var
  PS : HPS;
  NewMode : LongInt;
 begin
  if RBtnDrag then
  begin
   RBtnDrag := false;
   WinSetCapture(HWnd_Desktop,0);
   if DragMode <> 0 then
   begin
    WinLockWindowUpdate(HWnd_Desktop,0);
    PS := WinGetScreenPS(HWnd_Desktop);
    WinInvertRect(PS,@DragRect[DragMode]);
    WinReleasePS(PS);
    WinLockWindowUpdate(HWnd_Desktop,Parent^.HWindow);
    Case Mode of
     tm_Top: Case DragMode of
              1: NewMode := tm_Left;
              2: NewMode := tm_Bottom;
              3: NewMode := tm_Right;
             end;
     tm_Right: Case DragMode of
                1: NewMode := tm_Top;
                2: NewMode := tm_Left;
                3: NewMode := tm_Bottom;
               end;
     tm_Bottom: Case DragMode of
                 1: NewMode := tm_Left;
                 2: NewMode := tm_Top;
                 3: NewMode := tm_Right;
                end;
     tm_Left: Case DragMode of
               1: NewMode := tm_Top;
               2: NewMode := tm_Right;
               3: NewMode := tm_Bottom;
              end;
    end;
    SetMode(NewMode);
   end;
   WinLockWindowUpdate(HWnd_Desktop,0);
  end;
end;

Procedure TToolBar.WMButton1Down(var Msg : TMessage);
 Procedure ScanTools;
  var
   x : LongInt;
   Tool : PToolInfo;
   First : Bool;
  begin
   SizeNr := 0;
   x := Tools^.IndexOf(SizeTool);
   First := True;
   repeat
    Tool := Tools^.At(x);
    if (not Tool^.Touch) and (not First) then Break;
    First := false;
    if Tool^.Sizeable and (Tool^.Direction and Mode = Mode) then
    begin
     Tool^.OldSize.X := Tool^.Pointer^.Attr.W;
     Tool^.OldSize.Y := Tool^.Pointer^.Attr.H;
     Inc(SizeNr);
    end;
    Inc(x);
   until x = Tools^.GetCount;
 end;
 begin
  DefWndProc(Msg);
  SendControl(tbn_Button1Down,LongInt(@Msg));
  SizePoint.X := SmallInt(Points(Msg.Param1).X);
  SizePoint.Y := SmallInt(Points(Msg.Param1).Y);
  if IsSizeablePoint(SizePoint,SizeTool) then
  begin
   InSize := True;
   ScanTools;
   LastSizePoint := SizePoint;
   WinSetCapture(HWnd_Desktop,HWindow);
   Focus;
  end;
end;

Procedure TToolBar.WMButton1Up(var Msg : TMessage);
 var
  Point : PointL;
 begin
  if InSize then
  begin
   InSize := false;
   WinSetCapture(HWnd_Desktop,0);
   Point.X := SmallInt(Points(Msg.Param1).X);
   Point.Y := SmallInt(Points(Msg.Param1).Y);
   if (Point.X <>  SizePoint.X) or (Point.Y <> SizePoint.Y) then SendControl(tbn_ToolSizeChanged,LongInt(@Msg));
   UpdateSizePoint(Point);
  end;
  DefWndProc(Msg);
end;

Procedure TToolBar.WMChar(var Msg : TMessage);
 begin
  if InSize then
  begin
   if (Msg.Param1Lo and kc_KeyUp <> kc_KeyUp) and (Msg.Param1Lo and kc_VirtualKey = kc_VirtualKey) and (Msg.Param2Hi = vk_Esc) then
   begin
    InSize := false;
    WinSetCapture(HWnd_Desktop,0);
    UpdateSizePoint(SizePoint);
   end else WinAlarm(HWnd_Desktop,wa_Error);
  end else DefWndProc(Msg);
end;

Procedure TToolBar.WMButton2Down(var Msg : TMessage);
 begin
  DefWndProc(Msg);
  SendControl(tbn_Button2Down,LongInt(@Msg));
end;

Procedure TToolBar.WMButton3Down(var Msg : TMessage);
 begin
  DefWndProc(Msg);
  SendControl(tbn_Button3Down,LongInt(@Msg));
end;

Procedure TToolBar.WMContextMenu(var Msg : TMessage);
 begin
  DefWndProc(Msg);
  SendControl(tbn_ContextMenu,LongInt(@Msg));
end;

Procedure TToolBar.WMInitMenu(var Msg : TMessage);
 begin
  DefWndProc(Msg);
  SendControl(tbn_InitMenu,LongInt(@Msg));
end;

Procedure TToolBar.WMMenuSelect(var Msg : TMessage);
 begin
  DefWndProc(Msg);
  SendControl(tbn_MenuSelect,LongInt(@Msg));
end;

Procedure TToolBar.WMMenuEnd(var Msg : TMessage);
 begin
  DefWndProc(Msg);
  SendControl(tbn_MenuEnd,LongInt(@Msg));
end;

Procedure TToolBar.CMTopPos(var Msg : TMessage);
 begin
  SetMode(tm_Top);
  SendControl(tbn_MenuTopPos,LongInt(@Msg));
end;

Procedure TToolBar.CMBottomPos(var Msg : TMessage);
 begin
  SetMode(tm_Bottom);
  SendControl(tbn_MenuBottomPos,LongInt(@Msg));
end;

Procedure TToolBar.CMLeftPos(var Msg : TMessage);
 begin
  SetMode(tm_Left);
  SendControl(tbn_MenuLeftPos,LongInt(@Msg));
end;

Procedure TToolBar.CMRightPos(var Msg : TMessage);
 begin
  SetMode(tm_Right);
  SendControl(tbn_MenuRightPos,LongInt(@Msg));
end;

Procedure TToolBar.CMCloseToolBar(var Msg : TMessage);
 begin
  SendControl(tbn_MenuCloseToolBar,LongInt(@Msg));
  CloseWindow;
end;

{ TStatusText }

Constructor TStatusText.Init(aText : PChar;aWidth,aAlign,aColor : LongInt);
 begin
  inherited Init;
  Text := aText;
  Width := aWidth;
  Align := aAlign;
  Color := aColor;
end;

Destructor TStatusText.Done;
 begin
  if Text <> nil then StrDispose(Text);
  inherited Done;
end;

{ TStatusBar }

Constructor TStatusBar.Init(aParent : PWindowsObject;Height,aFrameSize : LongInt);
 begin
  inherited Init(aParent,nil);
  Attr.ID := fid_StatusBar;
  Attr.Style := Attr.Style or ws_SyncPaint;
  Attr.H := Height;
  Coll := New(PCollection,Init(10,10));
  HelpText := nil;
  HelpMode := false;
  FillChar(Font,SizeOf(Font),0);
  with Font do
  begin
   usRecordLength := SizeOf(Font);
   lMatch := 1;
   fsFontUse := fattr_FontUse_Outline;
   StrCopy(szFaceName,'Helvetica');
  end;
  HelpAlign := ta_Left;
  HelpColor := clr_Black;
  EndText := nil;
  EndAlign := ta_Right;
  EndColor := clr_Red;
  EndPaintProc := nil;
  FrameSize := aFrameSize;
  Space := 2;
  Inverted := false;
end;

Destructor TStatusBar.Done;
 begin
  Dispose(Coll,Done);
  if HelpText <> nil then StrDispose(HelpText);
  if EndText <> nil then StrDispose(EndText);
  inherited Done;
end;

Constructor TStatusBar.Load(var S : TStream);
 begin
  inherited Load(S);
  Coll := New(PCollection,Init(10,10));
  HelpText := nil;
  HelpMode := false;
  S.Read(Font,SizeOf(Font));
  S.Read(HelpAlign,SizeOf(HelpAlign));
  S.Read(HelpColor,SizeOf(HelpColor));
  EndText := nil;
  S.Read(EndAlign,SizeOf(EndAlign));
  S.Read(EndColor,SizeOf(EndColor));
  EndPaintProc := nil;
  S.Read(FrameSize,SizeOf(FrameSize));
  S.Read(Space,SizeOf(Space));
  S.Read(Inverted,SizeOf(Inverted));
end;

Procedure TStatusBar.Store(var S : TStream);
 begin
  inherited Store(S);
  S.Write(Font,SizeOf(Font));
  S.Write(HelpAlign,SizeOf(HelpAlign));
  S.Write(HelpColor,SizeOf(HelpColor));
  S.Write(EndAlign,SizeOf(EndAlign));
  S.Write(EndColor,SizeOf(EndColor));
  S.Write(FrameSize,SizeOf(FrameSize));
  S.Write(Space,SizeOf(Space));
  S.Write(Inverted,SizeOf(Inverted));
end;

Function TStatusBar.GetClassName : PChar;
 begin
  GetClassName := 'CB StatusBar';
end;

Procedure TStatusBar.Paint(PS : HPS;var Rect : RectL);
 var
  Point : PointL;
  Pos : LongInt;
  FMetrics : FontMetrics;
  RealSize : LongInt;
  LightColor,DarkColor : LongInt;
 Procedure DrawLine(aPos : LongInt);
  var
   x,y : LongInt;
  begin
   if RealSize = 0 then
   begin
    GpiSetColor(PS,DarkColor);
    Point.X := aPos;
    Point.Y := Attr.H-Space;
    GpiMove(PS,Point);
    Point.Y := Space;
    GpiLine(PS,Point);
    GpiSetColor(PS,LightColor);
    Point.X := aPos+1;
    Point.Y := Attr.H-Space;
    GpiMove(PS,Point);
    Point.Y := Space;
    GpiLine(PS,Point);
   end else
   begin
    if RealSize = 1 then GpiSetColor(PS,DarkColor) else GpiSetColor(PS,LightColor);
    Point.X := aPos;
    Point.Y := Attr.H-RealSize-1;
    GpiMove(PS,Point);
    Point.Y := RealSize;
    GpiLine(PS,Point);
    if RealSize > 2 then
    begin
     y := RealSize-1;
     for x := 1 to RealSize-1 do
     begin
      GpiSetColor(PS,sysclr_DialogBackGround);
      Point.X := aPos+x;
      Point.Y := Attr.H-RealSize;
      GpiMove(PS,Point);
      Point.Y := 1;
      GpiLine(PS,Point);
     end;
    end else y := 1;
    if RealSize = 1 then GpiSetColor(PS,LightColor) else GpiSetColor(PS,DarkColor);
    Point.X := aPos+y;
    Point.Y := Attr.H-RealSize;
    GpiMove(PS,Point);
    Point.Y := RealSize-1;
    GpiLine(PS,Point);
   end;
 end;
 Procedure DrawText(StatusText : PStatusText);
  var
   Rect : RectL;
   x : LongInt;
  begin
   if StatusText^.Text <> nil then
   begin
    Case StatusText^.Align of
     ta_Left: Point.X := Pos+Space;
     ta_Right: Point.X := Pos+StatusText^.Width-Space;
     ta_Center: Point.X := Pos+(StatusText^.Width-2*Space) div 2;
     else begin
           Point.X := Pos+Space;
           StatusText^.Align := ta_Left;
          end;
    end;
    Point.Y := RealSize+Space;
    Rect.xLeft := Pos;
    Rect.yBottom := RealSize;
    Rect.xRight := Pos+StatusText^.Width;
    Rect.yTop := Attr.H-Space;
    x := 0;
    GpiSetColor(PS,StatusText^.Color);
    GpiSetTextAlignment(PS,StatusText^.Align,ta_Normal_Vert);
    GpiCharStringPosAt(PS,Point,Rect,chs_Clip,StrLen(StatusText^.Text),StatusText^.Text,x);
   end;
   Inc(Pos,StatusText^.Width);
   DrawLine(Pos);
   Case RealSize of
    0,1: Inc(Pos,2);
    else Inc(Pos,RealSize);
   end;
 end;
 Procedure DrawEndText;
  var
   Rect : RectL;
   x : LongInt;
  begin
   if EndText <> nil then
   begin
    Case EndAlign of
     ta_Left: Point.X := Pos+Space;
     ta_Right: Point.X := Attr.W-RealSize-Space;
     ta_Center: Point.X := Pos+(Attr.W-RealSize-Pos-2*Space)div 2;
     else begin
           Point.X := Pos+Space;
           EndAlign := ta_Left;
          end;
    end;
    Point.Y := RealSize+Space;
    Rect.xLeft := Pos;
    Rect.yBottom := RealSize;
    Rect.xRight := Attr.W-RealSize;
    Rect.yTop := Attr.H-RealSize;
    x := 0;
    GpiSetColor(PS,EndColor);
    GpiSetTextAlignment(PS,EndAlign,ta_Normal_Vert);
    if EndPaintProc <> nil then TStatusBarPaintProc(EndPaintProc)(PS,Point,Rect,EndText,True)
    else GpiCharStringPosAt(PS,Point,Rect,chs_Clip,StrLen(EndText),EndText,x);
   end;
 end;
 Procedure DrawHelpText;
  var
   Rect : Rectl;
   x : LongInt;
  begin
   Case HelpAlign of
    ta_Left: Point.X := RealSize+Space;
    ta_Right: Point.X := Attr.W-RealSize-Space;
    ta_Center: Point.X := RealSize+(Attr.W-2*(RealSize+Space))div 2;
    else begin
          Point.X := RealSize+Space;
          HelpAlign := ta_Left;
         end;
   end;
   Point.Y := RealSize+Space;
   Rect.xLeft := RealSize;
   Rect.yBottom := RealSize;
   Rect.xRight := Attr.W-RealSize;
   Rect.yTop := Attr.H-RealSize;
   x := 0;
   GpiSetColor(PS,HelpColor);
   GpiSetTextAlignment(PS,HelpAlign,ta_Normal_Vert);
   GpiCharStringPosAt(PS,Point,Rect,chs_Clip,StrLen(HelpText),HelpText,x);
 end;
 var
  Size : SizeF;
  DC : HDC;
  DevRes : array[0..1]of LongInt;
  x,y : LongInt;
 begin
  WinFillRect(PS,Rect,sysclr_DialogBackGround);
  if Inverted then
  begin
   LightColor := clr_DarkGray;
   DarkColor := clr_White;
  end else
  begin
   LightColor := clr_White;
   DarkColor := clr_DarkGray;
  end;
  if FrameSize > 0 then
  begin
   GpiSetColor(PS,LightColor);
   Point.X := 0;
   Point.Y := 0;
   GpiMove(PS,Point);
   Point.Y := Attr.H-1;
   GpiLine(PS,Point);
   Point.X := Attr.W-1;
   GpiLine(PS,Point);
   GpiSetColor(PS,DarkColor);
   Point.Y := 0;
   GpiMove(PS,Point);
   Point.X := 1;
   GpiLine(PS,Point);
   if FrameSize > 1 then
   begin
    GpiSetColor(PS,LightColor);
    Point.X := FrameSize-1;
    Point.Y := FrameSize-1;
    GpiMove(PS,Point);
    Point.X := Attr.W-FrameSize;
    GpiLine(PS,Point);
    Point.Y := Attr.H-FrameSize-1;
    GpiLine(PS,Point);
    GpiSetColor(PS,DarkColor);
    Inc(Point.Y);
    GpiMove(PS,Point);
    Point.X := FrameSize-1;
    GpiLine(PS,Point);
    Point.Y := FrameSize-1;
    GpiLine(PS,Point);
   end;
   RealSize := FrameSize;
  end else RealSize := 0;
  if GpiSetCharSet(PS,1) then
  begin
   GpiSetCharSet(PS,0);
   GpiDeleteSetID(PS,1);
  end;
  GpiSetCharSet(PS,0);
  with Font do
  begin
   lMaxBaselineExt := 0;
   lAveCharWidth := 0;
   fsFontUse := fattr_FontUse_Outline;
  end;
  GpiCreateLogFont(PS,nil,1,Font);
  GpiSetCharSet(PS,1);
  DC := GpiQueryDevice(PS);
  DevQueryCaps(DC,caps_Horizontal_Font_Res,2,DevRes[0]);
  Size.cx := MakeFixed(((Attr.H-2*(RealSize+Space))*8*DevRes[0])div 720,0);
  Size.cy := MakeFixed(((Attr.H-2*(RealSize+Space))*8*DevRes[1])div 720,0);
  GpiSetCharBox(PS,Size);
  GpiQueryFontMetrics(PS,SizeOf(FMetrics),FMetrics);
  if HelpMode then
  begin
   if HelpText <> nil then DrawHelpText;
  end else
  begin
   Pos := RealSize;
   Coll^.ForEach(@DrawText);
   DrawEndText;
  end;
  if RealSize > 0 then
  begin
   GpiSetColor(PS,DarkColor);
   y := Attr.W-1;
   Point.X := y;
   Point.Y := Attr.H-2;
   GpiMove(PS,Point);
   Point.Y := 0;
   GpiLine(PS,Point);
   if RealSize > 2 then for x := 0 to RealSize-3 do
   begin
    GpiSetColor(PS,sysclr_DialogBackGround);
    Dec(y);
    Point.X := y;
    Point.Y := Attr.H-2;
    GpiMove(PS,Point);
    Point.Y := 1;
    GpiLine(PS,Point);
   end;
   if RealSize > 1 then
   begin
    GpiSetColor(PS,LightColor);
    Dec(y);
    Point.X := y;
    Point.Y := Attr.H-RealSize-1;
    GpiMove(PS,Point);
    Point.Y := RealSize-1;
    GpiLine(PS,Point);
   end;
  end;
end;

Function TStatusBar.Format(Param : Pointer;Items : SmallWord;Client,Control : PSwp;ClientRect : PRectL) : Bool;
 var
  BothScroller : Bool;
  ScrollBar : HWnd;
  x,aSize : LongInt;
  Swap : PSwp;
 begin
  inherited Format(Param,Items,Client,Control,ClientRect);
  if not WinIsWindowVisible(HWindow) then
  begin
   Format := false;
   Exit;
  end else Format := True;
  Control^.X := Client^.X;
  Control^.cX := Client^.cX;
  Control^.Y := Client^.Y;
  Control^.cY := Attr.H;
  Inc(Client^.Y,Attr.H);
  Dec(Client^.cY,Attr.H);
  if ClientRect <> nil then Inc(ClientRect^.yBottom,Attr.H);
  if (PFrameWindow(Parent)^.flCreate and fcf_HorzScroll) = fcf_HorzScroll then
  begin
   BothScroller := True;
   ScrollBar := GetHorzScroll(GetHParent);
   for x := 0 to Items-2 do
   begin
    Swap := @PSwpArray(Param)^[x];
    if Swap^.Wnd = ScrollBar then
    begin
     Dec(Control^.Y,Swap^.cY-1);
     Inc(Swap^.Y,Control^.cY);
     aSize := Swap^.cY;
    end;
   end;
  end else BothScroller := false;
  if (PFrameWindow(Parent)^.flCreate and fcf_VertScroll) = fcf_VertScroll then
  begin
   ScrollBar := GetVertScroll(GetHParent);
   for x := 0 to Items-2 do
   begin
    Swap := @PSwpArray(Param)^[x];
    if Swap^.Wnd = ScrollBar then
    begin
     Inc(Control^.cX,Swap^.cX-1);
     Inc(Swap^.Y,Control^.cY);
     Dec(Swap^.cY,Control^.cY);
     if BothScroller then
     begin
      Dec(Swap^.Y,aSize-1);
      Inc(Swap^.cY,aSize-1);
     end;
    end;
   end;
  end;
end;

Function TStatusBar.CalcFrameRect(Rect : PRectL;IsFrame : Bool) : Bool;
 begin
  if IsFrame then Dec(Rect^.yBottom,Attr.H) else Inc(Rect^.yBottom,Attr.H);
end;

Function TStatusBar.GetMinHeight : LongInt;
 begin
  GetMinHeight := Attr.H;
end;

Function TStatusBar.GetMinWidth : LongInt;
 begin
  GetMinWidth := 0;
end;

Function TStatusBar.AddText(aText : PChar;aWidth : LongInt) : LongInt;
 begin
  AddText := AddText2(aText,aWidth,True,false);
end;

Function TStatusBar.AddText2(aText : PChar;aWidth : LongInt;DoRedraw,DoRedrawAll : Bool) : LongInt;
 var
  StatusText : PStatusText;
  Rect : RectL;
  x : LongInt;
 begin
  StatusText := New(PStatusText,Init(StrNew(aText),aWidth+2*Space,ta_Left,clr_Black));
  Coll^.Insert(StatusText);
  if DoRedraw and (not HelpMode) then
  begin
   x := GetCount;
   Rect.yBottom := Min(0,FrameSize)+Space;
   Rect.yTop := Attr.H-Space;
   if x > 1 then
   begin
    if DoRedrawAll then Rect.xLeft := Max(0,FrameSize) else Rect.xLeft := GetIDPos(x);
    Rect.xRight := Attr.W-1-Min(0,FrameSize);
   end else
   begin
    Rect.xLeft := 0;
    Rect.xRight := Attr.W-1-Min(0,FrameSize);
   end;
   WinInvalidateRect(HWindow,@Rect,false);
  end;
  AddText2 := Coll^.GetCount;
end;

Procedure TStatusBar.ReplaceText(Pos : LongInt;aText : PChar;aWidth : LongInt);
 var
  StatusText : PStatusText;
  Rect : RectL;
 begin
  StatusText := Coll^.At(Pos-1);
  if StatusText^.Width = aWidth then SetText(Pos,aText) else
  begin
   with StatusText^ do
   begin
    if Text <> nil then StrDispose(Text);
    Text := StrNew(aText);
    Width := aWidth;
   end;
   if not HelpMode then
   begin
    Rect.yBottom := Min(0,FrameSize)+Space;
    Rect.yTop := Attr.H-Space;
    Rect.xLeft := GetIDPos(Pos);
    Rect.xRight := Attr.W-1-Min(0,FrameSize);
    WinInvalidateRect(HWindow,@Rect,false);
   end;
  end;
end;

Procedure TStatusBar.DeleteAllTexts;
 begin
  if Coll^.GetCount > 0 then
  begin
   Coll^.FreeAll;
   if not HelpMode then WinInvalidateRect(HWindow,nil,false);
  end;
end;

Procedure TStatusBar.AtDelete(Pos : LongInt);
 var
  Rect : RectL;
 begin
  Coll^.AtFree(Pos-1);
  if not HelpMode then
  begin
   Rect.yBottom := Min(0,FrameSize)+Space;
   Rect.yTop := Attr.H-Space;
   Rect.xLeft := GetIDPos(GetCount+1);
   Rect.xRight := Attr.W-1-Min(0,FrameSize);
   WinInvalidateRect(HWindow,@Rect,false);
  end;
end;

Procedure TStatusBar.SetHeight(aHeight : LongInt);
 begin
  if Attr.H <> aHeight then
  begin
   Attr.H := aHeight;
   if HWindow <> 0 then UpdateFrame;
  end;
end;

Function TStatusBar.GetPS : HPS;
 var
  PS : HPS;
  DC : HDC;
  DevRes : array[0..1]of LongInt;
  Size : SizeF;
  RealSize : LongInt;
 begin
  PS := WinGetPS(HWindow);
  if GpiSetCharSet(PS,1) then
  begin
   GpiSetCharSet(PS,0);
   GpiDeleteSetID(PS,1);
  end;
  GpiSetCharSet(PS,0);
  with Font do
  begin
   lMaxBaselineExt := 0;
   lAveCharWidth := 0;
   fsFontUse := fattr_FontUse_Outline;
  end;
  GpiCreateLogFont(PS,nil,1,Font);
  GpiSetCharSet(PS,1);
  DC := GpiQueryDevice(PS);
  DevQueryCaps(DC,caps_Horizontal_Font_Res,2,DevRes[0]);
  if FrameSize > 0 then RealSize := FrameSize else RealSize := 0;
  Size.cx := MakeFixed(((Attr.H-2*(RealSize+Space))*8*DevRes[0])div 720,0);
  Size.cy := MakeFixed(((Attr.H-2*(RealSize+Space))*8*DevRes[1])div 720,0);
  GpiSetCharBox(PS,Size);
  GetPS := PS;
end;

Procedure TStatusBar.RedrawText(Pos,Width,Align,Color : LongInt;OldText,NewText : PChar;PaintProc : PStatusBarPaintProc);
 var
  PS : HPS;
  FMetrics : FontMetrics;
  Point : PointL;
  Rect : RectL;
  x : LongInt;
  DC : HDC;
  DevRes : array[0..1]of LongInt;
  Size : SizeF;
  RealSize : LongInt;
 begin
  PS := WinGetPS(HWindow);
  if GpiSetCharSet(PS,1) then
  begin
   GpiSetCharSet(PS,0);
   GpiDeleteSetID(PS,1);
  end;
  GpiSetCharSet(PS,0);
  with Font do
  begin
   lMaxBaselineExt := 0;
   lAveCharWidth := 0;
   fsFontUse := fattr_FontUse_Outline;
  end;
  GpiCreateLogFont(PS,nil,1,Font);
  GpiSetCharSet(PS,1);
  DC := GpiQueryDevice(PS);
  DevQueryCaps(DC,caps_Horizontal_Font_Res,2,DevRes[0]);
  if FrameSize > 0 then RealSize := FrameSize else RealSize := 0;
  Size.cx := MakeFixed(((Attr.H-2*(RealSize+Space))*8*DevRes[0])div 720,0);
  Size.cy := MakeFixed(((Attr.H-2*(RealSize+Space))*8*DevRes[1])div 720,0);
  GpiSetCharBox(PS,Size);
  GpiQueryFontMetrics(PS,SizeOf(FMetrics),FMetrics);
  if OldText <> nil then
  begin
   Case Align of
    ta_Left: Point.X := Pos+Space;
    ta_Right: Point.X := Pos+Width-Space;
    ta_Center: Point.X := Pos+(Width-2*Space)div 2;
    else begin
          Point.X := Pos+Space;
          Align := ta_Left;
         end;
   end;
   Point.Y := RealSize+Space;
   Rect.xLeft := Pos;
   Rect.yBottom := RealSize;
   Rect.xRight := Pos+Width-RealSize;
   Rect.yTop := Attr.H-RealSize;
   x := 0;
   GpiSetColor(PS,sysclr_DialogBackGround);
   GpiSetTextAlignment(PS,Align,ta_Normal_Vert);
   if PaintProc <> nil then TStatusBarPaintProc(EndPaintProc)(PS,Point,Rect,OldText,false)
   else GpiCharStringPosAt(PS,Point,Rect,chs_Clip,StrLen(OldText),OldText,x);
  end;
  if NewText <> nil then
  begin
   Case Align of
    ta_Left: Point.X := Pos+Space;
    ta_Right: Point.X := Pos+Width-Space;
    ta_Center: Point.X := Pos+(Width-2*Space)div 2;
    else begin
          Point.X := Pos+Space;
          Align := ta_Left;
         end;
   end;
   Point.Y := RealSize+Space;
   Rect.xLeft := Pos;
   Rect.yBottom := RealSize;
   Rect.xRight := Pos+Width-RealSize;
   Rect.yTop := Attr.H-RealSize;
   x := 0;
   GpiSetColor(PS,Color);
   GpiSetTextAlignment(PS,Align,ta_Normal_Vert);
   if PaintProc <> nil then TStatusBarPaintProc(EndPaintProc)(PS,Point,Rect,NewText,True)
   else GpiCharStringPosAt(PS,Point,Rect,chs_Clip,StrLen(NewText),NewText,x);
  end;
  WinReleasePS(PS);
end;

Function TStatusBar.GetIDPos(ID : LongInt) : LongInt;
 var
  Pos,x : LongInt;
  StatusTemp : PStatusText;
  RealSize : LongInt;
 begin
  if FrameSize < 0 then RealSize := 0 else RealSize := FrameSize;
  Pos := RealSize;
  if ID = id_SBEndText then ID := Coll^.GetCount+1;
  for x := 0 to ID-2 do
  begin
   StatusTemp := Coll^.At(x);
   Inc(Pos,StatusTemp^.Width+RealSize);
  end;
  GetIDPos := Pos;
end;

Function TStatusBar.SetText(ID : LongInt;aText : PChar) : Bool;
 var
  StatusText : PStatusText;
 begin
  SetText := false;
  if (ID < 1) or (ID > Coll^.GetCount) then Exit;
  StatusText := Coll^.At(ID-1);
  if StatusText = nil then Exit;
  if (aText = nil) or (StatusText^.Text = nil) or (StrComp(aText,StatusText^.Text) <> 0) then
  begin
   if not HelpMode then RedrawText(GetIDPos(ID),StatusText^.Width,StatusText^.Align,StatusText^.Color,StatusText^.Text,aText,nil);
   with StatusText^ do
   begin
    if Text <> nil then StrDispose(Text);
    if aText = nil then Text := nil else Text := StrNew(aText);
   end;
  end;
  SetText := True;
end;

Function TStatusBar.GetText(ID : LongInt) : PChar;
 var
  StatusText : PStatusText;
 begin
  if (ID < 1) or (ID > Coll^.GetCount) then GetText := nil else
  begin
   StatusText := Coll^.At(ID-1);
   if StatusText = nil then GetText := nil else GetText := StatusText^.Text;
  end;
end;

Function TStatusBar.SetTextWidth(ID,aWidth : LongInt) : Bool;
 var
  StatusText : PStatusText;
 begin
  SetTextWidth := false;
  if (ID < 1) or (ID > Coll^.GetCount) then Exit;
  StatusText := Coll^.At(ID-1);
  if StatusText = nil then Exit;
  if StatusText^.Width <> aWidth then
  begin
   StatusText^.Width := aWidth;
   if not HelpMode then WinInvalidateRect(HWindow,nil,True);
  end;
  SetTextWidth := True;
end;

Function TStatusBar.GetTextWidth(ID : LongInt) : LongInt;
 var
  StatusText : PStatusText;
 begin
  if (ID < 1) or (ID > Coll^.GetCount) then GetTextWidth := -1 else
  begin
   StatusText := Coll^.At(ID-1);
   if StatusText = nil then GetTextWidth := 0 else GetTextWidth := StatusText^.Width;
  end;
end;

Function TStatusBar.SetTextAlign(ID,anAlign : LongInt) : Bool;
 var
  StatusText : PStatusText;
  Pos : LongInt;
 begin
  SetTextAlign := false;
  if (ID < 1) or (ID > Coll^.GetCount) then Exit;
  StatusText := Coll^.At(ID-1);
  if StatusText^.Align <> anAlign then if not HelpMode then
  begin
   Pos := GetIDPos(ID);
   RedrawText(Pos,StatusText^.Width,StatusText^.Align,StatusText^.Color,StatusText^.Text,nil,nil);
   StatusText^.Align := anAlign;
   RedrawText(Pos,StatusText^.Width,StatusText^.Align,StatusText^.Color,nil,StatusText^.Text,nil);
  end else StatusText^.Align := anAlign;
  SetTextAlign := True;
end;

Function TStatusBar.GetTextAlign(ID : LongInt) : LongInt;
 var
  StatusText : PStatusText;
 begin
  if (ID < 1) or (ID > Coll^.GetCount) then GetTextAlign := -1 else
  begin
   StatusText := Coll^.At(ID-1);
   GetTextAlign := StatusText^.Align;
  end;
end;

Function TStatusBar.SetTextColor(ID,aColor : LongInt) : Bool;
 var
  StatusText : PStatusText;
 begin
  SetTextColor := false;
  if (ID < 1) or (ID > Coll^.GetCount) then Exit;
  StatusText := Coll^.At(ID-1);
  if StatusText^.Color <> aColor then
  begin
   StatusText^.Color := aColor;
   if not HelpMode then RedrawText(GetIDPos(ID),StatusText^.Width,StatusText^.Align,StatusText^.Color,nil,StatusText^.Text,nil);
  end;
  SetTextColor := True;
end;

Function TStatusBar.GetTextColor(ID : LongInt) : LongInt;
 var
  StatusText : PStatusText;
 begin
  if (ID < 1) or (ID > Coll^.GetCount) then GetTextColor := -1 else
  begin
   StatusText := Coll^.At(ID-1);
   GetTextColor := StatusText^.Color;
  end;
end;

Procedure TStatusBar.SetHelpText(aText : PChar);
 var
  RealSize : LongInt;
 begin
  if HelpMode then
  begin
   if (aText = nil) or (HelpText = nil) or (StrComp(aText,HelpText) <> 0) then
   begin
    if FrameSize < 0 then RealSize := 0 else RealSize := FrameSize;
    RedrawText(RealSize,Attr.W-2*RealSize,HelpAlign,HelpColor,HelpText,aText,nil);
   end;
  end;
  if HelpText <> nil then StrDispose(HelpText);
  if aText = nil then HelpText := nil else HelpText := StrNew(aText);
end;

Function TStatusBar.GetHelpText : PChar;
 begin
  GetHelpText := HelpText;
end;

Function TStatusBar.SetHelpAlign(anAlign : LongInt) : LongInt;
 var
  RealSize : LongInt;
 begin
  SetHelpAlign := HelpAlign;
  if HelpAlign <> anAlign then if HelpMode then
  begin
   if FrameSize < 0 then RealSize := 0 else RealSize := FrameSize;
   RedrawText(RealSize,Attr.W-2*RealSize,HelpAlign,HelpColor,HelpText,nil,nil);
   HelpAlign := anAlign;
   RedrawText(RealSize,Attr.W-2*RealSize,HelpAlign,HelpColor,nil,HelpText,nil);
  end else HelpAlign := anAlign;
end;

Function TStatusBar.GetHelpAlign : LongInt;
 begin
  GetHelpAlign := HelpAlign;
end;

Function TStatusBar.SetHelpColor(aColor : LongInt) : LongInt;
 var
  RealSize : LongInt;
 begin
  SetHelpColor := HelpColor;
  if HelpColor <> aColor then
  begin
   HelpColor := aColor;
   if HelpMode then
   begin
    if FrameSize < 0 then RealSize := 0 else RealSize := FrameSize;
    RedrawText(RealSize,Attr.W-2*RealSize,HelpAlign,HelpColor,nil,HelpText,nil);
   end;
  end;
end;

Function TStatusBar.GetHelpColor : LongInt;
 begin
  GetHelpColor := HelpColor;
end;

Function TStatusBar.SetHelpMode(SwitchOn : Bool) : Bool;
 begin
  SetHelpMode := HelpMode;
  if SwitchOn <> HelpMode then
  begin
   HelpMode := SwitchOn;
   WinInvalidateRect(HWindow,nil,True);
  end;
end;

Function TStatusBar.GetHelpMode : Bool;
 begin
  GetHelpMode := HelpMode;
end;

Procedure TStatusBar.SetFont(NewFont : FAttrs);
 begin
  Font := NewFont;
  WinInvalidateRect(HWindow,nil,True);
end;

Procedure TStatusBar.GetFont(var aFont : FAttrs);
 begin
  aFont := Font;
end;

Function TStatusBar.ChangeFont : Bool;
 var
  NewFont : FAttrs;
 begin
  NewFont := Font;
  if GetFontName(HWindow,NewFont) then
  begin
   SetFont(NewFont);
   ChangeFont := True;
  end else ChangeFont := false;
end;

Procedure TStatusBar.SetEndText(aText : PChar);
 var
  Pos : LongInt;
  RealSize : LongInt;
 begin
  if (aText = nil) or (EndText = nil) or (StrComp(aText,EndText) <> 0) then
  begin
   if not HelpMode then
   begin
    Pos := GetIDPos(id_SBEndText);
    if FrameSize < 0 then RealSize := 0 else RealSize := FrameSize;
    RedrawText(Pos,Attr.W-Pos-RealSize,EndAlign,EndColor,EndText,aText,EndPaintProc);
   end;
   if EndText <> nil then StrDispose(EndText);
   if aText = nil then EndText := nil else EndText := StrNew(aText);
  end;
end;

Function TStatusBar.GetEndText : PChar;
 begin
  GetEndText := EndText;
end;

Function TStatusBar.SetEndAlign(anAlign : LongInt) : LongInt;
 var
  Pos : LongInt;
  RealSize : LongInt;
 begin
  SetEndAlign := EndAlign;
  if EndAlign <> anAlign then if not HelpMode then
  begin
   Pos := GetIDPos(id_SBEndText);
   if FrameSize < 0 then RealSize := 0 else RealSize := FrameSize;
   RedrawText(Pos,Attr.W-Pos-RealSize,EndAlign,EndColor,EndText,nil,EndPaintProc);
   EndAlign := anAlign;
   RedrawText(Pos,Attr.W-Pos-RealSize,EndAlign,EndColor,nil,EndText,EndPaintProc);
  end else EndAlign := anAlign;
end;

Function TStatusBar.GetEndAlign : LongInt;
 begin
  GetEndAlign := EndAlign;
end;

Function TStatusBar.SetEndColor(aColor : LongInt) : LongInt;
 var
  Pos : LongInt;
  RealSize : LongInt;
 begin
  SetEndColor := EndColor;
  if EndColor <> aColor then
  begin
   EndColor := aColor;
   if (not HelpMode) and (EndText <> nil) then
   begin
    Pos := GetIDPos(id_SBEndText);
    if FrameSize < 0 then RealSize := 0 else RealSize := FrameSize;
    RedrawText(Pos,Attr.W-Pos-RealSize,EndAlign,EndColor,nil,EndText,EndPaintProc);
   end;
  end;
end;

Function TStatusBar.GetEndColor : LongInt;
 begin
  GetEndColor := EndColor;
end;

Function TStatusBar.GetEndPaintProc : PStatusBarPaintProc;
 begin
  GetEndPaintProc := EndPaintProc;
end;

Procedure TStatusBar.SetEndPaintProc(aEndPaintProc : PStatusBarPaintProc);
 begin
  EndPaintProc := aEndPaintProc;
end;

Function TStatusBar.GetFrameSize : LongInt;
 begin
  GetFrameSize := FrameSize;
end;

Function TStatusBar.SetFrameSize(aFrameSize : LongInt) : LongInt;
 begin
  SetFrameSize := FrameSize;
  if FrameSize <> aFrameSize then
  begin
   FrameSize := aFrameSize;
   if HWindow <> 0 then WinInvalidateRect(HWindow,nil,True);
  end;
end;

Function TStatusBar.GetSpace : LongInt;
 begin
  GetSpace := Space;
end;

Function TStatusBar.SetSpace(aSpace : LongInt) : LongInt;
 begin
  SetSpace := Space;
  if Space <> aSpace then
  begin
   Space := aSpace;
   if HWindow <> 0 then WinInvalidateRect(HWindow,nil,True);
  end;
end;

Procedure TStatusBar.EnableInverted;
 begin
  if not Inverted then
  begin
   Inverted := True;
   if HWindow <> 0 then WinInvalidateRect(HWindow,nil,True);
  end;
end;

Procedure TStatusBar.DisableInverted;
 begin
  if Inverted then
  begin
   Inverted := false;
   if HWindow <> 0 then WinInvalidateRect(HWindow,nil,True);
  end;
end;

Function TStatusBar.GetInverted : Bool;
 begin
  GetInverted := Inverted;
end;

Function TStatusBar.SetInverted(SwitchOn : Bool) : Bool;
 begin
  SetInverted := Inverted;
  if Inverted <> SwitchOn then
  begin
   Inverted := SwitchOn;
   if HWindow <> 0 then WinInvalidateRect(HWindow,nil,True);
  end;
end;

Function TStatusBar.GetIDFromPos(Pos : PointL) : LongInt;
 var
  x : LongInt;
  ID : LongInt;
  RealSize : LongInt;
 Function Matches(StatusText : PStatusText) : Bool;
  var
   Oldx : LongInt;
  begin
   Inc(ID);
   Oldx := x;
   Inc(x,StatusText^.Width);
   if (Pos.X >= OldX) and (Pos.X <= x) then Matches := True else
   begin
    Matches := false;
    Inc(x,RealSize);
   end;
 end;
 var
  StatusText : PStatusText;
 begin
  if FrameSize < 0 then RealSize := 0 else RealSize := FrameSize;
  if HelpMode then GetIDFromPos := 0 else
  if (Pos.X < RealSize) or (Pos.X > Attr.W-RealSize) or (Pos.Y < RealSize) or (Pos.Y > Attr.H-RealSize) then GetIDFromPos := 0 else
  begin
   x := RealSize;
   ID := 0;
   StatusText := Coll^.FirstThat(@Matches);
   if StatusText <> nil then GetIDFromPos := ID else
   if (Pos.X >= x) and (Pos.X <= Attr.W-RealSize) then GetIDFromPos := id_SBEndText else GetIDFromPos := 0;
  end;
end;

Function TStatusBar.GetCount : LongInt;
 begin
  GetCount := Coll^.GetCount;
end;

Function TStatusBar.Transfer(DataPtr : Pointer;TransferFlag : LongInt) : LongInt;
 var
  x : LongInt;
  StatusText,OldStatusText : PStatusText;
 begin
  if TransferFlag = tf_GetData then
  begin
   with PStatusBarTransferRec(DataPtr)^ do
   begin
    Coll^.FreeAll;
    if HelpText <> nil then
    begin
     StrDispose(HelpText);
     HelpText := nil;
    end;
   end;
   for x := 0 to Coll^.GetCount-1 do
   begin
    OldStatusText := Coll^.At(x);
    StatusText := New(PStatusText,Init(StrNew(OldStatusText^.Text),OldStatusText^.Width,OldStatusText^.Align,OldStatusText^.Color));
    PStatusBarTransferRec(DataPtr)^.Coll^.Insert(StatusText);
   end;
   PStatusBarTransferRec(DataPtr)^.HelpText := StrNew(HelpText);
   PStatusBarTransferRec(DataPtr)^.HelpMode := HelpMode;
   PStatusBarTransferRec(DataPtr)^.HelpAlign := HelpAlign;
   PStatusBarTransferRec(DataPtr)^.HelpColor := HelpColor;
   PStatusBarTransferRec(DataPtr)^.Font := Font;
   PStatusBarTransferRec(DataPtr)^.EndText := StrNew(EndText);
   PStatusBarTransferRec(DataPtr)^.EndAlign := EndAlign;
   PStatusBarTransferRec(DataPtr)^.EndColor := EndColor;
   PStatusBarTransferRec(DataPtr)^.FrameSize := FrameSize;
   PStatusBarTransferRec(DataPtr)^.Space := Space;
   PStatusBarTransferRec(DataPtr)^.Inverted := Inverted;
  end else if TransferFlag = tF_SetData then
  begin
   Coll^.FreeAll;
   for x := 0 to PStatusBarTransferRec(DataPtr)^.Coll^.GetCount-1 do
   begin
    OldStatusText := PStatusBarTransferRec(DataPtr)^.Coll^.At(x);
    StatusText := New(PStatusText,Init(StrNew(OldStatusText^.Text),OldStatusText^.Width,OldStatusText^.Align,OldStatusText^.Color));
    Coll^.Insert(StatusText);
   end;
   HelpText := StrNew(PStatusBarTransferRec(DataPtr)^.HelpText);
   HelpMode := PStatusBarTransferRec(DataPtr)^.HelpMode;
   HelpAlign := PStatusBarTransferRec(DataPtr)^.HelpAlign;
   HelpColor := PStatusBarTransferRec(DataPtr)^.HelpColor;
   Font := PStatusBarTransferRec(DataPtr)^.Font;
   EndText := StrNew(PStatusBarTransferRec(DataPtr)^.EndText);
   EndAlign := PStatusBarTransferRec(DataPtr)^.EndAlign;
   EndColor := PStatusBarTransferRec(DataPtr)^.EndColor;
   FrameSize := PStatusBarTransferRec(DataPtr)^.FrameSize;
   Space := PStatusBarTransferRec(DataPtr)^.Space;
   Inverted := PStatusBarTransferRec(DataPtr)^.Inverted;
   WinInvalidateRect(HWindow,nil,True);
  end;
  Transfer := SizeOf(TStatusBarTransferRec);
end;

Procedure TStatusBar.FillMouseNotify(Notify : PStatusBarMouseNotify;Msg : PMessage);
 begin
  if (Notify <> nil) and (Msg <> nil) then
  begin
   Notify^.Message := Msg;
   Notify^.Pos.X := SmallInt(Points(Msg^.Param1).X);
   Notify^.Pos.Y := SmallInt(Points(Msg^.Param1).Y);
   Notify^.HelpMode := HelpMode;
   Notify^.ID := GetIDFromPos(Notify^.Pos);
  end;
end;

Procedure TStatusBar.WMButton1Down(var Msg : TMessage);
 var
  Notify : TStatusBarMouseNotify;
 begin
  DefWndProc(Msg);
  FillMouseNotify(@Notify,@Msg);
  SendControl(sbn_Button1Down,LongInt(@Notify));
end;

Procedure TStatusBar.WMButton2Down(var Msg : TMessage);
 var
  Notify : TStatusBarMouseNotify;
 begin
  DefWndProc(Msg);
  FillMouseNotify(@Notify,@Msg);
  SendControl(sbn_Button2Down,LongInt(@Notify));
end;

Procedure TStatusBar.WMButton3Down(var Msg : TMessage);
 var
  Notify : TStatusBarMouseNotify;
 begin
  DefWndProc(Msg);
  FillMouseNotify(@Notify,@Msg);
  SendControl(sbn_Button3Down,LongInt(@Notify));
end;

Procedure TStatusBar.WMButton1Click(var Msg : TMessage);
 var
  Notify : TStatusBarMouseNotify;
 begin
  DefWndProc(Msg);
  FillMouseNotify(@Notify,@Msg);
  SendControl(sbn_Button1Click,LongInt(@Notify));
end;

Procedure TStatusBar.WMButton2Click(var Msg : TMessage);
 var
  Notify : TStatusBarMouseNotify;
 begin
  DefWndProc(Msg);
  FillMouseNotify(@Notify,@Msg);
  SendControl(sbn_Button2Click,LongInt(@Notify));
end;

Procedure TStatusBar.WMButton3Click(var Msg : TMessage);
 var
  Notify : TStatusBarMouseNotify;
 begin
  DefWndProc(Msg);
  FillMouseNotify(@Notify,@Msg);
  SendControl(sbn_Button3Click,LongInt(@Notify));
end;

Procedure TStatusBar.WMButton1DblClk(var Msg : TMessage);
 var
  Notify : TStatusBarMouseNotify;
 begin
  DefWndProc(Msg);
  FillMouseNotify(@Notify,@Msg);
  SendControl(sbn_Button1DblClk,LongInt(@Notify));
end;

Procedure TStatusBar.WMButton2DblClk(var Msg : TMessage);
 var
  Notify : TStatusBarMouseNotify;
 begin
  DefWndProc(Msg);
  FillMouseNotify(@Notify,@Msg);
  SendControl(sbn_Button2DblClk,LongInt(@Notify));
end;

Procedure TStatusBar.WMButton3DblClk(var Msg : TMessage);
 var
  Notify : TStatusBarMouseNotify;
 begin
  DefWndProc(Msg);
  FillMouseNotify(@Notify,@Msg);
  SendControl(sbn_Button3DblClk,LongInt(@Notify));
end;

Procedure TStatusBar.WMMouseMove(var Msg : TMessage);
 var
  Notify : TStatusBarMouseNotify;
 begin
  DefWndProc(Msg);
  FillMouseNotify(@Notify,@Msg);
  SendControl(sbn_MouseMove,LongInt(@Notify));
end;

Procedure TStatusBar.WMContextMenu(var Msg : TMessage);
 var
  Notify : TStatusBarMouseNotify;
 begin
  DefWndProc(Msg);
  FillMouseNotify(@Notify,@Msg);
  SendControl(sbn_ContextMenu,LongInt(@Notify));
end;

Procedure TStatusBar.WMInitMenu(var Msg : TMessage);
 var
  Notify : TStatusBarMouseNotify;
 begin
  DefWndProc(Msg);
  FillMouseNotify(@Notify,@Msg);
  SendControl(sbn_InitMenu,LongInt(@Notify));
end;

Procedure TStatusBar.WMMenuSelect(var Msg : TMessage);
 var
  Notify : TStatusBarMouseNotify;
 begin
  DefWndProc(Msg);
  FillMouseNotify(@Notify,@Msg);
  SendControl(sbn_MenuSelect,LongInt(@Notify));
end;

Procedure TStatusBar.WMMenuEnd(var Msg : TMessage);
 var
  Notify : TStatusBarMouseNotify;
 begin
  DefWndProc(Msg);
  FillMouseNotify(@Notify,@Msg);
  SendControl(sbn_MenuEnd,LongInt(@Notify));
end;

{ TDialog }

Constructor TDialog.Init(aParent : PWindowsObject;anID : LongInt);
 begin
  inherited Init(aParent);
  WndProc := PMAppDlgProc;
  OldWndProc := @WinDefDlgProc;
  with Attr do
  begin
   Module := Application^.GetModule;
   ID := anID;
   Params := @Self;
  end;
  IsModal := false;
  EnableCenterDialog;
  EnableDialog;
end;

Constructor TDialog.Load(var S : TStream);
 begin
  inherited Load(S);
  WndProc := PMAppDlgProc;
  OldWndProc := @WinDefDlgProc;
  with Attr do
  begin
   Module := 0;
   S.Read(ID,SizeOf(ID));
   Params := @Self;
  end;
  S.Read(IsModal,SizeOf(IsModal));
end;

Procedure TDialog.Store(var S : TStream);
 begin
  inherited Store(S);
  S.Write(Attr.ID,SizeOf(Attr.ID));
  S.Write(IsModal,SizeOf(IsModal));
end;

Procedure TDialog.EnableCenterDialog;
 begin
  SetFlags(wf_CenterDialog,True);
end;

Procedure TDialog.DisableCenterDialog;
 begin
  SetFlags(wf_CenterDialog,false);
end;

Procedure TDialog.EnableModalParentOwner;
 begin
  SetFlags(wf_ModalParentOwner,True);
end;

Procedure TDialog.DisableModalParentOwner;
 begin
  SetFlags(wf_ModalParentOwner,false);
end;

Procedure TDialog.EnableDialog;
 begin
  SetFlags(wf_Dialog,True);
end;

Procedure TDialog.DisableDialog;
 begin
  SetFlags(wf_Dialog,false);
end;

Procedure TDialog.EnableRectCenter;
 begin
  SetFlags(wf_RectCenter,True);
end;

Procedure TDialog.DisableRectCenter;
 begin
  SetFlags(wf_RectCenter,false);
end;

Function TDialog.GetClassName : PChar;
 begin
  GetClassName := wc_Frame;
end;

Function TDialog.Create : Bool;
 begin
  IsModal := false;
  CreationWindow := @Self;
  HWindow := WinLoadDlg(GetHParent,GetHOwner,WndProc,Attr.Module,Attr.ID,Attr.Params);
  Create :=  HWindow  <> 0;
end;

Function TDialog.Execute : LongInt;
 var
  Return : LongInt;
  HParent : HWnd;
 begin
  IsModal := True;
  if IsModal and not IsFlagSet(wf_ModalParentOwner) then HParent := HWnd_Desktop else HParent := GetHParent;
  CreationWindow := @Self;
  Return := WinDlgBox(HParent,GetHOwner,WndProc,Attr.Module,Attr.ID,Attr.Params);
  if Return = $FFFF then Application^.Error(err_WindowCreate);
  Execute := Return;
end;

Procedure TDialog.CloseWindow;
 begin
  if IsModal then EndDlg(id_Cancel) else WinDestroyWindow(HWindow);
end;

Procedure TDialog.SetupWindow;
 var
  Swap,Swap2 : Swp;
  Point,Point2 : PointL;
  HParent,P : HWnd;
  MaxW,MaxH : LongInt;
  Rect,Rect2 : RectL;
 begin
  inherited SetupWindow;
  if IsFlagSet(wf_CenterDialog) then
  begin
   HParent := GetHParent;
   if IsFlagSet(wf_RectCenter) then
   begin
    WinQueryWindowRect(HParent,Rect);
    WinQueryWindowRect(HWindow,Rect2);
    Point.X := (Rect.xRight-Rect.xLeft-(Rect2.xRight-Rect2.xLeft)) div 2;
    Point.Y := (Rect.yTop-Rect.yBottom-(Rect2.yTop-Rect2.yBottom)) div 2;
   end else
   begin
    WinQueryWindowPos(HParent,Swap);
    WinQueryWindowPos(HWindow,Swap2);
    Point.X := (Swap.cX-Swap2.cX) div 2;
    Point.Y := (Swap.cY-Swap2.cY) div 2;
   end;
   if IsModal and (not IsFlagSet(wf_ModalParentOwner)) then
   begin
    if (Parent <> nil) and ((not Parent^.IsFlagSet(wf_Dialog)) or ((not PDialog(Parent)^.IsModal) and (PDialog(Parent)^.Parent <> nil)))
    then WinMapWindowPoints(HParent,HWnd_Desktop,Point,1);
   end;
   if IsFlagSet(wf_RectCenter) then
   begin
    MaxW := WinQuerySysValue(HWnd_Desktop,sv_CxScreen);
    if Point.X+Rect2.xRight-Rect2.xLeft > MaxW then Point.X := MaxW-(Rect2.xRight-Rect2.xLeft);
    if Point.X < 0 then Point.X := 0;
    MaxH := WinQuerySysValue(HWnd_Desktop,sv_CyScreen);
    if Point.Y+Rect.yTop-Rect.yBottom > MaxH then Point.Y := MaxH-(Rect.yTop-Rect.yBottom);
    if Point.Y < 0 then Point.Y := 0;
   end else
   begin
    MaxW := WinQuerySysValue(HWnd_Desktop,sv_CxScreen);
    if Point.X+Swap2.cX > MaxW then Point.X := MaxW-Swap2.cX;
    if Point.X < 0 then Point.X := 0;
    MaxH := WinQuerySysValue(HWnd_Desktop,sv_CyScreen);
    if Point.Y+Swap2.cY > MaxH then Point.Y := MaxH-Swap2.cY;
    if Point.Y < 0 then Point.Y := 0;
   end;
   WinSetWindowPos(HWindow,0,Point.X,Point.Y,0,0,swp_Move or swp_Activate);
  end;
end;

Function TDialog.GetID : LongInt;
 begin
  GetID := Attr.ID;
end;

Procedure TDialog.SetID(aID : LongInt);
 begin
  Attr.ID := aID;
  WinSetWindowUShort(HWindow,qws_ID,Attr.ID);
end;

Function TDialog.Activate : Bool;
 begin
  Activate := WinSetWindowPos(HWindow,0,0,0,0,0,swp_Activate);
end;

Procedure TDialog.EndDlg(aRetValue : LongInt);
 begin
  if IsModal then
  begin
   WinDismissDlg(HWindow,aRetValue);
   WinDestroyWindow(HWindow);
  end else WinDestroyWindow(HWindow);
end;

Function TDialog.GetItemHandle(DlgItemID : LongInt) : HWnd;
 begin
  GetItemHandle := WinWindowFromID(HWindow,DlgItemID);
end;

Function TDialog.GetDlgItemText(DlgItemID : LongInt;BufferMax : LongInt;Buffer : PChar): LongInt;
 begin
  GetDlgItemText := WinQueryDlgItemText(HWindow,DlgItemID,BufferMax,Buffer);
end;

Function TDialog.GetDlgItemTextLength(DlgItemID : LongInt) : LongInt;
 begin
  GetDlgItemTextLength := WinQueryDlgItemTextLength(HWindow,DlgItemID);
end;

Function TDialog.SendDlgItemMsg(DlgItemID : LongInt;aMsg,Param1,Param2 : LongInt) : LongInt;
 begin
  SendDlgItemMsg := WinSendDlgItemMsg(HWindow,DlgItemID,aMsg,Param1,Param2);
end;

Function TDialog.GetDefButton : HWnd;
 begin
  GetDefButton := WinQueryWindowULong(HWindow,qwl_DefButton);
end;

Procedure TDialog.Ok(var Msg: TMessage);
 begin
  if CanClose then
  begin
   TransferData(tf_GetData);
   EndDlg(id_Ok);
  end;
end;

Procedure TDialog.Cancel(var Msg: TMessage);
 begin
  EndDlg(id_Cancel);
end;

Procedure TDialog.WMInitDlg(var Msg : TMessage);
 begin
  SetupWindow;
  Msg.Result := LongInt(True);
end;

Procedure TDialog.DispatchScroll(var Msg : TMessage);
 var
  FocusChld : PWindowsObject;
 begin
  FocusChld := ChildWithID(Msg.Param1Lo);
  if FocusChld <> nil then MsgPerform(FocusChld,Msg,nf_First+Msg.Param2Hi,TWindowsObject_DefNotificationProc)
  else MsgPerform(@Self,Msg,id_First+Msg.Param1Lo,TWindowsObject_DefCommandProc);
end;

Procedure TDialog.WMHScroll(var Msg : TMessage);
 begin
  DispatchScroll(Msg);
end;

Procedure TDialog.WMVScroll(var Msg : TMessage);
 begin
  DispatchScroll(Msg);
end;

Procedure TDialog.SizeChanged(OldW,OldH,NewW,NewH : LongInt);
 begin
end;

Procedure TDialog.PositionChanged(OldX,OldY,NewX,NewY : LongInt);
 begin
end;

Procedure TDialog.WMSize(var Msg : TMessage);
 var
  Old,New : Swp;
 begin
  WinQueryWindowPos(HWindow,Old);
  DefWndProc(Msg);
  WinQueryWindowPos(HWindow,New);
  if (Old.cx <> New.cx) or (Old.cy <> New.cy) then SizeChanged(Old.cx,Old.cy,New.cx,New.cy);
end;

Procedure TDialog.WMAdjustFramePos(var Msg : TMessage);
 var
  Old : Swp;
  New : PSwp;
 begin
  WinQueryWindowPos(HWindow,Old);
  DefWndProc(Msg);
  New := PSwp(Msg.Param1);
  if (New^.fl and swp_Size) = swp_Size then
  begin
   if (New^.cx <> Old.cx) or (New^.cy <> Old.cy) then SizeChanged(Old.cx,Old.cy,New^.cx,New^.cy);
  end;
  if (New^.fl and swp_Move) = swp_Move then
  begin
   if (New^.Y <> Old.Y) or (New^.X <> Old.X) then PositionChanged(Old.X,Old.Y,New^.X,New^.Y);
  end;
end;

{ TDlgWindow }

Destructor TDlgWindow.Done;
 begin
  WinRemoveSwitchEntry(Switch);
  inherited Done;
end;

Procedure TDlgWindow.SetupWindow;
 var
  Sw : SwCntrl;
 begin
  inherited SetupWindow;
  FillChar(Sw,SizeOf(Sw),0);
  with Sw do
  begin
   HWnd := HWindow;
   WinQueryWindowText(HWindow,SizeOf(szSwTitle),szSwTitle);
  end;
  Switch := WinCreateSwitchEntry(HAnchor,@Sw);
end;

Procedure TDlgWindow.SetCaption(aTitle : PChar);
 var
  Sw : SwCntrl;
 begin
  WinSetWindowText(HWindow,aTitle);
  WinQuerySwitchEntry(Switch,@Sw);
  StrCopy(Sw.szSwTitle,aTitle);
  WinChangeSwitchEntry(Switch,@Sw);
end;

Procedure TDlgWindow.IconSaver(fShow : Bool);
 var
  Enum : HEnum;
  HWndChild : HWnd;
 begin
  Enum := WinBeginEnumWindows(HWindow);
  repeat
   HWndChild := WinGetNextWindow(Enum);
   if HWndChild = 0 then Break;
   WinShowWindow(HWndChild,fShow);
  until false;
  WinEndEnumWindows(Enum);
end;

Procedure TDlgWindow.WMMinMaxFrame(var Msg : TMessage);
 var
  fShow : Bool;
 begin
  fShow := (PSwp(Msg.Param1)^.fl and swp_Minimize) <> swp_Minimize;
  WinEnableWindowUpdate(HWindow,false);
  IconSaver(fShow);
  WinEnableWindowUpdate(HWindow,True);
  DefWndProc(Msg);
end;

{ TMDIMoreDialog }

Constructor TMDIMoreDialog.Init(aParent : PWindowsObject;anID : LongInt;aMDIClient : PMDIClient;aFocusChild : PFrameWindow);
 begin
  inherited Init(aParent,anID);
  MDIClient := aMDIClient;
  FocusChild := aFocusChild;
  ListBox := New(PListBox,InitResource(@Self,id_MDIMoreListBox));
end;

Procedure TMDIMoreDialog.SetupWindow;
 var
  Found : Bool;
  SelIndex : LongInt;
  Buffer : PChar;
  BufferSize : LongInt;
  Char50 : array[0..50]of Char;
 Procedure AddChildrenToList(aChild : PFrameWindow);
  begin
   if aChild^.IsFlagSet(wf_MDIChild) then
   begin
    if aChild^.Attr.Title <> nil then ListBox^.AddString(aChild^.Attr.Title)
    else ListBox^.AddString(' ');
    if aChild = FocusChild then Found := True else if not Found then Inc(SelIndex);
   end;
 end;
 begin
  inherited SetupWindow;
  Found := false;
  SelIndex := 0;
  MDIClient^.ForEach(@AddChildrenToList);
  ListBox^.SetSelIndex(SelIndex);
  if PMDIWindow(MDIClient^.Parent)^.Attr.Title <> nil then
  begin
   BufferSize := StrLen(PMDIWindow(MDIClient^.Parent)^.Attr.Title)+30;
   GetMem(Buffer,BufferSize);
   if Buffer = nil then Exit;
   StrCopy(Buffer,PMDIWindow(MDIClient^.Parent)^.Attr.Title);
   Application^.LoadString(rs_MDIMoreTitle,Char50,SizeOf(Char50));
   StrCat(Buffer,Char50);
   WinSetWindowText(HWindow,Buffer);
   FreeMem(Buffer,BufferSize);
  end;
  ListBox^.Focus;
end;

Procedure TMDIMoreDialog.Ok(var Msg : TMessage);
 var
  SelIndex : LongInt;
  Child : PWindowsObject;
 Function FindChildWithNr(aChild : PWindowsObject) : Bool;
  begin
   if aChild^.IsFlagSet(wf_MDIChild) then
   begin
    Dec(SelIndex);
    FindChildWithNr := SelIndex <= -1;
   end else FindChildWithNr := false;
 end;
 begin
  SelIndex := ListBox^.GetSelIndex;
  if SelIndex <> lit_None then
  begin
   Child := MDIClient^.FirstThat(@FindChildWithNr);
   if Child <> nil then Child^.Focus;
  end;
  inherited Ok(Msg);
end;

Procedure TMDIMoreDialog.IDListBox(var Msg : TMessage);
 begin
  if Msg.Param1Hi = ln_Enter then Ok(Msg);
end;

{ TInputDialog }

Constructor TInputDialog.Init(aParent : PWindowsObject;aCaption,aPrompt,aBuffer : PChar;aBufferSize : LongInt);
 begin
  inherited Init(aParent,id_InputDialog);
  Caption := aCaption;
  Prompt := aPrompt;
  Buffer := aBuffer;
  BufferSize := aBufferSize;
end;

Procedure TInputDialog.SetupWindow;
 begin
  inherited SetupWindow;
  WinSetWindowText(HWindow,Caption);
  WinSetDlgItemText(HWindow,id_Prompt,Prompt);
  WinSetDlgItemText(HWindow,id_Input,Buffer);
  SendDlgItemMsg(id_Input,em_SetTextLimit,BufferSize-1,0);
  WinSetFocus(HWnd_Desktop,GetItemHandle(id_Input));
end;

Function TInputDialog.CanClose : Bool;
 begin
  GetDlgItemText(id_Input,BufferSize,Buffer);
  CanClose := True;
end;

{ TSearchDialog }

Constructor TSearchDialog.Init(aParent : PWindowsObject;anID : LongInt;DoReplace : Bool;aMLE : PMLE;aSearchData : PMLE_SearchData;aStyle : PLongInt);
 begin
  inherited Init(aParent,anID);
  Replace := DoReplace;
  MLE := aMLE;
  SearchData := aSearchData;
  Style := aStyle;
  SearchEdit := New(PEntryField,InitResource(@Self,id_SearchEdit,100));
  if Replace then ReplaceEdit := New(PEntryField,InitResource(@Self,id_ReplaceEdit,100)) else ReplaceEdit := nil;
  Check[1] := New(PCheckBox,InitResource(@Self,id_SearchCheck1));
  if Replace then Check[2] := New(PCheckBox,InitResource(@Self,id_SearchCheck2)) else Check[2] := nil;
  Radio[1] := New(PRadioButton,InitResource(@Self,id_SearchRadio1));
  Radio[2] := New(PRadioButton,InitResource(@Self,id_SearchRadio2));
end;

Procedure TSearchDialog.SetupWindow;
 begin
  inherited SetupWindow;
  with SearchEdit^ do
  begin
   Focus;
   SetText(SearchData^.pchFind);
   SelectAll;
  end;
  if ReplaceEdit <> nil then ReplaceEdit^.SetText(SearchData^.pchReplace);
  if Style^ and mlfSearch_CaseSensitive = mlfSearch_CaseSensitive then Check[1]^.Check;
  if Replace and (Style^ and mlfSearch_ChangeAll = mlfSearch_ChangeAll) then Check[2]^.Check;
  Radio[1]^.Check;
end;

Procedure TSearchDialog.Ok(var Msg : TMessage);
 begin
  SearchEdit^.GetText(SearchData^.pchFind,100);
  SearchData^.cchFind := StrLen(SearchData^.pchFind);
  if Replace then
  begin
   ReplaceEdit^.GetText(SearchData^.pchReplace,100);
   SearchData^.cchReplace := StrLen(SearchData^.pchReplace);
   if Check[2]^.GetCheck = bf_Checked then Style^ := Style^ or mlfSearch_ChangeAll else Style^ := Style^ and not mlfSearch_ChangeAll;
  end else SearchData^.cchReplace := 0;
  if Check[1]^.GetCheck = bf_Checked then Style^ := Style^ or mlfSearch_CaseSensitive else Style^ := Style^ and not mlfSearch_CaseSensitive;
  if Radio[1]^.GetCheck = bf_Checked then SearchData^.iptStart := 0 else SearchData^.iptStart := -1;
  inherited Ok(Msg);
end;

Procedure RegisterAll;
 begin
  RegisterObjects;
  {RegisterValidate;}
  RegisterPMApp;
end;

Procedure RegisterPMApp;
 begin
  RegisterType(RWindowsObject);
  RegisterType(RWindow);
  RegisterType(RFrameControl);
  RegisterType(RFrameWindow);
  RegisterType(RMDIWindow);
  RegisterType(RMDIClient);
  RegisterType(RFrameObject);
  RegisterType(RScroller);
  RegisterType(RMenu);
  RegisterType(RTitleBar);
  RegisterType(RControl);
  RegisterType(RButton);
  RegisterType(RIconButton);
  RegisterType(RBitmapButton);
  RegisterType(RHelpButton);
  RegisterType(RBmpButton);
  RegisterType(RStatic);
  RegisterType(RGroupBox);
  RegisterType(RCheckBox);
  RegisterType(RRadioButton);
  RegisterType(R3State);
  RegisterType(REntryField);
  RegisterType(RMLE);
  RegisterType(RIcon);
  RegisterType(RSysIcon);
  RegisterType(RBitmap);
  RegisterType(RListBox);
  RegisterType(RComboBox);
  RegisterType(RSlider);
  RegisterType(RScrollBar);
  RegisterType(RMenuBar);
  RegisterType(RNotebook);
  RegisterType(RSpinButton);
  RegisterType(RContainer);
  RegisterType(RValueSet);
  RegisterType(RCircularSlider);
  RegisterType(REditWindow);
  RegisterType(RFileWindow);
  RegisterType(RDialog);
  RegisterType(RDlgWindow);
  RegisterType(RToolBar);
  RegisterType(RStatusBar);
  RegisterType(RExtScrollBar);
end;

Function HeapFunc(Size : LongInt) : LongInt;
 begin
  HeapFunc := 1;
end;

begin
 CreationWindow := nil;
 HeapError := @HeapFunc;
end.
