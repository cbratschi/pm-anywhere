package pm

// exports is the single registry for flat OS/2 procedures. A declaration
// identifies a callable boundary. Flags, messages and device capabilities
// can still have limits. The separate Pascal table records stack sizes.
var exports = newExportCatalog()

// init installs method expressions once, without capturing a guest.
// Keep OS/2 ABI ordinals in this catalog next to the actual Go adapters.
func init() {
    exports.registerDOS()
    exports.registerPM()
    exports.registerGraphics()
    exports.registerServices()
    exports.registerUnicode()
}

// registerDOS maps process, file, semaphore, queue and session APIs to their guest ordinals.
func (c exportCatalog) registerDOS() {
    doscalls := c.module("DOSCALLS")

    doscalls.add(110, "DosForceDelete", (*Machine).dosForceDelete)
    doscalls.add(111, "DosKillThread", (*Machine).dosKillThread)
    doscalls.add(209, "DosSetMaxFH", (*Machine).dosSetMaxFH)
    doscalls.add(212, "DosError", (*Machine).dosError)
    doscalls.add(218, "DosSetFileInfo", (*Machine).dosSetFileInfo)
    doscalls.add(219, "DosSetPathInfo", (*Machine).dosSetPathInfo)
    doscalls.add(220, "DosSetDefaultDisk", (*Machine).dosSetDefaultDisk)
    doscalls.add(223, "DosQueryPathInfo", (*Machine).dosQueryPathInfo)
    doscalls.add(224, "DosQueryHType", (*Machine).dosQueryHType)
    doscalls.add(226, "DosDeleteDir", (*Machine).dosDeleteDir)
    doscalls.add(227, "DosScanEnv", (*Machine).dosScanEnv)
    doscalls.add(228, "DosSearchPath", (*Machine).dosSearchPath)
    doscalls.add(229, "DosSleep", (*Machine).dosSleep)
    doscalls.add(230, "DosGetDateTime", (*Machine).dosGetDateTime)
    doscalls.add(231, "DosDevConfig", (*Machine).dosDevConfig)
    doscalls.add(232, "DosEnterCritSec", (*Machine).dosEnterCritSec)
    doscalls.add(233, "DosExitCritSec", (*Machine).dosExitCritSec)
    doscalls.add(234, "DosExit", (*Machine).dosExit)
    doscalls.add(235, "DosKillProcess", (*Machine).dosKillProcess)
    doscalls.add(236, "DosSetPriority", (*Machine).dosSetPriority)
    doscalls.add(237, "DosResumeThread", (*Machine).dosResumeThread)
    doscalls.add(238, "DosSuspendThread", (*Machine).dosSuspendThread)
    doscalls.add(239, "DosCreatePipe", (*Machine).dosCreatePipe)
    doscalls.add(241, "DosConnectNPipe", (*Machine).dosConnectNPipe)
    doscalls.add(242, "DosDisconnectNPipe", (*Machine).dosDisconnectNPipe)
    doscalls.add(243, "DosCreateNPipe", (*Machine).dosCreateNPipe)
    doscalls.add(244, "DosPeekNPipe", (*Machine).dosPeekNPipe)
    doscalls.add(245, "DosQueryNPHState", (*Machine).dosQueryNPHState)
    doscalls.add(253, "DosWaitNPipe", (*Machine).dosWaitNPipe)
    doscalls.add(254, "DosResetBuffer", (*Machine).dosResetBuffer)
    doscalls.add(255, "DosSetCurrentDir", (*Machine).dosSetCurrentDir)
    doscalls.add(256, "DosSetFilePtr", (*Machine).dosSetFilePtr)
    doscalls.add(257, "DosClose", (*Machine).dosClose)
    doscalls.add(258, "DosCopy", (*Machine).dosCopy)
    doscalls.add(259, "DosDelete", (*Machine).dosDelete)
    doscalls.add(260, "DosDupHandle", (*Machine).dosDupHandle)
    doscalls.add(263, "DosFindClose", (*Machine).dosFindClose)
    doscalls.add(264, "DosFindFirst", (*Machine).dosFindFirst)
    doscalls.add(265, "DosFindNext", (*Machine).dosFindNext)
    doscalls.add(270, "DosCreateDir", (*Machine).dosCreateDir)
    doscalls.add(271, "DosMove", (*Machine).dosMove)
    doscalls.add(272, "DosSetFileSize", (*Machine).dosSetFileSize)
    doscalls.add(273, "DosOpen", (*Machine).dosOpen)
    doscalls.add(274, "DosQueryCurrentDir", (*Machine).dosQueryCurrentDir)
    doscalls.add(275, "DosQueryCurrentDisk", (*Machine).dosQueryCurrentDisk)
    doscalls.add(276, "DosQueryFHState", (*Machine).dosQueryFHState)
    doscalls.add(277, "DosQueryFSAttach", (*Machine).dosQueryFSAttach)
    doscalls.add(278, "DosQueryFSInfo", (*Machine).dosQueryFSInfo)
    doscalls.add(279, "DosQueryFileInfo", (*Machine).dosQueryFileInfo)
    doscalls.add(280, "DosWaitChild", (*Machine).dosWaitChild)
    doscalls.add(281, "DosRead", (*Machine).dosRead)
    doscalls.add(282, "DosWrite", (*Machine).dosWrite)
    doscalls.add(283, "DosExecPgm", (*Machine).dosExecPgm)
    doscalls.add(284, "DosDevIOCtl", (*Machine).dosDevIOCtl)
    doscalls.add(286, "DosBeep", (*Machine).dosBeep)
    doscalls.add(287, "DosPhysicalDisk", (*Machine).dosPhysicalDisk)
    doscalls.add(290, "DosStopTimer", (*Machine).dosStopTimer)
    doscalls.add(291, "DosQueryCP", (*Machine).dosQueryCP)
    doscalls.add(296, "DosExitList", (*Machine).dosExitList)
    doscalls.add(299, "DosAllocMem", (*Machine).dosAllocMem)
    doscalls.add(300, "DosAllocSharedMem", (*Machine).dosAllocSharedMem)
    doscalls.add(301, "DosGetNamedSharedMem", (*Machine).dosGetNamedSharedMem)
    doscalls.add(302, "DosGetSharedMem", (*Machine).dosGetSharedMem)
    doscalls.add(303, "DosGiveSharedMem", (*Machine).dosGiveSharedMem)
    doscalls.add(304, "DosFreeMem", (*Machine).dosFreeMem)
    doscalls.add(305, "DosSetMem", (*Machine).dosSetMem)
    doscalls.add(306, "DosQueryMem", (*Machine).dosQueryMem)
    doscalls.add(311, "DosCreateThread", (*Machine).dosCreateThread)
    doscalls.add(312, "DosGetInfoBlocks", (*Machine).dosGetInfoBlocks)
    doscalls.add(317, "DosDebug", (*Machine).dosDebug)
    doscalls.add(318, "DosLoadModule", (*Machine).dosLoadModule, moduleLookup)
    doscalls.add(320, "DosQueryModuleName", (*Machine).dosQueryModuleName)
    doscalls.add(321, "DosQueryProcAddr", (*Machine).dosQueryProcAddr, mayOpenModal | procedureLookup)
    doscalls.add(322, "DosFreeModule", (*Machine).dosFreeModule)
    doscalls.add(323, "DosQueryAppType", (*Machine).dosQueryAppType)
    doscalls.add(324, "DosCreateEventSem", (*Machine).dosCreateEventSem)
    doscalls.add(325, "DosOpenEventSem", (*Machine).dosOpenEventSem)
    doscalls.add(326, "DosCloseEventSem", (*Machine).dosCloseEventSem)
    doscalls.add(327, "DosResetEventSem", (*Machine).dosResetEventSem)
    doscalls.add(328, "DosPostEventSem", (*Machine).dosPostEventSem)
    doscalls.add(329, "DosWaitEventSem", (*Machine).dosWaitEventSem)
    doscalls.add(330, "DosQueryEventSem", (*Machine).dosQueryEventSem)
    doscalls.add(331, "DosCreateMutExSem", (*Machine).dosCreateMutExSem)
    doscalls.add(332, "DosOpenMutExSem", (*Machine).dosOpenMutExSem)
    doscalls.add(333, "DosCloseMutExSem", (*Machine).dosCloseMutExSem)
    doscalls.add(334, "DosRequestMutExSem", (*Machine).dosRequestMutExSem)
    doscalls.add(335, "DosReleaseMutExSem", (*Machine).dosReleaseMutExSem)
    doscalls.add(348, "DosQuerySysInfo", (*Machine).dosQuerySysInfo)
    doscalls.add(349, "DosWaitThread", (*Machine).dosWaitThread)
    doscalls.add(350, "DosAsyncTimer", (*Machine).dosAsyncTimer)
    doscalls.add(351, "DosStartTimer", (*Machine).dosStartTimer)
    doscalls.add(352, "DosGetResource", (*Machine).dosGetResource)
    doscalls.add(353, "DosFreeResource", (*Machine).dosFreeResource)
    doscalls.add(354, "DosSetExceptionHandler", (*Machine).dosSetExceptionHandler)
    doscalls.add(355, "DosUnsetExceptionHandler", (*Machine).dosUnsetExceptionHandler)
    doscalls.add(356, "DosRaiseException", (*Machine).dosRaiseException)
    doscalls.add(357, "DosUnwindException", (*Machine).dosUnwindException)
    doscalls.add(362, "DosTmrQueryFreq", (*Machine).dosTmrQueryFreq)
    doscalls.add(363, "DosTmrQueryTime", (*Machine).dosTmrQueryTime)
    doscalls.add(372, "DosEnumAttribute", (*Machine).dosEnumAttribute)
    doscalls.add(378, "DosSetSignalExceptionFocus", (*Machine).dosSetSignalExceptionFocus)
    doscalls.add(380, "DosEnterMustComplete", (*Machine).dosEnterMustComplete)
    doscalls.add(381, "DosExitMustComplete", (*Machine).dosExitMustComplete)
    doscalls.add(382, "DosSetRelMaxFH", (*Machine).dosSetRelMaxFH)
    doscalls.add(418, "DosAcknowledgeSignalException", (*Machine).dosAcknowledgeSignalException)
    doscalls.add(425, "DosFlatToSel", (*Machine).dosFlatToSel)
    doscalls.add(426, "DosSelToFlat", (*Machine).dosSelToFlat)
    doscalls.add(454, "DosAllocThreadLocalMemory", (*Machine).dosAllocThreadLocalMemory)
    doscalls.add(455, "DosFreeThreadLocalMemory", (*Machine).dosFreeThreadLocalMemory)
    doscalls.add(460, "DosVerifyPidTid", (*Machine).dosVerifyPidTid)
    doscalls.add(572, "DosQueryResourceSize", (*Machine).dosQueryResourceSize)
    doscalls.add(586, "DosQueryProcType", (*Machine).dosQueryProcType)
    doscalls.add(873, "DosSetExtLIBPATH", (*Machine).dosSetExtLIBPATH)
    doscalls.add(874, "DosQueryExtLIBPATH", (*Machine).dosQueryExtLIBPATH)

    performance := doscalls.add(976, "DosPerfSysCall", (*Machine).dosPerfSysCall)

    doscalls.add(981, "DosOpenL", (*Machine).dosOpenL)
    doscalls.add(986, "DosSetFileLocksL", (*Machine).dosSetFileLocksL)
    doscalls.add(988, "DosSetFilePtrL", (*Machine).dosSetFilePtrL)
    doscalls.add(989, "DosSetFileSizeL", (*Machine).dosSetFileSizeL)

    //both libraries export the same performance counter procedure
    c.module("DOSCALL1").install(performance)

    quecalls := c.module("QUECALLS")

    quecalls.add(9, "DosReadQueue", (*Machine).dosReadQueue)
    quecalls.add(10, "DosPurgeQueue", (*Machine).dosPurgeQueue)
    quecalls.add(11, "DosCloseQueue", (*Machine).dosCloseQueue)
    quecalls.add(12, "DosQueryQueue", (*Machine).dosQueryQueue)
    quecalls.add(13, "DosPeekQueue", (*Machine).dosPeekQueue)
    quecalls.add(14, "DosWriteQueue", (*Machine).dosWriteQueue)
    quecalls.add(15, "DosOpenQueue", (*Machine).dosOpenQueue)
    quecalls.add(16, "DosCreateQueue", (*Machine).dosCreateQueue)

    sesmgr := c.module("SESMGR")

    sesmgr.add(37, "DosStartSession", (*Machine).dosStartSession, startsSession)
    sesmgr.add(38, "DosSelectSession", (*Machine).dosSelectSession)

    nls := c.module("NLS")

    nls.add(5, "DosQueryCtryInfo", (*Machine).dosQueryCtryInfo)
    nls.add(6, "DosQueryDBCSEnv", (*Machine).dosQueryDBCSEnv)
    nls.add(7, "DosMapCase", (*Machine).dosMapCase)
    nls.add(8, "DosQueryCollate", (*Machine).dosQueryCollate)

    msg := c.module("MSG")

    msg.add(6, "DosTrueGetMessage", (*Machine).dosTrueGetMessage)
}

