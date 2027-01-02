//go:build android

package main

/*
#include <jni.h>
#include <stdlib.h>

static const char* get_string_utf(JNIEnv* env, jstring str) {
    if (!str) return NULL;
    return (*env)->GetStringUTFChars(env, str, NULL);
}

static void release_string_utf(JNIEnv* env, jstring str, const char* chars) {
    if (str && chars) {
        (*env)->ReleaseStringUTFChars(env, str, chars);
    }
}

static jstring new_string_utf(JNIEnv* env, const char* chars) {
    if (!chars) return NULL;
    return (*env)->NewStringUTF(env, chars);
}

static jstring new_string_utf16(JNIEnv* env, const jchar* chars, jsize len) {
    if (len == 0) return (*env)->NewStringUTF(env, "");
    return (*env)->NewString(env, chars, len);
}
*/
import "C"
import (
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"unsafe"

	"apsu/core/internal/auth"
	"apsu/core/internal/discovery"
	"apsu/core/internal/jniunicode"
	"apsu/core/internal/server"
	"apsu/core/internal/storage"
)

var (
	engineLock  sync.Mutex
	store       *storage.Manager
	pairingMgr  *auth.PairingManager
	srv         *server.Server
	broadcaster *discovery.Broadcaster
)

func newJString(env *C.JNIEnv, value string) C.jstring {
	units := jniunicode.Units(value)
	if len(units) == 0 {
		return C.new_string_utf16(env, nil, 0)
	}
	mem := C.malloc(C.size_t(len(units) * 2))
	if mem == nil {
		return C.new_string_utf(env, nil)
	}
	defer C.free(mem)
	dst := unsafe.Slice((*C.jchar)(mem), len(units))
	for i, unit := range units {
		dst[i] = C.jchar(unit)
	}
	return C.new_string_utf16(env, (*C.jchar)(mem), C.jsize(len(units)))
}

//export Java_io_github_ijin_apsu_ApsuBridge_initEngine
func Java_io_github_ijin_apsu_ApsuBridge_initEngine(env *C.JNIEnv, clazz C.jclass, configDir C.jstring) C.jboolean {
	engineLock.Lock()
	defer engineLock.Unlock()

	cStr := C.get_string_utf(env, configDir)
	var cfgPath string
	if cStr != nil {
		cfgPath = C.GoString(cStr)
		C.release_string_utf(env, configDir, cStr)
	}
	if cfgPath == "" {
		home, _ := os.UserHomeDir()
		cfgPath = home + "/.config/apsu"
	}

	if broadcaster != nil {
		broadcaster.Stop()
	}
	if srv != nil {
		_ = srv.Stop()
	}

	var err error
	store, err = storage.NewManager(cfgPath)
	if err != nil {
		return C.JNI_FALSE
	}

	pairingMgr = auth.NewPairingManager(store)
	srv = server.NewServer(store, pairingMgr)
	broadcaster = discovery.NewBroadcaster()
	srv.SetTLSStateChangeHandler(func() {
		if broadcaster == nil || store == nil || srv == nil {
			return
		}
		cfg := store.GetConfig()
		if err := broadcaster.StartSecure(cfg.ServerName, srv.Port(), srv.TLSPort(), srv.CertFingerprint()); err != nil {
			fmt.Printf("Apsu mDNS error: %v\n", err)
			srv.SetDiscoveryError(err)
		} else {
			srv.SetDiscoveryError(nil)
		}
	})
	return C.JNI_TRUE
}

//export Java_io_github_ijin_apsu_ApsuBridge_startServer
func Java_io_github_ijin_apsu_ApsuBridge_startServer(env *C.JNIEnv, clazz C.jclass) C.jboolean {
	engineLock.Lock()
	defer engineLock.Unlock()

	if srv == nil || store == nil {
		return C.JNI_FALSE
	}
	if srv.IsRunning() {
		return C.JNI_TRUE
	}

	cfg := store.GetConfig()
	if len(cfg.Folders) == 0 {
		return C.JNI_FALSE
	}

	if err := srv.Start(); err != nil {
		return C.JNI_FALSE
	}
	if err := broadcaster.StartSecure(cfg.ServerName, srv.Port(), srv.TLSPort(), srv.CertFingerprint()); err != nil {
		fmt.Printf("Apsu mDNS error: %v\n", err)
		srv.SetDiscoveryError(err)
		// The HTTP listener is already running; discovery can recover separately.
		return C.JNI_TRUE
	}
	srv.SetDiscoveryError(nil)
	return C.JNI_TRUE
}

//export Java_io_github_ijin_apsu_ApsuBridge_stopServer
func Java_io_github_ijin_apsu_ApsuBridge_stopServer(env *C.JNIEnv, clazz C.jclass) {
	engineLock.Lock()
	defer engineLock.Unlock()

	if broadcaster != nil {
		broadcaster.Stop()
	}
	if srv != nil {
		_ = srv.Stop()
		srv.SetDiscoveryError(nil)
	}
}

