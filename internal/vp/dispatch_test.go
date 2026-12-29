//go:build !js

package vp

import (
    "testing"

    pm "pmanywhere/runtime"
)

// dispatchProbe exercises the PMApp class hierarchy and then looks up methods
// in VP tables with a missing cache entry, method address or ancestor.
const dispatchProbe = `program DispatchProbe;

uses PMApp, OS2Def, OS2PMApi;

const
    EmptyEntry = 0;   { No cached method address. }
    OneMethod = 1;    { TMethods holds one index and one address. }
    ParentKey = wm_User;
    ChildKey = ParentKey + 1;
    UnknownKey = ChildKey + 1;

type
    TBase = object(TWindowsObject)
        procedure ParentMessage(var M: TMessage); virtual wm_First + ParentKey;
    end;
    TChild = object(TBase)
        procedure ChildMessage(var M: TMessage); virtual wm_First + ChildKey;
        procedure DefWndProc(var M: TMessage); virtual;
    end;

    { Single-entry test tables use the same layout as the VP compiler. }
    TMethods = record
        Header: TDMT;
        Index: LongInt;
        Method: Pointer;
    end;
    TClassTable = record
        Header: TVMT;
        Fallback: Pointer;
    end;

var
    Receiver: TChild;
    Root, Leaf: TMethods;
    Table: TClassTable;

procedure TBase.ParentMessage(var M: TMessage);
begin
    WriteLn('parent');
end;

procedure TChild.ChildMessage(var M: TMessage);
begin
    WriteLn('child');
end;

procedure TChild.DefWndProc(var M: TMessage);
begin
    WriteLn('default');
end;

procedure Send(Key: LongInt);
var
    M: TMessage;
begin
    FillChar(M, SizeOf(M), 0);
    M.Message := Key;
    MsgPerform(@Receiver, M, Key, TWindowsObject_DefWndProc);
end;

procedure Check(Key: LongInt; Expected: Pointer; Reason: String);
begin
    if DMTLookup(Key, @Table, SizeOf(TVMT)) <> Expected then
        WriteLn('Failed ', Reason);
end;

begin
    Receiver.Init(nil);
    Send(wm_Null);
    Send(ParentKey);
    Send(ChildKey);
    Send(ChildKey);
    Send(UnknownKey);
    Send(wm_Null);
    Receiver.Done;

    FillChar(Table, SizeOf(Table), 0);
    FillChar(Root, SizeOf(Root), 0);
    FillChar(Leaf, SizeOf(Leaf), 0);
    Table.Fallback := @Check;
    Check(wm_Null, @Check, 'no method table');

    Table.Header.DMTPtr := LongInt(@Leaf);
    Check(wm_Null, @Check, 'empty method table');

    Root.Header.EntryCount := OneMethod;
    Root.Index := ParentKey;
    Root.Method := @Send;
    Leaf.Header.Parent := LongInt(@Root);
    Check(ParentKey, @Send, 'empty leaf');
    Leaf.Header.EntryCount := OneMethod;
    Leaf.Index := wm_Null;
    Check(wm_Null, @Check, 'missing method');

    Leaf.Index := ParentKey;
    Leaf.Header.CacheEntry := EmptyEntry;
    Check(ParentKey, @Send, 'uncached inherited method');

    Leaf.Index := wm_Null;
    Leaf.Method := @Send;
    Check(wm_Null, @Send, 'explicit zero method');
    if (Leaf.Header.CacheIndex <> wm_Null) or
        (Leaf.Header.CacheEntry <> LongInt(@Send)) then
        WriteLn('Failed zero-key cache');
    Check(wm_Null, @Send, 'cached zero method');
    WriteLn('complete');
end.
`

// TestPMAppDispatch verifies that WM_NULL reaches the default method on a
// cold cache and that inherited, explicit and cached methods remain callable.
func TestPMAppDispatch(t *testing.T) {
    const (
        success  = 0 // Successful compiler and program exit status.
        expected = "default\nparent\nchild\nchild\ndefault\ndefault\ncomplete\n"
    )

    result, err := Compile(testInstallation(t), dispatchProbe)

    if err != nil || result.Code != success {
        t.Fatal(err, result.Output)
    }

    m, err := pm.New("DISPATCH.EXE", result.EXE, "")

    if err != nil {
        t.Fatal(err)
    }

    defer m.Close()

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if got := m.Console(); !m.Stopped() || m.ExitCode != success || got != expected {
        t.Fatalf("dispatch exit %d, expected %q, got %q", m.ExitCode, expected, got)
    }
}