// registerPM maps Presentation Manager windows, messages, dialogs and controls to their guest ordinals.
func (c exportCatalog) registerPM() {
    pmwin := c.module("PMWIN")

    pmwin.add(700, "WinAddAtom", (*Machine).winAddAtom)
    pmwin.add(701, "WinAlarm", (*Machine).winAlarm)
    pmwin.add(702, "WinBeginEnumWindows", (*Machine).winBeginEnumWindows)
    pmwin.add(703, "WinBeginPaint", (*Machine).winBeginPaint)
    pmwin.add(704, "WinCalcFrameRect", (*Machine).winCalcFrameRect)
    pmwin.add(705, "WinCancelShutdown", (*Machine).winCancelShutdown)
    pmwin.add(707, "WinCloseClipbrd", (*Machine).winCloseClipbrd)
    pmwin.add(708, "WinCompareStrings", (*Machine).winCompareStrings)
    pmwin.add(709, "WinCopyAccelTable", (*Machine).winCopyAccelTable)
    pmwin.add(713, "WinCreateAccelTable", (*Machine).winCreateAccelTable)
    pmwin.add(715, "WinCreateCursor", (*Machine).winCreateCursor)
    pmwin.add(716, "WinCreateMsgQueue", (*Machine).winCreateMsgQueue)
    pmwin.add(718, "WinDdeInitiate", (*Machine).winDdeInitiate)
    pmwin.add(719, "WinDdePostMsg", (*Machine).winDdePostMsg)
    pmwin.add(720, "WinDdeRespond", (*Machine).winDdeRespond)
    pmwin.add(721, "WinDeleteAtom", (*Machine).winDeleteAtom)
    pmwin.add(723, "WinDestroyAccelTable", (*Machine).winDestroyAccelTable)
    pmwin.add(725, "WinDestroyCursor", (*Machine).winDestroyCursor)
    pmwin.add(726, "WinDestroyMsgQueue", (*Machine).winDestroyMsgQueue)
    pmwin.add(727, "WinDestroyPointer", (*Machine).winDestroyPointer)
    pmwin.add(728, "WinDestroyWindow", (*Machine).winDestroyWindow)
    pmwin.add(729, "WinDismissDlg", (*Machine).winDismissDlg)
    pmwin.add(730, "WinDrawBitmap", (*Machine).winDrawBitmap)
    pmwin.add(731, "WinDrawBorder", (*Machine).winDrawBorder)
    pmwin.add(732, "WinDrawPointer", (*Machine).winDrawPointer)
    pmwin.add(733, "WinEmptyClipbrd", (*Machine).winEmptyClipbrd)
    pmwin.add(734, "WinEnablePhysInput", (*Machine).winEnablePhysInput)
    pmwin.add(735, "WinEnableWindow", (*Machine).winEnableWindow)
    pmwin.add(736, "WinEnableWindowUpdate", (*Machine).winEnableWindowUpdate)
    pmwin.add(737, "WinEndEnumWindows", (*Machine).winEndEnumWindows)
    pmwin.add(738, "WinEndPaint", (*Machine).winEndPaint)
    pmwin.add(739, "WinEnumClipbrdFmts", (*Machine).winEnumClipbrdFmts)
    pmwin.add(740, "WinEnumDlgItem", (*Machine).winEnumDlgItem)
    pmwin.add(743, "WinFillRect", (*Machine).winFillRect)
    pmwin.add(744, "WinFindAtom", (*Machine).winFindAtom)
    pmwin.add(745, "WinFlashWindow", (*Machine).winFlashWindow)
    pmwin.add(746, "WinFocusChange", (*Machine).winFocusChange)
    pmwin.add(748, "WinFreeErrorInfo", (*Machine).winFreeErrorInfo)
    pmwin.add(749, "WinGetClipPS", (*Machine).winGetClipPS)
    pmwin.add(750, "WinGetCurrentTime", (*Machine).winGetCurrentTime)
    pmwin.add(751, "WinGetErrorInfo", (*Machine).winGetErrorInfo)
    pmwin.add(752, "WinGetKeyState", (*Machine).winGetKeyState)
    pmwin.add(753, "WinGetLastError", (*Machine).winGetLastError)
    pmwin.add(754, "WinGetMaxPosition", (*Machine).winGetMaxPosition)
    pmwin.add(755, "WinGetMinPosition", (*Machine).winGetMinPosition)
    pmwin.add(756, "WinGetNextWindow", (*Machine).winGetNextWindow)
    pmwin.add(757, "WinGetPS", (*Machine).winGetPS)
    pmwin.add(758, "WinGetPhysKeyState", (*Machine).winGetPhysKeyState)
    pmwin.add(759, "WinGetScreenPS", (*Machine).winGetScreenPS)
    pmwin.add(760, "WinGetSysBitmap", (*Machine).winGetSysBitmap)
    pmwin.add(763, "WinInitialize", (*Machine).winInitialize)
    pmwin.add(765, "WinInvalidateRect", (*Machine).winInvalidateRect)
    pmwin.add(766, "WinInvalidateRegion", (*Machine).winInvalidateRegion)
    pmwin.add(767, "WinInvertRect", (*Machine).winInvertRect)
    pmwin.add(768, "WinIsChild", (*Machine).winIsChild)
    pmwin.add(772, "WinIsWindow", (*Machine).winIsWindow)
    pmwin.add(773, "WinIsWindowEnabled", (*Machine).winIsWindowEnabled)
    pmwin.add(774, "WinIsWindowShowing", (*Machine).winIsWindowShowing)
    pmwin.add(775, "WinIsWindowVisible", (*Machine).winIsWindowVisible)
    pmwin.add(776, "WinLoadAccelTable", (*Machine).winLoadAccelTable)
    pmwin.add(778, "WinLoadMenu", (*Machine).winLoadMenu)
    pmwin.add(779, "WinLoadMessage", (*Machine).winLoadMessage)
    pmwin.add(780, "WinLoadPointer", (*Machine).winLoadPointer)
    pmwin.add(781, "WinLoadString", (*Machine).winLoadString)
    pmwin.add(782, "WinLockVisRegions", (*Machine).winLockVisRegions)
    pmwin.add(784, "WinLockWindowUpdate", (*Machine).winLockWindowUpdate)
    pmwin.add(787, "WinMapDlgPoints", (*Machine).winMapDlgPoints)
    pmwin.add(788, "WinMapWindowPoints", (*Machine).winMapWindowPoints)
    pmwin.add(789, "WinMessageBox", (*Machine).winMessageBox)
    pmwin.add(793, "WinOpenClipbrd", (*Machine).winOpenClipbrd)
    pmwin.add(796, "WinProcessDlg", (*Machine).winProcessDlg, mayOpenModal)
    pmwin.add(797, "WinPtInRect", (*Machine).winPtInRect)
    pmwin.add(798, "WinQueryAccelTable", (*Machine).winQueryAccelTable)
    pmwin.add(799, "WinQueryActiveWindow", (*Machine).winQueryActiveWindow)
    pmwin.add(800, "WinQueryAnchorBlock", (*Machine).winQueryAnchorBlock)
    pmwin.add(802, "WinQueryAtomName", (*Machine).winQueryAtomName)
    pmwin.add(804, "WinQueryCapture", (*Machine).winQueryCapture)
    pmwin.add(805, "WinQueryClassName", (*Machine).winQueryClassName)
    pmwin.add(806, "WinQueryClipbrdData", (*Machine).winQueryClipbrdData)
    pmwin.add(807, "WinQueryClipbrdFmtInfo", (*Machine).winQueryClipbrdFmtInfo)
    pmwin.add(808, "WinQueryClipbrdOwner", (*Machine).winQueryClipbrdOwner)
    pmwin.add(810, "WinQueryCp", (*Machine).winQueryCp)
    pmwin.add(813, "WinQueryDesktopWindow", (*Machine).winQueryDesktopWindow)
    pmwin.add(815, "WinQueryDlgItemText", (*Machine).winQueryDlgItemText)
    pmwin.add(817, "WinQueryFocus", (*Machine).winQueryFocus)
    pmwin.add(818, "WinQueryMsgPos", (*Machine).winQueryMsgPos)
    pmwin.add(820, "WinQueryObjectWindow", (*Machine).winQueryObjectWindow)
    pmwin.add(821, "WinQueryPointer", (*Machine).winQueryPointer)
    pmwin.add(822, "WinQueryPointerInfo", (*Machine).winQueryPointerInfo)
    pmwin.add(823, "WinQueryPointerPos", (*Machine).winQueryPointerPos)
    pmwin.add(824, "WinQueryQueueInfo", (*Machine).winQueryQueueInfo)
    pmwin.add(826, "WinQuerySysColor", (*Machine).winQuerySysColor)
    pmwin.add(828, "WinQuerySysPointer", (*Machine).winQuerySysPointer)
    pmwin.add(829, "WinQuerySysValue", (*Machine).winQuerySysValue)
    pmwin.add(830, "WinQuerySystemAtomTable", (*Machine).winQuerySystemAtomTable)
    pmwin.add(831, "WinQueryUpdateRect", (*Machine).winQueryUpdateRect)
    pmwin.add(832, "WinQueryUpdateRegion", (*Machine).winQueryUpdateRegion)
    pmwin.add(834, "WinQueryWindow", (*Machine).winQueryWindow)
    pmwin.add(837, "WinQueryWindowPos", (*Machine).winQueryWindowPos)
    pmwin.add(838, "WinQueryWindowProcess", (*Machine).winQueryWindowProcess)
    pmwin.add(839, "WinQueryWindowPtr", (*Machine).winQueryWindowPtr)
    pmwin.add(840, "WinQueryWindowRect", (*Machine).winQueryWindowRect)
    pmwin.add(841, "WinQueryWindowText", (*Machine).winQueryWindowText)
    pmwin.add(842, "WinQueryWindowTextLength", (*Machine).winQueryWindowTextLength)
    pmwin.add(843, "WinQueryWindowULong", (*Machine).winQueryWindowULong)
    pmwin.add(844, "WinQueryWindowUShort", (*Machine).winQueryWindowUShort)
    pmwin.add(848, "WinReleasePS", (*Machine).winReleasePS)
    pmwin.add(849, "WinScrollWindow", (*Machine).winScrollWindow)
    pmwin.add(850, "WinSetAccelTable", (*Machine).winSetAccelTable)
    pmwin.add(851, "WinSetActiveWindow", (*Machine).winSetActiveWindow)
    pmwin.add(852, "WinSetCapture", (*Machine).winSetCapture)
    pmwin.add(854, "WinSetClipbrdData", (*Machine).winSetClipbrdData)
    pmwin.add(855, "WinSetClipbrdOwner", (*Machine).winSetClipbrdOwner)
    pmwin.add(859, "WinSetDlgItemText", (*Machine).winSetDlgItemText)
    pmwin.add(860, "WinSetFocus", (*Machine).winSetFocus)
    pmwin.add(863, "WinSetMultWindowPos", (*Machine).winSetMultWindowPos)
    pmwin.add(864, "WinSetOwner", (*Machine).winSetOwner)
    pmwin.add(865, "WinSetParent", (*Machine).winSetParent)
    pmwin.add(866, "WinSetPointer", (*Machine).winSetPointer)
    pmwin.add(867, "WinSetPointerPos", (*Machine).winSetPointerPos)
    pmwin.add(869, "WinSetRectEmpty", (*Machine).winSetRectEmpty)
    pmwin.add(871, "WinSetSysColors", (*Machine).winSetSysColors)
    pmwin.add(873, "WinSetSysValue", (*Machine).winSetSysValue)
    pmwin.add(874, "WinSetWindowBits", (*Machine).winSetWindowBits)
    pmwin.add(875, "WinSetWindowPos", (*Machine).winSetWindowPos)
    pmwin.add(877, "WinSetWindowText", (*Machine).winSetWindowText)
    pmwin.add(878, "WinSetWindowULong", (*Machine).winSetWindowULong)
    pmwin.add(879, "WinSetWindowUShort", (*Machine).winSetWindowUShort)
    pmwin.add(880, "WinShowCursor", (*Machine).winShowCursor)
    pmwin.add(881, "WinShowPointer", (*Machine).winShowPointer)
    pmwin.add(883, "WinShowWindow", (*Machine).winShowWindow)
    pmwin.add(884, "WinStartTimer", (*Machine).winStartTimer)
    pmwin.add(885, "WinStopTimer", (*Machine).winStopTimer)
    pmwin.add(888, "WinTerminate", (*Machine).winTerminate)
    pmwin.add(890, "WinTrackRect", (*Machine).winTrackRect, mayOpenModal)
    pmwin.add(892, "WinUpdateWindow", (*Machine).winUpdateWindow)
    pmwin.add(895, "WinValidateRect", (*Machine).winValidateRect)
    pmwin.add(899, "WinWindowFromID", (*Machine).winWindowFromID)
    pmwin.add(900, "WinWindowFromPoint", (*Machine).winWindowFromPoint)
    pmwin.add(901, "WinBroadcastMsg", (*Machine).winBroadcastMsg)
    pmwin.add(902, "WinPostQueueMsg", (*Machine).winPostQueueMsg)
    pmwin.add(903, "WinSendDlgItemMsg", (*Machine).winSendDlgItemMsg, itemMessageCall)
    pmwin.add(908, "WinCreateStdWindow", (*Machine).winCreateStdWindow)
    pmwin.add(909, "WinCreateWindow", (*Machine).winCreateWindow)
    pmwin.add(910, "WinDefDlgProc", (*Machine).winDefDlgProc)
    pmwin.add(911, "WinDefWindowProc", (*Machine).winDefWindowProc, defaultWindowProc)
    pmwin.add(912, "WinDispatchMsg", (*Machine).winDispatchMsg)
    pmwin.add(913, "WinDrawText", (*Machine).winDrawText)
    pmwin.add(915, "WinGetMsg", (*Machine).winGetMsg)
    pmwin.add(918, "WinPeekMsg", (*Machine).winPeekMsg)
    pmwin.add(919, "WinPostMsg", (*Machine).winPostMsg, messageCall)
    pmwin.add(920, "WinSendMsg", (*Machine).winSendMsg, messageCall)
    pmwin.add(923, "WinDlgBox", (*Machine).winDlgBox, mayOpenModal)
    pmwin.add(924, "WinLoadDlg", (*Machine).winLoadDlg)
    pmwin.add(925, "WinQueryClassInfo", (*Machine).winQueryClassInfo)
    pmwin.add(926, "WinRegisterClass", (*Machine).winRegisterClass)
    pmwin.add(927, "WinReleaseHook", (*Machine).winReleaseHook)
    pmwin.add(928, "WinSetHook", (*Machine).winSetHook)
    pmwin.add(929, "WinSubclassWindow", (*Machine).winSubclassWindow)
    pmwin.add(937, "WinPopupMenu", (*Machine).winPopupMenu)
    pmwin.add(938, "WinSetPresParam", (*Machine).winSetPresParam)
    pmwin.add(939, "WinQueryPresParam", (*Machine).winQueryPresParam)
    pmwin.add(940, "WinRemovePresParam", (*Machine).winRemovePresParam)
    pmwin.add(941, "WinRealizePalette", (*Machine).winRealizePalette)
    pmwin.add(942, "WinCreatePointerIndirect", (*Machine).winCreatePointerIndirect)
    pmwin.add(971, "WinSetPointerOwner", (*Machine).winSetPointerOwner)
    pmwin.add(978, "WinWaitEventSem", (*Machine).winWaitEventSem)
    pmwin.add(979, "WinRequestMutExSem", (*Machine).winRequestMutExSem)
    pmwin.add(1001, "WinSetVisibleRegionNotify", (*Machine).winSetVisibleRegionNotify)

    pmctls := c.module("PMCTLS")

    pmctls.add(2, "WinFontDlg", (*Machine).winFontDlg, mayOpenModal)
    pmctls.add(4, "WinFileDlg", (*Machine).winFileDlg, mayOpenModal)
    pmctls.add(5, "WinDefFileDlgProc", (*Machine).winDefFileDlgProc)
}