//export Java_io_github_ijin_apsu_ApsuBridge_isServerRunning
func Java_io_github_ijin_apsu_ApsuBridge_isServerRunning(env *C.JNIEnv, clazz C.jclass) C.jboolean {
	engineLock.Lock()
	defer engineLock.Unlock()

	if srv == nil {
		return C.JNI_FALSE
	}
	if srv.IsRunning() {
		return C.JNI_TRUE
	}
	return C.JNI_FALSE
}

//export Java_io_github_ijin_apsu_ApsuBridge_getStatusJSON
func Java_io_github_ijin_apsu_ApsuBridge_getStatusJSON(env *C.JNIEnv, clazz C.jclass) C.jstring {
	engineLock.Lock()
	defer engineLock.Unlock()

	if srv == nil {
		return C.new_string_utf(env, nil)
	}
	data, err := json.Marshal(srv.Status())
	if err != nil {
		return C.new_string_utf(env, nil)
	}
	return newJString(env, string(data))
}

//export Java_io_github_ijin_apsu_ApsuBridge_getSyncSessionJSON
func Java_io_github_ijin_apsu_ApsuBridge_getSyncSessionJSON(env *C.JNIEnv, clazz C.jclass) C.jstring {
	engineLock.Lock()
	defer engineLock.Unlock()

	if srv == nil {
		return C.new_string_utf(env, nil)
	}
	session := srv.CurrentSyncSession()
	if session == nil {
		return C.new_string_utf(env, nil)
	}
	data, err := json.Marshal(session)
	if err != nil {
		return C.new_string_utf(env, nil)
	}
	return newJString(env, string(data))
}

//export Java_io_github_ijin_apsu_ApsuBridge_getSyncHistoryJSON
func Java_io_github_ijin_apsu_ApsuBridge_getSyncHistoryJSON(env *C.JNIEnv, clazz C.jclass) C.jstring {
	engineLock.Lock()
	defer engineLock.Unlock()

	if srv == nil {
		return C.new_string_utf(env, nil)
	}
	data, err := json.Marshal(srv.SyncHistory(server.MaxSyncSessions))
	if err != nil {
		return C.new_string_utf(env, nil)
	}
	return newJString(env, string(data))
}

//export Java_io_github_ijin_apsu_ApsuBridge_clearSyncHistory
func Java_io_github_ijin_apsu_ApsuBridge_clearSyncHistory(env *C.JNIEnv, clazz C.jclass) C.jboolean {
	engineLock.Lock()
	defer engineLock.Unlock()

	if srv == nil {
		return C.JNI_FALSE
	}
	srv.ClearSyncHistory()
	return C.JNI_TRUE
}

//export Java_io_github_ijin_apsu_ApsuBridge_refreshDiscovery
func Java_io_github_ijin_apsu_ApsuBridge_refreshDiscovery(env *C.JNIEnv, clazz C.jclass) C.jboolean {
	engineLock.Lock()
	defer engineLock.Unlock()

	if srv == nil || store == nil || broadcaster == nil || !srv.IsRunning() {
		return C.JNI_FALSE
	}
	cfg := store.GetConfig()
	if err := broadcaster.StartSecure(cfg.ServerName, srv.Port(), srv.TLSPort(), srv.CertFingerprint()); err != nil {
		fmt.Printf("Apsu mDNS error: %v\n", err)
		srv.SetDiscoveryError(err)
		return C.JNI_FALSE
	}
	srv.SetDiscoveryError(nil)
	return C.JNI_TRUE
}

//export Java_io_github_ijin_apsu_ApsuBridge_generatePIN
func Java_io_github_ijin_apsu_ApsuBridge_generatePIN(env *C.JNIEnv, clazz C.jclass) C.jstring {
	engineLock.Lock()
	defer engineLock.Unlock()

	if pairingMgr == nil {
		return C.new_string_utf(env, nil)
	}
	pin, _ := pairingMgr.GeneratePIN()
	return newJString(env, pin)
}

//export Java_io_github_ijin_apsu_ApsuBridge_revokeDevice
func Java_io_github_ijin_apsu_ApsuBridge_revokeDevice(env *C.JNIEnv, clazz C.jclass, tokenStr C.jstring) C.jboolean {
	engineLock.Lock()
	defer engineLock.Unlock()

	if store == nil {
		return C.JNI_FALSE
	}
	cStr := C.get_string_utf(env, tokenStr)
	if cStr == nil {
		return C.JNI_FALSE
	}
	token := C.GoString(cStr)
	C.release_string_utf(env, tokenStr, cStr)

	if err := store.RevokeDevice(token); err != nil {
		return C.JNI_FALSE
	}
	return C.JNI_TRUE
}

func main() {}
