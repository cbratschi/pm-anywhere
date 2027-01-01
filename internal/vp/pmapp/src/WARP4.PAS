(* Warp4: Not supported constants                   *)
(* Version: Version 3.00                            *)
(* (c) 1995-2001 by Christoph Bratschi              *)
(* E-Mail: Christoph@bratschi.net                   *)

unit Warp4;

interface

const
    //Mouse
    wm_MouseEnter = $41e;
    wm_MouseLeave = $41f;

    //Notebook
    bkn_PageSelectedPending = 134;
    bkm_QueryPageInfo = $0368;
    bkm_SetPageInfo = $0367;

    //ListBox
    lm_InsertMultItems = $016f;
    lm_SetItemWidth = $0660;

    //Container
    cm_InsertRecordArray = $0351;
    cm_MoveTree = $0352;
    cm_SetTextVisibility = $0353;

    //WinDrawBorder
    db_Raised = $0400;
    db_Depressed = $0800;
    db_Trough = $1000;
    db_Fence = $2000;
    db_Field = $4000;
    db_CornerBorder = $8000;

    //WinDrawPointer
    dp_MiniIcon = $0004;

    //DosQuerySysInfo
    qsv_NumProcessors = 26;
    qsv_MaxHPrMem = 27; //max high private mem
    qsv_MaxHSHMem = 28; //max high shared mem
    qsv_MaxProcesses = 29;
    qsv_VirtualAddressLimit = 30; //Hex
    qsv_Int10Enabled = 31;
    qsv_Max = qsv_Int10Enabled;

    //Window styles
    ws_TopMost = $200000;

//DosFindFirst bugs:
//a) MUST_HAVE_DIRECTORY fails on read only fat directories!!!
//b) not all values returned by MUST_HAVE_DIRECTORY are directories!!!

implementation

end.
