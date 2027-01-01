package main

import (
	"errors"
	"reflect"
	"testing"
)

func TestToriPreviewScrubSecureStoreEnv(t *testing.T) {
	entries := []string{
		"ALMA_SAFE_STORAGE_KEY=synthetic", "alma_safe_storage_key=other",
		"ALMA_SAFE_STORAGE_ELECTRON_KEY=", "Alma_Safe_Storage_Electron_Cbc_Key=stub=stub",
		"ALMA_KEYCHAIN_SERVICE=synthetic", "ALMA_NATIVE_IDENTIFIER=synthetic",
		"TORI_INSTANCE_ID=untrusted", "ALMA_NODE_BIN=retained",
		"ALMA_DAEMON_NO_KEYCHAIN=1", "UNRELATED=ALMA_SAFE_STORAGE_KEY=x",
		"ALMA_SAFE_STORAGE_KEY_SUFFIX=retained", "=C:=C:\\", "",
	}
	var removed []string
	ok := toriPreviewScrubSecureStoreEnv(entries, func(k string) error {
		removed = append(removed, k)
		return nil
	})
	want := []string{"ALMA_SAFE_STORAGE_KEY", "alma_safe_storage_key",
		"ALMA_SAFE_STORAGE_ELECTRON_KEY", "Alma_Safe_Storage_Electron_Cbc_Key",
		"ALMA_KEYCHAIN_SERVICE", "ALMA_NATIVE_IDENTIFIER"}
	if !ok || !reflect.DeepEqual(removed, want) {
		t.Fatalf("removed names = %v, ok=%v; want %v", removed, ok, want)
	}
}

func TestToriPreviewScrubSecureStoreEnvFailure(t *testing.T) {
	calls := 0
	ok := toriPreviewScrubSecureStoreEnv([]string{"ALMA_SAFE_STORAGE_KEY=x", "ALMA_KEYCHAIN_SERVICE=y"}, func(k string) error {
		calls++
		return errors.New("synthetic unset failure")
	})
	if ok || calls != 1 {
		t.Fatalf("failed removal must refuse: ok=%v, calls=%d", ok, calls)
	}
}
