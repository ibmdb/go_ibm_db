package api

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/ibmdb/go_ibm_db/internal/clidriver"
	trc "github.com/ibmdb/go_ibm_db/log2"
)

// loadWithAlteredSearchPath makes Windows resolve the DLL's own dependencies
// from the directory of the DLL, so PATH does not need to contain clidriver\bin.
const loadWithAlteredSearchPath = 0x8

var (
	loaded    atomic.Bool
	loadSem   = make(chan struct{}, 1) // serialises loading; waiting on it honours a context
	errMu     sync.Mutex
	loadErr   error
	dllHandle syscall.Handle

	kernel32         = syscall.NewLazyDLL("kernel32.dll")
	procLoadLibraryW = kernel32.NewProc("LoadLibraryExW")
)

func init() {
	LoadError = func() error {
		errMu.Lock()
		defer errMu.Unlock()
		return loadErr
	}
	Load = load
}

// GetDllName returns the name of the Db2 CLI library for this platform.
func GetDllName() string {
	return clidriver.LibName()
}

// lazyLib and lazyProc resolve Db2 CLI entry points from the DLL that
// ensureLoaded loaded by absolute path.
type lazyLib struct{}

type lazyProc struct {
	name string
	addr uintptr
}

var mododbc32 = &lazyLib{}

func (*lazyLib) NewProc(name string) *lazyProc { return &lazyProc{name: name} }

// Addr panics when the library is not loaded; every exported wrapper calls
// ensureLoaded first, so that only happens on an internal misuse.
func (p *lazyProc) Addr() uintptr {
	if a := atomic.LoadUintptr(&p.addr); a != 0 {
		return a
	}
	if !loaded.Load() {
		panic(fmt.Sprintf("api: Db2 CLI is not loaded (%s): %v", p.name, LoadError()))
	}
	a, err := syscall.GetProcAddress(dllHandle, p.name)
	if err != nil {
		panic(fmt.Sprintf("api: Db2 CLI function %s not found: %v", p.name, err))
	}
	atomic.StoreUintptr(&p.addr, a)
	return a
}

// ensureLoaded loads the CLI DLL on first use. Once loaded it is a single
// atomic read.
func ensureLoaded() bool {
	return loaded.Load() || load(context.Background()) == nil
}

// load locates the CLI DLL and loads it by absolute path, downloading it first
// when needed. Success is final; a failure is retried on the next call. ctx
// bounds both the wait for a concurrent load and the download.
func load(ctx context.Context) error {
	if loaded.Load() {
		return nil
	}
	select {
	case loadSem <- struct{}{}:
		defer func() { <-loadSem }()
	case <-ctx.Done():
		return ctx.Err()
	}
	if loaded.Load() {
		return nil
	}
	h, err := loadLibrary(ctx)
	errMu.Lock()
	loadErr = err
	errMu.Unlock()
	if err != nil {
		trc.Trace1(fmt.Sprintf("api: loading Db2 CLI failed: %v", err))
		return err
	}
	dllHandle = h
	loaded.Store(true)
	return nil
}

func loadLibrary(ctx context.Context) (syscall.Handle, error) {
	r := clidriver.Resolve()
	if r.Lib == "" {
		if !r.HomeInvalid {
			if p := findOnPath(clidriver.LibName()); p != "" {
				return loadAbs(p)
			}
		}
		ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
		defer cancel()
		var err error
		if r, err = clidriver.Ensure(ctx); err != nil {
			return 0, err
		}
	}
	h, err := loadAbs(r.Lib)
	if err != nil {
		return 0, fmt.Errorf("loading %s failed: %w\nSet %s to a valid Db2 CLI driver directory or remove %s", r.Lib, err, clidriver.EnvHome, r.Home)
	}
	return h, nil
}

// findOnPath keeps existing installations that rely on PATH working, but still
// loads the library by absolute path.
func findOnPath(name string) string {
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if dir == "" || !filepath.IsAbs(dir) {
			continue
		}
		p := filepath.Join(dir, name)
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	return ""
}

func loadAbs(path string) (syscall.Handle, error) {
	if !filepath.IsAbs(path) {
		return 0, fmt.Errorf("refusing to load %q: path is not absolute", path)
	}
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	h, _, e := procLoadLibraryW.Call(uintptr(unsafe.Pointer(p)), 0, loadWithAlteredSearchPath)
	if h == 0 {
		return 0, e
	}
	return syscall.Handle(h), nil
}