// registerGraphics maps GPI, device contexts, the spooler and direct video to their guest ordinals.
func (c exportCatalog) registerGraphics() {
    pmgpi := c.module("PMGPI")

    pmgpi.add(351, "GpiAssociate", (*Machine).gpiAssociate)
    pmgpi.add(354, "GpiBeginPath", (*Machine).gpiBeginPath)
    pmgpi.add(355, "GpiBitBlt", (*Machine).gpiBitBlt)
    pmgpi.add(356, "GpiBox", (*Machine).gpiBox)
    pmgpi.add(358, "GpiCharString", (*Machine).gpiCharString)
    pmgpi.add(359, "GpiCharStringAt", (*Machine).gpiCharStringAt)
    pmgpi.add(362, "GpiCombineRegion", (*Machine).gpiCombineRegion)
    pmgpi.add(364, "GpiConvert", (*Machine).gpiConvert)
    pmgpi.add(365, "GpiCopyMetaFile", (*Machine).gpiCopyMetaFile)
    pmgpi.add(368, "GpiCreateLogFont", (*Machine).gpiCreateLogFont)
    pmgpi.add(369, "GpiCreatePS", (*Machine).gpiCreatePS)
    pmgpi.add(370, "GpiCreateRegion", (*Machine).gpiCreateRegion)
    pmgpi.add(371, "GpiDeleteBitmap", (*Machine).gpiDeleteBitmap)
    pmgpi.add(375, "GpiDeleteMetaFile", (*Machine).gpiDeleteMetaFile)
    pmgpi.add(378, "GpiDeleteSetId", (*Machine).gpiDeleteSetId)
    pmgpi.add(379, "GpiDestroyPS", (*Machine).gpiDestroyPS)
    pmgpi.add(387, "GpiEndPath", (*Machine).gpiEndPath)
    pmgpi.add(392, "GpiFillPath", (*Machine).gpiFillPath)
    pmgpi.add(393, "GpiFullArc", (*Machine).gpiFullArc)
    pmgpi.add(398, "GpiLine", (*Machine).gpiLine)
    pmgpi.add(399, "GpiLoadBitmap", (*Machine).gpiLoadBitmap)
    pmgpi.add(401, "GpiLoadMetaFile", (*Machine).gpiLoadMetaFile)
    pmgpi.add(404, "GpiMove", (*Machine).gpiMove)
    pmgpi.add(407, "GpiOffsetRegion", (*Machine).gpiOffsetRegion)
    pmgpi.add(409, "GpiPaintRegion", (*Machine).gpiPaintRegion)
    pmgpi.add(412, "GpiPointArc", (*Machine).gpiPointArc)
    pmgpi.add(415, "GpiPolyLine", (*Machine).gpiPolyLine)
    pmgpi.add(423, "GpiQueryAttrMode", (*Machine).gpiQueryAttrMode)
    pmgpi.add(424, "GpiQueryBackColor", (*Machine).gpiQueryBackColor)
    pmgpi.add(425, "GpiQueryBackMix", (*Machine).gpiQueryBackMix)
    pmgpi.add(428, "GpiQueryBoundaryData", (*Machine).gpiQueryBoundaryData)
    pmgpi.add(430, "GpiQueryCharBox", (*Machine).gpiQueryCharBox)
    pmgpi.add(433, "GpiQueryCharSet", (*Machine).gpiQueryCharSet)
    pmgpi.add(435, "GpiQueryClipBox", (*Machine).gpiQueryClipBox)
    pmgpi.add(436, "GpiQueryClipRegion", (*Machine).gpiQueryClipRegion)
    pmgpi.add(437, "GpiQueryColor", (*Machine).gpiQueryColor)
    pmgpi.add(438, "GpiQueryColorData", (*Machine).gpiQueryColorData)
    pmgpi.add(439, "GpiQueryColorIndex", (*Machine).gpiQueryColorIndex)
    pmgpi.add(441, "GpiQueryCurrentPosition", (*Machine).gpiQueryCurrentPosition)
    pmgpi.add(444, "GpiQueryDevice", (*Machine).gpiQueryDevice)
    pmgpi.add(445, "GpiQueryDeviceBitmapFormats", (*Machine).gpiQueryDeviceBitmapFormats)
    pmgpi.add(446, "GpiQueryDrawControl", (*Machine).gpiQueryDrawControl)
    pmgpi.add(457, "GpiQueryLineEnd", (*Machine).gpiQueryLineEnd)
    pmgpi.add(458, "GpiQueryLineJoin", (*Machine).gpiQueryLineJoin)
    pmgpi.add(459, "GpiQueryLineType", (*Machine).gpiQueryLineType)
    pmgpi.add(461, "GpiQueryLineWidthGeom", (*Machine).gpiQueryLineWidthGeom)
    pmgpi.add(467, "GpiQueryMix", (*Machine).gpiQueryMix)
    pmgpi.add(468, "GpiQueryModelTransformMatrix", (*Machine).gpiQueryModelTransformMatrix)
    pmgpi.add(470, "GpiQueryNumberSetIds", (*Machine).gpiQueryNumberSetIds)
    pmgpi.add(471, "GpiQueryPS", (*Machine).gpiQueryPS)
    pmgpi.add(472, "GpiQueryPageViewport", (*Machine).gpiQueryPageViewport)
    pmgpi.add(473, "GpiQueryPattern", (*Machine).gpiQueryPattern)
    pmgpi.add(474, "GpiQueryPatternRefPoint", (*Machine).gpiQueryPatternRefPoint)
    pmgpi.add(476, "GpiQueryPel", (*Machine).gpiQueryPel)
    pmgpi.add(477, "GpiQueryPickAperturePosition", (*Machine).gpiQueryPickAperturePosition)
    pmgpi.add(478, "GpiQueryPickApertureSize", (*Machine).gpiQueryPickApertureSize)
    pmgpi.add(479, "GpiQueryRGBColor", (*Machine).gpiQueryRGBColor)
    pmgpi.add(480, "GpiQueryRealColors", (*Machine).gpiQueryRealColors)
    pmgpi.add(486, "GpiQuerySetIds", (*Machine).gpiQuerySetIds)
    pmgpi.add(492, "GpiQueryWidthTable", (*Machine).gpiQueryWidthTable)
    pmgpi.add(497, "GpiResetBoundaryData", (*Machine).gpiResetBoundaryData)
    pmgpi.add(499, "GpiRestorePS", (*Machine).gpiRestorePS)
    pmgpi.add(500, "GpiSaveMetaFile", (*Machine).gpiSaveMetaFile)
    pmgpi.add(501, "GpiSavePS", (*Machine).gpiSavePS)
    pmgpi.add(505, "GpiSetBackMix", (*Machine).gpiSetBackMix)
    pmgpi.add(508, "GpiSetBitmapId", (*Machine).gpiSetBitmapId)
    pmgpi.add(511, "GpiSetCharDirection", (*Machine).gpiSetCharDirection)
    pmgpi.add(512, "GpiSetCharMode", (*Machine).gpiSetCharMode)
    pmgpi.add(514, "GpiSetCharShear", (*Machine).gpiSetCharShear)
    pmgpi.add(519, "GpiSetCurrentPosition", (*Machine).gpiSetCurrentPosition)
    pmgpi.add(521, "GpiSetDrawControl", (*Machine).gpiSetDrawControl)
    pmgpi.add(528, "GpiSetLineEnd", (*Machine).gpiSetLineEnd)
    pmgpi.add(529, "GpiSetLineJoin", (*Machine).gpiSetLineJoin)
    pmgpi.add(532, "GpiSetLineWidthGeom", (*Machine).gpiSetLineWidthGeom)
    pmgpi.add(537, "GpiSetMix", (*Machine).gpiSetMix)
    pmgpi.add(538, "GpiSetModelTransformMatrix", (*Machine).gpiSetModelTransformMatrix)
    pmgpi.add(539, "GpiSetPS", (*Machine).gpiSetPS)
    pmgpi.add(540, "GpiSetPageViewport", (*Machine).gpiSetPageViewport)
    pmgpi.add(542, "GpiSetPatternRefPoint", (*Machine).gpiSetPatternRefPoint)
    pmgpi.add(543, "GpiSetPatternSet", (*Machine).gpiSetPatternSet)
    pmgpi.add(545, "GpiSetPickAperturePosition", (*Machine).gpiSetPickAperturePosition)
    pmgpi.add(546, "GpiSetRegion", (*Machine).gpiSetRegion)
    pmgpi.add(554, "GpiStrokePath", (*Machine).gpiStrokePath)
    pmgpi.add(559, "GpiPathToRegion", (*Machine).gpiPathToRegion)
    pmgpi.add(564, "GpiTranslate", (*Machine).gpiTranslate)
    pmgpi.add(565, "GpiScale", (*Machine).gpiScale)
    pmgpi.add(566, "GpiRotate", (*Machine).gpiRotate)
    pmgpi.add(577, "GpiDeletePalette", (*Machine).gpiDeletePalette)
    pmgpi.add(578, "GpiSelectPalette", (*Machine).gpiSelectPalette)
    pmgpi.add(579, "GpiQueryPalette", (*Machine).gpiQueryPalette)
    pmgpi.add(583, "GpiQueryAttrs", (*Machine).gpiQueryAttrs)
    pmgpi.add(584, "GpiQueryCharStringPos", (*Machine).gpiQueryCharStringPos)
    pmgpi.add(586, "GpiQueryFonts", (*Machine).gpiQueryFonts)
    pmgpi.add(587, "GpiQueryRegionRects", (*Machine).gpiQueryRegionRects)
    pmgpi.add(453, "GpiQueryFontMetrics", (*Machine).gpiQueryFontMetrics)
    pmgpi.add(489, "GpiQueryTextBox", (*Machine).gpiQueryTextBox)
    pmgpi.add(502, "GpiSetArcParams", (*Machine).gpiSetArcParams)
    pmgpi.add(503, "GpiSetAttrMode", (*Machine).gpiSetAttrMode)
    pmgpi.add(504, "GpiSetBackColor", (*Machine).gpiSetBackColor)
    pmgpi.add(506, "GpiSetBitmap", (*Machine).gpiSetBitmap)
    pmgpi.add(509, "GpiSetCharAngle", (*Machine).gpiSetCharAngle)
    pmgpi.add(510, "GpiSetCharBox", (*Machine).gpiSetCharBox)
    pmgpi.add(513, "GpiSetCharSet", (*Machine).gpiSetCharSet)
    pmgpi.add(516, "GpiSetClipRegion", (*Machine).gpiSetClipRegion)
    pmgpi.add(517, "GpiSetColor", (*Machine).gpiSetColor)
    pmgpi.add(530, "GpiSetLineType", (*Machine).gpiSetLineType)
    pmgpi.add(541, "GpiSetPattern", (*Machine).gpiSetPattern)
    pmgpi.add(557, "GpiWCBitBlt", (*Machine).gpiWCBitBlt)
    pmgpi.add(570, "GpiSetDefArcParams", (*Machine).gpiSetDefArcParams)
    pmgpi.add(573, "GpiQueryBitmapParameters", (*Machine).gpiQueryBitmapParameters)
    pmgpi.add(581, "GpiCharStringPosAt", (*Machine).gpiCharStringPosAt)
    pmgpi.add(588, "GpiSetAttrs", (*Machine).gpiSetAttrs)
    pmgpi.add(589, "GpiSetPickApertureSize", (*Machine).gpiSetPickApertureSize)
    pmgpi.add(592, "GpiCreateLogColorTable", (*Machine).gpiCreateLogColorTable)
    pmgpi.add(593, "GpiQueryLogColorTable", (*Machine).gpiQueryLogColorTable)
    pmgpi.add(594, "GpiCreatePalette", (*Machine).gpiCreatePalette)
    pmgpi.add(595, "GpiAnimatePalette", (*Machine).gpiAnimatePalette)
    pmgpi.add(596, "GpiSetPaletteEntries", (*Machine).gpiSetPaletteEntries)
    pmgpi.add(598, "GpiCreateBitmap", (*Machine).gpiCreateBitmap)
    pmgpi.add(599, "GpiQueryBitmapBits", (*Machine).gpiQueryBitmapBits)
    pmgpi.add(601, "GpiQueryBitmapInfoHeader", (*Machine).gpiQueryBitmapInfoHeader)
    pmgpi.add(604, "DevCloseDC", (*Machine).devCloseDC)
    pmgpi.add(605, "DevEscape", (*Machine).devEscape)
    pmgpi.add(606, "DevQueryCaps", (*Machine).devQueryCaps)
    pmgpi.add(608, "DevQueryHardcopyCaps", (*Machine).devQueryHardcopyCaps)
    pmgpi.add(609, "DevPostDeviceModes", (*Machine).devPostDeviceModes)
    pmgpi.add(610, "DevOpenDC", (*Machine).devOpenDC)
    pmgpi.add(611, "GpiDestroyRegion", (*Machine).gpiDestroyRegion)
    pmgpi.add(612, "GpiPartialArc", (*Machine).gpiPartialArc)
    pmgpi.add(648, "GpiQueryTextAlignment", (*Machine).gpiQueryTextAlignment)
    pmgpi.add(649, "GpiSetTextAlignment", (*Machine).gpiSetTextAlignment)

    pmspl := c.module("PMSPL")

    pmspl.add(399, "SplEnumQueue", (*Machine).splEnumQueue)

    dive := c.module("DIVE")

    dive.add(1, "DiveQueryCaps", (*Machine).diveQueryCaps)
    dive.add(2, "DiveOpen", (*Machine).diveOpen)
    dive.add(3, "DiveClose", (*Machine).diveClose)
    dive.add(6, "DiveAcquireFrameBuffer", (*Machine).diveAcquireFrameBuffer)
    dive.add(7, "DiveSwitchBank", (*Machine).diveSwitchBank)
    dive.add(8, "DiveDeacquireFrameBuffer", (*Machine).diveDeacquireFrameBuffer)
}

