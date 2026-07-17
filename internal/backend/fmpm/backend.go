package fmpm

/*
#cgo LDFLAGS: -L${SRCDIR} -Wl,-rpath,${SRCDIR} -lfmpm
#include <stdlib.h>

extern void* fmpm_executor_new(char* root, char* cache);
extern void  fmpm_executor_free(void* ptr);
extern void  fmpm_transaction_free(void* ptr);
extern void* fmpm_solver_new(void);
extern void  fmpm_solver_free(void* ptr);
extern void  fmpm_solver_load_local(void* sptr, void* eptr);
extern void  fmpm_solver_load_remote(void* sptr, void* eptr);
extern void  fmpm_solver_add_target(void* ptr, char* name, char* action);
extern void* fmpm_solver_resolve(void* ptr);
extern char* fmpm_transaction_status(void* ptr);
extern char* fmpm_transaction_conflict_message(void* ptr);
extern int   fmpm_executor_execute(void* ptr, void* txnPtr);
extern char* fmpm_executor_error(void* ptr);
extern char* fmpm_query_search(void* ptr, char* q);
extern char* fmpm_query_remote(void* ptr);
extern char* fmpm_query_installed(void* ptr);
extern char* fmpm_executor_repo_list(void* ptr);
extern int   fmpm_executor_repo_add(void* ptr, char* name, char* url, int priority);
extern int   fmpm_executor_repo_remove(void* ptr, char* name);
extern int   fmpm_executor_repo_sync(void* ptr);
extern int   fmpm_sync(void* ptr);
extern void  FreeCString(char* s);
*/
import "C"
import (
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"
	"unsafe"

	"codeberg.org/flmp/sysmanager/libsyscore/log"
	"codeberg.org/flmp/sysmanager/libsyscore/state"
	"codeberg.org/flmp/sysmanager/libsyscore/transaction"
	_ "modernc.org/sqlite"
)

const backendName = "fmpm"

type simRepo struct {
	Name     string `json:"name"`
	URL      string `json:"url"`
	Priority int    `json:"priority"`
}

type Backend struct {
	simulate bool
	backup   map[string]state.PackageState
	executor unsafe.Pointer
	simRepos []simRepo
}

func New(root, cache string) (*Backend, error) {
	b := &Backend{
		simulate: os.Getenv("SYSMGR_SIMULATE_FMPM") == "1",
		backup:   make(map[string]state.PackageState),
		simRepos: []simRepo{},
	}
	if !b.simulate {
		cRoot := C.CString(root)
		cCache := C.CString(cache)
		ex := C.fmpm_executor_new(cRoot, cCache)
		C.free(unsafe.Pointer(cRoot))
		C.free(unsafe.Pointer(cCache))
		if ex == nil {
			return nil, fmt.Errorf("fmpm: executor creation failed for root %s", root)
		}
		b.executor = ex
		dbPath := filepath.Join(root, "packages.db")
		b.ensureReposTable(dbPath)
	}
	return b, nil
}

