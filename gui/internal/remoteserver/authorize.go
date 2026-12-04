package remoteserver

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
)

// ErrPermissionDenied is wrapped by every authorization denial. Its text starts the error sent to the client.
var ErrPermissionDenied = errors.New("permission_denied")

// authorize decides whether a device with perms may run a method described by acc. The checks run in order:
// the method is classified, the capability is granted (terminal also needs cfg.Terminal), and for a
// ScopeResource method every resource argument resolves to a repo that lies inside the shared folders and
// inside the device's projects. Global methods are authorized by capability only. A ScopeFiltered method is
// authorized by capability here, and its result is bounded by a ResultFilter in the call path. Any denial
// wraps ErrPermissionDenied.
func authorize(perms Permissions, cfg Config, guard *PathGuard, acc MethodAccess, args []json.RawMessage, res Resolver) error {
	if acc.Cap == "" || !validScope(acc.Scope) {
		return denied("unknown method")
	}
	if acc.Cap != CapView && !perms.Has(acc.Cap) {
		return denied("capability " + string(acc.Cap))
	}
	if acc.Cap == CapTerminal && !cfg.Terminal {
		return denied("capability " + string(acc.Cap))
	}
	if acc.Cap == CapPortForward && !cfg.PortForwardEnabled() {
		return denied("capability " + string(acc.Cap))
	}
	if acc.Scope != ScopeResource {
		return nil
	}

	checked := 0
	for _, ra := range acc.Resources {
		ids, err := resourceIDs(ra, args)
		if err != nil {
			return denied("project <unresolved>")
		}
		// R31: a project path or project argument that is absent or empty is denied, unless the argument is
		// Optional. An empty value must not skip the project check.
		if requiredProject(ra) && missingID(ids) {
			return denied("project <none>")
		}
		for _, id := range ids {
			if id == "" {
				continue
			}
			repo, err := res.RepoFor(ra.Kind, id)
			switch {
			case errors.Is(err, ErrGlobalResource):
				if acc.Cap == CapView {
					continue
				}
				return denied("project <global>")
			case err != nil:
				return denied("project <unresolved>")
			case repo == "" || !filepath.IsAbs(repo):
				return denied("project <unresolved>")
			}
			if err := guard.CheckPath(repo); err != nil {
				return projectNotPermitted(fmt.Sprintf("project %s: %v", repo, err))
			}
			if !perms.AllowsRepo(repo) {
				return projectNotPermitted(fmt.Sprintf("project %s: outside the device's projects", repo))
			}
			checked++
		}
	}
	if checked == 0 && acc.Cap != CapView {
		return denied("project <none>")
	}
	return nil
}

// requiredProject reports whether an empty or absent value for ra denies the call: a project path or a
// project argument that is not Optional.
func requiredProject(ra ResourceArg) bool {
	return !ra.Optional && (ra.Kind == ResPath || ra.Kind == ResProject)
}

// missingID reports whether ids has no identifier, or one that is empty.
func missingID(ids []string) bool {
	if len(ids) == 0 {
		return true
	}
	for _, id := range ids {
		if id == "" {
			return true
		}
	}
	return false
}

func validScope(s Scope) bool {
	return s == ScopeResource || s == ScopeFiltered || s == ScopeGlobal
}

// denialError is an authorization denial. Error is the text sent to the client. Detail names the resolved
// host path and the reason, and goes only to the audit log, so a guest never learns host paths (ruling R14).
type denialError struct {
	msg    string
	detail string
}

func (e *denialError) Error() string { return e.msg }

// Unwrap makes errors.Is(err, ErrPermissionDenied) hold for every denial.
func (e *denialError) Unwrap() error { return ErrPermissionDenied }

func denied(reason string) error {
	return &denialError{msg: fmt.Sprintf("%v: %s", ErrPermissionDenied, reason), detail: reason}
}

// projectNotPermitted is the denial for a resolved project outside the shared folders or the device's
// projects. The client sees only a fixed text; detail keeps the resolved path for the audit log.
func projectNotPermitted(detail string) error {
	return &denialError{msg: ErrPermissionDenied.Error() + ": project not permitted", detail: detail}
}

// auditReason is the reason an authorization error is recorded with: the resolved detail when there is one.
func auditReason(err error) string {
	var d *denialError
	if errors.As(err, &d) && d.detail != "" {
		return d.detail
	}
	return err.Error()
}

// resourceIDs returns the identifiers a resource argument carries. An absent argument, a null value, and an
// empty string yield no identifier, so the caller skips them. With Each, every array element is one set of
// identifiers. Field selects the key inside an object argument (or inside each element).
func resourceIDs(ra ResourceArg, args []json.RawMessage) ([]string, error) {
	if ra.Index < 0 || ra.Index >= len(args) {
		return nil, nil
	}
	raw := args[ra.Index]
	if !ra.Each {
		return idsOf(raw, ra.Field)
	}
	var elems []json.RawMessage
	if err := json.Unmarshal(raw, &elems); err != nil {
		return nil, err
	}
	var ids []string
	for _, e := range elems {
		got, err := idsOf(e, ra.Field)
		if err != nil {
			return nil, err
		}
		ids = append(ids, got...)
	}
	return ids, nil
}

// idsOf reads the identifiers in raw. With no field, raw is the identifier string itself. With a field, raw is an
// object and every key whose name matches field is read. Matching uses normalizeKey, the rule pathguard uses:
// case-insensitive and ignoring "_" and "-". encoding/json decodes the dispatched arguments the same way, so a
// case-varied key reaches the method and must be checked too. A matched value that is not a string is an error.
func idsOf(raw json.RawMessage, field string) ([]string, error) {
	if field == "" {
		var id string
		if err := json.Unmarshal(raw, &id); err != nil {
			return nil, err
		}
		return []string{id}, nil
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, err
	}
	want := normalizeKey(field)
	var ids []string
	for k, v := range obj {
		if normalizeKey(k) != want {
			continue
		}
		var id string
		if err := json.Unmarshal(v, &id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}