// registerServices maps shell, help, drag and drop, multimedia and REXX services to their guest ordinals.
func (c exportCatalog) registerServices() {
    pmshapi := c.module("PMSHAPI")

    pmshapi.add(101, "PrfQueryProfileSize", (*Machine).prfQueryProfileSize)
    pmshapi.add(102, "PrfOpenProfile", (*Machine).prfOpenProfile)
    pmshapi.add(103, "PrfCloseProfile", (*Machine).prfCloseProfile)
    pmshapi.add(114, "PrfQueryProfileInt", (*Machine).prfQueryProfileInt)
    pmshapi.add(115, "PrfQueryProfileString", (*Machine).prfQueryProfileString)
    pmshapi.add(116, "PrfWriteProfileString", (*Machine).prfWriteProfileString)
    pmshapi.add(117, "PrfQueryProfileData", (*Machine).prfQueryProfileData)
    pmshapi.add(118, "PrfWriteProfileData", (*Machine).prfWriteProfileData)
    pmshapi.add(119, "WinStartApp", (*Machine).winStartApp)
    pmshapi.add(121, "WinCreateSwitchEntry", (*Machine).winCreateSwitchEntry)
    pmshapi.add(123, "WinChangeSwitchEntry", (*Machine).winChangeSwitchEntry)
    pmshapi.add(124, "WinQuerySwitchEntry", (*Machine).winQuerySwitchEntry)
    pmshapi.add(125, "WinQuerySwitchHandle", (*Machine).winQuerySwitchHandle)
    pmshapi.add(126, "WinQuerySwitchList", (*Machine).winQuerySwitchList)
    pmshapi.add(127, "WinQueryTaskSizePos", (*Machine).winQueryTaskSizePos)
    pmshapi.add(129, "WinRemoveSwitchEntry", (*Machine).winRemoveSwitchEntry)
    pmshapi.add(131, "WinSwitchToProgram", (*Machine).winSwitchToProgram)

    pmwp := c.module("PMWP")

    pmwp.add(149, "WinShutdownSystem", (*Machine).winShutdownSystem)
    pmwp.add(209, "WinLoadFileIcon", (*Machine).winLoadFileIcon)
    pmwp.add(216, "WinFreeFileIcon", (*Machine).winFreeFileIcon)
    pmwp.add(250, "WinSetObjectData", (*Machine).winSetObjectData)
    pmwp.add(251, "WinDestroyObject", (*Machine).winDestroyObject)
    pmwp.add(252, "WinQueryObject", (*Machine).winQueryObject)
    pmwp.add(286, "WinOpenObject", (*Machine).winOpenObject)
    pmwp.add(287, "WinMoveObject", (*Machine).winMoveObject)
    pmwp.add(288, "WinCopyObject", (*Machine).winCopyObject)

    helpmgr := c.module("HELPMGR")

    helpmgr.add(51, "WinCreateHelpInstance", (*Machine).winCreateHelpInstance)
    helpmgr.add(52, "WinDestroyHelpInstance", (*Machine).winDestroyHelpInstance)
    helpmgr.add(53, "WinQueryHelpInstance", (*Machine).winQueryHelpInstance)
    helpmgr.add(54, "WinAssociateHelpInstance", (*Machine).winAssociateHelpInstance)

    pmdrag := c.module("PMDRAG")

    pmdrag.add(32, "DrgAccessDraginfo", (*Machine).drgAccessDraginfo)
    pmdrag.add(33, "DrgAddStrHandle", (*Machine).drgAddStrHandle)
    pmdrag.add(34, "DrgAllocDraginfo", (*Machine).drgAllocDraginfo)
    pmdrag.add(35, "DrgAllocDragtransfer", (*Machine).drgAllocDragtransfer)
    pmdrag.add(36, "DrgDeleteDraginfoStrHandles", (*Machine).drgDeleteDraginfoStrHandles)
    pmdrag.add(37, "DrgDeleteStrHandle", (*Machine).drgDeleteStrHandle)
    pmdrag.add(38, "DrgDrag", (*Machine).drgDrag)
    pmdrag.add(39, "DrgFreeDraginfo", (*Machine).drgFreeDraginfo)
    pmdrag.add(40, "DrgFreeDragtransfer", (*Machine).drgFreeDragtransfer)
    pmdrag.add(41, "DrgGetPS", (*Machine).drgGetPS)
    pmdrag.add(42, "DrgPostTransferMsg", (*Machine).drgPostTransferMsg)
    pmdrag.add(44, "DrgQueryDragitem", (*Machine).drgQueryDragitem)
    pmdrag.add(45, "DrgQueryDragitemCount", (*Machine).drgQueryDragitemCount)
    pmdrag.add(46, "DrgQueryDragitemPtr", (*Machine).drgQueryDragitemPtr)
    pmdrag.add(49, "DrgQueryStrName", (*Machine).drgQueryStrName)
    pmdrag.add(50, "DrgQueryStrNameLen", (*Machine).drgQueryStrNameLen)
    pmdrag.add(53, "DrgReleasePS", (*Machine).drgReleasePS)
    pmdrag.add(54, "DrgSendTransferMsg", (*Machine).drgSendTransferMsg)
    pmdrag.add(57, "DrgSetDragitem", (*Machine).drgSetDragitem)
    pmdrag.add(59, "DrgVerifyRMF", (*Machine).drgVerifyRMF)
    pmdrag.add(61, "DrgVerifyType", (*Machine).drgVerifyType)
    pmdrag.add(73, "DrgQueryDragStatus", (*Machine).drgQueryDragStatus)

    mdm := c.module("MDM")

    mdm.add(1, "mciSendCommand", (*Machine).mciSendCommand)

    rexxapi := c.module("REXXAPI")

    rexxapi.add(17, "RexxRegisterFunctionDll", (*Machine).rexxRegisterFunctionDll)
    rexxapi.add(19, "RexxDeregisterFunction", (*Machine).rexxDeregisterFunction)
}