func (b *Backend) ensureReposTable(dbPath string) {
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		log.Warn("fmpm: open repo db", "path", dbPath, "err", err)
		return
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS repositories (
		name        TEXT PRIMARY KEY,
		url         TEXT,
		priority    INTEGER DEFAULT 0,
		enabled     INTEGER DEFAULT 1,
		local_path  TEXT DEFAULT ''
	)`); err != nil {
		log.Warn("fmpm: create repos table", "path", dbPath, "err", err)
	}
}

func NewSimulated() *Backend {
	return &Backend{
		simulate: true,
		backup:   make(map[string]state.PackageState),
	}
}

func (b *Backend) Name() string { return backendName }

func (b *Backend) Close() {
	if b.executor != nil {
		C.fmpm_executor_free(b.executor)
		b.executor = nil
	}
}

func (b *Backend) CanHandle(act transaction.Action) bool {
	return act.Type == transaction.ActionInstall || act.Type == transaction.ActionRemove
}

func (b *Backend) NewAction(act transaction.Action) (transaction.ActionHandler, error) {
	switch act.Type {
	case transaction.ActionInstall:
		return &installAction{
			BaseAction: transaction.BaseAction{ActType: act.Type, ActTarget: act.Target, Params: act.Params},
			b:          b,
		}, nil
	case transaction.ActionRemove:
		return &removeAction{
			BaseAction: transaction.BaseAction{ActType: act.Type, ActTarget: act.Target, Params: act.Params},
			b:          b,
		}, nil
	default:
		return nil, fmt.Errorf("fmpm: unsupported action type %s", act.Type)
	}
}

func (b *Backend) solverExec(action, name string) error {
	if b.executor == nil {
		return fmt.Errorf("fmpm: not initialized")
	}
	ret := C.fmpm_sync(b.executor)
	if ret != 0 {
		return fmt.Errorf("fmpm sync before resolve failed")
	}

	solver := C.fmpm_solver_new()
	if solver == nil {
		return fmt.Errorf("fmpm: solver creation failed")
	}
	defer C.fmpm_solver_free(solver)

	C.fmpm_solver_load_local(solver, b.executor)
	C.fmpm_solver_load_remote(solver, b.executor)

	cName := C.CString(name)
	cAction := C.CString(action)
	defer C.free(unsafe.Pointer(cName))
	defer C.free(unsafe.Pointer(cAction))

	C.fmpm_solver_add_target(solver, cName, cAction)

	txn := C.fmpm_solver_resolve(solver)
	if txn == nil {
		return fmt.Errorf("fmpm: resolve returned nil")
	}
	defer C.fmpm_transaction_free(txn)

	status := C.GoString(C.fmpm_transaction_status(txn))
	if status != "SUCCESS" {
		msg := C.GoString(C.fmpm_transaction_conflict_message(txn))
		return fmt.Errorf("fmpm resolve failed: %s", msg)
	}

	ret = C.fmpm_executor_execute(b.executor, txn)
	if ret != 0 {
		errStr := C.GoString(C.fmpm_executor_error(b.executor))
		return fmt.Errorf("fmpm execute failed: %s", errStr)
	}
	return nil
}

func (b *Backend) cgoInstall(name string) error {
	if b.executor == nil {
		return fmt.Errorf("fmpm: not initialized")
	}
	return b.solverExec("install", name)
}

func (b *Backend) cgoRemove(name string) error {
	if b.executor == nil {
		return fmt.Errorf("fmpm: not initialized")
	}
	return b.solverExec("remove", name)
}

func (b *Backend) cgoSync() error {
	if b.executor == nil {
		return nil
	}
	ret := C.fmpm_sync(b.executor)
	if ret != 0 {
		return fmt.Errorf("fmpm sync failed")
	}
	return nil
}

func cgoJSON(fn func() *C.char) string {
	p := fn()
	if p == nil {
		return "[]"
	}
	defer C.FreeCString(p)
	return C.GoString(p)
}

type RepoPkgInfo struct {
	Name         string `json:"name"`
	Version      string `json:"version"`
	Architecture string `json:"architecture"`
	Description  string `json:"description"`
	Repository   string `json:"repository"`
}

func (b *Backend) PackageInfo(name string) (*RepoPkgInfo, error) {
	if name == "" {
		return nil, fmt.Errorf("fmpm: package name is empty")
	}
	if b.executor != nil && !b.simulate {
		raw := cgoJSON(func() *C.char {
			cName := C.CString(name)
			defer C.free(unsafe.Pointer(cName))
			return C.fmpm_query_search(b.executor, cName)
		})
		var pkgs []struct {
			N string `json:"n"`
			V string `json:"v"`
			A string `json:"a"`
			D string `json:"d"`
		}
		if err := jsonUnmarshal([]byte(raw), &pkgs); err == nil {
			for _, p := range pkgs {
				if p.N == name {
					return &RepoPkgInfo{Name: p.N, Version: p.V, Architecture: p.A, Description: p.D}, nil
				}
			}
		}
	}
	for _, cn := range commonPackages {
		if cn == name {
			return &RepoPkgInfo{Name: name, Version: "—", Description: "common package", Repository: "main"}, nil
		}
	}
	return nil, fmt.Errorf("fmpm: package %s not found", name)
}

func (b *Backend) SearchPackages(query string) ([]RepoPkgInfo, error) {
	if query == "" {
		return nil, nil
	}
	if b.executor != nil && !b.simulate {
		raw := cgoJSON(func() *C.char {
			cQ := C.CString(query)
			defer C.free(unsafe.Pointer(cQ))
			return C.fmpm_query_search(b.executor, cQ)
		})
		var pkgs []struct {
			N string `json:"n"`
			V string `json:"v"`
			A string `json:"a"`
			D string `json:"d"`
		}
		if err := jsonUnmarshal([]byte(raw), &pkgs); err == nil {
			result := make([]RepoPkgInfo, 0, len(pkgs))
			for _, p := range pkgs {
				result = append(result, RepoPkgInfo{Name: p.N, Version: p.V, Architecture: p.A, Description: p.D})
			}
			return result, nil
		}
	}
	queryLower := strings.ToLower(query)
	var result []RepoPkgInfo
	for _, name := range commonPackages {
		if strings.Contains(strings.ToLower(name), queryLower) {
			result = append(result, RepoPkgInfo{Name: name, Version: "—", Description: "common package (simulated)", Repository: "main"})
		}
	}
	if result == nil {
		result = []RepoPkgInfo{}
	}
	return result, nil
}

type Suggestion struct {
	Name  string  `json:"name"`
	Score float64 `json:"score"`
}

func (b *Backend) SuggestPackages(input string) []Suggestion {
	if input == "" {
		return nil
	}
	known := b.getAllKnownPackages()
	for _, k := range known {
		if input == k {
			return nil
		}
	}
	type candidate struct {
		name string
		dist int
	}
	var candidates []candidate
	for _, k := range known {
		d := levenshtein(input, k)
		if d <= 2 || strings.HasPrefix(k, input) || strings.HasPrefix(input, k) {
			candidates = append(candidates, candidate{k, d})
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].dist < candidates[j].dist
	})
	limit := 5
	if len(candidates) < limit {
		limit = len(candidates)
	}
	result := make([]Suggestion, 0, limit)
	maxInputLen := utf8.RuneCountInString(input)
	for _, c := range candidates[:limit] {
		maxLen := max(maxInputLen, utf8.RuneCountInString(c.name))
		score := 1.0 - float64(c.dist)/float64(maxLen)
		result = append(result, Suggestion{Name: c.name, Score: math.Round(score*100) / 100})
	}
	return result
}

func (b *Backend) IsKnown(name string) bool {
	for _, k := range b.getAllKnownPackages() {
		if name == k {
			return true
		}
	}
	return false
}

func (b *Backend) getAllKnownPackages() []string {
	seen := make(map[string]bool)
	for _, p := range commonPackages {
		seen[p] = true
	}
	if b.executor != nil && !b.simulate {
		raw := cgoJSON(func() *C.char {
			return C.fmpm_query_remote(b.executor)
		})
		var pkgs []struct{ N string }
		if err := jsonUnmarshal([]byte(raw), &pkgs); err == nil {
			for _, p := range pkgs {
				seen[p.N] = true
			}
		}
	}
	result := make([]string, 0, len(seen))
	for name := range seen {
		result = append(result, name)
	}
	return result
}

func (b *Backend) RepoList() (string, error) {
	if b.executor == nil {
		buf, err := json.Marshal(b.simRepos)
		if err != nil {
			return "[]", nil
		}
		return string(buf), nil
	}
	raw := cgoJSON(func() *C.char {
		return C.fmpm_executor_repo_list(b.executor)
	})
	return raw, nil
}

func (b *Backend) RepoAdd(name, url string, priority int) error {
	if b.executor == nil {
		for _, r := range b.simRepos {
			if r.Name == name {
				return fmt.Errorf("repo %s already exists", name)
			}
		}
		b.simRepos = append(b.simRepos, simRepo{Name: name, URL: url, Priority: priority})
		return nil
	}
	cName := C.CString(name)
	cURL := C.CString(url)
	defer C.free(unsafe.Pointer(cName))
	defer C.free(unsafe.Pointer(cURL))
	ret := C.fmpm_executor_repo_add(b.executor, cName, cURL, C.int(priority))
	if ret != 0 {
		errStr := C.GoString(C.fmpm_executor_error(b.executor))
		return fmt.Errorf("fmpm: repo add failed: %s", errStr)
	}
	return nil
}

func (b *Backend) RepoRemove(name string) error {
	if b.executor == nil {
		for i, r := range b.simRepos {
			if r.Name == name {
				b.simRepos = append(b.simRepos[:i], b.simRepos[i+1:]...)
				return nil
			}
		}
		return fmt.Errorf("repo %s not found", name)
	}
	cName := C.CString(name)
	defer C.free(unsafe.Pointer(cName))
	ret := C.fmpm_executor_repo_remove(b.executor, cName)
	if ret != 0 {
		errStr := C.GoString(C.fmpm_executor_error(b.executor))
		return fmt.Errorf("fmpm: repo remove failed: %s", errStr)
	}
	return nil
}

func (b *Backend) RepoSync() error {
	if b.executor == nil {
		return nil
	}
	ret := C.fmpm_executor_repo_sync(b.executor)
	if ret != 0 {
		errStr := C.GoString(C.fmpm_executor_error(b.executor))
		return fmt.Errorf("fmpm: repo sync failed: %s", errStr)
	}
	return nil
}