// registerUnicode maps locale and character conversion services to their guest ordinals.
func (c exportCatalog) registerUnicode() {
    libuni := c.module("LIBUNI")

    libuni.add(1, "UniQueryXdigit", (*Machine).uniQueryXdigit)
    libuni.add(2, "UniQuerySpace", (*Machine).uniQuerySpace)
    libuni.add(3, "UniQueryPrint", (*Machine).uniQueryPrint)
    libuni.add(4, "UniQueryGraph", (*Machine).uniQueryGraph)
    libuni.add(5, "UniQueryCntrl", (*Machine).uniQueryCntrl)
    libuni.add(6, "UniQueryAlpha", (*Machine).uniQueryAlpha)
    libuni.add(9, "UniQueryUpper", (*Machine).uniQueryUpper)
    libuni.add(10, "UniQueryPunct", (*Machine).uniQueryPunct)
    libuni.add(11, "UniQueryLower", (*Machine).uniQueryLower)
    libuni.add(12, "UniQueryDigit", (*Machine).uniQueryDigit)
    libuni.add(14, "UniQueryAlnum", (*Machine).uniQueryAlnum)
    libuni.add(20, "UniCreateLocaleObject", (*Machine).uniCreateLocaleObject)
    libuni.add(21, "UniFreeLocaleObject", (*Machine).uniFreeLocaleObject)
    libuni.add(22, "UniFreeMem", (*Machine).uniFreeMem)
    libuni.add(28, "UniFreeLocaleInfo", (*Machine).uniFreeLocaleInfo)
    libuni.add(29, "UniQueryLocaleInfo", (*Machine).uniQueryLocaleInfo)
    libuni.add(30, "UniQueryLocaleItem", (*Machine).uniQueryLocaleItem)
    libuni.add(35, "UniStrcoll", (*Machine).uniStrcoll)
    libuni.add(40, "UniStrlen", (*Machine).uniStrlen)
    libuni.add(42, "UniStrncmp", (*Machine).uniStrncmp)
    libuni.add(53, "UniStrxfrm", (*Machine).uniStrxfrm)
    libuni.add(57, "UniTransLower", (*Machine).uniTransLower)
    libuni.add(58, "UniTransUpper", (*Machine).uniTransUpper)
    libuni.add(59, "UniTolower", (*Machine).uniTolower)
    libuni.add(60, "UniToupper", (*Machine).uniToupper)
    libuni.add(67, "UniMapCtryToLocale", (*Machine).uniMapCtryToLocale)
    libuni.add(76, "UniQueryCharType", (*Machine).uniQueryCharType)

    uconv := c.module("UCONV")

    uconv.add(1, "UniCreateUconvObject", (*Machine).uniCreateUconvObject)
    uconv.add(2, "UniUconvToUcs", (*Machine).uniUconvToUcs)
    uconv.add(3, "UniUconvFromUcs", (*Machine).uniUconvFromUcs)
    uconv.add(4, "UniFreeUconvObject", (*Machine).uniFreeUconvObject)
    uconv.add(7, "UniQueryUconvObject", (*Machine).uniQueryUconvObject)
    uconv.add(10, "UniMapCpToUcsCp", (*Machine).uniMapCpToUcsCp)
}

// ordinals maps 32-bit OS/2 imports to dispatch cases. Individual flags,
// messages or device capabilities can still have limits.
var ordinals = map[string]string{
    "DIVE.1":       "DiveQueryCaps",
    "DIVE.2":       "DiveOpen",
    "DIVE.3":       "DiveClose",
    "DIVE.6":       "DiveAcquireFrameBuffer",
    "DIVE.7":       "DiveSwitchBank",
    "DIVE.8":       "DiveDeacquireFrameBuffer",
    "DOSCALL1.976": "DosPerfSysCall",
    "DOSCALLS.110": "DosForceDelete",
    "DOSCALLS.111": "DosKillThread",
    "DOSCALLS.209": "DosSetMaxFH",
    "DOSCALLS.212": "DosError",
    "DOSCALLS.218": "DosSetFileInfo",
    "DOSCALLS.219": "DosSetPathInfo",
    "DOSCALLS.220": "DosSetDefaultDisk",
    "DOSCALLS.223": "DosQueryPathInfo",
    "DOSCALLS.224": "DosQueryHType",
    "DOSCALLS.226": "DosDeleteDir",
    "DOSCALLS.227": "DosScanEnv",
    "DOSCALLS.228": "DosSearchPath",
    "DOSCALLS.229": "DosSleep",
    "DOSCALLS.230": "DosGetDateTime",
    "DOSCALLS.231": "DosDevConfig",
    "DOSCALLS.232": "DosEnterCritSec",
    "DOSCALLS.233": "DosExitCritSec",
    "DOSCALLS.234": "DosExit",
    "DOSCALLS.235": "DosKillProcess",
    "DOSCALLS.236": "DosSetPriority",
    "DOSCALLS.237": "DosResumeThread",
    "DOSCALLS.238": "DosSuspendThread",
    "DOSCALLS.239": "DosCreatePipe",
    "DOSCALLS.241": "DosConnectNPipe",
    "DOSCALLS.242": "DosDisconnectNPipe",
    "DOSCALLS.243": "DosCreateNPipe",
    "DOSCALLS.244": "DosPeekNPipe",
    "DOSCALLS.245": "DosQueryNPHState",
    "DOSCALLS.253": "DosWaitNPipe",
    "DOSCALLS.254": "DosResetBuffer",
    "DOSCALLS.255": "DosSetCurrentDir",
    "DOSCALLS.256": "DosSetFilePtr",
    "DOSCALLS.257": "DosClose",
    "DOSCALLS.258": "DosCopy",
    "DOSCALLS.259": "DosDelete",
    "DOSCALLS.260": "DosDupHandle",
    "DOSCALLS.263": "DosFindClose",
    "DOSCALLS.264": "DosFindFirst",
    "DOSCALLS.265": "DosFindNext",
    "DOSCALLS.270": "DosCreateDir",
    "DOSCALLS.271": "DosMove",
    "DOSCALLS.272": "DosSetFileSize",
    "DOSCALLS.273": "DosOpen",
    "DOSCALLS.274": "DosQueryCurrentDir",
    "DOSCALLS.275": "DosQueryCurrentDisk",
    "DOSCALLS.276": "DosQueryFHState",
    "DOSCALLS.277": "DosQueryFSAttach",
    "DOSCALLS.278": "DosQueryFSInfo",
    "DOSCALLS.279": "DosQueryFileInfo",
    "DOSCALLS.280": "DosWaitChild",
    "DOSCALLS.281": "DosRead",
    "DOSCALLS.282": "DosWrite",
    "DOSCALLS.283": "DosExecPgm",
    "DOSCALLS.284": "DosDevIOCtl",
    "DOSCALLS.286": "DosBeep",
    "DOSCALLS.287": "DosPhysicalDisk",
    "DOSCALLS.290": "DosStopTimer",
    "DOSCALLS.291": "DosQueryCP",
    "DOSCALLS.296": "DosExitList",
    "DOSCALLS.299": "DosAllocMem",
    "DOSCALLS.300": "DosAllocSharedMem",
    "DOSCALLS.301": "DosGetNamedSharedMem",
    "DOSCALLS.302": "DosGetSharedMem",
    "DOSCALLS.303": "DosGiveSharedMem",
    "DOSCALLS.304": "DosFreeMem",
    "DOSCALLS.305": "DosSetMem",
    "DOSCALLS.306": "DosQueryMem",
    "DOSCALLS.311": "DosCreateThread",
    "DOSCALLS.312": "DosGetInfoBlocks",
    "DOSCALLS.317": "DosDebug",
    "DOSCALLS.318": "DosLoadModule",
    "DOSCALLS.320": "DosQueryModuleName",
    "DOSCALLS.321": "DosQueryProcAddr",
    "DOSCALLS.322": "DosFreeModule",
    "DOSCALLS.323": "DosQueryAppType",
    "DOSCALLS.324": "DosCreateEventSem",
    "DOSCALLS.325": "DosOpenEventSem",
    "DOSCALLS.326": "DosCloseEventSem",
    "DOSCALLS.327": "DosResetEventSem",
    "DOSCALLS.328": "DosPostEventSem",
    "DOSCALLS.329": "DosWaitEventSem",
    "DOSCALLS.330": "DosQueryEventSem",
    "DOSCALLS.331": "DosCreateMutExSem",
    "DOSCALLS.332": "DosOpenMutExSem",
    "DOSCALLS.333": "DosCloseMutExSem",
    "DOSCALLS.334": "DosRequestMutExSem",
    "DOSCALLS.335": "DosReleaseMutExSem",
    "DOSCALLS.348": "DosQuerySysInfo",
    "DOSCALLS.349": "DosWaitThread",
    "DOSCALLS.350": "DosAsyncTimer",
    "DOSCALLS.351": "DosStartTimer",
    "DOSCALLS.352": "DosGetResource",
    "DOSCALLS.353": "DosFreeResource",
    "DOSCALLS.354": "DosSetExceptionHandler",
    "DOSCALLS.355": "DosUnsetExceptionHandler",
    "DOSCALLS.356": "DosRaiseException",
    "DOSCALLS.357": "DosUnwindException",
    "DOSCALLS.362": "DosTmrQueryFreq",
    "DOSCALLS.363": "DosTmrQueryTime",
    "DOSCALLS.372": "DosEnumAttribute",
    "DOSCALLS.378": "DosSetSignalExceptionFocus",
    "DOSCALLS.380": "DosEnterMustComplete",
    "DOSCALLS.381": "DosExitMustComplete",
    "DOSCALLS.382": "DosSetRelMaxFH",
    "DOSCALLS.418": "DosAcknowledgeSignalException",
    "DOSCALLS.425": "DosFlatToSel",
    "DOSCALLS.426": "DosSelToFlat",
    "DOSCALLS.454": "DosAllocThreadLocalMemory",
    "DOSCALLS.455": "DosFreeThreadLocalMemory",
    "DOSCALLS.460": "DosVerifyPidTid",
    "DOSCALLS.572": "DosQueryResourceSize",
    "DOSCALLS.586": "DosQueryProcType",
    "DOSCALLS.873": "DosSetExtLIBPATH",
    "DOSCALLS.874": "DosQueryExtLIBPATH",
    "DOSCALLS.976": "DosPerfSysCall",
    "DOSCALLS.981": "DosOpenL",
    "DOSCALLS.986": "DosSetFileLocksL",
    "DOSCALLS.988": "DosSetFilePtrL",
    "DOSCALLS.989": "DosSetFileSizeL",
    "HELPMGR.51":   "WinCreateHelpInstance",
    "HELPMGR.52":   "WinDestroyHelpInstance",
    "HELPMGR.53":   "WinQueryHelpInstance",
    "HELPMGR.54":   "WinAssociateHelpInstance",
    "LIBUNI.1":     "UniQueryXdigit",
    "LIBUNI.2":     "UniQuerySpace",
    "LIBUNI.3":     "UniQueryPrint",
    "LIBUNI.4":     "UniQueryGraph",
    "LIBUNI.5":     "UniQueryCntrl",
    "LIBUNI.6":     "UniQueryAlpha",
    "LIBUNI.9":     "UniQueryUpper",
    "LIBUNI.10":    "UniQueryPunct",
    "LIBUNI.11":    "UniQueryLower",
    "LIBUNI.12":    "UniQueryDigit",
    "LIBUNI.14":    "UniQueryAlnum",
    "LIBUNI.20":    "UniCreateLocaleObject",
    "LIBUNI.21":    "UniFreeLocaleObject",
    "LIBUNI.22":    "UniFreeMem",
    "LIBUNI.28":    "UniFreeLocaleInfo",
    "LIBUNI.29":    "UniQueryLocaleInfo",
    "LIBUNI.30":    "UniQueryLocaleItem",
    "LIBUNI.35":    "UniStrcoll",
    "LIBUNI.40":    "UniStrlen",
    "LIBUNI.42":    "UniStrncmp",
    "LIBUNI.53":    "UniStrxfrm",
    "LIBUNI.57":    "UniTransLower",
    "LIBUNI.58":    "UniTransUpper",
    "LIBUNI.59":    "UniTolower",
    "LIBUNI.60":    "UniToupper",
    "LIBUNI.67":    "UniMapCtryToLocale",
    "LIBUNI.76":    "UniQueryCharType",
    "MDM.1":        "mciSendCommand",
    "MSG.6":        "DosTrueGetMessage",
    "NLS.5":        "DosQueryCtryInfo",
    "NLS.6":        "DosQueryDBCSEnv",
    "NLS.7":        "DosMapCase",
    "NLS.8":        "DosQueryCollate",
    "PMCTLS.2":     "WinFontDlg",
    "PMCTLS.4":     "WinFileDlg",
    "PMCTLS.5":     "WinDefFileDlgProc",
    "PMDRAG.32":    "DrgAccessDraginfo",
    "PMDRAG.33":    "DrgAddStrHandle",
    "PMDRAG.34":    "DrgAllocDraginfo",
    "PMDRAG.35":    "DrgAllocDragtransfer",
    "PMDRAG.36":    "DrgDeleteDraginfoStrHandles",
    "PMDRAG.37":    "DrgDeleteStrHandle",
    "PMDRAG.38":    "DrgDrag",
    "PMDRAG.39":    "DrgFreeDraginfo",
    "PMDRAG.40":    "DrgFreeDragtransfer",
    "PMDRAG.41":    "DrgGetPS",
    "PMDRAG.42":    "DrgPostTransferMsg",
    "PMDRAG.44":    "DrgQueryDragitem",
    "PMDRAG.45":    "DrgQueryDragitemCount",
    "PMDRAG.46":    "DrgQueryDragitemPtr",
    "PMDRAG.49":    "DrgQueryStrName",
    "PMDRAG.50":    "DrgQueryStrNameLen",
    "PMDRAG.53":    "DrgReleasePS",
    "PMDRAG.54":    "DrgSendTransferMsg",
    "PMDRAG.57":    "DrgSetDragitem",
    "PMDRAG.59":    "DrgVerifyRMF",
    "PMDRAG.61":    "DrgVerifyType",
    "PMDRAG.73":    "DrgQueryDragStatus",
    "PMGPI.351":    "GpiAssociate",
    "PMGPI.354":    "GpiBeginPath",
    "PMGPI.355":    "GpiBitBlt",
    "PMGPI.356":    "GpiBox",
    "PMGPI.358":    "GpiCharString",
    "PMGPI.359":    "GpiCharStringAt",
    "PMGPI.362":    "GpiCombineRegion",
    "PMGPI.364":    "GpiConvert",
    "PMGPI.365":    "GpiCopyMetaFile",
    "PMGPI.368":    "GpiCreateLogFont",
    "PMGPI.369":    "GpiCreatePS",
    "PMGPI.370":    "GpiCreateRegion",
    "PMGPI.371":    "GpiDeleteBitmap",
    "PMGPI.375":    "GpiDeleteMetaFile",
    "PMGPI.378":    "GpiDeleteSetId",
    "PMGPI.379":    "GpiDestroyPS",
    "PMGPI.387":    "GpiEndPath",
    "PMGPI.392":    "GpiFillPath",
    "PMGPI.393":    "GpiFullArc",
    "PMGPI.398":    "GpiLine",
    "PMGPI.399":    "GpiLoadBitmap",
    "PMGPI.401":    "GpiLoadMetaFile",
    "PMGPI.404":    "GpiMove",
    "PMGPI.407":    "GpiOffsetRegion",
    "PMGPI.409":    "GpiPaintRegion",
    "PMGPI.412":    "GpiPointArc",
    "PMGPI.415":    "GpiPolyLine",
    "PMGPI.423":    "GpiQueryAttrMode",
    "PMGPI.424":    "GpiQueryBackColor",
    "PMGPI.425":    "GpiQueryBackMix",
    "PMGPI.428":    "GpiQueryBoundaryData",
    "PMGPI.430":    "GpiQueryCharBox",
    "PMGPI.433":    "GpiQueryCharSet",
    "PMGPI.435":    "GpiQueryClipBox",
    "PMGPI.436":    "GpiQueryClipRegion",
    "PMGPI.437":    "GpiQueryColor",
    "PMGPI.438":    "GpiQueryColorData",
    "PMGPI.439":    "GpiQueryColorIndex",
    "PMGPI.441":    "GpiQueryCurrentPosition",
    "PMGPI.444":    "GpiQueryDevice",
    "PMGPI.445":    "GpiQueryDeviceBitmapFormats",
    "PMGPI.446":    "GpiQueryDrawControl",
    "PMGPI.457":    "GpiQueryLineEnd",
    "PMGPI.458":    "GpiQueryLineJoin",
    "PMGPI.459":    "GpiQueryLineType",
    "PMGPI.461":    "GpiQueryLineWidthGeom",
    "PMGPI.467":    "GpiQueryMix",
    "PMGPI.468":    "GpiQueryModelTransformMatrix",
    "PMGPI.470":    "GpiQueryNumberSetIds",
    "PMGPI.471":    "GpiQueryPS",
    "PMGPI.472":    "GpiQueryPageViewport",
    "PMGPI.473":    "GpiQueryPattern",
    "PMGPI.474":    "GpiQueryPatternRefPoint",
    "PMGPI.476":    "GpiQueryPel",
    "PMGPI.477":    "GpiQueryPickAperturePosition",
    "PMGPI.478":    "GpiQueryPickApertureSize",
    "PMGPI.479":    "GpiQueryRGBColor",
    "PMGPI.480":    "GpiQueryRealColors",
    "PMGPI.486":    "GpiQuerySetIds",
    "PMGPI.492":    "GpiQueryWidthTable",
    "PMGPI.497":    "GpiResetBoundaryData",
    "PMGPI.499":    "GpiRestorePS",
    "PMGPI.500":    "GpiSaveMetaFile",
    "PMGPI.501":    "GpiSavePS",
    "PMGPI.505":    "GpiSetBackMix",
    "PMGPI.508":    "GpiSetBitmapId",
    "PMGPI.511":    "GpiSetCharDirection",
    "PMGPI.512":    "GpiSetCharMode",
    "PMGPI.514":    "GpiSetCharShear",
    "PMGPI.519":    "GpiSetCurrentPosition",
    "PMGPI.521":    "GpiSetDrawControl",
    "PMGPI.528":    "GpiSetLineEnd",
    "PMGPI.529":    "GpiSetLineJoin",
    "PMGPI.532":    "GpiSetLineWidthGeom",
    "PMGPI.537":    "GpiSetMix",
    "PMGPI.538":    "GpiSetModelTransformMatrix",
    "PMGPI.539":    "GpiSetPS",
    "PMGPI.540":    "GpiSetPageViewport",
    "PMGPI.542":    "GpiSetPatternRefPoint",
    "PMGPI.543":    "GpiSetPatternSet",
    "PMGPI.545":    "GpiSetPickAperturePosition",
    "PMGPI.546":    "GpiSetRegion",
    "PMGPI.554":    "GpiStrokePath",
    "PMGPI.559":    "GpiPathToRegion",
    "PMGPI.564":    "GpiTranslate",
    "PMGPI.565":    "GpiScale",
    "PMGPI.566":    "GpiRotate",
    "PMGPI.577":    "GpiDeletePalette",
    "PMGPI.578":    "GpiSelectPalette",
    "PMGPI.579":    "GpiQueryPalette",
    "PMGPI.583":    "GpiQueryAttrs",
    "PMGPI.584":    "GpiQueryCharStringPos",
    "PMGPI.586":    "GpiQueryFonts",
    "PMGPI.587":    "GpiQueryRegionRects",
    "PMGPI.453":    "GpiQueryFontMetrics",
    "PMGPI.489":    "GpiQueryTextBox",
    "PMGPI.502":    "GpiSetArcParams",
    "PMGPI.503":    "GpiSetAttrMode",
    "PMGPI.504":    "GpiSetBackColor",
    "PMGPI.506":    "GpiSetBitmap",
    "PMGPI.509":    "GpiSetCharAngle",
    "PMGPI.510":    "GpiSetCharBox",
    "PMGPI.513":    "GpiSetCharSet",
    "PMGPI.516":    "GpiSetClipRegion",
    "PMGPI.517":    "GpiSetColor",
    "PMGPI.530":    "GpiSetLineType",
    "PMGPI.541":    "GpiSetPattern",
    "PMGPI.557":    "GpiWCBitBlt",
    "PMGPI.570":    "GpiSetDefArcParams",
    "PMGPI.573":    "GpiQueryBitmapParameters",
    "PMGPI.581":    "GpiCharStringPosAt",
    "PMGPI.588":    "GpiSetAttrs",
    "PMGPI.589":    "GpiSetPickApertureSize",
    "PMGPI.592":    "GpiCreateLogColorTable",
    "PMGPI.593":    "GpiQueryLogColorTable",
    "PMGPI.594":    "GpiCreatePalette",
    "PMGPI.595":    "GpiAnimatePalette",
    "PMGPI.596":    "GpiSetPaletteEntries",
    "PMGPI.598":    "GpiCreateBitmap",
    "PMGPI.599":    "GpiQueryBitmapBits",
    "PMGPI.601":    "GpiQueryBitmapInfoHeader",
    "PMGPI.604":    "DevCloseDC",
    "PMGPI.605":    "DevEscape",
    "PMGPI.606":    "DevQueryCaps",
    "PMGPI.608":    "DevQueryHardcopyCaps",
    "PMGPI.609":    "DevPostDeviceModes",
    "PMGPI.610":    "DevOpenDC",
    "PMGPI.611":    "GpiDestroyRegion",
    "PMGPI.612":    "GpiPartialArc",
    "PMGPI.648":    "GpiQueryTextAlignment",
    "PMGPI.649":    "GpiSetTextAlignment",
    "PMSHAPI.101":  "PrfQueryProfileSize",
    "PMSHAPI.102":  "PrfOpenProfile",
    "PMSHAPI.103":  "PrfCloseProfile",
    "PMSHAPI.114":  "PrfQueryProfileInt",
    "PMSHAPI.115":  "PrfQueryProfileString",
    "PMSHAPI.116":  "PrfWriteProfileString",
    "PMSHAPI.117":  "PrfQueryProfileData",
    "PMSHAPI.118":  "PrfWriteProfileData",
    "PMSHAPI.119":  "WinStartApp",
    "PMSHAPI.121":  "WinCreateSwitchEntry",
    "PMSHAPI.123":  "WinChangeSwitchEntry",
    "PMSHAPI.124":  "WinQuerySwitchEntry",
    "PMSHAPI.125":  "WinQuerySwitchHandle",
    "PMSHAPI.126":  "WinQuerySwitchList",
    "PMSHAPI.127":  "WinQueryTaskSizePos",
    "PMSHAPI.129":  "WinRemoveSwitchEntry",
    "PMSHAPI.131":  "WinSwitchToProgram",
    "PMSPL.399":    "SplEnumQueue",
    "PMWIN.700":    "WinAddAtom",
    "PMWIN.701":    "WinAlarm",
    "PMWIN.702":    "WinBeginEnumWindows",
    "PMWIN.703":    "WinBeginPaint",
    "PMWIN.704":    "WinCalcFrameRect",
    "PMWIN.705":    "WinCancelShutdown",
    "PMWIN.707":    "WinCloseClipbrd",
    "PMWIN.708":    "WinCompareStrings",
    "PMWIN.709":    "WinCopyAccelTable",
    "PMWIN.713":    "WinCreateAccelTable",
    "PMWIN.715":    "WinCreateCursor",
    "PMWIN.716":    "WinCreateMsgQueue",
    "PMWIN.718":    "WinDdeInitiate",
    "PMWIN.719":    "WinDdePostMsg",
    "PMWIN.720":    "WinDdeRespond",
    "PMWIN.721":    "WinDeleteAtom",
    "PMWIN.723":    "WinDestroyAccelTable",
    "PMWIN.725":    "WinDestroyCursor",
    "PMWIN.726":    "WinDestroyMsgQueue",
    "PMWIN.727":    "WinDestroyPointer",
    "PMWIN.728":    "WinDestroyWindow",
    "PMWIN.729":    "WinDismissDlg",
    "PMWIN.730":    "WinDrawBitmap",
    "PMWIN.731":    "WinDrawBorder",
    "PMWIN.732":    "WinDrawPointer",
    "PMWIN.733":    "WinEmptyClipbrd",
    "PMWIN.734":    "WinEnablePhysInput",
    "PMWIN.735":    "WinEnableWindow",
    "PMWIN.736":    "WinEnableWindowUpdate",
    "PMWIN.737":    "WinEndEnumWindows",
    "PMWIN.738":    "WinEndPaint",
    "PMWIN.739":    "WinEnumClipbrdFmts",
    "PMWIN.740":    "WinEnumDlgItem",
    "PMWIN.743":    "WinFillRect",
    "PMWIN.744":    "WinFindAtom",
    "PMWIN.745":    "WinFlashWindow",
    "PMWIN.746":    "WinFocusChange",
    "PMWIN.748":    "WinFreeErrorInfo",
    "PMWIN.749":    "WinGetClipPS",
    "PMWIN.750":    "WinGetCurrentTime",
    "PMWIN.751":    "WinGetErrorInfo",
    "PMWIN.752":    "WinGetKeyState",
    "PMWIN.753":    "WinGetLastError",
    "PMWIN.754":    "WinGetMaxPosition",
    "PMWIN.755":    "WinGetMinPosition",
    "PMWIN.756":    "WinGetNextWindow",
    "PMWIN.757":    "WinGetPS",
    "PMWIN.758":    "WinGetPhysKeyState",
    "PMWIN.759":    "WinGetScreenPS",
    "PMWIN.760":    "WinGetSysBitmap",
    "PMWIN.763":    "WinInitialize",
    "PMWIN.765":    "WinInvalidateRect",
    "PMWIN.766":    "WinInvalidateRegion",
    "PMWIN.767":    "WinInvertRect",
    "PMWIN.768":    "WinIsChild",
    "PMWIN.772":    "WinIsWindow",
    "PMWIN.773":    "WinIsWindowEnabled",
    "PMWIN.774":    "WinIsWindowShowing",
    "PMWIN.775":    "WinIsWindowVisible",
    "PMWIN.776":    "WinLoadAccelTable",
    "PMWIN.778":    "WinLoadMenu",
    "PMWIN.779":    "WinLoadMessage",
    "PMWIN.780":    "WinLoadPointer",
    "PMWIN.781":    "WinLoadString",
    "PMWIN.782":    "WinLockVisRegions",
    "PMWIN.784":    "WinLockWindowUpdate",
    "PMWIN.787":    "WinMapDlgPoints",
    "PMWIN.788":    "WinMapWindowPoints",
    "PMWIN.789":    "WinMessageBox",
    "PMWIN.793":    "WinOpenClipbrd",
    "PMWIN.796":    "WinProcessDlg",
    "PMWIN.797":    "WinPtInRect",
    "PMWIN.798":    "WinQueryAccelTable",
    "PMWIN.799":    "WinQueryActiveWindow",
    "PMWIN.800":    "WinQueryAnchorBlock",
    "PMWIN.802":    "WinQueryAtomName",
    "PMWIN.804":    "WinQueryCapture",
    "PMWIN.805":    "WinQueryClassName",
    "PMWIN.806":    "WinQueryClipbrdData",
    "PMWIN.807":    "WinQueryClipbrdFmtInfo",
    "PMWIN.808":    "WinQueryClipbrdOwner",
    "PMWIN.810":    "WinQueryCp",
    "PMWIN.813":    "WinQueryDesktopWindow",
    "PMWIN.815":    "WinQueryDlgItemText",
    "PMWIN.817":    "WinQueryFocus",
    "PMWIN.818":    "WinQueryMsgPos",
    "PMWIN.820":    "WinQueryObjectWindow",
    "PMWIN.821":    "WinQueryPointer",
    "PMWIN.822":    "WinQueryPointerInfo",
    "PMWIN.823":    "WinQueryPointerPos",
    "PMWIN.824":    "WinQueryQueueInfo",
    "PMWIN.826":    "WinQuerySysColor",
    "PMWIN.828":    "WinQuerySysPointer",
    "PMWIN.829":    "WinQuerySysValue",
    "PMWIN.830":    "WinQuerySystemAtomTable",
    "PMWIN.831":    "WinQueryUpdateRect",
    "PMWIN.832":    "WinQueryUpdateRegion",
    "PMWIN.834":    "WinQueryWindow",
    "PMWIN.837":    "WinQueryWindowPos",
    "PMWIN.838":    "WinQueryWindowProcess",
    "PMWIN.839":    "WinQueryWindowPtr",
    "PMWIN.840":    "WinQueryWindowRect",
    "PMWIN.841":    "WinQueryWindowText",
    "PMWIN.842":    "WinQueryWindowTextLength",
    "PMWIN.843":    "WinQueryWindowULong",
    "PMWIN.844":    "WinQueryWindowUShort",
    "PMWIN.848":    "WinReleasePS",
    "PMWIN.849":    "WinScrollWindow",
    "PMWIN.850":    "WinSetAccelTable",
    "PMWIN.851":    "WinSetActiveWindow",
    "PMWIN.852":    "WinSetCapture",
    "PMWIN.854":    "WinSetClipbrdData",
    "PMWIN.855":    "WinSetClipbrdOwner",
    "PMWIN.859":    "WinSetDlgItemText",
    "PMWIN.860":    "WinSetFocus",
    "PMWIN.863":    "WinSetMultWindowPos",
    "PMWIN.864":    "WinSetOwner",
    "PMWIN.865":    "WinSetParent",
    "PMWIN.866":    "WinSetPointer",
    "PMWIN.867":    "WinSetPointerPos",
    "PMWIN.869":    "WinSetRectEmpty",
    "PMWIN.871":    "WinSetSysColors",
    "PMWIN.873":    "WinSetSysValue",
    "PMWIN.874":    "WinSetWindowBits",
    "PMWIN.875":    "WinSetWindowPos",
    "PMWIN.877":    "WinSetWindowText",
    "PMWIN.878":    "WinSetWindowULong",
    "PMWIN.879":    "WinSetWindowUShort",
    "PMWIN.880":    "WinShowCursor",
    "PMWIN.881":    "WinShowPointer",
    "PMWIN.883":    "WinShowWindow",
    "PMWIN.884":    "WinStartTimer",
    "PMWIN.885":    "WinStopTimer",
    "PMWIN.888":    "WinTerminate",
    "PMWIN.890":    "WinTrackRect",
    "PMWIN.892":    "WinUpdateWindow",
    "PMWIN.895":    "WinValidateRect",
    "PMWIN.899":    "WinWindowFromID",
    "PMWIN.900":    "WinWindowFromPoint",
    "PMWIN.901":    "WinBroadcastMsg",
    "PMWIN.902":    "WinPostQueueMsg",
    "PMWIN.903":    "WinSendDlgItemMsg",
    "PMWIN.908":    "WinCreateStdWindow",
    "PMWIN.909":    "WinCreateWindow",
    "PMWIN.910":    "WinDefDlgProc",
    "PMWIN.911":    "WinDefWindowProc",
    "PMWIN.912":    "WinDispatchMsg",
    "PMWIN.913":    "WinDrawText",
    "PMWIN.915":    "WinGetMsg",
    "PMWIN.918":    "WinPeekMsg",
    "PMWIN.919":    "WinPostMsg",
    "PMWIN.920":    "WinSendMsg",
    "PMWIN.923":    "WinDlgBox",
    "PMWIN.924":    "WinLoadDlg",
    "PMWIN.925":    "WinQueryClassInfo",
    "PMWIN.926":    "WinRegisterClass",
    "PMWIN.927":    "WinReleaseHook",
    "PMWIN.928":    "WinSetHook",
    "PMWIN.929":    "WinSubclassWindow",
    "PMWIN.937":    "WinPopupMenu",
    "PMWIN.938":    "WinSetPresParam",
    "PMWIN.939":    "WinQueryPresParam",
    "PMWIN.940":    "WinRemovePresParam",
    "PMWIN.941":    "WinRealizePalette",
    "PMWIN.942":    "WinCreatePointerIndirect",
    "PMWIN.971":    "WinSetPointerOwner",
    "PMWIN.978":    "WinWaitEventSem",
    "PMWIN.979":    "WinRequestMutExSem",
    "PMWIN.1001":   "WinSetVisibleRegionNotify",
    "PMWP.149":     "WinShutdownSystem",
    "PMWP.209":     "WinLoadFileIcon",
    "PMWP.216":     "WinFreeFileIcon",
    "PMWP.250":     "WinSetObjectData",
    "PMWP.251":     "WinDestroyObject",
    "PMWP.252":     "WinQueryObject",
    "PMWP.286":     "WinOpenObject",
    "PMWP.287":     "WinMoveObject",
    "PMWP.288":     "WinCopyObject",
    "QUECALLS.9":   "DosReadQueue",
    "QUECALLS.10":  "DosPurgeQueue",
    "QUECALLS.11":  "DosCloseQueue",
    "QUECALLS.12":  "DosQueryQueue",
    "QUECALLS.13":  "DosPeekQueue",
    "QUECALLS.14":  "DosWriteQueue",
    "QUECALLS.15":  "DosOpenQueue",
    "QUECALLS.16":  "DosCreateQueue",
    "REXXAPI.17":   "RexxRegisterFunctionDll",
    "REXXAPI.19":   "RexxDeregisterFunction",
    "SESMGR.37":    "DosStartSession",
    "SESMGR.38":    "DosSelectSession",
    "UCONV.1":      "UniCreateUconvObject",
    "UCONV.2":      "UniUconvToUcs",
    "UCONV.3":      "UniUconvFromUcs",
    "UCONV.4":      "UniFreeUconvObject",
    "UCONV.7":      "UniQueryUconvObject",
    "UCONV.10":     "UniMapCpToUcsCp",
}
